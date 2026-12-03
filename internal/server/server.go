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
	"path"
	"strings"
	"sync"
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

// UIFallback is the frontend page served for UI paths without a file of
// their own, such as the client-side route /ui/<folder id>.
const UIFallback = "200.html"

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

	// GET /ui/ serves the frontend files, and UIFallback for client-side
	// routes; GET /ui redirects to /ui/.
	mux.Handle("GET "+UIPath+"/", http.StripPrefix(UIPath, uiHandler(ui)))

	return mux
}

// uiHandler serves the files in ui. Paths without a file extension that
// do not exist get UIFallback, so the frontend can handle its own routes;
// missing assets (with an extension) still get 404.
func uiHandler(ui fs.FS) http.Handler {
	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" && path.Ext(name) == "" {
			if _, err := fs.Stat(ui, name); errors.Is(err, fs.ErrNotExist) {
				http.ServeFileFS(w, r, ui, UIFallback)
				return
			}
		}
		files.ServeHTTP(w, r)
	})
}

// Serve serves handler on ln until ctx is cancelled, then shuts the server
// down gracefully: it stops accepting connections, closes connections that
// have not sent a request yet, and waits up to ShutdownTimeout for in-flight
// requests to complete. Serve closes ln and returns nil after a clean
// shutdown.
func Serve(ctx context.Context, ln net.Listener, handler http.Handler, logger *slog.Logger) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	// Browsers open connections ahead of time and may never use them.
	// http.Server.Shutdown counts such connections as active for 5 seconds,
	// so they are closed explicitly once shutdown has closed the listener.
	var (
		mu sync.Mutex // guards unused
		// unused holds connections that have not sent a request yet.
		unused = make(map[net.Conn]struct{})
	)
	srv.ConnState = func(c net.Conn, state http.ConnState) {
		mu.Lock()
		defer mu.Unlock()
		if state == http.StateNew {
			unused[c] = struct{}{}
		} else {
			delete(unused, c)
		}
	}
	srv.RegisterOnShutdown(func() {
		mu.Lock()
		defer mu.Unlock()
		for c := range unused {
			if err := c.Close(); err != nil {
				logger.Debug("close unused connection", "err", err)
			}
		}
	})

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
