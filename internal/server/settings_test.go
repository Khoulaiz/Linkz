package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSettings keeps the config in memory; a LinkzFile of "bad" is refused.
type fakeSettings struct {
	config Config
}

func (f *fakeSettings) Settings() (SettingsView, error) {
	return SettingsView{Path: "/cfg.toml", Port: 8888, Config: f.config}, nil
}

func (f *fakeSettings) SaveSettings(c Config) (SettingsView, error) {
	if c.LinkzFile == "bad" {
		return SettingsView{}, fmt.Errorf("%w: no such file", ErrInvalidSettings)
	}
	f.config = c
	return f.Settings()
}

func TestSettingsEndpoint(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		body       string
		canWrite   bool
		wantStatus int
		wantFile   string
	}{
		{name: "get", method: http.MethodGet, canWrite: true, wantStatus: http.StatusOK, wantFile: "old.json"},
		{name: "save", method: http.MethodPost, body: `{"linkz_file":"new.json"}`, canWrite: true, wantStatus: http.StatusOK, wantFile: "new.json"},
		{name: "invalid", method: http.MethodPost, body: `{"linkz_file":"bad"}`, canWrite: true, wantStatus: http.StatusBadRequest},
		{name: "get without write access", method: http.MethodGet, wantStatus: http.StatusForbidden},
		{name: "save without write access", method: http.MethodPost, body: `{"linkz_file":"new.json"}`, wantStatus: http.StatusForbidden},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			settings := &fakeSettings{config: Config{LinkzFile: "old.json"}}
			h := NewSettingsHandler(settings, discardLogger())
			req := httptest.NewRequest(tc.method, SettingsPath, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req = req.WithContext(context.WithValue(req.Context(), canWriteKey{}, tc.canWrite))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			require.Equal(t, tc.wantStatus, rec.Code, rec.Body.String())
			if tc.wantFile == "" {
				assert.Equal(t, "old.json", settings.config.LinkzFile)
				return
			}
			var view SettingsView
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &view))
			assert.Equal(t, tc.wantFile, view.Config.LinkzFile)
		})
	}
}
