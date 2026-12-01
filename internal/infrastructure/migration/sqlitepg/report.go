package sqlitepg

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// TableStats captures per-target-table migration metrics.
type TableStats struct {
	SourceTable string        `json:"sourceTable"`
	TargetTable string        `json:"targetTable"`
	Read        int64         `json:"read"`
	Written     int64         `json:"written"`
	Skipped     int64         `json:"skipped"`
	Failed      int64         `json:"failed"`
	Duration    time.Duration `json:"duration"`
}

// ArchiveStats captures archived source table metrics.
type ArchiveStats struct {
	SourceTable string `json:"sourceTable"`
	Rows        int64  `json:"rows"`
	Reason      string `json:"reason"`
	Path        string `json:"path"`
}

// FailedRecord tracks row-level migration failures.
type FailedRecord struct {
	TargetTable string         `json:"targetTable"`
	SourceTable string         `json:"sourceTable"`
	PrimaryHint string         `json:"primaryHint,omitempty"`
	Error       string         `json:"error"`
	Payload     map[string]any `json:"payload,omitempty"`
}

// Summary is the top-level migration report.
type Summary struct {
	Mode          Mode                     `json:"mode"`
	StartedAt     time.Time                `json:"startedAt"`
	FinishedAt    time.Time                `json:"finishedAt"`
	SourceMain    string                   `json:"sourceMain"`
	SourceTasks   string                   `json:"sourceTasks"`
	TargetDSNHint string                   `json:"targetDsnHint"`
	TargetSchema  string                   `json:"targetSchema,omitempty"`
	PathMaps      []string                 `json:"pathMaps,omitempty"`
	Warnings      []string                 `json:"warnings,omitempty"`
	Tables        map[string]*TableStats   `json:"tables"`
	Archives      map[string]*ArchiveStats `json:"archives"`
	Failures      []FailedRecord           `json:"failures,omitempty"`
}

func newSummary(mode Mode, sourceMain, sourceTasks, dsnHint string) *Summary {
	return &Summary{
		Mode:          mode,
		StartedAt:     time.Now().UTC(),
		SourceMain:    sourceMain,
		SourceTasks:   sourceTasks,
		TargetDSNHint: dsnHint,
		Tables:        make(map[string]*TableStats),
		Archives:      make(map[string]*ArchiveStats),
	}
}

func (s *Summary) tableKey(target string) string {
	return strings.ToLower(strings.TrimSpace(target))
}

func (s *Summary) beginTable(source, target string) func() {
	key := s.tableKey(target)
	entry, ok := s.Tables[key]
	if !ok {
		entry = &TableStats{SourceTable: source, TargetTable: target}
		s.Tables[key] = entry
	}
	start := time.Now()
	return func() {
		entry.Duration += time.Since(start)
	}
}

func (s *Summary) addWarning(w string) {
	if strings.TrimSpace(w) == "" {
		return
	}
	s.Warnings = append(s.Warnings, w)
}

func (s *Summary) addFailure(f FailedRecord) {
	s.Failures = append(s.Failures, f)
}

func (s *Summary) finish() {
	s.FinishedAt = time.Now().UTC()
}

// WriteFiles writes summary.json, summary.md and failures.ndjson into outDir.
func (s *Summary) WriteFiles(outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	jsonPath := filepath.Join(outDir, "summary.json")
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal summary json: %w", err)
	}
	if err := os.WriteFile(jsonPath, data, 0o644); err != nil {
		return fmt.Errorf("write summary json: %w", err)
	}

	mdPath := filepath.Join(outDir, "summary.md")
	if err := os.WriteFile(mdPath, []byte(s.renderMarkdown()), 0o644); err != nil {
		return fmt.Errorf("write summary markdown: %w", err)
	}

	if len(s.Failures) > 0 {
		failPath := filepath.Join(outDir, "failures.ndjson")
		f, openErr := os.Create(failPath)
		if openErr != nil {
			return fmt.Errorf("create failures.ndjson: %w", openErr)
		}
		defer f.Close()

		enc := json.NewEncoder(f)
		for _, rec := range s.Failures {
			if err := enc.Encode(rec); err != nil {
				return fmt.Errorf("encode failures.ndjson: %w", err)
			}
		}
	}

	return nil
}

func (s *Summary) renderMarkdown() string {
	var b strings.Builder

	fmt.Fprintf(&b, "# SQLite -> PostgreSQL Migration Summary\n\n")
	fmt.Fprintf(&b, "- Mode: `%s`\n", s.Mode)
	fmt.Fprintf(&b, "- Started: `%s`\n", s.StartedAt.Format(time.RFC3339))
	fmt.Fprintf(&b, "- Finished: `%s`\n", s.FinishedAt.Format(time.RFC3339))
	fmt.Fprintf(&b, "- Source main: `%s`\n", s.SourceMain)
	fmt.Fprintf(&b, "- Source tasks: `%s`\n", s.SourceTasks)
	fmt.Fprintf(&b, "- Target: `%s`\n", s.TargetDSNHint)
	if s.TargetSchema != "" {
		fmt.Fprintf(&b, "- Target schema: `%s`\n", s.TargetSchema)
	}
	if len(s.PathMaps) > 0 {
		fmt.Fprintf(&b, "- Path maps: `%s`\n", strings.Join(s.PathMaps, "`, `"))
	}
	b.WriteString("\n")

	if len(s.Warnings) > 0 {
		b.WriteString("## Warnings\n\n")
		for _, w := range s.Warnings {
			fmt.Fprintf(&b, "- %s\n", w)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Table Stats\n\n")
	b.WriteString("| Target | Source | Read | Written | Skipped | Failed | Duration |\n")
	b.WriteString("|---|---|---:|---:|---:|---:|---:|\n")

	keys := make([]string, 0, len(s.Tables))
	for k := range s.Tables {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t := s.Tables[k]
		fmt.Fprintf(&b, "| `%s` | `%s` | %d | %d | %d | %d | %s |\n",
			t.TargetTable,
			t.SourceTable,
			t.Read,
			t.Written,
			t.Skipped,
			t.Failed,
			t.Duration.Round(time.Millisecond),
		)
	}
	b.WriteString("\n")

	if len(s.Archives) > 0 {
		b.WriteString("## Archived Tables\n\n")
		b.WriteString("| Source | Rows | Path | Reason |\n")
		b.WriteString("|---|---:|---|---|\n")
		archiveKeys := make([]string, 0, len(s.Archives))
		for k := range s.Archives {
			archiveKeys = append(archiveKeys, k)
		}
		sort.Strings(archiveKeys)
		for _, k := range archiveKeys {
			a := s.Archives[k]
			fmt.Fprintf(&b, "| `%s` | %d | `%s` | %s |\n", a.SourceTable, a.Rows, a.Path, a.Reason)
		}
		b.WriteString("\n")
	}

	if len(s.Failures) > 0 {
		fmt.Fprintf(&b, "## Failures\n\nTotal failed rows: **%d**\n\n", len(s.Failures))
		b.WriteString("See `failures.ndjson` for full payload details.\n")
	} else {
		b.WriteString("## Failures\n\nNo failed rows recorded.\n")
	}

	return b.String()
}
