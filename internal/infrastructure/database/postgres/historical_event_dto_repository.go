package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	db "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// historicalEventDtoRepository 历史事件 DTO 仓库实现
type historicalEventDtoRepository struct {
	database *sqlx.DB
}

// NewHistoricalEventDtoRepository 创建历史事件 DTO 仓库实例
func NewHistoricalEventDtoRepository(database *sqlx.DB) repository.HistoricalEventDtoRepository {
	return &historicalEventDtoRepository{database: database}
}

// sortFieldMapping 排序字段映射（带 he. 前缀避免与 JOIN 表列名冲突）
var historicalEventSorts = map[string]string{
	"type":      "he." + db.ColType,
	"bookId":    "he." + db.ColBookID,
	"seriesId":  "he." + db.ColSeriesID,
	"timestamp": `he."timestamp"`,
}

// FindAll 分页查询所有历史事件
func (r *historicalEventDtoRepository) FindAll(ctx context.Context, pageable model.Pageable) (*model.Page[model.HistoricalEventDto], error) {
	// 统计总数
	var totalElements int64
	countQuery := `SELECT COUNT(*) FROM ` + db.TableHistoricalEvent
	err := r.database.GetContext(ctx, &totalElements, countQuery)
	if err != nil {
		return nil, err
	}

	// 构建查询：LEFT JOIN 元数据表内联实体名称，消除前端逐行 N+1 名称解析。
	// book_metadata/series_metadata 均为主键 1:1 表，JOIN 不会产生行膨胀；
	// 事件引用实体已删除时名称为 NULL，前端回退显示原始 ID。
	query := `SELECT he.*, bm.title AS book_title, sm.title AS series_title FROM ` + db.TableHistoricalEvent + ` he` +
		` LEFT JOIN ` + db.TableBookMetadata + ` bm ON bm.book_id = he.book_id` +
		` LEFT JOIN ` + db.TableSeriesMetadata + ` sm ON sm.series_id = he.series_id`

	// 应用排序
	query += " ORDER BY " + buildHistoricalEventOrderBy(pageable.Sort)

	// 应用分页
	if pageable.Size > 0 {
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", pageable.Size, pageable.Page*pageable.Size)
	}

	var rows []historicalEventRow
	err = r.database.SelectContext(ctx, &rows, query)
	if err != nil {
		return nil, err
	}

	// 转换为 DTO
	dtos := make([]model.HistoricalEventDto, len(rows))
	for i := range rows {
		dtos[i] = r.toDto(&rows[i])
	}

	result := model.NewPage(dtos, totalElements, pageable)
	return &result, nil
}

func buildHistoricalEventOrderBy(sorts []model.Sort) string {
	if len(sorts) == 0 {
		return `he."timestamp" DESC`
	}

	clauses := make([]string, 0, len(sorts))
	for _, order := range sorts {
		field, ok := historicalEventSorts[order.Property]
		if !ok {
			continue
		}

		direction := "DESC"
		if order.Direction == "ASC" {
			direction = "ASC"
		}
		clauses = append(clauses, field+" "+direction)
	}

	if len(clauses) == 0 {
		return `he."timestamp" DESC`
	}
	return strings.Join(clauses, ", ")
}

// historicalEventRow 历史事件查询行，附带内联实体名称
type historicalEventRow struct {
	model.HistoricalEvent
	BookTitle   *string `db:"book_title"`
	SeriesTitle *string `db:"series_title"`
}

// toDto 将查询行转换为 DTO
func (r *historicalEventDtoRepository) toDto(row *historicalEventRow) model.HistoricalEventDto {
	event := &row.HistoricalEvent
	// Properties 已经是 map[string]string 类型
	properties := make(map[string]string)
	if event.Properties != nil {
		for k, v := range event.Properties {
			properties[k] = v
		}
	}

	return model.HistoricalEventDto{
		ID:          event.ID,
		Type:        event.Type,
		Timestamp:   event.Timestamp.Format("2006-01-02T15:04:05"),
		BookID:      event.BookID,
		SeriesID:    event.SeriesID,
		BookTitle:   row.BookTitle,
		SeriesTitle: row.SeriesTitle,
		Properties:  properties,
	}
}
