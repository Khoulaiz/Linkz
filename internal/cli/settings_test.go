package cli

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"linkz/internal/server"
	"linkz/internal/vault"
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
			s, err := newConfigSettings(&opts, tc.pos, nil)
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

// newEncryptedSettings returns the settings of a server that runs with a
// linkz file encrypted with the password "old", its store and both paths.
func newEncryptedSettings(t *testing.T) (settings *configSettings, bookmarks *store, linkzFile string) {
	t.Helper()
	dir := t.TempDir()
	linkzFile = filepath.Join(dir, "linkz.json")
	require.NoError(t, os.WriteFile(linkzFile, []byte(linkzJSON("https://a.example")), 0o600))
	loaded, err := loadLinkzFile(linkzFile, "old")
	require.NoError(t, err)
	bookmarks, err = newStore(loaded, "old")
	require.NoError(t, err)
	settings = &configSettings{path: filepath.Join(dir, "config.toml"), bookmarks: bookmarks}
	config := fmt.Sprintf("linkz_file = %q\nlinkz_password = %q\n", filepath.ToSlash(linkzFile), loaded.Key.ConfigValue())
	require.NoError(t, os.WriteFile(settings.path, []byte(config), 0o600))
	return settings, bookmarks, linkzFile
}

func TestSaveSettingsChangesLinkzPassword(t *testing.T) {
	t.Parallel() // deriving keys is slow
	s, bookmarks, linkzFile := newEncryptedSettings(t)
	// Another computer added a bookmark that is not loaded here yet.
	other, err := loadLinkzFile(linkzFile, "old")
	require.NoError(t, err)
	otherStore, err := newStore(other, "old")
	require.NoError(t, err)
	_, err = otherStore.AddLink("", "", "https://other.example", "", nil, "")
	require.NoError(t, err)
	events, cancel := bookmarks.Subscribe()
	defer cancel()

	view, err := s.SaveSettings(server.Config{LinkzFile: linkzFile, LinkzPassword: "new", Favicons: true})

	require.NoError(t, err)
	assert.Equal(t, keepPassword, view.Config.LinkzPassword)
	_, _, err = readLinkzFile(linkzFile, "old")
	require.ErrorIs(t, err, vault.ErrWrongPassword)
	_, data, err := readLinkzFile(linkzFile, "new")
	require.NoError(t, err)
	assert.Contains(t, string(data), "https://other.example", "the file on disk is kept, not the loaded one")

	// Linkz starts with the saved config.
	// Not with parseCLI: it sets HOME, which a parallel test may not.
	saved, err := s.values([]byte(mustReadFile(t, s.path)))
	require.NoError(t, err)
	assert.NotContains(t, saved["linkz_password"], "new", "only the derived key is saved")
	_, err = loadLinkzFile(saved["linkz_file"], saved["linkz_password"])
	require.NoError(t, err)

	// Until it restarts, the running server goes on with the new password.
	bookmarks.Poll(slog.New(slog.DiscardHandler))
	assert.Equal(t, server.Event{Type: server.EventReload}, <-events, "no warning")
	_, err = bookmarks.AddLink("", "", "https://later.example", "", nil, "")
	require.NoError(t, err)
	_, data, err = readLinkzFile(linkzFile, "new")
	require.NoError(t, err)
	assert.Contains(t, string(data), "https://later.example")

	// The other computer only needs the new password in its settings.
	otherSettings := &configSettings{path: filepath.Join(t.TempDir(), "config.toml"), bookmarks: otherStore}
	before := mustReadFile(t, linkzFile)
	_, err = otherSettings.SaveSettings(server.Config{LinkzFile: linkzFile, LinkzPassword: "new"})
	require.NoError(t, err)
	assert.Equal(t, before, mustReadFile(t, linkzFile), "the file has the password already")
}

func TestSaveSettingsKeepsOldLinkzPasswordOnFailure(t *testing.T) {
	t.Parallel() // deriving keys is slow
	tests := []struct {
		name    string
		prepare func(t *testing.T, s *configSettings, linkzFile string)
	}{
		{
			name: "config file cannot be written",
			prepare: func(t *testing.T, s *configSettings, _ string) {
				if os.Getuid() == 0 {
					t.Skip("root can write to read-only directories")
				}
				dir := filepath.Join(t.TempDir(), "ro")
				require.NoError(t, os.Mkdir(dir, 0o700))
				path := filepath.Join(dir, "config.toml")
				require.NoError(t, os.WriteFile(path, mustReadFile(t, s.path), 0o600))
				require.NoError(t, os.Chmod(dir, 0o500))
				t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
				s.path = path
			},
		},
		{
			name: "linkz file has a third password",
			prepare: func(t *testing.T, _ *configSettings, linkzFile string) {
				require.NoError(t, os.WriteFile(linkzFile, []byte(linkzJSON("https://a.example")), 0o600))
				_, err := loadLinkzFile(linkzFile, "third")
				require.NoError(t, err)
			},
		},
		{
			name: "linkz file needs a newer Linkz",
			prepare: func(t *testing.T, s *configSettings, linkzFile string) {
				data := s.bookmarks.loaded.Key.Encrypt([]byte(`{"minWriterVersion":99,"bookmarks":[]}`))
				require.NoError(t, os.WriteFile(linkzFile, data, 0o600))
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, bookmarks, linkzFile := newEncryptedSettings(t)
			tc.prepare(t, s, linkzFile)
			config := mustReadFile(t, s.path)
			loaded, before, err := readLinkzFile(linkzFile, "old")
			if err != nil {
				loaded, before, err = readLinkzFile(linkzFile, "third")
			}
			require.NoError(t, err)

			_, err = s.SaveSettings(server.Config{LinkzFile: linkzFile, LinkzPassword: "new"})

			require.Error(t, err)
			assert.Equal(t, config, mustReadFile(t, s.path))
			_, after, err := readLinkzFile(linkzFile, loaded.Key.ConfigValue())
			require.NoError(t, err, "the file keeps its password")
			assert.Equal(t, before, after)
			assert.Equal(t, "old", bookmarks.password)
		})
	}
}
