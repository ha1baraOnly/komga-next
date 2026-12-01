package service

import (
	"strconv"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ReadListMatcher CBL 阅读列表匹配服务
// 用于将 ComicRack CBL 文件中的书籍条目匹配到库中的实际书籍
type ReadListMatcher struct{}

// NewReadListMatcher 创建阅读列表匹配器
func NewReadListMatcher() *ReadListMatcher {
	return &ReadListMatcher{}
}

// MatchResult 匹配结果
type MatchResult struct {
	BookID     string             // 匹配到的书籍 ID
	Matched    bool               // 是否匹配成功
	MatchType  MatchType          // 匹配类型
	Confidence float64            // 匹配置信度 (0-1)
	Request    *ReadListBookEntry // 原始请求
}

// MatchType 匹配类型
type MatchType string

const (
	MatchTypeExact    MatchType = "EXACT"     // 精确匹配
	MatchTypeFuzzy    MatchType = "FUZZY"     // 模糊匹配
	MatchTypePartial  MatchType = "PARTIAL"   // 部分匹配
	MatchTypeNotFound MatchType = "NOT_FOUND" // 未找到
)

// ReadListBookEntry CBL 书籍条目（用于匹配）
type ReadListBookEntry struct {
	Series        string
	SeriesAliases []string
	Number        string
	Volume        string
	Year          int
}

// MatchBooks 匹配书籍列表
func (m *ReadListMatcher) MatchBooks(entries []ReadListBookEntry, books []model.Book) []MatchResult {
	results := make([]MatchResult, len(entries))

	for i, entry := range entries {
		result := m.matchSingleBook(entry, books)
		results[i] = result
	}

	return results
}

// matchSingleBook 匹配单本书籍
func (m *ReadListMatcher) matchSingleBook(entry ReadListBookEntry, books []model.Book) MatchResult {
	result := MatchResult{
		Matched:   false,
		MatchType: MatchTypeNotFound,
		Request:   &entry,
	}

	// 首先尝试精确匹配
	for _, book := range books {
		if m.isExactMatch(entry, book) {
			result.BookID = book.ID
			result.Matched = true
			result.MatchType = MatchTypeExact
			result.Confidence = 1.0
			return result
		}
	}

	// 其次尝试模糊匹配
	var bestMatch *model.Book
	var bestScore float64

	for _, book := range books {
		score := m.calculateMatchScore(entry, book)
		if score > bestScore && score >= 0.7 {
			bestScore = score
			bestMatch = &book
		}
	}

	if bestMatch != nil {
		result.BookID = bestMatch.ID
		result.Matched = true
		result.MatchType = MatchTypeFuzzy
		result.Confidence = bestScore
	}

	return result
}

// isExactMatch 检查是否精确匹配
func (m *ReadListMatcher) isExactMatch(entry ReadListBookEntry, book model.Book) bool {
	if book.Series == nil {
		return false
	}

	// 系列名称精确匹配（不区分大小写）
	if !entry.matchesSeries(book.Series) {
		return false
	}

	// 书籍编号精确匹配
	if entry.Number != "" {
		number := bookNumberForComicRackMatch(book)
		if number == "" || normalizeComicRackNumber(entry.Number) != normalizeComicRackNumber(number) {
			return false
		}
	}

	return true
}

// calculateMatchScore 计算匹配分数
func (m *ReadListMatcher) calculateMatchScore(entry ReadListBookEntry, book model.Book) float64 {
	if book.Series == nil {
		return 0
	}

	var score float64
	var factors int

	// 系列名称相似度
	if book.Series != nil && book.Series.Name != "" {
		similarity := entry.bestSeriesSimilarity(book.Series, m)
		score += similarity * 0.6 // 系列名称权重 60%
		factors++
	}

	// 书籍编号匹配
	if entry.Number != "" {
		if normalizeComicRackNumber(entry.Number) == normalizeComicRackNumber(bookNumberForComicRackMatch(book)) {
			score += 0.4 // 编号匹配权重 40%
		}
		factors++
	}

	if factors == 0 {
		return 0
	}

	return score
}

func (e ReadListBookEntry) candidateSeries() []string {
	seen := make(map[string]struct{})
	var series []string
	for _, candidate := range append(e.SeriesAliases, e.Series) {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		key := strings.ToLower(candidate)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		series = append(series, candidate)
	}
	return series
}

func (e ReadListBookEntry) matchesSeries(series *model.Series) bool {
	for _, candidate := range e.candidateSeries() {
		if strings.EqualFold(candidate, series.Name) {
			return true
		}
		if series.Metadata != nil && strings.EqualFold(candidate, series.Metadata.Title) {
			return true
		}
	}
	return false
}

func (e ReadListBookEntry) bestSeriesSimilarity(series *model.Series, matcher *ReadListMatcher) float64 {
	best := 0.0
	names := []string{series.Name}
	if series.Metadata != nil && series.Metadata.Title != "" {
		names = append(names, series.Metadata.Title)
	}
	for _, candidate := range e.candidateSeries() {
		for _, name := range names {
			if score := matcher.stringSimilarity(candidate, name); score > best {
				best = score
			}
		}
	}
	return best
}

func normalizeComicRackNumber(number string) string {
	number = strings.TrimSpace(number)
	number = strings.TrimLeft(number, "0")
	if number == "" {
		return "0"
	}
	return strings.ToLower(number)
}

func bookNumberForComicRackMatch(book model.Book) string {
	if book.Metadata != nil && strings.TrimSpace(book.Metadata.Number) != "" {
		return book.Metadata.Number
	}
	if book.Number == 0 {
		return ""
	}
	return strconv.FormatFloat(book.Number, 'f', -1, 64)
}

// stringSimilarity 计算字符串相似度 (简化的 Levenshtein 距离)
func (m *ReadListMatcher) stringSimilarity(a, b string) float64 {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))

	if a == b {
		return 1.0
	}

	if len(a) == 0 || len(b) == 0 {
		return 0
	}

	// 使用简化的方法：检查包含关系
	if strings.Contains(a, b) || strings.Contains(b, a) {
		shorter := len(a)
		if len(b) < shorter {
			shorter = len(b)
		}
		longer := len(a)
		if len(b) > longer {
			longer = len(b)
		}
		return float64(shorter) / float64(longer)
	}

	// 计算共同前缀长度
	commonPrefix := 0
	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}
	for i := 0; i < minLen; i++ {
		if a[i] == b[i] {
			commonPrefix++
		} else {
			break
		}
	}

	maxLen := len(a)
	if len(b) > maxLen {
		maxLen = len(b)
	}

	return float64(commonPrefix) / float64(maxLen)
}

// GetUnmatchedCount 获取未匹配数量
func (m *ReadListMatcher) GetUnmatchedCount(results []MatchResult) int {
	count := 0
	for _, r := range results {
		if !r.Matched {
			count++
		}
	}
	return count
}

// GetMatchedCount 获取已匹配数量
func (m *ReadListMatcher) GetMatchedCount(results []MatchResult) int {
	count := 0
	for _, r := range results {
		if r.Matched {
			count++
		}
	}
	return count
}
