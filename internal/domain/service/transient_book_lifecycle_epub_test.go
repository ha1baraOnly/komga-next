package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/cache"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransientBookLifecycleInjectedEpubThreshold(t *testing.T) {
	for _, tc := range []struct {
		name      string
		threshold int
		text      string
		pages     int
	}{
		{"custom threshold", 16, strings.Repeat("A", 16), 1},
		{"zero accepts whitespace", 0, " \t\n", 1},
		{"zero rejects text", 0, "!", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			book, picture := transientEpubFixture(t, tc.text)
			repo := cache.NewTransientBookCache()
			t.Cleanup(func() { require.NoError(t, repo.Stop(context.Background())) })
			admitted, release, err := repo.AdmitBatch(t.Context(), []*model.TransientBook{{Name: "comic", URL: book}})
			require.NoError(t, err)
			release()
			require.Len(t, admitted, 1)
			analyzer := media.NewBookAnalyzer(media.WithEpubDivinaLetterCountThreshold(tc.threshold))
			lifecycle := NewTransientBookLifecycle(repo, nil, WithTransientBookAnalyzer(analyzer))
			lease, err := lifecycle.AnalyzeAndPersist(t.Context(), admitted[0].ID)
			require.NoError(t, err)
			actual := lease.Book()
			lease.Release()
			assert.Len(t, actual.Pages, tc.pages)
			content, mime, _, err := lifecycle.GetBookPage(t.Context(), admitted[0].ID, 1)
			if tc.pages == 0 {
				require.ErrorIs(t, err, ErrTransientPageNotFound)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "image/png", mime)
			assert.Equal(t, picture, content)
		})
	}
}

func TestTransientBookLifecycleConcurrentEpubAnalysisWithSharedAnalyzer(t *testing.T) {
	book, _ := transientEpubFixture(t, "")
	repo := cache.NewTransientBookCache()
	t.Cleanup(func() { require.NoError(t, repo.Stop(context.Background())) })
	admitted, release, err := repo.AdmitBatch(t.Context(), []*model.TransientBook{{Name: "comic", URL: book}})
	require.NoError(t, err)
	release()
	lifecycle := NewTransientBookLifecycle(repo, nil, WithTransientBookAnalyzer(media.NewBookAnalyzer(media.WithEpubDivinaLetterCountThreshold(0))))
	var workers sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		workers.Go(func() {
			lease, err := lifecycle.AnalyzeAndPersist(t.Context(), admitted[0].ID)
			if err == nil {
				book := lease.Book()
				lease.Release()
				if len(book.Pages) != 1 {
					err = fmt.Errorf("expected one comic page, got %d", len(book.Pages))
				}
			}
			results <- err
		})
	}
	workers.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err)
	}
}

func transientEpubFixture(t *testing.T, text string) (string, []byte) {
	t.Helper()
	picture, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aMcQAAAAASUVORK5CYII=")
	require.NoError(t, err)
	entries := map[string][]byte{
		"META-INF/container.xml": []byte(`<container><rootfiles><rootfile full-path="OPS/content.opf"/></rootfiles></container>`),
		"OPS/content.opf":        []byte(`<package><manifest><item id="p" href="Text/page.xhtml" media-type="application/xhtml+xml"/><item id="a" href="Images/a.png" media-type="image/png"/></manifest><spine><itemref idref="p"/></spine></package>`),
		"OPS/Text/page.xhtml":    []byte(`<html><body>` + text + `<img src="../Images/a.png"/></body></html>`),
		"OPS/Images/a.png":       picture,
	}
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for name, data := range entries {
		stream, err := writer.Create(name)
		require.NoError(t, err)
		_, err = stream.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	book := filepath.Join(t.TempDir(), "transient.epub")
	require.NoError(t, os.WriteFile(book, output.Bytes(), 0o600))
	return book, picture
}
