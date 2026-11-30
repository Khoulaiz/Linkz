// Package server implements the linkz HTTP server.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const (
	// ShutdownTimeout bounds how long Serve waits for in-flight requests
	// to finish after its context is cancelled.
	ShutdownTimeout = 5 * time.Second

	readHeaderTimeout = 10 * time.Second
)

// UIPath is the URL path prefix under which the frontend is served.
const UIPath = "/ui"

// Status describes where the served data comes from. It is returned as JSON
// by GET /status.
type Status struct {
	// ConfigFile is the absolute path of the config file that was read, or
	// empty when no config file was used.
	ConfigFile string `json:"config_file,omitempty"`
	// LinkzFile is the absolute path of the served linkz file.
	LinkzFile string `json:"linkz_file"`
	// LinkzFileModifiedAt is the modification time of the linkz file when
	// it was loaded.
	LinkzFileModifiedAt time.Time `json:"linkz_file_modified_at"`
}

// NewHandler returns the linkz HTTP handler. status is returned by
// GET /status, data is the JSON document returned by GET /data, and ui holds
// the frontend files served under UIPath. data must not be modified
// afterwards. The returned handler is safe for concurrent use as long as ui
// is.
func NewHandler(status Status, data []byte, ui fs.FS, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	// GET /status responds with the config and linkz file locations as JSON.
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		body, err := json.Marshal(status)
		if err != nil {
			logger.Error("encode status", "err", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			if _, err := io.WriteString(w, `{"error":"encode status"}`); err != nil {
				logger.Error("write status error response", "err", err)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(body); err != nil {
			logger.Error("write status response", "err", err)
		}
	})

	// GET /data responds with the parsed linkz file as JSON.
	mux.HandleFunc("GET /data", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(data); err != nil {
			logger.Error("write data response", "err", err)
		}
	})

	// GET /ui/ serves the frontend files; GET /ui redirects to /ui/.
	mux.Handle("GET "+UIPath+"/", http.StripPrefix(UIPath, http.FileServerFS(ui)))

	return mux
}

// Serve serves handler on ln until ctx is cancelled, then shuts the server
// down gracefully: it stops accepting connections and waits up to
// ShutdownTimeout for in-flight requests to complete. Serve closes ln and
// returns nil after a clean shutdown.
func Serve(ctx context.Context, ln net.Listener, handler http.Handler, logger *slog.Logger) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	errCh := make(chan error, 1)
	// This goroutine ends when srv.Serve returns: after srv.Shutdown below,
	// or earlier on a listener error. errCh is buffered so it never blocks.
	go func() {
		errCh <- srv.Serve(ln)
	}()

	logger.Info("server listening", "addr", ln.Addr().String())

	select {
	case err := <-errCh:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	logger.Info("shutting down server")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	logger.Info("server stopped")
	return nil
}
