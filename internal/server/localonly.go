package server

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
)

// LocalhostOnly returns middleware that rejects requests whose Host header
// is not localhost, 127.0.0.1 or [::1] (with or without a port) with
// 403 Forbidden. It protects a server bound to the loopback interface
// against DNS rebinding, where a web page points its own domain at 127.0.0.1
// to read local data. The returned handlers are safe for concurrent use if
// next is.
func LocalhostOnly(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isLocalHost(r.Host) {
				logger.Warn("rejected request for non-local host", "host", r.Host, "remote", r.RemoteAddr)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				if _, err := io.WriteString(w, `{"error":"forbidden host"}`); err != nil {
					logger.Error("write forbidden response", "err", err)
				}
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// isLocalHost reports whether host, a Host header value, names the local
// machine via localhost, 127.0.0.1 or [::1], optionally followed by a port.
func isLocalHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	return strings.EqualFold(host, "localhost") || host == "127.0.0.1" || host == "::1"
}
