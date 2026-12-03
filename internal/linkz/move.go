package linkz

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

var (
	// ErrNotAFolder is returned when the target of a move is not a folder.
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
	target := &f.Bookmarks
	if folder != "" {
		t := f.Find(folder)
		switch {
		case t == nil:
			return fmt.Errorf("%w: %s", ErrBookmarkNotFound, folder)
		case !t.IsFolder():
			return fmt.Errorf("%w: %s", ErrNotAFolder, folder)
		}
		target = &t.Children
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
	if folder == "" {
		f.Bookmarks = append(f.Bookmarks, b)
	} else {
		t := f.Find(folder)
		t.Children = append(t.Children, b)
	}
	return nil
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
