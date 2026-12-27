package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// installation describes the running server without exposing its filesystem path.
type installation struct {
	direct  func(context.Context, string) error
	brew    string // Absolute path from the running cask, never supplied by the browser.
	Kind    string `json:"kind"`
	Archive string `json:"archive,omitempty"`
}

func detectInstallation(version string, restart func(string)) (installation, error) {
	exe, err := os.Executable()
	if err != nil {
		return installation{Kind: "unknown"}, fmt.Errorf("locate Linkz: %w", err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return installation{Kind: "unknown"}, fmt.Errorf("resolve Linkz: %w", err)
	}
	install := installationFor(exe, version, runtime.GOOS, runtime.GOARCH)
	if install.Kind == "standalone" && restart != nil {
		current, err := os.Stat(exe)
		if err != nil {
			return install, fmt.Errorf("stat Linkz: %w", err)
		}
		install.direct = func(ctx context.Context, tag string) error {
			if err := installRelease(ctx, releaseClient(), exe, current, version, tag, install.Archive); err != nil {
				return err
			}
			restart(exe)
			return nil
		}
	}
	return install, nil
}

func installationFor(exe, version, platform, arch string) installation {
	build, _, _ := strings.Cut(version, " ")
	if build == "dev" || strings.Contains(build, "SNAPSHOT") {
		return installation{Kind: "development"}
	}
	// The cask links bin/Linkz to Caskroom/linkz/<version>/Linkz.
	parent := filepath.Dir(filepath.Dir(exe))
	room := filepath.Dir(parent)
	if (platform == "darwin" || platform == "linux") && filepath.Base(exe) == "Linkz" &&
		filepath.Base(parent) == "linkz" && filepath.Base(room) == "Caskroom" {
		return installation{Kind: "homebrew", brew: filepath.Join(filepath.Dir(room), "bin", "brew")}
	}
	// Never treat an unfamiliar Homebrew layout as a standalone install.
	if strings.Contains(filepath.ToSlash(exe), "/Caskroom/") || strings.Contains(filepath.ToSlash(exe), "/Cellar/") {
		return installation{Kind: "unknown"}
	}
	// Archive names follow .goreleaser.yaml.
	name := map[string]string{"darwin": "Darwin", "linux": "Linux", "freebsd": "Freebsd", "windows": "Windows"}[platform]
	cpu := map[string]string{"amd64": "x86_64", "arm64": "arm64", "386": "i386"}[arch]
	binary, ext := "Linkz", ".tar.gz"
	if platform == "windows" {
		binary, ext = "Linkz.exe", ".zip"
	}
	if name == "" || cpu == "" || !strings.EqualFold(filepath.Base(exe), binary) {
		return installation{Kind: "unknown"}
	}
	return installation{Kind: "standalone", Archive: "Linkz_" + name + "_" + cpu + ext}
}
