package repository

import (
	"context"
	"errors"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ThumbnailBookRepository 书籍缩略图仓库接口
type ThumbnailBookRepository interface {
	// Create 创建缩略图
	Create(ctx context.Context, thumbnail *model.ThumbnailBook) error

	// Delete 删除缩略图
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找缩略图
	FindByID(ctx context.Context, id string) (*model.ThumbnailBook, error)

	// FindByBookID 根据书籍 ID 查找缩略图列表
	FindByBookID(ctx context.Context, bookID string) ([]*model.ThumbnailBook, error)

	// FindSelectedByBookID 查找书籍选中的缩略图
	FindSelectedByBookID(ctx context.Context, bookID string) (*model.ThumbnailBook, error)

	// SetSelected 设置选中的缩略图
	SetSelected(ctx context.Context, bookID, thumbnailID string) error

	// DeleteByBookID 删除书籍的所有缩略图
	DeleteByBookID(ctx context.Context, bookID string) error

	// DeleteByBookIDs 批量删除书籍的所有缩略图
	DeleteByBookIDs(ctx context.Context, bookIDs []string) error
}

// ThumbnailSeriesRepository 系列缩略图仓库接口
type ThumbnailSeriesRepository interface {
	// Create 创建缩略图
	Create(ctx context.Context, thumbnail *model.ThumbnailSeries) error

	// Delete 删除缩略图
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找缩略图
	FindByID(ctx context.Context, id string) (*model.ThumbnailSeries, error)

	// FindBySeriesID 根据系列 ID 查找缩略图列表
	FindBySeriesID(ctx context.Context, seriesID string) ([]*model.ThumbnailSeries, error)

	// FindSelectedBySeriesID 查找系列选中的缩略图
	FindSelectedBySeriesID(ctx context.Context, seriesID string) (*model.ThumbnailSeries, error)

	// SetSelected 设置选中的缩略图
	SetSelected(ctx context.Context, seriesID, thumbnailID string) error

	// DeleteBySeriesID 删除系列的所有缩略图
	DeleteBySeriesID(ctx context.Context, seriesID string) error
}

// ThumbnailCollectionRepository 合集缩略图仓库接口
type ThumbnailCollectionRepository interface {
	// Create 创建缩略图
	Create(ctx context.Context, thumbnail *model.ThumbnailCollection) error

	// Delete 删除缩略图
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找缩略图
	FindByID(ctx context.Context, id string) (*model.ThumbnailCollection, error)

	// FindByCollectionID 根据合集 ID 查找缩略图列表
	FindByCollectionID(ctx context.Context, collectionID string) ([]*model.ThumbnailCollection, error)

	// FindSelectedByCollectionID 根据合集 ID 查找选中的缩略图
	FindSelectedByCollectionID(ctx context.Context, collectionID string) (*model.ThumbnailCollection, error)

	// SetSelected 设置选中的缩略图
	SetSelected(ctx context.Context, collectionID, thumbnailID string) error

	// DeleteByCollectionID 删除合集的所有缩略图
	DeleteByCollectionID(ctx context.Context, collectionID string) error
}

// ThumbnailReadListRepository 阅读列表缩略图仓库接口
type ThumbnailReadListRepository interface {
	// Create 创建缩略图
	Create(ctx context.Context, thumbnail *model.ThumbnailReadList) error

	// Delete 删除缩略图
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找缩略图
	FindByID(ctx context.Context, id string) (*model.ThumbnailReadList, error)

	// FindByReadListID 根据阅读列表 ID 查找缩略图列表
	FindByReadListID(ctx context.Context, readListID string) ([]*model.ThumbnailReadList, error)

	// FindSelectedByReadListID 根据阅读列表 ID 查找选中的缩略图
	FindSelectedByReadListID(ctx context.Context, readListID string) (*model.ThumbnailReadList, error)

	// SetSelected 设置选中的缩略图
	SetSelected(ctx context.Context, readListID, thumbnailID string) error

	// DeleteByReadListID 删除阅读列表的所有缩略图
	DeleteByReadListID(ctx context.Context, readListID string) error
}

// PageHashSort 页面哈希查询排序条款
type PageHashSort struct {
	Property   string
	Descending bool
}

// PageHashRepository 页面哈希仓库接口
// 对齐上游：match/unknown 不物化，从 media.pages（bytea jsonb）即时聚合；
// 仅 known 与 known 缩略图持久化。
type PageHashRepository interface {
	// CreateKnown 创建已知哈希
	CreateKnown(ctx context.Context, hash *model.PageHashKnown) error

	// UpdateKnown 更新已知哈希（action/size/delete_count/last_modified）
	UpdateKnown(ctx context.Context, hash *model.PageHashKnown) error

	// DeleteKnown 删除已知哈希
	DeleteKnown(ctx context.Context, hash string) error

	// FindKnownByHash 根据哈希查找已知哈希
	FindKnownByHash(ctx context.Context, hash string) (*model.PageHashKnown, error)

	// FindAllKnown 查找已知哈希，actions 为空时不过滤；page 为 1 基
	FindAllKnown(ctx context.Context, actions []model.PageHashAction, sorts []PageHashSort, page, size int) ([]*model.PageHashKnown, int64, error)

	// FindAllUnknown 即时聚合未知重复哈希（同 hash 匹配行数 > 1 且不在 known 表）；page 为 1 基
	FindAllUnknown(ctx context.Context, sorts []PageHashSort, page, size int) ([]*model.PageHashUnknown, int64, error)

	// FindMatchesByHash 即时查询指定哈希的全部匹配页；page 为 1 基
	FindMatchesByHash(ctx context.Context, hash string, sorts []PageHashSort, page, size int) ([]*model.PageHashMatch, int64, error)

	// GetKnownThumbnail 获取已知哈希的缩略图，不存在返回 nil, nil
	GetKnownThumbnail(ctx context.Context, hash string) ([]byte, error)

	// UpsertKnownThumbnail 存储已知哈希的缩略图
	UpsertKnownThumbnail(ctx context.Context, hash string, thumbnail []byte) error

	// IncrementDeleteCount 按删除页数累加已知哈希的 delete_count（不存在则忽略）
	IncrementDeleteCount(ctx context.Context, hash string, count int) error
}

// TaskRepository 任务仓库接口
type TaskRepository interface {
	// Create 创建任务
	Create(ctx context.Context, task *model.Task) error

	// CreateBatch 批量创建任务
	CreateBatch(ctx context.Context, tasks []*model.Task) error

	// Update 更新任务
	Update(ctx context.Context, task *model.Task) error

	// Delete 删除任务
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找任务
	FindByID(ctx context.Context, id string) (*model.Task, error)

	// FindPending 查找待处理任务
	FindPending(ctx context.Context, limit int) ([]*model.Task, error)

	// FindByStatus 根据状态查找任务
	FindByStatus(ctx context.Context, status model.TaskStatus) ([]*model.Task, error)

	// FindByGroupID 根据组 ID 查找任务
	FindByGroupID(ctx context.Context, groupID string) ([]*model.Task, error)

	// CountByStatus 统计各状态任务数量
	CountByStatus(ctx context.Context) (map[model.TaskStatus]int64, error)

	// CountByType 统计各类型任务数量
	CountByType(ctx context.Context) (map[string]int64, error)

	// DeleteCompleted 删除已完成的任务
	DeleteCompleted(ctx context.Context) (int64, error)

	// DeleteAllWithoutOwner 删除所有未分配的任务(通常是Pending状态)
	DeleteAllWithoutOwner(ctx context.Context) (int64, error)

	// =============================================
	// 横向扩展支持方法
	// =============================================

	// ClaimPending 原子性领取待处理任务（使用 FOR UPDATE SKIP LOCKED）
	// 将任务状态更新为 RUNNING 并设置 owner_id, started_at, last_heartbeat
	ClaimPending(ctx context.Context, ownerID string, limit int) ([]*model.Task, error)

	// HeartbeatLeases returns exactly the attempts that were renewed.
	HeartbeatLeases(ctx context.Context, leases []model.TaskLease) ([]model.TaskLease, error)

	// FinishLeased and ReleaseLeased report false when the attempt lost its lease.
	FinishLeased(ctx context.Context, lease model.TaskLease, status model.TaskStatus, message string) (bool, error)
	ReleaseLeased(ctx context.Context, lease model.TaskLease) (bool, error)
	CancelPending(ctx context.Context, id string) (bool, error)

	// RecoverStale 回收超时的任务（心跳超时认为实例已崩溃）
	// 将超时的 RUNNING 任务状态重置为 PENDING
	RecoverStale(ctx context.Context, timeout time.Duration) (int64, error)
}

// SidecarRepository 边车文件仓库接口（使用 SidecarStored 存储到数据库）
type SidecarRepository interface {
	// Upsert 创建或更新边车文件
	Upsert(ctx context.Context, sidecar *model.SidecarStored) error

	// Delete 删除边车文件（按 URL）
	Delete(ctx context.Context, url string) error

	// FindByURL 根据 URL 查找边车文件
	FindByURL(ctx context.Context, url string) (*model.SidecarStored, error)

	// FindByParentURL 根据父 URL 查找边车文件
	FindByParentURL(ctx context.Context, parentURL string) ([]*model.SidecarStored, error)

	// FindByLibraryID 根据图书馆 ID 查找边车文件
	FindByLibraryID(ctx context.Context, libraryID string) ([]*model.SidecarStored, error)

	// DeleteByLibraryID 删除图书馆的所有边车文件
	DeleteByLibraryID(ctx context.Context, libraryID string) error

	// Count 统计边车文件数量
	Count(ctx context.Context) (int64, error)
}

// AuthenticationActivityRepository 认证活动仓库接口
type AuthenticationActivityRepository interface {
	// Create 创建认证活动
	Create(ctx context.Context, activity *model.AuthenticationActivity) error

	// FindByUserID 根据用户 ID 查找认证活动
	FindByUserID(ctx context.Context, userID string, page, size int) ([]*model.AuthenticationActivity, int64, error)

	// FindLatestByUserID 查找用户最新的认证活动
	FindLatestByUserID(ctx context.Context, userID string) (*model.AuthenticationActivity, error)

	// FindAll 分页查找所有认证活动
	FindAll(ctx context.Context, page, size int) ([]*model.AuthenticationActivity, int64, error)

	// FindRecent 查找最近的认证活动
	FindRecent(ctx context.Context, limit int) ([]*model.AuthenticationActivity, error)

	// DeleteOlderThan 删除指定时间之前的活动
	DeleteOlderThan(ctx context.Context, days int) (int64, error)
}

// SyncPointRepository 同步点仓库接口
type SyncPointRepository interface {
	// Create 创建同步点
	Create(ctx context.Context, syncPoint *model.SyncPoint) error

	// FindByID 根据 ID 查找同步点
	FindByID(ctx context.Context, id string) (*model.SyncPoint, error)

	// FindByUserID 根据用户 ID 查找同步点
	FindByUserID(ctx context.Context, userID string) ([]*model.SyncPoint, error)

	// FindLatestByUserID 查找用户的最新同步点
	FindLatestByUserID(ctx context.Context, userID string) (*model.SyncPoint, error)

	// DeleteByUserID 删除用户的所有同步点
	DeleteByUserID(ctx context.Context, userID string) error

	// Delete 删除单个同步点
	Delete(ctx context.Context, id string) error
}

// HistoricalEventRepository 历史事件仓库接口
type HistoricalEventRepository interface {
	// Create 创建历史事件
	Create(ctx context.Context, event *model.HistoricalEvent) error

	// FindByBookID 根据书籍 ID 查找历史事件
	FindByBookID(ctx context.Context, bookID string) ([]*model.HistoricalEvent, error)

	// FindBySeriesID 根据系列 ID 查找历史事件
	FindBySeriesID(ctx context.Context, seriesID string) ([]*model.HistoricalEvent, error)

	// FindRecent 查找最近的历史事件
	FindRecent(ctx context.Context, limit int) ([]*model.HistoricalEvent, error)
}

// ReferentialRepository 引用数据仓库接口
// 用于聚合查询作者、标签、出版商、语言、年龄分级等参考数据
type ReferentialRepository interface {
	// Authors 相关方法

	// FindAllAuthors 查找所有作者（支持搜索和过滤）
	FindAllAuthors(ctx context.Context, search string, role string, libraryIDs []string, page, size int) ([]model.Author, int64, error)

	// FindAllAuthorsByLibrary 根据图书馆查找作者
	FindAllAuthorsByLibrary(ctx context.Context, search string, libraryID string, libraryIDs []string) ([]model.Author, error)

	// FindAllAuthorsByCollection 根据合集查找作者
	FindAllAuthorsByCollection(ctx context.Context, search string, collectionID string, libraryIDs []string) ([]model.Author, error)

	// FindAllAuthorsBySeries 根据系列查找作者
	FindAllAuthorsBySeries(ctx context.Context, search string, seriesID string, libraryIDs []string) ([]model.Author, error)

	// FindAllAuthorsByReadList 根据阅读列表查找作者
	FindAllAuthorsByReadList(ctx context.Context, search string, role string, readListID string, libraryIDs []string, page, size int) ([]model.Author, int64, error)

	// FindAllAuthorNames 查找所有作者名称
	FindAllAuthorNames(ctx context.Context, search string, libraryIDs []string) ([]string, error)

	// FindAllAuthorRoles 查找所有作者角色
	FindAllAuthorRoles(ctx context.Context, libraryIDs []string) ([]string, error)

	// Genres 相关方法

	// FindAllGenres 查找所有类型
	FindAllGenres(ctx context.Context, libraryIDs []string) ([]string, error)

	// FindAllGenresByLibraries 根据图书馆查找类型
	FindAllGenresByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error)

	// FindAllGenresByCollection 根据合集查找类型
	FindAllGenresByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error)

	// Tags 相关方法

	// FindAllSeriesAndBookTags 查找所有系列和书籍标签
	FindAllSeriesAndBookTags(ctx context.Context, libraryIDs []string) ([]string, error)

	// FindAllSeriesAndBookTagsByLibraries 根据图书馆查找标签
	FindAllSeriesAndBookTagsByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error)

	// FindAllSeriesAndBookTagsByCollection 根据合集查找标签
	FindAllSeriesAndBookTagsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error)

	// FindAllSeriesTags 查找所有系列标签
	FindAllSeriesTags(ctx context.Context, libraryIDs []string) ([]string, error)

	// FindAllSeriesTagsByLibrary 根据图书馆查找系列标签
	FindAllSeriesTagsByLibrary(ctx context.Context, libraryID string, libraryIDs []string) ([]string, error)

	// FindAllSeriesTagsByCollection 根据合集查找系列标签
	FindAllSeriesTagsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error)

	// FindAllBookTags 查找所有书籍标签
	FindAllBookTags(ctx context.Context, libraryIDs []string) ([]string, error)

	// FindAllBookTagsBySeries 根据系列查找书籍标签
	FindAllBookTagsBySeries(ctx context.Context, seriesID string, libraryIDs []string) ([]string, error)

	// FindAllBookTagsByReadList 根据阅读列表查找书籍标签
	FindAllBookTagsByReadList(ctx context.Context, readListID string, libraryIDs []string) ([]string, error)

	// Languages 相关方法

	// FindAllLanguages 查找所有语言
	FindAllLanguages(ctx context.Context, libraryIDs []string) ([]string, error)

	// FindAllLanguagesByLibraries 根据图书馆查找语言
	FindAllLanguagesByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error)

	// FindAllLanguagesByCollection 根据合集查找语言
	FindAllLanguagesByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error)

	// Publishers 相关方法

	// FindAllPublishers 查找所有出版商
	FindAllPublishers(ctx context.Context, libraryIDs []string) ([]string, error)

	// FindAllPublishersPaged 分页查找所有出版商
	FindAllPublishersPaged(ctx context.Context, libraryIDs []string, page, size int) ([]string, int64, error)

	// FindAllPublishersByLibraries 根据图书馆查找出版商
	FindAllPublishersByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error)

	// FindAllPublishersByCollection 根据合集查找出版商
	FindAllPublishersByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error)

	// AgeRatings 相关方法

	// FindAllAgeRatings 查找所有年龄分级
	FindAllAgeRatings(ctx context.Context, libraryIDs []string) ([]*int, error)

	// FindAllAgeRatingsByLibraries 根据图书馆查找年龄分级
	FindAllAgeRatingsByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]*int, error)

	// FindAllAgeRatingsByCollection 根据合集查找年龄分级
	FindAllAgeRatingsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]*int, error)

	// SharingLabels 相关方法

	// FindAllSharingLabels 查找所有共享标签
	FindAllSharingLabels(ctx context.Context, libraryIDs []string) ([]string, error)

	// FindAllSharingLabelsByLibraries 根据图书馆查找共享标签
	FindAllSharingLabelsByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error)

	// FindAllSharingLabelsByCollection 根据合集查找共享标签
	FindAllSharingLabelsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error)

	// ReleaseDates 相关方法

	// FindAllSeriesReleaseDates 查找所有系列发布日期
	// 从 book_metadata_aggregation 表获取非空的发布日期
	FindAllSeriesReleaseDates(ctx context.Context, libraryIDs []string) ([]time.Time, error)

	// FindAllSeriesReleaseDatesByLibraries 根据图书馆查找系列发布日期
	FindAllSeriesReleaseDatesByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]time.Time, error)

	// FindAllSeriesReleaseDatesByCollection 根据合集查找系列发布日期
	FindAllSeriesReleaseDatesByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]time.Time, error)
}

// SeriesDtoRepository 系列 DTO 仓库接口
// 用于查询优化的 Series DTO（含分页/排序/过滤）
type SeriesDtoRepository interface {
	// FindByIDOrNull 根据 ID 查找系列 DTO
	// seriesID: 系列 ID
	// userID: 用户 ID（用于获取阅读进度等用户相关数据）
	FindByIDOrNull(ctx context.Context, seriesID, userID string) (*SeriesDTO, error)

	// FindAll 查找所有系列 DTO（简单分页）
	FindAll(ctx context.Context, pageable model.Pageable) (*model.Page[SeriesDTO], error)

	// FindAllWithContext 带搜索上下文的系列查询
	// 应用用户权限限制和库过滤
	FindAllWithContext(ctx context.Context, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[SeriesDTO], error)

	// FindAllWithSearch 完整搜索查询
	// 支持条件过滤、全文搜索、权限限制
	FindAllWithSearch(ctx context.Context, search model.SeriesSearch, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[SeriesDTO], error)

	// FindAllRecentlyUpdated 查找最近更新的系列
	FindAllRecentlyUpdated(ctx context.Context, search model.SeriesSearch, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[SeriesDTO], error)

	// CountByFirstCharacter 按首字母分组统计
	// 返回每个首字母的系列数量
	CountByFirstCharacter(ctx context.Context, search model.SeriesSearch, searchCtx model.SearchContext) ([]model.GroupCountDTO, error)
}

// SeriesDTO 系列 DTO（仓库层使用）
// 包含系列基本信息、元数据、阅读进度等
type SeriesDTO struct {
	ID               string `json:"id"`
	LibraryID        string `json:"libraryId"`
	Name             string `json:"name"`
	URL              string `json:"url"`
	BookCount        int    `json:"bookCount"`
	OneShot          bool   `json:"oneShot"`
	Deleted          bool   `json:"deleted"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
	FileLastModified string `json:"fileLastModified"`

	// 元数据
	Title                string   `json:"title"`
	TitleLock            bool     `json:"titleLock"`
	TitleSort            string   `json:"titleSort"`
	TitleSortLock        bool     `json:"titleSortLock"`
	Status               string   `json:"status"`
	StatusLock           bool     `json:"statusLock"`
	ReadingDirection     string   `json:"readingDirection,omitempty"`
	ReadingDirectionLock bool     `json:"readingDirectionLock"`
	Summary              string   `json:"summary,omitempty"`
	SummaryLock          bool     `json:"summaryLock"`
	Publisher            string   `json:"publisher,omitempty"`
	PublisherLock        bool     `json:"publisherLock"`
	AgeRating            *int     `json:"ageRating,omitempty"`
	AgeRatingLock        bool     `json:"ageRatingLock"`
	Language             string   `json:"language,omitempty"`
	LanguageLock         bool     `json:"languageLock"`
	Genres               []string `json:"genres,omitempty"`
	GenresLock           bool     `json:"genresLock"`
	Tags                 []string `json:"tags,omitempty"`
	TagsLock             bool     `json:"tagsLock"`
	TotalBookCount       *int     `json:"totalBookCount,omitempty"`
	TotalBookCountLock   bool     `json:"totalBookCountLock"`
	SharingLabels        []string `json:"sharingLabels,omitempty"`
	SharingLabelsLock    bool     `json:"sharingLabelsLock"`
	LinksLock            bool     `json:"linksLock"`
	AlternateTitlesLock  bool     `json:"alternateTitlesLock"`
	MetadataCreatedAt    string   `json:"metadataCreatedAt"`
	MetadataUpdatedAt    string   `json:"metadataUpdatedAt"`

	// 阅读进度（用户相关）
	BooksReadCount       int `json:"booksReadCount"`
	BooksUnreadCount     int `json:"booksUnreadCount"`
	BooksInProgressCount int `json:"booksInProgressCount"`

	// BooksMetadata 聚合
	BooksMetadataAuthors       []Author `json:"booksMetadataAuthors,omitempty"`
	BooksMetadataTags          []string `json:"booksMetadataTags,omitempty"`
	BooksMetadataReleaseDate   string   `json:"booksMetadataReleaseDate,omitempty"`
	BooksMetadataSummary       string   `json:"booksMetadataSummary,omitempty"`
	BooksMetadataSummaryNumber string   `json:"booksMetadataSummaryNumber,omitempty"`
	BooksMetadataCreatedAt     string   `json:"booksMetadataCreatedAt,omitempty"`
	BooksMetadataUpdatedAt     string   `json:"booksMetadataUpdatedAt,omitempty"`
}

// BookDtoRepository 书籍 DTO 仓库接口
type BookDtoRepository interface {
	// FindByIDOrNull 根据 ID 查找书籍 DTO
	FindByIDOrNull(ctx context.Context, bookID, userID string) (*BookDTO, error)

	// FindAll 查找所有书籍 DTO
	FindAll(ctx context.Context, pageable model.Pageable) (*model.Page[BookDTO], error)

	// FindAllWithContext 带搜索上下文的书籍查询
	FindAllWithContext(ctx context.Context, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[BookDTO], error)

	// FindAllWithSearch 完整搜索查询
	FindAllWithSearch(ctx context.Context, search model.BookSearch, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[BookDTO], error)

	// FindBySeriesID 根据系列 ID 查找书籍
	FindBySeriesID(ctx context.Context, seriesID, userID string, pageable model.Pageable) (*model.Page[BookDTO], error)

	// FindByReadListID 根据阅读列表 ID 查找书籍
	FindByReadListID(ctx context.Context, readListID, userID string, pageable model.Pageable) (*model.Page[BookDTO], error)

	// FindPreviousInSeriesOrNull 查找系列中的上一本书籍
	// 根据当前书籍的 number_sort 值，查找同系列中 number_sort 小于当前值的最大一本
	FindPreviousInSeriesOrNull(ctx context.Context, bookID, userID string) (*BookDTO, error)

	// FindNextInSeriesOrNull 查找系列中的下一本书籍
	// 根据当前书籍的 number_sort 值，查找同系列中 number_sort 大于当前值的最小一本
	FindNextInSeriesOrNull(ctx context.Context, bookID, userID string) (*BookDTO, error)

	// FindRandomNextOrNull 查找随机下一本书籍
	// 随机范围限定在当前书籍所在 library，且排除当前书籍
	// 登录用户使用持久化 cycle 状态驱动的采样优先选择
	FindRandomNextOrNull(ctx context.Context, bookID, userID string, search model.BookSearch, searchCtx model.SearchContext) (*BookDTO, error)

	// FindAllRandomNextOrNull 从搜索范围内查找随机下一本书籍
	FindAllRandomNextOrNull(ctx context.Context, bookID string, search model.BookSearch, searchCtx model.SearchContext) (*BookDTO, error)

	// FindFollowingBySearchOrNull 按搜索排序查找当前书籍的下一条
	// forceCurrentLibrary 为 true 时强制限定到当前书籍所在 library
	FindFollowingBySearchOrNull(ctx context.Context, bookID string, search model.BookSearch, searchCtx model.SearchContext, sorts []model.Sort, forceCurrentLibrary bool) (*BookDTO, error)

	// FindAllOnDeck 查找待阅读书籍
	FindAllOnDeck(ctx context.Context, userID string, filterOnLibraryIDs []string, pageable model.Pageable) (*model.Page[BookDTO], error)

	// FindAllDuplicates 查找重复的书籍（基于文件哈希）
	// 返回具有相同 file_hash 的书籍，默认按 file_hash 排序
	FindAllDuplicates(ctx context.Context, userID string, pageable model.Pageable) (*model.Page[BookDTO], error)
}

// BookDTO 书籍 DTO（仓库层使用）
type BookDTO struct {
	ID               string  `json:"id"`
	SeriesID         string  `json:"seriesId"`
	SeriesTitle      string  `json:"seriesTitle"`
	LibraryID        string  `json:"libraryId"`
	Name             string  `json:"name"`
	URL              string  `json:"url"`
	Number           float64 `json:"number"`
	FileSize         int64   `json:"fileSize"`
	FileHash         string  `json:"fileHash"`
	FileLastModified string  `json:"fileLastModified"`
	OneShot          bool    `json:"oneShot"`
	Deleted          bool    `json:"deleted"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`

	// 元数据
	Title       string   `json:"title"`
	NumberSort  float64  `json:"numberSort"`
	Summary     string   `json:"summary,omitempty"`
	ReleaseDate string   `json:"releaseDate,omitempty"`
	ISBN        string   `json:"isbn,omitempty"`
	Authors     []Author `json:"authors,omitempty"`
	Tags        []string `json:"tags,omitempty"`

	// 媒体信息
	MediaStatus          string `json:"mediaStatus"`
	MediaType            string `json:"mediaType,omitempty"`
	PageCount            int    `json:"pageCount"`
	MediaComment         string `json:"mediaComment,omitempty"`
	EpubDivinaCompatible bool   `json:"epubDivinaCompatible"`
	EpubIsKepub          bool   `json:"epubIsKepub"`

	// 阅读进度
	ReadProgress *ReadProgressDTO `json:"readProgress,omitempty"`
}

// Author 作者
type Author struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

// ReadProgressDTO 阅读进度 DTO
type ReadProgressDTO struct {
	Page           int    `json:"page" db:"page"`
	Completed      bool   `json:"completed" db:"completed"`
	ReadDate       string `json:"readDate,omitempty" db:"read_date"`
	CreatedAt      string `json:"createdAt,omitempty" db:"created_at"`
	LastModifiedAt string `json:"lastModifiedAt,omitempty" db:"updated_at"`
	DeviceID       string `json:"deviceId,omitempty" db:"device_id"`
	DeviceName     string `json:"deviceName,omitempty" db:"device_name"`
}

// ReadProgressDtoRepository 阅读进度 DTO 仓库接口
type ReadProgressDtoRepository interface {
	// FindByBookAndUser 根据书籍和用户查找阅读进度
	FindByBookAndUser(ctx context.Context, bookID, userID string) (*ReadProgressDTO, error)

	// FindBySeriesAndUser 根据系列和用户查找阅读进度汇总
	FindBySeriesAndUser(ctx context.Context, seriesID, userID string) (*SeriesReadProgressDTO, error)

	// FindAllByUser 查找用户的所有阅读进度
	FindAllByUser(ctx context.Context, userID string, pageable model.Pageable) (*model.Page[ReadProgressDTO], error)

	// FindProgressV2BySeries 根据系列查找 Tachiyomi V2 格式的阅读进度
	FindProgressV2BySeries(ctx context.Context, seriesID, userID string) (*TachiyomiReadProgressV2DTO, error)

	// FindProgressByReadList 根据阅读列表查找 Tachiyomi 格式的阅读进度
	FindProgressByReadList(ctx context.Context, readListID, userID string) (*TachiyomiReadProgressDTO, error)
}

// SeriesReadProgressDTO 系列阅读进度 DTO
type SeriesReadProgressDTO struct {
	SeriesID             string `json:"seriesId"`
	BooksCount           int    `json:"booksCount" db:"books_count"`
	BooksReadCount       int    `json:"booksReadCount" db:"books_read_count"`
	BooksUnreadCount     int    `json:"booksUnreadCount" db:"books_unread_count"`
	BooksInProgressCount int    `json:"booksInProgressCount" db:"books_in_progress_count"`
	LastReadDate         string `json:"lastReadDate,omitempty" db:"last_read_date"`
}

// TachiyomiReadProgressV2DTO Tachiyomi V2 阅读进度 DTO (用于 Series)
type TachiyomiReadProgressV2DTO struct {
	BooksCount                   int     `json:"booksCount"`
	BooksUnreadCount             int     `json:"booksUnreadCount"`
	BooksInProgressCount         int     `json:"booksInProgressCount"`
	BooksReadCount               int     `json:"booksReadCount"`
	LastReadContinuousNumberSort float32 `json:"lastReadContinuousNumberSort"`
	MaxNumberSort                float32 `json:"maxNumberSort"`
}

// TachiyomiReadProgressDTO Tachiyomi 阅读进度 DTO (用于 ReadList)
type TachiyomiReadProgressDTO struct {
	BooksCount              int `json:"booksCount"`
	BooksUnreadCount        int `json:"booksUnreadCount"`
	BooksInProgressCount    int `json:"booksInProgressCount"`
	BooksReadCount          int `json:"booksReadCount"`
	LastReadContinuousIndex int `json:"lastReadContinuousIndex"`
}

// ServerSettingsRepository 服务器设置仓库接口
type ServerSettingsRepository interface {
	// GetSettingByKey 根据键获取设置值
	GetSettingByKey(ctx context.Context, key string) (string, error)

	// GetSettingByKeyOrDefault 根据键获取设置值，如果不存在返回默认值
	GetSettingByKeyOrDefault(ctx context.Context, key string, defaultValue string) (string, error)

	// GetBoolSetting 获取布尔类型设置
	GetBoolSetting(ctx context.Context, key string, defaultValue bool) (bool, error)

	// GetIntSetting 获取整数类型设置
	GetIntSetting(ctx context.Context, key string, defaultValue int) (int, error)

	// SaveSetting 保存设置
	SaveSetting(ctx context.Context, key, value string) error

	// SaveBoolSetting 保存布尔类型设置
	SaveBoolSetting(ctx context.Context, key string, value bool) error

	// SaveIntSetting 保存整数类型设置
	SaveIntSetting(ctx context.Context, key string, value int) error

	// DeleteSetting 删除设置
	DeleteSetting(ctx context.Context, key string) error

	// DeleteAll 删除所有设置
	DeleteAll(ctx context.Context) error

	// GetAll 获取所有设置
	GetAll(ctx context.Context) (map[string]string, error)
}

// ClientSettingsRepository 客户端设置仓库接口
type ClientSettingsRepository interface {
	// FindAllGlobal 获取所有全局设置
	// onlyUnauthorized 如果为 true，只返回允许未授权访问的设置
	FindAllGlobal(ctx context.Context, onlyUnauthorized bool) (map[string]model.ClientSettingDto, error)

	// FindAllUser 获取用户的所有设置
	FindAllUser(ctx context.Context, userID string) (map[string]model.ClientSettingDto, error)

	// SaveGlobal 保存全局设置
	SaveGlobal(ctx context.Context, key, value string, allowUnauthorized bool) error

	// SaveForUser 保存用户设置
	SaveForUser(ctx context.Context, userID, key, value string) error

	// DeleteAll 删除所有设置（全局和用户）
	DeleteAll(ctx context.Context) error

	// DeleteGlobalByKeys 根据键列表删除全局设置
	DeleteGlobalByKeys(ctx context.Context, keys []string) error

	// DeleteByUserIDAndKeys 根据用户ID和键列表删除用户设置
	DeleteByUserIDAndKeys(ctx context.Context, userID string, keys []string) error

	// DeleteByUserID 删除用户的所有设置
	DeleteByUserID(ctx context.Context, userID string) error
}

// HistoricalEventDtoRepository 历史事件 DTO 仓库接口
type HistoricalEventDtoRepository interface {
	// FindAll 分页查询所有历史事件
	FindAll(ctx context.Context, pageable model.Pageable) (*model.Page[model.HistoricalEventDto], error)
}

// KoboDtoRepository Kobo DTO 仓库接口
type KoboDtoRepository interface {
	// FindBookMetadataByIDs 根据书籍 ID 列表查询 Kobo 书籍元数据
	FindBookMetadataByIDs(ctx context.Context, bookIDs []string) ([]model.KoboBookMetadataDto, error)
}

var (
	ErrTransientCacheCapacity = errors.New("TRANSIENT_CACHE_CAPACITY")
	ErrTransientFileChanged   = errors.New("transient book file changed")
	ErrTransientLeaseStale    = errors.New("transient book lease is stale")
	ErrTransientCacheStopped  = errors.New("transient book cache stopped")
)

// TransientBookLease pins one immutable cache version until Release.
type TransientBookLease interface {
	Book() *model.TransientBook
	ValidateFile(ctx context.Context) error
	Release()
}

// TransientBookRepository stores preview books by path and file generation.
type TransientBookRepository interface {
	// AdmitBatch returns canonical copies and a release for the entire response.
	AdmitBatch(ctx context.Context, candidates []*model.TransientBook) ([]*model.TransientBook, func(), error)
	// BorrowByID returns nil for an unknown, expired, or superseded ID.
	BorrowByID(ctx context.Context, transientBookID string) (TransientBookLease, error)
	// ReplaceIfCurrent atomically publishes an analyzed copy and pins its version.
	// The old lease remains owned by the caller after success or failure.
	ReplaceIfCurrent(ctx context.Context, current TransientBookLease, analyzed *model.TransientBook) (TransientBookLease, error)

	Delete(ctx context.Context, transientBookID string) error
	Clear(ctx context.Context) error
}

// ArtworkProvider 封面提供者接口
type ArtworkProvider interface {
	// FindSeriesArtwork 查找系列封面
	FindSeriesArtwork(seriesDir string) (*model.LocalArtwork, error)
	// FindBookArtwork 查找书籍封面
	FindBookArtwork(bookPath string) (*model.LocalArtwork, error)
}
