package model

import "slices"

// SeriesMetadataPatch contains only provider fields that should be applied.
// Nil pointers and nil slices leave their corresponding fields untouched.
type SeriesMetadataPatch struct {
	Title            *string
	TitleSort        *string
	Status           *SeriesStatus
	ReadingDirection *ReadingDirection
	Summary          *string
	Publisher        *string
	AgeRating        *int
	ClearAgeRating   bool
	Language         *string
	TotalBookCount   *int
	Genres           []string
	Tags             []string
	SharingLabels    []string
	Links            []WebLink
	AlternateTitles  []AlternateTitle
	Collections      []string
}

// ApplyTo applies unlocked fields to the current metadata and reports actual changes.
func (p *SeriesMetadataPatch) ApplyTo(existing *SeriesMetadata) bool {
	if p == nil || existing == nil {
		return false
	}
	valuesChanged := p.applyValuesTo(existing)
	slicesChanged := p.applySlicesTo(existing)
	return valuesChanged || slicesChanged
}

func (p *SeriesMetadataPatch) applyValuesTo(existing *SeriesMetadata) bool {
	changed := false
	changed = applySeriesValue(existing.TitleLock, p.Title, &existing.Title) || changed
	changed = applySeriesValue(existing.TitleSortLock, p.TitleSort, &existing.TitleSort) || changed
	changed = applySeriesValue(existing.StatusLock, p.Status, &existing.Status) || changed
	changed = applySeriesValue(existing.ReadingDirectionLock, p.ReadingDirection, &existing.ReadingDirection) || changed
	changed = applySeriesValue(existing.SummaryLock, p.Summary, &existing.Summary) || changed
	changed = applySeriesValue(existing.PublisherLock, p.Publisher, &existing.Publisher) || changed
	changed = applySeriesValue(existing.LanguageLock, p.Language, &existing.Language) || changed
	changed = applySeriesPointer(existing.AgeRatingLock, p.AgeRating, p.ClearAgeRating, &existing.AgeRating) || changed
	changed = applySeriesPointer(existing.TotalBookCountLock, p.TotalBookCount, false, &existing.TotalBookCount) || changed
	return changed
}

func (p *SeriesMetadataPatch) applySlicesTo(existing *SeriesMetadata) bool {
	changed := false
	changed = applySeriesSlice(existing.GenresLock, p.Genres, &existing.Genres) || changed
	changed = applySeriesSlice(existing.TagsLock, p.Tags, &existing.Tags) || changed
	changed = applySeriesSlice(existing.SharingLabelsLock, p.SharingLabels, &existing.SharingLabels) || changed
	changed = applySeriesSlice(existing.LinksLock, p.Links, &existing.Links) || changed
	changed = applySeriesSlice(existing.AlternateTitlesLock, p.AlternateTitles, &existing.AlternateTitles) || changed
	return changed
}

func applySeriesValue[T comparable](locked bool, patch *T, target *T) bool {
	if locked || patch == nil || *target == *patch {
		return false
	}
	*target = *patch
	return true
}

func applySeriesPointer[T comparable](locked bool, patch *T, clear bool, target **T) bool {
	if locked {
		return false
	}
	if clear {
		if *target == nil {
			return false
		}
		*target = nil
		return true
	}
	if patch == nil || (*target != nil && **target == *patch) {
		return false
	}
	value := *patch
	*target = &value
	return true
}

func applySeriesSlice[T comparable, S ~[]T](locked bool, patch []T, target *S) bool {
	if locked || patch == nil || slices.Equal(*target, patch) {
		return false
	}
	*target = S(slices.Clone(patch))
	return true
}
