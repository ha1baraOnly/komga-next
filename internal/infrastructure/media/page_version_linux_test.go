package media

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	archiveinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
	"github.com/stretchr/testify/require"
)

func TestBookAnalyzerPageVersionTracksEntryMapping(t *testing.T) {
	book := createArchiveBookFixture(t, ".cbz", map[string][]byte{
		"one.jpg": []byte("same bytes"), "two.jpg": []byte("same bytes"),
	})
	pool := archiveinfra.NewArchiverPool(time.Hour)
	defer pool.Close()
	analyzer := NewBookAnalyzerWithPool(pool)
	var versions []string
	for _, name := range []string{"one.jpg", "one.jpg", "two.jpg"} {
		stream, _, err := analyzer.GetPageStream(context.Background(), book, 0, []model.MediaPage{{FileName: name, FileSize: 1}})
		require.NoError(t, err)
		versions = append(versions, stream.(interface{ ContentVersion() string }).ContentVersion())
		require.EqualValues(t, len("same bytes"), stream.(interface{ ContentSize() int64 }).ContentSize())
		require.NoError(t, stream.Close())
	}
	require.NotEmpty(t, versions[0])
	require.Equal(t, versions[0], versions[1])
	require.NotEqual(t, versions[0], versions[2], "reordering pages must not reuse the old page validator")

	unpooled, _, err := NewBookAnalyzer().GetPageStream(context.Background(), book, 0, []model.MediaPage{{FileName: "one.jpg"}})
	require.NoError(t, err)
	defer unpooled.Close()
	require.Empty(t, unpooled.(interface{ ContentVersion() string }).ContentVersion(), "unversioned readers must not guess an identity")
}
