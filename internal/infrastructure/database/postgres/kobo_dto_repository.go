package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// koboDtoRepository Kobo DTO 仓库实现
type koboDtoRepository struct {
	db *database.DB
}

// NewKoboDtoRepository 创建 Kobo DTO 仓库实例
func NewKoboDtoRepository(db *database.DB) repository.KoboDtoRepository {
	return &koboDtoRepository{db: db}
}

// bookMetadataRecord 查询结果记录
type bookMetadataRecord struct {
	BookID          string     `db:"book_id"`
	FileSize        int64      `db:"file_size"`
	OneShot         bool       `db:"one_shot"`
	Title           string     `db:"title"`
	Number          string     `db:"number"`
	NumberSort      float64    `db:"number_sort"`
	ISBN            string     `db:"isbn"`
	Summary         string     `db:"summary"`
	ReleaseDate     *time.Time `db:"release_date"`
	CreatedAt       time.Time  `db:"created_at"`
	Authors         []byte     `db:"authors"`
	SeriesID        string     `db:"series_id"`
	SeriesTitle     string     `db:"series_title"`
	SeriesPublisher string     `db:"series_publisher"`
	SeriesLanguage  string     `db:"series_language"`
	EpubIsKepub     bool       `db:"epub_is_kepub"`
	ThumbnailID     *string    `db:"thumbnail_id"`
}

// FindBookMetadataByIDs 根据书籍 ID 列表查询 Kobo 书籍元数据
func (r *koboDtoRepository) FindBookMetadataByIDs(ctx context.Context, bookIDs []string) ([]model.KoboBookMetadataDto, error) {
	if len(bookIDs) == 0 {
		return []model.KoboBookMetadataDto{}, nil
	}

	query, args, err := sqlx.In(`
		SELECT
			b.id as book_id,
			b.file_size,
			b.one_shot,
			d.title,
			d.number,
			d.number_sort,
			d.isbn,
			d.summary,
			d.release_date,
			d.created_at,
			d.authors,
			sm.series_id,
			sm.title as series_title,
			sm.publisher as series_publisher,
			sm.language as series_language,
			m.epub_is_kepub,
			tb.id as thumbnail_id
		FROM book b
		LEFT JOIN book_metadata d ON b.id = d.book_id
		LEFT JOIN series_metadata sm ON b.series_id = sm.series_id
		LEFT JOIN media m ON b.id = m.book_id
		LEFT JOIN thumbnail_book tb ON b.id = tb.book_id AND tb.selected = true
		WHERE b.id IN (?)
	`, bookIDs)
	if err != nil {
		return nil, err
	}

	query = r.db.Rebind(query)
	var records []bookMetadataRecord
	if err := r.db.SelectContext(ctx, &records, query, args...); err != nil {
		return nil, err
	}

	result := make([]model.KoboBookMetadataDto, len(records))
	for i, rec := range records {
		result[i] = r.toDto(&rec)
	}

	return result, nil
}

// toDto 将查询记录转换为 DTO
func (r *koboDtoRepository) toDto(rec *bookMetadataRecord) model.KoboBookMetadataDto {
	// 从 JSONB 解析作者
	var authors []model.Author
	if len(rec.Authors) > 0 {
		_ = json.Unmarshal(rec.Authors, &authors)
	}

	// 构建 Contributors
	contributors := make([]string, 0, len(authors))
	contributorRoles := make([]model.KoboContributor, 0, len(authors))
	for _, a := range authors {
		if a.Name != "" {
			contributors = append(contributors, a.Name)
			contributorRoles = append(contributorRoles, model.KoboContributor{Name: a.Name})
		}
	}

	// 处理 Description
	var description *string
	if rec.Summary != "" {
		description = &rec.Summary
	} else {
		// Kobo 需要非空值
		blank := " "
		description = &blank
	}

	// 处理 Language
	language := rec.SeriesLanguage
	if len(language) > 2 {
		language = language[:2]
	}
	if language == "" {
		language = "en"
	}

	// 处理 Publication Date
	var publicationDate *time.Time
	if rec.ReleaseDate != nil {
		publicationDate = rec.ReleaseDate
	} else {
		publicationDate = &rec.CreatedAt
	}

	// 构建 Series
	var series *model.KoboSeries
	if !rec.OneShot {
		numberFloat := rec.NumberSort
		series = &model.KoboSeries{
			ID:          rec.SeriesID,
			Name:        rec.SeriesTitle,
			Number:      rec.Number,
			NumberFloat: &numberFloat,
		}
	}

	// 构建 Publisher
	var publisher *model.KoboPublisher
	if rec.SeriesPublisher != "" {
		publisher = &model.KoboPublisher{Name: rec.SeriesPublisher}
	}

	// 处理 ISBN
	var isbn *string
	if rec.ISBN != "" {
		isbn = &rec.ISBN
	}

	return model.KoboBookMetadataDto{
		Categories:       []string{model.KoboDummyID},
		ContributorRoles: contributorRoles,
		Contributors:     contributors,
		CoverImageID:     rec.ThumbnailID,
		CrossRevisionID:  rec.BookID,
		CurrentDisplayPrice: model.KoboAmount{
			CurrencyCode: "USD",
			TotalAmount:  0,
		},
		CurrentLovePrice: model.KoboAmount{
			TotalAmount: 0,
		},
		Description:       description,
		DownloadUrls:      []model.KoboDownloadUrl{},
		EntitlementID:     rec.BookID,
		ExternalIDs:       []string{},
		Genre:             model.KoboDummyID,
		IsEligibleForLove: false,
		IsInternetArchive: false,
		IsPreOrder:        false,
		IsSocialEnabled:   true,
		ISBN:              isbn,
		Language:          language,
		Pronunciations:    map[string]string{},
		PublicationDate:   publicationDate,
		Publisher:         publisher,
		RevisionID:        rec.BookID,
		Series:            series,
		Title:             rec.Title,
		WorkID:            rec.BookID,
		IsKepub:           rec.EpubIsKepub,
		IsPrePaginated:    false, // 简化处理，实际需要从 MediaExtension 读取
		FileSize:          rec.FileSize,
	}
}
