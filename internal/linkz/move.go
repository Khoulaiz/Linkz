package linkz

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/rs/xid"
)

var (
	// ErrNotAFolder is returned when the target of a move, or the parent of
	// a new folder, is not a folder.
	ErrNotAFolder = errors.New("target is not a folder")
	// ErrMoveIntoItself is returned when a folder would be moved into itself
	// or into one of its subfolders.
	ErrMoveIntoItself = errors.New("cannot move a folder into itself")
)

// Move moves the bookmark with guid to the end of the folder with guid
// folder, or to the top level if folder is "", and sets its UpdatedAt to now.
// Moving a bookmark to the folder it is in already changes nothing.
func (f *File) Move(guid, folder string, now time.Time) error {
	parent, i := f.locate(guid)
	if parent == nil {
		return fmt.Errorf("%w: %s", ErrBookmarkNotFound, guid)
	}
	target, err := f.folder(folder)
	if err != nil {
		return err
	}
	if parent == target {
		return nil
	}
	b := (*parent)[i]
	if guid == folder || (&File{Bookmarks: b.Children}).Find(folder) != nil {
		return ErrMoveIntoItself
	}
	b.UpdatedAt = now
	// Delete keeps the slice non-nil, so a folder that becomes empty stays a
	// folder.
	*parent = slices.Delete(*parent, i, i+1)
	// Look the target up again: deleting shifted elements, and target may
	// point into one of them.
	target, _ = f.folder(folder)
	*target = append(*target, b)
	return nil
}

// AddFolder appends a new, empty folder with title and notes, without
// surrounding white space, and defaultExpireDays (0 for none) to the folder
// with guid parent, or to the top level if parent is "". It returns the new
// folder's GUID. See Bookmark.Edit for the errors.
func (f *File) AddFolder(parent, title, notes string, defaultExpireDays int, now time.Time) (string, error) {
	return f.add(parent, Bookmark{Children: []Bookmark{}}, title, notes, nil, nil, nil, &defaultExpireDays, now)
}

// AddLink appends a new bookmark with title, url, notes, tags and
// expireDate ("" for none), like AddFolder. See Bookmark.Edit for the errors.
func (f *File) AddLink(parent, title, url, notes string, tags []string, expireDate string, now time.Time) (string, error) {
	return f.add(parent, Bookmark{}, title, notes, &url, tags, &expireDate, nil, now)
}

// add appends b, filled in by Bookmark.Edit, to the folder parent.
func (f *File) add(parent string, b Bookmark, title, notes string, url *string, tags []string, expireDate *string, defaultExpireDays *int, now time.Time) (string, error) {
	target, err := f.folder(parent)
	if err != nil {
		return "", err
	}
	if err := b.Edit(title, notes, url, tags, expireDate, defaultExpireDays, now); err != nil {
		return "", err
	}
	b.GUID, b.CreatedAt, b.UpdatedAt = xid.New().String(), now, now
	*target = append(*target, b)
	return b.GUID, nil
}

// Delete removes the bookmark with guid, and if it is a folder, everything
// in it.
func (f *File) Delete(guid string) error {
	parent, i := f.locate(guid)
	if parent == nil {
		return fmt.Errorf("%w: %s", ErrBookmarkNotFound, guid)
	}
	// Delete keeps the slice non-nil, so a folder that becomes empty stays a
	// folder.
	*parent = slices.Delete(*parent, i, i+1)
	return nil
}

// folder returns the children of the folder with guid, or the top level
// for "".
func (f *File) folder(guid string) (*[]Bookmark, error) {
	if guid == "" {
		return &f.Bookmarks, nil
	}
	b := f.Find(guid)
	switch {
	case b == nil:
		return nil, fmt.Errorf("%w: %s", ErrBookmarkNotFound, guid)
	case !b.IsFolder():
		return nil, fmt.Errorf("%w: %s", ErrNotAFolder, guid)
	}
	return &b.Children, nil
}

// locate returns the slice that holds the bookmark with guid and its index
// there, or nil.
func (f *File) locate(guid string) (*[]Bookmark, int) {
	var walk func(bs *[]Bookmark) (*[]Bookmark, int)
	walk = func(bs *[]Bookmark) (*[]Bookmark, int) {
		for i := range *bs {
			if (*bs)[i].GUID == guid {
				return bs, i
			}
			if p, j := walk(&(*bs)[i].Children); p != nil {
				return p, j
			}
		}
		return nil, 0
	}
	if guid == "" {
		return nil, 0
	}
	return walk(&f.Bookmarks)
}
