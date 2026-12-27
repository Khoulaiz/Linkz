//go:build darwin || linux

package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func upgradeRequest(t *testing.T) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://localhost:8888/upgrade", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "http://localhost:8888")
	r.Header.Set("X-Linkz-Upgrade", "1")
	return r
}

func TestUpgradeAccess(t *testing.T) {
	h := upgradeHandler(installation{Kind: "homebrew", brew: filepath.Join(t.TempDir(), "missing")}, discardLogger())
	for _, tc := range []struct {
		name   string
		change func(*http.Request)
	}{
		{"remote", func(r *http.Request) { r.RemoteAddr = "192.0.2.1:1234" }},
		{"external host", func(r *http.Request) { r.Host = "example.org"; r.Header.Set("Origin", "http://example.org") }},
		{"proxy", func(r *http.Request) { r.Header.Set("X-Forwarded-For", "192.0.2.1") }},
		{"foreign origin", func(r *http.Request) { r.Header.Set("Origin", "http://localhost:9999") }},
		{"missing origin", func(r *http.Request) { r.Header.Del("Origin") }},
		{"missing header", func(r *http.Request) { r.Header.Del("X-Linkz-Upgrade") }},
		{"read only", func(r *http.Request) { *r = *r.WithContext(context.WithValue(r.Context(), canWriteKey{}, false)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := upgradeRequest(t)
			tc.change(r)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			assert.Equal(t, http.StatusForbidden, w.Code)
		})
	}
	w := httptest.NewRecorder()
	NewHandler(&fakeBookmarks{}, testUI, "dev", nil, discardLogger()).ServeHTTP(w, upgradeRequest(t))
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestHomebrewUpgrade(t *testing.T) {
	t.Setenv("INVOCATION_ID", "")
	for _, tc := range []struct {
		name, fail, want string
		status           int
	}{
		{"success", "", "update\nupgrade --cask linkz\n", http.StatusOK},
		{"update fails", "update", "update\n", http.StatusInternalServerError},
		{"upgrade fails", "upgrade", "update\nupgrade --cask linkz\n", http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("FAIL", tc.fail)
			brew := filepath.Join(t.TempDir(), "brew")
			require.NoError(t, os.WriteFile(brew, []byte(`#!/bin/sh
echo "$*" >> "$0.log"
[ "$1" != "$FAIL" ]
`), 0700))
			h := upgradeHandler(installation{Kind: "homebrew", brew: brew}, discardLogger())
			w := httptest.NewRecorder()
			h.ServeHTTP(w, upgradeRequest(t))
			assert.Equal(t, tc.status, w.Code)
			got, err := os.ReadFile(brew + ".log")
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(got))
		})
	}
}

func TestConcurrentUpgrade(t *testing.T) {
	t.Setenv("INVOCATION_ID", "")
	brew := filepath.Join(t.TempDir(), "brew")
	require.NoError(t, os.WriteFile(brew, []byte(`#!/bin/sh
touch "$0.ready"
for i in 1 2 3 4 5; do
  if [ -f "$0.done" ]; then
    [ "$1" != upgrade ] || touch "$0.finished"
    exit 0
  fi
  sleep 1
done
exit 1
`), 0700))
	h := upgradeHandler(installation{Kind: "homebrew", brew: brew}, discardLogger())
	done := make(chan int, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := upgradeRequest(t).WithContext(ctx)
	// The fake brew exits after five seconds even if the second request fails.
	go func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		done <- w.Code
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(brew + ".ready"); return err == nil }, 3*time.Second, 10*time.Millisecond)
	cancel()
	require.Equal(t, http.StatusAccepted, <-done)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, upgradeRequest(t))
	assert.Equal(t, http.StatusConflict, w.Code)
	require.NoError(t, os.WriteFile(brew+".done", nil, 0600))
	require.Eventually(t, func() bool { _, err := os.Stat(brew + ".finished"); return err == nil }, 3*time.Second, 10*time.Millisecond)
}
