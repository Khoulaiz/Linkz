// Package cli implements the linkz command-line interface.
package cli

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	iofs "io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/peterbourgon/ff/v4"
	"github.com/peterbourgon/ff/v4/ffhelp"
	"github.com/peterbourgon/ff/v4/fftoml"

	"linkz/frontend"
	"linkz/internal/example"
	"linkz/internal/favicon"
	"linkz/internal/schema"
	"linkz/internal/server"
)

const defaultConfigPath = "~/.config/linkz/config.toml"

// DefaultPollInterval is how often the linkz file is checked for changes
// unless poll_interval is set.
const DefaultPollInterval = 5 * time.Second

// configInterval is how often the config file is checked for changes.
const configInterval = 5 * time.Second

var (
	// ErrPrintFlags is returned when more than one of -exampleLinkz,
	// -exampleConfig, -schema and -decrypt is set.
	ErrPrintFlags = errors.New("-exampleLinkz, -exampleConfig, -schema and -decrypt cannot be used together")
	// ErrMissingArgument is returned when neither an argument nor linkz_file is given.
	ErrMissingArgument = errors.New("missing argument: provide an argument or set linkz_file in config")
	// ErrTooManyArguments is returned when more than one positional argument is given.
	ErrTooManyArguments = errors.New("too many arguments")
	// ErrInvalidConfigValue is returned for a config setting with a value
	// that cannot be used.
	ErrInvalidConfigValue = errors.New("invalid config value")
	// ErrUnsupportedConfigOption is returned for command-line-only options found in the config file.
	ErrUnsupportedConfigOption = errors.New("config option is not supported")
)

// options holds the values parsed from the command line and config file.
type options struct {
	configPath  string
	showExample bool
	showConfig  bool
	showSchema  bool
	// decrypt prints the linkz file, decrypted, instead of serving it.
	decrypt bool
	// showVersion prints the version instead of serving the linkz file.
	showVersion        bool
	update             bool
	hashPassword       string
	port               portValue
	bindExtern         bool
	allowRemoteUpdates bool
	adminPassword      string
	// password, if set, protects all endpoints with HTTP Digest auth. It is
	// only settable from the config file, so it never shows up in ps.
	password string
	// writePassword, if set, protects the endpoints that change bookmarks.
	// Like password, it is only settable from the config file.
	writePassword string
	// linkzFile is only settable from the config file.
	linkzFile string
	// pollInterval is how often the linkz file is checked for changes made
	// by others; 0 turns it off. Only settable from the config file.
	pollInterval time.Duration
	// favicons makes the server fetch the icons of the bookmarked sites.
	// Only settable from the config file.
	favicons bool
	// linkzPassword, if set, encrypts the linkz file (see package vault).
	// Like password, it is only settable from the config file.
	linkzPassword string
	// activeConfig is the absolute path of the config file that was read,
	// or empty if none was. It is set by parseArgs.
	activeConfig string
	// portArg and bindExternArg tell that -port and -bindExtern were given
	// on the command line, so they win over the config file. Set by parseArgs.
	portArg, bindExternArg bool
}

// FormatVersion returns "version (commit)", or only version if the commit is
// "unknown" or empty.
func FormatVersion(version, commit string) string {
	if commit == "" || commit == "unknown" {
		return version
	}
	return fmt.Sprintf("%s (%s)", version, commit)
}

// Run executes the linkz CLI with the given arguments and output streams,
// returning a process exit code; version is shown by -version and in the
// help. Unless -hash-password, -update, -version, -exampleLinkz, -exampleConfig, -schema or -decrypt is given, Run
// starts a web server and blocks until ctx is cancelled, then shuts the
// server down gracefully. Logs are written to stderr.
//
// While it serves, Run checks the config file for changes. A changed file
// without errors that changes a setting restarts the server with it; one
// with errors is logged and ignored.
func Run(ctx context.Context, version string, args []string, stdout, stderr io.Writer) int {
	return run(ctx, version, args, stdout, stderr, configInterval)
}

// run is Run, checking the config file every interval.
func run(ctx context.Context, version string, args []string, stdout, stderr io.Writer, interval time.Duration) int {
	logger := slog.New(slog.NewTextHandler(stderr, nil))

	parse := func() (*ff.Command, options, error) {
		var opts options
		cmd := newCommand(&opts, version, stdout, stderr, logger)
		err := parseArgs(cmd, &opts, args)
		return cmd, opts, err
	}
	cmd, opts, err := parse()
	if err != nil {
		if errors.Is(err, ff.ErrHelp) {
			if _, err := fmt.Fprintf(stdout, "%s\n", ffhelp.Command(cmd)); err != nil {
				fmt.Fprintf(stderr, "error: write help: %v\n", err)
				return 1
			}
			return 0
		}
		fmt.Fprintf(stderr, "%s\nerror: %v\n", ffhelp.Command(cmd), err)
		return 1
	}

	if opts.update || opts.hashPassword != "" {
		if err := cmd.Run(ctx); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		return 0
	}

	configPath, err := absPath(opts.configPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	reloads := make(chan *ff.Command)
	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	// Ends with watchCtx, when Run returns.
	go watchConfig(watchCtx, configPath, opts, parse, interval, reloads, logger)

	restarted := false
	for {
		runCtx, stopRun := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- cmd.Run(runCtx) }()
		select {
		case err = <-done:
			stopRun()
			if err == nil || !restarted || ctx.Err() != nil {
				if err != nil {
					fmt.Fprintf(stderr, "%s\nerror: %v\n", ffhelp.Command(cmd), err)
					return 1
				}
				return 0
			}
			// Keep running, so the next fix of the config file starts it again.
			logger.Error("cannot start with the changed config file; waiting for it to change again", "err", err)
			select {
			case cmd = <-reloads:
			case <-ctx.Done():
				return 0
			}
		case cmd = <-reloads:
			stopRun()
			if err := <-done; err != nil {
				logger.Error("stopping for the changed config file", "err", err)
			}
		}
		logger.Info("config file changed, restarting", "path", configPath)
		restarted = true
	}
}

// watchConfig checks the config file at path every interval until ctx is
// cancelled. When it changed, parses without errors and gives other options
// than current, the command parse built for it is sent to reloads. A file
// with errors is logged and skipped.
func watchConfig(ctx context.Context, path string, current options, parse func() (*ff.Command, options, error), interval time.Duration, reloads chan<- *ff.Command, logger *slog.Logger) {
	seen := stampOf(os.Stat(path))
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		cur := stampOf(os.Stat(path))
		if cur == seen {
			continue
		}
		seen = cur
		cmd, opts, err := parse()
		if err != nil {
			logger.Warn("config file changed but has errors; keeping the running config", "path", path, "err", err)
			continue
		}
		if opts == current {
			continue
		}
		current = opts
		select {
		case reloads <- cmd:
		case <-ctx.Done():
			return
		}
	}
}

// newCommand builds the linkz command, binding its flags to opts.
func newCommand(opts *options, version string, stdout, stderr io.Writer, logger *slog.Logger) *ff.Command {
	opts.port = DefaultPort
	opts.pollInterval = DefaultPollInterval
	opts.favicons = true

	stdFS := flag.NewFlagSet("Linkz", flag.ContinueOnError)
	stdFS.StringVar(&opts.configPath, "config", defaultConfigPath, "path to config file")
	stdFS.StringVar(&opts.hashPassword, "hash-password", "", "run Linkz -hash-password password (or write_password, admin_password, linkz_password). Enter the password twice at the hidden prompts. Paste the printed line into config.toml. For encrypted bookmarks use linkz_password [file] with the current password.")
	stdFS.BoolVar(&opts.update, "update", false, "update the running standalone Linkz server and restart it")
	stdFS.BoolVar(&opts.showVersion, "version", false, "print the version and exit")
	stdFS.BoolVar(&opts.showExample, "exampleLinkz", false, "print example linkz.json to stdout")
	stdFS.BoolVar(&opts.showConfig, "exampleConfig", false, "print example config.toml to stdout")
	stdFS.BoolVar(&opts.showSchema, "schema", false, "print the JSON schema for linkz files to stdout")
	stdFS.BoolVar(&opts.decrypt, "decrypt", false, "print the linkz file to stdout, decrypted with the key from the config file")
	stdFS.Var(&opts.port, "port", "TCP port for the web server (1-65535); overrides port in config")
	stdFS.BoolVar(&opts.bindExtern, "bindExtern", false, "listen on all network interfaces and accept any Host header; by default only localhost is served")

	return &ff.Command{
		Name:      "Linkz v." + version,
		ShortHelp: "A local distributed bookmarks management server for your new browser tab",
		Usage:     "Linkz [FLAGS] [<ARG>]",
		Flags:     ff.NewFlagSetFrom("Linkz", stdFS),
		Exec: func(ctx context.Context, posArgs []string) error {
			printing := opts.showVersion || opts.showExample || opts.showConfig || opts.showSchema || opts.decrypt
			if opts.hashPassword != "" {
				fileArg := len(posArgs) == 1 && opts.hashPassword == "linkz_password"
				if opts.update || opts.bindExternArg || opts.portArg || printing || (len(posArgs) > 0 && !fileArg) {
					return errors.New("use -hash-password SETTING on its own, optionally with -config or a bookmark file for linkz_password")
				}
				path := opts.linkzFile
				if len(posArgs) == 1 {
					path = posArgs[0]
				}
				return printPasswordHash(opts.hashPassword, path, stdout, func(prompt string) ([]byte, error) { return readPassword(stderr, prompt) })
			}
			if opts.update {
				if opts.bindExternArg || printing || len(posArgs) != 0 {
					return errors.New("-update only accepts -config and -port")
				}
				message, err := server.Update(ctx, uint16(opts.port), opts.password, opts.writePassword, func() ([]byte, error) {
					return readPassword(stderr, "Admin password: ")
				})
				if err != nil {
					return fmt.Errorf("update Linkz: %w", err)
				}
				if _, err := fmt.Fprintln(stdout, message); err != nil {
					return fmt.Errorf("write to stdout: %w", err)
				}
				return nil
			}
			if opts.showVersion {
				if _, err := fmt.Fprintln(stdout, version); err != nil {
					return fmt.Errorf("write to stdout: %w", err)
				}
				return nil
			}
			if opts.decrypt && (opts.showExample || opts.showConfig || opts.showSchema) {
				return ErrPrintFlags
			}
			var out []byte
			for _, p := range []struct {
				set  bool
				file []byte
			}{
				{opts.showExample, example.LinkzJSON},
				{opts.showConfig, example.ConfigTOML},
				{opts.showSchema, schema.LinkzFileJSON},
			} {
				if !p.set {
					continue
				}
				if out != nil {
					return ErrPrintFlags
				}
				out = p.file
			}
			if out != nil {
				if _, err := stdout.Write(out); err != nil {
					return fmt.Errorf("write to stdout: %w", err)
				}
				return nil
			}

			if len(posArgs) > 1 {
				return fmt.Errorf("%w: expected at most 1 argument, got %d", ErrTooManyArguments, len(posArgs))
			}

			target := opts.linkzFile
			if len(posArgs) == 1 {
				target = posArgs[0]
			}
			if target == "" {
				return ErrMissingArgument
			}

			if opts.decrypt {
				_, data, err := readLinkzFile(target, opts.linkzPassword)
				if err != nil {
					return err
				}
				if _, err := stdout.Write(data); err != nil {
					return fmt.Errorf("write to stdout: %w", err)
				}
				return nil
			}

			var loaded *loadedFile
			var err error
			if len(posArgs) == 1 {
				// Typed by the user, who should see at once that it is wrong.
				hint := hintIfSlow(target, logger)
				loaded, err = loadLinkzFile(target, opts.linkzPassword)
				hint.Stop()
			} else {
				loaded, err = waitForLinkzFile(ctx, target, opts.linkzPassword, cmp.Or(opts.pollInterval, DefaultPollInterval), logger)
			}
			if ctx.Err() != nil {
				return nil // stopped while waiting
			}
			if err != nil {
				return err
			}
			if loaded.RewriteErr != nil {
				logger.Warn("serving repaired bookmarks without saving them", "err", loaded.RewriteErr)
			}
			bookmarks, err := newStore(loaded, opts.linkzPassword)
			if err != nil {
				return err
			}
			settings, err := newConfigSettings(opts, posArgs, bookmarks)
			if err != nil {
				return err
			}
			if err := writeSummary(stdout, version, opts.activeConfig, loaded, uiURL(uint16(opts.port))); err != nil {
				return err
			}
			// Ends with ctx, when the server stops.
			go bookmarks.Watch(ctx, opts.pollInterval, logger)
			return serve(ctx, opts, bookmarks, settings, version, logger)
		},
	}
}

// serve runs the web server on port until ctx is cancelled. bookmarks is
// served under /data and changed through the API (see server.NewHandler, also
// for version),
// settings under server.SettingsPath and the icons of the bookmarked sites
// under server.FaviconPath, or none unless favicons is set. Unless bindExtern
// is set, the server listens on localhost only and rejects requests for other
// host names; with bindExtern it listens on all interfaces. A non-empty
// password requires HTTP Digest auth for every request, a non-empty
// writePassword for every change (see server.DigestAuth).
func serve(ctx context.Context, opts *options, bookmarks *store, settings server.Settings, version string, logger *slog.Logger) error {
	host := "localhost"
	if opts.bindExtern {
		host = ""
	}
	addr := net.JoinHostPort(host, opts.port.String())
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}
	ui, err := frontend.BuildFS()
	if err != nil {
		return fmt.Errorf("load frontend: %w", err)
	}
	mux := http.NewServeMux()
	mux.Handle(server.SettingsPath, server.NewSettingsHandler(settings, logger))
	var icons server.Favicons
	if opts.favicons {
		icons = favicon.New(logger)
	}
	mux.Handle(server.FaviconPath, server.NewFaviconHandler(bookmarks, icons, logger))
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	updated := make(chan string, 1)
	updates := &server.Updates{
		AllowRemote:   opts.allowRemoteUpdates,
		AdminPassword: opts.adminPassword,
		Restart: func(path string) {
			updated <- path
			stop()
		},
	}
	mux.Handle("/", server.NewHandler(bookmarks, ui, version, updates, logger))
	var handler http.Handler = mux
	if opts.password != "" || opts.writePassword != "" {
		handler = server.DigestAuth(opts.password, opts.writePassword, logger)(handler)
	}
	if !opts.bindExtern {
		handler = server.LocalhostOnly(logger)(handler)
	}
	if err := server.Serve(ctx, ln, handler, logger); err != nil {
		return fmt.Errorf("run server: %w", err)
	}
	select {
	case path := <-updated:
		logger.Info("restarting updated Linkz")
		return restartLinkz(path)
	default:
		return nil
	}
}

// parseArgs parses args and the config file into opts. Flags given on the
// command line take precedence over settings in the config file.
func parseArgs(cmd *ff.Command, opts *options, args []string) error {
	parseTOMLConfig := func(r io.Reader, set func(name, value string) error) error {
		return fftoml.Parse(r, func(name, value string) error {
			switch name {
			case "linkz_file":
				opts.linkzFile = value
				return nil
			case "password":
				opts.password = value
				return nil
			case "admin_password":
				opts.adminPassword = value
				return nil
			case "write_password":
				opts.writePassword = value
				return nil
			case "poll_interval":
				d, err := parsePollInterval(value)
				if err != nil {
					return err
				}
				opts.pollInterval = d
				return nil
			case "favicons", "allow_remote_updates":
				if value != "true" && value != "false" {
					return fmt.Errorf("%w: %s = %q, want true or false", ErrInvalidConfigValue, name, value)
				}
				if name == "favicons" {
					opts.favicons = value == "true"
				} else {
					opts.allowRemoteUpdates = value == "true"
				}
				return nil
			case "linkz_password":
				opts.linkzPassword = value
				return nil
			case "exampleLinkz", "exampleConfig", "schema", "decrypt", "update", "hash-password":
				return fmt.Errorf("%w: %q", ErrUnsupportedConfigOption, name)
			default:
				return set(name, value)
			}
		})
	}

	err := cmd.Parse(
		args,
		ff.WithConfigFileFlag("config"),
		ff.WithConfigFileParser(parseTOMLConfig),
		ff.WithConfigAllowMissingFile(),
		ff.WithFilesystem(expandHomeFS{}),
	)
	if err != nil {
		return err
	}

	if flag, ok := cmd.Flags.GetFlag("hash-password"); ok && flag.IsSet() {
		if opts.hashPassword == "" {
			return errors.New("-hash-password requires a setting name")
		}
	} else {
		for name, value := range map[string]string{
			"password": opts.password, "write_password": opts.writePassword,
			"admin_password": opts.adminPassword, "linkz_password": opts.linkzPassword,
		} {
			if err := validatePassword(name, value); err != nil {
				return err
			}
		}
	}

	// Ensure an explicitly provided -config file actually exists, while still
	// allowing the default ~/.config/linkz/config.toml to be absent.
	if cfgFlag, ok := cmd.Flags.GetFlag("config"); ok && cfgFlag.IsSet() {
		resolved, err := expandHome(opts.configPath)
		if err != nil {
			return err
		}
		if _, err := os.Stat(resolved); err != nil {
			return fmt.Errorf("config file: %w", err)
		}
	}

	// Parse the command line alone to learn which flags it sets.
	var argOpts options
	argCmd := newCommand(&argOpts, "", io.Discard, io.Discard, slog.New(slog.DiscardHandler))
	if err := argCmd.Parse(args); err != nil {
		return err
	}
	for name, isSet := range map[string]*bool{"port": &opts.portArg, "bindExtern": &opts.bindExternArg} {
		if f, ok := argCmd.Flags.GetFlag(name); ok {
			*isSet = f.IsSet()
		}
	}

	// Remember which config file was read; the default may be absent.
	resolved, err := absPath(opts.configPath)
	if err != nil {
		return fmt.Errorf("config file: %w", err)
	}
	switch _, err := os.Stat(resolved); {
	case err == nil:
		opts.activeConfig = resolved
	case !errors.Is(err, iofs.ErrNotExist):
		return fmt.Errorf("config file: %w", err)
	}

	return nil
}

// parsePollInterval parses the poll_interval setting.
func parsePollInterval(value string) (time.Duration, error) {
	d, err := time.ParseDuration(value)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("%w: poll_interval = %q, want a duration like \"5s\" or \"0\" to turn polling off", ErrInvalidConfigValue, value)
	}
	return d, nil
}

// expandHomeFS is an fs.FS that opens files from the OS filesystem after
// expanding a leading "~" to the user's home directory. It is stateless and
// safe for concurrent use.
type expandHomeFS struct{}

func (expandHomeFS) Open(name string) (iofs.File, error) {
	resolved, err := expandHome(name)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(resolved)
	if err != nil {
		return nil, fmt.Errorf("open config: %w", err)
	}
	return f, nil
}

func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, "~"+string(filepath.Separator)) {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("expand home directory: %w", err)
	}
	if path == "~" {
		return home, nil
	}
	return filepath.Join(home, path[2:]), nil
}
