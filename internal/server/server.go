// Package server implements the linkz HTTP server.
package server

import (
	"context"
	"errors"
	"fmt"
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

// NewHandler returns the linkz HTTP handler. data is the JSON document
// returned by GET /data, and ui holds
// the frontend files served under UIPath. data must not be modified
// afterwards. The returned handler is safe for concurrent use as long as ui
// is.
func NewHandler(data []byte, ui fs.FS, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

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
