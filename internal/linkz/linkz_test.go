package linkz

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rs/xid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"linkz/internal/example"
)

func TestParseExample(t *testing.T) {
	f, err := Parse("linkz.json", example.LinkzJSON)
	require.NoError(t, err)
	assert.Equal(t, WriterVersion, f.MinWriterVersion)

	require.Len(t, f.Bookmarks, 1)
	g := f.Bookmarks[0]
	assert.Equal(t, "Google", g.Title)
	assert.Equal(t, []string{"google"}, g.Tags)
	require.Len(t, g.Children, 2)
	assert.Equal(t, "https://mail.google.com", g.Children[0].URL)
	assert.Equal(t, []string{"translate", "language"}, g.Children[1].Tags)
}

func TestWriterVersion(t *testing.T) {
	_, err := Parse("future.json", []byte(`{"minWriterVersion":3,"bookmarks":[{"newKind":true}]}`))
	require.ErrorIs(t, err, ErrUpgradeRequired)

	for _, tc := range []struct {
		name, prefix string
		wantErr      error
	}{
		{"legacy", "", nil},
		{"older", `"minWriterVersion":1,`, nil},
		{"current", `"minWriterVersion":2,`, nil},
		{"newer", `"minWriterVersion":3,`, ErrUpgradeRequired},
		{"zero", `"minWriterVersion":0,`, ErrSchemaViolation},
		{"fraction", `"minWriterVersion":1.5,`, ErrSchemaViolation},
		{"string", `"minWriterVersion":"2",`, ErrSchemaViolation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := Parse("test.json", []byte(`{`+tc.prefix+`"bookmarks":[]}`))
			if tc.wantErr == ErrSchemaViolation {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			data, err := Encode(f)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				assert.JSONEq(t, `{"minWriterVersion":2,"bookmarks":[]}`, string(data))
			}
		})
	}
}

func TestParseFields(t *testing.T) {
	data := []byte(`{"bookmarks":[{"guid":"9m4e2mr0ui3e8a215n4g","title":"T","url":"u","notes":"n",
		"created_at":"2024-01-02T03:04:05Z","updated_at":"2024-02-03T04:05:06+01:00"}]}`)

	f, err := Parse("x.json", data)
	require.NoError(t, err)

	require.Len(t, f.Bookmarks, 1)
	b := f.Bookmarks[0]
	assert.Equal(t, "9m4e2mr0ui3e8a215n4g", b.GUID)
	assert.Equal(t, "n", b.Notes)
	assert.True(t, b.CreatedAt.Equal(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)))
	assert.True(t, b.UpdatedAt.Equal(time.Date(2024, 2, 3, 3, 5, 6, 0, time.UTC)))
}

func TestParseInvalidJSON(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		wantErr string
	}{
		{name: "empty", data: "", wantErr: "f.json:1:1: invalid JSON: unexpected end of file"},
		{name: "truncated", data: "{\n  \"bookmarks\": [\n", wantErr: "f.json:3:1: invalid JSON: unexpected end of file"},
		{name: "bad character", data: "{\n  \"bookmarks\": [x]\n}", wantErr: "f.json:2:17: invalid JSON"},
		{name: "trailing data", data: "{\"bookmarks\": []}\n  {}", wantErr: "f.json:2:3: invalid JSON: unexpected data"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse("f.json", []byte(tc.data))

			require.ErrorIs(t, err, ErrInvalidJSON)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestParseSchemaViolation(t *testing.T) {
	tests := []struct {
		name string
		data string
		want []Problem
	}{
		{
			name: "root not an object",
			data: `[]`,
			want: []Problem{{Line: 1, Column: 1, Pointer: "/", Message: "got array, want object"}},
		},
		{
			name: "missing bookmarks",
			data: "{\n  \"other\": 1\n}",
			want: []Problem{{Line: 1, Column: 1, Pointer: "/", Message: "missing property 'bookmarks'"}},
		},
		{
			name: "bookmark without url or children",
			data: "{\n  \"bookmarks\": [\n    {\"url\": \"a\"},\n    {\"title\": \"x\"}\n  ]\n}",
			want: []Problem{
				{Line: 4, Column: 5, Pointer: "/bookmarks/1", Message: "missing property 'url'"},
				{Line: 4, Column: 5, Pointer: "/bookmarks/1", Message: "missing property 'children'"},
			},
		},
		{
			name: "wrong type in nested child",
			data: "{\"bookmarks\": [{\"children\": [\n  {\"url\": 42}\n]}]}",
			want: []Problem{{Line: 2, Column: 11, Pointer: "/bookmarks/0/children/0/url", Message: "got number, want string"}},
		},
		{
			name: "invalid date-time",
			data: "{\"bookmarks\": [{\"url\": \"u\", \"created_at\": \"yesterday\"}]}",
			want: []Problem{{Line: 1, Column: 43, Pointer: "/bookmarks/0/created_at", Message: "'yesterday' is not valid date-time: less than 20 characters long"}},
		},
		{
			name: "multibyte characters count as one column",
			data: "{\"bookmarks\": [{\"title\": \"äöü\", \"url\": true}]}",
			want: []Problem{{Line: 1, Column: 40, Pointer: "/bookmarks/0/url", Message: "got boolean, want string"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse("f.json", []byte(tc.data))

			require.ErrorIs(t, err, ErrSchemaViolation)
			var verr *ValidationError
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, "f.json", verr.Name)
			assert.ElementsMatch(t, tc.want, verr.Problems)
			for _, p := range tc.want {
				assert.Contains(t, err.Error(), p.Message)
			}
		})
	}
}

func TestValidationErrorMessage(t *testing.T) {
	_, err := Parse("f.json", []byte("{\n\"bookmarks\": [{}]}"))

	require.Error(t, err)
	assert.Equal(t, `f.json does not match the linkz file schema:
  f.json:2:15: at "/bookmarks/0": missing property 'url'
  f.json:2:15: at "/bookmarks/0": missing property 'children'`, err.Error())
}

func TestParseDates(t *testing.T) {
	tests := []struct {
		name  string
		value string
		// want is the parsed time; zero means the value must be rejected.
		want time.Time
	}{
		{name: "UTC", value: "2024-01-02T03:04:05Z", want: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)},
		{name: "offset", value: "2024-01-02T04:04:05+01:00", want: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)},
		{name: "fractional seconds", value: "2024-01-02T03:04:05.123Z", want: time.Date(2024, 1, 2, 3, 4, 5, 123e6, time.UTC)},
		{name: "leap day", value: "2024-02-29T00:00:00Z", want: time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)},
		{name: "not a date", value: "yesterday"},
		{name: "date only", value: "2024-01-02"},
		{name: "missing time zone", value: "2024-01-02T03:04:05"},
		{name: "space separator", value: "2024-01-02 03:04:05Z"},
		{name: "invalid month", value: "2024-13-02T03:04:05Z"},
		{name: "invalid day", value: "2024-02-30T03:04:05Z"},
		{name: "no leap day", value: "2023-02-29T03:04:05Z"},
		{name: "invalid hour", value: "2024-01-02T24:04:05Z"},
		{name: "invalid minute", value: "2024-01-02T03:60:05Z"},
		{name: "invalid offset", value: "2024-01-02T03:04:05+25:00"},
		{name: "lowercase separators", value: "2024-01-02t03:04:05z"},
		{name: "leap second", value: "2016-12-31T23:59:60Z"},
		{name: "empty", value: ""},
	}

	for _, field := range []string{"created_at", "updated_at"} {
		for _, tc := range tests {
			t.Run(field+"/"+tc.name, func(t *testing.T) {
				data := fmt.Sprintf(`{"bookmarks": [{"url": "u", %q: %q}]}`, field, tc.value)

				f, err := Parse("f.json", []byte(data))

				if tc.want.IsZero() {
					require.ErrorIs(t, err, ErrSchemaViolation)
					var verr *ValidationError
					require.ErrorAs(t, err, &verr)
					require.Len(t, verr.Problems, 1)
					assert.Equal(t, "/bookmarks/0/"+field, verr.Problems[0].Pointer)
					return
				}
				require.NoError(t, err)
				got := f.Bookmarks[0].CreatedAt
				if field == "updated_at" {
					got = f.Bookmarks[0].UpdatedAt
				}
				assert.True(t, tc.want.Equal(got), "got %v, want %v", got, tc.want)
			})
		}
	}
}

func TestParseTags(t *testing.T) {
	tests := []struct {
		name    string
		tags    string
		want    []string
		wantMsg string
	}{
		{name: "strings", tags: `["a", "b"]`, want: []string{"a", "b"}},
		{name: "empty", tags: `[]`, want: []string{}},
		{name: "not an array", tags: `"a"`, wantMsg: "got string, want array"},
		{name: "non-string item", tags: `["a", 1]`, wantMsg: "got number, want string"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := fmt.Sprintf(`{"bookmarks": [{"url": "u", "tags": %s}]}`, tc.tags)

			f, err := Parse("f.json", []byte(data))

			if tc.wantMsg != "" {
				require.ErrorIs(t, err, ErrSchemaViolation)
				assert.Contains(t, err.Error(), tc.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, f.Bookmarks[0].Tags)
		})
	}
}

func TestParseGUID(t *testing.T) {
	tests := []struct {
		name    string
		guid    string
		wantErr bool
	}{
		{name: "valid", guid: "9m4e2mr0ui3e8a215n4g"},
		{name: "valid ending in 0", guid: "aaaaaaaaaaaaaaaaaaa0"},
		{name: "empty", guid: ""},
		{name: "too short", guid: "9m4e2mr0ui3e8a215n4", wantErr: true},
		{name: "too long", guid: "9m4e2mr0ui3e8a215n4g0", wantErr: true},
		{name: "letter beyond v", guid: "9m4e2mr0ui3e8a215nwg", wantErr: true},
		{name: "upper case", guid: "9M4E2MR0UI3E8A215N4G", wantErr: true},
		{name: "last character not 0 or g", guid: "aaaaaaaaaaaaaaaaaaaa", wantErr: true},
		{name: "embedded in other text", guid: "x9m4e2mr0ui3e8a215n4g", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := fmt.Sprintf(`{"bookmarks": [{"guid": %q, "url": "u"}]}`, tc.guid)

			f, err := Parse("f.json", []byte(data))

			// The schema must agree with xid, which Repair uses.
			_, xidErr := xid.FromString(tc.guid)
			if tc.wantErr {
				require.ErrorIs(t, err, ErrSchemaViolation)
				assert.Contains(t, err.Error(), "/bookmarks/0/guid")
				assert.Error(t, xidErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.guid, f.Bookmarks[0].GUID)
			assert.Equal(t, tc.guid == "", xidErr != nil)
		})
	}
}

func TestParseLenient(t *testing.T) {
	tests := []struct {
		name      string
		bookmark  string
		wantTitle string
	}{
		{name: "repeated name, the last wins", bookmark: `{"url":"u","title":"x","title":"y"}`, wantTitle: "y"},
		{name: "name in other case", bookmark: `{"url":"u","Title":"Upper"}`, wantTitle: "Upper"},
		{name: "invalid UTF-8", bookmark: "{\"url\":\"u\",\"title\":\"a\xffb\"}", wantTitle: "a�b"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, err := Parse("f.json", []byte(`{"bookmarks":[`+tc.bookmark+`]}`))
			require.NoError(t, err)
			assert.Equal(t, tc.wantTitle, f.Bookmarks[0].Title)

			out, err := Encode(f)
			require.NoError(t, err)
			assert.Equal(t, 1, strings.Count(string(out), `"title"`), "written once, in lower case: %s", out)
			assert.NotContains(t, string(out), `"Title"`)
		})
	}
}

func TestParseEmptyFolder(t *testing.T) {
	f, err := Parse("f.json", []byte(`{"bookmarks":[{"title":"F","children":[]},{"url":"u"}]}`))
	require.NoError(t, err)

	assert.True(t, f.Bookmarks[0].IsFolder())
	assert.False(t, f.Bookmarks[1].IsFolder())

	out, err := Encode(f)
	require.NoError(t, err)
	assert.Contains(t, string(out), `"children": []`, "an empty folder stays a folder when written")
	again, err := Parse("f.json", out)
	require.NoError(t, err)
	assert.True(t, again.Bookmarks[0].IsFolder())
}
