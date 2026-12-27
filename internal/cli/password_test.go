package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"linkz/internal/server"
	"linkz/internal/vault"
)

func TestPrintPasswordHash(t *testing.T) {
	const pass = "test phrase ä"
	for _, name := range []string{"password", "write_password", "admin_password", "linkz_password"} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			calls := 0
			err := printPasswordHash(name, "", &out, func(string) ([]byte, error) { calls++; return []byte(pass), nil })
			require.NoError(t, err)
			assert.Equal(t, 2, calls)
			assert.NotContains(t, out.String(), pass)
			opts, err := parseCLI(t, map[string]string{defaultConfigFile: out.String()})
			require.NoError(t, err)
			switch name {
			case "password":
				assert.Equal(t, server.DigestPassword(server.ReadUser, pass), opts.password)
			case "write_password":
				assert.Equal(t, server.DigestPassword(server.WriteUser, pass), opts.writePassword)
			case "admin_password":
				assert.Contains(t, opts.adminPassword, "$linkz$1$admin$")
			case "linkz_password":
				key, err := vault.NewKey(opts.linkzPassword)
				require.NoError(t, err)
				got, _, err := vault.Decrypt(key.Encrypt([]byte("bookmarks")), pass)
				require.NoError(t, err)
				assert.Equal(t, "bookmarks", string(got))
			}
		})
	}
}

func TestHashPasswordForExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.json")
	require.NoError(t, os.WriteFile(path, []byte(linkzJSON("x")), 0600))
	_, err := loadLinkzFile(path, "secret")
	require.NoError(t, err)
	before := mustReadFile(t, path)
	var out bytes.Buffer
	for _, pass := range []string{"wrong", "secret"} {
		err := printPasswordHash("linkz_password", path, &out, func(string) ([]byte, error) { return []byte(pass), nil })
		if pass == "wrong" {
			require.ErrorIs(t, err, vault.ErrWrongPassword)
			assert.Empty(t, out.String())
		} else {
			require.NoError(t, err)
		}
	}
	assert.Equal(t, before, mustReadFile(t, path))
	got := runCLI(t, map[string]string{defaultConfigFile: out.String()}, "-decrypt", path)
	require.Equal(t, 0, got.code, got.stderr)
	assert.Contains(t, got.stdout, "bookmarks")
}

func TestHashPasswordErrors(t *testing.T) {
	for _, tc := range []struct{ name, first, again string }{
		{"password", "", ""}, {"write_password", "first", "different"}, {"unknown", "a", "a"},
	} {
		var out bytes.Buffer
		first := true
		err := printPasswordHash(tc.name, "", &out, func(string) ([]byte, error) {
			if first {
				first = false
				return []byte(tc.first), nil
			}
			return []byte(tc.again), nil
		})
		require.Error(t, err)
		assert.Empty(t, out.String())
	}
	for _, name := range []string{"password", "write_password", "admin_password", "linkz_password"} {
		_, err := parseCLI(t, map[string]string{defaultConfigFile: fmt.Sprintf("%s = '$linkz$1$broken'\n", name)})
		require.ErrorIs(t, err, ErrInvalidConfigValue)
		assert.NotContains(t, err.Error(), "broken")
	}
	_, err := parseCLI(t, map[string]string{defaultConfigFile: "hash-password = 'password'\n"})
	require.ErrorIs(t, err, ErrUnsupportedConfigOption)
}

func TestSettingsHashAndPreservePasswords(t *testing.T) {
	dir := t.TempDir()
	_, path := newTestStore(t, dir)
	s := &configSettings{path: filepath.Join(dir, "config.toml"), argFile: path}
	require.NoError(t, os.WriteFile(s.path, []byte("password = 'secret1'\nwrite_password = 'secret2'\nlinkz_password = 'secret3'\n"), 0600))
	view, err := s.Settings()
	require.NoError(t, err)
	assert.Equal(t, server.Config{Password: keepPassword, WritePassword: keepPassword, LinkzPassword: keepPassword, Favicons: true}, view.Config)
	saved, err := s.SaveSettings(view.Config)
	require.NoError(t, err)
	assert.Equal(t, view, saved)
	data := mustReadFile(t, s.path)
	assert.NotContains(t, string(data), "secret")
	assert.Contains(t, string(data), server.DigestPassword(server.ReadUser, "secret1"))
	assert.Contains(t, string(data), server.DigestPassword(server.WriteUser, "secret2"))
	assert.Contains(t, string(data), "$linkz$1$file$")
	_, err = s.SaveSettings(saved.Config)
	require.NoError(t, err)
	assert.Equal(t, data, mustReadFile(t, s.path))
}
