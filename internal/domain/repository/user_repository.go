package repository

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// UserRepository 用户仓库接口
type UserRepository interface {
	// Upsert 创建或更新用户（有则更新，无则插入）
	Upsert(ctx context.Context, user *model.KomgaUser) error

	// Delete 删除用户
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找用户
	FindByID(ctx context.Context, id string) (*model.KomgaUser, error)

	// FindByEmail 根据邮箱查找用户
	FindByEmail(ctx context.Context, email string) (*model.KomgaUser, error)

	// FindAll 查找所有用户
	FindAll(ctx context.Context) ([]*model.KomgaUser, error)

	// ExistsByEmail 检查邮箱是否已存在
	ExistsByEmail(ctx context.Context, email string) (bool, error)

	// Count 统计用户数量
	Count(ctx context.Context) (int64, error)
}

// ReadProgressRepository 阅读进度仓库接口
type ReadProgressRepository interface {
	// Upsert 创建或更新阅读进度
	Upsert(ctx context.Context, progress *model.ReadProgress) error

	// UpsertIfNewer ignores writes older than the stored UpdatedAt and reports whether it wrote.
	UpsertIfNewer(ctx context.Context, progress *model.ReadProgress) (bool, error)

	// Delete 删除阅读进度
	Delete(ctx context.Context, bookID, userID string) error

	// FindByBookIDAndUserID 根据书籍 ID 和用户 ID 查找阅读进度
	FindByBookIDAndUserID(ctx context.Context, bookID, userID string) (*model.ReadProgress, error)

	// FindByBookIDsAndUserID 根据书籍 ID 列表和用户 ID 批量查找阅读进度
	FindByBookIDsAndUserID(ctx context.Context, bookIDs []string, userID string) ([]*model.ReadProgress, error)

	// FindByUserID 根据用户 ID 查找阅读进度
	FindByUserID(ctx context.Context, userID string, page, size int) ([]*model.ReadProgress, int64, error)

	// FindBySeriesIDAndUserID 根据系列 ID 和用户 ID 查找阅读进度
	FindBySeriesIDAndUserID(ctx context.Context, seriesID, userID string) ([]*model.ReadProgress, error)

	// DeleteByBookID 删除书籍的所有阅读进度
	DeleteByBookID(ctx context.Context, bookID string) error

	// DeleteByBookIDs 批量删除书籍的所有阅读进度
	DeleteByBookIDs(ctx context.Context, bookIDs []string) error

	// DeleteByUserID 删除用户的所有阅读进度
	DeleteByUserID(ctx context.Context, userID string) error
}

// CollectionRepository 合集仓库接口
type CollectionRepository interface {
	// Upsert 创建或更新合集（有则更新，无则插入）
	Upsert(ctx context.Context, collection *model.SeriesCollection) error

	// Delete 删除合集
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找合集
	FindByID(ctx context.Context, id string) (*model.SeriesCollection, error)

	// FindByName 根据名称查找合集
	FindByName(ctx context.Context, name string) (*model.SeriesCollection, error)

	// FindAll 查找所有合集
	FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error)

	// FindBySeriesID 根据系列 ID 查找包含该系列的合集
	FindBySeriesID(ctx context.Context, seriesID string) ([]*model.SeriesCollection, error)

	// Search 搜索合集
	Search(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error)

	// Count 统计合集数量
	Count(ctx context.Context) (int64, error)
}

// ReadListRepository 阅读列表仓库接口
type ReadListRepository interface {
	// Upsert 创建或更新阅读列表（有则更新，无则插入）
	Upsert(ctx context.Context, readList *model.ReadList) error

	// Delete 删除阅读列表
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找阅读列表
	FindByID(ctx context.Context, id string) (*model.ReadList, error)

	// FindByName 根据名称查找阅读列表
	FindByName(ctx context.Context, name string) (*model.ReadList, error)

	// FindAll 查找所有阅读列表
	FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error)

	// FindByBookID 根据书籍 ID 查找包含该书籍的阅读列表
	FindByBookID(ctx context.Context, bookID string) ([]*model.ReadList, error)

	// Search 搜索阅读列表
	Search(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error)

	// Count 统计阅读列表数量
	Count(ctx context.Context) (int64, error)
}

// ApiKeyRepository API 密钥仓库接口
type ApiKeyRepository interface {
	// Create 创建 API 密钥
	Create(ctx context.Context, apiKey *model.ApiKey) error

	// Delete 删除 API 密钥
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找 API 密钥
	FindByID(ctx context.Context, id string) (*model.ApiKey, error)

	// FindByUserID 根据用户 ID 查找 API 密钥
	FindByUserID(ctx context.Context, userID string) ([]*model.ApiKey, error)

	// FindByKey 根据密钥查找
	FindByKey(ctx context.Context, key string) (*model.ApiKey, error)
}

// ReadListRequestRepository 阅读列表请求仓库接口
type ReadListRequestRepository interface {
	// Upsert 创建或更新阅读列表请求（有则更新，无则插入）
	Upsert(ctx context.Context, request *model.ReadListRequest) error

	// Delete 删除阅读列表请求
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找阅读列表请求
	FindByID(ctx context.Context, id string) (*model.ReadListRequest, error)

	// FindAll 查找所有阅读列表请求
	FindAll(ctx context.Context, page, size int) ([]*model.ReadListRequest, int64, error)

	// FindByReadListID 根据阅读列表 ID 查找请求
	FindByReadListID(ctx context.Context, readListID string) ([]*model.ReadListRequest, error)

	// DeleteByReadListID 删除阅读列表的所有请求
	DeleteByReadListID(ctx context.Context, readListID string) error

	// MatchBookRequests matches parsed ComicRack CBL book requests to candidate series/books.
	MatchBookRequests(ctx context.Context, requests []model.ReadListRequestBook) ([]model.ReadListRequestBookMatches, error)
}
