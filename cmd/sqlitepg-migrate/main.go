package main

import (
	"log"
	"os"

	"github.com/ha1baraOnly/komga-next/internal/infrastructure/migration/sqlitepg"
)

func main() {
	if err := sqlitepg.RunCLI("sqlitepg-migrate", os.Args[1:], os.Stdout, os.Stderr); err != nil {
		log.Fatal(err)
	}
}
