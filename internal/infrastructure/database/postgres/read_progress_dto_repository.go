package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	db "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// ReadProgressDtoRepository PostgreSQL 阅读进度 DTO 仓库实现
type ReadProgressDtoRepository struct {
	database *sqlx.DB
}

// NewReadProgressDtoRepository 创建阅读进度 DTO 仓库
func NewReadProgressDtoRepository(database *sqlx.DB) *ReadProgressDtoRepository {
	return &ReadProgressDtoRepository{database: database}
}

// 确保实现接口
var _ repository.ReadProgressDtoRepository = (*ReadProgressDtoRepository)(nil)
var _ repository.ReadListProgressVisibilityRepository = (*ReadProgressDtoRepository)(nil)

// FindByBookAndUser 根据书籍和用户查找阅读进度
func (r *ReadProgressDtoRepository) FindByBookAndUser(ctx context.Context, bookID, userID string) (*repository.ReadProgressDTO, error) {
	var result repository.ReadProgressDTO
	query := `SELECT ` + db.ColReadProgressPage + `, ` + db.ColReadProgressCompleted + `, ` + db.ColReadProgressReadDate + `
		FROM ` + db.TableReadProgress + `
		WHERE ` + db.ColBookID + ` = $1 AND ` + db.ColUserID + ` = $2`

	err := r.database.GetContext(ctx, &result, query, bookID, userID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// FindBySeriesAndUser 根据系列和用户查找阅读进度汇总
func (r *ReadProgressDtoRepository) FindBySeriesAndUser(ctx context.Context, seriesID, userID string) (*repository.SeriesReadProgressDTO, error) {
	query := `SELECT
		COUNT(*) as books_count,
		SUM(CASE WHEN rp.` + db.ColReadProgressCompleted + ` = true THEN 1 ELSE 0 END) as books_read_count,
		SUM(CASE WHEN rp.` + db.ColBookID + ` IS NULL THEN 1 ELSE 0 END) as books_unread_count,
		SUM(CASE WHEN rp.` + db.ColReadProgressCompleted + ` = false THEN 1 ELSE 0 END) as books_in_progress_count,
		MAX(rp.` + db.ColReadProgressReadDate + `) as last_read_date
	FROM ` + db.TableBook + ` b
	LEFT JOIN ` + db.TableReadProgress + ` rp ON rp.` + db.ColBookID + ` = b.` + db.ColID + ` AND rp.` + db.ColUserID + ` = $1
	WHERE b.` + db.ColSeriesID + ` = $2`

	var result repository.SeriesReadProgressDTO
	result.SeriesID = seriesID
	err := r.database.GetContext(ctx, &result, query, userID, seriesID)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// FindAllByUser 查找用户的所有阅读进度
func (r *ReadProgressDtoRepository) FindAllByUser(ctx context.Context, userID string, pageable model.Pageable) (*model.Page[repository.ReadProgressDTO], error) {
	// 计数
	var totalElements int64
	countQuery := `SELECT COUNT(*) FROM ` + db.TableReadProgress + ` WHERE ` + db.ColUserID + ` = $1`
	if err := r.database.GetContext(ctx, &totalElements, countQuery, userID); err != nil {
		return nil, err
	}

	// 查询
	query := `SELECT ` + db.ColReadProgressPage + `, ` + db.ColReadProgressCompleted + `, ` + db.ColReadProgressReadDate + `
		FROM ` + db.TableReadProgress + `
		WHERE ` + db.ColUserID + ` = $1
		ORDER BY ` + db.ColReadProgressReadDate + ` DESC`

	if pageable.Size > 0 {
		query += ` LIMIT $2 OFFSET $3`
	}

	var results []repository.ReadProgressDTO
	var err error
	if pageable.Size > 0 {
		err = r.database.SelectContext(ctx, &results, query, userID, pageable.Size, pageable.Page*pageable.Size)
	} else {
		err = r.database.SelectContext(ctx, &results, query, userID)
	}
	if err != nil {
		return nil, err
	}

	page := model.NewPage(results, totalElements, pageable)
	return &page, nil
}

// FindProgressV2BySeries 根据系列查找 Tachiyomi V2 格式的阅读进度
func (r *ReadProgressDtoRepository) FindProgressV2BySeries(ctx context.Context, seriesID, userID string) (*repository.TachiyomiReadProgressV2DTO, error) {
	// 查询书籍的 number_sort 和阅读状态
	query := `SELECT bm.number_sort, rp.` + db.ColReadProgressCompleted + `
		FROM ` + db.TableBook + ` b
		LEFT JOIN ` + db.TableBookMetadata + ` bm ON bm.` + db.ColBookID + ` = b.` + db.ColID + `
		LEFT JOIN ` + db.TableReadProgress + ` rp ON rp.` + db.ColBookID + ` = b.` + db.ColID + ` AND (rp.` + db.ColUserID + ` = $1 OR rp.` + db.ColUserID + ` IS NULL)
		WHERE b.` + db.ColSeriesID + ` = $2
		ORDER BY bm.number_sort ASC`

	type bookProgress struct {
		NumberSort float32 `db:"number_sort"`
		Completed  *bool   `db:"completed"`
	}
	var books []bookProgress
	err := r.database.SelectContext(ctx, &books, query, userID, seriesID)
	if err != nil {
		return nil, err
	}

	// 查询最大 number_sort
	var maxNumberSort float32
	maxQuery := `SELECT COALESCE(MAX(bm.number_sort), 0)
		FROM ` + db.TableBook + ` b
		LEFT JOIN ` + db.TableBookMetadata + ` bm ON bm.` + db.ColBookID + ` = b.` + db.ColID + `
		WHERE b.` + db.ColSeriesID + ` = $1`
	err = r.database.GetContext(ctx, &maxNumberSort, maxQuery, seriesID)
	if err != nil {
		return nil, err
	}

	// 计算统计信息
	booksCount := len(books)
	var booksReadCount, booksUnreadCount, booksInProgressCount int
	var lastReadContinuousNumberSort float32

	for _, book := range books {
		if book.Completed == nil {
			booksUnreadCount++
		} else if *book.Completed {
			booksReadCount++
		} else {
			booksInProgressCount++
		}
	}

	for _, book := range books {
		if book.Completed != nil && *book.Completed {
			lastReadContinuousNumberSort = book.NumberSort
		} else {
			break
		}
	}

	return &repository.TachiyomiReadProgressV2DTO{
		BooksCount:                   booksCount,
		BooksUnreadCount:             booksUnreadCount,
		BooksInProgressCount:         booksInProgressCount,
		BooksReadCount:               booksReadCount,
		LastReadContinuousNumberSort: lastReadContinuousNumberSort,
		MaxNumberSort:                maxNumberSort,
	}, nil
}

// FindProgressByReadList 根据阅读列表查找 Tachiyomi 格式的阅读进度
func (r *ReadProgressDtoRepository) FindProgressByReadList(ctx context.Context, readListID, userID string) (*repository.TachiyomiReadProgressDTO, error) {
	// 查询书籍的索引和阅读状态
	query := `SELECT ROW_NUMBER() OVER (ORDER BY rlb.number) as row_number, rp.` + db.ColReadProgressCompleted + `
		FROM ` + db.TableBook + ` b
		LEFT JOIN ` + db.TableReadProgress + ` rp ON rp.` + db.ColBookID + ` = b.` + db.ColID + ` AND (rp.` + db.ColUserID + ` = $1 OR rp.` + db.ColUserID + ` IS NULL)
		LEFT JOIN ` + db.TableReadListBook + ` rlb ON rlb.` + db.ColBookID + ` = b.` + db.ColID + `
		WHERE rlb.read_list_id = $2
		ORDER BY rlb.number ASC`

	var books []readListBookProgress
	err := r.database.SelectContext(ctx, &books, query, userID, readListID)
	if err != nil {
		return nil, err
	}
	return summarizeReadListProgress(books), nil
}

type readListBookProgress struct {
	RowNumber int   `db:"row_number"`
	Completed *bool `db:"completed"`
}

func (r *ReadProgressDtoRepository) FindVisibleProgressByReadList(ctx context.Context, readListID, userID string, scope model.SearchContext) (*repository.TachiyomiReadProgressDTO, error) {
	if strings.TrimSpace(userID) == "" || scope.UserID != userID {
		return nil, model.ErrAuthorizationUnavailable
	}
	// Use the same gate as detail reads, including the genuine-empty-container contract.
	lists := &ReadListRepositoryImpl{database: r.database}
	if _, err := lists.FindVisibleByID(ctx, readListID, scope); err != nil {
		return nil, err
	}
	clauses, args := appendVisibilityFilter([]string{"rl.id = ?"}, []interface{}{userID, readListID}, "b.library_id", "sm", scope)
	query := `SELECT ROW_NUMBER() OVER (ORDER BY member.number, member.book_id) AS row_number, rp.completed
		FROM readlist rl CROSS JOIN LATERAL (` + readListMembersSQL("rl") + `) member
		JOIN book b ON b.id = member.book_id
		LEFT JOIN series_metadata sm ON sm.series_id = b.series_id
		LEFT JOIN read_progress rp ON rp.book_id = b.id AND rp.user_id = ?
		WHERE ` + visibilityConjunction(clauses) + `
		ORDER BY member.number, member.book_id`
	var books []readListBookProgress
	if err := r.database.SelectContext(ctx, &books, r.database.Rebind(query), args...); err != nil {
		return nil, fmt.Errorf("find visible read list progress: %w", err)
	}
	return summarizeReadListProgress(books), nil
}

func summarizeReadListProgress(books []readListBookProgress) *repository.TachiyomiReadProgressDTO {
	// 计算统计信息
	booksCount := len(books)
	var booksReadCount, booksUnreadCount, booksInProgressCount int
	var lastReadContinuousIndex int

	for _, book := range books {
		if book.Completed == nil {
			booksUnreadCount++
		} else if *book.Completed {
			booksReadCount++
		} else {
			booksInProgressCount++
		}
	}

	for _, book := range books {
		if book.Completed != nil && *book.Completed {
			lastReadContinuousIndex = book.RowNumber
		} else {
			break
		}
	}

	return &repository.TachiyomiReadProgressDTO{
		BooksCount:              booksCount,
		BooksUnreadCount:        booksUnreadCount,
		BooksInProgressCount:    booksInProgressCount,
		BooksReadCount:          booksReadCount,
		LastReadContinuousIndex: lastReadContinuousIndex,
	}
}
