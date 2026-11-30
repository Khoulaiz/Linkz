package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLocalhostOnly(t *testing.T) {
	tests := []struct {
		host string
		want int
	}{
		{host: "localhost", want: http.StatusOK},
		{host: "localhost:8888", want: http.StatusOK},
		{host: "LocalHost:8888", want: http.StatusOK},
		{host: "127.0.0.1", want: http.StatusOK},
		{host: "127.0.0.1:8888", want: http.StatusOK},
		{host: "[::1]", want: http.StatusOK},
		{host: "[::1]:8888", want: http.StatusOK},
		{host: "", want: http.StatusForbidden},
		{host: "evil.example", want: http.StatusForbidden},
		{host: "evil.example:8888", want: http.StatusForbidden},
		{host: "localhost.evil.example", want: http.StatusForbidden},
		{host: "127.0.0.2:8888", want: http.StatusForbidden},
		{host: "0.0.0.0:8888", want: http.StatusForbidden},
		{host: "192.168.1.5:8888", want: http.StatusForbidden},
		{host: "[::2]:8888", want: http.StatusForbidden},
	}

	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h := LocalhostOnly(discardLogger())(ok)
	for _, tc := range tests {
		t.Run(tc.host, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/data", nil)
			req.Host = tc.host
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.want, rec.Code)
			if tc.want == http.StatusForbidden {
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				assert.JSONEq(t, `{"error":"forbidden host"}`, rec.Body.String())
			}
		})
	}
}
