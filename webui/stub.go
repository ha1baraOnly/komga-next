//go:build !embed_ui

package webui

import "net/http"

// GetFileSystem returns nil when embed_ui is not enabled
// The application should use the STATIC_PATH environment variable instead
func GetFileSystem() http.FileSystem {
	return nil
}
