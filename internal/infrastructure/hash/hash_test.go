package hash

import (
	"bytes"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type errReader struct {
	err error
}

func (r *errReader) Read(_ []byte) (int, error) {
	return 0, r.err
}

func TestHasher_HashBytesAndReader(t *testing.T) {
	data := []byte("hash-me")

	md5Hasher := NewHasher(HashTypeMD5)
	shaHasher := NewHasher(HashTypeSHA256)
	defaultHasher := NewHasher(HashType("UNKNOWN"))

	md5Expected := md5.Sum(data)
	shaExpected := sha256.Sum256(data)

	assert.Equal(t, hex.EncodeToString(md5Expected[:]), md5Hasher.HashBytes(data))
	assert.Equal(t, hex.EncodeToString(shaExpected[:]), shaHasher.HashBytes(data))
	assert.Equal(t, md5Hasher.HashBytes(data), defaultHasher.HashBytes(data), "default hash type should fallback to MD5")

	md5FromReader, err := md5Hasher.HashReader(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, hex.EncodeToString(md5Expected[:]), md5FromReader)

	shaFromReader, err := shaHasher.HashReader(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, hex.EncodeToString(shaExpected[:]), shaFromReader)
}

func TestHasher_HashReaderError(t *testing.T) {
	hasher := NewHasher(HashTypeMD5)
	_, err := hasher.HashReader(&errReader{err: errors.New("read boom")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read boom")
}

func TestHasher_HashFileAndQuickHash(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "sample.bin")

	large := make([]byte, 128)
	for i := range large {
		large[i] = byte(i)
	}
	require.NoError(t, os.WriteFile(path, large, 0o644))

	hasher := NewHasher(HashTypeMD5)

	fileHash, err := hasher.HashFile(path)
	require.NoError(t, err)
	assert.NotEmpty(t, fileHash)

	smallQuickHash, err := hasher.QuickHash(path, 64) // file size <= sample*3 => full hash branch
	require.NoError(t, err)
	assert.Equal(t, fileHash, smallQuickHash)

	quickHash, err := hasher.QuickHash(path, 16) // file size > sample*3 => sampled branch
	require.NoError(t, err)

	expectedHasher := md5.New()
	_, _ = expectedHasher.Write(large[:16])
	midOffset := (int64(len(large)) - 16) / 2
	_, _ = expectedHasher.Write(large[midOffset : midOffset+16])
	_, _ = expectedHasher.Write(large[len(large)-16:])
	expectedQuickHash := hex.EncodeToString(expectedHasher.Sum(nil))

	assert.Equal(t, expectedQuickHash, quickHash)
}

func TestHasher_QuickHashAndFileErrors(t *testing.T) {
	hasher := NewHasher(HashTypeMD5)

	t.Run("open error", func(t *testing.T) {
		_, err := hasher.HashFile(filepath.Join(t.TempDir(), "missing.bin"))
		require.Error(t, err)
	})

	t.Run("quick hash open error", func(t *testing.T) {
		_, err := hasher.QuickHash(filepath.Join(t.TempDir(), "missing.bin"), 8)
		require.Error(t, err)
	})

	t.Run("quick hash read error on directory", func(t *testing.T) {
		dir := t.TempDir()
		_, err := hasher.QuickHash(dir, 8)
		require.Error(t, err)
	})
}

func TestHashHelpers(t *testing.T) {
	data := []byte("helpers")
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "helpers.txt")
	require.NoError(t, os.WriteFile(path, data, 0o644))

	md5Expected := md5.Sum(data)
	shaExpected := sha256.Sum256(data)

	assert.Equal(t, hex.EncodeToString(md5Expected[:]), MD5(data))
	assert.Equal(t, hex.EncodeToString(shaExpected[:]), SHA256(data))

	md5FileHash, err := MD5File(path)
	require.NoError(t, err)
	assert.Equal(t, hex.EncodeToString(md5Expected[:]), md5FileHash)

	shaFileHash, err := SHA256File(path)
	require.NoError(t, err)
	assert.Equal(t, hex.EncodeToString(shaExpected[:]), shaFileHash)

	_, err = MD5File(filepath.Join(tmpDir, "missing.bin"))
	require.Error(t, err)
	_, err = SHA256File(filepath.Join(tmpDir, "missing.bin"))
	require.Error(t, err)
}

func TestHasher_HashReaderConsumesStream(t *testing.T) {
	hasher := NewHasher(HashTypeSHA256)
	reader := bytes.NewBufferString("stream-content")

	got, err := hasher.HashReader(reader)
	require.NoError(t, err)
	assert.NotEmpty(t, got)

	remaining, readErr := io.ReadAll(reader)
	require.NoError(t, readErr)
	assert.Empty(t, remaining, "reader should be fully consumed")
}
