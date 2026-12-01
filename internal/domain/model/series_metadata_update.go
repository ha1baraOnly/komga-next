package model

import "slices"

// SeriesMetadataUpdate 用户发起的系列元数据 delta 更新。
// 指针字段 nil 表示"未提供，保持原值"；切片字段 nil 表示未提供、非 nil（含空切片）表示替换。
// ClearAgeRating/ClearTotalBookCount 对应显式 null 清除语义（对齐上游 komga 的 isSet 范式）。
//
// 注意与 SeriesMetadataPatch 的区别：本类型表示用户编辑意图，直接覆盖目标字段；
// SeriesMetadataPatch 表示自动化（扫描/刮削）写入，受锁字段门控。
type SeriesMetadataUpdate struct {
	Status               *SeriesStatus
	StatusLock           *bool
	Title                *string
	TitleLock            *bool
	TitleSort            *string
	TitleSortLock        *bool
	Summary              *string
	SummaryLock          *bool
	ReadingDirection     *ReadingDirection
	ReadingDirectionLock *bool
	Publisher            *string
	PublisherLock        *bool
	AgeRating            *int
	ClearAgeRating       bool
	AgeRatingLock        *bool
	Language             *string
	LanguageLock         *bool
	Genres               []string
	GenresLock           *bool
	Tags                 []string
	TagsLock             *bool
	TotalBookCount       *int
	ClearTotalBookCount  bool
	TotalBookCountLock   *bool
	SharingLabels        []string
	SharingLabelsLock    *bool
	Links                []WebLink
	LinksLock            *bool
	AlternateTitles      []AlternateTitle
	AlternateTitlesLock  *bool
}

// ApplyTo 将 delta 合并到既有元数据（上游 SeriesController.updateSeriesMetadata 的 copy 语义）。
func (u *SeriesMetadataUpdate) ApplyTo(existing *SeriesMetadata) {
	if u == nil || existing == nil {
		return
	}
	applySeriesUpdateValue(u.Status, &existing.Status)
	applySeriesUpdateValue(u.StatusLock, &existing.StatusLock)
	applySeriesUpdateValue(u.Title, &existing.Title)
	applySeriesUpdateValue(u.TitleLock, &existing.TitleLock)
	applySeriesUpdateValue(u.TitleSort, &existing.TitleSort)
	applySeriesUpdateValue(u.TitleSortLock, &existing.TitleSortLock)
	applySeriesUpdateValue(u.Summary, &existing.Summary)
	applySeriesUpdateValue(u.SummaryLock, &existing.SummaryLock)
	applySeriesUpdateValue(u.ReadingDirection, &existing.ReadingDirection)
	applySeriesUpdateValue(u.ReadingDirectionLock, &existing.ReadingDirectionLock)
	applySeriesUpdateValue(u.Publisher, &existing.Publisher)
	applySeriesUpdateValue(u.PublisherLock, &existing.PublisherLock)
	applySeriesUpdateNullable(u.AgeRating, u.ClearAgeRating, &existing.AgeRating)
	applySeriesUpdateValue(u.AgeRatingLock, &existing.AgeRatingLock)
	applySeriesUpdateValue(u.Language, &existing.Language)
	applySeriesUpdateValue(u.LanguageLock, &existing.LanguageLock)
	applySeriesUpdateSlice(u.Genres, &existing.Genres)
	applySeriesUpdateValue(u.GenresLock, &existing.GenresLock)
	applySeriesUpdateSlice(u.Tags, &existing.Tags)
	applySeriesUpdateValue(u.TagsLock, &existing.TagsLock)
	applySeriesUpdateNullable(u.TotalBookCount, u.ClearTotalBookCount, &existing.TotalBookCount)
	applySeriesUpdateValue(u.TotalBookCountLock, &existing.TotalBookCountLock)
	applySeriesUpdateSlice(u.SharingLabels, &existing.SharingLabels)
	applySeriesUpdateValue(u.SharingLabelsLock, &existing.SharingLabelsLock)
	applySeriesUpdateSlice(u.Links, &existing.Links)
	applySeriesUpdateValue(u.LinksLock, &existing.LinksLock)
	applySeriesUpdateSlice(u.AlternateTitles, &existing.AlternateTitles)
	applySeriesUpdateValue(u.AlternateTitlesLock, &existing.AlternateTitlesLock)
}

func applySeriesUpdateValue[T comparable](src *T, dst *T) {
	if src != nil {
		*dst = *src
	}
}

func applySeriesUpdateNullable[T any](src *T, clear bool, dst **T) {
	if clear {
		*dst = nil
		return
	}
	if src != nil {
		value := *src
		*dst = &value
	}
}

func applySeriesUpdateSlice[T comparable, S ~[]T](src []T, dst *S) {
	if src == nil {
		return
	}
	*dst = S(slices.Clone(src))
}
