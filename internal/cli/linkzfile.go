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
	// Repaired is the number of bookmarks fixed while loading; the file was
	// rewritten if it is not 0, unless RewriteErr is set. See linkz.Repair.
	Repaired int
	// RewriteErr is why the repaired file could not be written back. File
	// still holds the repaired bookmarks, but their new ids last only until
	// the next start.
	RewriteErr error
}

// loadLinkzFile reads, validates and parses the linkz file at path. path may
// be relative to the working directory and may start with "~" for the home
// directory. Bookmarks that need a repair (see linkz.Repair) are fixed and the
// file is rewritten; a failed rewrite is reported in RewriteErr, not as error,
// so a read-only file can still be served.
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

	loaded := &loadedFile{Path: resolved, ModTime: info.ModTime(), File: f}
	loaded.Repaired = linkz.Repair(f, time.Now().UTC().Truncate(time.Millisecond))
	if loaded.Repaired == 0 {
		return loaded, nil
	}
	if err := rewriteLinkzFile(resolved, f, info.Mode().Perm()); err != nil {
		loaded.RewriteErr = err
		return loaded, nil
	}
	if info, err = os.Stat(resolved); err != nil {
		return nil, fmt.Errorf("rewrite repaired linkz file: %w", err)
	}
	loaded.ModTime = info.ModTime()
	return loaded, nil
}

// rewriteLinkzFile replaces the linkz file at path with f.
func rewriteLinkzFile(path string, f *linkz.File, perm iofs.FileMode) error {
	data, err := linkz.Encode(f)
	if err != nil {
		return err
	}
	// Write to the file a symlink points to; renaming over the link would
	// replace it with a copy and leave the real file unrepaired.
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("rewrite repaired linkz file: %w", err)
	}
	if err := replaceFile(target, data, perm); err != nil {
		return fmt.Errorf("rewrite repaired linkz file: %w", err)
	}
	return nil
}

// replaceFile writes data to path through a temporary file and a rename, so
// a failed write never leaves a truncated file behind.
func replaceFile(path string, data []byte, perm iofs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	defer os.Remove(tmp.Name()) // fails harmlessly after the rename
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", tmp.Name(), err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod %s: %w", tmp.Name(), err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", tmp.Name(), err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("rename %s: %w", tmp.Name(), err)
	}
	return nil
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
