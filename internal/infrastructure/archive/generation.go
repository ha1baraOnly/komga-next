package archive

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/bodgit/sevenzip"
)

// ErrArchiveChanged means that a stable archive generation could not be opened.
var ErrArchiveChanged = errors.New("archive changed while opening")

type archiveCandidate struct {
	archiver Archiver
	version  os.FileInfo
	closer   io.Closer
}

func sameFileVersion(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && sameFileChangeTime(a, b)
}

// A non-nil candidate owns its closer even when parsing fails.
func openArchiveCandidate(path string) (*archiveCandidate, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	candidate := &archiveCandidate{closer: f}
	before, err := f.Stat()
	if err != nil {
		return candidate, fmt.Errorf("stat opened archive: %w", err)
	}
	candidate.version = before
	a, closer, parseErr := archiverFromFile(path, f, before.Size())
	candidate.archiver = a
	if closer != nil {
		candidate.closer = closer
	}
	after, statErr := f.Stat()
	if statErr != nil {
		return candidate, errors.Join(parseErr, fmt.Errorf("stat parsed archive: %w", statErr))
	}
	if !sameFileVersion(before, after) {
		return candidate, errors.Join(ErrArchiveChanged, parseErr)
	}
	if parseErr == nil {
		// Only these readers are bound to this fd. RAR reopens by path.
		switch reader := a.(type) {
		case *ZipArchiver:
			reader.contentVersion = archiveContentVersion(after)
		case *SevenZipArchiver:
			reader.contentVersion = archiveContentVersion(after)
		}
	}
	return candidate, parseErr
}

func archiverFromFile(path string, f *os.File, size int64) (Archiver, io.Closer, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".zip", ".cbz", ".epub":
		reader, err := zip.NewReader(f, size)
		if err != nil {
			return nil, nil, fmt.Errorf("parse ZIP: %w", err)
		}
		a := newZipArchiver(reader, f)
		return a, a, nil
	case ".7z", ".cb7":
		reader, err := sevenzip.NewReader(f, size)
		if err != nil {
			return nil, nil, fmt.Errorf("parse 7z: %w", err)
		}
		a := &SevenZipArchiver{reader: reader, closer: f}
		return a, a, nil
	default:
		// RAR still opens entry streams by path; the held fd is not a snapshot.
		a, err := NewArchiver(path)
		return a, f, err
	}
}

func (c *archiveCandidate) Close() error {
	return c.closer.Close()
}
