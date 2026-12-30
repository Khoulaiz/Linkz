// Package server implements the linkz HTTP server.
package server

import (
	"context"
	"encoding/json"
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

	"linkz/internal/linkz"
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

// LoginPath asks the browser for the write password (see DigestAuth) and
// then redirects to the UI.
const LoginPath = "/login"

// maxBodySize limits request bodies: room for long URLs and notes.
const maxBodySize = 64 << 10

// ErrConflict is wrapped by Bookmarks errors that a retry with the same
// request cannot fix, such as a linkz file that changed on disk.
var ErrConflict = errors.New("conflict")

// Event tells the frontend about a change of the linkz file on disk. It is
// sent on GET /events as a server-sent event named Type, with the data
// {"message": Message}.
type Event struct {
	Type    string
	Message string
}

const (
	// EventReload asks the frontend to load /data again. It ends an earlier
	// EventWarning.
	EventReload = "reload"
	// EventWarning carries a message the frontend shows as a warning.
	EventWarning = "warning"
)

// BookmarkEdit includes the original fields when the client checks for stale edits.
type BookmarkEdit struct {
	Title             string          `json:"title"`
	Notes             string          `json:"notes"`
	URL               *string         `json:"url"`
	Tags              []string        `json:"tags"`
	ExpireDate        *string         `json:"expireDate"`
	DefaultExpireDays *int            `json:"defaultExpireDays"`
	Original          *linkz.Bookmark `json:"original"`
}

// Bookmarks is the linkz file the handler serves and changes.
type Bookmarks interface {
	// Subscribe returns the events for the frontend until cancel is called.
	Subscribe() (events <-chan Event, cancel func())
	// JSON returns the linkz file as JSON.
	JSON() []byte
	// AddTag adds tag to the bookmark with guid, saves the file and returns
	// the bookmark's tags. See linkz.Bookmark.AddTag for the errors.
	AddTag(guid, tag string) ([]string, error)
	// Move moves the bookmark with guid into the folder with guid folder,
	// or to the top level if folder is "", saves the file and returns it as
	// JSON. See linkz.File.Move for the errors.
	Move(guid, folder string) ([]byte, error)
	// Pin sets whether the bookmark with guid is pinned, saves the file and
	// returns it as JSON. See linkz.Bookmark.SetPinned.
	Pin(guid string, pinned bool) ([]byte, error)
	// Edit sets the title, notes and, unless nil, the URL, the tags, the
	// expireDate and the defaultExpireDays of the bookmark with guid, saves
	// the file and returns it as JSON. See linkz.Bookmark.Edit for the errors.
	Edit(guid string, edit BookmarkEdit) ([]byte, error)
	// AddFolder adds an empty folder to the folder with guid parent, or to
	// the top level if parent is "", saves the file and returns it as JSON.
	// See linkz.File.AddFolder for the errors.
	AddFolder(parent, title, notes string, defaultExpireDays int) ([]byte, error)
	// AddLink adds a bookmark like AddFolder adds a folder. See
	// linkz.File.AddLink for the errors.
	AddLink(parent, title, url, notes string, tags []string, expireDate string) ([]byte, error)
	// Delete removes the bookmark with guid, a folder with all it holds,
	// saves the file and returns it as JSON.
	Delete(guid string) ([]byte, error)
}

// NewHandler returns the linkz HTTP handler. bookmarks is served under
// /data, ui holds the frontend files served under UIPath, and version is the
// version of Linkz, which the UI shows. A nil updates setting disables
// remote upgrades and standalone restarts. The handler is safe for
// concurrent use as long as bookmarks and ui are.
func NewHandler(bookmarks Bookmarks, ui fs.FS, version string, updates *Updates, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	// GET /data responds with the parsed linkz file as JSON.
	mux.HandleFunc("GET /data", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(bookmarks.JSON()); err != nil {
			logger.Error("write data response", "err", err)
		}
	})

	// GET /events streams Events as server-sent events until the client
	// goes away or the server shuts down.
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		events, cancel := bookmarks.Subscribe()
		defer cancel()
		rc := http.NewResponseController(w)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		// A comment line, so the browser knows the stream is open.
		if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
			return
		}
		if err := rc.Flush(); err != nil {
			logger.Error("flush events", "err", err)
			return
		}
		for {
			select {
			case <-r.Context().Done():
				return
			case e := <-events:
				data, err := json.Marshal(map[string]string{"message": e.Message})
				if err != nil {
					logger.Error("encode event", "err", err)
					continue
				}
				if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, data); err != nil {
					return // the client went away
				}
				if err := rc.Flush(); err != nil {
					return
				}
			}
		}
	})

	install, err := detectInstallation(version, updates)
	if err != nil {
		logger.Warn("cannot identify Linkz installation", "err", err)
	}
	mux.HandleFunc("POST /upgrade", upgradeHandler(install, logger))
	// GET /access includes installation instructions only for eligible writers.
	mux.HandleFunc("GET /access", func(w http.ResponseWriter, r *http.Request) {
		access := struct {
			Write         bool          `json:"write"`
			Version       string        `json:"version"`
			WriterVersion int           `json:"writerVersion"`
			Installation  *installation `json:"installation,omitempty"`
		}{Write: CanWrite(r.Context()), Version: version, WriterVersion: linkz.WriterVersion}
		if install.canUpgrade(r) {
			visible := install
			if install.admin != nil {
				visible.AdminChallenge = install.admin.challenge()
				visible.AdminSalt = install.admin.salt
			}
			access.Installation = &visible
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, access, logger)
	})

	// GET /login redirects to the UI page in the query parameter next, or to
	// the UI start page. DigestAuth only lets the write user through.
	mux.HandleFunc("GET "+LoginPath, func(w http.ResponseWriter, r *http.Request) {
		next := r.URL.Query().Get("next")
		// Only UI pages, so the redirect cannot lead to another site.
		if !strings.HasPrefix(next, UIPath+"/") {
			next = UIPath + "/"
		}
		http.Redirect(w, r, next, http.StatusSeeOther)
	})

	// POST /bookmarks/{guid}/tags adds the tag in the body {"tag": "..."} to
	// a bookmark and responds with its tags: {"tags": [...]}.
	mux.HandleFunc("POST /bookmarks/{guid}/tags", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tag string `json:"tag"`
		}
		if !readJSON(w, r, &body, logger) {
			return
		}
		tags, err := bookmarks.AddTag(r.PathValue("guid"), body.Tag)
		if err != nil {
			writeError(w, r, err, logger)
			return
		}
		writeJSON(w, http.StatusOK, map[string][]string{"tags": tags}, logger)
	})

	// POST /bookmarks/{guid}/move moves a bookmark into the folder in the
	// body {"folder": "<guid>"}, or to the top level for "", and responds
	// with the changed linkz file, like GET /data.
	mux.HandleFunc("POST /bookmarks/{guid}/move", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Folder string `json:"folder"`
		}
		if !readJSON(w, r, &body, logger) {
			return
		}
		data, err := bookmarks.Move(r.PathValue("guid"), body.Folder)
		writeFile(w, r, data, err, logger)
	})

	// POST /bookmarks/{guid}/pin pins or unpins a bookmark as the body
	// {"pinned": true|false} says, and responds with the changed linkz file,
	// like GET /data.
	mux.HandleFunc("POST /bookmarks/{guid}/pin", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Pinned bool `json:"pinned"`
		}
		if !readJSON(w, r, &body, logger) {
			return
		}
		data, err := bookmarks.Pin(r.PathValue("guid"), body.Pinned)
		writeFile(w, r, data, err, logger)
	})

	// POST /bookmarks/{guid}/edit sets the title and notes from the body
	// {"title": "...", "notes": "...", "url": "...", "tags": ["..."],
	// "expireDate": "2027-01-31", "defaultExpireDays": 30}, and all but the
	// first two if they are there, and responds with the changed linkz file,
	// like GET /data. An empty expireDate and 0 defaultExpireDays clear them.
	// If original is supplied, changes since opening the editor return 409.
	mux.HandleFunc("POST /bookmarks/{guid}/edit", func(w http.ResponseWriter, r *http.Request) {
		var body BookmarkEdit
		if !readJSON(w, r, &body, logger) {
			return
		}
		data, err := bookmarks.Edit(r.PathValue("guid"), body)
		writeFile(w, r, data, err, logger)
	})

	// POST /folders adds an empty folder from the body {"parent": "<guid>",
	// "title": "...", "notes": "...", "defaultExpireDays": 30}, at the top
	// level for parent "", and responds with the changed linkz file, like GET /data.
	mux.HandleFunc("POST /folders", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Parent            string `json:"parent"`
			Title             string `json:"title"`
			Notes             string `json:"notes"`
			DefaultExpireDays int    `json:"defaultExpireDays"`
		}
		if !readJSON(w, r, &body, logger) {
			return
		}
		data, err := bookmarks.AddFolder(body.Parent, body.Title, body.Notes, body.DefaultExpireDays)
		writeFile(w, r, data, err, logger)
	})

	// POST /bookmarks adds a bookmark from the body {"parent": "<guid>",
	// "title": "...", "url": "...", "notes": "...", "tags": ["..."],
	// "expireDate": "2027-01-31"}, at the top level for parent "", and responds with the changed linkz file, like GET /data.
	mux.HandleFunc("POST /bookmarks", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Parent     string   `json:"parent"`
			Title      string   `json:"title"`
			URL        string   `json:"url"`
			Notes      string   `json:"notes"`
			Tags       []string `json:"tags"`
			ExpireDate string   `json:"expireDate"`
		}
		if !readJSON(w, r, &body, logger) {
			return
		}
		data, err := bookmarks.AddLink(body.Parent, body.Title, body.URL, body.Notes, body.Tags, body.ExpireDate)
		writeFile(w, r, data, err, logger)
	})

	// DELETE /bookmarks/{guid} removes a bookmark, a folder with all it
	// holds, and responds with the changed linkz file, like GET /data.
	// Other sites cannot send DELETE without a CORS preflight.
	mux.HandleFunc("DELETE /bookmarks/{guid}", func(w http.ResponseWriter, r *http.Request) {
		data, err := bookmarks.Delete(r.PathValue("guid"))
		writeFile(w, r, data, err, logger)
	})

	// GET / redirects directly to the UI.
	mux.Handle("GET /{$}", http.RedirectHandler(UIPath+"/", http.StatusTemporaryRedirect))

	// GET /ui/ serves the frontend files, and UIFallback for client-side
	// routes; GET /ui redirects to /ui/.
	mux.Handle("GET "+UIPath+"/", http.StripPrefix(UIPath, uiHandler(ui)))

	return mux
}

// readJSON decodes the JSON request body into v. It responds with an error
// and returns false if that fails.
func readJSON(w http.ResponseWriter, r *http.Request, v any, logger *slog.Logger) bool {
	// Only JSON: a page on another site cannot send it without a CORS
	// preflight, which this server never allows.
	if mt, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); strings.TrimSpace(mt) != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "content type must be application/json"}, logger)
		return false
	}
	limit := int64(maxBodySize)
	if _, ok := v.(*BookmarkEdit); ok {
		limit *= 2 // room for the original fields as well as the draft
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"}, logger)
		return false
	}
	return true
}

// writeFile responds with data, the linkz file as JSON, or with err.
func writeFile(w http.ResponseWriter, r *http.Request, data []byte, err error, logger *slog.Logger) {
	if err != nil {
		writeError(w, r, err, logger)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(data); err != nil {
		logger.Error("write linkz file response", "err", err)
	}
}

// writeError responds with err and the status that fits it.
func writeError(w http.ResponseWriter, r *http.Request, err error, logger *slog.Logger) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, linkz.ErrBookmarkNotFound):
		status = http.StatusNotFound
	case errors.Is(err, linkz.ErrInvalidTag), errors.Is(err, linkz.ErrInvalidURL),
		errors.Is(err, linkz.ErrInvalidDate), errors.Is(err, linkz.ErrInvalidDays):
		status = http.StatusBadRequest
	case errors.Is(err, linkz.ErrDuplicateTag), errors.Is(err, linkz.ErrNotAFolder),
		errors.Is(err, linkz.ErrMoveIntoItself), errors.Is(err, linkz.ErrUpgradeRequired), errors.Is(err, ErrConflict):
		status = http.StatusConflict
	default:
		logger.Error("change bookmarks", "path", r.URL.Path, "err", err)
	}
	writeJSON(w, status, map[string]string{"error": err.Error()}, logger)
}

// writeJSON responds with status and v as JSON.
func writeJSON(w http.ResponseWriter, status int, v any, logger *slog.Logger) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		logger.Error("write JSON response", "err", err)
	}
}

// uiHandler serves the files in ui. Paths without a file extension that
// do not exist get UIFallback, so the frontend can handle its own routes;
// missing assets (with an extension) still get 404.
func uiHandler(ui fs.FS) http.Handler {
	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Other sites must not show the UI in a frame and trick users into clicks.
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		// The names of these files change with their content.
		if strings.HasPrefix(name, "_app/immutable/") {
			if info, err := fs.Stat(ui, name); err == nil && !info.IsDir() {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
		}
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
		// Requests end with ctx, so the long-lived GET /events streams do
		// not hold up the shutdown; the other requests do not wait on it.
		BaseContext: func(net.Listener) context.Context { return ctx },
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
