package model

// ============================================================
// 共享叶子条件（SB3）
// Book 和 Series 都使用的条件类型
// ============================================================

// LibraryIdCondition 图书馆 ID 条件
// 共享：Book 和 Series
// JSON key: "libraryId"
type LibraryIdCondition struct {
	Operator EqualityOp[string]
}

func (*LibraryIdCondition) IsCondition()  {}
func (*LibraryIdCondition) IsBookCond()   {}
func (*LibraryIdCondition) IsSeriesCond() {}

// TitleCondition 标题条件
// 共享：Book 和 Series
// JSON key: "title"
type TitleCondition struct {
	Operator StringOp
}

func (*TitleCondition) IsCondition()  {}
func (*TitleCondition) IsBookCond()   {}
func (*TitleCondition) IsSeriesCond() {}

// TagCondition 标签条件
// 共享：Book 和 Series（但底层实现不同）
// Book: book_metadata_tag
// Series: series_metadata_tag UNION book_metadata_aggregation_tag
// JSON key: "tag"
type TagCondition struct {
	Operator EqualityNullableOp[string]
}

func (*TagCondition) IsCondition()  {}
func (*TagCondition) IsBookCond()   {}
func (*TagCondition) IsSeriesCond() {}

// AuthorCondition 作者条件
// 共享：Book 和 Series（但底层实现不同）
// Book: book_metadata_author
// Series: book_metadata_aggregation_author
// JSON key: "author"
type AuthorCondition struct {
	Operator EqualityOp[AuthorMatch]
}

func (*AuthorCondition) IsCondition()  {}
func (*AuthorCondition) IsBookCond()   {}
func (*AuthorCondition) IsSeriesCond() {}

// ReleaseDateCondition 发布日期条件
// 共享：Book 和 Series（但字段来源不同）
// Book: book_metadata.release_date
// Series: book_metadata_aggregation.release_date
// JSON key: "releaseDate"
type ReleaseDateCondition struct {
	Operator DateOp
}

func (*ReleaseDateCondition) IsCondition()  {}
func (*ReleaseDateCondition) IsBookCond()   {}
func (*ReleaseDateCondition) IsSeriesCond() {}

// OneShotCondition 单册条件
// 共享：Book 和 Series
// JSON key: "oneshot"
type OneShotCondition struct {
	Operator BooleanOp
}

func (*OneShotCondition) IsCondition()  {}
func (*OneShotCondition) IsBookCond()   {}
func (*OneShotCondition) IsSeriesCond() {}

// DeletedCondition 已删除条件
// 共享：Book 和 Series
// JSON key: "deleted"
type DeletedCondition struct {
	Operator BooleanOp
}

func (*DeletedCondition) IsCondition()  {}
func (*DeletedCondition) IsBookCond()   {}
func (*DeletedCondition) IsSeriesCond() {}

// ReadStatusCondition 阅读状态条件
// 共享：Book 和 Series（但实现不同）
// Book: 基于 read_progress.completed
// Series: 基于 read_progress_series.read_count 聚合
// JSON key: "readStatus"
type ReadStatusCondition struct {
	Operator EqualityOp[ReadStatus]
}

func (*ReadStatusCondition) IsCondition()  {}
func (*ReadStatusCondition) IsBookCond()   {}
func (*ReadStatusCondition) IsSeriesCond() {}
