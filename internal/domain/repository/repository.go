package repository

import (
	"context"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// LibraryRepository 图书馆仓库接口
type LibraryRepository interface {
	// Upsert 创建或更新图书馆（有则更新，无则插入）
	Upsert(ctx context.Context, library *model.Library) error

	// Delete 删除图书馆
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找图书馆
	FindByID(ctx context.Context, id string) (*model.Library, error)

	// FindByName 根据名称查找图书馆
	FindByName(ctx context.Context, name string) (*model.Library, error)

	// FindAll 查找所有图书馆
	FindAll(ctx context.Context) ([]*model.Library, error)

	// FindAllByIDs 根据 ID 列表查找图书馆
	FindAllByIDs(ctx context.Context, ids []string) ([]*model.Library, error)

	// ExistsByName 检查名称是否已存在
	ExistsByName(ctx context.Context, name string) (bool, error)

	// Count 统计图书馆数量
	Count(ctx context.Context) (int64, error)

	// DeleteAll 删除所有图书馆
	DeleteAll(ctx context.Context) error
}

// ScanSessionRepository 持久化 library scan session/progress。
type ScanSessionRepository interface {
	Create(ctx context.Context, session *model.ScanSession) error
	Update(ctx context.Context, session *model.ScanSession) error
	FindByID(ctx context.Context, id string) (*model.ScanSession, error)
}

// SeriesRepository 系列仓库接口
type SeriesRepository interface {
	// Upsert 创建或更新系列（有则更新，无则插入）
	Upsert(ctx context.Context, series *model.Series) error

	// UpdateWithModifiedTime 更新系列，可选控制是否更新修改时间
	UpdateWithModifiedTime(ctx context.Context, series *model.Series, updateModifiedTime bool) error

	// Delete 删除系列
	Delete(ctx context.Context, id string) error

	// DeleteByIDs 批量删除系列
	DeleteByIDs(ctx context.Context, ids []string) error

	// DeleteAll 删除所有系列
	DeleteAll(ctx context.Context) error

	// FindByID 根据 ID 查找系列
	FindByID(ctx context.Context, id string) (*model.Series, error)

	// FindByLibraryID 根据图书馆 ID 查找系列（分页）
	FindByLibraryID(ctx context.Context, libraryID string, page, size int) ([]*model.Series, int64, error)

	// FindByURL 根据 URL 查找系列
	FindByURL(ctx context.Context, url string) (*model.Series, error)
	// FindAllByURLs 根据 URL 列表批量查找系列
	FindAllByURLs(ctx context.Context, urls []string) ([]*model.Series, error)

	// UpdateBatch 批量更新系列
	UpdateBatch(ctx context.Context, series []*model.Series) error

	// FindNotDeletedByLibraryIDAndURL 根据图书馆 ID 和 URL 查找未删除的系列
	FindNotDeletedByLibraryIDAndURL(ctx context.Context, libraryID string, url string) (*model.Series, error)

	// FindAllByIDs 根据 ID 列表查找系列
	FindAllByIDs(ctx context.Context, ids []string) ([]*model.Series, error)

	// FindAll 查找所有系列
	FindAll(ctx context.Context) ([]*model.Series, error)

	// FindAllByLibraryIDNoPaging 根据图书馆 ID 查找所有系列（不分页）
	FindAllByLibraryIDNoPaging(ctx context.Context, libraryID string) ([]*model.Series, error)

	// FindAllNotDeletedByLibraryIDAndURLNotIn 查找图书馆中未删除且 URL 不在给定列表中的系列
	FindAllNotDeletedByLibraryIDAndURLNotIn(ctx context.Context, libraryID string, urls []string) ([]*model.Series, error)

	// FindAllByTitleContaining 根据标题模糊搜索系列
	FindAllByTitleContaining(ctx context.Context, title string) ([]*model.Series, error)

	// GetLibraryID 获取系列所属的图书馆 ID
	GetLibraryID(ctx context.Context, seriesID string) (string, error)

	// FindAllIDsByLibraryID 获取图书馆下所有系列的 ID
	FindAllIDsByLibraryID(ctx context.Context, libraryID string) ([]string, error)

	// Search 搜索系列
	Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Series, int64, error)

	// CountByLibraryID 统计图书馆下的系列数量
	CountByLibraryID(ctx context.Context, libraryID string) (int64, error)

	// Count 统计所有系列数量
	Count(ctx context.Context) (int64, error)

	// CountGroupedByLibraryID 按图书馆分组统计系列数量
	CountGroupedByLibraryID(ctx context.Context) (map[string]int, error)

	// SoftDelete 软删除系列
	SoftDelete(ctx context.Context, id string) error

	// Restore 恢复软删除的系列
	Restore(ctx context.Context, id string) error

	// FindAllSoftDeletedByLibraryID 查找图书馆中软删除的系列
	FindAllSoftDeletedByLibraryID(ctx context.Context, libraryID string) ([]*model.Series, error)

	// SyncBookCount 同步更新系列的 book_count 字段（基于未删除的书籍数量）
	SyncBookCount(ctx context.Context, seriesID string) error
}

// SeriesMetadataRepository 系列元数据仓库接口
type SeriesMetadataRepository interface {
	// Upsert 创建或更新系列元数据（有则更新，无则插入）
	Upsert(ctx context.Context, metadata *model.SeriesMetadata) error

	// FindBySeriesID 根据系列 ID 查找元数据
	FindBySeriesID(ctx context.Context, seriesID string) (*model.SeriesMetadata, error)

	// FindBySeriesIDs 根据系列 ID 列表批量查找元数据
	FindBySeriesIDs(ctx context.Context, seriesIDs []string) ([]*model.SeriesMetadata, error)

	// Delete 删除系列元数据
	Delete(ctx context.Context, seriesID string) error

	// DeleteBySeriesIDs 批量删除系列元数据
	DeleteBySeriesIDs(ctx context.Context, seriesIDs []string) error

	// Count 统计元数据数量
	Count(ctx context.Context) (int64, error)
}

// BookRepository 书籍仓库接口
type BookRepository interface {
	// Upsert 创建或更新书籍（有则更新，无则插入）
	Upsert(ctx context.Context, book *model.Book) error

	// Count 统计书籍数量
	Count(ctx context.Context) (int64, error)

	// CountByLibraryID 统计图书馆下的书籍数量
	CountByLibraryID(ctx context.Context, libraryID string) (int64, error)

	// CountBySeriesID 统计系列下的书籍数量
	CountBySeriesID(ctx context.Context, seriesID string) (int64, error)

	// CountGroupedByLibraryID 按图书馆分组统计书籍数量
	CountGroupedByLibraryID(ctx context.Context) (map[string]int, error)

	// CountGroupedBySeriesID 按系列分组统计书籍数量
	CountGroupedBySeriesID(ctx context.Context) (map[string]int, error)

	// Delete 删除书籍
	Delete(ctx context.Context, id string) error

	// DeleteAll 删除所有书籍
	DeleteAll(ctx context.Context) error

	// DeleteByIDs 批量删除书籍
	DeleteByIDs(ctx context.Context, ids []string) error

	// FindAll 查找所有书籍
	FindAll(ctx context.Context) ([]*model.Book, error)

	// FindAllByFileHash 根据文件哈希查找所有书籍（可能有重复哈希）
	FindAllByFileHash(ctx context.Context, fileHash string) ([]*model.Book, error)

	// FindAllByHashKoreader 根据 KOReader partial MD5 哈希查找所有书籍（可能有重复哈希）
	FindAllByHashKoreader(ctx context.Context, hashKoreader string) ([]*model.Book, error)

	// FindAllByIDs 根据 ID 列表查找书籍
	FindAllByIDs(ctx context.Context, ids []string) ([]*model.Book, error)

	// FindAllByLibraryIDNoPaging 根据图书馆 ID 查找所有书籍（不分页）
	FindAllByLibraryIDNoPaging(ctx context.Context, libraryID string) ([]*model.Book, error)

	// FindActiveByLibraryIDNotSeenInScan 查找本次成功 scan 未见的 active 书籍
	FindActiveByLibraryIDNotSeenInScan(ctx context.Context, libraryID string, scanID string) ([]*model.Book, error)

	// FindAllBySeriesID 根据系列 ID 查找所有书籍
	FindAllBySeriesID(ctx context.Context, seriesID string) ([]*model.Book, error)

	// FindAllByURLs 根据 URL 列表批量查找书籍
	FindAllByURLs(ctx context.Context, urls []string) ([]*model.Book, error)

	// FindAllIDsByLibraryID 获取图书馆下所有书籍的 ID
	FindAllIDsByLibraryID(ctx context.Context, libraryID string) ([]string, error)

	// FindAllIDsBySeriesID 获取系列下所有书籍的 ID
	FindAllIDsBySeriesID(ctx context.Context, seriesID string) ([]string, error)

	// GetSeriesBookCounts 批量获取系列的书籍数量（仅统计未删除的书籍）
	GetSeriesBookCounts(ctx context.Context, seriesIDs []string) (map[string]int, error)

	// FindAllNotDeletedByLibraryIDAndURLNotIn 查找图书馆中未删除且 URL 不在给定列表中的书籍
	FindAllNotDeletedByLibraryIDAndURLNotIn(ctx context.Context, libraryID string, urls []string) ([]*model.Book, error)

	// FindAllSoftDeletedByLibraryID 查找图书馆中软删除的书籍
	// 应排除 file_delete_status 为 PENDING/FAILED 的行（物理删除未完成）
	FindAllSoftDeletedByLibraryID(ctx context.Context, libraryID string) ([]*model.Book, error)

	// HasInFlightFileDeletionBySeriesID 系列下是否仍有 PENDING/FAILED 物理删除
	HasInFlightFileDeletionBySeriesID(ctx context.Context, seriesID string) (bool, error)

	// FindIDsForPendingFileDeletion 查找需要补偿物理删除任务的书籍 ID
	FindIDsForPendingFileDeletion(ctx context.Context) ([]string, error)

	// FindByFileHash 根据文件哈希查找书籍
	FindByFileHash(ctx context.Context, fileHash string) (*model.Book, error)

	// FindByID 根据 ID 查找书籍
	FindByID(ctx context.Context, id string) (*model.Book, error)

	// FindByLibraryID 根据图书馆 ID 查找书籍
	FindByLibraryID(ctx context.Context, libraryID string, page, size int) ([]*model.Book, int64, error)

	// FindBySeriesID 根据系列 ID 查找书籍
	FindBySeriesID(ctx context.Context, seriesID string, page, size int) ([]*model.Book, int64, error)

	// FindByURL 根据 URL 查找书籍
	FindByURL(ctx context.Context, url string) (*model.Book, error)

	// FindFirstIDInSeries 查找系列中的第一本书 ID（按 number 排序）
	FindFirstIDInSeries(ctx context.Context, seriesID string) (string, error)

	// FindFirstUnreadIDInSeries 查找系列中首个未读书籍 ID
	// 未读定义：没有阅读进度记录 或 completed = false
	FindFirstUnreadIDInSeries(ctx context.Context, seriesID, userID string) (string, error)

	// FindLastIDInSeries 查找系列中的最后一本书 ID（按 number 排序）
	FindLastIDInSeries(ctx context.Context, seriesID string) (string, error)

	// GetLibraryID 获取书籍所属的图书馆 ID
	GetLibraryID(ctx context.Context, bookID string) (string, error)

	// GetSeriesID 获取书籍所属的系列 ID
	GetSeriesID(ctx context.Context, bookID string) (string, error)

	// Restore 恢复软删除的书籍
	Restore(ctx context.Context, id string) error

	// Search 搜索书籍
	Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Book, int64, error)

	// SoftDelete 软删除书籍
	SoftDelete(ctx context.Context, id string) error

	// SoftDeleteByIDs 批量软删除书籍
	SoftDeleteByIDs(ctx context.Context, ids []string) error

	// SoftDeleteBySeriesID 批量软删除系列下的所有书籍
	SoftDeleteBySeriesID(ctx context.Context, seriesID string) error

	// MarkFileDeletionRequested 标记用户请求物理删除书籍文件
	MarkFileDeletionRequested(ctx context.Context, id string, requestedAt time.Time) error

	// MarkFileDeletionCompleted 标记书籍文件物理删除已完成
	MarkFileDeletionCompleted(ctx context.Context, id string, completedAt time.Time) error

	// MarkFileDeletionFailed 标记书籍文件物理删除失败
	MarkFileDeletionFailed(ctx context.Context, id string, message string) error

	// SumFileSize 统计所有书籍文件大小
	SumFileSize(ctx context.Context) (int64, error)

	// UpsertBatch 批量更新书籍
	UpsertBatch(ctx context.Context, books []*model.Book) error

	// UpdateScanNumberingBatch updates only derived names/numbers of active books.
	// Concurrent physical deletion requests must retain their state and timestamps.
	UpdateScanNumberingBatch(ctx context.Context, books []*model.Book) error

	// MarkSeenByScanID 批量标记书籍已被某次 scan 看到
	MarkSeenByScanID(ctx context.Context, ids []string, scanID string) error

	// UpsertWithModifiedTime 更新书籍，可选控制是否更新修改时间
	UpsertWithModifiedTime(ctx context.Context, book *model.Book, updateModifiedTime bool) error
}

// BookMetadataRepository 书籍元数据仓库接口
type BookMetadataRepository interface {
	// EnsureDefaults 创建缺失的默认元数据；既有记录及其时间戳保持不变。
	EnsureDefaults(ctx context.Context, metadata *model.BookMetadata) error

	// EnsureDefaultsBatch 批量补齐缺失的默认元数据，不修改既有记录。
	EnsureDefaultsBatch(ctx context.Context, metadatas []*model.BookMetadata) error

	// UpdateAutoNumberingBatch 仅更新未锁定且有变化的 number/number_sort；不创建缺失记录。
	UpdateAutoNumberingBatch(ctx context.Context, metadatas []*model.BookMetadata) error

	// Upsert 创建或更新书籍元数据（有则更新，无则插入）
	Upsert(ctx context.Context, metadata *model.BookMetadata) error

	// UpsertBatch 批量创建或更新书籍元数据
	UpsertBatch(ctx context.Context, metadatas []*model.BookMetadata) error

	// FindByBookID 根据书籍 ID 查找元数据
	FindByBookID(ctx context.Context, bookID string) (*model.BookMetadata, error)

	// Delete 删除书籍元数据
	Delete(ctx context.Context, bookID string) error

	// FindAllByBookIDs 根据书籍 ID 列表查找元数据 (补齐)
	FindAllByBookIDs(ctx context.Context, bookIDs []string) ([]*model.BookMetadata, error)

	// DeleteByBookIDs 批量删除书籍元数据 (补齐)
	DeleteByBookIDs(ctx context.Context, bookIDs []string) error

	// Count 统计元数据数量 (补齐)
	Count(ctx context.Context) (int64, error)
}

// MediaRepository 媒体仓库接口
type MediaRepository interface {
	// Upsert 创建或更新媒体信息（有则更新，无则插入）
	Upsert(ctx context.Context, media *model.Media) error

	// UpsertBatch 批量创建或更新媒体信息
	UpsertBatch(ctx context.Context, medias []*model.Media) error

	// FindByBookID 根据书籍 ID 查找媒体信息
	FindByBookID(ctx context.Context, bookID string) (*model.Media, error)

	// FindAllByBookIDs 根据书籍 ID 列表查找媒体信息 (补齐)
	FindAllByBookIDs(ctx context.Context, bookIDs []string) ([]*model.Media, error)

	// FindMediaTypesByBookIDs returns only media type by book ID for provider selection.
	FindMediaTypesByBookIDs(ctx context.Context, bookIDs []string) (map[string]string, error)

	// Delete 删除媒体信息
	Delete(ctx context.Context, bookID string) error

	// DeleteByBookIDs 批量删除媒体信息 (补齐)
	DeleteByBookIDs(ctx context.Context, bookIDs []string) error

	// FindByStatus 根据状态查找媒体
	FindByStatus(ctx context.Context, status model.MediaStatus) ([]*model.Media, error)

	// FindByLibraryIDAndStatus 查询指定图书馆和状态的 Media
	FindByLibraryIDAndStatus(ctx context.Context, libraryID string, statuses []model.MediaStatus) ([]*model.Media, error)

	// FindSuspiciousReadyByLibraryID 查询 READY 但疑似未完成分析的 Media
	// 条件：media_type 为空或 page_count <= 0
	FindSuspiciousReadyByLibraryID(ctx context.Context, libraryID string) ([]*model.Media, error)

	// UpdateStatusByLibraryID 批量更新指定图书馆的 Media 状态
	UpdateStatusByLibraryID(ctx context.Context, libraryID string, status model.MediaStatus) error

	// Count 统计媒体数量 (补齐)
	Count(ctx context.Context) (int64, error)
}

// BookMetadataAggregationRepository 书籍元数据聚合仓库接口
type BookMetadataAggregationRepository interface {
	// FindBySeriesID 根据系列 ID 查找聚合元数据
	FindBySeriesID(ctx context.Context, seriesID string) (*model.BookMetadataAggregation, error)

	// FindBySeriesIDs 根据系列 ID 列表批量查找聚合元数据
	FindBySeriesIDs(ctx context.Context, seriesIDs []string) ([]*model.BookMetadataAggregation, error)

	// Upsert 创建或更新聚合元数据（有则更新，无则插入）
	Upsert(ctx context.Context, aggregation *model.BookMetadataAggregation) error

	// Delete 删除聚合元数据
	Delete(ctx context.Context, seriesID string) error

	// DeleteBySeriesIDs 批量删除聚合元数据
	DeleteBySeriesIDs(ctx context.Context, seriesIDs []string) error

	// Count 统计聚合元数据数量
	Count(ctx context.Context) (int64, error)
}
