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
func wait(t *testing.T, f *Finder, link string, dark bool) *Icon {
	t.Helper()
	var icon *Icon
	require.Eventually(t, func() (done bool) {
		icon, done = f.Get(t.Context(), link, dark)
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
		{"favicon.ico", map[string]string{"/favicon.ico": "image/x-icon|" + png}, &Icon{Type: "image/png", Data: []byte(png)}},
		{"a page instead of the icon", map[string]string{
			"/favicon.ico": "text/html|<html>",
			"/":            `text/html|<link rel="icon" href="/i.png">`,
			"/i.png":       "image/png|" + png,
		}, &Icon{Type: "image/png", Data: []byte(png)}},
		{"svg", map[string]string{
			"/":      `text/html|<link rel=icon href=i.svg>`,
			"/i.svg": "image/svg+xml; charset=utf-8|" + svg,
		}, &Icon{Type: "image/svg+xml", Data: []byte(svg)}},
		{"second link works", map[string]string{
			"/":      `text/html|<link rel="icon" href="/gone.png"><link rel="apple-touch-icon" href="/i.png">`,
			"/i.png": "image/png|" + png,
		}, &Icon{Type: "image/png", Data: []byte(png)}},
		{"no icon", map[string]string{"/": "text/html|<html>"}, nil},
		{"too large", map[string]string{"/favicon.ico": "image/png|" + png + strings.Repeat("x", maxIcon)}, nil},
		{"link into the local network", map[string]string{"/": `text/html|<link rel="icon" href="` + otherHost + `/i.png">`}, nil},
		{"redirect into the local network", map[string]string{"/favicon.ico": "redirect|" + otherHost + "/i.png"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := site(t, tc.files)
			assert.Equal(t, tc.want, wait(t, New(slog.New(slog.DiscardHandler)), srv.URL+"/some/page?q=1", false))
		})
	}
}

func TestFinderGetNotAWebSite(t *testing.T) {
	f := New(slog.New(slog.DiscardHandler))
	for _, link := range []string{"", "mailto:a@example.com", "javascript:alert(1)", "file:///etc/passwd", "https://", "http://[bad"} {
		icon, done := f.Get(t.Context(), link, false)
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
		_, done := f.Get(t.Context(), srv.URL+"/a", false)
		assert.False(t, done, "pending while the site does not answer")
	}
	close(release)
	require.NotNil(t, wait(t, f, srv.URL+"/b", true), "another page of the same site")
	assert.EqualValues(t, 2, requests.Load(), "the page and the icon")

	// An expired result is looked up again.
	f.mu.Lock()
	for k, r := range f.sites {
		r.expires = time.Now().Add(-time.Second)
		f.sites[k] = r
	}
	f.mu.Unlock()
	require.NotNil(t, wait(t, f, srv.URL, false))
	assert.EqualValues(t, 4, requests.Load())
}

func TestFinderGetByTheme(t *testing.T) {
	const (
		darkLink  = `<link rel="icon" media="(prefers-color-scheme: dark)" href="/dark.png">`
		lightLink = `<link rel="icon" media="(prefers-color-scheme: light)" href="/light.png">`
		plainLink = `<link rel="icon" href="/plain.png">`
	)
	icon := func(name string) *Icon {
		return &Icon{Type: "image/png", Data: []byte(png + name), Dark: name == "dark"}
	}
	for _, tc := range []struct {
		name        string
		page        string
		ico         bool // the site has a /favicon.ico
		light, dark *Icon
	}{
		{"both", darkLink + lightLink, true, icon("light"), icon("dark")},
		{"dark and favicon.ico", darkLink, true, icon("ico"), icon("dark")},
		{"dark and a plain one", plainLink + darkLink, false, icon("plain"), icon("dark")},
		{"only light", lightLink, false, icon("light"), icon("light")},
		{"only dark", darkLink, false, nil, icon("dark")},
		{"no theme", plainLink, true, icon("ico"), icon("ico")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"/": "text/html|" + tc.page}
			for _, name := range []string{"dark", "light", "plain"} {
				files["/"+name+".png"] = "image/png|" + png + name
			}
			if tc.ico {
				files["/favicon.ico"] = "image/png|" + png + "ico"
			}
			srv := site(t, files)
			f := New(slog.New(slog.DiscardHandler))
			assert.Equal(t, tc.light, wait(t, f, srv.URL, false), "light")
			got, done := f.Get(t.Context(), srv.URL, true)
			assert.True(t, done, "one lookup finds both")
			assert.Equal(t, tc.dark, got, "dark")
		})
	}
}

func TestIconLinks(t *testing.T) {
	base, err := url.Parse("https://example.com/de/")
	require.NoError(t, err)
	page := `<head><LINK data-default-icon="x.webp" rel="apple-touch-icon" href="touch.png">
		<link rel="stylesheet" href="a.css"><link rel="mask-icon" href="mask.svg">
		<link rel="icon" href="data:image/png;base64,AAAA"><link rel="icon">
		<link rel="icon" sizes="192x192" href="/192.png"><link rel="icon" sizes="16x16" href="/16.png">
		<link data-default-icon="x.ico" rel='SHORTCUT ICON' href='//cdn.example/i.ico?a=1&amp;b=2'/>
		<link href=/i.svg rel=icon sizes=any>
		<link rel="icon noopener" sizes="16x16" media="(prefers-color-scheme: dark)" href="/dark/16.png">
		<link rel="icon noopener" sizes="32x32" media="(prefers-color-scheme:dark)" href="/dark/32@2x.png">`
	var got []string
	for _, l := range iconLinks([]byte(page), base) {
		got = append(got, strings.TrimSpace(l.theme+" "+l.url.String()))
	}
	assert.Equal(t, []string{
		"https://cdn.example/i.ico?a=1&b=2",
		"https://example.com/i.svg",
		"dark https://example.com/dark/32@2x.png",
		"https://example.com/192.png",
		"https://example.com/16.png",
		"dark https://example.com/dark/16.png",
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
