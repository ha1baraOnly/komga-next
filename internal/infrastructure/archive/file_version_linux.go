package archive

import (
	"crypto/sha256"
	"fmt"
	"os"
	"syscall"
)

// archiveContentVersion uses only metadata of the already opened fd. In
// particular, atime must not invalidate a version when an entry is read.
func archiveContentVersion(info os.FileInfo) string {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	version := fmt.Sprintf("%d:%d:%d:%d:%d:%d", stat.Dev, stat.Ino, info.Size(),
		info.ModTime().UnixNano(), stat.Ctim.Sec, stat.Ctim.Nsec)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(version)))
}

func sameFileChangeTime(a, b os.FileInfo) bool {
	left, leftOK := a.Sys().(*syscall.Stat_t)
	right, rightOK := b.Sys().(*syscall.Stat_t)
	return !leftOK || !rightOK || left.Ctim == right.Ctim
}
