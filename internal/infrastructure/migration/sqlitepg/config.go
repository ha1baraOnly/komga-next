package sqlitepg

import (
	"errors"
	"fmt"
	"strings"
)

// Mode is migration execution mode.
type Mode string

const (
	ModeDryRun Mode = "dry-run"
	ModeApply  Mode = "apply"
)

// Config controls migration runtime behavior.
type Config struct {
	Mode            Mode
	SQLiteMainPath  string
	SQLiteTasksPath string
	PostgresDSN     string
	OutDir          string
	BatchSize       int
	ResetTarget     bool
	InitSchema      bool
	PathMaps        []PathMap
}

// ParseMode parses CLI mode strings.
func ParseMode(raw string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(ModeDryRun):
		return ModeDryRun, nil
	case string(ModeApply):
		return ModeApply, nil
	default:
		return "", fmt.Errorf("invalid mode: %q", raw)
	}
}

// Validate checks required config fields.
func (c Config) Validate() error {
	if c.Mode != ModeDryRun && c.Mode != ModeApply {
		return fmt.Errorf("invalid mode: %q", c.Mode)
	}
	if c.Mode == ModeDryRun && c.InitSchema {
		return errors.New("init-schema is not allowed in dry-run mode (dry-run is strictly read-only)")
	}
	if strings.TrimSpace(c.SQLiteMainPath) == "" {
		return errors.New("sqlite main path is required")
	}
	if strings.TrimSpace(c.SQLiteTasksPath) == "" {
		return errors.New("sqlite tasks path is required")
	}
	if strings.TrimSpace(c.PostgresDSN) == "" {
		return errors.New("postgres dsn is required")
	}
	if strings.TrimSpace(c.OutDir) == "" {
		return errors.New("out dir is required")
	}
	if c.BatchSize <= 0 {
		return errors.New("batch size must be > 0")
	}
	seenSrc := make(map[string]string, len(c.PathMaps))
	for _, pm := range c.PathMaps {
		if strings.TrimSpace(pm.Src) == "" || strings.TrimSpace(pm.Dst) == "" {
			return errors.New("path map source and destination must be non-empty")
		}
		key := pm.Src
		if isWindowsStylePath(key) {
			key = strings.ToLower(key)
		}
		if prevDst, dup := seenSrc[key]; dup && prevDst != pm.Dst {
			return fmt.Errorf("conflicting --path-map rules for source prefix %q (%q vs %q)", pm.Src, prevDst, pm.Dst)
		}
		seenSrc[key] = pm.Dst
	}
	return nil
}
