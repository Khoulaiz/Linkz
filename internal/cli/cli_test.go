package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	iofs "io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"linkz/internal/example"
	"linkz/internal/linkz"
	"linkz/internal/server"
	"linkz/internal/vault"
)

// defaultConfigFile is the default config location relative to HOME.
const defaultConfigFile = ".config/linkz/config.toml"

type runResult struct {
	code   int
	stdout string
	stderr string
}

// setupHome sets HOME to a fresh temporary directory, writes files (paths
// relative to HOME) into it, and returns args with every "{home}" replaced
// by that directory.
func setupHome(t *testing.T, files map[string]string, args []string) []string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)

	for rel, content := range files {
		path := filepath.Join(home, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}

	resolved := make([]string, len(args))
	for i, arg := range args {
		resolved[i] = strings.ReplaceAll(arg, "{home}", home)
	}
	return resolved
}

// runCLI runs Run in an isolated HOME; see setupHome.
func runCLI(t *testing.T, files map[string]string, args ...string) runResult {
	t.Helper()

	resolved := setupHome(t, files, args)

	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), testVersion, resolved, &stdout, &stderr)

	return runResult{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// freePort returns a TCP port on localhost that was free a moment ago.
func freePort(t *testing.T) int {
	t.Helper()

	ln, err := net.Listen("tcp", "localhost:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	return port
}

// httpGet polls url until the server answers or the deadline passes, and
// returns the response status code and body.
func httpGet(t *testing.T, url string) (int, string) {
	t.Helper()

	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(5 * time.Second)
	for {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
		require.NoError(t, err)
		resp, err := client.Do(req)
		if err == nil {
			body, readErr := io.ReadAll(resp.Body)
			require.NoError(t, resp.Body.Close())
			require.NoError(t, readErr)
			return resp.StatusCode, string(body)
		}
		if time.Now().After(deadline) {
			require.NoError(t, err, "server did not come up")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// parseCLI parses args and config in an isolated HOME; see setupHome.
func parseCLI(t *testing.T, files map[string]string, args ...string) (options, error) {
	t.Helper()

	resolved := setupHome(t, files, args)

	var opts options
	cmd := newCommand(&opts, testVersion, io.Discard, io.Discard, slog.New(slog.DiscardHandler))
	err := parseArgs(cmd, &opts, resolved)
	return opts, err
}

func TestRun(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		args     []string
		wantCode int
		// wantStderr must be contained in stderr.
		wantStderr string
	}{
		{
			name:       "no arguments",
			wantCode:   1,
			wantStderr: "missing argument",
		},
		{
			name:       "two arguments",
			args:       []string{"one", "two"},
			wantCode:   1,
			wantStderr: "expected at most 1 argument",
		},
		{
			name:       "unknown flag",
			args:       []string{"-unknown", "world"},
			wantCode:   1,
			wantStderr: "unknown flag",
		},
		{
			name:       "linkz_file is not a CLI flag",
			args:       []string{"-linkz_file", "world"},
			wantCode:   1,
			wantStderr: "unknown flag",
		},
		{
			name:       "default config with invalid TOML",
			files:      map[string]string{defaultConfigFile: "invalid = [\n"},
			args:       []string{"gopher"},
			wantCode:   1,
			wantStderr: "error:",
		},
		{
			name:       "default config with unknown key",
			files:      map[string]string{defaultConfigFile: "unknown_key = \"value\"\n"},
			args:       []string{"gopher"},
			wantCode:   1,
			wantStderr: "unknown_key",
		},
		{
			name:       "explicit -config with missing file",
			args:       []string{"-config", "{home}/missing.toml", "tester"},
			wantCode:   1,
			wantStderr: "no such file or directory",
		},
		{
			name:       "empty linkz_file in config still requires argument",
			files:      map[string]string{defaultConfigFile: "linkz_file = \"\"\n"},
			wantCode:   1,
			wantStderr: "missing argument",
		},
		{
			name:       "two CLI arguments fail even when linkz_file is set",
			files:      map[string]string{defaultConfigFile: "linkz_file = \"from-config\"\n"},
			args:       []string{"one", "two"},
			wantCode:   1,
			wantStderr: "expected at most 1 argument",
		},
		{
			name:       "example and schema cannot be combined",
			args:       []string{"-exampleLinkz", "-schema"},
			wantCode:   1,
			wantStderr: "cannot be used together",
		},
		{
			name:       "both examples cannot be combined",
			args:       []string{"-exampleLinkz", "-exampleConfig"},
			wantCode:   1,
			wantStderr: "cannot be used together",
		},
		{
			name:       "decrypt and schema cannot be combined",
			args:       []string{"-decrypt", "-schema"},
			wantCode:   1,
			wantStderr: "cannot be used together",
		},
		{
			name:       "update is rejected in config file",
			files:      map[string]string{defaultConfigFile: "update = true\n"},
			wantCode:   1,
			wantStderr: "not supported",
		},
		{
			name:       "update rejects other commands",
			args:       []string{"-update", "-version"},
			wantCode:   1,
			wantStderr: "-update only accepts",
		},
		{
			name:       "decrypt is rejected in config file",
			files:      map[string]string{defaultConfigFile: "decrypt = true\n"},
			args:       []string{"world"},
			wantCode:   1,
			wantStderr: "not supported",
		},
		{
			name:       "example is rejected in config file",
			files:      map[string]string{defaultConfigFile: "exampleLinkz = true\n"},
			args:       []string{"world"},
			wantCode:   1,
			wantStderr: "not supported",
		},
		{
			name:       "example config is rejected in config file",
			files:      map[string]string{defaultConfigFile: "exampleConfig = true\n"},
			args:       []string{"world"},
			wantCode:   1,
			wantStderr: "not supported",
		},
		{
			name:       "schema is rejected in config file",
			files:      map[string]string{defaultConfigFile: "schema = true\n"},
			args:       []string{"world"},
			wantCode:   1,
			wantStderr: "not supported",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runCLI(t, tc.files, tc.args...)

			assert.Equal(t, tc.wantCode, got.code, "exit code (stderr: %s)", got.stderr)
			assert.Empty(t, got.stdout, "stdout")
			assert.Contains(t, got.stderr, tc.wantStderr, "stderr")
		})
	}
}

// testGUID is a valid xid, so files from linkzJSON need no repair.
const testGUID = "9m4e2mr0ui3e8a215n4g"

// linkzJSON returns a minimal valid linkz file with one bookmark titled title.
func linkzJSON(title string) string {
	return fmt.Sprintf(`{"bookmarks": [{"guid": %q, "title": %q, "url": "https://example.com"}]}`, testGUID, title)
}

// wantData is the /data response for a file created by linkzJSON.
func wantData(title string) string {
	return fmt.Sprintf(`{"bookmarks":[{"guid":%q,"title":%q,"url":"https://example.com"}]}`, testGUID, title)
}

func TestRunServesData(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		args  []string
		// chdirHome runs the test with HOME as working directory.
		chdirHome bool
		wantTitle string
		// wantLinkz and wantConfig are relative to HOME; an empty wantConfig
		// means no config file was read.
		wantLinkz  string
		wantConfig string
	}{
		{
			name:      "absolute argument",
			files:     map[string]string{"a.json": linkzJSON("abs")},
			args:      []string{"{home}/a.json"},
			wantTitle: "abs",
			wantLinkz: "a.json",
		},
		{
			name:      "tilde argument",
			files:     map[string]string{"dir/b.json": linkzJSON("tilde")},
			args:      []string{"~/dir/b.json"},
			wantTitle: "tilde",
			wantLinkz: "dir/b.json",
		},
		{
			name:      "relative argument",
			files:     map[string]string{"dir/c.json": linkzJSON("relative")},
			args:      []string{"dir/c.json"},
			chdirHome: true,
			wantTitle: "relative",
			wantLinkz: "dir/c.json",
		},
		{
			name: "default config with valid empty TOML",
			files: map[string]string{
				defaultConfigFile: "# linkz config\n",
				"a.json":          linkzJSON("empty-config"),
			},
			args:       []string{"~/a.json"},
			wantTitle:  "empty-config",
			wantLinkz:  "a.json",
			wantConfig: defaultConfigFile,
		},
		{
			name: "explicit -config with tilde path",
			files: map[string]string{
				"custom.toml": "# valid TOML\n",
				"a.json":      linkzJSON("custom"),
			},
			args:       []string{"-config", "~/custom.toml", "~/a.json"},
			wantTitle:  "custom",
			wantLinkz:  "a.json",
			wantConfig: "custom.toml",
		},
		{
			name: "linkz_file in default config makes argument optional",
			files: map[string]string{
				defaultConfigFile: "linkz_file = \"~/cfg.json\"\n",
				"cfg.json":        linkzJSON("from-default-config"),
			},
			wantTitle:  "from-default-config",
			wantLinkz:  "cfg.json",
			wantConfig: defaultConfigFile,
		},
		{
			name: "relative linkz_file in config resolves against working directory",
			files: map[string]string{
				defaultConfigFile: "linkz_file = \"cfg.json\"\n",
				"cfg.json":        linkzJSON("relative-config"),
			},
			chdirHome:  true,
			wantTitle:  "relative-config",
			wantLinkz:  "cfg.json",
			wantConfig: defaultConfigFile,
		},
		{
			name: "linkz_file in explicit -config makes argument optional",
			files: map[string]string{
				"custom.toml": "linkz_file = \"~/cfg.json\"\n",
				"cfg.json":    linkzJSON("from-custom-config"),
			},
			args:       []string{"-config", "{home}/custom.toml"},
			wantTitle:  "from-custom-config",
			wantLinkz:  "cfg.json",
			wantConfig: "custom.toml",
		},
		{
			name: "CLI argument overrides linkz_file from config",
			files: map[string]string{
				defaultConfigFile: "linkz_file = \"~/cfg.json\"\n",
				"cfg.json":        linkzJSON("from-config"),
				"cli.json":        linkzJSON("from-cli"),
			},
			args:       []string{"~/cli.json"},
			wantTitle:  "from-cli",
			wantLinkz:  "cli.json",
			wantConfig: defaultConfigFile,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			port := freePort(t)
			args := setupHome(t, tc.files, append([]string{"-port", strconv.Itoa(port)}, tc.args...))
			home := os.Getenv("HOME")
			if tc.chdirHome {
				t.Chdir(home)
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			var stdout, stderr bytes.Buffer
			done := make(chan int, 1)
			// Run returns once ctx is cancelled (or on a startup error).
			go func() { done <- Run(ctx, testVersion, args, &stdout, &stderr) }()

			base := fmt.Sprintf("http://localhost:%d", port)
			status, body := httpGet(t, base+"/data")
			assert.Equal(t, http.StatusOK, status)
			assert.JSONEq(t, wantData(tc.wantTitle), body)

			status, body = httpGet(t, base+"/ui/")
			assert.Equal(t, http.StatusOK, status)
			assert.Contains(t, body, "./_app/immutable/", "frontend assets must be referenced relative to /ui/")

			cancel() // simulates Ctrl-C
			select {
			case code := <-done:
				assert.Equal(t, 0, code, "exit code (stderr: %s)", stderr.String())
			case <-time.After(10 * time.Second):
				t.Fatal("Run did not return after cancellation")
			}

			linkzPath := filepath.Join(home, tc.wantLinkz)
			info, err := os.Stat(linkzPath)
			require.NoError(t, err)
			wantConfig := "(none)"
			if tc.wantConfig != "" {
				wantConfig = filepath.Join(home, tc.wantConfig)
			}
			assert.Equal(t, fmt.Sprintf(`linkz file loaded
  Version:      %s
  Config file:  %s
  Linkz file:   %s
  Modified:     %s
  Encrypted:    no
  Bookmarks:    1 in 0 folders

  ➜  Web UI:  http://localhost:%d/ui/

`, testVersion, wantConfig, linkzPath, info.ModTime().Format(summaryTimeLayout), port), stdout.String())
			assert.Contains(t, stderr.String(), "server listening")
			assert.Contains(t, stderr.String(), "server stopped")
		})
	}
}

func TestRunRejectsBadLinkzFile(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		args  []string
		// unreadable lists files (relative to HOME) to chmod 000.
		unreadable []string
		// wantStderr must all be contained in stderr; "{home}" is replaced.
		wantStderr []string
	}{
		{
			name:       "missing file",
			args:       []string{"~/missing.json"},
			wantStderr: []string{"linkz file does not exist: {home}/missing.json"},
		},
		{
			name:       "directory",
			files:      map[string]string{"dir/x": ""},
			args:       []string{"~/dir"},
			wantStderr: []string{"linkz file is not readable: {home}/dir is a directory"},
		},
		{
			name:       "unreadable file",
			files:      map[string]string{"secret.json": linkzJSON("x")},
			unreadable: []string{"secret.json"},
			args:       []string{"~/secret.json"},
			wantStderr: []string{"linkz file is not readable: {home}/secret.json", "permission denied"},
		},
		{
			name:       "invalid JSON",
			files:      map[string]string{"bad.json": "{\n  \"bookmarks\": [,]\n}"},
			args:       []string{"~/bad.json"},
			wantStderr: []string{"{home}/bad.json:2:17: invalid JSON"},
		},
		{
			name:  "schema violation",
			files: map[string]string{"bad.json": "{\n  \"bookmarks\": [\n    {\"title\": 1, \"url\": \"u\"}\n  ]\n}"},
			args:  []string{"~/bad.json"},
			wantStderr: []string{
				"does not match the linkz file schema",
				`{home}/bad.json:3:15: at "/bookmarks/0/title": got number, want string`,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			args := setupHome(t, tc.files, tc.args)
			home := os.Getenv("HOME")
			for _, rel := range tc.unreadable {
				path := filepath.Join(home, rel)
				require.NoError(t, os.Chmod(path, 0))
				if _, err := os.ReadFile(path); err == nil {
					t.Skip("file permissions are not enforced (running as root?)")
				}
			}

			var stdout, stderr bytes.Buffer
			code := Run(t.Context(), testVersion, args, &stdout, &stderr)

			assert.Equal(t, 1, code)
			assert.Empty(t, stdout.String())
			for _, want := range tc.wantStderr {
				assert.Contains(t, stderr.String(), strings.ReplaceAll(want, "{home}", home))
			}
			assert.NotContains(t, stderr.String(), "server listening")
		})
	}
}

func TestRunFailsWhenPortInUse(t *testing.T) {
	ln, err := net.Listen("tcp", "localhost:0")
	require.NoError(t, err)
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	got := runCLI(t, map[string]string{"a.json": linkzJSON("x")}, "-port", strconv.Itoa(port), "~/a.json")

	assert.Equal(t, 1, got.code)
	assert.Contains(t, got.stdout, "linkz file loaded", "summary is printed once the file is read")
	assert.Contains(t, got.stderr, "listen on")
}

// testVersion is the version tests pass to Run.
const testVersion = "1.2.3 (abc1234)"

func TestFormatVersion(t *testing.T) {
	for _, tc := range []struct{ version, commit, want string }{
		{"dev", "unknown", "dev"},
		{"dev", "", "dev"},
		{"1.2.3", "abc1234", "1.2.3 (abc1234)"},
	} {
		assert.Equal(t, tc.want, FormatVersion(tc.version, tc.commit), "%s/%s", tc.version, tc.commit)
	}
}

func TestRunVersion(t *testing.T) {
	got := runCLI(t, nil, "-version")

	require.Equal(t, 0, got.code, "exit code (stderr: %s)", got.stderr)
	assert.Equal(t, testVersion+"\n", got.stdout)
	assert.Empty(t, got.stderr)
}

func TestRunHelp(t *testing.T) {
	for _, flagArg := range []string{"-help", "--help", "-h"} {
		t.Run(flagArg, func(t *testing.T) {
			got := runCLI(t, nil, flagArg)

			require.Equal(t, 0, got.code, "exit code (stderr: %s)", got.stderr)
			for _, want := range []string{"linkz", "Linkz v." + testVersion, "config", defaultConfigPath, "exampleLinkz", "exampleConfig", "schema", "port", "8888"} {
				assert.Contains(t, got.stdout, want, "help output")
			}
			assert.NotContains(t, got.stdout, "linkz_file", "help output must not expose linkz_file as a CLI flag")
			assert.Contains(t, got.stdout, "Linkz -hash-password password")
			assert.NotContains(t, got.stdout, " -password ")
			assert.Empty(t, got.stderr, "stderr")
		})
	}
}

func TestRunPrintsEmbeddedFiles(t *testing.T) {
	tests := []struct {
		flag string
		file string
	}{
		{flag: "-exampleLinkz", file: filepath.Join("..", "example", "linkz.json")},
		{flag: "--exampleLinkz", file: filepath.Join("..", "example", "linkz.json")},
		{flag: "-exampleConfig", file: filepath.Join("..", "example", "config.toml")},
		{flag: "-schema", file: filepath.Join("..", "schema", "linkz_file.json")},
		{flag: "--schema", file: filepath.Join("..", "schema", "linkz_file.json")},
	}

	for _, tc := range tests {
		t.Run(tc.flag, func(t *testing.T) {
			want, err := os.ReadFile(tc.file)
			require.NoError(t, err)

			got := runCLI(t, nil, tc.flag)

			require.Equal(t, 0, got.code, "exit code (stderr: %s)", got.stderr)
			assert.Equal(t, string(want), got.stdout)
			assert.Empty(t, got.stderr, "stderr")
		})
	}
}

func TestParsePort(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		args     []string
		wantPort uint16
		// wantErr, if set, must be contained in the parse error.
		wantErr string
	}{
		{
			name:     "default when not set",
			wantPort: DefaultPort,
		},
		{
			name:     "default when config has no port",
			files:    map[string]string{defaultConfigFile: "linkz_file = \"x\"\n"},
			wantPort: DefaultPort,
		},
		{name: "single dash flag", args: []string{"-port", "9000"}, wantPort: 9000},
		{name: "double dash flag", args: []string{"--port", "9001"}, wantPort: 9001},
		{name: "flag with equals", args: []string{"--port=9002"}, wantPort: 9002},
		{name: "lowest port", args: []string{"-port", "1"}, wantPort: 1},
		{name: "highest port", args: []string{"-port", "65535"}, wantPort: 65535},
		{
			name:     "integer from default config",
			files:    map[string]string{defaultConfigFile: "port = 7000\n"},
			wantPort: 7000,
		},
		{
			name:     "string from default config",
			files:    map[string]string{defaultConfigFile: "port = \"7001\"\n"},
			wantPort: 7001,
		},
		{
			name:     "from explicit -config",
			files:    map[string]string{"custom.toml": "port = 7002\n"},
			args:     []string{"-config", "{home}/custom.toml"},
			wantPort: 7002,
		},
		{
			name:     "flag overrides config",
			files:    map[string]string{defaultConfigFile: "port = 7000\n"},
			args:     []string{"-port", "9000"},
			wantPort: 9000,
		},
		{
			name:     "flag overrides config when flag comes after -config",
			files:    map[string]string{"custom.toml": "port = 7000\n"},
			args:     []string{"-config", "{home}/custom.toml", "-port", "9000"},
			wantPort: 9000,
		},
		{
			name:     "flag overrides config when flag comes before -config",
			files:    map[string]string{"custom.toml": "port = 7000\n"},
			args:     []string{"-port", "9000", "-config", "{home}/custom.toml"},
			wantPort: 9000,
		},
		{
			name:     "valid flag overrides invalid config",
			files:    map[string]string{defaultConfigFile: "port = 0\n"},
			args:     []string{"-port", "9000"},
			wantPort: 9000,
		},
		{name: "zero flag", args: []string{"-port", "0"}, wantErr: "invalid port"},
		{name: "too large flag", args: []string{"-port", "65536"}, wantErr: "invalid port"},
		{name: "negative flag", args: []string{"-port", "-1"}, wantErr: "invalid port"},
		{name: "non-numeric flag", args: []string{"-port", "http"}, wantErr: "invalid port"},
		{name: "fractional flag", args: []string{"-port", "80.5"}, wantErr: "invalid port"},
		{name: "empty flag", args: []string{"-port", ""}, wantErr: "invalid port"},
		{name: "missing flag value", args: []string{"-port"}, wantErr: "missing value"},
		{
			name:    "zero in config",
			files:   map[string]string{defaultConfigFile: "port = 0\n"},
			wantErr: "invalid port",
		},
		{
			name:    "too large in config",
			files:   map[string]string{defaultConfigFile: "port = 70000\n"},
			wantErr: "invalid port",
		},
		{
			name:    "non-numeric in config",
			files:   map[string]string{defaultConfigFile: "port = \"http\"\n"},
			wantErr: "invalid port",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseCLI(t, tc.files, tc.args...)

			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantPort, uint16(opts.port))
		})
	}
}

func TestRunRejectsInvalidPort(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		args  []string
	}{
		{name: "flag", args: []string{"-port", "0", "world"}},
		{name: "config", files: map[string]string{defaultConfigFile: "port = 65536\n"}, args: []string{"world"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runCLI(t, tc.files, tc.args...)

			assert.Equal(t, 1, got.code)
			assert.Empty(t, got.stdout)
			assert.Contains(t, got.stderr, "invalid port")
		})
	}
}

func TestPortValueSet(t *testing.T) {
	tests := []struct {
		in      string
		want    uint16
		wantErr bool
	}{
		{in: "1", want: 1},
		{in: "8888", want: 8888},
		{in: " 443 ", want: 443},
		{in: "65535", want: 65535},
		{in: "0", wantErr: true},
		{in: "65536", wantErr: true},
		{in: "-80", wantErr: true},
		{in: "0x50", wantErr: true},
		{in: "", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			p := portValue(DefaultPort)
			err := p.Set(tc.in)

			if tc.wantErr {
				require.ErrorIs(t, err, ErrInvalidPort)
				assert.Equal(t, uint16(DefaultPort), uint16(p), "value must be unchanged on error")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, uint16(p))
			assert.Equal(t, strconv.Itoa(int(tc.want)), p.String())
		})
	}
}

func TestParseBindExtern(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		args  []string
		want  bool
		// wantErr, if set, must be contained in the parse error.
		wantErr string
	}{
		{name: "default", want: false},
		{name: "flag", args: []string{"-bindExtern"}, want: true},
		{name: "double dash flag", args: []string{"--bindExtern"}, want: true},
		{name: "flag set to false", args: []string{"-bindExtern=false"}, want: false},
		{name: "true in config", files: map[string]string{defaultConfigFile: "bindExtern = true\n"}, want: true},
		{name: "false in config", files: map[string]string{defaultConfigFile: "bindExtern = false\n"}, want: false},
		{name: "config without it", files: map[string]string{defaultConfigFile: "port = 7000\n"}, want: false},
		{
			name:  "flag overrides config",
			files: map[string]string{defaultConfigFile: "bindExtern = true\n"},
			args:  []string{"-bindExtern=false"},
			want:  false,
		},
		{name: "invalid config value", files: map[string]string{defaultConfigFile: "bindExtern = \"maybe\"\n"}, wantErr: "bindExtern"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseCLI(t, tc.files, tc.args...)

			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, opts.bindExtern)
		})
	}
}

func TestRunHostCheck(t *testing.T) {
	tests := []struct {
		name string
		args []string
		// wantForeign is the status for a request with a non-local Host header.
		wantForeign int
	}{
		{name: "default rejects foreign host", wantForeign: http.StatusForbidden},
		{name: "bindExtern accepts foreign host", args: []string{"-bindExtern"}, wantForeign: http.StatusOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			port := freePort(t)
			args := append([]string{"-port", strconv.Itoa(port)}, tc.args...)
			args = setupHome(t, map[string]string{"a.json": linkzJSON("x")}, append(args, "~/a.json"))

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var stdout, stderr bytes.Buffer
			done := make(chan int, 1)
			// Run returns once ctx is cancelled (or on a startup error).
			go func() { done <- Run(ctx, testVersion, args, &stdout, &stderr) }()

			url := fmt.Sprintf("http://127.0.0.1:%d/data", port)
			status, _ := httpGet(t, url)
			assert.Equal(t, http.StatusOK, status, "local host must always be served")

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
			require.NoError(t, err)
			req.Host = "evil.example"
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
			assert.Equal(t, tc.wantForeign, resp.StatusCode)

			cancel()
			select {
			case code := <-done:
				assert.Equal(t, 0, code, "exit code (stderr: %s)", stderr.String())
			case <-time.After(10 * time.Second):
				t.Fatal("Run did not return after cancellation")
			}
		})
	}
}

func TestCountBookmarks(t *testing.T) {
	tests := []struct {
		name        string
		bookmarks   []linkz.Bookmark
		wantLinks   int
		wantFolders int
	}{
		{name: "empty"},
		{name: "flat", bookmarks: []linkz.Bookmark{{URL: "a"}, {URL: "b"}}, wantLinks: 2},
		{
			name: "nested folders",
			bookmarks: []linkz.Bookmark{
				{URL: "a"},
				{Children: []linkz.Bookmark{{URL: "b"}, {Children: []linkz.Bookmark{{URL: "c"}}}}},
			},
			wantLinks:   3,
			wantFolders: 2,
		},
		{name: "empty folder counts", bookmarks: []linkz.Bookmark{{URL: "a"}, {Children: []linkz.Bookmark{}}}, wantLinks: 1, wantFolders: 1},
		{name: "link with children counts as both", bookmarks: []linkz.Bookmark{{URL: "a", Children: []linkz.Bookmark{{URL: "b"}}}}, wantLinks: 2, wantFolders: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			links, folders := countBookmarks(tc.bookmarks)

			assert.Equal(t, tc.wantLinks, links)
			assert.Equal(t, tc.wantFolders, folders)
		})
	}
}

func TestParsePassword(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		args  []string
		want  string
		// wantWrite is the expected write password.
		wantWrite string
		// wantErr, if set, must be contained in the parse error.
		wantErr string
	}{
		{name: "default", want: ""},
		{name: "config", files: map[string]string{defaultConfigFile: "password = \"fromconfig\"\n"}, want: "fromconfig"},
		{name: "write password", files: map[string]string{defaultConfigFile: "write_password = \"w\"\n"}, wantWrite: "w"},
		{name: "no command-line flag", args: []string{"-password", "fromflag"}, wantErr: "password"},
		{name: "no favicons command-line flag", args: []string{"-favicons=false"}, wantErr: "favicons"},
		{name: "no write command-line flag", args: []string{"-write_password", "fromflag"}, wantErr: "write_password"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseCLI(t, tc.files, tc.args...)

			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, opts.password)
			assert.Equal(t, tc.wantWrite, opts.writePassword)
		})
	}
}

func TestRunPassword(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		// wantAnon is the status for a request without credentials.
		wantAnon int
	}{
		{name: "no password serves anyone", wantAnon: http.StatusOK},
		{
			name:     "password requires auth",
			files:    map[string]string{defaultConfigFile: "password = \"s3cret\"\n"},
			wantAnon: http.StatusUnauthorized,
		},
		{
			name:     "write password alone keeps reading open",
			files:    map[string]string{defaultConfigFile: "write_password = \"s3cret\"\n"},
			wantAnon: http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			port := freePort(t)
			files := map[string]string{"a.json": linkzJSON("x")}
			maps.Copy(files, tc.files)
			args := setupHome(t, files, []string{"-port", strconv.Itoa(port), "~/a.json"})

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var stdout, stderr bytes.Buffer
			done := make(chan int, 1)
			// Run returns once ctx is cancelled (or on a startup error).
			go func() { done <- Run(ctx, testVersion, args, &stdout, &stderr) }()

			base := fmt.Sprintf("http://localhost:%d", port)
			for _, path := range []string{"/data", "/ui/"} {
				status, _ := httpGet(t, base+path)
				assert.Equal(t, tc.wantAnon, status, path)
				assert.Equal(t, http.StatusOK, digestGet(t, base, path, "read", "s3cret"), "%s with credentials", path)
			}

			cancel()
			select {
			case code := <-done:
				assert.Equal(t, 0, code, "exit code (stderr: %s)", stderr.String())
			case <-time.After(10 * time.Second):
				t.Fatal("Run did not return after cancellation")
			}
		})
	}
}

// digestGet requests base+path, answers the Digest SHA-256 challenge with
// user and pass, and returns the final status code.
func digestGet(t *testing.T, base, path, user, pass string) int {
	t.Helper()

	do := func(auth string) *http.Response {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+path, nil)
		require.NoError(t, err)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		return resp
	}
	hexSHA := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:])
	}

	resp := do("")
	if resp.StatusCode != http.StatusUnauthorized {
		return resp.StatusCode
	}
	_, nonce, found := strings.Cut(resp.Header.Get("WWW-Authenticate"), `nonce="`)
	require.True(t, found, "challenge without nonce")
	nonce, _, _ = strings.Cut(nonce, `"`)

	ha1 := hexSHA(user + ":Linkz:" + pass)
	ha2 := hexSHA("GET:" + path)
	response := hexSHA(ha1 + ":" + nonce + ":00000001:c1:auth:" + ha2)
	return do(fmt.Sprintf(`Digest username=%q, realm="Linkz", nonce=%q, uri=%q, algorithm=SHA-256, qop=auth, nc=00000001, cnonce="c1", response=%q`,
		user, nonce, path, response)).StatusCode
}

func TestLoadLinkzFileRepairs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkz.json")
	original := `{"bookmarks":[` +
		`{"guid":"` + testGUID + `","url":"https://ok.example","tags":["fine"]},` +
		`{"guid":"","url":"https://a.example","tags":["two words"],"extra":true}]}`
	require.NoError(t, os.WriteFile(path, []byte(original), 0o600))
	before := time.Now().UTC().Add(-time.Second)

	loaded, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	assert.Equal(t, 1, loaded.Repaired)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	reread, err := linkz.Parse(path, data)
	require.NoError(t, err)
	require.Len(t, reread.Bookmarks, 2)
	ok, fixed := reread.Bookmarks[0], reread.Bookmarks[1]
	assert.Equal(t, testGUID, ok.GUID)
	assert.True(t, ok.UpdatedAt.IsZero(), "unchanged bookmarks keep updated_at")
	assert.Equal(t, loaded.File.Bookmarks[1].GUID, fixed.GUID, "the served data matches the file")
	assert.NotEmpty(t, fixed.GUID)
	assert.Equal(t, []string{"two_words"}, fixed.Tags)
	assert.True(t, fixed.UpdatedAt.After(before), "updated_at %v", fixed.UpdatedAt)
	assert.Contains(t, string(data), `"extra": true`, "unknown members survive")

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "permissions are kept")
	assert.Equal(t, info.ModTime(), loaded.ModTime)

	again, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	assert.Equal(t, 0, again.Repaired)
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(data), string(after), "a repaired file is not rewritten again")
}

func TestSummaryShowsRepairs(t *testing.T) {
	var out bytes.Buffer
	loaded := &loadedFile{Path: "/x.json", File: &linkz.File{}, Repaired: 3}
	require.NoError(t, writeSummary(&out, testVersion, "", loaded, "http://localhost:1/ui/"))
	assert.Contains(t, out.String(), "  Bookmarks:    0 in 0 folders\n  Repaired:     3 bookmarks (ids, tags); file rewritten\n\n  ➜  Web UI:  http://localhost:1/ui/\n\n")
}

func TestLoadLinkzFileRepairsThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real", "linkz.json")
	link := filepath.Join(dir, "linkz.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	require.NoError(t, os.WriteFile(target, []byte(`{"bookmarks":[{"url":"https://a.example"}]}`), 0o644))
	require.NoError(t, os.Symlink(target, link))

	loaded, err := loadLinkzFile(link, "")
	require.NoError(t, err)
	assert.Equal(t, 1, loaded.Repaired)

	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.Equal(t, os.ModeSymlink, info.Mode()&os.ModeSymlink, "the link stays a link")
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Contains(t, string(data), loaded.File.Bookmarks[0].GUID, "the real file is repaired")
	entries, err := os.ReadDir(filepath.Dir(target))
	require.NoError(t, err)
	require.Len(t, entries, 2, "only the bookmark file and its lock remain")
	assert.Equal(t, ".linkz.json.lock", entries[0].Name())
}

func TestLoadLinkzFileMergesHashTagWithPlainTag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkz.json")
	data := `{"bookmarks":[{"url":"https://a.example","tags":["#tag_name","tag_name"]},` +
		`{"url":"https://b.example","tags":["tag_name","#tag_name"]}]}`
	require.NoError(t, os.WriteFile(path, []byte(data), 0o644))

	loaded, err := loadLinkzFile(path, "")
	require.NoError(t, err)

	require.NoError(t, loaded.RewriteErr)
	for _, b := range loaded.File.Bookmarks {
		assert.Equal(t, []string{"tag_name"}, b.Tags, b.URL)
	}
	again, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	assert.Zero(t, again.Repaired, "the rewritten file needs no repair")
	assert.Equal(t, []string{"tag_name"}, again.File.Bookmarks[0].Tags)
}

func TestLoadLinkzFileServesRepairsWhenFileIsReadOnly(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write to read-only directories")
	}
	dir := filepath.Join(t.TempDir(), "ro")
	require.NoError(t, os.Mkdir(dir, 0o755))
	path := filepath.Join(dir, "linkz.json")
	original := `{"bookmarks":[{"url":"https://a.example","tags":["two words"]}]}`
	require.NoError(t, os.WriteFile(path, []byte(original), 0o444))
	require.NoError(t, os.Chmod(dir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	loaded, err := loadLinkzFile(path, "")
	require.NoError(t, err)

	assert.Equal(t, 1, loaded.Repaired)
	require.ErrorIs(t, loaded.RewriteErr, os.ErrPermission)
	assert.NotEmpty(t, loaded.File.Bookmarks[0].GUID, "the repaired data is served")
	assert.Equal(t, []string{"two_words"}, loaded.File.Bookmarks[0].Tags)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, original, string(data), "the file is left alone")

	var out bytes.Buffer
	require.NoError(t, writeSummary(&out, testVersion, "", loaded, "http://localhost:1/ui/"))
	assert.Contains(t, out.String(), "Repaired:     1 bookmark (ids, tags); file NOT rewritten")
}

func TestPlural(t *testing.T) {
	assert.Equal(t, "0 folders", plural(0, "folder"))
	assert.Equal(t, "1 folder", plural(1, "folder"))
	assert.Equal(t, "2 folders", plural(2, "folder"))
}

func TestIsTerminal(t *testing.T) {
	assert.False(t, isTerminal(&bytes.Buffer{}))

	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	require.NoError(t, err)
	defer f.Close()
	assert.False(t, isTerminal(f), "a regular file is no terminal")
}

// newTestStore writes a linkz file with one bookmark, testGUID tagged "a",
// and returns a store for it.
func newTestStore(t *testing.T, dir string) (*store, string) {
	t.Helper()
	path := filepath.Join(dir, "linkz.json")
	content := `{"bookmarks":[{"guid":"` + testGUID + `","url":"https://a.example","tags":["a"],"extra":1}]}`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	loaded, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	s, err := newStore(loaded, "")
	require.NoError(t, err)
	s.now = func() time.Time { return time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC) }
	return s, path
}

func TestNewerWriterReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkz.json")
	original := []byte(`{"minWriterVersion":3,"bookmarks":[{"url":"https://future.example"}]}`)
	require.NoError(t, os.WriteFile(path, original, 0o600))
	loaded, err := loadLinkzFile(path, "secret")
	require.NoError(t, err)
	assert.NotEmpty(t, loaded.File.Bookmarks[0].GUID)
	assert.False(t, loaded.Encrypted)
	var out bytes.Buffer
	require.NoError(t, writeSummary(&out, testVersion, "", loaded, "http://localhost/"))
	assert.Contains(t, out.String(), "upgrade Linkz")

	s, err := newStore(loaded, "secret")
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodDelete, "/bookmarks/"+loaded.File.Bookmarks[0].GUID, nil)
	rec := httptest.NewRecorder()
	server.NewHandler(s, os.DirFS(t.TempDir()), testVersion, nil, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Contains(t, rec.Body.String(), "upgrade Linkz")
	assert.True(t, s.HasURL("https://future.example"))
	assert.Equal(t, original, mustReadFile(t, path))
}

func TestNewerWriterArrivesOnDisk(t *testing.T) {
	for _, when := range []string{"poll", "save"} {
		t.Run(when, func(t *testing.T) {
			s, path := newTestStore(t, t.TempDir())
			_, err := s.AddLink("", "", "https://local.example", "", nil, "")
			require.NoError(t, err)
			assert.Contains(t, string(mustReadFile(t, path)), `"minWriterVersion": 2`)
			future := []byte(`{"minWriterVersion":3,"bookmarks":[{"url":"https://future.example"}]}`)
			require.NoError(t, os.WriteFile(path, future, 0o600))
			logger := slog.New(slog.DiscardHandler)
			if when == "poll" {
				s.Poll(logger)
			}
			_, err = s.AddFolder("", "draft", "", 0)
			require.ErrorIs(t, err, linkz.ErrUpgradeRequired)
			assert.True(t, s.HasURL("https://future.example"))
			assert.Equal(t, future, mustReadFile(t, path))

			require.NoError(t, os.WriteFile(path, []byte(linkzJSON("compatible")), 0o600))
			s.Poll(logger)
			_, err = s.AddTag(testGUID, "works")
			require.NoError(t, err)
			assert.False(t, s.HasURL("https://future.example"))
		})
	}
}

func TestStoreAddTag(t *testing.T) {
	s, path := newTestStore(t, t.TempDir())

	tags, err := s.AddTag(testGUID, "two words")
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "two_words"}, tags)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"tags": [`+"\n"+`        "a",`+"\n"+`        "two_words"`)
	assert.Contains(t, string(data), `"updated_at": "2026-12-03T10:00:00Z"`)
	assert.Contains(t, string(data), `"extra": 1`, "unknown members survive")
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, iofs.FileMode(0o600), info.Mode().Perm())
	assert.Contains(t, string(s.JSON()), `"two_words"`, "GET /data serves the new tag")

	// A second change still works: the store keeps track of its own write.
	_, err = s.AddTag(testGUID, "b")
	require.NoError(t, err)

	_, err = s.AddTag(testGUID, "b")
	require.ErrorIs(t, err, linkz.ErrDuplicateTag)
	_, err = s.AddTag("nope", "b")
	require.ErrorIs(t, err, linkz.ErrBookmarkNotFound)
}

func TestStoreAddTagMergesFileChangedOnDisk(t *testing.T) {
	s, path := newTestStore(t, t.TempDir())
	events, cancel := s.Subscribe()
	defer cancel()
	// Another computer added a bookmark.
	edited := `{"bookmarks":[{"guid":"` + testGUID + `","url":"https://a.example","tags":["a"],"extra":1},
		{"guid":"9m4e2mr0ui3e8a215n50","url":"https://other.example"}]}`
	require.NoError(t, os.WriteFile(path, []byte(edited), 0o600))
	require.NoError(t, os.Chtimes(path, time.Time{}, time.Now().Add(time.Minute)))

	tags, err := s.AddTag(testGUID, "b")

	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, tags)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "https://other.example", "the bookmark from disk is kept")
	assert.Contains(t, string(data), `"b"`, "the new tag is saved")
	assert.Equal(t, server.Event{Type: server.EventReload}, <-events, "other pages reload")
	assert.Empty(t, events, "one event for the merge and the change")
}

func TestConcurrentStoresPreserveAdditions(t *testing.T) {
	first, path := newTestStore(t, t.TempDir())
	loaded, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	second, err := newStore(loaded, "")
	require.NoError(t, err)

	start := make(chan struct{})
	done := make(chan error, 2)
	for i, s := range []*store{first, second} {
		go func() {
			<-start
			_, err := s.AddLink("", "", fmt.Sprintf("https://%d.example", i), "", nil, "")
			done <- err
		}()
	}
	close(start)
	for range 2 {
		assert.NoError(t, <-done)
	}
	got, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	assert.True(t, got.File.HasURL("https://0.example"))
	assert.True(t, got.File.HasURL("https://1.example"))
}

func TestStoreCannotWriteWithoutLock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "linkz.json")
	original := []byte(`{"bookmarks":[{"url":"https://a.example"}]}`)
	require.NoError(t, os.WriteFile(path, original, 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".linkz.json.lock"), 0o700))

	loaded, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	require.Error(t, loaded.RewriteErr)
	s, err := newStore(loaded, "")
	require.NoError(t, err)
	assert.True(t, s.HasURL("https://a.example"))
	_, err = s.AddLink("", "", "https://new.example", "", nil, "")
	require.Error(t, err)
	assert.False(t, s.HasURL("https://new.example"))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, original, got)
}

func TestStoreSaveDetectsSameSizeAndTime(t *testing.T) {
	s, path := newTestStore(t, t.TempDir())
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, bytes.ReplaceAll(data, []byte("a.example"), []byte("z.example")), 0o600))
	require.NoError(t, os.Chtimes(path, s.loaded.ModTime, s.loaded.ModTime))
	_, err = s.AddLink("", "", "https://new.example", "", nil, "")
	require.NoError(t, err)
	assert.True(t, s.HasURL("https://z.example"))
}

func TestStoreMergesOverwrittenFile(t *testing.T) {
	s, path := newTestStore(t, t.TempDir())
	logger := slog.New(slog.DiscardHandler)
	_, err := s.AddLink("", "mine", "https://mine.example", "", nil, "")
	require.NoError(t, err)
	_, err = s.Delete(testGUID)
	require.NoError(t, err)

	// A sync tool replaces the file with the other computer's copy: it still
	// has the deleted bookmark and adds one of its own.
	other := `{"bookmarks":[{"guid":"` + testGUID + `","url":"https://a.example","tags":["a"],"extra":1},
		{"guid":"9m4e2mr0ui3e8a215n50","url":"https://other.example"}]}`
	require.NoError(t, os.WriteFile(path, []byte(other), 0o600))
	s.Poll(logger)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "https://mine.example", "the new bookmark is not lost")
	assert.Contains(t, string(data), "https://other.example", "theirs is kept")
	assert.NotContains(t, string(data), "https://a.example", "the deleted bookmark does not come back")
	assert.Contains(t, string(s.JSON()), "https://mine.example", "the merge is served")
	assert.Contains(t, string(s.JSON()), "https://other.example")
}

func TestStoreKeepsChangesOnDiskAfterOwnEdit(t *testing.T) {
	tests := []struct {
		name          string
		old, new      string
		want, wantNot string
	}{
		{name: "edited by hand", old: "https://a.example", new: "https://z.example", want: "https://z.example", wantNot: "https://a.example"},
		{name: "deleted elsewhere", want: `"bookmarks": []`, wantNot: testGUID},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, path := newTestStore(t, t.TempDir())
			_, err := s.Pin(testGUID, true)
			require.NoError(t, err)
			disk := []byte("{\n  \"bookmarks\": []\n}\n")
			if tc.old != "" {
				disk = bytes.Replace(mustReadFile(t, path), []byte(tc.old), []byte(tc.new), 1)
			}
			require.NoError(t, os.WriteFile(path, disk, 0o600))
			require.NoError(t, os.Chtimes(path, time.Time{}, time.Now().Add(time.Minute)))

			s.Poll(slog.New(slog.DiscardHandler))

			got := string(mustReadFile(t, path))
			assert.Contains(t, got, tc.want)
			assert.NotContains(t, got, tc.wantNot)
			assert.NotContains(t, string(s.JSON()), tc.wantNot)
		})
	}
}

func TestStoreAddTagUndoesWhenWriteFails(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write to read-only directories")
	}
	dir := filepath.Join(t.TempDir(), "ro")
	require.NoError(t, os.Mkdir(dir, 0o755))
	s, _ := newTestStore(t, dir)
	require.NoError(t, os.Chmod(dir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	before := string(s.JSON())

	_, err := s.AddTag(testGUID, "b")

	require.ErrorIs(t, err, os.ErrPermission)
	b := s.loaded.File.Bookmarks[0]
	assert.Equal(t, []string{"a"}, b.Tags)
	assert.True(t, b.UpdatedAt.IsZero())
	assert.Equal(t, before, string(s.JSON()))
}

func TestStoreMove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkz.json")
	content := `{"bookmarks":[` +
		`{"guid":"aaaaaaaaaaaaaaaaaaa0","url":"https://a.example"},` +
		`{"guid":"bbbbbbbbbbbbbbbbbbb0","title":"F","children":[{"guid":"ccccccccccccccccccc0","url":"https://c.example"}]}]}`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	loaded, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	s, err := newStore(loaded, "")
	require.NoError(t, err)

	data, err := s.Move("aaaaaaaaaaaaaaaaaaa0", "bbbbbbbbbbbbbbbbbbb0")
	require.NoError(t, err)

	var got linkz.File
	require.NoError(t, json.Unmarshal(data, &got))
	require.Len(t, got.Bookmarks, 1)
	require.Len(t, got.Bookmarks[0].Children, 2)
	assert.Equal(t, "aaaaaaaaaaaaaaaaaaa0", got.Bookmarks[0].Children[1].GUID)
	onDisk, err := os.ReadFile(path)
	require.NoError(t, err)
	reread, err := linkz.Parse(path, onDisk)
	require.NoError(t, err, "the written file is valid")
	assert.Equal(t, "aaaaaaaaaaaaaaaaaaa0", reread.Bookmarks[0].Children[1].GUID)

	_, err = s.Move("ccccccccccccccccccc0", "")
	require.NoError(t, err)
	_, err = s.Move("aaaaaaaaaaaaaaaaaaa0", "")
	require.NoError(t, err, "the last bookmark may leave a folder")

	onDisk, err = os.ReadFile(path)
	require.NoError(t, err)
	reread, err = linkz.Parse(path, onDisk)
	require.NoError(t, err, "a file with an empty folder is valid")
	assert.True(t, reread.Bookmarks[0].IsFolder())
	assert.Empty(t, reread.Bookmarks[0].Children)
	assert.Contains(t, string(s.JSON()), `"children":[]`, "GET /data serves the empty folder")

	// The empty folder can take a bookmark again, through the store's copy.
	_, err = s.Move("aaaaaaaaaaaaaaaaaaa0", "bbbbbbbbbbbbbbbbbbb0")
	require.NoError(t, err)
}

func TestStoreMoveToSameFolderDoesNotWrite(t *testing.T) {
	s, path := newTestStore(t, t.TempDir())
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	require.NoError(t, os.Chtimes(path, old, old))
	s.loaded.ModTime = old

	_, err := s.Move(testGUID, "")

	require.NoError(t, err)
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(old), "the file is not rewritten")
}

func TestEditRejectsStaleDraft(t *testing.T) {
	for _, source := range []string{"another tab", "another process"} {
		t.Run(source, func(t *testing.T) {
			s, path := newTestStore(t, t.TempDir())
			writer := s
			if source == "another process" {
				loaded, err := loadLinkzFile(path, "")
				require.NoError(t, err)
				writer, err = newStore(loaded, "")
				require.NoError(t, err)
			}
			_, err := writer.AddTag(testGUID, "new")
			require.NoError(t, err)
			before := mustReadFile(t, path)
			body := `{"original":{"url":"https://a.example","tags":["a"]},"title":"draft","tags":["a"]}`
			req := httptest.NewRequest(http.MethodPost, "/bookmarks/"+testGUID+"/edit", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			server.NewHandler(s, os.DirFS(t.TempDir()), testVersion, nil, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)
			assert.Equal(t, http.StatusConflict, rec.Code)
			assert.Contains(t, rec.Body.String(), "reopen")
			assert.Equal(t, before, mustReadFile(t, path))
			assert.Contains(t, string(s.JSON()), `"tags":["a","new"]`)
		})
	}
}

func TestStaleEditKeepsUnrelatedChanges(t *testing.T) {
	s, path := newTestStore(t, t.TempDir())
	original := s.loaded.File.Find(testGUID)
	_, err := s.AddLink("", "mine", "https://mine.example", "", nil, "")
	require.NoError(t, err)
	// A synced copy changes the URL without updating the timestamp.
	require.NoError(t, os.WriteFile(path, []byte(linkzJSON("external")), 0o600))
	_, err = s.Edit(testGUID, server.BookmarkEdit{Original: original, Title: "draft"})
	require.ErrorIs(t, err, server.ErrConflict)
	got, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	assert.True(t, got.File.HasURL("https://mine.example"))
	assert.Equal(t, "external", got.File.Find(testGUID).Title)
}

func TestStoreEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkz.json")
	content := `{"bookmarks":[{"guid":"` + testGUID + `","title":"Old","notes":"old","children":[]}]}`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	loaded, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	s, err := newStore(loaded, "")
	require.NoError(t, err)

	data, err := s.Edit(testGUID, server.BookmarkEdit{Title: "New title", Notes: "line 1\nline 2", Original: &linkz.Bookmark{Title: "Old", Notes: "old"}})

	require.NoError(t, err)
	assert.Contains(t, string(data), `"title":"New title"`)
	reread, err := linkz.Parse(path, mustReadFile(t, path))
	require.NoError(t, err)
	b := reread.Bookmarks[0]
	assert.Equal(t, "New title", b.Title)
	assert.Equal(t, "line 1\nline 2", b.Notes)
	assert.False(t, b.UpdatedAt.IsZero())
	assert.True(t, b.IsFolder(), "the empty folder stays a folder")

	_, err = s.Edit("nope", server.BookmarkEdit{Title: "x"})
	require.ErrorIs(t, err, linkz.ErrBookmarkNotFound)

	link := "not a url"
	_, err = s.Edit(testGUID, server.BookmarkEdit{Title: "x", URL: &link})
	require.ErrorIs(t, err, linkz.ErrInvalidURL)
	assert.Contains(t, string(s.JSON()), `"title":"New title"`, "a failed edit changes nothing")
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return data
}

// The example config must stay valid once its settings are uncommented.
func TestExampleConfigParses(t *testing.T) {
	setting := regexp.MustCompile(`(?m)^# (\w+ = )`)
	config := setting.ReplaceAllString(string(example.ConfigTOML), "$1")
	require.Len(t, setting.FindAllString(string(example.ConfigTOML), -1), 10, "settings in the example")

	got := runCLI(t, map[string]string{defaultConfigFile: config}, "-schema")

	assert.Equal(t, 0, got.code, "exit code (stderr: %s)", got.stderr)
}

func TestLoadLinkzFileEncrypts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkz.json")
	plain := linkzJSON("x")
	require.NoError(t, os.WriteFile(path, []byte(plain), 0o600))

	loaded, err := loadLinkzFile(path, "secret")
	require.NoError(t, err)
	require.NoError(t, loaded.RewriteErr)
	assert.True(t, loaded.Encrypted, "a plain file is encrypted on the first read")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.True(t, vault.IsEncrypted(data))
	assert.NotContains(t, string(data), "example.com")

	// Changes are written encrypted too.
	s, err := newStore(loaded, "")
	require.NoError(t, err)
	_, err = s.AddTag(testGUID, "new")
	require.NoError(t, err)

	again, err := loadLinkzFile(path, "secret")
	require.NoError(t, err)
	assert.False(t, again.Encrypted, "an encrypted file is not rewritten")
	assert.NotNil(t, again.Key)
	assert.Equal(t, []string{"new"}, again.File.Find(testGUID).Tags)

	var out bytes.Buffer
	require.NoError(t, writeSummary(&out, testVersion, "", loaded, "u"))
	assert.Contains(t, out.String(), "Encrypted:    yes, encrypted now (AES-256)\n")
	out.Reset()
	require.NoError(t, writeSummary(&out, testVersion, "", again, "u"))
	assert.Contains(t, out.String(), "Encrypted:    yes (AES-256)\n")

	_, err = loadLinkzFile(path, "wrong")
	require.ErrorIs(t, err, vault.ErrWrongPassword)
	assert.Contains(t, err.Error(), "linkz_password")
	_, err = loadLinkzFile(path, "")
	require.ErrorIs(t, err, ErrLinkzFileEncrypted)
}

func TestRunDecrypt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkz.json")
	require.NoError(t, os.WriteFile(path, []byte(linkzJSON("x")), 0o600))
	loaded, err := loadLinkzFile(path, "secret")
	require.NoError(t, err)
	encrypted, err := os.ReadFile(path)
	require.NoError(t, err)
	want, err := linkz.Encode(loaded.File)
	require.NoError(t, err)

	got := runCLI(t, map[string]string{defaultConfigFile: "linkz_password = \"secret\"\n"}, "-decrypt", path)

	require.Equal(t, 0, got.code, "exit code (stderr: %s)", got.stderr)
	assert.Equal(t, string(want), got.stdout)
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, encrypted, after, "the file stays encrypted")

	got = runCLI(t, map[string]string{defaultConfigFile: "linkz_password = \"wrong\"\n"}, "-decrypt", path)
	assert.Equal(t, 1, got.code)
	assert.Contains(t, got.stderr, "wrong password or damaged file")
	assert.Empty(t, got.stdout)
}

func TestRunRefusesWrongLinkzPassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkz.json")
	require.NoError(t, os.WriteFile(path, []byte(linkzJSON("x")), 0o600))
	_, err := loadLinkzFile(path, "secret")
	require.NoError(t, err)

	got := runCLI(t, map[string]string{defaultConfigFile: "linkz_password = \"wrong\"\n"}, path)

	assert.Equal(t, 1, got.code)
	assert.Contains(t, got.stderr, "wrong password or damaged file")
	assert.Empty(t, got.stdout)
}

func TestRunWaitsForLinkzFileFromConfig(t *testing.T) {
	port := freePort(t)
	args := setupHome(t, map[string]string{
		defaultConfigFile: fmt.Sprintf("port = %d\npoll_interval = \"20ms\"\nlinkz_file = \"~/late.json\"\n", port),
	}, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var stderr syncBuffer
	done := make(chan int, 1)
	go func() { done <- Run(ctx, testVersion, args, io.Discard, &stderr) }()
	require.Eventually(t, func() bool { return strings.Contains(stderr.String(), "waiting for the linkz file") }, 5*time.Second, 10*time.Millisecond)

	require.NoError(t, os.WriteFile(filepath.Join(os.Getenv("HOME"), "late.json"), []byte(linkzJSON("late")), 0o600))
	_, body := httpGet(t, fmt.Sprintf("http://localhost:%d/data", port))
	assert.JSONEq(t, wantData("late"), body)

	cancel()
	assert.Equal(t, 0, <-done, "stderr: %s", stderr.String())
}

func TestRunStopsWhileWaitingForLinkzFile(t *testing.T) {
	args := setupHome(t, map[string]string{defaultConfigFile: "linkz_file = \"~/never.json\"\n"}, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var stderr syncBuffer
	done := make(chan int, 1)
	go func() { done <- Run(ctx, testVersion, args, io.Discard, &stderr) }()
	require.Eventually(t, func() bool { return strings.Contains(stderr.String(), "waiting for the linkz file") }, 5*time.Second, 10*time.Millisecond)

	cancel()

	assert.Equal(t, 0, <-done, "stderr: %s", stderr.String())
}

func TestStoreServesWhileFileIsLocked(t *testing.T) {
	s, path := newTestStore(t, t.TempDir())
	lock := lockLinkzFile(path) // as another computer would
	require.NoError(t, lock.err)
	require.NoError(t, os.WriteFile(path, []byte(linkzJSON("changed elsewhere")), 0o600))
	polled := make(chan struct{})
	go func() {
		defer close(polled)
		s.Poll(slog.New(slog.DiscardHandler))
	}()
	// Poll holds mu while it waits for the lock.
	require.Eventually(t, func() bool {
		if s.mu.TryLock() {
			s.mu.Unlock()
			return false
		}
		return true
	}, 5*time.Second, time.Millisecond)

	read := make(chan bool, 1)
	go func() { read <- len(s.JSON()) > 0 && s.HasURL("https://a.example") }()
	select {
	case ok := <-read:
		assert.True(t, ok)
	case <-time.After(5 * time.Second):
		t.Error("reading waits for the file lock")
	}

	var err error
	lock.release(&err)
	require.NoError(t, err)
	<-polled
	assert.Contains(t, string(s.JSON()), "changed elsewhere")
}

func TestStorePollRetriesUnreadableFile(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs file permissions that apply")
	}
	s, path := newTestStore(t, t.TempDir())
	events, cancel := s.Subscribe()
	defer cancel()
	logger := slog.New(slog.DiscardHandler)
	require.NoError(t, os.WriteFile(path, []byte(linkzJSON("changed elsewhere")), 0o600))
	require.NoError(t, os.Chmod(path, 0))

	s.Poll(logger)
	s.Poll(logger)

	require.Len(t, events, 1, "reported once")
	warning := <-events
	assert.Equal(t, server.EventWarning, warning.Type)
	late, cancelLate := s.Subscribe()
	defer cancelLate()
	require.Len(t, late, 1, "a page opened later is told too")
	assert.Equal(t, warning, <-late)

	require.NoError(t, os.Chmod(path, 0o600)) // changes neither size nor time
	s.Poll(logger)
	assert.Contains(t, string(s.JSON()), "changed elsewhere")
	after, cancelAfter := s.Subscribe()
	defer cancelAfter()
	assert.Empty(t, after, "the warning is over")
}

func TestStorePollWarnsAfterReload(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs file permissions that apply")
	}
	dir := t.TempDir()
	s, path := newTestStore(t, dir)
	_, err := s.AddLink("", "", "https://mine.example", "", nil, "")
	require.NoError(t, err)
	events, cancel := s.Subscribe()
	defer cancel()
	require.NoError(t, os.WriteFile(path, []byte(linkzJSON("changed elsewhere")), 0o600))
	require.NoError(t, os.Chmod(dir, 0o500)) // the merged file cannot be written
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	s.Poll(slog.New(slog.DiscardHandler))

	require.Len(t, events, 2)
	assert.Equal(t, server.EventReload, (<-events).Type)
	assert.Equal(t, server.EventWarning, (<-events).Type, "a reload ends earlier warnings, so this comes last")
}

func TestStoreKeepsRepeatedUnknownNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkz.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"bookmarks":[{"guid":"`+testGUID+`","url":"https://a.example","x":{"k":1,"k":2}}]}`), 0o600))
	loaded, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	s, err := newStore(loaded, "")
	require.NoError(t, err)

	_, err = s.AddTag(testGUID, "new")

	require.NoError(t, err)
	assert.Equal(t, 2, bytes.Count(mustReadFile(t, path), []byte(`"k"`)))
}

func TestStorePoll(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkz.json")
	require.NoError(t, os.WriteFile(path, []byte(linkzJSON("one")), 0o600))
	loaded, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	s, err := newStore(loaded, "")
	require.NoError(t, err)
	events, cancel := s.Subscribe()
	defer cancel()
	logger := slog.New(slog.DiscardHandler)
	// next returns the event the store sent, or "" for none.
	next := func() server.Event {
		select {
		case e := <-events:
			return e
		default:
			return server.Event{}
		}
	}
	// write changes the file as another program would; the size changes
	// too, so the test does not depend on the clock's resolution.
	write := func(data string) {
		require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
	}

	s.Poll(logger)
	assert.Equal(t, server.Event{}, next(), "an unchanged file sends nothing")

	_, err = s.AddTag(testGUID, "mine")
	require.NoError(t, err)
	assert.Equal(t, server.Event{Type: server.EventReload}, next(), "other pages show an own change")
	s.Poll(logger)
	assert.Equal(t, server.Event{}, next(), "polling does not report an own change again")

	_, err = s.Pin(testGUID, false)
	require.NoError(t, err)
	assert.Equal(t, server.Event{}, next(), "a change that changes nothing sends nothing")
	_, err = s.AddTag("nope", "x")
	require.Error(t, err)
	assert.Equal(t, server.Event{}, next(), "a failed change sends nothing")

	write("{broken")
	s.Poll(logger)
	e := next()
	assert.Equal(t, server.EventWarning, e.Type)
	assert.Contains(t, e.Message, "cannot be read")
	assert.Contains(t, string(s.JSON()), "mine", "the old bookmarks are still served")
	s.Poll(logger)
	assert.Equal(t, server.Event{}, next(), "a broken file is reported once")
	_, err = s.AddTag(testGUID, "lost")
	require.ErrorIs(t, err, ErrLinkzFileChanged, "no change overwrites the edited file")

	// Newer than the own tag above, so it wins.
	write(`{"bookmarks": [{"guid": "` + testGUID + `", "title": "two, edited elsewhere", "url": "https://example.com", "updated_at": "2099-01-01T00:00:00Z"}]}`)
	s.Poll(logger)
	assert.Equal(t, server.Event{Type: server.EventReload}, next())
	assert.Contains(t, string(s.JSON()), "two, edited elsewhere")
	_, err = s.AddTag(testGUID, "again")
	require.NoError(t, err, "changes are saved again")
	assert.Equal(t, server.Event{Type: server.EventReload}, next())

	require.NoError(t, os.Remove(path))
	s.Poll(logger)
	assert.Equal(t, server.EventWarning, next().Type, "a removed file is reported")
}

func TestPollIntervalConfig(t *testing.T) {
	tests := []struct {
		config  string
		want    time.Duration
		wantErr bool
	}{
		{config: "", want: DefaultPollInterval},
		{config: `poll_interval = "1m"`, want: time.Minute},
		{config: `poll_interval = "0"`, want: 0},
		{config: `poll_interval = "5"`, wantErr: true},
		{config: `poll_interval = "-1s"`, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.config, func(t *testing.T) {
			dir := t.TempDir()
			cfg := filepath.Join(dir, "c.toml")
			require.NoError(t, os.WriteFile(cfg, []byte(tc.config+"\n"), 0o600))
			var opts options
			cmd := newCommand(&opts, testVersion, io.Discard, io.Discard, slog.New(slog.DiscardHandler))

			err := parseArgs(cmd, &opts, []string{"-config", cfg})

			if tc.wantErr {
				require.ErrorIs(t, err, ErrInvalidConfigValue)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, opts.pollInterval)
		})
	}
}

func TestFaviconsConfig(t *testing.T) {
	for config, want := range map[string]bool{"": true, "favicons = true": true, "favicons = false": false} {
		t.Run(config, func(t *testing.T) {
			cfg := filepath.Join(t.TempDir(), "c.toml")
			require.NoError(t, os.WriteFile(cfg, []byte(config+"\n"), 0o600))
			var opts options
			cmd := newCommand(&opts, testVersion, io.Discard, io.Discard, slog.New(slog.DiscardHandler))
			require.NoError(t, parseArgs(cmd, &opts, []string{"-config", cfg}))
			assert.Equal(t, want, opts.favicons)

			require.NoError(t, os.WriteFile(cfg, []byte("favicons = \"maybe\"\n"), 0o600))
			cmd = newCommand(&opts, testVersion, io.Discard, io.Discard, slog.New(slog.DiscardHandler))
			require.ErrorIs(t, parseArgs(cmd, &opts, []string{"-config", cfg}), ErrInvalidConfigValue)
		})
	}
}

func TestStorePin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "linkz.json")
	require.NoError(t, os.WriteFile(path, []byte(linkzJSON("x")), 0o600))
	loaded, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	s, err := newStore(loaded, "")
	require.NoError(t, err)
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }

	_, err = s.Pin(testGUID, true)
	require.NoError(t, err)

	again, err := loadLinkzFile(path, "")
	require.NoError(t, err)
	b := again.File.Find(testGUID)
	assert.Contains(t, b.Tags, linkz.PinTag, "written to the file")
	assert.Equal(t, now, b.UpdatedAt)
	_, err = s.Pin("unknown", true)
	require.ErrorIs(t, err, linkz.ErrBookmarkNotFound)
}

// syncBuffer is a bytes.Buffer that is safe for concurrent use.
type syncBuffer struct {
	mu  sync.Mutex // guards buf
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRunRestartsOnConfigChange(t *testing.T) {
	portA, portB := freePort(t), freePort(t)
	config := func(port int, file string) string {
		return fmt.Sprintf("port = %d\nlinkz_file = %q\n", port, file)
	}
	args := setupHome(t, map[string]string{
		defaultConfigFile: config(portA, "~/a.json"),
		"a.json":          linkzJSON("one"),
		"b.json":          linkzJSON("two"),
	}, nil)
	configPath := filepath.Join(os.Getenv("HOME"), defaultConfigFile)
	// write changes the config file; the time moves on, so every write is
	// seen even when the size stays the same.
	mtime := time.Now()
	write := func(content string) {
		require.NoError(t, os.WriteFile(configPath, []byte(content), 0o600))
		mtime = mtime.Add(time.Second)
		require.NoError(t, os.Chtimes(configPath, mtime, mtime))
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var stderr syncBuffer
	done := make(chan int, 1)
	go func() { done <- run(ctx, testVersion, args, io.Discard, &stderr, 20*time.Millisecond) }()
	urlA, urlB := fmt.Sprintf("http://localhost:%d/data", portA), fmt.Sprintf("http://localhost:%d/data", portB)
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		require.Eventually(t, ok, 5*time.Second, 20*time.Millisecond, "%s; stderr:\n%s", what, stderr.String())
	}

	_, body := httpGet(t, urlA)
	assert.JSONEq(t, wantData("one"), body)

	write("port = \n")
	waitFor("a broken config is reported", func() bool { return strings.Contains(stderr.String(), "has errors") })
	_, body = httpGet(t, urlA)
	assert.JSONEq(t, wantData("one"), body, "the running config is kept")

	write(config(portB, "~/b.json"))
	_, body = httpGet(t, urlB)
	assert.JSONEq(t, wantData("two"), body, "restarted with the new port and file")

	require.NoError(t, os.WriteFile(filepath.Join(os.Getenv("HOME"), "broken.json"), []byte("{"), 0o600))
	write(config(portA, "~/broken.json"))
	waitFor("a config that cannot start is reported", func() bool { return strings.Contains(stderr.String(), "cannot start") })
	select {
	case code := <-done:
		t.Fatalf("Run returned %d instead of waiting for a fix", code)
	default:
	}

	write(config(portA, "~/a.json"))
	_, body = httpGet(t, urlA)
	assert.JSONEq(t, wantData("one"), body, "a fixed config starts it again")

	cancel()
	select {
	case code := <-done:
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after cancellation")
	}
}

func TestHintIfSlow(t *testing.T) {
	tests := []struct {
		name string
		wait time.Duration
		want bool
	}{
		{"opened in time", 4 * time.Second, false},
		{"still waiting", 6 * time.Second, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var log bytes.Buffer
				hint := hintIfSlow("/drive/linkz.json", slog.New(slog.NewTextHandler(&log, nil)))
				time.Sleep(tt.wait)
				hint.Stop()
				synctest.Wait()
				assert.Equal(t, tt.want, strings.Contains(log.String(), "/drive/linkz.json"), log.String())
			})
		})
	}
}

func TestUpdateUsesRunningServer(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/access", r.URL.Path)
		_, err := io.WriteString(w, `{"installation":{"kind":"homebrew"}}`)
		assert.NoError(t, err)
	})
	srv := httptest.NewServer(server.DigestAuth("", "secret", slog.New(slog.DiscardHandler))(h))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	for _, override := range []bool{false, true} {
		args := []string{"-update", "-config", "{home}/server.toml"}
		configPort := port
		if override {
			args = append(args, "-port", strconv.Itoa(port))
			configPort = 1
		}
		got := runCLI(t, map[string]string{"server.toml": fmt.Sprintf("port = %d\nwrite_password = \"secret\"\nbindExtern = true\n", configPort)}, args...)
		assert.Equal(t, 1, got.code)
		assert.Contains(t, got.stderr, "brew update")
		assert.NotContains(t, got.stderr, "secret")
	}
}

func TestAllowRemoteUpdates(t *testing.T) {
	for _, tc := range []struct {
		name, config  string
		want, invalid bool
	}{
		{"default", "", false, false},
		{"enabled", "allow_remote_updates = true", true, false},
		{"disabled", "allow_remote_updates = false", false, false},
		{"invalid", "allow_remote_updates = 'yes'", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseCLI(t, map[string]string{defaultConfigFile: tc.config + "\n"})
			if tc.invalid {
				require.ErrorContains(t, err, "allow_remote_updates")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, opts.allowRemoteUpdates)
			assert.False(t, opts.bindExtern)
		})
	}
}
