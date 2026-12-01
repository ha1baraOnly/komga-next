package kobo

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// KepubConverter KEPUB 转换器
// 用于将 EPUB 转换为 Kobo 专用的 KEPUB 格式
type KepubConverter struct {
	kepubifyPath string
}

// NewKepubConverter 创建 KEPUB 转换器
func NewKepubConverter(kepubifyPath string) *KepubConverter {
	return &KepubConverter{
		kepubifyPath: kepubifyPath,
	}
}

// ConversionResult 转换结果
type ConversionResult struct {
	SourcePath string
	OutputPath string
	Success    bool
	Error      error
}

// Convert 转换 EPUB 到 KEPUB
func (c *KepubConverter) Convert(epubPath, outputDir string) (*ConversionResult, error) {
	result := &ConversionResult{
		SourcePath: epubPath,
	}

	// 检查源文件
	if _, err := os.Stat(epubPath); os.IsNotExist(err) {
		result.Error = fmt.Errorf("source file not found: %s", epubPath)
		return result, result.Error
	}

	// 确定输出文件名
	baseName := filepath.Base(epubPath)
	nameWithoutExt := strings.TrimSuffix(baseName, filepath.Ext(baseName))
	outputPath := filepath.Join(outputDir, nameWithoutExt+".kepub.epub")
	result.OutputPath = outputPath

	// 确保输出目录存在
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		result.Error = fmt.Errorf("failed to create output dir: %w", err)
		return result, result.Error
	}

	// 如果 kepubify 路径为空，使用备用方法
	if c.kepubifyPath == "" {
		return c.convertWithoutKepubify(epubPath, outputPath, result)
	}

	// 使用 kepubify 进行转换
	cmd := exec.Command(c.kepubifyPath, "-o", outputPath, epubPath)
	if err := cmd.Run(); err != nil {
		result.Error = fmt.Errorf("kepubify failed: %w", err)
		return result, result.Error
	}

	result.Success = true
	return result, nil
}

// convertWithoutKepubify 不使用 kepubify 的简单转换
// 仅复制文件并重命名为 .kepub.epub
func (c *KepubConverter) convertWithoutKepubify(source, dest string, result *ConversionResult) (*ConversionResult, error) {
	input, err := os.ReadFile(source)
	if err != nil {
		result.Error = err
		return result, err
	}

	if err := os.WriteFile(dest, input, 0644); err != nil {
		result.Error = err
		return result, err
	}

	result.Success = true
	return result, nil
}

// IsEPUB 检查是否为 EPUB 文件
func (c *KepubConverter) IsEPUB(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".epub"
}

// IsKEPUB 检查是否为 KEPUB 文件
func (c *KepubConverter) IsKEPUB(path string) bool {
	return strings.HasSuffix(strings.ToLower(path), ".kepub.epub")
}

// NeedsConversion 检查是否需要转换
func (c *KepubConverter) NeedsConversion(path string) bool {
	return c.IsEPUB(path) && !c.IsKEPUB(path)
}

// GetExpectedOutputPath 获取预期输出路径
func (c *KepubConverter) GetExpectedOutputPath(epubPath, outputDir string) string {
	baseName := filepath.Base(epubPath)
	nameWithoutExt := strings.TrimSuffix(baseName, filepath.Ext(baseName))
	return filepath.Join(outputDir, nameWithoutExt+".kepub.epub")
}

// BatchConvert 批量转换
func (c *KepubConverter) BatchConvert(epubPaths []string, outputDir string) []ConversionResult {
	results := make([]ConversionResult, len(epubPaths))

	for i, path := range epubPaths {
		result, _ := c.Convert(path, outputDir)
		results[i] = *result
	}

	return results
}
