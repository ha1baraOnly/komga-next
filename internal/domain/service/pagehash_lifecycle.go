package service

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// PageHashLifecycle 页面哈希生命周期服务
// 用于计算页面哈希和检测重复页面
type PageHashLifecycle struct {
	hashAlgorithm string
}

// NewPageHashLifecycle 创建页面哈希生命周期服务
func NewPageHashLifecycle() *PageHashLifecycle {
	return &PageHashLifecycle{
		hashAlgorithm: "sha256",
	}
}

// HashAction 哈希操作类型
type HashAction string

const (
	HashActionDelete  HashAction = "DELETE"      // 删除匹配的页面
	HashActionIgnore  HashAction = "DELETE_AUTO" // 自动删除
	HashActionUnknown HashAction = "UNKNOWN"     // 未知（需要用户确认）
)

// PageHashMatch 页面哈希匹配结果
type PageHashMatch struct {
	BookID     string
	PageNumber int
	FileName   string
	Hash       string
	Action     HashAction
}

// ComputeHash 计算文件内容的哈希值
func (p *PageHashLifecycle) ComputeHash(data []byte) string {
	if p.hashAlgorithm == "md5" {
		hash := md5.Sum(data)
		return hex.EncodeToString(hash[:])
	}
	// 默认使用 SHA-256
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// ComputeFileHash 计算文件的哈希值
func (p *PageHashLifecycle) ComputeFileHash(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	if p.hashAlgorithm == "md5" {
		hash := md5.New()
		if _, err := io.Copy(hash, file); err != nil {
			return "", err
		}
		return hex.EncodeToString(hash.Sum(nil)), nil
	}

	// 默认使用 SHA-256
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// FindDuplicates 在书籍列表中查找重复页面
func (p *PageHashLifecycle) FindDuplicates(books []model.Book, knownHashes map[string]HashAction) []PageHashMatch {
	var matches []PageHashMatch

	for _, book := range books {
		if book.Media == nil {
			continue
		}

		for i, page := range book.Media.Pages {
			if page.FileHash == "" {
				continue
			}

			action, exists := knownHashes[page.FileHash]
			if exists {
				matches = append(matches, PageHashMatch{
					BookID:     book.ID,
					PageNumber: i + 1,
					FileName:   page.FileName,
					Hash:       page.FileHash,
					Action:     action,
				})
			}
		}
	}

	return matches
}

// AnalyzeForDuplicates 分析多本书籍查找跨书籍的重复页面
func (p *PageHashLifecycle) AnalyzeForDuplicates(books []model.Book) map[string][]PageHashMatch {
	// hash -> list of matches
	hashToPages := make(map[string][]PageHashMatch)

	for _, book := range books {
		if book.Media == nil {
			continue
		}

		for i, page := range book.Media.Pages {
			if page.FileHash == "" {
				continue
			}

			match := PageHashMatch{
				BookID:     book.ID,
				PageNumber: i + 1,
				FileName:   page.FileName,
				Hash:       page.FileHash,
				Action:     HashActionUnknown,
			}

			hashToPages[page.FileHash] = append(hashToPages[page.FileHash], match)
		}
	}

	// 过滤只保留有重复的
	duplicates := make(map[string][]PageHashMatch)
	for hash, matches := range hashToPages {
		if len(matches) > 1 {
			duplicates[hash] = matches
		}
	}

	return duplicates
}

// GetDuplicateStats 获取重复统计信息
func (p *PageHashLifecycle) GetDuplicateStats(duplicates map[string][]PageHashMatch) map[string]int {
	stats := make(map[string]int)

	stats["unique_hashes"] = len(duplicates)

	totalDuplicates := 0
	for _, matches := range duplicates {
		totalDuplicates += len(matches) - 1 // 减1因为原始页面不算重复
	}
	stats["total_duplicates"] = totalDuplicates

	return stats
}

// MarkAsKnown 将哈希标记为已知（用于自动处理）
func (p *PageHashLifecycle) MarkAsKnown(hash string, action HashAction) model.PageHashKnown {
	return model.PageHashKnown{
		Hash:   hash,
		Action: model.PageHashAction(action),
	}
}
