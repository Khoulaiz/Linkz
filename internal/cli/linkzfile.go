package cli

import (
	"errors"
	"fmt"
	iofs "io/fs"
	"os"

	"linkz/internal/linkz"
)

var (
	// ErrLinkzFileNotFound is returned when the linkz file does not exist.
	ErrLinkzFileNotFound = errors.New("linkz file does not exist")
	// ErrLinkzFileNotReadable is returned when the linkz file cannot be read.
	ErrLinkzFileNotReadable = errors.New("linkz file is not readable")
)

// loadLinkzFile reads, validates and parses the linkz file at path. path may
// be relative to the working directory and may start with "~" for the home
// directory.
func loadLinkzFile(path string) (*linkz.File, error) {
	resolved, err := expandHome(path)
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
	return f, nil
}
