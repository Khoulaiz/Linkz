package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// upgradeAdmin shares a short-lived challenge between /access and /upgrade.
// Rotate the signing key on acceptance so a proof cannot start another update.
type upgradeAdmin struct {
	password []byte
	salt     string
	mu       sync.Mutex // protects key during challenge generation and consumption
	key      []byte
}

func newUpgradeAdmin(password string) *upgradeAdmin {
	if password == "" {
		return nil
	}
	salt, key, err := parseAdmin(password)
	if err != nil {
		// Configuration parsing normally rejects this. Fail closed for other callers.
		return &upgradeAdmin{}
	}
	return &upgradeAdmin{salt: salt, password: key, key: []byte(rand.Text())}
}

func (a *upgradeAdmin) challenge() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return makeNonce(a.key, time.Now())
}

func adminProof(password []byte, challenge, release string) string {
	return nonceMAC(password, "Linkz upgrade\n"+challenge+"\n"+release)
}

func (a *upgradeAdmin) approve(r *http.Request) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	challenge := r.Header.Get("X-Linkz-Challenge")
	valid, expired := checkNonce(a.key, challenge, time.Now())
	if !valid || expired || len(a.password) == 0 {
		return false
	}
	want := adminProof(a.password, challenge, r.Header.Get("X-Linkz-Release"))
	if !hmac.Equal([]byte(want), []byte(r.Header.Get("X-Linkz-Proof"))) {
		return false
	}
	a.key = []byte(rand.Text())
	return true
}

func localWriter(r *http.Request) bool {
	return CanWrite(r.Context()) && isLocalHost(r.Host) && isLocalHost(r.RemoteAddr) &&
		r.Header.Get("Forwarded") == "" && r.Header.Get("X-Forwarded-For") == "" && r.Header.Get("X-Forwarded-Host") == "" &&
		r.Header.Get("X-Forwarded-Proto") == ""
}

func (i installation) canUpgrade(r *http.Request) bool {
	if i.RemoteUpdates {
		return CanWrite(r.Context())
	}
	return localWriter(r)
}

// Require the browser's exact origin and the explicit upgrade header. A TLS
// proxy may forward the public scheme while connecting to Linkz over HTTP.
func (i installation) validUpgradeOrigin(r *http.Request) bool {
	if len(r.Header.Values("Origin")) != 1 || r.Header.Get("X-Linkz-Upgrade") != "1" {
		return false
	}
	site := r.Header.Get("Sec-Fetch-Site")
	if len(r.Header.Values("Sec-Fetch-Site")) > 1 || (site != "" && site != "same-origin") {
		return false
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if i.RemoteUpdates && r.Header.Get("X-Forwarded-Proto") != "" {
		scheme = r.Header.Get("X-Forwarded-Proto")
		if len(r.Header.Values("X-Forwarded-Proto")) != 1 || (scheme != "http" && scheme != "https") {
			return false
		}
	}
	origin := r.Header.Get("Origin")
	if origin == scheme+"://"+r.Host {
		return true
	}
	// A proxy that rewrites Host must also preserve the browser's same-origin evidence.
	host := r.Header.Get("X-Forwarded-Host")
	return i.RemoteUpdates && site == "same-origin" && scheme == "https" && host != "" &&
		len(r.Header.Values("X-Forwarded-Host")) == 1 && origin == "https://"+host
}

// POST /upgrade uses the installation detected at startup.
func upgradeHandler(install installation, logger *slog.Logger) http.HandlerFunc {
	var mu sync.Mutex // Only one upgrade may run at a time.
	return func(w http.ResponseWriter, r *http.Request) {
		if (install.brew == "" && install.direct == nil) || !install.canUpgrade(r) || !install.validUpgradeOrigin(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Upgrade requires write access from an allowed origin on a supported installation."}, logger)
			return
		}
		if !mu.TryLock() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "An upgrade is already running."}, logger)
			return
		}
		if install.admin != nil && !install.admin.approve(r) {
			mu.Unlock()
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Admin password incorrect or challenge expired. Try again."}, logger)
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
