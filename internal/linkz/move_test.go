package linkz

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// moveTestFile is:
//
//	a
//	f1: b, c
//	f2: d, f3: e
//	f4: empty
func moveTestFile() *File {
	return &File{Bookmarks: []Bookmark{
		{GUID: "a", URL: "a"},
		{GUID: "f1", Children: []Bookmark{{GUID: "b", URL: "b"}, {GUID: "c", URL: "c"}}},
		{GUID: "f2", Children: []Bookmark{
			{GUID: "d", URL: "d"},
			{GUID: "f3", Children: []Bookmark{{GUID: "e", URL: "e"}}},
		}},
		{GUID: "f4", Children: []Bookmark{}},
	}}
}

// shape returns the GUIDs of bs as an outline, e.g. "a f1(b c)"; an empty
// folder is "f()".
func shape(bs []Bookmark) string {
	s := ""
	for i, b := range bs {
		if i > 0 {
			s += " "
		}
		s += b.GUID
		if b.IsFolder() {
			s += "(" + shape(b.Children) + ")"
		}
	}
	return s
}

func TestMove(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		guid      string
		folder    string
		want      string
		wantErr   error
		unchanged bool
	}{
		{name: "top level into folder", guid: "a", folder: "f1", want: "f1(b c a) f2(d f3(e)) f4()"},
		{name: "folder to top level", guid: "b", folder: "", want: "a f1(c) f2(d f3(e)) f4() b"},
		{name: "between folders", guid: "c", folder: "f2", want: "a f1(b) f2(d f3(e) c) f4()"},
		{name: "into nested folder", guid: "b", folder: "f3", want: "a f1(c) f2(d f3(e b)) f4()"},
		{name: "into a folder after the old place", guid: "d", folder: "f1", want: "a f1(b c d) f2(f3(e)) f4()"},
		{name: "folder into other folder", guid: "f1", folder: "f3", want: "a f2(d f3(e f1(b c))) f4()"},
		{name: "same folder", guid: "b", folder: "f1", unchanged: true},
		{name: "top level to top level", guid: "a", folder: "", unchanged: true},
		{name: "unknown bookmark", guid: "x", folder: "f1", wantErr: ErrBookmarkNotFound},
		{name: "unknown folder", guid: "a", folder: "x", wantErr: ErrBookmarkNotFound},
		{name: "target is a link", guid: "a", folder: "b", wantErr: ErrNotAFolder},
		{name: "folder into itself", guid: "f2", folder: "f2", wantErr: ErrMoveIntoItself},
		{name: "folder into its subfolder", guid: "f2", folder: "f3", wantErr: ErrMoveIntoItself},
		{name: "last in folder leaves it empty", guid: "e", folder: "f1", want: "a f1(b c e) f2(d f3()) f4()"},
		{name: "into empty folder", guid: "a", folder: "f4", want: "f1(b c) f2(d f3(e)) f4(a)"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := moveTestFile()
			before := shape(f.Bookmarks)

			err := f.Move(tc.guid, tc.folder, now)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Equal(t, before, shape(f.Bookmarks), "a refused move changes nothing")
				return
			}
			require.NoError(t, err)
			if tc.unchanged {
				assert.Equal(t, before, shape(f.Bookmarks))
				assert.True(t, f.Find(tc.guid).UpdatedAt.IsZero())
				return
			}
			assert.Equal(t, tc.want, shape(f.Bookmarks))
			assert.Equal(t, now, f.Find(tc.guid).UpdatedAt)
		})
	}
}
