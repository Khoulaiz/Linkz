package linkz

import (
	"testing"
	"time"

	"github.com/rs/xid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepair(t *testing.T) {
	const valid = "9m4e2mr0ui3e8a215n4g"
	old := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		bookmark  Bookmark
		wantFixed bool
		wantGUID  string // empty: a new id is expected
		wantTags  []string
	}{
		{name: "valid", bookmark: Bookmark{GUID: valid, Tags: []string{"a"}}, wantGUID: valid, wantTags: []string{"a"}},
		{name: "missing id", bookmark: Bookmark{}, wantFixed: true},
		{name: "invalid id", bookmark: Bookmark{GUID: "not-an-xid"}, wantFixed: true},
		{name: "id with wrong length", bookmark: Bookmark{GUID: valid + "0"}, wantFixed: true},
		{name: "spaces in tags", bookmark: Bookmark{GUID: valid, Tags: []string{"a b", " c\td ", "e"}},
			wantFixed: true, wantGUID: valid, wantTags: []string{"a_b", "_c_d_", "e"}},
		{name: "tags equal after the fix", bookmark: Bookmark{GUID: valid, Tags: []string{"a b", "x", "a_b"}},
			wantFixed: true, wantGUID: valid, wantTags: []string{"a_b", "x"}},
		{name: "repeated tag", bookmark: Bookmark{GUID: valid, Tags: []string{"x", "y", "x"}},
			wantFixed: true, wantGUID: valid, wantTags: []string{"x", "y"}},
		{name: "empty tag list", bookmark: Bookmark{GUID: valid, Tags: []string{}}, wantGUID: valid, wantTags: []string{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := tc.bookmark
			b.UpdatedAt = old
			f := &File{Bookmarks: []Bookmark{b}}

			n := Repair(f, now)

			got := f.Bookmarks[0]
			if tc.wantFixed {
				assert.Equal(t, 1, n)
				assert.Equal(t, now, got.UpdatedAt)
			} else {
				assert.Equal(t, 0, n)
				assert.Equal(t, old, got.UpdatedAt)
			}
			_, err := xid.FromString(got.GUID)
			require.NoError(t, err, "GUID %q", got.GUID)
			if tc.wantGUID != "" {
				assert.Equal(t, tc.wantGUID, got.GUID)
			}
			assert.Equal(t, tc.wantTags, got.Tags)
		})
	}
}

func TestRepairNestedAndDuplicates(t *testing.T) {
	const dup = "9m4e2mr0ui3e8a215n4g"
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	f := &File{Bookmarks: []Bookmark{
		{GUID: dup, Children: []Bookmark{
			{GUID: dup, URL: "u"},
			{URL: "v", Tags: []string{"x y"}},
		}},
	}}

	assert.Equal(t, 2, Repair(f, now))

	folder := f.Bookmarks[0]
	assert.Equal(t, dup, folder.GUID, "the first use of an id keeps it")
	assert.True(t, folder.UpdatedAt.IsZero())
	ids := map[string]bool{folder.GUID: true}
	for _, c := range folder.Children {
		assert.False(t, ids[c.GUID], "duplicate id %q", c.GUID)
		ids[c.GUID] = true
		assert.Equal(t, now, c.UpdatedAt)
	}
	assert.Equal(t, []string{"x_y"}, folder.Children[1].Tags)

	assert.Equal(t, 0, Repair(f, now), "a repaired file needs no repair")
}

func TestEncodeKeepsUnknownMembers(t *testing.T) {
	data := []byte(`{"version":2,"bookmarks":[{"guid":"9m4e2mr0ui3e8a215n4g","url":"u","icon":{"emoji":"x"},` +
		`"children":[{"url":"c","color":"red"}]}]}`)
	f, err := Parse("f.json", data)
	require.NoError(t, err)

	out, err := Encode(f)
	require.NoError(t, err)

	assert.JSONEq(t, string(data), string(out))
	assert.Equal(t, byte('\n'), out[len(out)-1])
}
