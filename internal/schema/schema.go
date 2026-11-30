// Package schema embeds the JSON schema for linkz files.
package schema

import _ "embed"

// LinkzFileJSON contains the contents of linkz_file.json.
//
//go:embed linkz_file.json
var LinkzFileJSON []byte
