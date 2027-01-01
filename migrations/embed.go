// Package migrations holds the SQL migrations of the database, built into the program.
package migrations

import "embed"

// FS has the migration files, at its root.
//
//go:embed *.sql
var FS embed.FS
