package cli

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/pelletier/go-toml/v2"
	"github.com/peterbourgon/ff/v4/fftoml"

	"linkz/internal/linkz"
	"linkz/internal/server"
	"linkz/internal/vault"
)

// settingsKeys are the config file keys the settings dialog writes, in the
// order new ones are added to the file.
var settingsKeys = []string{"linkz_file", "linkz_password", "poll_interval", "favicons", "bindExtern", "password", "write_password"}

// configSettings is the config file behind the settings dialog (see
// server.Settings). It is safe for concurrent use.
type configSettings struct {
	// path is the absolute path of the config file, which may not exist.
	path string
	port uint16
	// overrides is the SettingsView field; it is never changed.
	overrides map[string]string
	// argFile is the linkz file given as argument, or "" to use linkz_file.
	argFile string
	// bookmarks is the served linkz file.
	bookmarks *store

	mu sync.Mutex // serializes SaveSettings
}

// newConfigSettings returns the settings for opts, as parsed from the command
// line and the config file, the arguments posArgs and the served bookmarks.
func newConfigSettings(opts *options, posArgs []string, bookmarks *store) (*configSettings, error) {
	path, err := absPath(opts.configPath)
	if err != nil {
		return nil, fmt.Errorf("config file: %w", err)
	}
	s := &configSettings{path: path, port: uint16(opts.port), overrides: map[string]string{}, bookmarks: bookmarks}
	if opts.portArg {
		s.overrides["port"] = "-port"
	}
	if opts.bindExternArg {
		s.overrides["bindExtern"] = "-bindExtern"
	}
	if len(posArgs) == 1 {
		s.argFile = posArgs[0]
		s.overrides["linkz_file"] = posArgs[0]
	}
	return s, nil
}

// Settings implements server.Settings.
func (s *configSettings) Settings() (server.SettingsView, error) {
	data, _, err := readConfigFile(s.path)
	if err != nil {
		return server.SettingsView{}, err
	}
	return s.view(data)
}

// SaveSettings implements server.Settings. It refuses settings Linkz could
// not start with, such as a linkz_password that does not open the linkz file,
// unless the one in the config file does: then the linkz file is encrypted with
// the new one.
func (s *configSettings) SaveSettings(c server.Config) (server.SettingsView, error) {
	c.LinkzFile = strings.TrimSpace(c.LinkzFile)
	c.PollInterval = strings.TrimSpace(c.PollInterval)
	if c.PollInterval != "" {
		if _, err := parsePollInterval(c.PollInterval); err != nil {
			return server.SettingsView{}, fmt.Errorf("%w: %w", server.ErrInvalidSettings, err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, perm, err := readConfigFile(s.path)
	if err != nil {
		return server.SettingsView{}, err
	}
	current, err := s.values(data)
	if err != nil {
		return server.SettingsView{}, err
	}
	for name, value := range map[string]*string{"password": &c.Password, "write_password": &c.WritePassword, "linkz_password": &c.LinkzPassword} {
		if *value == keepPassword {
			*value = current[name]
		}
		if err := validatePassword(name, *value); err != nil {
			return server.SettingsView{}, fmt.Errorf("%w: %w", server.ErrInvalidSettings, err)
		}
	}
	linkzFile, oldPassword := cmp.Or(s.argFile, c.LinkzFile), current["linkz_password"]
	configValue, err := checkLinkzFile(linkzFile, c.LinkzPassword)
	var newKey *vault.Key // set to change the password of the linkz file
	if errors.Is(err, vault.ErrWrongPassword) && oldPassword != "" {
		if _, oldErr := checkLinkzFile(linkzFile, oldPassword); oldErr == nil {
			if newKey, err = vault.NewKey(c.LinkzPassword); err == nil {
				configValue = newKey.ConfigValue()
			}
		}
	}
	if err != nil {
		return server.SettingsView{}, err
	}
	c.LinkzPassword = configValue
	data, err = setConfigValues(data, map[string]any{
		"linkz_file":     c.LinkzFile,
		"linkz_password": c.LinkzPassword,
		"poll_interval":  c.PollInterval,
		"favicons":       c.Favicons,
		"bindExtern":     c.BindExtern,
		"password":       loginPassword(server.ReadUser, c.Password),
		"write_password": loginPassword(server.WriteUser, c.WritePassword),
	})
	if err != nil {
		return server.SettingsView{}, err
	}
	view, err := s.view(data)
	if err != nil {
		return server.SettingsView{}, fmt.Errorf("validate updated settings: %w", err)
	}
	// Writing through a link would replace the link by a file.
	target := s.path
	if resolved, err := filepath.EvalSymlinks(s.path); err == nil {
		target = resolved
	}
	saveConfig := func() error {
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return fmt.Errorf("create config directory: %w", err)
		}
		if err := replaceFile(target, data, perm); err != nil {
			return fmt.Errorf("write config file: %w", err)
		}
		return nil
	}
	if newKey != nil {
		err = s.bookmarks.changePassword(linkzFile, oldPassword, newKey, saveConfig)
	} else {
		err = saveConfig()
	}
	if err != nil {
		return server.SettingsView{}, err
	}
	return view, nil
}

// A settings round trip must never send credentials or derived keys to the browser.
const keepPassword = "$linkz$keep"

func loginPassword(user, value string) string {
	if value == "" || strings.HasPrefix(value, "$linkz$") {
		return value
	}
	return server.DigestPassword(user, value)
}

func (s *configSettings) values(data []byte) (map[string]string, error) {
	v := map[string]string{}
	err := fftoml.Parse(bytes.NewReader(data), func(name, value string) error {
		v[name] = value
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read config file %s: %w", s.path, err)
	}
	return v, nil
}

func (s *configSettings) view(data []byte) (server.SettingsView, error) {
	v, err := s.values(data)
	if err != nil {
		return server.SettingsView{}, err
	}
	for _, name := range []string{"password", "write_password", "linkz_password"} {
		if v[name] != "" {
			v[name] = keepPassword
		}
	}
	return server.SettingsView{
		Path:      s.path,
		Port:      s.port,
		Overrides: s.overrides,
		Config: server.Config{
			LinkzFile:     v["linkz_file"],
			LinkzPassword: v["linkz_password"],
			PollInterval:  v["poll_interval"],
			Favicons:      v["favicons"] != "false",
			BindExtern:    v["bindExtern"] == "true",
			Password:      v["password"],
			WritePassword: v["write_password"],
		},
	}, nil
}

// checkLinkzFile returns an error wrapping server.ErrInvalidSettings unless
// the linkz file at path can be read and parsed with password.
func checkLinkzFile(path, password string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%w: linkz_file is needed, as no linkz file is given on the command line", server.ErrInvalidSettings)
	}
	loaded, data, err := readLinkzFile(path, password)
	if err != nil {
		return "", fmt.Errorf("%w: %w", server.ErrInvalidSettings, err)
	}
	if _, err := linkz.Parse(loaded.Path, data); err != nil {
		return "", fmt.Errorf("%w: parse linkz file: %w", server.ErrInvalidSettings, err)
	}
	return filePassword(password, loaded.Key)
}

// readConfigFile returns the contents and permissions of the config file at
// path; a missing file is empty, with permissions for a new one.
func readConfigFile(path string) ([]byte, iofs.FileMode, error) {
	info, err := os.Stat(path)
	if errors.Is(err, iofs.ErrNotExist) {
		// It holds passwords.
		return nil, 0o600, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("read config file: %w", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, fmt.Errorf("read config file: %w", err)
	}
	return data, info.Mode().Perm(), nil
}

// setConfigValues returns the config file contents data with the settingsKeys
// set to values: a line "key = value" replaces the first line that sets key,
// or is added at the end. The default (an empty string, false, but true for
// favicons) removes the key. Comments and other lines stay as they are.
//
// shortcut: works line by line, so a value spread over several lines (a TOML
// multi-line string) is not removed whole; the dialog never writes one.
func setConfigValues(data []byte, values map[string]any) ([]byte, error) {
	lines := strings.SplitAfter(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for _, key := range settingsKeys {
		value := values[key]
		var line string
		if value != "" && value != (key == "favicons") {
			b, err := toml.Marshal(map[string]any{key: value})
			if err != nil {
				return nil, fmt.Errorf("encode %s: %w", key, err)
			}
			line = string(b)
		}
		kept := lines[:0]
		for _, l := range lines {
			name, _, ok := strings.Cut(l, "=")
			name = strings.TrimSpace(name)
			if !ok || (name != key && name != "'"+key+"'" && name != `"`+key+`"`) {
				kept = append(kept, l)
				continue
			}
			if line != "" {
				kept = append(kept, line)
				line = ""
			}
		}
		lines = kept
		if line != "" {
			if n := len(lines); n > 0 && !strings.HasSuffix(lines[n-1], "\n") {
				lines[n-1] += "\n"
			}
			lines = append(lines, line)
		}
	}
	return []byte(strings.Join(lines, "")), nil
}
