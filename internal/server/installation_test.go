package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestInstallationFor(t *testing.T) {
	for _, tc := range []struct {
		path, version, platform, arch string
		want                          installation
	}{
		{"/opt/homebrew/Caskroom/linkz/0.4.2/Linkz", "0.4.2 (abcd)", "darwin", "arm64", installation{Kind: "homebrew", brew: "/opt/homebrew/bin/brew"}},
		{"/custom/Caskroom/linkz/1.0.0/Linkz", "1.0.0", "linux", "amd64", installation{Kind: "homebrew", brew: "/custom/bin/brew"}},
		{"/opt/homebrew/Cellar/linkz/1.0.0/bin/Linkz", "1.0.0", "darwin", "arm64", installation{Kind: "unknown"}},
		{"/custom/Caskroom/linkz/1.0.0/bin/Linkz", "1.0.0", "linux", "amd64", installation{Kind: "unknown"}},
		{"/bin/Linkz", "dev (abc)", "linux", "amd64", installation{Kind: "development"}},
		{"/bin/Linkz", "0.5.0-SNAPSHOT-abc", "darwin", "arm64", installation{Kind: "development"}},
		{"/bin/Linkz", "1.0.0", "linux", "amd64", installation{Kind: "standalone", Archive: "Linkz_Linux_x86_64.tar.gz"}},
		{"/bin/Linkz", "1.0.0", "darwin", "arm64", installation{Kind: "standalone", Archive: "Linkz_Darwin_arm64.tar.gz"}},
		{"/bin/Linkz", "1.0.0", "freebsd", "386", installation{Kind: "standalone", Archive: "Linkz_Freebsd_i386.tar.gz"}},
		{"Linkz.exe", "1.0.0", "windows", "amd64", installation{Kind: "standalone", Archive: "Linkz_Windows_x86_64.zip"}},
		{"/bin/Linkz", "1.0.0", "linux", "riscv64", installation{Kind: "unknown"}},
		{"/bin/custom", "1.0.0", "linux", "amd64", installation{Kind: "unknown"}},
	} {
		assert.Equal(t, tc.want, installationFor(tc.path, tc.version, tc.platform, tc.arch), tc.path)
	}
}

func TestInstallationOnlyForLocalWriters(t *testing.T) {
	h := NewHandler(&fakeBookmarks{}, testUI, "dev", nil, discardLogger())
	for _, tc := range []struct {
		host, remote string
		write, want  bool
	}{
		{"localhost:8888", "127.0.0.1:1234", true, true},
		{"[::1]:8888", "[::1]:1234", true, true},
		{"localhost:8888", "127.0.0.1:1234", false, false},
		{"localhost:8888", "192.0.2.1:1234", true, false},
		{"example.com", "127.0.0.1:1234", true, false},
	} {
		ctx := context.WithValue(t.Context(), canWriteKey{}, tc.write)
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/access", nil)
		req.Host, req.RemoteAddr = tc.host, tc.remote
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if tc.want {
			assert.Contains(t, rec.Body.String(), `"installation":{"kind":"development"}`)
		} else {
			assert.NotContains(t, rec.Body.String(), `"installation"`)
		}
	}
}

func TestRemoteInstallationAccess(t *testing.T) {
	h := NewHandler(&fakeBookmarks{}, testUI, "dev", &Updates{AllowRemote: true, AdminPassword: "server-only-secret"}, discardLogger())
	for _, write := range []bool{false, true} {
		ctx := context.WithValue(t.Context(), canWriteKey{}, write)
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, "http://server:8888/access", nil)
		r.Header.Set("X-Forwarded-Host", "linkz.example.org")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.NotContains(t, w.Body.String(), "server-only-secret")
		if write {
			assert.Contains(t, w.Body.String(), `"adminChallenge":"`)
			assert.Contains(t, w.Body.String(), `"remoteUpdates":true`)
		} else {
			assert.NotContains(t, w.Body.String(), `"installation"`)
		}
	}
}
