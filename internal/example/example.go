// Package example embeds the example linkz JSON file.
package example

import _ "embed"

// LinkzJSON contains the contents of linkz.json.
//
//go:embed linkz.json
var LinkzJSON []byte
