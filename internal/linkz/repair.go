package linkz

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/rs/xid"
)

// Repair fixes f in place so the UI can rely on it: every bookmark gets a
// valid, unique xid as GUID, tags lose leading "#"s (the UI shows one before
// every tag) and white space in them becomes "_", empty tags go and a
// bookmark lists each tag only once (the UI uses tags as keys). OldPinned
// becomes PinTag. Each changed bookmark's UpdatedAt is set to now. Repair
// returns the number of changed bookmarks.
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
			if b.OldPinned {
				b.OldPinned = false
				b.Tags = append(b.Tags, PinTag) // fixTags drops a repeat
				changed = true
			}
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

// fixTags returns tags fixed by normalizeTag, without empty tags and
// repeats, and whether that changed anything.
func fixTags(tags []string) ([]string, bool) {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = normalizeTag(tag)
		if tag != "" && !slices.Contains(out, tag) {
			out = append(out, tag)
		}
	}
	return out, !slices.Equal(out, tags)
}

// normalizeTag drops leading "#"s from tag and replaces white space by "_".
func normalizeTag(tag string) string {
	return strings.Map(underscoreSpace, strings.TrimLeft(tag, "#"))
}

func underscoreSpace(r rune) rune {
	if unicode.IsSpace(r) {
		return '_'
	}
	return r
}

// Encode returns f as an indented linkz file, ending in a newline.
func Encode(f *File) ([]byte, error) {
	if f.NeedsUpgrade() {
		return nil, ErrUpgradeRequired
	}
	out := *f
	out.MinWriterVersion = WriterVersion
	data, err := jsonv2.Marshal(&out, lenient, jsontext.WithIndent("  "))
	if err != nil {
		return nil, fmt.Errorf("encode linkz file: %w", err)
	}
	return append(data, '\n'), nil
}

var (
	// ErrBookmarkNotFound is returned when no bookmark has the given GUID.
	ErrBookmarkNotFound = errors.New("bookmark not found")
	// ErrInvalidTag is returned for an empty tag.
	ErrInvalidTag = errors.New("invalid tag")
	// ErrDuplicateTag is returned when a bookmark already has the tag.
	ErrDuplicateTag = errors.New("bookmark already has this tag")
	// ErrInvalidURL is returned for a URL that is not absolute, or missing
	// on a bookmark that is not a folder.
	ErrInvalidURL = errors.New("invalid URL")
	// ErrInvalidDate is returned for a date that is not like "2027-01-31".
	ErrInvalidDate = errors.New("invalid date")
	// ErrInvalidDays is returned for a negative number of days.
	ErrInvalidDays = errors.New("invalid number of days")
)

// Find returns the bookmark with guid at any depth, or nil.
func (f *File) Find(guid string) *Bookmark {
	var walk func(bs []Bookmark) *Bookmark
	walk = func(bs []Bookmark) *Bookmark {
		for i := range bs {
			if bs[i].GUID == guid {
				return &bs[i]
			}
			if b := walk(bs[i].Children); b != nil {
				return b
			}
		}
		return nil
	}
	if guid == "" {
		return nil
	}
	return walk(f.Bookmarks)
}

// HasURL reports whether a bookmark at any depth has exactly this URL.
func (f *File) HasURL(url string) bool {
	var has func(b Bookmark) bool
	has = func(b Bookmark) bool { return b.URL == url || slices.ContainsFunc(b.Children, has) }
	return url != "" && slices.ContainsFunc(f.Bookmarks, has)
}

// AddTag appends tag to b, fixed as Repair does,
// and sets UpdatedAt to now. It returns ErrInvalidTag for an empty tag and
// ErrDuplicateTag if b has the tag already.
func (b *Bookmark) AddTag(tag string, now time.Time) error {
	tag = normalizeTag(tag)
	if tag == "" {
		return ErrInvalidTag
	}
	if slices.Contains(b.Tags, tag) {
		return fmt.Errorf("%w: %q", ErrDuplicateTag, tag)
	}
	b.Tags = append(slices.Clip(b.Tags), tag)
	b.UpdatedAt = now
	return nil
}

// SetPinned adds PinTag to b or removes it and, if that changes b, sets
// UpdatedAt to now.
func (b *Bookmark) SetPinned(pinned bool, now time.Time) {
	i := slices.Index(b.Tags, PinTag)
	if pinned == (i >= 0) {
		return
	}
	if pinned {
		b.Tags = append(slices.Clip(b.Tags), PinTag)
	} else {
		b.Tags = slices.Concat(b.Tags[:i], b.Tags[i+1:])
	}
	b.UpdatedAt = now
}

// Edit sets b's title, notes and, unless link is nil, its URL, all without
// surrounding white space, and unless tags is nil, its tags, fixed like
// Repair does and without empty ones, and unless expireDate is nil, its
// ExpireDate, which "" clears, and unless defaultExpireDays is nil, its
// DefaultExpireDays, which 0 clears. It sets UpdatedAt to now if that changes
// b. A URL must be absolute, like "https://example.com", and no script
// (javascript:); only a folder may have none. Edit returns ErrInvalidURL, ErrInvalidDate or ErrInvalidDays and
// leaves b alone otherwise.
func (b *Bookmark) Edit(title, notes string, link *string, tags []string, expireDate *string, defaultExpireDays *int, now time.Time) error {
	title, notes = strings.TrimSpace(title), strings.TrimSpace(notes)
	u := b.URL
	if link != nil {
		u = strings.TrimSpace(*link)
		if u == "" && !b.IsFolder() {
			return fmt.Errorf("%w: a bookmark needs a URL", ErrInvalidURL)
		}
		if parsed, err := url.Parse(u); u != "" && (err != nil || !parsed.IsAbs()) {
			return fmt.Errorf("%w: %q is not an absolute URL", ErrInvalidURL, u)
		} else if u != b.URL && parsed.Scheme == "javascript" {
			// It would run as part of Linkz. One already in the file does not
			// block other edits; the UI never opens it.
			return fmt.Errorf("%w: a bookmark cannot run a script", ErrInvalidURL)
		}
	}
	t := b.Tags
	if tags != nil {
		t, _ = fixTags(tags)
	}
	e := b.ExpireDate
	if expireDate != nil {
		e = *expireDate
		if _, err := time.Parse(time.DateOnly, e); e != "" && err != nil {
			return fmt.Errorf("%w: %q", ErrInvalidDate, e)
		}
	}
	days := b.DefaultExpireDays
	if defaultExpireDays != nil {
		if days = *defaultExpireDays; days < 0 {
			return fmt.Errorf("%w: %d", ErrInvalidDays, days)
		}
	}
	if b.Title == title && b.Notes == notes && b.URL == u && slices.Equal(b.Tags, t) && b.ExpireDate == e && b.DefaultExpireDays == days {
		return nil
	}
	b.Title, b.Notes, b.URL, b.Tags, b.ExpireDate, b.DefaultExpireDays, b.UpdatedAt = title, notes, u, t, e, days, now
	return nil
}
