package server

import (
	"errors"
	"log/slog"
	"net/http"
)

// SettingsPath is where the settings dialog reads and saves the config file.
const SettingsPath = "/settings"

// ErrInvalidSettings is wrapped by Settings errors about values that cannot
// be saved; the dialog shows them to the user.
var ErrInvalidSettings = errors.New("invalid settings")

// Config holds the settings of the config file the dialog can change. The
// JSON names are the config file keys. An empty string means the setting is
// not in the file. Saved passwords are represented by a keep marker.
type Config struct {
	LinkzFile     string `json:"linkz_file"`
	LinkzPassword string `json:"linkz_password"`
	PollInterval  string `json:"poll_interval"`
	// Favicons is true if it is not in the file. Saved passwords are represented by a keep marker.
	Favicons      bool   `json:"favicons"`
	BindExtern    bool   `json:"bindExtern"`
	Password      string `json:"password"`
	WritePassword string `json:"write_password"`
}

// SettingsView is what the settings dialog shows.
type SettingsView struct {
	// Path is the absolute path of the config file; it may not exist yet.
	Path string `json:"path"`
	// Port is the port the server runs on. It is changed only in the config
	// file or with -port.
	Port uint16 `json:"port"`
	// Config holds the settings as the config file has them.
	Config Config `json:"config"`
	// Overrides maps config keys to the command-line flag or argument that
	// wins over them now, such as "bindExtern": "-bindExtern".
	Overrides map[string]string `json:"overrides"`
}

// Settings is the config file behind the settings dialog.
type Settings interface {
	// Settings returns what the dialog shows.
	Settings() (SettingsView, error)
	// SaveSettings writes c to the config file and returns what the dialog
	// shows then. Errors wrapping ErrInvalidSettings are the user's to fix.
	SaveSettings(c Config) (SettingsView, error)
}

// NewSettingsHandler returns the handler for SettingsPath. Only users who may
// change bookmarks (see CanWrite) may read or change the settings.
// It is safe for concurrent use if settings is.
func NewSettingsHandler(settings Settings, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	// GET /settings responds with the SettingsView.
	mux.HandleFunc("GET "+SettingsPath, func(w http.ResponseWriter, r *http.Request) {
		if !allowSettings(w, r, logger) {
			return
		}
		view, err := settings.Settings()
		writeSettings(w, view, err, logger)
	})

	// POST /settings saves the Config in the body to the config file and
	// responds with the new SettingsView. Linkz restarts with it once it
	// notices the changed file.
	mux.HandleFunc("POST "+SettingsPath, func(w http.ResponseWriter, r *http.Request) {
		if !allowSettings(w, r, logger) {
			return
		}
		c := Config{Favicons: true} // for a page from before the setting existed
		if !readJSON(w, r, &c, logger) {
			return
		}
		view, err := settings.SaveSettings(c)
		writeSettings(w, view, err, logger)
	})

	return mux
}

// allowSettings responds with 403 Forbidden and returns false unless the user
// may write.
func allowSettings(w http.ResponseWriter, r *http.Request, logger *slog.Logger) bool {
	if CanWrite(r.Context()) {
		return true
	}
	writeJSON(w, http.StatusForbidden, map[string]string{"error": "sign in with the write password to change settings"}, logger)
	return false
}

// writeSettings responds with view or with err.
func writeSettings(w http.ResponseWriter, view SettingsView, err error, logger *slog.Logger) {
	switch {
	case errors.Is(err, ErrInvalidSettings):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()}, logger)
	case err != nil:
		logger.Error("settings", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()}, logger)
	default:
		writeJSON(w, http.StatusOK, view, logger)
	}
}
