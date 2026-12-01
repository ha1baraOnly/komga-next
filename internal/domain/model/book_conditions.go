package model

// ============================================================
// Book 专有叶子条件（SB3）
// 仅用于 POST /api/v1/books/list
// ============================================================

// BookIdCondition Book ID 条件
// Book 专有：过滤或排除特定书籍
// JSON key: "bookId"
type BookIdCondition struct {
	Operator EqualityOp[string]
}

func (*BookIdCondition) IsCondition() {}
func (*BookIdCondition) IsBookCond()  {}

// SeriesIdCondition Series ID 条件
// Book 专有：过滤特定系列的书籍
// JSON key: "seriesId"
type SeriesIdCondition struct {
	Operator EqualityOp[string]
}

func (*SeriesIdCondition) IsCondition() {}
func (*SeriesIdCondition) IsBookCond()  {}

// ReadListIdCondition ReadList ID 条件
// Book 专有：过滤特定阅读列表中的书籍
// IS 条件需要 JOIN（用于 readList.number 排序）
// IS NOT 条件使用子查询
// JSON key: "readListId"
type ReadListIdCondition struct {
	Operator EqualityOp[string]
}

func (*ReadListIdCondition) IsCondition() {}
func (*ReadListIdCondition) IsBookCond()  {}

// MediaStatusCondition 媒体状态条件
// Book 专有：过滤特定媒体状态的书籍
// JSON key: "mediaStatus"
type MediaStatusCondition struct {
	Operator EqualityOp[MediaStatus]
}

func (*MediaStatusCondition) IsCondition() {}
func (*MediaStatusCondition) IsBookCond()  {}

// MediaProfileCondition 媒体格式条件
// Book 专有：过滤特定格式（PDF/EPUB/DIVINA）的书籍
// 需要将 MediaProfile 转换为对应的 media_type 列表
// JSON key: "mediaProfile"
type MediaProfileCondition struct {
	Operator EqualityOp[MediaProfile]
}

func (*MediaProfileCondition) IsCondition() {}
func (*MediaProfileCondition) IsBookCond()  {}

// PosterCondition 封面条件
// Book 专有：过滤特定封面类型或选中状态的书籍
// 使用 EXISTS 查询 thumbnail 表
// JSON key: "poster"
type PosterCondition struct {
	Operator EqualityOp[PosterMatch]
}

func (*PosterCondition) IsCondition() {}
func (*PosterCondition) IsBookCond()  {}

// NumberSortCondition 书籍编号排序条件
// Book 专有：按书籍在系列中的排序编号过滤
// JSON key: "numberSort"
type NumberSortCondition struct {
	Operator NumericOp[float32]
}

func (*NumberSortCondition) IsCondition() {}
func (*NumberSortCondition) IsBookCond()  {}
