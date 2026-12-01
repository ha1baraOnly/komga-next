package media

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	archiveinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
	"github.com/stretchr/testify/require"
)

func TestBookAnalyzer_StreamGenerationsSurvivePoolClose(t *testing.T) {
	for _, ext := range []string{".cbz", ".7z"} {
		t.Run(ext, func(t *testing.T) {
			ctx := context.Background()
			oldBytes, newBytes := []byte("OLD"), []byte("NEW")
			name := "000.jpg"
			book := filepath.Join(t.TempDir(), "book"+ext)
			next := filepath.Join(t.TempDir(), "next"+ext)
			if ext == ".cbz" {
				require.NoError(t, archiveinfra.CreateZip(book, map[string][]byte{name: oldBytes}))
				require.NoError(t, archiveinfra.CreateZip(next, map[string][]byte{name: newBytes}))
			} else {
				copyGenerationFixture(t, "old", book)
				copyGenerationFixture(t, "new", next)
				oldBytes = bytes.Repeat([]byte{0}, 8192)
				newBytes = bytes.Repeat([]byte{16}, 8192)
			}
			info, err := os.Stat(book)
			require.NoError(t, err)
			require.NoError(t, os.Chtimes(next, info.ModTime(), info.ModTime()))
			nextInfo, err := os.Stat(next)
			require.NoError(t, err)
			require.Equal(t, info.Size(), nextInfo.Size())
			require.Equal(t, info.ModTime(), nextInfo.ModTime())

			pool := archiveinfra.NewArchiverPool(time.Hour)
			defer pool.Close()
			a := NewBookAnalyzerWithPool(pool)
			pages := []model.MediaPage{{FileName: name, MediaType: "image/jpeg"}}
			oldStream, _, err := a.GetPageStream(ctx, book, 0, pages)
			require.NoError(t, err)
			defer oldStream.Close()
			require.NoError(t, os.Rename(next, book))
			newStream, _, err := a.GetPageStream(ctx, book, 0, pages)
			require.NoError(t, err)
			defer newStream.Close()
			data, err := io.ReadAll(newStream)
			require.NoError(t, err)
			require.Equal(t, newBytes, data)
			require.NoError(t, newStream.Close())
			require.NoError(t, pool.Close())
			data, err = io.ReadAll(oldStream)
			require.NoError(t, err)
			require.Equal(t, oldBytes, data)
			require.NoError(t, oldStream.Close())
		})
	}
}

func copyGenerationFixture(t *testing.T, generation, destination string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "archive", "testdata", "solid8-"+generation+".7z"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(destination, data, 0o600))
}

func TestBookAnalyzerMissingEntryReturnsLease(t *testing.T) {
	for _, stream := range []bool{false, true} {
		book := createArchiveBookFixture(t, ".cbz", map[string][]byte{"000.jpg": []byte("OLD")})
		pool := archiveinfra.NewArchiverPool(time.Hour)
		a := NewBookAnalyzerWithPool(pool)
		pages := []model.MediaPage{{FileName: "missing.jpg"}}
		var err error
		if stream {
			_, _, err = a.GetPageStream(context.Background(), book, 0, pages)
		} else {
			_, _, err = a.GetPageContent(context.Background(), book, 0, pages)
		}
		require.ErrorIs(t, err, os.ErrNotExist)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		require.NoError(t, pool.Stop(ctx))
		cancel()
	}
}

func TestManagedStreamCloseFailureStillReturnsExactLease(t *testing.T) {
	book := createArchiveBookFixture(t, ".cbz", map[string][]byte{"000.jpg": []byte("OLD")})
	pool := archiveinfra.NewArchiverPool(time.Hour)
	a := NewBookAnalyzerWithPool(pool)
	_, returnArchiver, err := a.getArchiver(context.Background(), book)
	require.NoError(t, err)
	streamErr, returnErr := errors.New("entry close failure"), errors.New("return failure")
	closeCalls, returnCalls := 0, 0
	stream := &managedStream{
		ReadCloser: closeSpy{closeFn: func() error { closeCalls++; return streamErr }},
		onClose: func() error {
			returnCalls++
			return errors.Join(returnArchiver(), returnErr)
		},
	}
	require.NoError(t, pool.Close())
	err = stream.Close()
	require.ErrorIs(t, err, streamErr)
	require.ErrorIs(t, err, returnErr)
	require.ErrorIs(t, stream.Close(), streamErr)
	require.Equal(t, 1, closeCalls)
	require.Equal(t, 1, returnCalls)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, pool.Stop(ctx), "entry Close failure cannot strand a borrowed generation")
}
