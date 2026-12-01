package service

import (
	"slices"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// MetadataApplier 元数据应用器
// 用于将新元数据应用到现有实体，处理 Lock 字段逻辑
type MetadataApplier struct{}

// NewMetadataApplier 创建元数据应用器
func NewMetadataApplier() *MetadataApplier {
	return &MetadataApplier{}
}

// ApplyBookMetadata 应用书籍元数据
// 只更新未锁定的字段
func (a *MetadataApplier) ApplyBookMetadata(existing *model.BookMetadata, patch *BookMetadataPatch) bool {
	changed := false

	changed = applyComparablePatch(existing.TitleLock, patch.Title, &existing.Title) || changed
	changed = applyComparablePatch(existing.NumberLock, patch.Number, &existing.Number) || changed
	changed = applyComparablePatch(existing.NumberSortLock, patch.NumberSort, &existing.NumberSort) || changed
	changed = applyComparablePatch(existing.SummaryLock, patch.Summary, &existing.Summary) || changed

	changed = applyPointerPatch(existing.ReleaseDateLock, patch.ReleaseDate, &existing.ReleaseDate) || changed

	changed = applySlicePatch(existing.AuthorsLock, patch.Authors, &existing.Authors) || changed
	changed = applySlicePatch(existing.TagsLock, patch.Tags, &existing.Tags) || changed

	changed = applyComparablePatch(existing.ISBNLock, patch.ISBN, &existing.ISBN) || changed
	changed = applySlicePatch(existing.LinksLock, patch.Links, &existing.Links) || changed

	return changed
}

// ApplySeriesMetadata 应用系列元数据
// 只更新未锁定的字段
func (a *MetadataApplier) ApplySeriesMetadata(existing *model.SeriesMetadata, patch *SeriesMetadataPatch) bool {
	return patch.ApplyTo(existing)
}

func applyComparablePatch[T comparable](locked bool, patch *T, target *T) bool {
	if locked || patch == nil {
		return false
	}
	if *target == *patch {
		return false
	}
	*target = *patch
	return true
}

func applyPointerPatch[T comparable](locked bool, patch *T, target **T) bool {
	if locked || patch == nil {
		return false
	}
	if *target != nil {
		oldTime, oldIsTime := any(**target).(time.Time)
		newTime, newIsTime := any(*patch).(time.Time)
		if oldIsTime && newIsTime {
			if oldTime.Equal(newTime) {
				return false
			}
		} else if **target == *patch {
			return false
		}
	}
	value := *patch
	*target = &value
	return true
}

func applySlicePatch[T comparable, S ~[]T](locked bool, patch []T, target *S) bool {
	if locked || patch == nil || slices.Equal(*target, patch) {
		return false
	}
	*target = S(slices.Clone(patch))
	return true
}

// BookMetadataReadListEntry describes a read list membership inferred from book metadata.
type BookMetadataReadListEntry struct {
	Name   string
	Number *int
}

// BookMetadataPatch 书籍元数据补丁
type BookMetadataPatch struct {
	Title       *string
	Number      *string
	NumberSort  *float64
	Summary     *string
	ReleaseDate *time.Time
	Authors     []model.Author
	Tags        []string
	ISBN        *string
	Links       []model.WebLink
	ReadLists   []BookMetadataReadListEntry
}

// SeriesMetadataPatch keeps the existing service API while persistence uses the model type.
type SeriesMetadataPatch = model.SeriesMetadataPatch

// LockAllBookFields 锁定所有书籍元数据字段
func (a *MetadataApplier) LockAllBookFields(meta *model.BookMetadata) {
	meta.TitleLock = true
	meta.NumberLock = true
	meta.NumberSortLock = true
	meta.SummaryLock = true
	meta.ReleaseDateLock = true
	meta.AuthorsLock = true
	meta.TagsLock = true
	meta.ISBNLock = true
	meta.LinksLock = true
}

// UnlockAllBookFields 解锁所有书籍元数据字段
func (a *MetadataApplier) UnlockAllBookFields(meta *model.BookMetadata) {
	meta.TitleLock = false
	meta.NumberLock = false
	meta.NumberSortLock = false
	meta.SummaryLock = false
	meta.ReleaseDateLock = false
	meta.AuthorsLock = false
	meta.TagsLock = false
	meta.ISBNLock = false
	meta.LinksLock = false
}

// LockAllSeriesFields 锁定所有系列元数据字段
func (a *MetadataApplier) LockAllSeriesFields(meta *model.SeriesMetadata) {
	meta.TitleLock = true
	meta.TitleSortLock = true
	meta.StatusLock = true
	meta.ReadingDirectionLock = true
	meta.SummaryLock = true
	meta.PublisherLock = true
	meta.AgeRatingLock = true
	meta.LanguageLock = true
	meta.GenresLock = true
	meta.TagsLock = true
	meta.TotalBookCountLock = true
	meta.SharingLabelsLock = true
	meta.LinksLock = true
	meta.AlternateTitlesLock = true
}

// UnlockAllSeriesFields 解锁所有系列元数据字段
func (a *MetadataApplier) UnlockAllSeriesFields(meta *model.SeriesMetadata) {
	meta.TitleLock = false
	meta.TitleSortLock = false
	meta.StatusLock = false
	meta.ReadingDirectionLock = false
	meta.SummaryLock = false
	meta.PublisherLock = false
	meta.AgeRatingLock = false
	meta.LanguageLock = false
	meta.GenresLock = false
	meta.TagsLock = false
	meta.TotalBookCountLock = false
	meta.SharingLabelsLock = false
	meta.LinksLock = false
	meta.AlternateTitlesLock = false
}
