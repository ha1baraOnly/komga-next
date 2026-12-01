package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestScanLibraryFiles tests the scanLibraryFiles function
func TestScanLibraryFiles(t *testing.T) {
	// Create a temporary directory structure for testing
	tempDir := t.TempDir()

	// Create test files and directories
	testFiles := []string{
		"book1.cbz",
		"book2.cbr",
		"subdir/book3.cbz",
		"subdir/nested/book4.cbr",
	}

	for _, file := range testFiles {
		fullPath := filepath.Join(tempDir, file)
		dir := filepath.Dir(fullPath)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("Failed to create directory %s: %v", dir, err)
		}
		if err := os.WriteFile(fullPath, []byte("test"), 0644); err != nil {
			t.Fatalf("Failed to create file %s: %v", fullPath, err)
		}
	}

	// Create service instance
	service := &LibraryServiceImpl{}

	// Test scanning
	ctx := context.Background()
	existingFiles, err := service.scanLibraryFiles(ctx, tempDir)
	if err != nil {
		t.Fatalf("scanLibraryFiles failed: %v", err)
	}

	// Verify all files were found
	for _, file := range testFiles {
		fullPath := filepath.Join(tempDir, file)
		if !existingFiles[fullPath] {
			t.Errorf("Expected file %s to be found, but it wasn't", fullPath)
		}
	}

	// Verify file count
	expectedCount := len(testFiles)
	actualCount := len(existingFiles)
	if actualCount != expectedCount {
		t.Errorf("Expected %d files, but found %d", expectedCount, actualCount)
	}
}

// TestScanLibraryFilesEmptyDirectory tests scanning an empty directory
func TestScanLibraryFilesEmptyDirectory(t *testing.T) {
	tempDir := t.TempDir()

	service := &LibraryServiceImpl{}
	ctx := context.Background()

	existingFiles, err := service.scanLibraryFiles(ctx, tempDir)
	if err != nil {
		t.Fatalf("scanLibraryFiles failed: %v", err)
	}

	if len(existingFiles) != 0 {
		t.Errorf("Expected 0 files in empty directory, but found %d", len(existingFiles))
	}
}

// TestScanLibraryFilesNonExistentDirectory tests scanning a non-existent directory
func TestScanLibraryFilesNonExistentDirectory(t *testing.T) {
	service := &LibraryServiceImpl{}
	ctx := context.Background()

	nonExistentDir := "/path/that/does/not/exist"
	_, err := service.scanLibraryFiles(ctx, nonExistentDir)
	if err == nil {
		t.Fatalf("Expected error for non-existent directory")
	}
}

// TestScanLibraryFilesContextCancellation tests context cancellation
func TestScanLibraryFilesContextCancellation(t *testing.T) {
	tempDir := t.TempDir()

	// Create subdirectories with files
	for i := 0; i < 10; i++ {
		subdir := filepath.Join(tempDir, "subdir"+string(rune('0'+i)))
		if err := os.MkdirAll(subdir, 0755); err != nil {
			t.Fatalf("Failed to create directory: %v", err)
		}
		for j := 0; j < 10; j++ {
			file := filepath.Join(subdir, "book"+string(rune('0'+j))+".cbz")
			if err := os.WriteFile(file, []byte("test"), 0644); err != nil {
				t.Fatalf("Failed to create file: %v", err)
			}
		}
	}

	service := &LibraryServiceImpl{}

	// Create a context that's already cancelled
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := service.scanLibraryFiles(ctx, tempDir)
	if err != context.Canceled {
		t.Errorf("Expected context.Canceled error, but got: %v", err)
	}
}
