package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"linkz/internal/server"
)

func TestSetConfigValues(t *testing.T) {
	tests := []struct {
		name   string
		file   string
		values map[string]any
		want   string
	}{
		{
			name:   "empty file",
			values: map[string]any{"linkz_file": "~/l.json", "bindExtern": true},
			want:   "linkz_file = '~/l.json'\nbindExtern = true\n",
		},
		{
			name:   "replaces in place and keeps comments",
			file:   "# my config\n# linkz_file = 'example'\nlinkz_file = 'old'\nport = 9000 # mine\n",
			values: map[string]any{"linkz_file": "new"},
			want:   "# my config\n# linkz_file = 'example'\nlinkz_file = 'new'\nport = 9000 # mine\n",
		},
		{
			name:   "replace and remove quoted keys",
			file:   "\"poll_interval\" = '2s'\n 'favicons' = false\nport = 9000\n",
			values: map[string]any{"poll_interval": "3s", "favicons": true},
			want:   "poll_interval = '3s'\nport = 9000\n",
		},
		{
			name:   "empty and false remove",
			file:   "password = 'x'\nbindExtern = true\nport = 1",
			values: map[string]any{"password": "", "bindExtern": false},
			want:   "port = 1",
		},
		{
			name:   "favicons off is written",
			values: map[string]any{"favicons": false},
			want:   "favicons = false\n",
		},
		{
			name:   "favicons on is the default",
			file:   "favicons = false\nport = 1\n",
			values: map[string]any{"favicons": true},
			want:   "port = 1\n",
		},
		{
			name:   "adds after a last line without newline",
			file:   "port = 1",
			values: map[string]any{"poll_interval": "1m"},
			want:   "port = 1\npoll_interval = '1m'\n",
		},
		{
			name:   "drops duplicates",
			file:   "password = 'a'\npassword = 'b'\n",
			values: map[string]any{"password": "c"},
			want:   "password = 'c'\n",
		},
		{
			name:   "escapes quotes",
			values: map[string]any{"password": `it's "x"`},
			want:   `password = "it's \"x\""` + "\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := setConfigValues([]byte(tc.file), tc.values)
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(got))
		})
	}
}

func TestSaveSettings(t *testing.T) {
	dir := t.TempDir()
	linkzFile := filepath.Join(dir, "linkz.json")
	require.NoError(t, os.WriteFile(linkzFile, []byte(linkzJSON("x")), 0o600))
	path := filepath.Join(dir, "sub", "config.toml")
	s := &configSettings{path: path, port: 8888, overrides: map[string]string{}}

	view, err := s.SaveSettings(server.Config{LinkzFile: linkzFile, PollInterval: "1m", Password: `p"w`})
	require.NoError(t, err)
	assert.Equal(t, server.Config{LinkzFile: linkzFile, PollInterval: "1m", Password: keepPassword}, view.Config)
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "a new config file holds passwords")

	// What the dialog saved, Linkz starts with.
	opts, err := parseCLI(t, nil, "-config", path)
	require.NoError(t, err)
	assert.Equal(t, linkzFile, opts.linkzFile)
	assert.Equal(t, server.DigestPassword(server.ReadUser, `p"w`), opts.password)
	assert.False(t, opts.favicons)

	for name, c := range map[string]server.Config{
		"bad poll interval":         {LinkzFile: linkzFile, PollInterval: "soon"},
		"missing linkz file":        {LinkzFile: filepath.Join(dir, "nope.json")},
		"no linkz file":             {},
		"linkz file is not a linkz": {LinkzFile: path},
	} {
		_, err := s.SaveSettings(c)
		require.ErrorIs(t, err, server.ErrInvalidSettings, name)
	}
	got, err := s.Settings()
	require.NoError(t, err)
	assert.Equal(t, view, got, "refused settings are not written")
}

func TestSaveSettingsPreservesFileOnInvalidRewrite(t *testing.T) {
	dir := t.TempDir()
	_, path := newTestStore(t, dir)
	s := &configSettings{path: filepath.Join(dir, "config.toml"), argFile: path}
	original := []byte("password = '''\nold\n'''\n")
	require.NoError(t, os.WriteFile(s.path, original, 0o600))
	_, err := s.Settings()
	require.NoError(t, err)

	_, err = s.SaveSettings(server.Config{Password: "new", Favicons: true})
	require.Error(t, err)
	got, err := os.ReadFile(s.path)
	require.NoError(t, err)
	assert.Equal(t, original, got)
}

func TestSaveSettingsRefusesWrongLinkzPassword(t *testing.T) {
	dir := t.TempDir()
	linkzFile := filepath.Join(dir, "linkz.json")
	require.NoError(t, os.WriteFile(linkzFile, []byte(linkzJSON("x")), 0o600))
	loaded, err := loadLinkzFile(linkzFile, "secret")
	require.NoError(t, err)
	require.True(t, loaded.Encrypted)
	s := &configSettings{path: filepath.Join(dir, "config.toml"), argFile: linkzFile}

	_, err = s.SaveSettings(server.Config{LinkzPassword: "other"})
	require.ErrorIs(t, err, server.ErrInvalidSettings)
	_, err = s.SaveSettings(server.Config{})
	require.ErrorIs(t, err, server.ErrInvalidSettings, "an encrypted file needs the password")
	_, err = s.SaveSettings(server.Config{LinkzPassword: "secret"})
	require.NoError(t, err, "the argument stands in for linkz_file")
}

func TestSettingsFavicons(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	s := &configSettings{path: path}
	for config, want := range map[string]bool{"": true, "favicons = true": true, "favicons = false": false} {
		require.NoError(t, os.WriteFile(path, []byte(config), 0o600))
		view, err := s.Settings()
		require.NoError(t, err)
		assert.Equal(t, want, view.Config.Favicons, config)
	}
}

func TestSettingsOverrides(t *testing.T) {
	tests := []struct {
		name string
		args []string
		pos  []string
		want map[string]string
	}{
		{name: "none", args: []string{}, want: map[string]string{}},
		{name: "flags", args: []string{"-port", "9000", "-bindExtern"}, want: map[string]string{"port": "-port", "bindExtern": "-bindExtern"}},
		{name: "argument", args: []string{"f.json"}, pos: []string{"f.json"}, want: map[string]string{"linkz_file": "f.json"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Set in the config file only, so no override.
			opts, err := parseCLI(t, map[string]string{".config/linkz/config.toml": "port = 7000\nbindExtern = true\n"}, tc.args...)
			require.NoError(t, err)
			s, err := newConfigSettings(&opts, tc.pos)
			require.NoError(t, err)
			assert.Equal(t, tc.want, s.overrides)
		})
	}
}

func TestAdminPasswordConfigOnly(t *testing.T) {
	dir := t.TempDir()
	_, path := newTestStore(t, dir)
	s := &configSettings{path: filepath.Join(dir, "config.toml"), argFile: path}
	require.NoError(t, os.WriteFile(s.path, []byte("admin_password = 'private-secret'\n"), 0600))
	view, err := s.Settings()
	require.NoError(t, err)
	assert.Equal(t, server.Config{Favicons: true}, view.Config)
	view.Config.Password = "read"
	view, err = s.SaveSettings(view.Config)
	require.NoError(t, err)
	assert.Equal(t, server.Config{Password: keepPassword, Favicons: true}, view.Config)
	opts, err := parseCLI(t, nil, "-config", s.path)
	require.NoError(t, err)
	assert.Equal(t, "private-secret", opts.adminPassword)
}
