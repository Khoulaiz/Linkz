package linkz

import (
	"bytes"
	"encoding/json"
	"strconv"
	"unicode/utf8"
)

// lineCol converts a byte offset in data to a 1-based line and column.
// Columns count runes, so they match what editors display.
func lineCol(data []byte, offset int) (line, col int) {
	offset = min(max(offset, 0), len(data))
	before := data[:offset]
	line = bytes.Count(before, []byte{'\n'}) + 1
	lineStart := bytes.LastIndexByte(before, '\n') + 1
	col = utf8.RuneCount(before[lineStart:]) + 1
	return line, col
}

// skipSpace returns the offset of the first byte at or after off that is not
// JSON whitespace.
func skipSpace(data []byte, off int) int {
	for off < len(data) {
		switch data[off] {
		case ' ', '\t', '\n', '\r':
			off++
		default:
			return off
		}
	}
	return off
}

// skipSeparators is like skipSpace but also skips the ':' and ',' that
// json.Decoder consumes lazily between tokens.
func skipSeparators(data []byte, off int) int {
	for {
		off = skipSpace(data, off)
		if off < len(data) && (data[off] == ':' || data[off] == ',') {
			off++
			continue
		}
		return off
	}
}

// valueOffset returns the byte offset in data where the value at path starts.
// data must be valid JSON. If path cannot be followed, the offset of the
// deepest value found along it is returned.
func valueOffset(data []byte, path []string) int {
	dec := json.NewDecoder(bytes.NewReader(data))
	return findValue(dec, data, path)
}

func findValue(dec *json.Decoder, data []byte, path []string) int {
	start := skipSeparators(data, int(dec.InputOffset()))
	if len(path) == 0 {
		return start
	}

	tok, err := dec.Token()
	if err != nil {
		return start
	}
	switch tok {
	case json.Delim('{'):
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return start
			}
			if key == path[0] {
				return findValue(dec, data, path[1:])
			}
			if !skipValue(dec) {
				return start
			}
		}
	case json.Delim('['):
		idx, err := strconv.Atoi(path[0])
		if err != nil {
			return start
		}
		for i := 0; dec.More(); i++ {
			if i == idx {
				return findValue(dec, data, path[1:])
			}
			if !skipValue(dec) {
				return start
			}
		}
	}
	return start
}

// skipValue consumes the next complete value from dec. It reports false on a
// decoding error.
func skipValue(dec *json.Decoder) bool {
	depth := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		switch tok {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
		if depth == 0 {
			return true
		}
	}
}
