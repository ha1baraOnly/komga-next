package task

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type conversionServiceStub struct {
	*service.BookConverter
	convert func(string, string) (*service.ConversionResult, error)
}

func (s *conversionServiceStub) ConvertToZip(sourcePath, outputDir string) (*service.ConversionResult, error) {
	return s.convert(sourcePath, outputDir)
}

type conversionBookServiceStub struct {
	*bookServiceStub
	onUpdate func(context.Context, *model.Book) error
}

func (s *conversionBookServiceStub) Update(ctx context.Context, book *model.Book) error {
	if err := s.bookServiceStub.Update(ctx, book); err != nil {
		return err
	}
	return s.onUpdate(ctx, book)
}

func writeConversionSource(t *testing.T) (string, []byte) {
	t.Helper()
	// A single hello.txt containing "world\n", also used by archive/seven_zip_test.go.
	data, err := hex.DecodeString("377abcaf271c0004935437a10a000000000000005a0000000000000075a79b65010005776f726c640a000104060001090a00070b010001212101000c0600080a01a86138dd00000501190c000000000000000000000000111500680065006c006c006f002e007400780074000000140a01000074ac32c07cdc01150601002080a4810000")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "book.7z")
	require.NoError(t, os.WriteFile(path, data, 0o644))
	return path, data
}

func conversionZIPBytes(t *testing.T, withFile bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if withFile {
		entry, err := w.Create("page.jpg")
		require.NoError(t, err)
		_, err = entry.Write([]byte("page contents"))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func TestHandleConvertBook_InvalidOutputPreservesSource(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prepare func(*testing.T, string)
		wantErr error
	}{
		{name: "missing", prepare: func(*testing.T, string) {}, wantErr: os.ErrNotExist},
		{name: "directory", prepare: func(t *testing.T, path string) {
			require.NoError(t, os.Mkdir(path, 0o755))
		}},
		{name: "empty_file", prepare: func(t *testing.T, path string) {
			require.NoError(t, os.WriteFile(path, nil, 0o644))
		}},
		{name: "invalid_zip", prepare: func(t *testing.T, path string) {
			require.NoError(t, os.WriteFile(path, []byte("invalid zip"), 0o644))
		}, wantErr: zip.ErrFormat},
		{name: "truncated_zip", prepare: func(t *testing.T, path string) {
			data := conversionZIPBytes(t, true)
			require.NoError(t, os.WriteFile(path, data[:len(data)-22], 0o644))
		}, wantErr: zip.ErrFormat},
		{name: "empty_zip", prepare: func(t *testing.T, path string) {
			require.NoError(t, os.WriteFile(path, conversionZIPBytes(t, false), 0o644))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, originalBytes := writeConversionSource(t)
			output := filepath.Join(filepath.Dir(source), "book.cbz")
			tc.prepare(t, output)
			book := &model.Book{ID: "book", URL: source, FileSize: int64(len(originalBytes)), FileLastModified: time.Unix(1, 0)}
			original := *book
			bookSvc := &bookServiceStub{findByIDResp: map[string]*model.Book{book.ID: book}}
			converter := &conversionServiceStub{convert: func(path, dir string) (*service.ConversionResult, error) {
				assert.Equal(t, source, path)
				assert.Equal(t, filepath.Dir(source), dir)
				return &service.ConversionResult{SourcePath: source, OutputPath: output, Success: true}, nil
			}}
			h := &Handler{bookService: bookSvc, bookConverter: converter}
			err := h.handleConvertBook(context.Background(), &model.Task{Data: model.JsonMap{"bookId": book.ID}})
			assert.Error(t, err)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
			}
			assert.Empty(t, bookSvc.updatedBooks)
			assert.Equal(t, original, *book)
			retained, readErr := os.ReadFile(source)
			assert.NoError(t, readErr)
			assert.Equal(t, originalBytes, retained)
		})
	}
}

func TestHandleConvertBook_UnsuccessfulResultPreservesSource(t *testing.T) {
	source, originalBytes := writeConversionSource(t)
	book := &model.Book{ID: "book", URL: source}
	bookSvc := &bookServiceStub{findByIDResp: map[string]*model.Book{book.ID: book}}
	conversionErr := errors.New("conversion did not finish")
	converter := &conversionServiceStub{convert: func(string, string) (*service.ConversionResult, error) {
		return &service.ConversionResult{SourcePath: source, Error: conversionErr}, nil
	}}
	h := &Handler{bookService: bookSvc, bookConverter: converter}
	err := h.handleConvertBook(context.Background(), &model.Task{Data: model.JsonMap{"bookId": book.ID}})
	assert.ErrorIs(t, err, conversionErr)
	assert.Empty(t, bookSvc.updatedBooks)
	retained, readErr := os.ReadFile(source)
	require.NoError(t, readErr)
	assert.Equal(t, originalBytes, retained)
}

func TestHandleConvertBook_UnknownTransactionOutcomePreservesBothFiles(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "commit", err: &database.CommitError{Err: model.ErrBookNotFound}},
		{name: "rollback", err: &database.RollbackError{Err: model.ErrBookNotFound, RollbackErr: errors.New("connection lost")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, originalBytes := writeConversionSource(t)
			book := &model.Book{ID: "book", URL: source, FileSize: int64(len(originalBytes)), FileLastModified: time.Unix(1, 0)}
			original := *book
			bookSvc := &bookServiceStub{findByIDResp: map[string]*model.Book{book.ID: book}, updateErr: tc.err}
			h := &Handler{bookService: bookSvc, bookConverter: service.NewBookConverter()}
			err := h.handleConvertBook(context.Background(), &model.Task{Data: model.JsonMap{"bookId": book.ID}})
			assert.ErrorIs(t, err, tc.err)
			var unknown interface{ TransactionOutcomeUnknown() bool }
			if assert.ErrorAs(t, err, &unknown) {
				assert.True(t, unknown.TransactionOutcomeUnknown())
			}
			assert.Equal(t, original, *book)
			retained, readErr := os.ReadFile(source)
			assert.NoError(t, readErr)
			assert.Equal(t, originalBytes, retained)
			require.Len(t, bookSvc.updatedBooks, 1)
			assert.NotSame(t, book, bookSvc.updatedBooks[0])
			output, readErr := os.ReadFile(bookSvc.updatedBooks[0].URL)
			require.NoError(t, readErr)
			_, zipErr := zip.NewReader(bytes.NewReader(output), int64(len(output)))
			assert.NoError(t, zipErr)
		})
	}
}

func TestHandleConvertBook_CancellationPreservesSource(t *testing.T) {
	for _, phase := range []string{"before_conversion", "after_conversion", "after_update"} {
		t.Run(phase, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			source, originalBytes := writeConversionSource(t)
			book := &model.Book{ID: "book", URL: source}
			original := *book
			bookSvc := &conversionBookServiceStub{
				bookServiceStub: &bookServiceStub{findByIDResp: map[string]*model.Book{book.ID: book}},
				onUpdate: func(context.Context, *model.Book) error {
					if phase == "after_update" {
						cancel()
					}
					return nil
				},
			}
			convertCalls := 0
			converter := &conversionServiceStub{convert: func(path, dir string) (*service.ConversionResult, error) {
				convertCalls++
				result, err := service.NewBookConverter().ConvertToZip(path, dir)
				if phase == "after_conversion" {
					cancel()
				}
				return result, err
			}}
			if phase == "before_conversion" {
				cancel()
			}
			h := &Handler{bookService: bookSvc, bookConverter: converter}
			err := h.handleConvertBook(ctx, &model.Task{Data: model.JsonMap{"bookId": book.ID}})
			assert.ErrorIs(t, err, context.Canceled)
			retained, readErr := os.ReadFile(source)
			assert.NoError(t, readErr)
			assert.Equal(t, originalBytes, retained)
			assert.Equal(t, original, *book)
			if phase == "before_conversion" {
				assert.Zero(t, convertCalls)
			} else {
				assert.FileExists(t, filepath.Join(filepath.Dir(source), "book.cbz"))
			}
			if phase == "after_update" {
				require.Len(t, bookSvc.updatedBooks, 1)
				assert.FileExists(t, bookSvc.updatedBooks[0].URL)
			} else {
				assert.Empty(t, bookSvc.updatedBooks)
			}
		})
	}
}

func TestHandleConvertBook_PersistsBeforeRemovingSource(t *testing.T) {
	source, originalBytes := writeConversionSource(t)
	book := &model.Book{ID: "book", URL: source}
	original := *book
	bookSvc := &conversionBookServiceStub{
		bookServiceStub: &bookServiceStub{findByIDResp: map[string]*model.Book{book.ID: book}},
		onUpdate: func(_ context.Context, updated *model.Book) error {
			assert.NotSame(t, book, updated)
			assert.Equal(t, original, *book)
			retained, err := os.ReadFile(source)
			require.NoError(t, err)
			assert.Equal(t, originalBytes, retained)
			info, err := os.Stat(updated.URL)
			require.NoError(t, err)
			assert.Equal(t, info.Size(), updated.FileSize)
			assert.True(t, info.ModTime().Equal(updated.FileLastModified))
			return nil
		},
	}
	h := &Handler{bookService: bookSvc, bookConverter: service.NewBookConverter()}
	require.NoError(t, h.handleConvertBook(context.Background(), &model.Task{Data: model.JsonMap{"bookId": book.ID}}))
	assert.NoFileExists(t, source)
	require.Len(t, bookSvc.updatedBooks, 1)
	assert.FileExists(t, bookSvc.updatedBooks[0].URL)
	assert.Equal(t, original, *book)
}

func TestHandleConvertBook_AlreadyCBZPreservesBytes(t *testing.T) {
	for _, ext := range []string{".cbz", ".CBZ"} {
		t.Run(ext, func(t *testing.T) {
			source := filepath.Join(t.TempDir(), "book"+ext)
			originalBytes := conversionZIPBytes(t, true)
			require.NoError(t, os.WriteFile(source, originalBytes, 0o644))
			book := &model.Book{ID: "book", URL: source}
			bookSvc := &bookServiceStub{findByIDResp: map[string]*model.Book{book.ID: book}}
			h := &Handler{bookService: bookSvc, bookConverter: service.NewBookConverter()}
			require.NoError(t, h.handleConvertBook(context.Background(), &model.Task{Data: model.JsonMap{"bookId": book.ID}}))
			assert.Empty(t, bookSvc.updatedBooks)
			retained, err := os.ReadFile(source)
			require.NoError(t, err)
			assert.Equal(t, originalBytes, retained)
		})
	}
}

func TestHandleConvertBook_CleanupFailureKeepsCommittedOutputAndSource(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires permission checks for source removal")
	}
	source, originalBytes := writeConversionSource(t)
	dir := filepath.Dir(source)
	t.Cleanup(func() { require.NoError(t, os.Chmod(dir, 0o755)) })
	book := &model.Book{ID: "book", URL: source}
	bookSvc := &conversionBookServiceStub{
		bookServiceStub: &bookServiceStub{findByIDResp: map[string]*model.Book{book.ID: book}},
		onUpdate:        func(context.Context, *model.Book) error { return os.Chmod(dir, 0o555) },
	}
	h := &Handler{bookService: bookSvc, bookConverter: service.NewBookConverter()}
	err := h.handleConvertBook(context.Background(), &model.Task{Data: model.JsonMap{"bookId": book.ID}})
	assert.ErrorIs(t, err, os.ErrPermission)
	if assert.Error(t, err) {
		assert.Contains(t, err.Error(), "manual cleanup required")
	}
	retained, readErr := os.ReadFile(source)
	assert.NoError(t, readErr)
	assert.Equal(t, originalBytes, retained)
	require.Len(t, bookSvc.updatedBooks, 1)
	updated := bookSvc.updatedBooks[0]
	assert.NotEqual(t, source, updated.URL)
	output, readErr := os.ReadFile(updated.URL)
	require.NoError(t, readErr)

	// A task retry sees the committed CBZ; cleaning the original still needs manual intervention.
	require.NoError(t, os.Chmod(dir, 0o755))
	bookSvc.findByIDResp[book.ID] = updated
	require.NoError(t, h.handleConvertBook(context.Background(), &model.Task{Data: model.JsonMap{"bookId": book.ID}}))
	assert.Len(t, bookSvc.updatedBooks, 1)
	retained, readErr = os.ReadFile(source)
	require.NoError(t, readErr)
	assert.Equal(t, originalBytes, retained)
	retainedOutput, readErr := os.ReadFile(updated.URL)
	require.NoError(t, readErr)
	assert.Equal(t, output, retainedOutput)
}

func TestHandleConvertBook_SourceAlreadyRemovedAfterCommit(t *testing.T) {
	source, _ := writeConversionSource(t)
	book := &model.Book{ID: "book", URL: source}
	bookSvc := &conversionBookServiceStub{
		bookServiceStub: &bookServiceStub{findByIDResp: map[string]*model.Book{book.ID: book}},
		onUpdate:        func(context.Context, *model.Book) error { return os.Remove(source) },
	}
	h := &Handler{bookService: bookSvc, bookConverter: service.NewBookConverter()}
	require.NoError(t, h.handleConvertBook(context.Background(), &model.Task{Data: model.JsonMap{"bookId": book.ID}}))
	require.Len(t, bookSvc.updatedBooks, 1)
	assert.FileExists(t, bookSvc.updatedBooks[0].URL)
}
