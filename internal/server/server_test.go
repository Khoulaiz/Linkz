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
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testUI stands in for the embedded frontend build.
var testUI = fstest.MapFS{
	"index.html":                  {Data: []byte("<html>index</html>")},
	"200.html":                    {Data: []byte("<html>fallback</html>")},
	"robots.txt":                  {Data: []byte("User-agent: *")},
	"_app/immutable/entry/app.js": {Data: []byte("console.log(1)")},
}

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
		wantLocation    string
	}{
		{name: "status is gone", method: http.MethodGet, path: "/status", wantStatus: http.StatusNotFound},
		{name: "GET data", method: http.MethodGet, path: "/data", wantStatus: http.StatusOK, wantContentType: "application/json", wantBody: `{"bookmarks":[]}`},
		{name: "HEAD data", method: http.MethodHead, path: "/data", wantStatus: http.StatusOK, wantContentType: "application/json"},
		{name: "POST data", method: http.MethodPost, path: "/data", wantStatus: http.StatusMethodNotAllowed},
		{name: "ui index", method: http.MethodGet, path: "/ui/", wantStatus: http.StatusOK, wantContentType: "text/html; charset=utf-8", wantBody: "<html>index</html>"},
		{name: "ui without slash redirects", method: http.MethodGet, path: "/ui", wantStatus: http.StatusTemporaryRedirect, wantLocation: "/ui/"},
		{name: "ui index.html redirects", method: http.MethodGet, path: "/ui/index.html", wantStatus: http.StatusMovedPermanently, wantLocation: "./"},
		{name: "ui file", method: http.MethodGet, path: "/ui/robots.txt", wantStatus: http.StatusOK, wantContentType: "text/plain; charset=utf-8", wantBody: "User-agent: *"},
		{name: "ui nested file", method: http.MethodGet, path: "/ui/_app/immutable/entry/app.js", wantStatus: http.StatusOK, wantContentType: "text/javascript; charset=utf-8", wantBody: "console.log(1)"},
		{name: "ui HEAD", method: http.MethodHead, path: "/ui/robots.txt", wantStatus: http.StatusOK},
		{name: "ui missing file", method: http.MethodGet, path: "/ui/nope.js", wantStatus: http.StatusNotFound},
		{name: "ui missing nested asset", method: http.MethodGet, path: "/ui/_app/immutable/nope.css", wantStatus: http.StatusNotFound},
		{name: "ui folder route gets fallback", method: http.MethodGet, path: "/ui/d4ip1o0t1ich8bcfd7v0", wantStatus: http.StatusOK, wantContentType: "text/html; charset=utf-8", wantBody: "<html>fallback</html>"},
		{name: "ui nested route gets fallback", method: http.MethodGet, path: "/ui/root/2", wantStatus: http.StatusOK, wantContentType: "text/html; charset=utf-8", wantBody: "<html>fallback</html>"},
		{name: "ui route with trailing slash gets fallback", method: http.MethodGet, path: "/ui/abc/", wantStatus: http.StatusOK, wantBody: "<html>fallback</html>"},
		{name: "ui HEAD route", method: http.MethodHead, path: "/ui/abc", wantStatus: http.StatusOK, wantContentType: "text/html; charset=utf-8"},
		{name: "ui POST", method: http.MethodPost, path: "/ui/", wantStatus: http.StatusMethodNotAllowed},
		{name: "ui files not at root", method: http.MethodGet, path: "/robots.txt", wantStatus: http.StatusNotFound},
		{name: "unknown path", method: http.MethodGet, path: "/nope", wantStatus: http.StatusNotFound},
		{name: "root", method: http.MethodGet, path: "/", wantStatus: http.StatusNotFound},
	}

	h := NewHandler([]byte(`{"bookmarks":[]}`), testUI, discardLogger())
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.wantStatus, rec.Code)
			if tc.wantLocation != "" {
				assert.Equal(t, tc.wantLocation, rec.Header().Get("Location"))
			}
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
	url, cancel, done := startServe(t, NewHandler([]byte(`{"bookmarks":[]}`), testUI, discardLogger()))

	resp, err := http.Get(url + "/data")
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, resp.Body.Close())
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `{"bookmarks":[]}`, string(body))

	cancel()
	require.NoError(t, waitDone(t, done))

	_, err = http.Get(url + "/data")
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

	err = Serve(t.Context(), ln, NewHandler(nil, testUI, discardLogger()), discardLogger())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "serve")
}

func TestServeShutsDownWithUnusedConnection(t *testing.T) {
	url, cancel, done := startServe(t, NewHandler(nil, testUI, discardLogger()))

	// Browsers open connections ahead of time and may never send a request on them.
	conn, err := net.Dial("tcp", strings.TrimPrefix(url, "http://"))
	require.NoError(t, err)
	defer conn.Close()
	time.Sleep(50 * time.Millisecond) // let the server accept it

	start := time.Now()
	cancel()
	require.NoError(t, waitDone(t, done))
	assert.Less(t, time.Since(start), time.Second, "an unused connection must not delay shutdown")
}
