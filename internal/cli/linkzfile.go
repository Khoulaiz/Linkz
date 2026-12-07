package cli

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"linkz/internal/linkz"
	"linkz/internal/server"
	"linkz/internal/vault"
)

var (
	// ErrLinkzFileNotFound is returned when the linkz file does not exist.
	ErrLinkzFileNotFound = errors.New("linkz file does not exist")
	// ErrLinkzFileNotReadable is returned when the linkz file cannot be read.
	ErrLinkzFileNotReadable = errors.New("linkz file is not readable")
	// ErrLinkzFileEncrypted is returned when the linkz file is encrypted but
	// no linkz_password is set.
	ErrLinkzFileEncrypted = errors.New("linkz file is encrypted; set linkz_password in the config file")
)

// loadedFile is a parsed linkz file together with where it came from.
type loadedFile struct {
	// Path is the absolute path of the file.
	Path string
	// ModTime is the file's modification time when it was read.
	ModTime time.Time
	// Perm holds the file's permission bits, kept when it is rewritten.
	Perm iofs.FileMode
	File *linkz.File
	// Repaired is the number of bookmarks fixed while loading; the file was
	// rewritten if it is not 0, unless RewriteErr is set. See linkz.Repair.
	Repaired int
	// RewriteErr is why the repaired file could not be written back. File
	// still holds the repaired bookmarks, but their new ids last only until
	// the next start. A plain file that should be encrypted stays plain.
	RewriteErr error
	// Key encrypts the file whenever it is written; nil for a plain file.
	Key *vault.Key
	// Encrypted tells that the file was plain and has been encrypted now;
	// it stays plain on disk if RewriteErr is set.
	Encrypted bool
}

// loadLinkzFile reads, validates and parses the linkz file at path. path may
// be relative to the working directory and may start with "~" for the home
// directory. Bookmarks that need a repair (see linkz.Repair) are fixed and the
// file is rewritten; a failed rewrite is reported in RewriteErr, not as error,
// so a read-only file can still be served.
//
// With a password, an encrypted file is decrypted (see package vault), and a
// plain file is read as is and rewritten encrypted. Without one, an encrypted
// file is refused with ErrLinkzFileEncrypted.
func loadLinkzFile(path, password string) (*loadedFile, error) {
	resolved, info, data, key, err := readLinkzFile(path, password)
	if err != nil {
		return nil, err
	}

	f, err := linkz.Parse(resolved, data)
	if err != nil {
		return nil, fmt.Errorf("parse linkz file: %w", err)
	}

	loaded := &loadedFile{Path: resolved, ModTime: info.ModTime(), Perm: info.Mode().Perm(), File: f, Key: key}
	// A plain file is always rewritten, to encrypt it.
	if password != "" && key == nil {
		if loaded.Key, err = vault.NewKey(password); err != nil {
			return nil, fmt.Errorf("encrypt linkz file: %w", err)
		}
		loaded.Encrypted = true
	}
	loaded.Repaired = linkz.Repair(f, time.Now().UTC().Truncate(time.Millisecond))
	if loaded.Repaired == 0 && !loaded.Encrypted {
		return loaded, nil
	}
	if err := rewriteLinkzFile(resolved, f, loaded.Perm, loaded.Key); err != nil {
		loaded.RewriteErr = err
		return loaded, nil
	}
	if info, err = os.Stat(resolved); err != nil {
		return nil, fmt.Errorf("rewrite repaired linkz file: %w", err)
	}
	loaded.ModTime = info.ModTime()
	return loaded, nil
}

// readLinkzFile reads the linkz file at path (see loadLinkzFile) and returns
// its absolute path, its file info and its contents, decrypted if the file is
// encrypted. key is the key of an encrypted file, nil for a plain one.
func readLinkzFile(path, password string) (resolved string, info iofs.FileInfo, data []byte, key *vault.Key, err error) {
	resolved, err = absPath(path)
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("linkz file %q: %w", path, err)
	}

	info, err = os.Stat(resolved)
	switch {
	case errors.Is(err, iofs.ErrNotExist):
		return "", nil, nil, nil, fmt.Errorf("%w: %s", ErrLinkzFileNotFound, resolved)
	case err != nil:
		return "", nil, nil, nil, fmt.Errorf("%w: %s: %w", ErrLinkzFileNotReadable, resolved, err)
	case info.IsDir():
		return "", nil, nil, nil, fmt.Errorf("%w: %s is a directory", ErrLinkzFileNotReadable, resolved)
	}

	data, err = os.ReadFile(resolved)
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("%w: %s: %w", ErrLinkzFileNotReadable, resolved, err)
	}
	if !vault.IsEncrypted(data) {
		return resolved, info, data, nil, nil
	}
	if password == "" {
		return "", nil, nil, nil, fmt.Errorf("%w: %s", ErrLinkzFileEncrypted, resolved)
	}
	if data, key, err = vault.Decrypt(data, password); err != nil {
		return "", nil, nil, nil, fmt.Errorf("decrypt linkz file %s (check linkz_password in the config file): %w", resolved, err)
	}
	return resolved, info, data, key, nil
}

// rewriteLinkzFile replaces the linkz file at path with f, encrypted with
// key unless key is nil.
func rewriteLinkzFile(path string, f *linkz.File, perm iofs.FileMode, key *vault.Key) error {
	data, err := linkz.Encode(f)
	if err != nil {
		return err
	}
	if key != nil {
		data = key.Encrypt(data)
	}
	// Write to the file a symlink points to; renaming over the link would
	// replace it with a copy and leave the real file unchanged.
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("rewrite linkz file: %w", err)
	}
	if err := replaceFile(target, data, perm); err != nil {
		return fmt.Errorf("rewrite linkz file: %w", err)
	}
	return nil
}

// ErrLinkzFileChanged is returned when a change cannot be saved because the
// linkz file was changed on disk after linkz read it.
var ErrLinkzFileChanged = fmt.Errorf("%w: the linkz file was changed on disk; restart linkz to load it", server.ErrConflict)

// store is the served linkz file; changes are written back to disk. It is
// safe for concurrent use.
type store struct {
	mu     sync.Mutex // guards loaded and data
	loaded *loadedFile
	data   []byte // loaded.File as JSON
	now    func() time.Time
}

func newStore(loaded *loadedFile) (*store, error) {
	data, err := jsonv2.Marshal(loaded.File)
	if err != nil {
		return nil, fmt.Errorf("encode linkz file: %w", err)
	}
	return &store{loaded: loaded, data: data, now: time.Now}, nil
}

// JSON returns the linkz file as JSON; callers must not modify it.
func (s *store) JSON() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data
}

// AddTag adds tag to the bookmark with guid and rewrites the linkz file.
// See change for when nothing changes.
func (s *store) AddTag(guid, tag string) ([]string, error) {
	var tags []string
	err := s.change(func(f *linkz.File) error {
		b := f.Find(guid)
		if b == nil {
			return fmt.Errorf("%w: %s", linkz.ErrBookmarkNotFound, guid)
		}
		if err := b.AddTag(tag, s.now().UTC().Truncate(time.Millisecond)); err != nil {
			return err
		}
		tags = b.Tags
		return nil
	})
	return tags, err
}

// Move moves the bookmark with guid into folder ("" for the top level),
// rewrites the linkz file and returns it as JSON. See change for when
// nothing changes.
func (s *store) Move(guid, folder string) ([]byte, error) {
	err := s.change(func(f *linkz.File) error {
		return f.Move(guid, folder, s.now().UTC().Truncate(time.Millisecond))
	})
	if err != nil {
		return nil, err
	}
	return s.JSON(), nil
}

// AddFolder adds an empty folder with title and notes to the folder with
// guid parent, or to the top level if parent is "", rewrites the linkz file
// and returns it as JSON.
func (s *store) AddFolder(parent, title, notes string) ([]byte, error) {
	err := s.change(func(f *linkz.File) error {
		_, err := f.AddFolder(parent, title, notes, s.now().UTC().Truncate(time.Millisecond))
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.JSON(), nil
}

// AddLink adds a bookmark with title, url, notes and tags to the folder with guid
// parent, or to the top level if parent is "", rewrites the linkz file and
// returns it as JSON.
func (s *store) AddLink(parent, title, url, notes string, tags []string) ([]byte, error) {
	err := s.change(func(f *linkz.File) error {
		_, err := f.AddLink(parent, title, url, notes, tags, s.now().UTC().Truncate(time.Millisecond))
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.JSON(), nil
}

// Delete removes the bookmark with guid, a folder with all it holds,
// rewrites the linkz file and returns it as JSON.
func (s *store) Delete(guid string) ([]byte, error) {
	if err := s.change(func(f *linkz.File) error { return f.Delete(guid) }); err != nil {
		return nil, err
	}
	return s.JSON(), nil
}

// Edit sets the title, notes and, unless nil, the URL and the tags of the
// bookmark with guid, rewrites the linkz file and returns it as JSON. See
// change for when nothing changes.
func (s *store) Edit(guid, title, notes string, url *string, tags []string) ([]byte, error) {
	err := s.change(func(f *linkz.File) error {
		b := f.Find(guid)
		if b == nil {
			return fmt.Errorf("%w: %s", linkz.ErrBookmarkNotFound, guid)
		}
		return b.Edit(title, notes, url, tags, s.now().UTC().Truncate(time.Millisecond))
	})
	if err != nil {
		return nil, err
	}
	return s.JSON(), nil
}

// change applies fn to a copy of the linkz file and saves it. Nothing changes
// if fn fails, if the file cannot be written, or if it was changed on disk
// since it was read (ErrLinkzFileChanged), so no edit is lost.
func (s *store) change(fn func(f *linkz.File) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var f linkz.File
	if err := jsonv2.Unmarshal(s.data, &f); err != nil {
		return fmt.Errorf("copy linkz file: %w", err)
	}
	if err := fn(&f); err != nil {
		return err
	}
	return s.save(&f)
}

// save writes f as the linkz file and makes it the served one. Callers hold mu.
func (s *store) save(f *linkz.File) error {
	data, err := jsonv2.Marshal(f)
	if err != nil {
		return fmt.Errorf("encode linkz file: %w", err)
	}
	if bytes.Equal(data, s.data) {
		return nil // e.g. a move into the folder the bookmark is in
	}
	info, err := os.Stat(s.loaded.Path)
	if err != nil {
		return fmt.Errorf("save linkz file: %w", err)
	}
	if !info.ModTime().Equal(s.loaded.ModTime) {
		return ErrLinkzFileChanged
	}
	if err := rewriteLinkzFile(s.loaded.Path, f, s.loaded.Perm, s.loaded.Key); err != nil {
		return err
	}
	if info, err = os.Stat(s.loaded.Path); err != nil {
		return fmt.Errorf("save linkz file: %w", err)
	}
	s.loaded.ModTime = info.ModTime()
	s.loaded.File = f
	s.data = data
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
