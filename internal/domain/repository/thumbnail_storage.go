package repository

// ThumbnailStorage 缩略图文件存储接口
type ThumbnailStorage interface {
	// Save 保存缩略图到文件系统，返回存储路径
	Save(entityType, id string, data []byte, mediaType string) (string, error)

	// Load 从文件系统加载缩略图
	Load(path string) ([]byte, error)

	// Delete 删除缩略图文件
	Delete(path string) error

	// Exists 检查缩略图文件是否存在
	Exists(path string) bool
}

// ThumbnailStorageAtomicReplace atomically overwrites the canonical cache file.
// Unlike Save it tolerates an existing target, which generated-thumbnail repair
// requires when the media type (and therefore the path) is unchanged.
type ThumbnailStorageAtomicReplace interface {
	// Replace 原子写入缩略图到规范路径（允许覆盖已存在目标），返回存储路径
	Replace(entityType, id string, data []byte, mediaType string) (string, error)
}
