package koreader

// UserAuthenticationDto 用户认证响应 DTO
// 对齐上游：{"authorized": "OK"}
type UserAuthenticationDto struct {
	Authorized string `json:"authorized,omitempty"`
}

// DocumentProgressDto 文档进度 DTO
// 用于读取和更新阅读进度
type DocumentProgressDto struct {
	// Document 书籍的 KOReader 哈希
	Document string `json:"document" binding:"required"`

	// Percentage 阅读进度百分比 (0.0 - 1.0)
	Percentage float32 `json:"percentage"`

	// Progress KOReader 特定的进度字符串
	// 对于 DIVINA/PDF: 页码
	// 对于 EPUB: 类似 "/body/DocFragment[X].0" 的格式
	Progress string `json:"progress"`

	// Device 设备名称（对齐上游始终序列化，即使为空字符串）
	Device string `json:"device"`

	// DeviceId 设备 ID（对齐上游 snake_case 并始终序列化）
	DeviceId string `json:"device_id"`

	// Timestamp 时间戳 (Unix 时间)
	Timestamp int64 `json:"timestamp,omitempty"`
}
