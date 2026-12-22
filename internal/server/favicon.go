package server

import (
	"context"
	"log/slog"
	"net/http"

	"linkz/internal/favicon"
)

// FaviconPath is where NewFaviconHandler serves the icons.
const FaviconPath = "/favicon"

// Favicons finds the icons of web sites; see favicon.Finder.
type Favicons interface {
	// Get returns the icon of the site link belongs to, nil if it has none.
	// It does not wait: done is false while the icon is being looked up.
	Get(ctx context.Context, link string) (icon *favicon.Icon, done bool)
}

// URLs tells which URLs are bookmarked.
type URLs interface {
	HasURL(url string) bool
}

// NewFaviconHandler returns the handler for FaviconPath. It is safe for
// concurrent use as long as bookmarks and icons are.
func NewFaviconHandler(bookmarks URLs, icons Favicons, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	// GET /favicon?url=... responds with the icon of the site a bookmark
	// leads to. It answers at once, so slow sites don't use up the few
	// connections a browser opens: 202 means ask again later, 204 that there
	// is no icon, and 404 that url is not bookmarked.
	mux.HandleFunc("GET "+FaviconPath, func(w http.ResponseWriter, r *http.Request) {
		// Other sites must not find out what is bookmarked by loading icons.
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "not available to other sites"}, logger)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		link := r.URL.Query().Get("url")
		// Only bookmarks, so nobody can make the server call any address.
		if !bookmarks.HasURL(link) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not a bookmark"}, logger)
			return
		}
		icon, done := icons.Get(r.Context(), link)
		if !done {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if icon == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.Header().Set("Content-Type", icon.Type)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// An SVG opened as a page must not run scripts as part of Linkz.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
		if _, err := w.Write(icon.Data); err != nil {
			logger.Debug("write favicon response", "err", err) // the page was left
		}
	})
	return mux
}
