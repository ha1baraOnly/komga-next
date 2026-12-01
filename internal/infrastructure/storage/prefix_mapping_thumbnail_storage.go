package storage

import (
	"errors"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// PrefixMappingThumbnailStorage rewrites managed absolute paths between the
// path scheme stored in the database (the runtime deployment layout) and a
// locally mounted view of the same storage tree. It lets the repair command run
// against a network-mounted thumbnails directory while rows keep their original
// deployment URLs. Paths outside the database prefix pass through unchanged and
// fail closed in the inner ownership proofs.
type PrefixMappingThumbnailStorage struct {
	inner       repository.ThumbnailStorage
	dbPrefix    string
	localPrefix string
}

// NewPrefixMappingThumbnailStorage wraps inner so database-style paths under
// dbPrefix resolve inside the local tree and locally produced paths are stored
// back in database form. Identity mappings are cheap pass-throughs.
func NewPrefixMappingThumbnailStorage(inner repository.ThumbnailStorage, dbPrefix, localPrefix string) repository.ThumbnailStorage {
	dbPrefix = strings.TrimRight(strings.TrimSpace(dbPrefix), "/")
	localPrefix = strings.TrimRight(strings.TrimSpace(localPrefix), "/")
	if dbPrefix == "" || localPrefix == "" || dbPrefix == localPrefix {
		return inner
	}
	return &PrefixMappingThumbnailStorage{inner: inner, dbPrefix: dbPrefix, localPrefix: localPrefix}
}

func (s *PrefixMappingThumbnailStorage) toLocal(path string) string {
	if rest, ok := strings.CutPrefix(path, s.dbPrefix+"/"); ok {
		return s.localPrefix + "/" + rest
	}
	return path
}

func (s *PrefixMappingThumbnailStorage) fromLocal(path string) string {
	if rest, ok := strings.CutPrefix(path, s.localPrefix+"/"); ok {
		return s.dbPrefix + "/" + rest
	}
	return path
}

func (s *PrefixMappingThumbnailStorage) Save(entityType, id string, data []byte, mediaType string) (string, error) {
	path, err := s.inner.Save(entityType, id, data, mediaType)
	if err != nil {
		return "", err
	}
	return s.fromLocal(path), nil
}

func (s *PrefixMappingThumbnailStorage) Replace(entityType, id string, data []byte, mediaType string) (string, error) {
	replacer, ok := s.inner.(repository.ThumbnailStorageAtomicReplace)
	if !ok {
		return "", errReplaceUnsupported
	}
	path, err := replacer.Replace(entityType, id, data, mediaType)
	if err != nil {
		return "", err
	}
	return s.fromLocal(path), nil
}

var errReplaceUnsupported = errors.New("inner thumbnail storage does not support atomic replace")

func (s *PrefixMappingThumbnailStorage) Load(path string) ([]byte, error) {
	return s.inner.Load(s.toLocal(path))
}

func (s *PrefixMappingThumbnailStorage) Delete(path string) error {
	return s.inner.Delete(s.toLocal(path))
}

func (s *PrefixMappingThumbnailStorage) Exists(path string) bool {
	return s.inner.Exists(s.toLocal(path))
}

func (s *PrefixMappingThumbnailStorage) Owns(entityType, id, path, mediaType string) bool {
	owned, ok := s.inner.(repository.ThumbnailStorageOwnership)
	if !ok {
		return false
	}
	return owned.Owns(entityType, id, s.toLocal(path), mediaType)
}

func (s *PrefixMappingThumbnailStorage) IsManaged(path string) (bool, error) {
	classifier, ok := s.inner.(repository.ThumbnailStoragePathClassification)
	if !ok {
		return false, errReplaceUnsupported
	}
	return classifier.IsManaged(s.toLocal(path))
}
