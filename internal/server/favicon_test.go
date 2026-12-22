package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"

	"linkz/internal/favicon"
)

// fakeFavicons knows the links; a missing one is still being looked up.
type fakeFavicons map[string]*favicon.Icon

func (f fakeFavicons) Get(_ context.Context, link string, dark bool) (*favicon.Icon, bool) {
	if dark {
		return &favicon.Icon{Type: "image/png", Data: []byte("dark"), Dark: true}, true
	}
	icon, done := f[link]
	return icon, done
}

type fakeURLs []string

func (f fakeURLs) HasURL(url string) bool {
	for _, u := range f {
		if u == url {
			return true
		}
	}
	return false
}

func TestFavicon(t *testing.T) {
	h := NewFaviconHandler(
		fakeURLs{"https://icon.example/a?b=1&c", "https://none.example", "https://slow.example"},
		fakeFavicons{
			"https://icon.example/a?b=1&c": {Type: "image/svg+xml", Data: []byte("<svg/>")},
			"https://none.example":         nil,
			"https://other.example":        {Type: "image/png", Data: []byte("png")},
		}, discardLogger())

	for _, tc := range []struct {
		name, link, fetchSite string
		want                  int
	}{
		{"icon", "https://icon.example/a?b=1&c", "same-origin", http.StatusOK},
		{"without Sec-Fetch-Site", "https://icon.example/a?b=1&c", "", http.StatusOK},
		{"no icon", "https://none.example", "same-origin", http.StatusNoContent},
		{"pending", "https://slow.example", "same-origin", http.StatusAccepted},
		{"not bookmarked", "https://other.example", "same-origin", http.StatusNotFound},
		{"no url", "", "same-origin", http.StatusNotFound},
		{"other site", "https://icon.example/a?b=1&c", "cross-site", http.StatusForbidden},
		{"other local port", "https://icon.example/a?b=1&c", "same-site", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, FaviconPath+"?url="+url.QueryEscape(tc.link), nil)
			if tc.fetchSite != "" {
				r.Header.Set("Sec-Fetch-Site", tc.fetchSite)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)

			assert.Equal(t, tc.want, w.Code)
			assert.Equal(t, "same-origin", w.Header().Get("Cross-Origin-Resource-Policy"))
			if tc.want != http.StatusOK {
				return
			}
			assert.Equal(t, "<svg/>", w.Body.String())
			assert.Empty(t, w.Header().Get("Linkz-Favicon-Theme"))
			assert.Equal(t, "image/svg+xml", w.Header().Get("Content-Type"))
			assert.Contains(t, w.Header().Get("Content-Security-Policy"), "sandbox")
			assert.Contains(t, w.Header().Get("Cache-Control"), "max-age")
		})
	}
}

func TestFaviconDark(t *testing.T) {
	h := NewFaviconHandler(fakeURLs{"https://a.example"}, fakeFavicons{}, discardLogger())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, FaviconPath+"?url=https%3A%2F%2Fa.example&theme=dark", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "dark", w.Body.String())
	assert.Equal(t, "dark", w.Header().Get("Linkz-Favicon-Theme"))
}

func TestFaviconOff(t *testing.T) {
	h := NewFaviconHandler(fakeURLs{"https://a.example"}, nil, discardLogger())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, FaviconPath+"?url=https%3A%2F%2Fa.example", nil))
	assert.Equal(t, http.StatusNoContent, w.Code)
}
