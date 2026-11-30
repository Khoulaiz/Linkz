// Package frontend embeds the built SvelteKit app from the build directory.
package frontend

import (
	"embed"
	"fmt"
	"io/fs"
)

// buildFS holds the frontend build output. Run `task frontend:build` before
// compiling so the build directory exists.
//
//go:embed build/*
//go:embed build/_app/*
var buildFS embed.FS

// BuildFS returns the embedded frontend files with the build directory as
// root. The returned file system is read-only and safe for concurrent use.
func BuildFS() (fs.FS, error) {
	sub, err := fs.Sub(buildFS, "build")
	if err != nil {
		return nil, fmt.Errorf("frontend build directory: %w", err)
	}
	return sub, nil
}
