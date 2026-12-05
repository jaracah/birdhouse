// Package migrations embeds the schema migrations into the binary, so the
// image that serves traffic can also migrate the database it points at
// (`api migrate up`) with no checkout at deploy time. Files are NNN_name.sql,
// applied in name order, each exactly once; see pkg/database/migrate.go.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
