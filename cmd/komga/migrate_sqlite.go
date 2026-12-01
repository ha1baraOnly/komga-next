package main

import (
	"os"

	"github.com/ha1baraOnly/komga-next/internal/infrastructure/migration/sqlitepg"
)

func migrateSQLiteCmd(args []string) error {
	return sqlitepg.RunCLI("komga-next migrate-sqlite", args, os.Stdout, os.Stderr)
}
