package linkz

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/rs/xid"
)

// Repair fixes f in place so the UI can rely on it: every bookmark gets a
// valid, unique xid as GUID, and white space in tags becomes "_". Each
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
			for j, tag := range b.Tags {
				if fixed := strings.Map(underscoreSpace, tag); fixed != tag {
					b.Tags[j] = fixed
					changed = true
				}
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
