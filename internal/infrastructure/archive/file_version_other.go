//go:build !linux

package archive

import "os"

// Do not issue a stream validator without an opened-fd change-time contract.
// The existing pool behavior is unchanged on these platforms.
func archiveContentVersion(os.FileInfo) string { return "" }

func sameFileChangeTime(os.FileInfo, os.FileInfo) bool { return true }
