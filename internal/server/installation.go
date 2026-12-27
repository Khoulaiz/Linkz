package server

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// installation describes the running server without exposing its filesystem path.
type installation struct {
	Kind    string `json:"kind"`
	Archive string `json:"archive,omitempty"`
}

func detectInstallation(version string) (installation, error) {
	exe, err := os.Executable()
	if err != nil {
		return installation{Kind: "unknown"}, fmt.Errorf("locate Linkz: %w", err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return installation{Kind: "unknown"}, fmt.Errorf("resolve Linkz: %w", err)
	}
	return installationFor(exe, version, runtime.GOOS, runtime.GOARCH), nil
}

func installationFor(exe, version, platform, arch string) installation {
	build, _, _ := strings.Cut(version, " ")
	if build == "dev" || strings.Contains(build, "SNAPSHOT") {
		return installation{Kind: "development"}
	}
	// The cask links bin/Linkz to Caskroom/linkz/<version>/Linkz.
	parent := filepath.Dir(filepath.Dir(exe))
	if filepath.Base(parent) == "linkz" && filepath.Base(filepath.Dir(parent)) == "Caskroom" {
		return installation{Kind: "homebrew"}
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
