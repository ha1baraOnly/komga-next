package search

import (
	"context"
	"fmt"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

const (
	bookSearchIndexName   = "idx_book_search_document_gin"
	seriesSearchIndexName = "idx_series_search_document_gin"
)

// SearchIndexLifecycle manages the GIN indexes on the persistent search documents.
type SearchIndexLifecycle struct {
	db *database.DB
}

func NewSearchIndexLifecycle(db *database.DB) *SearchIndexLifecycle {
	return &SearchIndexLifecycle{db: db}
}

type SearchConfig struct {
	Language string
}

func DefaultSearchConfig() SearchConfig {
	return SearchConfig{Language: "simple"}
}

// InitializeIndexes validates the indexes installed by the main migration.
// It must never create the older metadata-only expression indexes.
func (s *SearchIndexLifecycle) InitializeIndexes(ctx context.Context) error {
	if err := s.validateIndex(ctx, bookSearchIndexName, "book_search_document"); err != nil {
		return err
	}
	return s.validateIndex(ctx, seriesSearchIndexName, "series_search_document")
}

func (s *SearchIndexLifecycle) validateIndex(ctx context.Context, indexName, tableName string) error {
	var valid bool
	err := s.db.GetContext(ctx, &valid, `
		SELECT EXISTS (
			SELECT 1
			FROM pg_catalog.pg_class AS idx
			JOIN pg_catalog.pg_namespace AS idx_ns ON idx_ns.oid = idx.relnamespace
			JOIN pg_catalog.pg_index AS definition ON definition.indexrelid = idx.oid
			JOIN pg_catalog.pg_class AS tbl ON tbl.oid = definition.indrelid
			JOIN pg_catalog.pg_namespace AS tbl_ns ON tbl_ns.oid = tbl.relnamespace
			JOIN pg_catalog.pg_am AS method ON method.oid = idx.relam
			JOIN pg_catalog.pg_attribute AS attribute
				ON attribute.attrelid = tbl.oid AND attribute.attname = 'document'
			JOIN pg_catalog.pg_opclass AS opclass ON opclass.oid = definition.indclass[0]
			WHERE idx_ns.nspname = 'public' AND tbl_ns.nspname = 'public'
				AND idx.relname = $1 AND tbl.relname = $2
				AND method.amname = 'gin' AND opclass.opcname = 'tsvector_ops'
				AND definition.indisvalid AND definition.indisready
				AND definition.indnatts = 1 AND definition.indnkeyatts = 1
				AND definition.indkey[0] = attribute.attnum
				AND definition.indexprs IS NULL AND definition.indpred IS NULL
		)
	`, indexName, tableName)
	if err != nil {
		return fmt.Errorf("validate search index %s: %w", indexName, err)
	}
	if !valid {
		return fmt.Errorf("search index %s on public.%s(document) is missing or invalid", indexName, tableName)
	}
	return nil
}

func (s *SearchIndexLifecycle) SearchSeries(ctx context.Context, query string, limit, offset int) ([]string, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	var seriesIDs []string
	err := s.db.SelectContext(ctx, &seriesIDs, `
		SELECT series_id FROM public.series_search_document
		WHERE document @@ websearch_to_tsquery('simple', $1)
		ORDER BY ts_rank(document, websearch_to_tsquery('simple', $1)) DESC, series_id
		LIMIT $2 OFFSET $3
	`, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("search series documents: %w", err)
	}
	return seriesIDs, nil
}

func (s *SearchIndexLifecycle) SearchBooks(ctx context.Context, query string, limit, offset int) ([]string, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	var bookIDs []string
	err := s.db.SelectContext(ctx, &bookIDs, `
		SELECT book_id FROM public.book_search_document
		WHERE document @@ websearch_to_tsquery('simple', $1)
		ORDER BY ts_rank(document, websearch_to_tsquery('simple', $1)) DESC, book_id
		LIMIT $2 OFFSET $3
	`, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("search book documents: %w", err)
	}
	return bookIDs, nil
}

func (s *SearchIndexLifecycle) RebuildAllIndexes(ctx context.Context) error {
	if err := s.InitializeIndexes(ctx); err != nil {
		return err
	}
	for _, indexName := range []string{bookSearchIndexName, seriesSearchIndexName} {
		// Names are fixed constants; PostgreSQL does not accept an identifier bind.
		if _, err := s.db.ExecContext(ctx, "REINDEX INDEX public."+indexName); err != nil {
			return fmt.Errorf("reindex search index %s: %w", indexName, err)
		}
	}
	return s.InitializeIndexes(ctx)
}

func (s *SearchIndexLifecycle) GetIndexStats(ctx context.Context) (map[string]interface{}, error) {
	if err := s.InitializeIndexes(ctx); err != nil {
		return nil, err
	}
	stats := make(map[string]interface{}, 2)
	for _, entry := range []struct {
		key  string
		name string
	}{
		{key: "book_index_size", name: bookSearchIndexName},
		{key: "series_index_size", name: seriesSearchIndexName},
	} {
		var size string
		if err := s.db.GetContext(ctx, &size,
			`SELECT pg_size_pretty(pg_relation_size($1::regclass))`, "public."+entry.name); err != nil {
			return nil, fmt.Errorf("read search index %s size: %w", entry.name, err)
		}
		stats[entry.key] = size
	}
	return stats, nil
}
