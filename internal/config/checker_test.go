package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNewConfigurationChecker(t *testing.T) {
	checker := NewConfigurationChecker()
	if checker == nil {
		t.Fatal("NewConfigurationChecker() should return non-nil checker")
	}
}

func TestConfigurationChecker_CheckDatabase(t *testing.T) {
	checker := &ConfigurationChecker{}

	t.Run("missing DB_HOST returns warning", func(t *testing.T) {
		t.Setenv("DB_HOST", "")
		result := checker.checkDatabase()
		if result.Status != "warning" {
			t.Fatalf("status = %q, want warning", result.Status)
		}
		if result.Name != "database" {
			t.Fatalf("name = %q, want database", result.Name)
		}
	})

	t.Run("configured DB_HOST returns ok", func(t *testing.T) {
		t.Setenv("DB_HOST", "localhost")
		result := checker.checkDatabase()
		if result.Status != "ok" {
			t.Fatalf("status = %q, want ok", result.Status)
		}
	})
}

func TestConfigurationChecker_CheckDataDirectory(t *testing.T) {
	checker := &ConfigurationChecker{}

	t.Run("missing directory returns warning", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "not-exists")
		t.Setenv("DATA_DIR", missing)

		result := checker.checkDataDirectory()
		if result.Status != "warning" {
			t.Fatalf("status = %q, want warning", result.Status)
		}
	})

	t.Run("existing directory returns ok", func(t *testing.T) {
		existing := t.TempDir()
		t.Setenv("DATA_DIR", existing)

		result := checker.checkDataDirectory()
		if result.Status != "ok" {
			t.Fatalf("status = %q, want ok", result.Status)
		}
	})
}

func TestConfigurationChecker_CheckTempDirectory(t *testing.T) {
	checker := &ConfigurationChecker{}

	t.Run("writable temp directory returns ok", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("TMPDIR", tmp)

		result := checker.checkTempDirectory()
		if result.Status != "ok" {
			t.Fatalf("status = %q, want ok", result.Status)
		}
	})

	t.Run("read-only temp directory returns error", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("permission mode checks differ on windows")
		}

		readOnly := t.TempDir()
		if err := os.Chmod(readOnly, 0o500); err != nil {
			t.Fatalf("chmod read-only temp dir failed: %v", err)
		}
		t.Cleanup(func() {
			_ = os.Chmod(readOnly, 0o700)
		})
		t.Setenv("TMPDIR", readOnly)

		result := checker.checkTempDirectory()
		if result.Status != "error" {
			t.Fatalf("status = %q, want error", result.Status)
		}
	})
}

func TestConfigurationChecker_CheckAllAndLogResults(t *testing.T) {
	checker := NewConfigurationChecker()

	t.Setenv("DB_HOST", "localhost")
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("DATA_DIR", t.TempDir())

	results := checker.CheckAll()
	if len(results) != 3 {
		t.Fatalf("CheckAll() returned %d results, want 3", len(results))
	}

	nameSet := map[string]bool{}
	for _, r := range results {
		nameSet[r.Name] = true
	}
	if !nameSet["database"] || !nameSet["temp_directory"] || !nameSet["data_directory"] {
		t.Fatalf("unexpected check names: %#v", results)
	}

	// smoke test: should not panic
	checker.LogResults()
}
