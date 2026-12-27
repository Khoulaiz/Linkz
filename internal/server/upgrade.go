package server

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

func localWriter(r *http.Request) bool {
	return CanWrite(r.Context()) && isLocalHost(r.Host) && isLocalHost(r.RemoteAddr) &&
		r.Header.Get("Forwarded") == "" && r.Header.Get("X-Forwarded-For") == "" && r.Header.Get("X-Forwarded-Host") == ""
}

// POST /upgrade uses the installation detected at startup.
func upgradeHandler(install installation, logger *slog.Logger) http.HandlerFunc {
	var mu sync.Mutex // Only one upgrade may run at a time.
	return func(w http.ResponseWriter, r *http.Request) {
		if (install.brew == "" && install.direct == nil) || !localWriter(r) || r.Header.Get("Origin") != "http://"+r.Host ||
			r.Header.Get("X-Linkz-Upgrade") != "1" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Upgrade requires local write access to a supported installation."}, logger)
			return
		}
		if !mu.TryLock() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "An upgrade is already running."}, logger)
			return
		}
		if install.direct != nil {
			defer mu.Unlock()
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
			defer cancel()
			if err := install.direct(ctx, r.Header.Get("X-Linkz-Release")); err != nil {
				logger.Error("upgrade standalone Linkz", "err", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not install Linkz. Check the server log or download the archive manually."}, logger)
				return
			}
			writeJSON(w, http.StatusAccepted, map[string]bool{"finished": false}, logger)
			return
		}
		// The cask waits for Linkz to stop. Release the HTTP request on shutdown
		// without killing Homebrew. The worker exits on completion or timeout.
		done := make(chan error, 1)
		parent := context.WithoutCancel(r.Context())
		go func() {
			defer mu.Unlock()
			ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
			defer cancel()
			err := upgradeHomebrew(ctx, install.brew)
			if err != nil {
				logger.Error("upgrade Linkz", "err", err)
			}
			done <- err
		}()
		select {
		case <-r.Context().Done():
			writeJSON(w, http.StatusAccepted, map[string]bool{"finished": false}, logger)
		case err := <-done:
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Homebrew failed. Run the command in a terminal on the server for details."}, logger)
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"finished": true}, logger)
		}
	}
}
