package service

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
)

type fileTypeMatcher struct {
	fileType string
	match    func([]byte) bool
}

var fileTypeMatchers = []fileTypeMatcher{
	{fileType: "zip", match: isZipHeader},
	{fileType: "rar", match: isRarHeader},
	{fileType: "pdf", match: isPDFHeader},
	{fileType: "7z", match: is7zHeader},
}

// BookConverter 书籍格式转换服务
// 用于转换书籍格式 (如 CBR→CBZ) 和修复扩展名
type BookConverter struct {
	rarExtractor      *archive.RarExtractor
	zipExtractor      *archive.ZipExtractor
	sevenZipExtractor *archive.SevenZipExtractor
}

// NewBookConverter 创建书籍转换器
func NewBookConverter() *BookConverter {
	return &BookConverter{
		rarExtractor:      archive.NewRarExtractor(),
		zipExtractor:      archive.NewZipExtractor(),
		sevenZipExtractor: archive.NewSevenZipExtractor(),
	}
}

// ConversionResult 转换结果
type ConversionResult struct {
	SourcePath string
	OutputPath string
	Success    bool
	Error      error
}

// ConvertToZip 将 RAR/CBR/7z/CB7 转换为 ZIP/CBZ
func (c *BookConverter) ConvertToZip(sourcePath, outputDir string) (*ConversionResult, error) {
	result := &ConversionResult{
		SourcePath: sourcePath,
	}

	// 确定输出文件名
	baseName := filepath.Base(sourcePath)
	ext := strings.ToLower(filepath.Ext(baseName))
	nameWithoutExt := strings.TrimSuffix(baseName, filepath.Ext(baseName))

	// 确定新扩展名 - 统一转换为 CBZ (Comic Book Zip)
	newExt := ".cbz"

	outputPath := filepath.Join(outputDir, nameWithoutExt+newExt)
	result.OutputPath = outputPath
	if ext == ".cbz" {
		result.OutputPath = sourcePath
		result.Success = true
		return result, nil
	}

	// 创建临时目录解压
	tmpDir, err := os.MkdirTemp("", "book-convert-*")
	if err != nil {
		result.Error = fmt.Errorf("failed to create temp dir: %w", err)
		return result, result.Error
	}
	defer os.RemoveAll(tmpDir)

	// 解压源文件
	// 根据类型选择解压器
	if ext == ".7z" || ext == ".cb7" {
		if err := c.sevenZipExtractor.Extract(sourcePath, tmpDir); err != nil {
			result.Error = fmt.Errorf("failed to extract 7z: %w", err)
			return result, result.Error
		}
	} else {
		// 默认为 RAR (因为 ZIP 不需要转换，IsSupportedCheck 应该过滤掉)
		if err := c.rarExtractor.Extract(sourcePath, tmpDir); err != nil {
			result.Error = fmt.Errorf("failed to extract rar: %w", err)
			return result, result.Error
		}
	}

	// Never truncate the source through an existing output hard link or symlink.
	sourceInfo, err := os.Stat(sourcePath)
	if err != nil {
		result.Error = fmt.Errorf("stat conversion source: %w", err)
		return result, result.Error
	}
	outputInfo, err := os.Stat(outputPath)
	if err != nil && !os.IsNotExist(err) {
		result.Error = fmt.Errorf("stat conversion output: %w", err)
		return result, result.Error
	}
	if err == nil && os.SameFile(sourceInfo, outputInfo) {
		result.Error = fmt.Errorf("conversion output %s refers to source %s", outputPath, sourcePath)
		return result, result.Error
	}

	// 创建 ZIP 文件
	if err := c.createZipFromDir(tmpDir, outputPath); err != nil {
		result.Error = fmt.Errorf("failed to create zip: %w", err)
		return result, result.Error
	}

	result.Success = true
	return result, nil
}

// createZipFromDir 从目录创建 ZIP 文件
func (c *BookConverter) createZipFromDir(sourceDir, outputPath string) error {
	zipFile, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	return writeZipFromDir(sourceDir, zipFile)
}

func writeZipFromDir(sourceDir string, output io.WriteCloser) (err error) {
	defer func() {
		if closeErr := output.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close zip output file: %w", closeErr))
		}
	}()

	zipWriter := zip.NewWriter(output)
	defer func() {
		if closeErr := zipWriter.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close zip writer: %w", closeErr))
		}
	}()

	return filepath.Walk(sourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// 跳过目录
		if info.IsDir() {
			return nil
		}

		// 计算相对路径
		relPath, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}

		// 创建 ZIP 条目
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = relPath
		header.Method = zip.Deflate

		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}

		// 写入文件内容
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()

		_, err = io.Copy(writer, file)
		return err
	})
}

// RepairExtension 修复书籍扩展名
// 根据文件内容检测真实类型并返回正确的扩展名
func (c *BookConverter) RepairExtension(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	// 读取文件头
	header := make([]byte, 8)
	_, err = file.Read(header)
	if err != nil {
		return "", err
	}

	// 检测文件类型
	detectedType := c.detectFileType(header)

	currentExt := strings.ToLower(filepath.Ext(filePath))
	correctExt := c.typeToExtension(detectedType)

	// 如果扩展名正确，返回原始路径
	if currentExt == correctExt {
		return filePath, nil
	}

	// 返回建议的新文件名
	nameWithoutExt := strings.TrimSuffix(filePath, filepath.Ext(filePath))
	return nameWithoutExt + correctExt, nil
}

// detectFileType 检测文件类型
func (c *BookConverter) detectFileType(header []byte) string {
	if len(header) < 4 {
		return "unknown"
	}

	for _, matcher := range fileTypeMatchers {
		if matcher.match(header) {
			return matcher.fileType
		}
	}

	return "unknown"
}

func isZipHeader(header []byte) bool {
	return header[0] == 0x50 && header[1] == 0x4B
}

func isRarHeader(header []byte) bool {
	return header[0] == 0x52 && header[1] == 0x61 && header[2] == 0x72 && header[3] == 0x21
}

func isPDFHeader(header []byte) bool {
	return header[0] == 0x25 && header[1] == 0x50 && header[2] == 0x44 && header[3] == 0x46
}

func is7zHeader(header []byte) bool {
	return len(header) >= 6 &&
		header[0] == 0x37 && header[1] == 0x7A &&
		header[2] == 0xBC && header[3] == 0xAF &&
		header[4] == 0x27 && header[5] == 0x1C
}

// typeToExtension 类型转扩展名
func (c *BookConverter) typeToExtension(fileType string) string {
	switch fileType {
	case "zip":
		return ".cbz"
	case "rar":
		return ".cbr"
	case "7z":
		return ".cb7"
	case "pdf":
		return ".pdf"
	default:
		return ""
	}
}

// IsSupportedFormat 检查是否为支持的转换格式
func (c *BookConverter) IsSupportedFormat(filePath string) bool {
	ext := strings.ToLower(filepath.Ext(filePath))
	return ext == ".cbr" || ext == ".rar" || ext == ".cb7" || ext == ".7z"
}

// BatchConvert 批量转换
func (c *BookConverter) BatchConvert(sourcePaths []string, outputDir string) []ConversionResult {
	results := make([]ConversionResult, len(sourcePaths))

	for i, path := range sourcePaths {
		result, _ := c.ConvertToZip(path, outputDir)
		results[i] = *result
	}

	return results
}
