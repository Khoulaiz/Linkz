package favicon

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	png = "\x89PNG\r\n\x1a\nrest"
	svg = `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`
)

// site serves the files, by path; the media type comes before a "|".
func site(t *testing.T, files map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		mediaType, data, _ := strings.Cut(file, "|")
		if mediaType == "redirect" {
			http.Redirect(w, r, data, http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", mediaType)
		_, _ = w.Write([]byte(data))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// wait asks for the icon of link until the lookup is done.
func wait(t *testing.T, f *Finder, link string) *Icon {
	t.Helper()
	var icon *Icon
	require.Eventually(t, func() (done bool) {
		icon, done = f.Get(t.Context(), link)
		return done
	}, 5*time.Second, 5*time.Millisecond)
	return icon
}

func TestFinderGet(t *testing.T) {
	other := site(t, map[string]string{"/i.png": "image/png|" + png})
	// The same server under another name: a different, private host.
	otherHost := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)

	for _, tc := range []struct {
		name  string
		files map[string]string
		want  *Icon
	}{
		{"favicon.ico", map[string]string{"/favicon.ico": "image/x-icon|" + png}, &Icon{"image/png", []byte(png)}},
		{"a page instead of the icon", map[string]string{
			"/favicon.ico": "text/html|<html>",
			"/":            `text/html|<link rel="icon" href="/i.png">`,
			"/i.png":       "image/png|" + png,
		}, &Icon{"image/png", []byte(png)}},
		{"svg", map[string]string{
			"/":      `text/html|<link rel=icon href=i.svg>`,
			"/i.svg": "image/svg+xml; charset=utf-8|" + svg,
		}, &Icon{"image/svg+xml", []byte(svg)}},
		{"second link works", map[string]string{
			"/":      `text/html|<link rel="icon" href="/gone.png"><link rel="apple-touch-icon" href="/i.png">`,
			"/i.png": "image/png|" + png,
		}, &Icon{"image/png", []byte(png)}},
		{"no icon", map[string]string{"/": "text/html|<html>"}, nil},
		{"too large", map[string]string{"/favicon.ico": "image/png|" + png + strings.Repeat("x", maxIcon)}, nil},
		{"link into the local network", map[string]string{"/": `text/html|<link rel="icon" href="` + otherHost + `/i.png">`}, nil},
		{"redirect into the local network", map[string]string{"/favicon.ico": "redirect|" + otherHost + "/i.png"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := site(t, tc.files)
			assert.Equal(t, tc.want, wait(t, New(slog.New(slog.DiscardHandler)), srv.URL+"/some/page?q=1"))
		})
	}
}

func TestFinderGetNotAWebSite(t *testing.T) {
	f := New(slog.New(slog.DiscardHandler))
	for _, link := range []string{"", "mailto:a@example.com", "javascript:alert(1)", "file:///etc/passwd", "https://", "http://[bad"} {
		icon, done := f.Get(t.Context(), link)
		assert.Nil(t, icon, link)
		assert.True(t, done, link)
	}
}

func TestFinderGetNeverWaitsAndAsksOnce(t *testing.T) {
	var requests atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		<-release
		_, _ = w.Write([]byte(png))
	}))
	defer srv.Close()
	f := New(slog.New(slog.DiscardHandler))

	for range 10 {
		_, done := f.Get(t.Context(), srv.URL+"/a")
		assert.False(t, done, "pending while the site does not answer")
	}
	close(release)
	require.NotNil(t, wait(t, f, srv.URL+"/b"), "another page of the same site")
	assert.EqualValues(t, 1, requests.Load())

	// An expired result is looked up again.
	f.mu.Lock()
	for k, r := range f.sites {
		r.expires = time.Now().Add(-time.Second)
		f.sites[k] = r
	}
	f.mu.Unlock()
	require.NotNil(t, wait(t, f, srv.URL))
	assert.EqualValues(t, 2, requests.Load())
}

func TestIconLinks(t *testing.T) {
	base, err := url.Parse("https://example.com/de/")
	require.NoError(t, err)
	page := `<head><LINK data-default-icon="x.webp" rel="apple-touch-icon" href="touch.png">
		<link rel="stylesheet" href="a.css"><link rel="mask-icon" href="mask.svg">
		<link rel="icon" href="data:image/png;base64,AAAA"><link rel="icon">
		<link data-default-icon="x.ico" rel='SHORTCUT ICON' href='//cdn.example/i.ico?a=1&amp;b=2'/>
		<link href=/i.svg rel=icon><link rel="apple-touch-icon" href="touch2.png">`
	var got []string
	for _, u := range iconLinks([]byte(page), base) {
		got = append(got, u.String())
	}
	assert.Equal(t, []string{
		"https://cdn.example/i.ico?a=1&b=2",
		"https://example.com/i.svg",
		"https://example.com/de/touch.png",
	}, got)
}

func TestIsPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"140.82.121.4": true, "2606:4700::1": true,
		"127.0.0.1": false, "::1": false, "10.0.0.1": false, "192.168.1.1": false, "172.16.0.1": false,
		"169.254.169.254": false, "fe80::1": false, "fd00::1": false, "0.0.0.0": false,
		"100.100.1.1": false, "::ffff:192.168.1.1": false, "224.0.0.1": false,
	} {
		assert.Equal(t, want, isPublic(netip.MustParseAddr(addr)), addr)
	}
}
