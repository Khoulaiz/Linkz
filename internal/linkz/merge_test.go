package linkz

import (
	jsonv2 "encoding/json/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// at is n minutes after a fixed time.
func at(n int) time.Time { return time.Date(2026, 12, 1, 10, n, 0, 0, time.UTC) }

func link(guid string, n int) Bookmark {
	return Bookmark{GUID: guid, URL: "https://" + guid, UpdatedAt: at(n)}
}

func titled(b Bookmark, title string) Bookmark { b.Title = title; return b }

func folder(guid string, n int, children ...Bookmark) Bookmark {
	return Bookmark{GUID: guid, UpdatedAt: at(n), Children: append([]Bookmark{}, children...)}
}

func file(bs ...Bookmark) *File { return &File{Bookmarks: bs} }

func TestMerge(t *testing.T) {
	tests := []struct {
		name               string
		base, ours, theirs *File
		want               string
		wantTitle          map[string]string
	}{
		{
			name:   "new bookmarks on both sides are kept",
			base:   file(link("a", 0)),
			ours:   file(link("a", 0), link("o", 1)),
			theirs: file(link("a", 0), link("t", 2)),
			want:   "a t o",
		},
		{
			name:      "the newer edit wins",
			base:      file(link("a", 0), link("b", 0)),
			ours:      file(titled(link("a", 5), "ours"), titled(link("b", 1), "ours")),
			theirs:    file(titled(link("a", 3), "theirs"), titled(link("b", 2), "theirs")),
			want:      "a b",
			wantTitle: map[string]string{"a": "ours", "b": "theirs"},
		},
		{
			name:   "deleted here stays deleted",
			base:   file(link("a", 0), link("b", 0)),
			ours:   file(link("b", 0)),
			theirs: file(link("a", 0), link("b", 0)),
			want:   "b",
		},
		{
			name:   "deleted here, but changed there, comes back",
			base:   file(link("a", 0)),
			ours:   file(),
			theirs: file(link("a", 3)),
			want:   "a",
		},
		{
			name:   "deleted there or by hand stays deleted",
			base:   file(link("a", 0), link("b", 0)),
			ours:   file(link("a", 0), link("b", 0)),
			theirs: file(link("b", 0)),
			want:   "b",
		},
		{
			name:   "deleted there after a change here stays deleted",
			base:   file(link("a", 0), link("b", 0)),
			ours:   file(link("a", 4), link("b", 0)),
			theirs: file(link("b", 0)),
			want:   "b",
		},
		{
			name:   "unknown base keeps everything",
			ours:   file(link("o", 0)),
			theirs: file(link("t", 0)),
			want:   "t o",
		},
		{
			name:   "children of both sides are merged",
			base:   file(folder("f", 0, link("a", 0))),
			ours:   file(folder("f", 0, link("a", 0), link("o", 1))),
			theirs: file(folder("f", 0, link("t", 2), link("a", 0))),
			want:   "f(t a o)",
		},
		{
			name:   "a new bookmark in a folder deleted there moves to the top level",
			base:   file(folder("f", 0, link("a", 0)), link("b", 0)),
			ours:   file(folder("f", 0, link("a", 0), link("n", 6)), link("b", 0)),
			theirs: file(link("b", 0)),
			want:   "b n",
		},
		{
			name:   "the newer move wins",
			base:   file(folder("f", 0, link("a", 0)), folder("g", 0)),
			ours:   file(folder("f", 0), folder("g", 0, link("a", 3))),
			theirs: file(folder("f", 0), folder("h", 1), folder("g", 0), link("a", 2)),
			want:   "f() h() g(a)",
		},
		{
			name:   "moves into each other keep the newer one, without a loop",
			base:   file(folder("x", 0), folder("y", 0)),
			ours:   file(folder("y", 0, folder("x", 3))),
			theirs: file(folder("x", 0, folder("y", 4))),
			want:   "x(y())",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Merge(tc.base, tc.ours, tc.theirs)

			assert.Equal(t, tc.want, shape(got.Bookmarks))
			for guid, title := range tc.wantTitle {
				require.NotNil(t, got.Find(guid))
				assert.Equal(t, title, got.Find(guid).Title, guid)
			}
			// The other computer, which wrote theirs, merges the result into
			// its copy and gets the same, so neither rewrites the file again.
			again := Merge(tc.base, tc.theirs, got)
			assert.Equal(t, encode(t, got), encode(t, again))
		})
	}
}

func TestMergeFolderCycleBothDirections(t *testing.T) {
	base := file(folder("x", 0), folder("y", 0), folder("z", 0))
	for _, tc := range []struct {
		name    string
		x, y, z int
		want    string
	}{
		{"oldest move", 3, 1, 2, "y(x(z()))"},
		{"equal times use lowest GUID", 2, 2, 2, "x(z(y()))"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ours := file(folder("z", 0, folder("y", tc.y, folder("x", tc.x))))
			theirs := file(folder("x", 0, folder("z", tc.z)), folder("y", 0))
			assert.Equal(t, tc.want, shape(Merge(base, ours, theirs).Bookmarks))
			assert.Equal(t, tc.want, shape(Merge(base, theirs, ours).Bookmarks))
		})
	}
}

func TestMergeOneSidedEditWithoutTimestampChange(t *testing.T) {
	base := file(link("a", 1))
	edited := file(link("a", 1))
	edited.Bookmarks[0].URL = "https://z"

	assert.Equal(t, edited, Merge(base, base, edited))
	assert.Equal(t, edited, Merge(base, edited, base))
}

func TestMergeSameTimeKeepsTheCopyOnDisk(t *testing.T) {
	base := file(link("a", 0))
	one := file(titled(link("a", 1), "one"))
	two := file(titled(link("a", 1), "two"))

	assert.Equal(t, two, Merge(base, one, two))
	assert.Equal(t, one, Merge(base, two, one))
}

func TestMergeLeavesItsInputsAlone(t *testing.T) {
	ours := file(folder("f", 1, link("a", 1)))
	theirs := file(folder("f", 0, link("b", 0)))
	before := encode(t, ours) + encode(t, theirs)

	Merge(nil, ours, theirs)

	assert.Equal(t, before, encode(t, ours)+encode(t, theirs))
}

func encode(t *testing.T, f *File) string {
	t.Helper()
	data, err := jsonv2.Marshal(f)
	require.NoError(t, err)
	return string(data)
}
