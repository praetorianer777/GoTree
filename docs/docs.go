// Package docs embeds the documentation that the server hands out itself.
package docs

import _ "embed"

// OpenAPI is the OpenAPI description of the HTTP API, served at
// /api/openapi.json.
//
//go:embed openapi.json
var OpenAPI []byte
