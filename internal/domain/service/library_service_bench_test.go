package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// BenchmarkOldApproach benchmarks the old approach (individual os.Stat calls)
func BenchmarkOldApproach(b *testing.B) {
	// Create test directory structure
	tempDir := b.TempDir()

	// Create 100 directories with 100 files each (10,000 files total)
	var filePaths []string
	for i := 0; i < 100; i++ {
		dir := filepath.Join(tempDir, "dir"+string(rune('0'+i%10)), "subdir"+string(rune('0'+i/10)))
		if err := os.MkdirAll(dir, 0755); err != nil {
			b.Fatalf("Failed to create directory: %v", err)
		}

		for j := 0; j < 100; j++ {
			file := filepath.Join(dir, "book"+string(rune('0'+j%10))+string(rune('0'+j/10))+".cbz")
			if err := os.WriteFile(file, []byte("test"), 0644); err != nil {
				b.Fatalf("Failed to create file: %v", err)
			}
			filePaths = append(filePaths, file)
		}
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		// Simulate old approach: check each file individually
		for _, path := range filePaths {
			_, err := os.Stat(path)
			if err != nil && !os.IsNotExist(err) {
				b.Fatalf("Stat failed: %v", err)
			}
		}
	}
}

// BenchmarkNewApproach benchmarks the new approach (WalkDir)
func BenchmarkNewApproach(b *testing.B) {
	// Create same test directory structure
	tempDir := b.TempDir()

	// Create 100 directories with 100 files each (10,000 files total)
	for i := 0; i < 100; i++ {
		dir := filepath.Join(tempDir, "dir"+string(rune('0'+i%10)), "subdir"+string(rune('0'+i/10)))
		if err := os.MkdirAll(dir, 0755); err != nil {
			b.Fatalf("Failed to create directory: %v", err)
		}

		for j := 0; j < 100; j++ {
			file := filepath.Join(dir, "book"+string(rune('0'+j%10))+string(rune('0'+j/10))+".cbz")
			if err := os.WriteFile(file, []byte("test"), 0644); err != nil {
				b.Fatalf("Failed to create file: %v", err)
			}
		}
	}

	service := &LibraryServiceImpl{}
	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		// Simulate new approach: WalkDir
		existingFiles, err := service.scanLibraryFiles(ctx, tempDir)
		if err != nil {
			b.Fatalf("scanLibraryFiles failed: %v", err)
		}
		if len(existingFiles) != 10000 {
			b.Fatalf("Expected 10000 files, got %d", len(existingFiles))
		}
	}
}

// BenchmarkOldApproachLarge benchmarks old approach with larger dataset
func BenchmarkOldApproachLarge(b *testing.B) {
	// Create test directory structure
	tempDir := b.TempDir()

	// Create 1000 directories with 100 files each (100,000 files total)
	// This is too slow for regular benchmarks, so we skip it by default
	if testing.Short() {
		b.Skip("Skipping large benchmark in short mode")
	}

	var filePaths []string
	for i := 0; i < 1000; i++ {
		dir := filepath.Join(tempDir, "dir"+string(rune('0'+i%10)), "subdir"+string(rune('0'+(i/10)%10)), "subsubdir"+string(rune('0'+i/100)))
		if err := os.MkdirAll(dir, 0755); err != nil {
			b.Fatalf("Failed to create directory: %v", err)
		}

		for j := 0; j < 100; j++ {
			file := filepath.Join(dir, "book"+string(rune('0'+j%10))+string(rune('0'+j/10))+".cbz")
			if err := os.WriteFile(file, []byte("test"), 0644); err != nil {
				b.Fatalf("Failed to create file: %v", err)
			}
			filePaths = append(filePaths, file)
		}
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		// Simulate old approach: check each file individually
		for _, path := range filePaths {
			_, err := os.Stat(path)
			if err != nil && !os.IsNotExist(err) {
				b.Fatalf("Stat failed: %v", err)
			}
		}
	}
}

// BenchmarkNewApproachLarge benchmarks new approach with larger dataset
func BenchmarkNewApproachLarge(b *testing.B) {
	// Create same test directory structure
	tempDir := b.TempDir()

	// Create 1000 directories with 100 files each (100,000 files total)
	if testing.Short() {
		b.Skip("Skipping large benchmark in short mode")
	}

	for i := 0; i < 1000; i++ {
		dir := filepath.Join(tempDir, "dir"+string(rune('0'+i%10)), "subdir"+string(rune('0'+(i/10)%10)), "subsubdir"+string(rune('0'+i/100)))
		if err := os.MkdirAll(dir, 0755); err != nil {
			b.Fatalf("Failed to create directory: %v", err)
		}

		for j := 0; j < 100; j++ {
			file := filepath.Join(dir, "book"+string(rune('0'+j%10))+string(rune('0'+j/10))+".cbz")
			if err := os.WriteFile(file, []byte("test"), 0644); err != nil {
				b.Fatalf("Failed to create file: %v", err)
			}
		}
	}

	service := &LibraryServiceImpl{}
	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		// Simulate new approach: WalkDir
		existingFiles, err := service.scanLibraryFiles(ctx, tempDir)
		if err != nil {
			b.Fatalf("scanLibraryFiles failed: %v", err)
		}
		if len(existingFiles) != 100000 {
			b.Fatalf("Expected 100000 files, got %d", len(existingFiles))
		}
	}
}

// BenchmarkMemoryUsage benchmarks memory usage of the new approach
func BenchmarkMemoryUsage(b *testing.B) {
	// Create test directory structure
	tempDir := b.TempDir()

	// Create 100 directories with 100 files each (10,000 files total)
	for i := 0; i < 100; i++ {
		dir := filepath.Join(tempDir, "dir"+string(rune('0'+i%10)), "subdir"+string(rune('0'+i/10)))
		if err := os.MkdirAll(dir, 0755); err != nil {
			b.Fatalf("Failed to create directory: %v", err)
		}

		for j := 0; j < 100; j++ {
			file := filepath.Join(dir, "book"+string(rune('0'+j%10))+string(rune('0'+j/10))+".cbz")
			if err := os.WriteFile(file, []byte("test"), 0644); err != nil {
				b.Fatalf("Failed to create file: %v", err)
			}
		}
	}

	service := &LibraryServiceImpl{}
	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		existingFiles, err := service.scanLibraryFiles(ctx, tempDir)
		if err != nil {
			b.Fatalf("scanLibraryFiles failed: %v", err)
		}

		// Force the map to be used to prevent optimization
		if len(existingFiles) == 0 {
			b.Fatal("No files found")
		}
	}
}
