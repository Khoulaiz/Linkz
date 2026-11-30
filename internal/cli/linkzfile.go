package cli

import (
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"
	"time"

	"linkz/internal/linkz"
)

var (
	// ErrLinkzFileNotFound is returned when the linkz file does not exist.
	ErrLinkzFileNotFound = errors.New("linkz file does not exist")
	// ErrLinkzFileNotReadable is returned when the linkz file cannot be read.
	ErrLinkzFileNotReadable = errors.New("linkz file is not readable")
)

// loadedFile is a parsed linkz file together with where it came from.
type loadedFile struct {
	// Path is the absolute path of the file.
	Path string
	// ModTime is the file's modification time when it was read.
	ModTime time.Time
	File    *linkz.File
}

// loadLinkzFile reads, validates and parses the linkz file at path. path may
// be relative to the working directory and may start with "~" for the home
// directory.
func loadLinkzFile(path string) (*loadedFile, error) {
	resolved, err := absPath(path)
	if err != nil {
		return nil, fmt.Errorf("linkz file %q: %w", path, err)
	}

	info, err := os.Stat(resolved)
	switch {
	case errors.Is(err, iofs.ErrNotExist):
		return nil, fmt.Errorf("%w: %s", ErrLinkzFileNotFound, resolved)
	case err != nil:
		return nil, fmt.Errorf("%w: %s: %w", ErrLinkzFileNotReadable, resolved, err)
	case info.IsDir():
		return nil, fmt.Errorf("%w: %s is a directory", ErrLinkzFileNotReadable, resolved)
	}

	data, err := os.ReadFile(resolved)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrLinkzFileNotReadable, resolved, err)
	}

	f, err := linkz.Parse(resolved, data)
	if err != nil {
		return nil, fmt.Errorf("parse linkz file: %w", err)
	}
	return &loadedFile{Path: resolved, ModTime: info.ModTime(), File: f}, nil
}

// absPath expands a leading "~" in path and makes it absolute.
func absPath(path string) (string, error) {
	expanded, err := expandHome(path)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", fmt.Errorf("absolute path of %q: %w", path, err)
	}
	return abs, nil
}
