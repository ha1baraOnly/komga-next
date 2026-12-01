package sqlitepg

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecodeFileURIAndCanonicalPaths(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "posix spaces parens brackets chinese",
			raw:  "file:///data/comics/%E6%BC%AB%E7%94%BB/Series%20(2024)%20%5BVol.01%5D.cbz",
			want: "/data/comics/漫画/Series (2024) [Vol.01].cbz",
		},
		{
			name: "single slash file uri literal percent single decode",
			raw:  "file:/data/comics/100%25%20Pure/%2541%20%231%3F%2B.cbz",
			want: "/data/comics/100% Pure/%41 #1?+.cbz",
		},
		{
			name: "file localhost host stripped",
			raw:  "file://localhost/srv/manga/test.cbz",
			want: "/srv/manga/test.cbz",
		},
		{
			name: "windows drive file uri with chinese and parens",
			raw:  "file:///C:/Comics/%E6%BC%AB%E7%94%BB/book%20(1)%20100%25.cbz",
			want: "C:/Comics/漫画/book (1) 100%.cbz",
		},
		{
			name: "windows plain backslash path normalized",
			raw:  `c:\Comics\Series (1)\01.cbz`,
			want: "C:/Comics/Series (1)/01.cbz",
		},
		{
			name: "unc host file uri",
			raw:  "file://nas-01/media/Comics/01.cbz",
			want: "//nas-01/media/Comics/01.cbz",
		},
		{
			name: "plain posix root",
			raw:  "/",
			want: "/",
		},
		{
			name: "plain windows root",
			raw:  `d:\`,
			want: "D:/",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := canonicalSourcePath(tc.raw)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestParsePathMapAndLongestPrefix(t *testing.T) {
	t.Parallel()

	pm1, err := ParsePathMap("/comics=/mnt/library")
	require.NoError(t, err)
	pm2, err := ParsePathMap("file:///comics/special%20shelf=/fast/special")
	require.NoError(t, err)
	pmWin, err := ParsePathMap(`C:\Users\Reader\Comics=/data/comics`)
	require.NoError(t, err)
	pmRoot, err := ParsePathMap("D:/=/mnt/d")
	require.NoError(t, err)

	maps := []PathMap{pm1, pm2, pmWin, pmRoot}

	// Longest prefix wins
	mapped, ok := applyPathMaps("/comics/special shelf/Vol (1).cbz", maps)
	require.True(t, ok)
	require.Equal(t, "/fast/special/Vol (1).cbz", mapped)

	// Exact prefix match
	mapped, ok = applyPathMaps("/comics", maps)
	require.True(t, ok)
	require.Equal(t, "/mnt/library", mapped)

	// Segment boundary: /comics must NOT match /comics2
	mapped, ok = applyPathMaps("/comics2/book.cbz", maps)
	require.False(t, ok)
	require.Equal(t, "/comics2/book.cbz", mapped)

	// Windows drive prefix matches case-insensitively
	mapped, ok = applyPathMaps("c:/users/reader/Comics/Manga/01.cbz", maps)
	require.True(t, ok)
	require.Equal(t, "/data/comics/Manga/01.cbz", mapped)

	// Windows drive root mapping
	mapped, ok = applyPathMaps("d:/", maps)
	require.True(t, ok)
	require.Equal(t, "/mnt/d", mapped)
	mapped, ok = applyPathMaps("d:/Archive/01.cbz", maps)
	require.True(t, ok)
	require.Equal(t, "/mnt/d/Archive/01.cbz", mapped)

	// Mapping onto Windows root target keeps D:/
	toWinRoot, err := ParsePathMap("/src=E:/")
	require.NoError(t, err)
	mapped, ok = applyPathMaps("/src", []PathMap{toWinRoot})
	require.True(t, ok)
	require.Equal(t, "E:/", mapped)
	mapped, ok = applyPathMaps("/src/a.cbz", []PathMap{toWinRoot})
	require.True(t, ok)
	require.Equal(t, "E:/a.cbz", mapped)

	// Invalid path map syntax
	for _, bad := range []string{"", "noequals", "=dst", "src=", "rel=/dst", "/src=rel"} {
		_, err := ParsePathMap(bad)
		require.Error(t, err, bad)
	}
}

func TestResolveOptionalPathLikeAndUnmappedTracking(t *testing.T) {
	t.Parallel()

	pm, err := ParsePathMap("/comics=/mnt/comics")
	require.NoError(t, err)
	r := &Runner{
		cfg:           Config{PathMaps: []PathMap{pm}},
		summary:       newSummary(ModeDryRun, "m", "t", "dsn"),
		unmappedPaths: make(map[string]*unmappedPathStat),
	}

	// HTTP URL untouched and not counted as unmapped
	got, err := r.resolveOptionalPathLike("thumbnail_book.url", "https://example.com/cover.jpg")
	require.NoError(t, err)
	require.Equal(t, "https://example.com/cover.jpg", got)

	// file:// URL decoded and remapped
	got, err = r.resolveOptionalPathLike("thumbnail_book.url", "file:///comics/%E6%BC%AB%E7%94%BB/cover.jpg")
	require.NoError(t, err)
	require.Equal(t, "/mnt/comics/漫画/cover.jpg", got)

	// Unmapped absolute path kept as-is and recorded once per field
	got, err = r.resolveSourcePath("book.url", "file:///other/book%201.cbz", true)
	require.NoError(t, err)
	require.Equal(t, "/other/book 1.cbz", got)
	got, err = r.resolveSourcePath("book.url", "/other/book 2.cbz", true)
	require.NoError(t, err)
	require.Equal(t, "/other/book 2.cbz", got)

	r.flushPathMapWarnings()
	require.Len(t, r.summary.Warnings, 1)
	require.Contains(t, r.summary.Warnings[0], "2 book.url value(s)")
	require.Contains(t, r.summary.Warnings[0], "/other/book 1.cbz")
}
