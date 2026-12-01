package model

// ============================================================
// 搜索条件专用类型定义（SB2 补充）
// 用于 Author、Poster 等复杂匹配条件
// ============================================================

// AuthorMatch Author 条件匹配结构
// 用于 author 条件，支持按名称和角色过滤
// JSON: {"operator": "is", "value": {"name": "作者名", "role": "writer"}}
type AuthorMatch struct {
	Name *string `json:"name,omitempty"`
	Role *string `json:"role,omitempty"`
}

// HasName 检查是否指定了作者名
func (a AuthorMatch) HasName() bool {
	return a.Name != nil && *a.Name != ""
}

// HasRole 检查是否指定了角色
func (a AuthorMatch) HasRole() bool {
	return a.Role != nil && *a.Role != ""
}

// PosterMatch Poster 条件匹配结构
// 用于 poster 条件，支持按封面类型和选中状态过滤
// JSON: {"operator": "is", "value": {"type": "USER_UPLOADED", "selected": true}}
// 注意：Type 使用 thumbnail.go 中定义的 ThumbnailType
type PosterMatch struct {
	Type     *ThumbnailType `json:"type,omitempty"`
	Selected *bool          `json:"selected,omitempty"`
}

// HasType 检查是否指定了封面类型
func (p PosterMatch) HasType() bool {
	return p.Type != nil
}

// HasSelected 检查是否指定了选中状态
func (p PosterMatch) HasSelected() bool {
	return p.Selected != nil
}

// GetMediaTypesForProfile 获取 MediaProfile 对应的 media_type 列表
// 用于 QueryBuilder 将 profile 转换为具体的 media_type 匹配
// 注意：MediaProfile 定义在 media_type.go 中
func GetMediaTypesForProfile(p MediaProfile) []string {
	switch p {
	case MediaProfileDivina:
		return []string{
			"application/zip",
			"application/x-rar-compressed",
			"application/x-rar-compressed; version=4",
			"application/x-rar-compressed; version=5",
			"application/x-7z-compressed",
		}
	case MediaProfilePDF:
		return []string{"application/pdf"}
	case MediaProfileEPUB:
		return []string{"application/epub+zip"}
	default:
		return nil
	}
}
