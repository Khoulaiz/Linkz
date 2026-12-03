package linkz

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/rs/xid"
)

// Repair fixes f in place so the UI can rely on it: every bookmark gets a
// valid, unique xid as GUID, white space in tags becomes "_" and a bookmark
// lists each tag only once (the UI uses tags as keys). Each
// changed bookmark's UpdatedAt is set to now. Repair returns the number of
// changed bookmarks.
func Repair(f *File, now time.Time) int {
	seen := make(map[string]bool)
	var walk func(bs []Bookmark) int
	walk = func(bs []Bookmark) int {
		n := 0
		for i := range bs {
			b := &bs[i]
			changed := false
			if _, err := xid.FromString(b.GUID); err != nil || seen[b.GUID] {
				b.GUID = xid.New().String()
				changed = true
			}
			seen[b.GUID] = true
			if tags, fixed := fixTags(b.Tags); fixed {
				b.Tags = tags
				changed = true
			}
			if changed {
				b.UpdatedAt = now
				n++
			}
			n += walk(b.Children)
		}
		return n
	}
	return walk(f.Bookmarks)
}

// fixTags returns tags with white space replaced by "_" and repeats removed,
// and whether that changed anything.
func fixTags(tags []string) ([]string, bool) {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.Map(underscoreSpace, tag)
		if !slices.Contains(out, tag) {
			out = append(out, tag)
		}
	}
	return out, !slices.Equal(out, tags)
}

func underscoreSpace(r rune) rune {
	if unicode.IsSpace(r) {
		return '_'
	}
	return r
}

// Encode returns f as an indented linkz file, ending in a newline.
func Encode(f *File) ([]byte, error) {
	data, err := jsonv2.Marshal(f, jsontext.WithIndent("  "))
	if err != nil {
		return nil, fmt.Errorf("encode linkz file: %w", err)
	}
	return append(data, '\n'), nil
}
