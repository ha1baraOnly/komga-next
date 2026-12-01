package postgres

import (
	"context"
	"testing"

	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

func TestServerSettingsRepository_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableServerSettings)

	ctx := context.Background()
	repo := NewServerSettingsRepository(db.DB)

	missingValue, err := repo.GetSettingByKey(ctx, "missing")
	if err != nil {
		t.Fatalf("get missing setting failed: %v", err)
	}
	if missingValue != "" {
		t.Fatalf("expected empty value for missing setting, got %q", missingValue)
	}

	defaultValue, err := repo.GetSettingByKeyOrDefault(ctx, "missing", "fallback")
	if err != nil {
		t.Fatalf("get setting by key or default failed: %v", err)
	}
	if defaultValue != "fallback" {
		t.Fatalf("expected default value, got %q", defaultValue)
	}

	defaultBool, err := repo.GetBoolSetting(ctx, "missing-bool", true)
	if err != nil {
		t.Fatalf("get bool setting default failed: %v", err)
	}
	if !defaultBool {
		t.Fatal("expected default bool=true for missing key")
	}

	defaultInt, err := repo.GetIntSetting(ctx, "missing-int", 42)
	if err != nil {
		t.Fatalf("get int setting default failed: %v", err)
	}
	if defaultInt != 42 {
		t.Fatalf("expected default int=42, got %d", defaultInt)
	}

	if err := repo.SaveSetting(ctx, "site_name", "Komga Next"); err != nil {
		t.Fatalf("save string setting failed: %v", err)
	}
	if err := repo.SaveBoolSetting(ctx, "feature_enabled", true); err != nil {
		t.Fatalf("save bool setting failed: %v", err)
	}
	if err := repo.SaveIntSetting(ctx, "max_items", 20); err != nil {
		t.Fatalf("save int setting failed: %v", err)
	}
	if err := repo.SaveSetting(ctx, "invalid_number", "not-a-number"); err != nil {
		t.Fatalf("save invalid number setting failed: %v", err)
	}

	siteName, err := repo.GetSettingByKey(ctx, "site_name")
	if err != nil {
		t.Fatalf("get saved string setting failed: %v", err)
	}
	if siteName != "Komga Next" {
		t.Fatalf("unexpected site_name: %q", siteName)
	}

	enabled, err := repo.GetBoolSetting(ctx, "feature_enabled", false)
	if err != nil {
		t.Fatalf("get saved bool setting failed: %v", err)
	}
	if !enabled {
		t.Fatal("expected feature_enabled=true")
	}

	maxItems, err := repo.GetIntSetting(ctx, "max_items", 0)
	if err != nil {
		t.Fatalf("get saved int setting failed: %v", err)
	}
	if maxItems != 20 {
		t.Fatalf("unexpected max_items: %d", maxItems)
	}

	invalidParsed, err := repo.GetIntSetting(ctx, "invalid_number", 99)
	if err != nil {
		t.Fatalf("get invalid int setting failed: %v", err)
	}
	if invalidParsed != 99 {
		t.Fatalf("expected fallback int for invalid number, got %d", invalidParsed)
	}

	if err := repo.SaveSetting(ctx, "site_name", "Komga Next Updated"); err != nil {
		t.Fatalf("update existing setting failed: %v", err)
	}
	updatedSiteName, err := repo.GetSettingByKey(ctx, "site_name")
	if err != nil {
		t.Fatalf("get updated setting failed: %v", err)
	}
	if updatedSiteName != "Komga Next Updated" {
		t.Fatalf("unexpected updated site_name: %q", updatedSiteName)
	}

	allSettings, err := repo.GetAll(ctx)
	if err != nil {
		t.Fatalf("get all settings failed: %v", err)
	}
	if len(allSettings) != 4 {
		t.Fatalf("unexpected settings size: got %d, want 4", len(allSettings))
	}

	if err := repo.SaveSettings(ctx, map[string]string{"task.pool.size": "4", "server.port": "9090"}); err != nil {
		t.Fatalf("save settings transaction failed: %v", err)
	}
	taskPoolSize, err := repo.GetSettingByKey(ctx, "task.pool.size")
	if err != nil || taskPoolSize != "4" {
		t.Fatalf("unexpected task pool setting: value=%q err=%v", taskPoolSize, err)
	}
	serverPort, err := repo.GetSettingByKey(ctx, "server.port")
	if err != nil || serverPort != "9090" {
		t.Fatalf("unexpected server port setting: value=%q err=%v", serverPort, err)
	}

	if err := repo.DeleteSetting(ctx, "invalid_number"); err != nil {
		t.Fatalf("delete single setting failed: %v", err)
	}
	afterDelete, err := repo.GetSettingByKey(ctx, "invalid_number")
	if err != nil {
		t.Fatalf("get deleted setting failed: %v", err)
	}
	if afterDelete != "" {
		t.Fatalf("expected empty value after delete, got %q", afterDelete)
	}

	if err := repo.DeleteAll(ctx); err != nil {
		t.Fatalf("delete all settings failed: %v", err)
	}
	remaining, err := repo.GetAll(ctx)
	if err != nil {
		t.Fatalf("get all settings after delete all failed: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected empty settings map after delete all, got %+v", remaining)
	}
}
