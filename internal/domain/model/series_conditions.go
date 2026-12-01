package model

// ============================================================
// Series 专有叶子条件（SB3）
// 仅用于 POST /api/v1/series/list
// ============================================================

// CollectionIdCondition Collection ID 条件
// Series 专有：过滤特定合集中的系列
// IS 条件需要动态 JOIN（用于 collection.number 排序）
// IS NOT 条件使用子查询
// JSON key: "collectionId"
type CollectionIdCondition struct {
	Operator EqualityOp[string]
}

func (*CollectionIdCondition) IsCondition()  {}
func (*CollectionIdCondition) IsSeriesCond() {}

// TitleSortCondition 排序标题条件
// Series 专有：按排序标题过滤
// JSON key: "titleSort"
type TitleSortCondition struct {
	Operator StringOp
}

func (*TitleSortCondition) IsCondition()  {}
func (*TitleSortCondition) IsSeriesCond() {}

// GenreCondition 类型条件
// Series 专有：按类型过滤
// 使用 EXISTS 查询 series_metadata_genre 表
// JSON key: "genre"
type GenreCondition struct {
	Operator EqualityNullableOp[string]
}

func (*GenreCondition) IsCondition()  {}
func (*GenreCondition) IsSeriesCond() {}

// PublisherCondition 出版商条件
// Series 专有：按出版商过滤
// JSON key: "publisher"
type PublisherCondition struct {
	Operator EqualityOp[string]
}

func (*PublisherCondition) IsCondition()  {}
func (*PublisherCondition) IsSeriesCond() {}

// LanguageCondition 语言条件
// Series 专有：按语言过滤
// JSON key: "language"
type LanguageCondition struct {
	Operator EqualityOp[string]
}

func (*LanguageCondition) IsCondition()  {}
func (*LanguageCondition) IsSeriesCond() {}

// CompleteCondition 完结状态条件
// Series 专有：检查系列是否已完结
// 基于 total_book_count 与 book_count 比较
// JSON key: "complete"
type CompleteCondition struct {
	Operator BooleanOp
}

func (*CompleteCondition) IsCondition()  {}
func (*CompleteCondition) IsSeriesCond() {}

// AgeRatingCondition 年龄评级条件
// Series 专有：按年龄评级过滤
// JSON key: "ageRating"
type AgeRatingCondition struct {
	Operator NumericNullableOp[int]
}

func (*AgeRatingCondition) IsCondition()  {}
func (*AgeRatingCondition) IsSeriesCond() {}

// SeriesStatusCondition 系列状态条件
// Series 专有：按系列状态（连载中/已完结/中断/休刊）过滤
// JSON key: "seriesStatus"
type SeriesStatusCondition struct {
	Operator EqualityOp[SeriesStatus]
}

func (*SeriesStatusCondition) IsCondition()  {}
func (*SeriesStatusCondition) IsSeriesCond() {}

// SharingLabelCondition 分享标签条件
// Series 专有：按分享标签过滤（权限相关）
// 使用 EXISTS 查询 series_metadata_sharing 表
// JSON key: "sharingLabel"
type SharingLabelCondition struct {
	Operator EqualityNullableOp[string]
}

func (*SharingLabelCondition) IsCondition()  {}
func (*SharingLabelCondition) IsSeriesCond() {}
