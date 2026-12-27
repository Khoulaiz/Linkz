package server

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func releaseTestClient(t *testing.T, data []byte, digest string) *http.Client {
	t.Helper()
	return &http.Client{Transport: releaseTransport(func(r *http.Request) (*http.Response, error) {
		body := data
		switch r.URL.String() {
		case latestURL:
			body = fmt.Appendf(nil, `{"tag_name":"v1.2.3","assets":[{"name":"test.tar.gz","digest":%q}]}`, digest)
		case "https://github.com/Khoulaiz/Linkz/releases/download/v1.2.3/test.tar.gz":
		default:
			t.Fatalf("unexpected URL %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
}

func TestReleaseArchive(t *testing.T) {
	data := []byte("archive")
	good := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	for _, tc := range []struct {
		tag, digest, failure string
	}{
		{"v1.2.3", good, ""},
		{"v1.2.2", good, "newer stable"},
		{"v1.1.0", good, "newer stable"},
		{"v1.3.0-beta", good, "newer stable"},
		{"v1.3.0", good, "no longer"},
		{"v1.2.3", "", "missing"},
		{"v1.2.3", "sha256:wrong", "mismatch"},
	} {
		t.Run(tc.tag+tc.failure, func(t *testing.T) {
			got, err := releaseArchive(t.Context(), releaseTestClient(t, data, tc.digest), "1.2.2 (abc)", tc.tag, "test.tar.gz")
			if tc.failure != "" {
				require.ErrorContains(t, err, tc.failure)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, data, got)
		})
	}
}

func TestUnpackWindows(t *testing.T) {
	var buf, dst bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range []string{"install/Linkz.exe", "Linkz.exe"} {
		f, err := z.Create(name)
		require.NoError(t, err)
		_, err = io.WriteString(f, name)
		require.NoError(t, err)
	}
	require.NoError(t, z.Close())
	require.NoError(t, unpackExecutable(buf.Bytes(), true, &dst))
	assert.Equal(t, "Linkz.exe", dst.String())
}

func TestStandaloneInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the staged executable")
	}
	for _, tc := range []struct{ name, entry, build, failure string }{
		{"valid", "Linkz", "1.2.3", ""},
		{"wrong version", "Linkz", "1.2.1", "unexpected Linkz build"},
		{"nested", "extra/Linkz", "1.2.3", "missing Linkz executable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := []byte("#!/bin/sh\n[ \"$1\" = -version ] && echo '" + tc.build + " (abc)'\n")
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			tw := tar.NewWriter(gz)
			require.NoError(t, tw.WriteHeader(&tar.Header{Name: tc.entry, Size: int64(len(script)), Mode: 0755}))
			_, err := tw.Write(script)
			require.NoError(t, err)
			require.NoError(t, tw.Close())
			require.NoError(t, gz.Close())

			exe := filepath.Join(t.TempDir(), "Linkz")
			require.NoError(t, os.WriteFile(exe, []byte("original"), 0700))
			current, err := os.Stat(exe)
			require.NoError(t, err)
			client := releaseTestClient(t, buf.Bytes(), fmt.Sprintf("sha256:%x", sha256.Sum256(buf.Bytes())))
			err = installRelease(t.Context(), client, exe, current, "1.2.2", "v1.2.3", "test.tar.gz")
			want := script
			if tc.failure != "" {
				require.ErrorContains(t, err, tc.failure)
				want = []byte("original")
			} else {
				require.NoError(t, err)
			}
			got, err := os.ReadFile(exe)
			require.NoError(t, err)
			assert.Equal(t, want, got)
			files, err := os.ReadDir(filepath.Dir(exe))
			require.NoError(t, err)
			assert.Len(t, files, 1)
		})
	}
}

func TestStandaloneUpgradeLocalOnly(t *testing.T) {
	calls := 0
	h := upgradeHandler(installation{Kind: "standalone", direct: func(ctx context.Context, tag string) error {
		calls++
		assert.Equal(t, "v1.2.3", tag)
		return nil
	}}, discardLogger())
	for _, tc := range []struct {
		remote string
		status int
	}{
		{"192.0.2.1:8080", http.StatusForbidden},
		{"127.0.0.1:8080", http.StatusAccepted},
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://localhost:8888/upgrade", nil)
		r.RemoteAddr = tc.remote
		r.Header.Set("Origin", "http://localhost:8888")
		r.Header.Set("X-Linkz-Upgrade", "1")
		r.Header.Set("X-Linkz-Release", "v1.2.3")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		assert.Equal(t, tc.status, w.Code)
	}
	assert.Equal(t, 1, calls)
}

func TestRemoteUpgrade(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*http.Request)
		want   int
	}{
		{"intranet", nil, http.StatusAccepted},
		{"HTTPS proxy", func(r *http.Request) {
			r.Host = "linkz.example.org"
			r.Header.Set("Origin", "https://linkz.example.org")
			r.Header.Set("X-Forwarded-Proto", "https")
			r.Header.Set("X-Forwarded-For", "192.0.2.3")
		}, http.StatusAccepted},
		{"proxy rewrites host", func(r *http.Request) {
			r.Header.Set("Origin", "https://linkz.example.org")
			r.Header.Set("X-Forwarded-Proto", "https")
			r.Header.Set("X-Forwarded-Host", "linkz.example.org")
			r.Header.Set("Sec-Fetch-Site", "same-origin")
		}, http.StatusAccepted},
		{"read only", func(r *http.Request) { *r = *r.WithContext(context.WithValue(r.Context(), canWriteKey{}, false)) }, http.StatusForbidden},
		{"wrong origin", func(r *http.Request) { r.Header.Set("Origin", "http://other:8888") }, http.StatusForbidden},
		{"missing origin", func(r *http.Request) { r.Header.Del("Origin") }, http.StatusForbidden},
		{"duplicate origin", func(r *http.Request) { r.Header.Add("Origin", "http://other:8888") }, http.StatusForbidden},
		{"missing header", func(r *http.Request) { r.Header.Del("X-Linkz-Upgrade") }, http.StatusForbidden},
		{"cross site", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, http.StatusForbidden},
		{"wrong scheme", func(r *http.Request) { r.Header.Set("X-Forwarded-Proto", "https") }, http.StatusForbidden},
		{"forwarded host alone", func(r *http.Request) {
			r.Header.Set("Origin", "https://other")
			r.Header.Set("X-Forwarded-Host", "other")
			r.Header.Set("X-Forwarded-Proto", "https")
		}, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			h := upgradeHandler(installation{RemoteUpdates: true, direct: func(ctx context.Context, tag string) error {
				called = true
				assert.Equal(t, "v1.2.3", tag)
				return nil
			}}, discardLogger())
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://server:8888/upgrade", nil)
			r.Header.Set("Origin", "http://server:8888")
			r.Header.Set("X-Linkz-Upgrade", "1")
			r.Header.Set("X-Linkz-Release", "v1.2.3")
			if tc.change != nil {
				tc.change(r)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			assert.Equal(t, tc.want, w.Code)
			assert.Equal(t, tc.want == http.StatusAccepted, called)
		})
	}
}

func TestUpgradeAdmin(t *testing.T) {
	// Shared with the browser test to check UTF-8 and base64url encoding.
	assert.Equal(t, "q1ke1v5KtEofNbfCP6ZvQgGcoav7KWZ_vuIIOIVB5NQ", adminProof([]byte("test-ä"), "example-challenge", "v1.2.3"))
	assert.Nil(t, newUpgradeAdmin(""))
	admin := newUpgradeAdmin("secret")
	challenge := admin.challenge()
	expired := makeNonce(admin.key, time.Now().Add(-2*NonceLifetime))
	calls := 0
	h := upgradeHandler(installation{RemoteUpdates: true, admin: admin, direct: func(context.Context, string) error {
		calls++
		return nil
	}}, discardLogger())
	for _, tc := range []struct {
		name, nonce, password, tag string
		want                       int
	}{
		{"missing", "", "", "", 403},
		{"incorrect", challenge, "incorrect", "v1.2.3", 403},
		{"expired", expired, "secret", "v1.2.3", 403},
		{"different release", challenge, "secret", "v1.2.4", 403},
		{"accepted", challenge, "secret", "v1.2.3", 202},
		{"already consumed", challenge, "secret", "v1.2.3", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://server:8888/upgrade", nil)
			r.Header.Set("Origin", "http://server:8888")
			r.Header.Set("X-Linkz-Upgrade", "1")
			r.Header.Set("X-Linkz-Release", "v1.2.3")
			if tc.nonce != "" {
				r.Header.Set("X-Linkz-Challenge", tc.nonce)
				r.Header.Set("X-Linkz-Proof", adminProof([]byte(tc.password), tc.nonce, tc.tag))
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			assert.Equal(t, tc.want, w.Code)
		})
	}
	assert.Equal(t, 1, calls)
}
