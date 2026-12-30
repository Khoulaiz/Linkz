package server

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

	"linkz/internal/linkz"
)

// testUI stands in for the embedded frontend build.
var testUI = fstest.MapFS{
	"index.html":                  {Data: []byte("<html>index</html>")},
	"200.html":                    {Data: []byte("<html>fallback</html>")},
	"robots.txt":                  {Data: []byte("User-agent: *")},
	"_app/immutable/entry/app.js": {Data: []byte("console.log(1)")},
}

// fakeBookmarks is a Bookmarks with one bookmark, guid "b1", tagged "a".
type fakeBookmarks struct {
	err    error      // returned by AddTag if set
	events chan Event // returned by Subscribe; nil sends nothing
}

func (f *fakeBookmarks) Subscribe() (<-chan Event, func()) { return f.events, func() {} }

func (f *fakeBookmarks) JSON() []byte { return []byte(`{"bookmarks":[]}`) }

func (f *fakeBookmarks) AddTag(guid, tag string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	if guid != "b1" {
		return nil, linkz.ErrBookmarkNotFound
	}
	b := linkz.Bookmark{Tags: []string{"a"}}
	if err := b.AddTag(tag, time.Now()); err != nil {
		return nil, err
	}
	return b.Tags, nil
}

func (f *fakeBookmarks) Move(guid, folder string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	file := &linkz.File{Bookmarks: []linkz.Bookmark{
		{GUID: "b1", URL: "u"},
		{GUID: "f1", Children: []linkz.Bookmark{{GUID: "b2", URL: "v"}}},
	}}
	if err := file.Move(guid, folder, time.Time{}); err != nil {
		return nil, err
	}
	return []byte(`{"moved":true}`), nil
}

func (f *fakeBookmarks) Pin(guid string, pinned bool) ([]byte, error) {
	if guid != "b1" {
		return nil, fmt.Errorf("%w: %s", linkz.ErrBookmarkNotFound, guid)
	}
	return fmt.Appendf(nil, `{"pinned":%t}`, pinned), nil
}

func (f *fakeBookmarks) Edit(guid string, edit BookmarkEdit) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	if guid != "b1" {
		return nil, linkz.ErrBookmarkNotFound
	}
	b := linkz.Bookmark{URL: "https://old.example"}
	if err := b.Edit(edit.Title, edit.Notes, edit.URL, edit.Tags, edit.ExpireDate, edit.DefaultExpireDays, time.Now()); err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Title             string   `json:"title"`
		Notes             string   `json:"notes"`
		URL               string   `json:"url"`
		Tags              []string `json:"tags,omitempty"`
		ExpireDate        string   `json:"expireDate,omitempty"`
		DefaultExpireDays int      `json:"defaultExpireDays,omitempty"`
	}{b.Title, b.Notes, b.URL, b.Tags, b.ExpireDate, b.DefaultExpireDays})
}

func (f *fakeBookmarks) AddFolder(parent, title, notes string, defaultExpireDays int) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	file := &linkz.File{Bookmarks: []linkz.Bookmark{{GUID: "b1", URL: "u"}, {GUID: "f1", Children: []linkz.Bookmark{}}}}
	if _, err := file.AddFolder(parent, title, notes, defaultExpireDays, time.Time{}); err != nil {
		return nil, err
	}
	out := map[string]any{"parent": parent, "title": title}
	if defaultExpireDays != 0 {
		out["defaultExpireDays"] = defaultExpireDays
	}
	return json.Marshal(out)
}

func (f *fakeBookmarks) AddLink(parent, title, url, notes string, tags []string, expireDate string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	file := &linkz.File{Bookmarks: []linkz.Bookmark{{GUID: "b1", URL: "u"}, {GUID: "f1", Children: []linkz.Bookmark{}}}}
	if _, err := file.AddLink(parent, title, url, notes, tags, expireDate, time.Time{}); err != nil {
		return nil, err
	}
	out := map[string]any{"parent": parent, "url": url}
	if tags != nil {
		out["tags"] = tags
	}
	if expireDate != "" {
		out["expireDate"] = expireDate
	}
	return json.Marshal(out)
}

func (f *fakeBookmarks) Delete(guid string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	file := &linkz.File{Bookmarks: []linkz.Bookmark{{GUID: "b1", URL: "u"}}}
	if err := file.Delete(guid); err != nil {
		return nil, err
	}
	return []byte(`{"deleted":true}`), nil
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
		{name: "root redirects to ui", method: http.MethodGet, path: "/", wantStatus: http.StatusTemporaryRedirect, wantLocation: "/ui/"},
		{name: "access without auth allows writing", method: http.MethodGet, path: "/access", wantStatus: http.StatusOK, wantContentType: "application/json", wantBody: "{\"write\":true,\"version\":\"1.2.3\",\"writerVersion\":2}\n"},
		{name: "login redirects to next", method: http.MethodGet, path: "/login?next=/ui/f1", wantStatus: http.StatusSeeOther, wantLocation: "/ui/f1"},
		{name: "login redirects to ui by default", method: http.MethodGet, path: "/login", wantStatus: http.StatusSeeOther, wantLocation: "/ui/"},
		{name: "login never redirects away", method: http.MethodGet, path: "/login?next=https://evil.example/ui/", wantStatus: http.StatusSeeOther, wantLocation: "/ui/"},
	}

	h := NewHandler(&fakeBookmarks{}, testUI, "1.2.3", nil, discardLogger())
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
	url, cancel, done := startServe(t, NewHandler(&fakeBookmarks{}, testUI, "1.2.3", nil, discardLogger()))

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

	err = Serve(t.Context(), ln, NewHandler(&fakeBookmarks{}, testUI, "1.2.3", nil, discardLogger()), discardLogger())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "serve")
}

func TestServeShutsDownWithUnusedConnection(t *testing.T) {
	url, cancel, done := startServe(t, NewHandler(&fakeBookmarks{}, testUI, "1.2.3", nil, discardLogger()))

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

func TestAddTagEndpoint(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		contentType string
		body        string
		storeErr    error
		wantStatus  int
		wantBody    string
	}{
		{name: "added", path: "/bookmarks/b1/tags", body: `{"tag":"new tag"}`, wantStatus: http.StatusOK, wantBody: `{"tags":["a","new_tag"]}`},
		{name: "content type with charset", path: "/bookmarks/b1/tags", contentType: "application/json; charset=utf-8", body: `{"tag":"x"}`, wantStatus: http.StatusOK, wantBody: `{"tags":["a","x"]}`},
		{name: "duplicate", path: "/bookmarks/b1/tags", body: `{"tag":"a"}`, wantStatus: http.StatusConflict},
		{name: "empty tag", path: "/bookmarks/b1/tags", body: `{"tag":""}`, wantStatus: http.StatusBadRequest},
		{name: "unknown bookmark", path: "/bookmarks/nope/tags", body: `{"tag":"x"}`, wantStatus: http.StatusNotFound},
		{name: "not JSON", path: "/bookmarks/b1/tags", body: `tag=x`, wantStatus: http.StatusBadRequest},
		{name: "body too large", path: "/bookmarks/b1/tags", body: `{"tag":"` + strings.Repeat("x", maxBodySize) + `"}`, wantStatus: http.StatusBadRequest},
		{name: "form post from another site", path: "/bookmarks/b1/tags", contentType: "text/plain", body: `{"tag":"x"}`, wantStatus: http.StatusUnsupportedMediaType},
		{name: "file changed on disk", path: "/bookmarks/b1/tags", body: `{"tag":"x"}`, storeErr: fmt.Errorf("%w: changed", ErrConflict), wantStatus: http.StatusConflict},
		{name: "write failed", path: "/bookmarks/b1/tags", body: `{"tag":"x"}`, storeErr: errors.New("disk full"), wantStatus: http.StatusInternalServerError, wantBody: `{"error":"disk full"}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(&fakeBookmarks{err: tc.storeErr}, testUI, "1.2.3", nil, discardLogger())
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", cmp.Or(tc.contentType, "application/json"))
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.wantStatus, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			if tc.wantBody != "" {
				assert.JSONEq(t, tc.wantBody, rec.Body.String())
			} else {
				assert.Contains(t, rec.Body.String(), `"error"`)
			}
		})
	}
}

func TestMoveEndpoint(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		contentType string
		body        string
		storeErr    error
		wantStatus  int
		wantBody    string
	}{
		{name: "into folder", path: "/bookmarks/b1/move", body: `{"folder":"f1"}`, wantStatus: http.StatusOK, wantBody: `{"moved":true}`},
		{name: "to top level", path: "/bookmarks/b1/move", body: `{"folder":""}`, wantStatus: http.StatusOK, wantBody: `{"moved":true}`},
		{name: "unknown bookmark", path: "/bookmarks/x/move", body: `{"folder":"f1"}`, wantStatus: http.StatusNotFound},
		{name: "target is a link", path: "/bookmarks/b2/move", body: `{"folder":"b1"}`, wantStatus: http.StatusConflict},
		{name: "last in folder", path: "/bookmarks/b2/move", body: `{"folder":""}`, wantStatus: http.StatusOK, wantBody: `{"moved":true}`},
		{name: "into itself", path: "/bookmarks/f1/move", body: `{"folder":"f1"}`, wantStatus: http.StatusConflict},
		{name: "not JSON", path: "/bookmarks/b1/move", body: `x`, wantStatus: http.StatusBadRequest},
		{name: "form post from another site", path: "/bookmarks/b1/move", contentType: "text/plain", body: `{"folder":""}`, wantStatus: http.StatusUnsupportedMediaType},
		{name: "write failed", path: "/bookmarks/b1/move", body: `{"folder":"f1"}`, storeErr: errors.New("disk full"), wantStatus: http.StatusInternalServerError, wantBody: `{"error":"disk full"}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(&fakeBookmarks{err: tc.storeErr}, testUI, "1.2.3", nil, discardLogger())
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", cmp.Or(tc.contentType, "application/json"))
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.wantStatus, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			if tc.wantBody != "" {
				assert.JSONEq(t, tc.wantBody, rec.Body.String())
			} else {
				assert.Contains(t, rec.Body.String(), `"error"`)
			}
		})
	}
}

func TestEditEndpoint(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		contentType string
		body        string
		storeErr    error
		wantStatus  int
		wantBody    string
	}{
		{name: "edited", path: "/bookmarks/b1/edit", body: `{"title":"T","notes":"N"}`, wantStatus: http.StatusOK, wantBody: `{"title":"T","notes":"N","url":"https://old.example"}`},
		{name: "missing fields are empty", path: "/bookmarks/b1/edit", body: `{}`, wantStatus: http.StatusOK, wantBody: `{"title":"","notes":"","url":"https://old.example"}`},
		{name: "url edited", path: "/bookmarks/b1/edit", body: `{"url":"https://new.example"}`, wantStatus: http.StatusOK, wantBody: `{"title":"","notes":"","url":"https://new.example"}`},
		{name: "tags edited", path: "/bookmarks/b1/edit", body: `{"tags":["a b","a_b","c"]}`, wantStatus: http.StatusOK, wantBody: `{"title":"","notes":"","url":"https://old.example","tags":["a_b","c"]}`},
		{name: "expiration set", path: "/bookmarks/b1/edit", body: `{"expireDate":"2027-01-31"}`, wantStatus: http.StatusOK, wantBody: `{"title":"","notes":"","url":"https://old.example","expireDate":"2027-01-31"}`},
		{name: "invalid expiration", path: "/bookmarks/b1/edit", body: `{"expireDate":"31.01.2027"}`, wantStatus: http.StatusBadRequest},
		{name: "default expiration set", path: "/bookmarks/b1/edit", body: `{"defaultExpireDays":30}`, wantStatus: http.StatusOK, wantBody: `{"title":"","notes":"","url":"https://old.example","defaultExpireDays":30}`},
		{name: "invalid default expiration", path: "/bookmarks/b1/edit", body: `{"defaultExpireDays":-1}`, wantStatus: http.StatusBadRequest},
		{name: "invalid url", path: "/bookmarks/b1/edit", body: `{"url":"new.example"}`, wantStatus: http.StatusBadRequest},
		{name: "unknown bookmark", path: "/bookmarks/x/edit", body: `{"title":"T"}`, wantStatus: http.StatusNotFound},
		{name: "not JSON", path: "/bookmarks/b1/edit", body: `x`, wantStatus: http.StatusBadRequest},
		{name: "form post from another site", path: "/bookmarks/b1/edit", contentType: "text/plain", body: `{"title":"T"}`, wantStatus: http.StatusUnsupportedMediaType},
		{name: "file changed on disk", path: "/bookmarks/b1/edit", body: `{"title":"T"}`, storeErr: fmt.Errorf("%w: changed", ErrConflict), wantStatus: http.StatusConflict},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(&fakeBookmarks{err: tc.storeErr}, testUI, "1.2.3", nil, discardLogger())
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", cmp.Or(tc.contentType, "application/json"))
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.wantStatus, rec.Code)
			if tc.wantBody != "" {
				assert.JSONEq(t, tc.wantBody, rec.Body.String())
			} else {
				assert.Contains(t, rec.Body.String(), `"error"`)
			}
		})
	}
}

func TestAddFolderEndpoint(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		storeErr    error
		wantStatus  int
		wantBody    string
	}{
		{name: "in folder", body: `{"parent":"f1","title":"New"}`, wantStatus: http.StatusOK, wantBody: `{"parent":"f1","title":"New"}`},
		{name: "at top level", body: `{"parent":"","title":"New"}`, wantStatus: http.StatusOK, wantBody: `{"parent":"","title":"New"}`},
		{name: "with default expiration", body: `{"parent":"","title":"New","defaultExpireDays":30}`, wantStatus: http.StatusOK, wantBody: `{"parent":"","title":"New","defaultExpireDays":30}`},
		{name: "invalid default expiration", body: `{"parent":"","defaultExpireDays":-1}`, wantStatus: http.StatusBadRequest},
		{name: "unknown parent", body: `{"parent":"x"}`, wantStatus: http.StatusNotFound},
		{name: "parent is a link", body: `{"parent":"b1"}`, wantStatus: http.StatusConflict},
		{name: "not JSON", body: `x`, wantStatus: http.StatusBadRequest},
		{name: "form post from another site", contentType: "text/plain", body: `{"parent":""}`, wantStatus: http.StatusUnsupportedMediaType},
		{name: "write failed", body: `{"parent":""}`, storeErr: errors.New("disk full"), wantStatus: http.StatusInternalServerError, wantBody: `{"error":"disk full"}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(&fakeBookmarks{err: tc.storeErr}, testUI, "1.2.3", nil, discardLogger())
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/folders", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", cmp.Or(tc.contentType, "application/json"))
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.wantStatus, rec.Code)
			if tc.wantBody != "" {
				assert.JSONEq(t, tc.wantBody, rec.Body.String())
			} else {
				assert.Contains(t, rec.Body.String(), `"error"`)
			}
		})
	}
}

func TestAddLinkEndpoint(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "in folder", body: `{"parent":"f1","title":"T","url":"https://x.example"}`, wantStatus: http.StatusOK, wantBody: `{"parent":"f1","url":"https://x.example"}`},
		{name: "at top level", body: `{"parent":"","url":"https://x.example"}`, wantStatus: http.StatusOK, wantBody: `{"parent":"","url":"https://x.example"}`},
		{name: "with tags", body: `{"parent":"f1","url":"https://x.example","tags":["a"]}`, wantStatus: http.StatusOK, wantBody: `{"parent":"f1","url":"https://x.example","tags":["a"]}`},
		{name: "with expiration", body: `{"parent":"f1","url":"https://x.example","expireDate":"2027-01-31"}`, wantStatus: http.StatusOK, wantBody: `{"parent":"f1","url":"https://x.example","expireDate":"2027-01-31"}`},
		{name: "no url", body: `{"parent":"f1","title":"T"}`, wantStatus: http.StatusBadRequest},
		{name: "relative url", body: `{"parent":"f1","url":"x.example"}`, wantStatus: http.StatusBadRequest},
		{name: "unknown parent", body: `{"parent":"x","url":"https://x.example"}`, wantStatus: http.StatusNotFound},
		{name: "parent is a link", body: `{"parent":"b1","url":"https://x.example"}`, wantStatus: http.StatusConflict},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(&fakeBookmarks{}, testUI, "1.2.3", nil, discardLogger())
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/bookmarks", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.wantStatus, rec.Code)
			if tc.wantBody != "" {
				assert.JSONEq(t, tc.wantBody, rec.Body.String())
			} else {
				assert.Contains(t, rec.Body.String(), `"error"`)
			}
		})
	}
}

func TestDeleteEndpoint(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		storeErr   error
		wantStatus int
	}{
		{name: "deleted", method: http.MethodDelete, path: "/bookmarks/b1", wantStatus: http.StatusOK},
		{name: "unknown bookmark", method: http.MethodDelete, path: "/bookmarks/x", wantStatus: http.StatusNotFound},
		{name: "file changed on disk", method: http.MethodDelete, path: "/bookmarks/b1", storeErr: fmt.Errorf("%w: changed", ErrConflict), wantStatus: http.StatusConflict},
		{name: "GET is not delete", method: http.MethodGet, path: "/bookmarks/b1", wantStatus: http.StatusMethodNotAllowed},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(&fakeBookmarks{err: tc.storeErr}, testUI, "1.2.3", nil, discardLogger())
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil))

			assert.Equal(t, tc.wantStatus, rec.Code)
		})
	}
}

func TestEventsStreamAndEndWithServer(t *testing.T) {
	events := make(chan Event)
	url, cancel, done := startServe(t, NewHandler(&fakeBookmarks{events: events}, testUI, "1.2.3", nil, discardLogger()))

	resp, err := http.Get(url + "/events")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))
	r := bufio.NewReader(resp.Body)
	line, err := r.ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, ": connected\n", line)

	events <- Event{Type: EventWarning, Message: `bad "file"`}
	var got strings.Builder
	for !strings.HasSuffix(got.String(), "\n\n") {
		line, err := r.ReadString('\n')
		require.NoError(t, err)
		got.WriteString(line)
	}
	assert.Equal(t, "\nevent: warning\ndata: {\"message\":\"bad \\\"file\\\"\"}\n\n", got.String())

	start := time.Now()
	cancel()
	require.NoError(t, waitDone(t, done))
	assert.Less(t, time.Since(start), ShutdownTimeout, "an open stream does not hold up the shutdown")
}

func TestPinEndpoint(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "pin", path: "/bookmarks/b1/pin", body: `{"pinned":true}`, wantStatus: http.StatusOK, wantBody: `{"pinned":true}`},
		{name: "unpin", path: "/bookmarks/b1/pin", body: `{"pinned":false}`, wantStatus: http.StatusOK, wantBody: `{"pinned":false}`},
		{name: "unknown bookmark", path: "/bookmarks/x/pin", body: `{"pinned":true}`, wantStatus: http.StatusNotFound},
		{name: "not a boolean", path: "/bookmarks/b1/pin", body: `{"pinned":"yes"}`, wantStatus: http.StatusBadRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(&fakeBookmarks{}, testUI, "1.2.3", nil, discardLogger())
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.wantStatus, rec.Code)
			if tc.wantBody != "" {
				assert.JSONEq(t, tc.wantBody, rec.Body.String())
			}
		})
	}
}

func TestUICannotBeFramed(t *testing.T) {
	ui := fstest.MapFS{"index.html": {Data: []byte("index")}, UIFallback: {Data: []byte("fallback")}}
	h := uiHandler(ui)
	for _, path := range []string{"/", "/some-folder"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "frame-ancestors 'self'", rec.Header().Get("Content-Security-Policy"))
	}
}

func TestUICachesOnlyHashedFiles(t *testing.T) {
	h := uiHandler(testUI)
	for path, want := range map[string]string{
		"/_app/immutable/entry/app.js": "public, max-age=31536000, immutable",
		"/_app/immutable/nope.css":     "",
		"/_app/immutable/entry/":       "",
		"/robots.txt":                  "",
		"/":                            "",
		"/some-folder":                 "",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		assert.Equal(t, want, rec.Header().Get("Cache-Control"), path)
	}
}
