package archive

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/bodgit/sevenzip"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ulikunitz/xz/lzma"
)

func TestSevenZipSequentialStreamDecode(t *testing.T) {
	const childEnv = "KOMGA_SEVENZIP_DECODE_CHILD"
	if os.Getenv(childEnv) != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestSevenZipSequentialStreamDecode$", "-test.v")
		cmd.Env = append(os.Environ(), childEnv+"=1")
		output, err := cmd.CombinedOutput()
		t.Logf("isolated decoder test:\n%s", output)
		require.NoError(t, err)
		return
	}

	// RegisterDecompressor is process-global and has no getter for restoration.
	var decoded atomic.Int64
	sevenzip.RegisterDecompressor([]byte{0x21}, func(properties []byte, _ uint64, readers []io.ReadCloser) (io.ReadCloser, error) {
		config := lzma.Reader2Config{DictCap: (2 | (int(properties[0]) & 1)) << (properties[0]/2 + 11)}
		reader, err := config.NewReader2(readers[0])
		if err != nil {
			return nil, err
		}
		return &decodeCounter{Reader: reader, Closer: readers[0], bytes: &decoded}, nil
	})
	a, err := NewSevenZipArchiver(filepath.Join("testdata", "solid8-old.7z"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, a.Close()) })
	pages, err := a.ListImages(context.Background())
	require.NoError(t, err)
	require.Len(t, pages, 8)
	decoded.Store(0)
	for i, page := range pages {
		stream, err := a.GetEntryStream(context.Background(), page.FileName)
		require.NoError(t, err)
		data, err := io.ReadAll(stream)
		require.NoError(t, err)
		require.Equal(t, bytes.Repeat([]byte{byte(i)}, 8192), data)
		require.NoError(t, stream.Close())
	}
	t.Logf("payload=65536 decoder_output=%d (not physical I/O)", decoded.Load())
	require.Equal(t, int64(65536), decoded.Load())

	earlyArchiver, err := NewSevenZipArchiver(filepath.Join("testdata", "solid8-old.7z"))
	require.NoError(t, err)
	defer earlyArchiver.Close()
	decoded.Store(0)
	early, err := earlyArchiver.GetEntryStream(context.Background(), "000.jpg")
	require.NoError(t, err)
	_, err = io.ReadFull(early, make([]byte, 17))
	require.NoError(t, err)
	require.NoError(t, early.Close())
	require.Equal(t, int64(17), decoded.Load(), "early Close must not decode the remaining block")
	for _, page := range pages[1:] {
		stream, err := earlyArchiver.GetEntryStream(context.Background(), page.FileName)
		require.NoError(t, err)
		n, err := io.Copy(io.Discard, stream)
		require.NoError(t, err)
		require.Equal(t, int64(8192), n)
		require.NoError(t, stream.Close())
	}
	require.Equal(t, int64(65536), decoded.Load(), "later entries reuse the partial decoder")
}

type decodeCounter struct {
	io.Reader
	io.Closer
	bytes *atomic.Int64
}

func (r *decodeCounter) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.bytes.Add(int64(n))
	return n, err
}

func TestSevenZipConcurrentAndEarlyClose(t *testing.T) {
	a, err := NewSevenZipArchiver(filepath.Join("testdata", "solid8-old.7z"))
	require.NoError(t, err)
	defer a.Close()
	ctx := context.Background()
	early, err := a.GetEntryStream(ctx, "000.jpg")
	require.NoError(t, err)
	buf := make([]byte, 17)
	_, err = io.ReadFull(early, buf)
	require.NoError(t, err)
	require.NoError(t, early.Close())
	require.NoError(t, early.Close())

	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			pages, err := a.ListImages(ctx)
			if !assert.NoError(t, err) || !assert.Len(t, pages, 8) {
				return
			}
			index := 7 - i%8
			stream, err := a.GetEntryStream(ctx, fmt.Sprintf("%03d.jpg", index))
			if !assert.NoError(t, err) {
				return
			}
			defer stream.Close()
			data, err := io.ReadAll(stream)
			assert.NoError(t, err)
			assert.Equal(t, bytes.Repeat([]byte{byte(index)}, 8192), data)
		})
	}
	wg.Wait()
}

func TestSevenZipDirectMultivolumeStream(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "solid8-old.7z"))
	require.NoError(t, err)
	base := filepath.Join(t.TempDir(), "solid.7z")
	for i, start := 1, 0; start < len(data); i, start = i+1, start+200 {
		require.NoError(t, os.WriteFile(fmt.Sprintf("%s.%03d", base, i), data[start:min(start+200, len(data))], 0o600))
	}
	a, err := NewSevenZipArchiver(base + ".001")
	require.NoError(t, err)
	defer a.Close()
	for i := range 8 {
		stream, err := a.GetEntryStream(context.Background(), fmt.Sprintf("%03d.jpg", i))
		require.NoError(t, err)
		content, err := io.ReadAll(stream)
		require.NoError(t, err)
		require.NoError(t, stream.Close())
		require.Equal(t, bytes.Repeat([]byte{byte(i)}, 8192), content)
	}
	require.NoError(t, a.Close())
	require.NoError(t, a.Close())
}
