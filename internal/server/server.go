// Package server implements the linkz HTTP server.
package server

import (
	"context"
	"errors"
	"fmt"
	"io"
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

// NewHandler returns the linkz HTTP handler. greeting is the body returned
// by GET /hello and data is the JSON document returned by GET /data; data
// must not be modified afterwards. The returned handler is safe for
// concurrent use.
func NewHandler(greeting string, data []byte, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	// GET /hello responds with the greeting as plain text.
	mux.HandleFunc("GET /hello", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		if _, err := io.WriteString(w, greeting); err != nil {
			logger.Error("write hello response", "err", err)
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
