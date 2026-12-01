//go:build embed_ui

package webui

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed dist/*
var content embed.FS

// GetFileSystem returns the http.FileSystem for the embedded assets
func GetFileSystem() http.FileSystem {
	fsys, err := fs.Sub(content, "dist")
	if err != nil {
		panic(err)
	}
	return http.FS(fsys)
}
