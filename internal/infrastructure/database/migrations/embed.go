package migrations

import "embed"

//go:embed main/*.sql
var MainMigrations embed.FS
