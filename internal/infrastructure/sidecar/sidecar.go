// Package sidecar 提供边车文件处理接口和实现
package sidecar

import (
	"regexp"
)

// SidecarType 边车文件类型
type SidecarType string

const (
	// SidecarTypeArtwork 封面图片类型
	SidecarTypeArtwork SidecarType = "ARTWORK"
	// SidecarTypeMetadata 元数据类型
	SidecarTypeMetadata SidecarType = "METADATA"
)

// SidecarBookConsumer 书籍边车文件消费者接口
// 用于识别和匹配书籍的边车文件（如封面图片）
type SidecarBookConsumer interface {
	// GetSidecarBookType 返回此消费者处理的边车文件类型
	GetSidecarBookType() SidecarType

	// GetSidecarBookPrefilter 返回用于预过滤边车文件的正则表达式列表
	// 用于快速过滤可能的边车文件
	GetSidecarBookPrefilter() []*regexp.Regexp

	// IsSidecarBookMatch 检查给定的边车文件是否与书籍匹配
	// basename: 书籍文件的基本名称（不含扩展名）
	// sidecar: 边车文件名
	IsSidecarBookMatch(basename, sidecar string) bool
}

// SidecarSeriesConsumer 系列边车文件消费者接口
// 用于识别系列级别的边车文件（如 series.json、封面图片）
type SidecarSeriesConsumer interface {
	// GetSidecarSeriesType 返回此消费者处理的边车文件类型
	GetSidecarSeriesType() SidecarType

	// GetSidecarSeriesFilenames 返回此消费者能处理的系列边车文件名列表
	// 例如：["series.json", "cover.jpg", "poster.png"]
	GetSidecarSeriesFilenames() []string
}
