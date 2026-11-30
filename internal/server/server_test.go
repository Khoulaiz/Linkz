package server

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func TestHandler(t *testing.T) {
	tests := []struct {
		name            string
		method          string
		path            string
		wantStatus      int
		wantContentType string
		wantBody        string
	}{
		{name: "GET hello", method: http.MethodGet, path: "/hello", wantStatus: http.StatusOK, wantContentType: "text/plain; charset=utf-8", wantBody: "Hello world\n"},
		{name: "HEAD hello", method: http.MethodHead, path: "/hello", wantStatus: http.StatusOK, wantContentType: "text/plain; charset=utf-8"},
		{name: "POST hello", method: http.MethodPost, path: "/hello", wantStatus: http.StatusMethodNotAllowed},
		{name: "GET data", method: http.MethodGet, path: "/data", wantStatus: http.StatusOK, wantContentType: "application/json", wantBody: `{"bookmarks":[]}`},
		{name: "HEAD data", method: http.MethodHead, path: "/data", wantStatus: http.StatusOK, wantContentType: "application/json"},
		{name: "POST data", method: http.MethodPost, path: "/data", wantStatus: http.StatusMethodNotAllowed},
		{name: "unknown path", method: http.MethodGet, path: "/nope", wantStatus: http.StatusNotFound},
		{name: "root", method: http.MethodGet, path: "/", wantStatus: http.StatusNotFound},
	}

	h := NewHandler("Hello world\n", []byte(`{"bookmarks":[]}`), discardLogger())
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.wantStatus, rec.Code)
			if tc.wantContentType != "" {
				assert.Equal(t, tc.wantContentType, rec.Header().Get("Content-Type"))
			}
			// httptest.ResponseRecorder keeps HEAD bodies, so only check when one is expected.
			if tc.wantBody != "" {
				assert.Equal(t, tc.wantBody, rec.Body.String())
			}
		})
	}
}

// startServe runs Serve on a fresh localhost listener and returns the base
// URL, a cancel func that triggers shutdown, and a channel with Serve's result.
func startServe(t *testing.T, h http.Handler) (string, context.CancelFunc, <-chan error) {
	t.Helper()

	ln, err := net.Listen("tcp", "localhost:0")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	done := make(chan error, 1)
	// Serve returns once ctx is cancelled.
	go func() { done <- Serve(ctx, ln, h, discardLogger()) }()

	return "http://" + ln.Addr().String(), cancel, done
}

func waitDone(t *testing.T, done <-chan error) error {
	t.Helper()

	select {
	case err := <-done:
		return err
	case <-time.After(ShutdownTimeout + 5*time.Second):
		t.Fatal("Serve did not return")
		return nil
	}
}

func TestServeAnswersAndShutsDown(t *testing.T) {
	url, cancel, done := startServe(t, NewHandler("Hello gopher\n", nil, discardLogger()))

	resp, err := http.Get(url + "/hello")
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, resp.Body.Close())
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "Hello gopher\n", string(body))

	cancel()
	require.NoError(t, waitDone(t, done))

	_, err = http.Get(url + "/hello")
	assert.Error(t, err, "server must not accept connections after shutdown")
}

func TestServeWaitsForInFlightRequests(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	slow := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = io.WriteString(w, "finished")
	})
	url, cancel, done := startServe(t, slow)

	type result struct {
		body string
		err  error
	}
	respCh := make(chan result, 1)
	// The request goroutine ends when the slow handler is released.
	go func() {
		resp, err := http.Get(url)
		if err != nil {
			respCh <- result{err: err}
			return
		}
		defer resp.Body.Close()
		var sb strings.Builder
		_, err = io.Copy(&sb, resp.Body)
		respCh <- result{body: sb.String(), err: err}
	}()

	<-started
	cancel()

	select {
	case err := <-done:
		t.Fatalf("Serve returned before in-flight request finished: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(release)
	res := <-respCh
	require.NoError(t, res.err)
	assert.Equal(t, "finished", res.body)
	require.NoError(t, waitDone(t, done))
}

func TestServeReturnsListenerError(t *testing.T) {
	ln, err := net.Listen("tcp", "localhost:0")
	require.NoError(t, err)
	require.NoError(t, ln.Close())

	err = Serve(t.Context(), ln, NewHandler("x", nil, discardLogger()), discardLogger())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "serve")
}
