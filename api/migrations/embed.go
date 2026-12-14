// Package migrations embeds the SQL migrations in the API binary, so
// `api migrate` can run them where the source tree is not available.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
