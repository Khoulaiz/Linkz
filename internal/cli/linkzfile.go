package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	iofs "io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gofrs/flock"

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
	digest [sha256.Size]byte // exact bytes on disk, including encryption
	// Path is the absolute path of the file.
	Path string
	// ModTime is the file's modification time when it was read.
	ModTime time.Time
	// Size is the file's size in bytes when it was read.
	Size int64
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

// hintIfSlow logs a hint after 5 seconds, unless the returned timer is stopped
// before. macOS blocks opening a file on an online drive until the user has
// allowed it on the desktop, and nothing else tells why Linkz does not answer.
func hintIfSlow(path string, logger *slog.Logger) *time.Timer {
	return time.AfterFunc(5*time.Second, func() {
		logger.Warn("still waiting to open the linkz file; on a Mac, look on its desktop for a question to allow the access", "path", path)
	})
}

// linkzLock belongs to one read-modify-write operation. Keep its file in
// place so a rename never separates a waiting writer from the next one.
type linkzLock struct {
	target string
	file   *flock.Flock
	err    error // allow read-only access when locking fails
}

func lockLinkzFile(path string) linkzLock {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return linkzLock{target: path, err: fmt.Errorf("resolve linkz file: %w", err)}
	}
	name := filepath.Join(filepath.Dir(target), "."+filepath.Base(target)+".lock")
	file := flock.New(name, flock.SetFlag(os.O_CREATE|os.O_RDWR))
	if err := file.Lock(); err != nil {
		return linkzLock{target: target, err: fmt.Errorf("lock linkz file: %w", err)}
	}
	return linkzLock{target: target, file: file}
}

func (l linkzLock) release(err *error) {
	if l.file != nil {
		if e := l.file.Unlock(); e != nil {
			*err = errors.Join(*err, fmt.Errorf("unlock linkz file: %w", e))
		}
	}
}

// waitForLinkzFile is loadLinkzFile, but as long as the file does not exist,
// it tries again every interval until ctx is cancelled: at login, the shared
// folder or network drive may not be there yet.
func waitForLinkzFile(ctx context.Context, path, password string, interval time.Duration, logger *slog.Logger) (*loadedFile, error) {
	for waiting := false; ; waiting = true {
		hint := hintIfSlow(path, logger)
		loaded, err := loadLinkzFile(path, password)
		hint.Stop()
		if !errors.Is(err, ErrLinkzFileNotFound) {
			return loaded, err
		}
		if !waiting {
			logger.Warn("waiting for the linkz file to appear; check linkz_file in the config file if it should be there", "err", err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}
	}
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
func loadLinkzFile(path, password string) (loaded *loadedFile, err error) {
	path, err = absPath(path)
	if err != nil {
		return nil, fmt.Errorf("resolve linkz file: %w", err)
	}
	lock := lockLinkzFile(path)
	defer lock.release(&err)
	return lock.load(path, password)
}

func (l linkzLock) load(path, password string) (*loadedFile, error) {
	loaded, data, err := readTarget(path, l.target, password)
	if err != nil {
		return nil, err
	}

	f, err := linkz.Parse(path, data)
	if err != nil {
		return nil, fmt.Errorf("parse linkz file: %w", err)
	}

	loaded.File = f
	// The UI needs unique IDs even when repairs can only be made in memory.
	repaired := linkz.Repair(f, time.Now().UTC().Truncate(time.Millisecond))
	if f.NeedsUpgrade() {
		return loaded, nil
	}
	loaded.Repaired = repaired
	// A plain file is always rewritten, to encrypt it.
	if password != "" && loaded.Key == nil {
		if loaded.Key, err = vault.NewKey(password); err != nil {
			return nil, fmt.Errorf("encrypt linkz file: %w", err)
		}
		loaded.Encrypted = true
	}
	if loaded.Repaired == 0 && !loaded.Encrypted {
		return loaded, nil
	}
	loaded.RewriteErr = l.rewrite(loaded, f)
	if loaded.RewriteErr == nil {
		f.MinWriterVersion = linkz.WriterVersion
	}
	return loaded, nil
}

// readLinkzFile reads metadata and decrypted contents without parsing or rewriting.
func readLinkzFile(path, password string) (*loadedFile, []byte, error) {
	resolved, err := absPath(path)
	if err != nil {
		return nil, nil, fmt.Errorf("linkz file %q: %w", path, err)
	}

	return readTarget(resolved, resolved, password)
}

// Keep the configured path for polling and errors, but read the locked target.
func readTarget(path, target, password string) (*loadedFile, []byte, error) {
	info, err := os.Stat(target)
	switch {
	case errors.Is(err, iofs.ErrNotExist):
		return nil, nil, fmt.Errorf("%w: %s", ErrLinkzFileNotFound, path)
	case err != nil:
		return nil, nil, fmt.Errorf("%w: %s: %w", ErrLinkzFileNotReadable, path, err)
	case info.IsDir():
		return nil, nil, fmt.Errorf("%w: %s is a directory", ErrLinkzFileNotReadable, path)
	}

	data, err := os.ReadFile(target)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %s: %w", ErrLinkzFileNotReadable, path, err)
	}
	loaded := &loadedFile{Path: path, ModTime: info.ModTime(), Size: info.Size(), Perm: info.Mode().Perm(), digest: sha256.Sum256(data)}
	if !vault.IsEncrypted(data) {
		return loaded, data, nil
	}
	if password == "" {
		return nil, nil, fmt.Errorf("%w: %s", ErrLinkzFileEncrypted, path)
	}
	if data, loaded.Key, err = vault.Decrypt(data, password); err != nil {
		return nil, nil, fmt.Errorf("decrypt linkz file %s (check linkz_password in the config file): %w", path, err)
	}
	return loaded, data, nil
}

func (l linkzLock) rewrite(loaded *loadedFile, f *linkz.File) error {
	if l.err != nil {
		return l.err
	}
	data, err := linkz.Encode(f)
	if err != nil {
		return err
	}
	if loaded.Key != nil {
		data = loaded.Key.Encrypt(data)
	}
	if err := replaceFile(l.target, data, loaded.Perm); err != nil {
		return fmt.Errorf("rewrite linkz file: %w", err)
	}
	info, err := os.Stat(l.target)
	if err != nil {
		return fmt.Errorf("stat saved linkz file: %w", err)
	}
	loaded.ModTime, loaded.Size = info.ModTime(), info.Size()
	loaded.digest = sha256.Sum256(data)
	return nil
}

// changePassword encrypts the linkz file at path, which oldPassword opens, with
// key and calls saveConfig, which stores the new password. If that fails, the
// file gets its old password back. If path is the served file, the store goes on
// with the new password until Linkz restarts with the changed config file.
func (s *store) changePassword(path, oldPassword string, key *vault.Key, saveConfig func() error) (err error) {
	path, err = absPath(path)
	if err != nil {
		return fmt.Errorf("resolve linkz file: %w", err)
	}
	s.mu.Lock() // keeps Poll from reading the file with the old password
	defer s.mu.Unlock()
	lock := lockLinkzFile(path)
	if lock.err != nil {
		return lock.err
	}
	defer lock.release(&err)
	// What is on disk, which may be newer than what is served.
	loaded, data, err := readTarget(path, lock.target, oldPassword)
	if err != nil {
		return err
	}
	f, err := linkz.Parse(path, data)
	if err != nil {
		return fmt.Errorf("parse linkz file: %w", err)
	}
	if f.NeedsUpgrade() {
		return linkz.ErrUpgradeRequired
	}
	if err := replaceFile(lock.target, key.Encrypt(data), loaded.Perm); err != nil {
		return fmt.Errorf("encrypt linkz file with the new password: %w", err)
	}
	if err := saveConfig(); err != nil {
		if loaded.Key != nil { // nil if the file has just been replaced by a plain one
			data = loaded.Key.Encrypt(data)
		}
		if undoErr := replaceFile(lock.target, data, loaded.Perm); undoErr != nil {
			return errors.Join(err, fmt.Errorf("the linkz file already has the new password: %w", undoErr))
		}
		return err
	}
	if path == s.loaded.Path {
		s.password = key.ConfigValue()
	}
	return nil
}

// ErrLinkzFileChanged is returned when a change cannot be saved because the
// linkz file was changed on disk after linkz read it and cannot be read now.
var ErrLinkzFileChanged = fmt.Errorf("%w: the linkz file was changed on disk; try again once it is reloaded", server.ErrConflict)

// fileStamp is what polling compares to notice a changed file: size and
// modification time work on every OS and on network file systems.
type fileStamp struct {
	size    int64
	modTime time.Time
	err     string // why the file could not be read; the rest is then zero
}

func stampOf(info iofs.FileInfo, err error) fileStamp {
	if err != nil {
		return fileStamp{err: err.Error()}
	}
	return fileStamp{size: info.Size(), modTime: info.ModTime()}
}

// store is the served linkz file; changes are written back to disk, and
// changes made by others are merged in by Poll (see linkz.Merge). It is safe
// for concurrent use.
type store struct {
	mu     sync.Mutex // guards loaded, base, password and seen; writers of served hold it
	loaded *loadedFile
	// base is the linkz file as last read from disk; changes made since are
	// ours, for linkz.Merge.
	base *linkz.File
	// served is what readers get. They do not take mu, which is held while
	// waiting for the disk, possibly a slow network drive.
	served   atomic.Pointer[servedFile]
	password string // linkz_password, for reloading the file
	// seen is the file as Poll last saw it; Poll acts when it changes.
	seen fileStamp
	now  func() time.Time

	subsMu sync.Mutex // guards subs and warning
	subs   map[chan server.Event]struct{}
	// warning is what is wrong with the file now, or ""; new subscribers get it.
	warning string
}

// servedFile is loaded.File and the same as JSON; neither is changed anymore.
type servedFile struct {
	file *linkz.File
	data []byte
}

func newStore(loaded *loadedFile, password string) (*store, error) {
	data, err := linkz.Marshal(loaded.File)
	if err != nil {
		return nil, fmt.Errorf("encode linkz file: %w", err)
	}
	s := &store{
		loaded:   loaded,
		base:     loaded.File,
		password: password,
		seen:     fileStamp{size: loaded.Size, modTime: loaded.ModTime},
		now:      time.Now,
		subs:     make(map[chan server.Event]struct{}),
	}
	s.served.Store(&servedFile{file: loaded.File, data: data})
	return s, nil
}

// Subscribe returns a channel that gets the events sent by Poll and after
// each saved change, until cancel is called. It starts with the current
// warning, if any. A subscriber that falls behind misses events.
func (s *store) Subscribe() (events <-chan server.Event, cancel func()) {
	ch := make(chan server.Event, 8)
	s.subsMu.Lock()
	s.subs[ch] = struct{}{}
	if s.warning != "" {
		ch <- server.Event{Type: server.EventWarning, Message: s.warning} // ch has room
	}
	s.subsMu.Unlock()
	return ch, func() {
		s.subsMu.Lock()
		delete(s.subs, ch)
		s.subsMu.Unlock()
	}
}

// serve makes f, with data as its JSON, the file readers get. Callers hold mu.
func (s *store) serve(f *linkz.File, data []byte) {
	s.served.Store(&servedFile{file: f, data: data})
	s.subsMu.Lock()
	defer s.subsMu.Unlock()
	s.warning = "" // the file could be read or written
}

// warn sends message as server.EventWarning, unless it is the current warning
// already, and reports whether it did.
func (s *store) warn(message string) bool {
	s.subsMu.Lock()
	known := s.warning == message
	s.warning = message
	s.subsMu.Unlock()
	if !known {
		s.send(server.Event{Type: server.EventWarning, Message: message})
	}
	return !known
}

func (s *store) send(e server.Event) {
	s.subsMu.Lock()
	defer s.subsMu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- e:
		default: // a slow client; it reloads on the next event
		}
	}
}

// Watch polls the linkz file every interval until ctx is cancelled; see
// Poll. It does nothing if interval is not positive.
func (s *store) Watch(ctx context.Context, interval time.Duration, logger *slog.Logger) {
	if interval <= 0 {
		return
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Poll(logger)
		}
	}
}

// Poll checks whether the linkz file changed on disk since it was last read,
// written or polled. If so, it reads the file again (see loadLinkzFile),
// merges the served bookmarks into it (see linkz.Merge), writes the result
// back if that adds anything, and sends server.EventReload to subscribers.
// It sends server.EventWarning if the file cannot be read; the served
// bookmarks then stay as they were, and changes are refused until the file
// can be read again. A file the system could not read is tried again on the
// next call, even if it does not change.
func (s *store) Poll(logger *slog.Logger) {
	s.mu.Lock()
	path := s.loaded.Path
	cur := stampOf(os.Stat(path))
	if cur == s.seen {
		s.mu.Unlock()
		return
	}
	s.seen = cur
	// shortcut: holds mu while reading, which with linkz_password includes
	// deriving the key (a fraction of a second); fine for one user.
	lock := lockLinkzFile(path)
	loaded, merged, err := s.merge(lock, s.loaded.File)
	if errors.Is(err, ErrLinkzFileNotReadable) {
		s.seen = fileStamp{err: "try again"} // differs from every real stamp
	}
	var wrote bool
	var writeErr error
	if err == nil && !loaded.File.NeedsUpgrade() {
		wrote, writeErr = s.writeMerged(lock, merged)
	}
	lock.release(&writeErr)
	s.mu.Unlock()

	if err != nil {
		if s.warn(fmt.Sprintf("The linkz file was changed on disk but cannot be read; changes are not saved until it is fixed. %v", err)) {
			logger.Warn("linkz file changed on disk but cannot be read", "path", path, "err", err)
		}
		return
	}
	if writeErr != nil {
		logger.Warn("cannot save the merged linkz file; serving it as it is on disk", "path", path, "err", writeErr)
	}
	if loaded.RewriteErr != nil {
		logger.Warn("serving reloaded bookmarks without saving the repairs", "err", loaded.RewriteErr)
	}
	switch {
	case wrote:
		logger.Info("linkz file changed on disk, merged and saved", "path", path)
	case writeErr == nil:
		logger.Info("linkz file changed on disk, reloaded", "path", path)
	}
	s.send(server.Event{Type: server.EventReload})
	if writeErr != nil { // after the reload, which ends earlier warnings
		s.warn(fmt.Sprintf("The linkz file was changed on disk; your changes could not be merged into it. %v", writeErr))
	}
}

// JSON returns the linkz file as JSON; callers must not modify it. It never
// waits for the disk.
func (s *store) JSON() []byte { return s.served.Load().data }

// HasURL reports whether url is bookmarked. It never waits for the disk.
func (s *store) HasURL(url string) bool { return s.served.Load().file.HasURL(url) }

// AddTag adds tag to the bookmark with guid and rewrites the linkz file.
// See change for when nothing changes.
func (s *store) AddTag(guid, tag string) ([]string, error) {
	var tags []string
	err := s.change(nil, func(f *linkz.File) error {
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
	err := s.change(nil, func(f *linkz.File) error {
		return f.Move(guid, folder, s.now().UTC().Truncate(time.Millisecond))
	})
	if err != nil {
		return nil, err
	}
	return s.JSON(), nil
}

// Pin sets whether the bookmark with guid is pinned, rewrites the linkz file
// and returns it as JSON. Nothing is written if it does not change.
func (s *store) Pin(guid string, pinned bool) ([]byte, error) {
	err := s.change(nil, func(f *linkz.File) error {
		b := f.Find(guid)
		if b == nil {
			return fmt.Errorf("%w: %s", linkz.ErrBookmarkNotFound, guid)
		}
		b.SetPinned(pinned, s.now().UTC().Truncate(time.Millisecond))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.JSON(), nil
}

// AddFolder adds an empty folder with title, notes and defaultExpireDays (0
// for none) to the folder with guid parent, or to the top level if parent is "", rewrites the linkz file
// and returns it as JSON.
func (s *store) AddFolder(parent, title, notes string, defaultExpireDays int) ([]byte, error) {
	err := s.change(nil, func(f *linkz.File) error {
		_, err := f.AddFolder(parent, title, notes, defaultExpireDays, s.now().UTC().Truncate(time.Millisecond))
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.JSON(), nil
}

// AddLink adds a bookmark with title, url, notes, tags and expireDate ("" for
// none) to the folder with guid parent, or to the top level if parent is "", rewrites the linkz file and
// returns it as JSON.
func (s *store) AddLink(parent, title, url, notes string, tags []string, expireDate string) ([]byte, error) {
	err := s.change(nil, func(f *linkz.File) error {
		_, err := f.AddLink(parent, title, url, notes, tags, expireDate, s.now().UTC().Truncate(time.Millisecond))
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
	if err := s.change(nil, func(f *linkz.File) error { return f.Delete(guid) }); err != nil {
		return nil, err
	}
	return s.JSON(), nil
}

// Edit sets the title, notes and, unless nil, the URL, the tags, the
// expireDate and the defaultExpireDays of the bookmark with guid, rewrites the
// linkz file and returns it as JSON. See change for when nothing changes.
func (s *store) Edit(guid string, edit server.BookmarkEdit) ([]byte, error) {
	if edit.Original != nil {
		original := *edit.Original
		original.GUID = guid
		edit.Original = &original
	}
	err := s.change(edit.Original, func(f *linkz.File) error {
		b := f.Find(guid)
		if b == nil {
			return fmt.Errorf("%w: %s", linkz.ErrBookmarkNotFound, guid)
		}
		return b.Edit(edit.Title, edit.Notes, edit.URL, edit.Tags, edit.ExpireDate, edit.DefaultExpireDays, s.now().UTC().Truncate(time.Millisecond))
	})
	if err != nil {
		return nil, err
	}
	return s.JSON(), nil
}

// checkOriginal compares editable fields because timestamps may be missing or unchanged.
func checkOriginal(f *linkz.File, original *linkz.Bookmark) error {
	if original == nil {
		return nil
	}
	b := f.Find(original.GUID)
	if b == nil {
		return fmt.Errorf("%w: %s", linkz.ErrBookmarkNotFound, original.GUID)
	}
	if b.Title != original.Title || b.Notes != original.Notes || b.URL != original.URL ||
		!slices.Equal(b.Tags, original.Tags) || b.ExpireDate != original.ExpireDate ||
		b.DefaultExpireDays != original.DefaultExpireDays || !b.UpdatedAt.Equal(original.UpdatedAt) {
		return fmt.Errorf("%w: this bookmark changed. Copy your edits, then reopen it to review the latest version", server.ErrConflict)
	}
	return nil
}

// change applies fn to a copy and saves it if the original bookmark still matches.
func (s *store) change(original *linkz.Bookmark, fn func(f *linkz.File) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.loaded.File.NeedsUpgrade() {
		return linkz.ErrUpgradeRequired
	}
	if err := checkOriginal(s.loaded.File, original); err != nil {
		return err
	}
	f, err := linkz.Unmarshal(s.JSON())
	if err != nil {
		return fmt.Errorf("copy linkz file: %w", err)
	}
	if err := fn(f); err != nil {
		return err
	}
	return s.save(f, original)
}

// save writes f as the linkz file, makes it the served one and sends
// server.EventReload, so other open pages show it too. It does nothing if f
// equals the served file. Callers hold mu.
func (s *store) save(f *linkz.File, original *linkz.Bookmark) (err error) {
	data, err := linkz.Marshal(f)
	if err != nil {
		return fmt.Errorf("encode linkz file: %w", err)
	}
	unchanged := bytes.Equal(data, s.JSON())
	if original == nil && unchanged {
		return nil // e.g. a move into the folder the bookmark is in
	}
	lock := lockLinkzFile(s.loaded.Path)
	if lock.err != nil {
		return lock.err
	}
	defer lock.release(&err)
	// A second writer can replace the file without changing its size or timestamp.
	disk, err := os.ReadFile(lock.target)
	if err != nil {
		return fmt.Errorf("save linkz file: %w", err)
	}
	merged := sha256.Sum256(disk) != s.loaded.digest
	if merged {
		// Changed on disk, e.g. by another computer sharing the file.
		base, before := s.base, s.loaded.File
		if _, f, err = s.merge(lock, f); err != nil {
			return fmt.Errorf("%w: %w", ErrLinkzFileChanged, err)
		}
		if s.loaded.File.NeedsUpgrade() {
			s.send(server.Event{Type: server.EventReload})
			return linkz.ErrUpgradeRequired
		}
		if err := checkOriginal(s.loaded.File, original); err != nil {
			// Preserve unrelated local changes just as Poll would, without the draft.
			_, writeErr := s.writeMerged(lock, linkz.Merge(base, before, s.loaded.File))
			s.send(server.Event{Type: server.EventReload})
			return errors.Join(err, writeErr)
		}
	} else if unchanged {
		return nil
	}
	err = s.write(lock, f)
	// After a merge the bookmarks from the disk are served even if err is set.
	if err == nil || merged {
		s.send(server.Event{Type: server.EventReload})
	}
	return err
}

// writeMerged writes only when merging added something to the disk copy.
func (s *store) writeMerged(lock linkzLock, merged *linkz.File) (bool, error) {
	data, err := linkz.Marshal(merged)
	if err != nil {
		return false, fmt.Errorf("encode merged linkz file: %w", err)
	}
	if bytes.Equal(data, s.JSON()) {
		return false, nil
	}
	err = s.write(lock, merged)
	return err == nil, err
}

// merge reads the linkz file from disk, serves it from now on and returns it
// with ours merged into it (see linkz.Merge); ours is not written. Callers
// hold mu.
func (s *store) merge(lock linkzLock, ours *linkz.File) (*loadedFile, *linkz.File, error) {
	theirs, err := lock.load(s.loaded.Path, s.password)
	if err != nil {
		return nil, nil, err
	}
	data, err := linkz.Marshal(theirs.File)
	if err != nil {
		return nil, nil, fmt.Errorf("encode linkz file: %w", err)
	}
	// Never carry data across a read-only format change in either direction.
	merged := theirs.File
	if !ours.NeedsUpgrade() && !theirs.File.NeedsUpgrade() {
		merged = linkz.Merge(s.base, ours, theirs.File)
	}
	s.loaded, s.base = theirs, theirs.File
	s.serve(theirs.File, data)
	s.seen = fileStamp{size: theirs.Size, modTime: theirs.ModTime}
	return theirs, merged, nil
}

// write writes f as the linkz file and makes it the served one. Callers hold
// mu.
func (s *store) write(lock linkzLock, f *linkz.File) error {
	f.MinWriterVersion = max(f.MinWriterVersion, linkz.WriterVersion)
	data, err := linkz.Marshal(f)
	if err != nil {
		return fmt.Errorf("encode linkz file: %w", err)
	}
	if err := lock.rewrite(s.loaded, f); err != nil {
		return err
	}
	s.seen = fileStamp{size: s.loaded.Size, modTime: s.loaded.ModTime}
	s.loaded.File = f
	s.serve(f, data)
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
	// Without this, a power failure after the rename can leave an empty file.
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync %s: %w", tmp.Name(), err)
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
