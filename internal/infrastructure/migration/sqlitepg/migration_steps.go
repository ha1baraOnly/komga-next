package sqlitepg

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

func (r *Runner) migrateLibrary(ctx context.Context) error {
	exclusions, err := r.loadLibraryExclusions(ctx)
	if err != nil {
		return err
	}

	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"library"},
		TargetTable:      "library",
		Renames: map[string]string{
			"scan_startup":                          "scan_on_startup",
			"import_comicinfo_book":                 "import_comic_info_book",
			"import_comicinfo_series":               "import_comic_info_series",
			"import_comicinfo_collection":           "import_comic_info_collection",
			"import_comicinfo_readlist":             "import_comic_info_read_list",
			"import_comicinfo_series_append_volume": "import_comic_info_series_append_volume",
		},
		Transform: func(row map[string]any) (map[string]any, error) {
			root, err := r.resolveSourcePath("library.root", row["root"], true)
			if err != nil {
				return row, err
			}
			row["root"] = root

			id := asString(row["id"])
			if vals, ok := exclusions[id]; ok {
				row["scan_directory_exclusions"] = marshalJSONBytes(vals)
			} else if _, exists := row["scan_directory_exclusions"]; !exists {
				row["scan_directory_exclusions"] = marshalJSONBytes([]string{})
			}
			if _, exists := row["hash_type"]; !exists {
				row["hash_type"] = "SHA256"
			}
			delete(row, "_unused")
			return row, nil
		},
	})
}

func (r *Runner) migrateUser(ctx context.Context) error {
	rolesByUser, err := r.loadUserRoles(ctx)
	if err != nil {
		return err
	}
	librariesByUser, err := r.loadUserSharedLibraries(ctx)
	if err != nil {
		return err
	}
	labelsAllow, labelsExclude, err := r.loadUserSharingLabels(ctx)
	if err != nil {
		return err
	}

	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"user"},
		TargetTable:      "user",
		Transform: func(row map[string]any) (map[string]any, error) {
			userID := asString(row["id"])
			roles := rolesByUser[userID]
			if len(roles) == 0 {
				roles = fallbackLegacyRoles(row)
			}
			if len(roles) == 0 {
				roles = []string{"FILE_DOWNLOAD", "PAGE_STREAMING"}
			}
			row["roles"] = marshalJSONBytes(dedupeAndSort(roles))

			shared := dedupeAndSort(librariesByUser[userID])
			row["shared_library_ids"] = marshalJSONBytes(shared)
			row["labels_allow"] = marshalJSONBytes(dedupeAndSort(labelsAllow[userID]))
			row["labels_exclude"] = marshalJSONBytes(dedupeAndSort(labelsExclude[userID]))

			if row["age_restriction"] != nil {
				if asBool(row["age_restriction_allow_only"]) {
					row["age_condition"] = "ALLOW_ONLY"
				} else {
					row["age_condition"] = "EXCLUDE"
				}
			}

			delete(row, "role_admin")
			delete(row, "role_file_download")
			delete(row, "role_page_streaming")
			delete(row, "role_kobo_sync")
			delete(row, "age_restriction_allow_only")
			return row, nil
		},
	})
}

func fallbackLegacyRoles(row map[string]any) []string {
	roles := make([]string, 0, 5)
	if asBool(row["role_admin"]) {
		roles = append(roles, "ADMIN", "KOREADER_SYNC")
	}
	if asBool(row["role_file_download"]) {
		roles = append(roles, "FILE_DOWNLOAD")
	}
	if asBool(row["role_page_streaming"]) {
		roles = append(roles, "PAGE_STREAMING")
	}
	if asBool(row["role_kobo_sync"]) {
		roles = append(roles, "KOBO_SYNC")
	}
	return roles
}

func (r *Runner) migrateSeries(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"series"},
		TargetTable:      "series",
		Defaults: map[string]any{
			"one_shot": false,
		},
		Transform: func(row map[string]any) (map[string]any, error) {
			path, err := r.resolveSourcePath("series.url", row["url"], true)
			if err != nil {
				return row, err
			}
			row["url"] = path
			if value, exists := row["one_shot"]; !exists || value == nil || strings.TrimSpace(asString(value)) == "" {
				row["one_shot"] = false
			}
			return row, nil
		},
	})
}

func (r *Runner) migrateSeriesMetadata(ctx context.Context) error {
	genresBySeries, err := r.loadStringRelation(ctx, "series_metadata_genre", "series_id", "genre")
	if err != nil {
		return err
	}
	tagsBySeries, err := r.loadStringRelation(ctx, "series_metadata_tag", "series_id", "tag")
	if err != nil {
		return err
	}
	sharingBySeries, err := r.loadStringRelation(ctx, "series_metadata_sharing", "series_id", "label")
	if err != nil {
		return err
	}
	linksBySeries, err := r.loadObjectRelation(ctx, "series_metadata_link", "series_id", []string{"label", "url"})
	if err != nil {
		return err
	}
	altTitlesBySeries, err := r.loadObjectRelation(ctx, "series_metadata_alternate_title", "series_id", []string{"label", "title"})
	if err != nil {
		return err
	}

	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"series_metadata"},
		TargetTable:      "series_metadata",
		Defaults: map[string]any{
			"reading_direction": "LEFT_TO_RIGHT",
			"status":            "ONGOING",
		},
		Transform: func(row map[string]any) (map[string]any, error) {
			seriesID := asString(row["series_id"])
			row["genres"] = marshalJSONBytes(dedupeAndSort(genresBySeries[seriesID]))
			row["tags"] = marshalJSONBytes(dedupeAndSort(tagsBySeries[seriesID]))
			row["sharing_labels"] = marshalJSONBytes(dedupeAndSort(sharingBySeries[seriesID]))
			row["links"] = marshalJSONBytes(linksBySeries[seriesID])
			row["alternate_titles"] = marshalJSONBytes(altTitlesBySeries[seriesID])

			// 确保 reading_direction 不为 NULL 或空字符串
			if row["reading_direction"] == nil || strings.TrimSpace(asString(row["reading_direction"])) == "" {
				row["reading_direction"] = "LEFT_TO_RIGHT"
			}

			// 确保 status 不为 NULL 或空字符串
			if row["status"] == nil || strings.TrimSpace(asString(row["status"])) == "" {
				row["status"] = "ONGOING"
			}

			return row, nil
		},
	})
}

func (r *Runner) migrateBook(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"book"},
		TargetTable:      "book",
		Defaults: map[string]any{
			"one_shot": false,
		},
		Transform: func(row map[string]any) (map[string]any, error) {
			path, err := r.resolveSourcePath("book.url", row["url"], true)
			if err != nil {
				return row, err
			}
			row["url"] = path
			if value, exists := row["one_shot"]; !exists || value == nil || strings.TrimSpace(asString(value)) == "" {
				row["one_shot"] = false
			}
			// KOReader 哈希不随迁移拷贝：它是文件内容的纯函数缓存，
			// 源库（无论上游 komga 还是本仓库早期版本）的算法与修正后的
			// partial MD5 实现存在偏差，且 skip-if-present 逻辑会阻止自动修复。
			// 必须显式写成空字符串而不是省略列：book 模型按 string 扫描，
			// PostgreSQL NULL 既不是“待重算”的有效状态，也无法被字符串字段安全消费。
			row["file_hash_koreader"] = ""
			return row, nil
		},
	})
}

func (r *Runner) migrateBookMetadata(ctx context.Context) error {
	authorsByBook, err := r.loadObjectRelation(ctx, "book_metadata_author", "book_id", []string{"name", "role"})
	if err != nil {
		return err
	}
	tagsByBook, err := r.loadStringRelation(ctx, "book_metadata_tag", "book_id", "tag")
	if err != nil {
		return err
	}
	linksByBook, err := r.loadObjectRelation(ctx, "book_metadata_link", "book_id", []string{"label", "url"})
	if err != nil {
		return err
	}

	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"book_metadata"},
		TargetTable:      "book_metadata",
		Transform: func(row map[string]any) (map[string]any, error) {
			bookID := asString(row["book_id"])
			row["authors"] = marshalJSONBytes(authorsByBook[bookID])
			row["tags"] = marshalJSONBytes(dedupeAndSort(tagsByBook[bookID]))
			row["links"] = marshalJSONBytes(linksByBook[bookID])
			return row, nil
		},
	})
}

func (r *Runner) migrateBookMetadataAggregation(ctx context.Context) error {
	authorsBySeries, err := r.loadObjectRelation(ctx, "book_metadata_aggregation_author", "series_id", []string{"name", "role"})
	if err != nil {
		return err
	}
	tagsBySeries, err := r.loadStringRelation(ctx, "book_metadata_aggregation_tag", "series_id", "tag")
	if err != nil {
		return err
	}

	if err := r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"book_metadata_aggregation"},
		TargetTable:      "book_metadata_aggregation",
		Transform: func(row map[string]any) (map[string]any, error) {
			seriesID := asString(row["series_id"])
			row["authors"] = marshalJSONBytes(authorsBySeries[seriesID])
			row["tags"] = marshalJSONBytes(dedupeAndSort(tagsBySeries[seriesID]))
			return row, nil
		},
	}); err != nil {
		return err
	}

	if err := r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"book_metadata_aggregation_author"},
		TargetTable:      "book_metadata_aggregation_author",
	}); err != nil {
		return err
	}

	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"book_metadata_aggregation_tag"},
		TargetTable:      "book_metadata_aggregation_tag",
	})
}

func (r *Runner) migrateMedia(ctx context.Context) error {
	sourceTable, ok := resolveSQLiteTable(r.mainTables, "media")
	if !ok {
		r.summary.addWarning("skip media: source table MEDIA not found")
		return nil
	}

	finish := r.summary.beginTable(sourceTable, "media")
	defer finish()
	stats := r.summary.Tables["media"]

	rows, err := r.mainSQLite.QueryContext(ctx, fmt.Sprintf("SELECT * FROM %s", quoteIdent(sourceTable)))
	if err != nil {
		return fmt.Errorf("query media source: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return fmt.Errorf("columns media source: %w", err)
	}

	for rows.Next() {
		values, scanErr := scanRowValues(rows, len(columns))
		if scanErr != nil {
			stats.Failed++
			r.summary.addFailure(FailedRecord{TargetTable: "media", SourceTable: sourceTable, Error: scanErr.Error()})
			continue
		}
		row := applyRenames(mapFromRow(columns, values), defaultColumnRenames())
		bookID := asString(row["book_id"])
		row["files"] = marshalJSONBytes(r.fetchMediaFiles(ctx, bookID))
		row["pages"] = marshalJSONBytes(r.fetchMediaPages(ctx, bookID))
		extBytes, extErr := mediaExtensionBytes(row)
		if extErr != nil {
			stats.Read++
			stats.Failed++
			r.summary.addFailure(FailedRecord{TargetTable: "media", SourceTable: sourceTable, PrimaryHint: inferPrimaryHint(row), Error: extErr.Error(), Payload: clipPayload(row)})
			continue
		}
		row["extension"] = extBytes
		row = normalizeMigratedMediaRow(row)

		stats.Read++
		if r.cfg.Mode == ModeDryRun {
			stats.Written++
			continue
		}
		if err := r.inserter.insert(ctx, "media", row); err != nil {
			stats.Failed++
			r.summary.addFailure(FailedRecord{TargetTable: "media", SourceTable: sourceTable, PrimaryHint: inferPrimaryHint(row), Error: err.Error(), Payload: clipPayload(row)})
			continue
		}
		stats.Written++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate media rows: %w", err)
	}

	return nil
}

func normalizeMigratedMediaRow(row map[string]any) map[string]any {
	if row == nil {
		return nil
	}

	if strings.TrimSpace(asString(row["status"])) == "" {
		row["status"] = "UNKNOWN"
	}
	row["media_type"] = strings.TrimSpace(asString(row["media_type"]))
	row["comment"] = asString(row["comment"])
	row["epub_divina_compatible"] = asBool(row["epub_divina_compatible"])
	row["epub_is_kepub"] = asBool(row["epub_is_kepub"])

	if row["files"] == nil {
		row["files"] = []byte("[]")
	}
	if row["pages"] == nil {
		row["pages"] = []byte("[]")
	}

	pageCount := asInt64(row["page_count"])
	if pageCount <= 0 {
		if pageBytes, ok := row["pages"].([]byte); ok {
			var pages []map[string]any
			if err := json.Unmarshal(pageBytes, &pages); err == nil && len(pages) > 0 {
				row["page_count"] = int64(len(pages))
				return row
			}
		}
	}
	row["page_count"] = pageCount

	return row
}

func mediaExtensionBytes(row map[string]any) (any, error) {
	raw := rawExtensionPayload(row)
	if len(raw) == 0 {
		return nil, nil
	}
	decoded, err := gunzipIfNeeded(raw)
	if err != nil {
		return nil, fmt.Errorf("decompress media extension: %w", err)
	}
	return normalizeExtensionFixedLayout(decoded), nil
}

func rawExtensionPayload(row map[string]any) []byte {
	if blob, ok := row["extension_value_blob"].([]byte); ok && len(blob) > 0 {
		return blob
	}
	if val, ok := row["extension_value"]; ok && val != nil {
		if s := asString(val); strings.TrimSpace(s) != "" {
			return []byte(s)
		}
	}
	return nil
}

// normalizeExtensionFixedLayout bridges Jackson's Kotlin `isFixedLayout` getter
// ("fixedLayout") to Go's `json:"isFixedLayout"`.
func normalizeExtensionFixedLayout(decoded []byte) []byte {
	var obj map[string]any
	if err := json.Unmarshal(decoded, &obj); err != nil || obj == nil {
		return decoded
	}
	v, hasFixed := obj["fixedLayout"]
	if !hasFixed {
		return decoded
	}
	if _, hasIsFixed := obj["isFixedLayout"]; hasIsFixed {
		return decoded
	}
	obj["isFixedLayout"] = v
	reencoded, err := json.Marshal(obj)
	if err != nil {
		return decoded
	}
	return reencoded
}

func (r *Runner) migrateReadProgress(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"read_progress"},
		TargetTable:      "read_progress",
		Defaults: map[string]any{
			"device_id":   "",
			"device_name": "",
		},
		Transform: func(row map[string]any) (map[string]any, error) {
			if row["device_id"] == nil {
				row["device_id"] = ""
			}
			if row["device_name"] == nil {
				row["device_name"] = ""
			}
			if row["read_date"] == nil {
				switch {
				case row["updated_at"] != nil:
					row["read_date"] = row["updated_at"]
				case row["created_at"] != nil:
					row["read_date"] = row["created_at"]
				default:
					row["read_date"] = time.Unix(0, 0).UTC()
				}
			}
			if loc, ok := row["locator"]; ok && loc != nil {
				b, err := toBytea(loc)
				if err != nil {
					return row, err
				}
				if raw, okb := b.([]byte); okb {
					if len(raw) == 0 {
						row["locator"] = nil
					} else {
						decoded, gzErr := gunzipIfNeeded(raw)
						if gzErr != nil {
							return row, fmt.Errorf("decompress read_progress.locator: %w", gzErr)
						}
						row["locator"] = decoded
					}
				}
			}
			return row, nil
		},
	})
}

func (r *Runner) migrateCollection(ctx context.Context) error {
	seriesByCollection, err := r.loadOrderedRelationIDs(ctx, "collection_series", "collection_id", "series_id", "number")
	if err != nil {
		return err
	}

	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"collection"},
		TargetTable:      "collection",
		Defaults: map[string]any{
			"ordered":  false,
			"filtered": false,
		},
		Transform: func(row map[string]any) (map[string]any, error) {
			id := asString(row["id"])
			row["series_ids"] = marshalJSONBytes(seriesByCollection[id])
			if row["ordered"] == nil {
				row["ordered"] = false
			}
			if row["filtered"] == nil {
				row["filtered"] = false
			}
			return row, nil
		},
	})
}

func (r *Runner) migrateReadList(ctx context.Context) error {
	bookIDsByReadList, err := r.loadOrderedRelationIDs(ctx, "readlist_book", "readlist_id", "book_id", "number")
	if err != nil {
		return err
	}

	if err := r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"readlist"},
		TargetTable:      "readlist",
		Defaults: map[string]any{
			"summary":  "",
			"ordered":  true,
			"filtered": false,
		},
		Transform: func(row map[string]any) (map[string]any, error) {
			id := asString(row["id"])
			row["book_ids"] = marshalJSONBytes(bookIDsByReadList[id])
			if row["summary"] == nil {
				row["summary"] = ""
			}
			if row["ordered"] == nil {
				row["ordered"] = true
			}
			if row["filtered"] == nil {
				row["filtered"] = false
			}
			return row, nil
		},
	}); err != nil {
		return err
	}

	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"readlist_book"},
		TargetTable:      "readlist_book",
		Renames: map[string]string{
			"readlist_id": "read_list_id",
		},
	})
}

func (r *Runner) migrateAuthenticationActivity(ctx context.Context) error {
	sourceTable, ok := resolveSQLiteTable(r.mainTables, "authentication_activity")
	if !ok {
		r.summary.addWarning("skip authentication_activity: source table missing")
		return nil
	}

	finish := r.summary.beginTable(sourceTable, "authentication_activity")
	defer finish()
	stats := r.summary.Tables["authentication_activity"]

	query := fmt.Sprintf("SELECT rowid AS __rowid, * FROM %s", quoteIdent(sourceTable))
	rows, err := r.mainSQLite.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("query authentication activity: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return fmt.Errorf("columns authentication activity: %w", err)
	}

	for rows.Next() {
		values, scanErr := scanRowValues(rows, len(columns))
		if scanErr != nil {
			stats.Failed++
			r.summary.addFailure(FailedRecord{TargetTable: "authentication_activity", SourceTable: sourceTable, Error: scanErr.Error()})
			continue
		}
		row := mapFromRow(columns, values)
		row["id"] = buildActivityID(row)
		delete(row, "__rowid")

		stats.Read++
		if r.cfg.Mode == ModeDryRun {
			stats.Written++
			continue
		}
		if err := r.inserter.insert(ctx, "authentication_activity", row); err != nil {
			stats.Failed++
			r.summary.addFailure(FailedRecord{TargetTable: "authentication_activity", SourceTable: sourceTable, PrimaryHint: inferPrimaryHint(row), Error: err.Error(), Payload: clipPayload(row)})
			continue
		}
		stats.Written++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate authentication activity: %w", err)
	}
	return nil
}

func buildActivityID(row map[string]any) string {
	raw := fmt.Sprintf("%v|%v|%v|%v|%v|%v|%v|%v",
		row["__rowid"],
		row["user_id"],
		row["email"],
		row["ip"],
		row["user_agent"],
		row["date_time"],
		row["source"],
		row["api_key_id"],
	)
	sum := sha1.Sum([]byte(raw))
	return "auth-" + hex.EncodeToString(sum[:])
}

func (r *Runner) migrateUserAPIKey(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"user_api_key"},
		TargetTable:      "user_api_key",
		Renames: map[string]string{
			"api_key":            "key",
			"last_modified_date": "last_modified_date",
		},
	})
}

func (r *Runner) migrateSyncPoint(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"sync_point"},
		TargetTable:      "sync_point",
		Renames: map[string]string{
			"created_date": "created_date",
		},
	})
}

func (r *Runner) migrateSyncPointBook(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"sync_point_book"},
		TargetTable:      "sync_point_book",
		Renames: map[string]string{
			"book_created_date":                "created_date",
			"book_last_modified_date":          "last_modified_date",
			"book_file_last_modified":          "file_last_modified",
			"book_file_size":                   "file_size",
			"book_file_hash":                   "file_hash",
			"book_metadata_last_modified_date": "metadata_last_modified_date",
			"book_thumbnail_id":                "thumbnail_id",
		},
	})
}

func (r *Runner) migrateSyncPointReadList(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"sync_point_readlist"},
		TargetTable:      "sync_point_readlist",
		Renames: map[string]string{
			"readlist_id":                 "read_list_id",
			"readlist_name":               "read_list_name",
			"readlist_created_date":       "created_date",
			"readlist_last_modified_date": "last_modified_date",
		},
	})
}

func (r *Runner) migrateSyncPointReadListBook(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"sync_point_readlist_book"},
		TargetTable:      "sync_point_readlist_book",
		Renames: map[string]string{
			"readlist_id": "read_list_id",
		},
	})
}

func (r *Runner) migrateThumbnailBook(ctx context.Context) error {
	return r.migrateThumbnailTable(ctx, "thumbnail_book", map[string]string{})
}

func (r *Runner) migrateThumbnailSeries(ctx context.Context) error {
	return r.migrateThumbnailTable(ctx, "thumbnail_series", map[string]string{})
}

func (r *Runner) migrateThumbnailCollection(ctx context.Context) error {
	return r.migrateThumbnailTable(ctx, "thumbnail_collection", map[string]string{})
}

func (r *Runner) migrateThumbnailReadList(ctx context.Context) error {
	return r.migrateThumbnailTable(ctx, "thumbnail_readlist", map[string]string{"readlist_id": "read_list_id"})
}

func (r *Runner) migrateThumbnailTable(ctx context.Context, table string, extraRenames map[string]string) error {
	renames := map[string]string{}
	for k, v := range extraRenames {
		renames[k] = v
	}

	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{table},
		TargetTable:      table,
		Renames:          renames,
		Defaults: map[string]any{
			"selected":   false,
			"type":       "",
			"media_type": "",
			"file_size":  int64(0),
		},
		Transform: func(row map[string]any) (map[string]any, error) {
			if urlVal, exists := row["url"]; exists {
				mappedURL, err := r.resolveOptionalPathLike(table+".url", urlVal)
				if err != nil {
					return row, err
				}
				row["url"] = mappedURL
			}
			if row["selected"] == nil {
				row["selected"] = false
			}
			if row["type"] == nil {
				row["type"] = ""
			}
			if row["media_type"] == nil {
				row["media_type"] = ""
			}
			if row["file_size"] == nil {
				if thumb, ok := row["thumbnail"].([]byte); ok {
					row["file_size"] = int64(len(thumb))
				} else {
					row["file_size"] = int64(0)
				}
			}
			width := asInt64(row["width"])
			height := asInt64(row["height"])
			row["dimension"] = marshalJSONBytes(map[string]int64{"width": width, "height": height})
			delete(row, "width")
			delete(row, "height")
			return row, nil
		},
	})
}

func (r *Runner) migrateServerSettings(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"server_settings"},
		TargetTable:      "server_settings",
		Transform: func(row map[string]any) (map[string]any, error) {
			if row["value"] == nil {
				row["value"] = ""
			}
			return row, nil
		},
	})
}

func (r *Runner) migrateClientSettingsGlobal(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"client_settings_global"},
		TargetTable:      "client_settings_global",
	})
}

func (r *Runner) migrateClientSettingsUser(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"client_settings_user"},
		TargetTable:      "client_settings_user",
	})
}

func (r *Runner) migrateHistoricalEvent(ctx context.Context) error {
	propsByEvent, err := r.loadPropertiesByEvent(ctx)
	if err != nil {
		return err
	}

	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"historical_event"},
		TargetTable:      "historical_event",
		Transform: func(row map[string]any) (map[string]any, error) {
			id := asString(row["id"])
			row["properties"] = marshalJSONBytes(propsByEvent[id])
			return row, nil
		},
	})
}

func (r *Runner) migrateSidecar(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"sidecar"},
		TargetTable:      "sidecar",
		Transform: func(row map[string]any) (map[string]any, error) {
			urlPath, err := r.resolveSourcePath("sidecar.url", row["url"], true)
			if err != nil {
				return row, err
			}
			parentPath, err := r.resolveSourcePath("sidecar.parent_url", row["parent_url"], false)
			if err != nil {
				return row, err
			}
			row["url"] = urlPath
			row["parent_url"] = parentPath
			return row, nil
		},
	})
}

func (r *Runner) migratePageHashKnown(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"page_hash"},
		TargetTable:      "page_hash_known",
		Renames: map[string]string{
			"last_modified_date": "last_modified",
		},
		Defaults: map[string]any{
			"media_type":   nil,
			"delete_count": int64(0),
		},
		Transform: func(row map[string]any) (map[string]any, error) {
			if row["delete_count"] == nil {
				row["delete_count"] = int64(0)
			}
			return row, nil
		},
	})
}

func (r *Runner) migratePageHashThumbnail(ctx context.Context) error {
	return r.migrateDirect(ctx, DirectOptions{
		SourceDB:         r.mainSQLite,
		SourceTables:     r.mainTables,
		SourceCandidates: []string{"page_hash_thumbnail"},
		TargetTable:      "page_hash_thumbnail",
	})
}

func (r *Runner) loadLibraryExclusions(ctx context.Context) (map[string][]string, error) {
	rows, err := r.loadRowsByTable(ctx, r.mainSQLite, r.mainTables, "library_exclusions")
	if err != nil {
		return nil, err
	}
	result := make(map[string][]string)
	for _, row := range rows {
		libraryID := asString(row["library_id"])
		exclusion := asString(row["exclusion"])
		if libraryID == "" || exclusion == "" {
			continue
		}
		result[libraryID] = append(result[libraryID], exclusion)
	}
	for key, values := range result {
		result[key] = dedupeAndSort(values)
	}
	return result, nil
}

func (r *Runner) loadUserRoles(ctx context.Context) (map[string][]string, error) {
	rows, err := r.loadRowsByTable(ctx, r.mainSQLite, r.mainTables, "user_role")
	if err != nil {
		return nil, err
	}
	result := make(map[string][]string)
	for _, row := range rows {
		userID := asString(row["user_id"])
		role := strings.TrimSpace(asString(row["role"]))
		if userID == "" || role == "" {
			continue
		}
		result[userID] = append(result[userID], role)
	}
	for userID, roles := range result {
		result[userID] = dedupeAndSort(roles)
	}
	return result, nil
}

func (r *Runner) loadUserSharedLibraries(ctx context.Context) (map[string][]string, error) {
	rows, err := r.loadRowsByTable(ctx, r.mainSQLite, r.mainTables, "user_library_sharing")
	if err != nil {
		return nil, err
	}
	result := make(map[string][]string)
	for _, row := range rows {
		userID := asString(row["user_id"])
		libraryID := asString(row["library_id"])
		if userID == "" || libraryID == "" {
			continue
		}
		result[userID] = append(result[userID], libraryID)
	}
	for key, values := range result {
		result[key] = dedupeAndSort(values)
	}
	return result, nil
}

func (r *Runner) loadUserSharingLabels(ctx context.Context) (map[string][]string, map[string][]string, error) {
	rows, err := r.loadRowsByTable(ctx, r.mainSQLite, r.mainTables, "user_sharing")
	if err != nil {
		return nil, nil, err
	}
	allow := make(map[string][]string)
	exclude := make(map[string][]string)
	for _, row := range rows {
		userID := asString(row["user_id"])
		label := asString(row["label"])
		if userID == "" || label == "" {
			continue
		}
		if asBool(row["allow"]) {
			allow[userID] = append(allow[userID], strings.ToLower(strings.TrimSpace(label)))
		} else {
			exclude[userID] = append(exclude[userID], strings.ToLower(strings.TrimSpace(label)))
		}
	}
	for key, values := range allow {
		allow[key] = dedupeAndSort(values)
	}
	for key, values := range exclude {
		exclude[key] = dedupeAndSort(values)
	}
	return allow, exclude, nil
}

func (r *Runner) loadStringRelation(ctx context.Context, tableCandidate, keyColumn, valueColumn string) (map[string][]string, error) {
	rows, err := r.loadRowsByTable(ctx, r.mainSQLite, r.mainTables, tableCandidate)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]string)
	for _, row := range rows {
		key := asString(row[normalizeKey(keyColumn)])
		value := strings.TrimSpace(asString(row[normalizeKey(valueColumn)]))
		if key == "" || value == "" {
			continue
		}
		result[key] = append(result[key], value)
	}
	for key, values := range result {
		result[key] = dedupeAndSort(values)
	}
	return result, nil
}

func (r *Runner) loadObjectRelation(ctx context.Context, tableCandidate, keyColumn string, fields []string) (map[string][]map[string]any, error) {
	rows, err := r.loadRowsByTable(ctx, r.mainSQLite, r.mainTables, tableCandidate)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]map[string]any)
	for _, row := range rows {
		key := asString(row[normalizeKey(keyColumn)])
		if key == "" {
			continue
		}
		obj := make(map[string]any, len(fields))
		valid := false
		for _, field := range fields {
			value := strings.TrimSpace(asString(row[normalizeKey(field)]))
			obj[normalizeKey(field)] = value
			if value != "" {
				valid = true
			}
		}
		if !valid {
			continue
		}
		result[key] = append(result[key], obj)
	}
	for key := range result {
		sort.Slice(result[key], func(i, j int) bool {
			ai := fmt.Sprint(result[key][i])
			aj := fmt.Sprint(result[key][j])
			return ai < aj
		})
	}
	return result, nil
}

func (r *Runner) loadOrderedRelationIDs(ctx context.Context, tableCandidate, keyColumn, idColumn, orderColumn string) (map[string][]string, error) {
	sourceTable, ok := resolveSQLiteTable(r.mainTables, tableCandidate)
	if !ok {
		return map[string][]string{}, nil
	}
	query := fmt.Sprintf(
		"SELECT %s, %s FROM %s ORDER BY %s, %s",
		quoteIdent(keyColumn),
		quoteIdent(idColumn),
		quoteIdent(sourceTable),
		quoteIdent(keyColumn),
		quoteIdent(orderColumn),
	)
	rows, err := r.mainSQLite.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("load ordered relation %s: %w", tableCandidate, err)
	}
	defer rows.Close()

	result := make(map[string][]string)
	for rows.Next() {
		var key, value any
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("scan ordered relation %s: %w", tableCandidate, err)
		}
		k := asString(key)
		v := asString(value)
		if k == "" || v == "" {
			continue
		}
		result[k] = append(result[k], v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ordered relation %s: %w", tableCandidate, err)
	}
	return result, nil
}

func (r *Runner) loadPropertiesByEvent(ctx context.Context) (map[string]map[string]string, error) {
	rows, err := r.loadRowsByTable(ctx, r.mainSQLite, r.mainTables, "historical_event_properties")
	if err != nil {
		return nil, err
	}
	result := make(map[string]map[string]string)
	for _, row := range rows {
		id := asString(row["id"])
		key := asString(row["key"])
		value := asString(row["value"])
		if id == "" || key == "" {
			continue
		}
		if _, ok := result[id]; !ok {
			result[id] = make(map[string]string)
		}
		result[id][key] = value
	}
	return result, nil
}

func (r *Runner) fetchMediaFiles(ctx context.Context, bookID string) []map[string]any {
	if bookID == "" {
		return []map[string]any{}
	}
	sourceTable, ok := resolveSQLiteTable(r.mainTables, "media_file")
	if !ok {
		return []map[string]any{}
	}

	query := fmt.Sprintf(`
		SELECT file_name, media_type, file_size, sub_type
		FROM %s
		WHERE book_id = ?
		ORDER BY file_name
	`, quoteIdent(sourceTable))
	rows, err := r.fetchRowsAsMaps(ctx, r.mainSQLite, query, bookID)
	if err != nil {
		fallbackQuery := fmt.Sprintf(`
			SELECT file_name, media_type, file_size
			FROM %s
			WHERE book_id = ?
			ORDER BY file_name
		`, quoteIdent(sourceTable))
		rows, err = r.fetchRowsAsMaps(ctx, r.mainSQLite, fallbackQuery, bookID)
		if err != nil {
			return []map[string]any{}
		}
	}

	result := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item := map[string]any{
			"fileName":  asString(row["file_name"]),
			"mediaType": asString(row["media_type"]),
			"fileSize":  asInt64(row["file_size"]),
		}
		subType := strings.TrimSpace(asString(row["sub_type"]))
		if subType != "" {
			item["subType"] = subType
		}
		result = append(result, item)
	}
	return result
}

func (r *Runner) fetchMediaPages(ctx context.Context, bookID string) []map[string]any {
	if bookID == "" {
		return []map[string]any{}
	}
	sourceTable, ok := resolveSQLiteTable(r.mainTables, "media_page")
	if !ok {
		return []map[string]any{}
	}

	query := fmt.Sprintf(`
		SELECT file_name, media_type, width, height, file_size, file_hash, number
		FROM %s
		WHERE book_id = ?
		ORDER BY number
	`, quoteIdent(sourceTable))
	rows, err := r.fetchRowsAsMaps(ctx, r.mainSQLite, query, bookID)
	if err != nil {
		fallbackQuery := fmt.Sprintf(`
			SELECT file_name, media_type, width, height, file_size, number
			FROM %s
			WHERE book_id = ?
			ORDER BY number
		`, quoteIdent(sourceTable))
		rows, err = r.fetchRowsAsMaps(ctx, r.mainSQLite, fallbackQuery, bookID)
		if err != nil {
			return []map[string]any{}
		}
	}

	result := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item := map[string]any{
			"fileName":  asString(row["file_name"]),
			"mediaType": asString(row["media_type"]),
			"width":     asInt64(row["width"]),
			"height":    asInt64(row["height"]),
			"fileSize":  asInt64(row["file_size"]),
		}
		fileHash := strings.TrimSpace(asString(row["file_hash"]))
		if fileHash != "" {
			item["fileHash"] = fileHash
		}
		result = append(result, item)
	}
	return result
}

func (r *Runner) loadRowsByTable(ctx context.Context, db *sql.DB, tables map[string]string, tableCandidate string) ([]map[string]any, error) {
	table, ok := resolveSQLiteTable(tables, tableCandidate)
	if !ok {
		return []map[string]any{}, nil
	}
	query := fmt.Sprintf("SELECT * FROM %s", quoteIdent(table))
	rows, err := r.fetchRowsAsMaps(ctx, db, query)
	if err != nil {
		return nil, fmt.Errorf("load table %s: %w", tableCandidate, err)
	}
	return rows, nil
}
