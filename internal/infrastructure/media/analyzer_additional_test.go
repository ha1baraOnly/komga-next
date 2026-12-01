package media

import (
	"archive/zip"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	archiveinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// minimal 7z containing hello.txt => world\n
const analyzerTest7zHex = "377abcaf271c0004935437a10a000000000000005a0000000000000075a79b65010005776f726c640a000104060001090a00070b010001212101000c0600080a01a86138dd00000501190c000000000000000000000000111500680065006c006c006f002e007400780074000000140a01000074ac32c07cdc01150601002080a4810000"

func TestBookAnalyzer_AnalyzeAndReadZip(t *testing.T) {
	bookPath := createArchiveBookFixture(t, ".cbz", map[string][]byte{
		"page-1.jpg": []byte("p1"),
		"page-2.jpg": []byte("p2"),
		"note.txt":   []byte("n"),
	})

	a := NewBookAnalyzer()
	result, err := a.Analyze(context.Background(), bookPath)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, model.MediaStatusReady, result.Status)
	assert.Equal(t, string(model.MediaTypeCBZ), result.MediaType)
	require.Len(t, result.Pages, 2)
	assert.Equal(t, 2, result.PageCount)
	assert.True(t, result.EpubDivina)

	content, mediaType, err := a.GetPageContent(context.Background(), bookPath, 0, result.Pages)
	require.NoError(t, err)
	assert.Equal(t, "image/jpeg", mediaType)
	assert.Equal(t, []byte("p1"), content)

	stream, streamType, err := a.GetPageStream(context.Background(), bookPath, 1, result.Pages)
	require.NoError(t, err)
	assert.Equal(t, "image/jpeg", streamType)
	streamData, err := io.ReadAll(stream)
	require.NoError(t, err)
	assert.Equal(t, []byte("p2"), streamData)
	require.NoError(t, stream.Close())

	fileData, fileMediaType, err := a.GetFileContent(bookPath, "page-1.jpg")
	require.NoError(t, err)
	assert.Equal(t, []byte("p1"), fileData)
	assert.Equal(t, string(model.MediaTypeJPEG), fileMediaType)

	_, _, err = a.GetPageContent(context.Background(), bookPath, -1, result.Pages)
	require.Error(t, err)
	assert.True(t, errors.Is(err, os.ErrNotExist))

	_, _, err = a.GetPageStream(context.Background(), bookPath, 99, result.Pages)
	require.Error(t, err)
	assert.True(t, errors.Is(err, os.ErrNotExist))
}

func TestBookAnalyzer_PageAccessHonorsCanceledContextBeforeOpeningArchive(t *testing.T) {
	a := NewBookAnalyzer()
	bookPath := filepath.Join(t.TempDir(), "missing.cbz")
	pages := []model.MediaPage{{FileName: "001.jpg", MediaType: "image/jpeg"}}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := a.GetPageContent(ctx, bookPath, 0, pages)
	require.ErrorIs(t, err, context.Canceled)

	_, _, err = a.GetPageStream(ctx, bookPath, 0, pages)
	require.ErrorIs(t, err, context.Canceled)
}

func TestBookAnalyzer_AnalyzeErrorAndOtherFormats(t *testing.T) {
	a := NewBookAnalyzer()

	missingPath := filepath.Join(t.TempDir(), "missing.cbz")
	result, err := a.Analyze(context.Background(), missingPath)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, model.MediaStatusError, result.Status)
	assert.Equal(t, model.ErrCodeFileNotFound, result.Comment)

	unsupportedPath := filepath.Join(t.TempDir(), "book.txt")
	require.NoError(t, os.WriteFile(unsupportedPath, []byte("x"), 0o644))
	result, err = a.Analyze(context.Background(), unsupportedPath)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, model.MediaStatusUnsupported, result.Status)

	rarPath := filepath.Join(t.TempDir(), "broken.cbr")
	require.NoError(t, os.WriteFile(rarPath, []byte("not-rar"), 0o644))
	result, err = a.Analyze(context.Background(), rarPath)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, model.MediaStatusError, result.Status)
	assert.Contains(t, result.Comment, "Failed to list images")

	sevenZipPath := createAnalyzerTest7z(t)
	result, err = a.Analyze(context.Background(), sevenZipPath)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, model.MediaStatusError, result.Status)
	assert.Contains(t, result.Comment, "No images found")

	rarFixturePath := resolveArchiveFixturePath(t, "rar4.rar")
	result, err = a.Analyze(context.Background(), rarFixturePath)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, model.MediaStatusReady, result.Status)
	assert.Greater(t, result.PageCount, 0)

	sevenZipFixturePath := resolveArchiveFixturePath(t, "7zip.7z")
	result, err = a.Analyze(context.Background(), sevenZipFixturePath)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, model.MediaStatusReady, result.Status)
	assert.Greater(t, result.PageCount, 0)

	pdfPath := resolvePDFFixturePath(t)
	result, err = a.Analyze(context.Background(), pdfPath)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, model.MediaStatusReady, result.Status)
	assert.Equal(t, string(model.MediaTypePDF), result.MediaType)
	assert.Greater(t, result.PageCount, 0)
	require.NotEmpty(t, result.Pages)
	assert.Greater(t, result.Pages[0].Width, 0)
	assert.Greater(t, result.Pages[0].Height, 0)
}

func TestBookAnalyzer_PDFContentAndImageBranches(t *testing.T) {
	a := NewBookAnalyzer()
	pdfPath := resolvePDFFixturePath(t)
	result, err := a.Analyze(context.Background(), pdfPath)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotEmpty(t, result.Pages)

	pdfBytes, mediaType, err := a.GetPageContent(context.Background(), pdfPath, 0, result.Pages)
	require.NoError(t, err)
	assert.Equal(t, "application/pdf", mediaType)
	require.True(t, len(pdfBytes) > 5)
	assert.Equal(t, "%PDF-", string(pdfBytes[:5]))

	_, _, err = a.GetPageStream(context.Background(), pdfPath, 0, result.Pages)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not support streaming")

	_, _, err = a.GetPDFPageImageContent(context.Background(), pdfPath, -1, "jpeg")
	require.Error(t, err)
	assert.True(t, errors.Is(err, os.ErrNotExist))

	_, _, err = a.GetPDFPageImageContent(context.Background(), pdfPath, 0, "webp")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to render PDF page")
}

func TestBookAnalyzer_ReadRarAndSevenZipPageContent(t *testing.T) {
	a := NewBookAnalyzer()
	ctx := context.Background()

	for _, path := range []string{
		resolveArchiveFixturePath(t, "rar4.rar"),
		resolveArchiveFixturePath(t, "7zip.7z"),
	} {
		result, err := a.Analyze(ctx, path)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.NotEmpty(t, result.Pages)

		content, mediaType, err := a.GetPageContent(context.Background(), path, 0, result.Pages)
		require.NoError(t, err)
		assert.NotEmpty(t, content)
		assert.NotEmpty(t, mediaType)

		stream, streamMediaType, err := a.GetPageStream(context.Background(), path, 0, result.Pages)
		require.NoError(t, err)
		assert.Equal(t, mediaType, streamMediaType)
		streamData, err := io.ReadAll(stream)
		require.NoError(t, err)
		assert.NotEmpty(t, streamData)
		require.NoError(t, stream.Close())
	}
}

func TestBookAnalyzer_EpubHelperFunctions(t *testing.T) {
	epubPath := createEpubWithNCXFixture(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"OPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <manifest>
    <item id="img" href="images/p1.png" media-type="image/png"/>
  </manifest>
  <spine/>
</package>`,
		"OPS/images/p1.png": "png-bytes",
	})

	entries := openZipEntries(t, epubPath)
	files, pageFiles, err := buildEpubFallbackFiles(context.Background(), entries)
	require.NoError(t, err)
	require.NotEmpty(t, files)
	assert.Empty(t, pageFiles)
	result, err := NewBookAnalyzer().Analyze(context.Background(), epubPath)
	require.NoError(t, err)
	require.Len(t, result.Pages, 1)
	assert.True(t, result.EpubDivina)

	assert.True(t, isImageLikeMediaType("image/jpeg", "cover.jpg"))
	assert.True(t, isImageLikeMediaType("", "cover.png"))
	assert.False(t, isImageLikeMediaType("application/json", "cover.json"))
	assert.True(t, isHTMLLikeMediaType("application/xhtml+xml", "x.xhtml"))
	assert.True(t, isHTMLLikeMediaType("", "x.html"))
	assert.False(t, isHTMLLikeMediaType("application/json", "x.json"))

	assert.Equal(t, int64(9), lookupEntrySize(entries, "OPS/images/p1.png"))
	assert.Equal(t, int64(9), lookupEntrySize(entries, "OPS/images%2Fp1.png"))
	assert.Greater(t, lookupEntryCompressedSize(entries, "OPS/images/p1.png"), int64(0))
	assert.Greater(t, lookupEntryCompressedSize(entries, "OPS/images%2Fp1.png"), int64(0))
	assert.Equal(t, "", normalizeArchivePath("   "))

	assert.True(t, isEpubPageFile(model.MediaFile{SubType: model.MediaFileSubTypeEpubPage}))
	assert.False(t, isEpubPageFile(model.MediaFile{SubType: model.MediaFileSubTypeEpubAsset}))
	assert.True(t, isEpubPageFile(model.MediaFile{MediaType: "text/html", FileName: "x.html"}))

	assert.Equal(t, 1, computeEpubPageCount([]model.MediaFile{{FileName: "missing.xhtml", SubType: model.MediaFileSubTypeEpubPage}}, nil))
}

func TestBookAnalyzer_GetArchiverWithPoolAndManagedStream(t *testing.T) {
	bookPath := createArchiveBookFixture(t, ".cbz", map[string][]byte{"page-1.jpg": []byte("p1")})
	pool := archiveinfra.NewArchiverPool(time.Second)
	defer pool.Close()

	a := NewBookAnalyzerWithPool(pool)
	require.NotNil(t, a)

	archiver, returnArchiver, err := a.getArchiver(context.Background(), bookPath)
	require.NoError(t, err)
	require.NotNil(t, archiver)
	require.NotNil(t, returnArchiver)
	require.NoError(t, returnArchiver())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = a.getArchiver(ctx, bookPath)
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.Canceled))

	closeCalls := 0
	onCloseCalls := 0
	ms := &managedStream{
		ReadCloser: closeSpy{closeFn: func() error {
			closeCalls++
			return errors.New("stream close failed")
		}},
		onClose: func() error {
			onCloseCalls++
			return errors.New("archiver close failed")
		},
	}

	err = ms.Close()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "stream close failed")
	assert.Equal(t, 1, closeCalls)
	assert.Equal(t, 1, onCloseCalls)
	assert.Error(t, ms.Close())

	ms2 := &managedStream{
		ReadCloser: closeSpy{closeFn: func() error { return nil }},
		onClose: func() error {
			return errors.New("only onClose failed")
		},
	}
	err = ms2.Close()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "only onClose failed")
}

type closeSpy struct {
	closeFn func() error
}

func (s closeSpy) Read(_ []byte) (int, error) {
	return 0, io.EOF
}

func (s closeSpy) Close() error {
	if s.closeFn != nil {
		return s.closeFn()
	}
	return nil
}

func createArchiveBookFixture(t *testing.T, ext string, files map[string][]byte) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "book"+ext)
	require.NoError(t, archiveinfra.CreateZip(path, files))
	return path
}

func openZipEntries(t *testing.T, zipPath string) map[string]*zip.File {
	t.Helper()

	reader, err := zip.OpenReader(zipPath)
	require.NoError(t, err)
	defer reader.Close()

	entries := make(map[string]*zip.File, len(reader.File))
	for _, f := range reader.File {
		entries[normalizeArchivePath(archiveinfra.DecodeName(f))] = f
	}
	return entries
}

func createAnalyzerTest7z(t *testing.T) string {
	t.Helper()

	data, err := hex.DecodeString(analyzerTest7zHex)
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "book.7z")
	require.NoError(t, os.WriteFile(path, data, 0o644))
	return path
}
