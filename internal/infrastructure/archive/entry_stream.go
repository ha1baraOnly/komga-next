package archive

import "io"

// entryStream binds metadata to the entry actually opened by the archive
// reader, instead of potentially stale database page sizes or path metadata.
type entryStream struct {
	io.ReadCloser
	version string
	size    int64
}

func (s *entryStream) ContentVersion() string { return s.version }
func (s *entryStream) ContentSize() int64     { return s.size }

func wrapEntryStream(stream io.ReadCloser, sourceVersion, name string, size int64) io.ReadCloser {
	version := ""
	if sourceVersion != "" && size > 0 {
		version = sourceVersion + ":" + name
	}
	return &entryStream{ReadCloser: stream, version: version, size: size}
}
