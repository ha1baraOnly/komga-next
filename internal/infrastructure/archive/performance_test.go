package archive

import (
	"context"
	"io"
	"testing"
	"time"
)

// BenchmarkWithoutPool 不使用句柄池的性能基准
func BenchmarkWithoutPool(b *testing.B) {
	testFile := createPoolTestZip(b)

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		archiver, err := NewArchiver(testFile)
		if err != nil {
			b.Fatal(err)
		}
		pages, _ := archiver.ListImages(ctx)
		if len(pages) > 0 {
			_, _ = archiver.GetEntryContent(ctx, pages[0].FileName)
		}
		archiver.Close()
	}
}

// BenchmarkWithPool 使用句柄池的性能基准
func BenchmarkWithPool(b *testing.B) {
	testFile := createPoolTestZip(b)

	pool := NewArchiverPool(30 * time.Second)
	defer pool.Close()

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		archiver, returnArchiver, err := pool.Get(ctx, testFile)
		if err != nil {
			b.Fatal(err)
		}
		pages, _ := archiver.ListImages(ctx)
		if len(pages) > 0 {
			_, _ = archiver.GetEntryContent(ctx, pages[0].FileName)
		}
		if err = returnArchiver(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkReadAll 使用io.ReadAll的内存占用
func BenchmarkReadAll(b *testing.B) {
	testFile := createPoolTestZip(b)

	ctx := context.Background()
	archiver, _ := NewArchiver(testFile)
	defer archiver.Close()

	pages, _ := archiver.ListImages(ctx)
	if len(pages) == 0 {
		b.Skip("No pages found")
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = archiver.GetEntryContent(ctx, pages[0].FileName)
	}
}

// BenchmarkStream 使用流式传输的内存占用
func BenchmarkStream(b *testing.B) {
	testFile := createPoolTestZip(b)

	ctx := context.Background()
	archiver, _ := NewArchiver(testFile)
	defer archiver.Close()

	pages, _ := archiver.ListImages(ctx)
	if len(pages) == 0 {
		b.Skip("No pages found")
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stream, _ := archiver.GetEntryStream(ctx, pages[0].FileName)
		if stream != nil {
			// 模拟读取但不分配大内存
			buf := make([]byte, 32*1024)
			for {
				_, err := stream.Read(buf)
				if err == io.EOF {
					break
				}
				if err != nil {
					break
				}
			}
			stream.Close()
		}
	}
}
