package server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdate(t *testing.T) {
	for _, tc := range []struct {
		name, password, write, current, want, failure string
	}{
		{"open", "", "", "1.2.2 (abc)", "is running", ""},
		{"admin hashed", DigestPassword(ReadUser, "read"), DigestPassword(WriteUser, "write"), "1.2.2", "is running", ""},
		{"admin", "read", "write", "1.2.2", "is running", ""},
		{"admin current", "", "", "1.2.3", "up to date", ""},
		{"admin incorrect", "", "", "1.2.2", "", "Admin password"},
		{"password", "read", "", "1.2.2", "is running", ""},
		{"write password only", "", "write", "1.2.2", "is running", ""},
		{"both", "read", "write", "1.2.2", "is running", ""},
		{"up to date", "", "", "1.2.3", "up to date", ""},
		{"newer", "", "", "1.3.0", "up to date", ""},
		{"incorrect password", "read", "wrong", "1.2.2", "", "access denied"},
		{"incorrect write password", "", "wrong", "1.2.2", "", "local write access"},
		{"installation failed", "", "", "1.2.2", "", "Could not install"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			var admin *upgradeAdmin
			if tc.name == "admin hashed" {
				value, err := AdminPassword("test-ä")
				require.NoError(t, err)
				admin = newUpgradeAdmin(value)
			} else if strings.HasPrefix(tc.name, "admin") {
				admin = newUpgradeAdmin("test-ä")
			}
			mux := http.NewServeMux()
			mux.HandleFunc("GET /access", func(w http.ResponseWriter, r *http.Request) {
				if !localWriter(r) {
					writeJSON(w, http.StatusOK, map[string]string{"version": tc.current}, discardLogger())
					return
				}
				version := tc.current
				if calls.Load() > 0 {
					version = "1.2.3 (def)"
				}
				install := installation{Kind: "standalone"}
				if admin != nil {
					install.AdminChallenge = admin.challenge()
					install.AdminSalt = admin.salt
				}
				writeJSON(w, http.StatusOK, updateAccess{Version: version, Installation: install}, discardLogger())
			})
			mux.HandleFunc("POST /upgrade", upgradeHandler(installation{admin: admin, direct: func(ctx context.Context, tag string) error {
				calls.Add(1)
				assert.Equal(t, "v1.2.3", tag)
				if tc.failure != "" {
					return fmt.Errorf("installation failed")
				}
				return nil
			}}, discardLogger()))
			write := tc.write
			if write == "wrong" {
				write = "correct"
			}
			srv := httptest.NewServer(DigestAuth(tc.password, write, discardLogger())(mux))
			defer srv.Close()
			port := uint16(srv.Listener.Addr().(*net.TCPAddr).Port)
			prompted := false
			prompt := func() ([]byte, error) {
				prompted = true
				if tc.name == "admin incorrect" {
					return []byte("wrong"), nil
				}
				return []byte("test-ä"), nil
			}
			message, err := update(t.Context(), port, tc.password, tc.write, prompt, releaseTestClient(t, nil, ""))
			assert.Equal(t, tc.name == "admin" || tc.name == "admin hashed" || tc.name == "admin incorrect", prompted)
			if tc.failure != "" {
				require.ErrorContains(t, err, tc.failure)
			} else {
				require.NoError(t, err)
				assert.Contains(t, message, tc.want)
			}
			if tc.want == "is running" || tc.name == "installation failed" {
				assert.EqualValues(t, 1, calls.Load())
			} else {
				assert.Zero(t, calls.Load())
			}
		})
	}
}
