// Package linkz parses and validates linkz bookmark files.
package linkz

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"linkz/internal/schema"
)

const schemaURL = "linkz_file.json"

// WriterVersion is the file format this writer supports, independent of the app release.
// Version 1 predates the marker. Bump only for changes older writers cannot preserve.
const WriterVersion = 2

var (
	// ErrUpgradeRequired means the file can only be opened read-only.
	ErrUpgradeRequired = errors.New("this bookmark file is read-only. Please upgrade Linkz to make changes")
	// ErrInvalidJSON is returned when a linkz file is not well-formed JSON.
	ErrInvalidJSON = errors.New("invalid JSON")
	// ErrSchemaViolation is returned when a linkz file does not match the schema.
	ErrSchemaViolation = errors.New("does not match the linkz file schema")
)

// File is the top-level structure of a linkz file. See schema.LinkzFileJSON.
type File struct {
	MinWriterVersion int        `json:"minWriterVersion,omitzero,case:strict"`
	Bookmarks        []Bookmark `json:"bookmarks"`
	// Unknown keeps members the schema allows but File does not know, so a
	// rewritten file does not lose them.
	Unknown jsontext.Value `json:",embed"`
}

// NeedsUpgrade reports whether writing the file could lose newer data.
func (f *File) NeedsUpgrade() bool { return f.MinWriterVersion > WriterVersion }

// Bookmark is a single bookmark, or a folder of bookmarks when Children is
// not nil; an empty folder has an empty, non-nil Children.
type Bookmark struct {
	GUID  string   `json:"guid,omitempty"`
	Title string   `json:"title,omitempty"`
	URL   string   `json:"url,omitempty"`
	Notes string   `json:"notes,omitempty"`
	Tags  []string `json:"tags,omitempty"`
	// ExpireDate is the day until which the user wants to keep the bookmark,
	// like "2027-01-31"; empty means it does not expire.
	ExpireDate string `json:"expireDate,omitempty"`
	// DefaultExpireDays is, for a folder, after how many days the UI lets a
	// new bookmark in it expire, unless the user changes that; 0 means never.
	DefaultExpireDays int        `json:"defaultExpireDays,omitzero"`
	CreatedAt         time.Time  `json:"created_at,omitzero"`
	UpdatedAt         time.Time  `json:"updated_at,omitzero"`
	Children          []Bookmark `json:"children,omitzero"` // omitzero keeps an empty folder's []
	// OldPinned is how files up to v0.2.0 mark a pinned bookmark; Repair
	// turns it into PinTag, so it is never written.
	OldPinned bool `json:"pinned,omitzero"`
	// Unknown keeps members Bookmark does not know; see File.Unknown.
	Unknown jsontext.Value `json:",embed"`
}

// PinTag is the tag that makes a bookmark a pinned one.
const PinTag = "pin"

// IsFolder reports whether b is a folder, which may be empty.
func (b *Bookmark) IsFolder() bool { return b.Children != nil }

// Problem describes a single location in a linkz file that violates the schema.
type Problem struct {
	// Line and Column are 1-based and point at the offending JSON value.
	Line, Column int
	// Pointer is the JSON pointer of the offending value, e.g. "/bookmarks/0".
	Pointer string
	Message string
}

// ValidationError lists all schema violations found in a linkz file.
// It matches ErrSchemaViolation with errors.Is.
type ValidationError struct {
	Name     string
	Problems []Problem
}

func (e *ValidationError) Error() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s %s:", e.Name, ErrSchemaViolation)
	for _, p := range e.Problems {
		fmt.Fprintf(&sb, "\n  %s:%d:%d: at %q: %s", e.Name, p.Line, p.Column, p.Pointer, p.Message)
	}
	return sb.String()
}

// Is reports whether target is ErrSchemaViolation.
func (e *ValidationError) Is(target error) bool { return target == ErrSchemaViolation }

// compiledSchema compiles the embedded schema once. It is safe for concurrent use.
var compiledSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema.LinkzFileJSON))
	if err != nil {
		return nil, fmt.Errorf("unmarshal schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource(schemaURL, doc); err != nil {
		return nil, fmt.Errorf("add schema resource: %w", err)
	}
	sch, err := c.Compile(schemaURL)
	if err != nil {
		return nil, fmt.Errorf("compile schema: %w", err)
	}
	return sch, nil
})

// Parse validates data against the linkz file schema and decodes it. name
// identifies the file in error messages. A schema violation is reported as a
// *ValidationError; malformed JSON wraps ErrInvalidJSON.
func Parse(name string, data []byte) (*File, error) {
	sch, err := compiledSchema()
	if err != nil {
		return nil, err
	}

	inst, err := decodeInstance(name, data)
	if err != nil {
		return nil, err
	}

	if err := sch.Validate(inst); err != nil {
		// A newer format may also contain fields this reader cannot decode.
		root, _ := inst.(map[string]any)
		version, _ := root["minWriterVersion"].(json.Number)
		if n, e := version.Int64(); e == nil && n > WriterVersion {
			return nil, fmt.Errorf("%s requires writer version %d: %w", name, n, ErrUpgradeRequired)
		}
		var verr *jsonschema.ValidationError
		if !errors.As(err, &verr) {
			return nil, fmt.Errorf("validate %s: %w", name, err)
		}
		return nil, &ValidationError{Name: name, Problems: problems(data, verr)}
	}

	// Read as leniently as encoding/json (v1) did, which the schema check
	// above still uses: repeated names (the last wins), names in any case and
	// invalid UTF-8 are accepted.
	var f File
	err = jsonv2.Unmarshal(data, &f, lenient, jsonv2.MatchCaseInsensitiveNames(true))
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	return &f, nil
}

// lenient accepts what encoding/json (v1) does. Unknown members keep such data
// as it is, so writing them needs it too.
var lenient = jsonv2.JoinOptions(jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))

// Marshal returns f as compact JSON.
func Marshal(f *File) ([]byte, error) { return jsonv2.Marshal(f, lenient) }

// Unmarshal decodes the output of Marshal, without the checks of Parse.
func Unmarshal(data []byte) (*File, error) {
	var f File
	if err := jsonv2.Unmarshal(data, &f, lenient); err != nil {
		return nil, err
	}
	return &f, nil
}

// decodeInstance decodes data into a generic value for schema validation,
// keeping number precision. Errors carry the line and column of the problem.
func decodeInstance(name string, data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		var serr *json.SyntaxError
		switch {
		case errors.As(err, &serr):
			// Offset points just past the offending byte.
			line, col := lineCol(data, max(int(serr.Offset)-1, 0))
			return nil, fmt.Errorf("%s:%d:%d: %w: %s", name, line, col, ErrInvalidJSON, serr.Error())
		case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			line, col := lineCol(data, len(data))
			return nil, fmt.Errorf("%s:%d:%d: %w: unexpected end of file", name, line, col, ErrInvalidJSON)
		default:
			return nil, fmt.Errorf("%s: %w: %w", name, ErrInvalidJSON, err)
		}
	}
	if off := skipSpace(data, int(dec.InputOffset())); off < len(data) {
		line, col := lineCol(data, off)
		return nil, fmt.Errorf("%s:%d:%d: %w: unexpected data after top-level value", name, line, col, ErrInvalidJSON)
	}
	return v, nil
}

// problems flattens the leaf causes of verr into Problems sorted by position.
func problems(data []byte, verr *jsonschema.ValidationError) []Problem {
	p := message.NewPrinter(language.English)
	var out []Problem
	var walk func(e *jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) > 0 {
			for _, c := range e.Causes {
				walk(c)
			}
			return
		}
		line, col := lineCol(data, valueOffset(data, e.InstanceLocation))
		out = append(out, Problem{
			Line:    line,
			Column:  col,
			Pointer: jsonPointer(e.InstanceLocation),
			Message: e.ErrorKind.LocalizedString(p),
		})
	}
	walk(verr)

	slices.SortStableFunc(out, func(a, b Problem) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return a.Column - b.Column
	})
	return out
}

func jsonPointer(path []string) string {
	if len(path) == 0 {
		return "/"
	}
	r := strings.NewReplacer("~", "~0", "/", "~1")
	var sb strings.Builder
	for _, tok := range path {
		sb.WriteByte('/')
		sb.WriteString(r.Replace(tok))
	}
	return sb.String()
}
