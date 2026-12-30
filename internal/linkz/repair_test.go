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
		{name: "leading hashes in tags", bookmark: Bookmark{GUID: valid, Tags: []string{"#a", "##b#1", "a"}},
			wantFixed: true, wantGUID: valid, wantTags: []string{"a", "b#1"}},
		{name: "hash tag and plain tag", bookmark: Bookmark{GUID: valid, Tags: []string{"#tag_name", "tag_name"}},
			wantFixed: true, wantGUID: valid, wantTags: []string{"tag_name"}},
		{name: "empty tags", bookmark: Bookmark{GUID: valid, Tags: []string{"#", "x", ""}},
			wantFixed: true, wantGUID: valid, wantTags: []string{"x"}},
		{name: "old pin", bookmark: Bookmark{GUID: valid, Tags: []string{"x"}, OldPinned: true},
			wantFixed: true, wantGUID: valid, wantTags: []string{"x", "pin"}},
		{name: "old pin and pin tag", bookmark: Bookmark{GUID: valid, Tags: []string{"pin", "x"}, OldPinned: true},
			wantFixed: true, wantGUID: valid, wantTags: []string{"pin", "x"}},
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
			assert.False(t, got.OldPinned)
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
	data := []byte(`{"version":2,"minWriterVersion":2,"bookmarks":[{"guid":"9m4e2mr0ui3e8a215n4g","url":"u","icon":{"emoji":"x"},` +
		`"children":[{"url":"c","color":"red"}]}]}`)
	f, err := Parse("f.json", data)
	require.NoError(t, err)

	out, err := Encode(f)
	require.NoError(t, err)

	assert.JSONEq(t, string(data), string(out))
	assert.Equal(t, byte('\n'), out[len(out)-1])
}

func TestAddTag(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		tags     []string
		tag      string
		wantTags []string
		wantErr  error
	}{
		{name: "first tag", tag: "go", wantTags: []string{"go"}},
		{name: "appended", tags: []string{"a"}, tag: "b", wantTags: []string{"a", "b"}},
		{name: "space becomes underscore", tags: []string{"a"}, tag: "two words", wantTags: []string{"a", "two_words"}},
		{name: "duplicate", tags: []string{"a", "b"}, tag: "b", wantTags: []string{"a", "b"}, wantErr: ErrDuplicateTag},
		{name: "duplicate after the fix", tags: []string{"a_b"}, tag: "a b", wantTags: []string{"a_b"}, wantErr: ErrDuplicateTag},
		{name: "other case is another tag", tags: []string{"go"}, tag: "Go", wantTags: []string{"go", "Go"}},
		{name: "empty", tags: []string{"a"}, tag: "", wantTags: []string{"a"}, wantErr: ErrInvalidTag},
		{name: "leading hash dropped", tags: []string{"a"}, tag: "#b", wantTags: []string{"a", "b"}},
		{name: "only hashes", tags: []string{"a"}, tag: "##", wantTags: []string{"a"}, wantErr: ErrInvalidTag},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := Bookmark{Tags: tc.tags}

			err := b.AddTag(tc.tag, now)

			assert.Equal(t, tc.wantTags, b.Tags)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.True(t, b.UpdatedAt.IsZero(), "a rejected tag must not touch updated_at")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, now, b.UpdatedAt)
		})
	}
}

func TestAddTagKeepsOriginalSlice(t *testing.T) {
	tags := make([]string, 1, 4)
	tags[0] = "a"
	b := Bookmark{Tags: tags}
	old := b

	require.NoError(t, b.AddTag("b", time.Now()))

	assert.Equal(t, []string{"a"}, old.Tags, "a copy taken before AddTag must stay usable to undo it")
	assert.Equal(t, "", tags[:2][1])
}

func TestFind(t *testing.T) {
	f := &File{Bookmarks: []Bookmark{
		{GUID: "a", URL: "u"},
		{GUID: "f", Children: []Bookmark{{GUID: "c", URL: "v"}}},
	}}

	assert.Equal(t, "u", f.Find("a").URL)
	assert.Equal(t, "v", f.Find("c").URL)
	assert.Nil(t, f.Find("x"))
	assert.Nil(t, f.Find(""))

	f.Find("c").Tags = []string{"t"}
	assert.Equal(t, []string{"t"}, f.Bookmarks[1].Children[0].Tags, "Find returns the bookmark itself, not a copy")
}

func TestHasURL(t *testing.T) {
	f := &File{Bookmarks: []Bookmark{{Title: "folder", Children: []Bookmark{{URL: "https://a.example/x"}}}}}
	assert.True(t, f.HasURL("https://a.example/x"))
	assert.False(t, f.HasURL("https://a.example/"))
	assert.False(t, f.HasURL(""), "a folder without a URL does not count")
}

func TestEdit(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	ptr := func(s string) *string { return &s }
	tests := []struct {
		name   string
		folder bool
		title  string
		notes  string
		link   *string
		tags   []string
		// want is the bookmark afterwards, without UpdatedAt.
		wantTitle, wantNotes, wantURL string
		wantTags                      []string
		wantUpdated                   bool
		wantErr                       error
	}{
		{name: "changed", title: "New", notes: "line 1\nline 2", wantTitle: "New", wantNotes: "line 1\nline 2", wantURL: "https://old.example", wantUpdated: true},
		{name: "white space trimmed", title: "  New ", notes: "\nn\n", link: ptr(" https://new.example "), wantTitle: "New", wantNotes: "n", wantURL: "https://new.example", wantUpdated: true},
		{name: "notes removed", title: "Old", notes: "", wantTitle: "Old", wantNotes: "", wantURL: "https://old.example", wantUpdated: true},
		{name: "unchanged", title: "Old ", notes: "old notes", link: ptr("https://old.example"), wantTitle: "Old", wantNotes: "old notes", wantURL: "https://old.example"},
		{name: "tags fixed", title: "Old", notes: "old notes", tags: []string{"a b", "", "a_b", "c"}, wantTitle: "Old", wantNotes: "old notes", wantURL: "https://old.example", wantTags: []string{"a_b", "c"}, wantUpdated: true},
		{name: "tags unchanged", title: "Old", notes: "old notes", tags: []string{"old"}, wantTitle: "Old", wantNotes: "old notes", wantURL: "https://old.example", wantTags: []string{"old"}},
		{name: "tags removed", title: "Old", notes: "old notes", tags: []string{}, wantTitle: "Old", wantNotes: "old notes", wantURL: "https://old.example", wantTags: []string{}, wantUpdated: true},
		{name: "url changed", title: "Old", notes: "old notes", link: ptr("https://new.example/a?b=c"), wantTitle: "Old", wantNotes: "old notes", wantURL: "https://new.example/a?b=c", wantUpdated: true},
		{name: "url not absolute", title: "New", link: ptr("new.example"), wantTitle: "Old", wantNotes: "old notes", wantURL: "https://old.example", wantErr: ErrInvalidURL},
		{name: "script", title: "New", link: ptr(" JavaScript:alert(1)"), wantTitle: "Old", wantNotes: "old notes", wantURL: "https://old.example", wantErr: ErrInvalidURL},
		{name: "url removed from link", title: "New", link: ptr(" "), wantTitle: "Old", wantNotes: "old notes", wantURL: "https://old.example", wantErr: ErrInvalidURL},
		{name: "url removed from folder", folder: true, title: "Old", notes: "old notes", link: ptr(""), wantTitle: "Old", wantNotes: "old notes", wantUpdated: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := Bookmark{Title: "Old", Notes: "old notes", URL: "https://old.example", Tags: []string{"old"}}
			if tc.folder {
				b.Children = []Bookmark{}
			}

			err := b.Edit(tc.title, tc.notes, tc.link, tc.tags, nil, nil, now)

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantTitle, b.Title)
			assert.Equal(t, tc.wantNotes, b.Notes)
			assert.Equal(t, tc.wantURL, b.URL)
			if tc.wantTags == nil {
				tc.wantTags = []string{"old"} // nil tags keep them
			}
			assert.Equal(t, tc.wantTags, b.Tags)
			assert.Equal(t, tc.wantUpdated, b.UpdatedAt.Equal(now))
		})
	}
}

func TestEditKeepsScriptFromFile(t *testing.T) {
	link := "javascript:void 0"
	b := Bookmark{URL: link}

	require.NoError(t, b.Edit("New", "", &link, nil, nil, nil, time.Now()))

	assert.Equal(t, "New", b.Title)
}

func TestEditExpireDate(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	ptr := func(s string) *string { return &s }
	tests := []struct {
		name        string
		date        *string
		want        string
		wantUpdated bool
		wantErr     error
	}{
		{name: "kept", want: "2027-01-31"},
		{name: "unchanged", date: ptr("2027-01-31"), want: "2027-01-31"},
		{name: "changed", date: ptr("2028-02-29"), want: "2028-02-29", wantUpdated: true},
		{name: "cleared", date: ptr(""), want: "", wantUpdated: true},
		{name: "no such day", date: ptr("2027-02-29"), want: "2027-01-31", wantErr: ErrInvalidDate},
		{name: "with time", date: ptr("2027-01-31T00:00:00Z"), want: "2027-01-31", wantErr: ErrInvalidDate},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := Bookmark{URL: "https://x.example", ExpireDate: "2027-01-31"}

			err := b.Edit("", "", nil, nil, tc.date, nil, now)

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, b.ExpireDate)
			assert.Equal(t, tc.wantUpdated, b.UpdatedAt.Equal(now))
		})
	}
}

func TestEditDefaultExpireDays(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	ptr := func(n int) *int { return &n }
	tests := []struct {
		name        string
		days        *int
		want        int
		wantUpdated bool
		wantErr     error
	}{
		{name: "kept", want: 30},
		{name: "unchanged", days: ptr(30), want: 30},
		{name: "changed", days: ptr(7), want: 7, wantUpdated: true},
		{name: "cleared", days: ptr(0), want: 0, wantUpdated: true},
		{name: "negative", days: ptr(-1), want: 30, wantErr: ErrInvalidDays},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := Bookmark{Children: []Bookmark{}, DefaultExpireDays: 30}

			err := b.Edit("", "", nil, nil, nil, tc.days, now)

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, b.DefaultExpireDays)
			assert.Equal(t, tc.wantUpdated, b.UpdatedAt.Equal(now))
		})
	}
}

func TestSetPinned(t *testing.T) {
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	tags := []string{"a", "b"}
	b := Bookmark{URL: "u", Tags: tags}

	b.SetPinned(false, now)
	assert.True(t, b.UpdatedAt.IsZero(), "no change, no new time")

	b.SetPinned(true, now)
	assert.Equal(t, []string{"a", "b", "pin"}, b.Tags)
	assert.Equal(t, now, b.UpdatedAt)

	later := now.Add(time.Hour)
	b.SetPinned(true, later)
	assert.Equal(t, now, b.UpdatedAt, "pinned already")

	b.Tags = []string{"a", "pin", "b"}
	b.SetPinned(false, later)
	assert.Equal(t, []string{"a", "b"}, b.Tags)
	assert.Equal(t, later, b.UpdatedAt)
}
