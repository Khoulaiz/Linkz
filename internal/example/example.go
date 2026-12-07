// Package example embeds the example linkz JSON file and config file.
package example

import _ "embed"

// LinkzJSON contains the contents of linkz.json.
//
//go:embed linkz.json
var LinkzJSON []byte

// ConfigTOML contains the contents of config.toml, with every setting
// commented out.
//
//go:embed config.toml
var ConfigTOML []byte
