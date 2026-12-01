package media

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	domainmodel "github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// PDFExtractorConfig PDF 提取器配置
type PDFExtractorConfig struct {
	// ImageType 输出图片类型 (jpeg, png)
	ImageType string
	// Resolution 渲染分辨率 DPI
	Resolution float64
	// ImageQuality JPEG 质量 (1-100)
	ImageQuality int
}

// DefaultPDFExtractorConfig 默认配置
var DefaultPDFExtractorConfig = &PDFExtractorConfig{
	ImageType:    "jpeg",
	Resolution:   150.0,
	ImageQuality: 85,
}

// PDFExtractor PDF 提取器
// 用于获取 PDF 页面信息和提取页面内容
type PDFExtractor struct {
	config *PDFExtractorConfig
}

// NewPDFExtractor 创建 PDF 提取器
func NewPDFExtractor(config *PDFExtractorConfig) *PDFExtractor {
	if config == nil {
		config = DefaultPDFExtractorConfig
	}
	return &PDFExtractor{config: config}
}

// PDFPage PDF 页面信息
type PDFPage struct {
	Number    int                    // 页码 (1-indexed)
	Width     int                    // 宽度 (像素)
	Height    int                    // 高度 (像素)
	Dimension *domainmodel.Dimension // 尺寸
}

// TypedBytes 带类型的字节数据
type TypedBytes struct {
	Data      []byte
	MediaType string
}

// GetPageCount 获取 PDF 页数
func (e *PDFExtractor) GetPageCount(ctx context.Context, path string) (int, error) {
	pageCount, err := api.PageCountFile(path)
	if err != nil {
		return 0, fmt.Errorf("failed to read PDF page count: %w", err)
	}
	return pageCount, nil
}

// GetPages 获取所有页面信息
func (e *PDFExtractor) GetPages(ctx context.Context, path string, analyzeDimensions bool) ([]PDFPage, error) {
	pageCount, err := api.PageCountFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read PDF page count: %w", err)
	}

	pages := make([]PDFPage, pageCount)
	for i := 0; i < pageCount; i++ {
		page := PDFPage{
			Number: i + 1,
		}

		// 获取页面尺寸 - 简化版本，使用默认尺寸
		if analyzeDimensions {
			// 默认 Letter 大小 (612 x 792 点)
			page.Width = 612
			page.Height = 792
			page.Dimension = &domainmodel.Dimension{
				Width:  612,
				Height: 792,
			}
		}

		pages[i] = page
	}

	return pages, nil
}

// ExtractPageAsPDF 提取单页为 PDF
func (e *PDFExtractor) ExtractPageAsPDF(ctx context.Context, path string, pageNumber int) (*TypedBytes, error) {
	// 读取 PDF 上下文
	pdfCtx, err := api.ReadContextFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read PDF context: %w", err)
	}

	// 验证页码
	if pageNumber < 1 || pageNumber > pdfCtx.PageCount {
		return nil, fmt.Errorf("invalid page number %d, PDF has %d pages", pageNumber, pdfCtx.PageCount)
	}

	// 创建只包含指定页面的新 PDF
	pageReader, err := api.ExtractPage(pdfCtx, pageNumber)
	if err != nil {
		return nil, fmt.Errorf("failed to extract page: %w", err)
	}

	pageBytes, err := io.ReadAll(pageReader)
	if err != nil {
		return nil, fmt.Errorf("failed to read extracted page bytes: %w", err)
	}

	return &TypedBytes{
		Data:      pageBytes,
		MediaType: "application/pdf",
	}, nil
}

// ExtractPageAsImage 渲染单页为图片（jpeg/png）
func (e *PDFExtractor) ExtractPageAsImage(ctx context.Context, path string, pageNumber int, format string) (*TypedBytes, error) {
	if pageNumber < 1 {
		return nil, fmt.Errorf("invalid page number %d", pageNumber)
	}

	outExt, mediaType, args, err := e.buildPdftoppmArgs(pageNumber, format)
	if err != nil {
		return nil, err
	}

	tmpDir, err := os.MkdirTemp("", "pdf-page-image-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp dir for PDF page rendering: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	outPrefix := filepath.Join(tmpDir, "page")
	args = append(args, path, outPrefix)

	cmd := exec.CommandContext(ctx, "pdftoppm", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf(
			"failed to render PDF page %d as %s: %w (%s)",
			pageNumber,
			mediaType,
			err,
			strings.TrimSpace(string(output)),
		)
	}

	renderedPath := outPrefix + "." + outExt
	imageBytes, err := os.ReadFile(renderedPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read rendered PDF page image: %w", err)
	}
	if len(imageBytes) == 0 {
		return nil, fmt.Errorf("rendered PDF page image is empty")
	}

	return &TypedBytes{
		Data:      imageBytes,
		MediaType: mediaType,
	}, nil
}

func (e *PDFExtractor) buildPdftoppmArgs(pageNumber int, format string) (outExt string, mediaType string, args []string, err error) {
	normalized := strings.ToLower(strings.TrimSpace(format))
	if normalized == "" {
		normalized = "jpeg"
	}
	if normalized == "jpg" {
		normalized = "jpeg"
	}

	args = []string{
		"-f", strconv.Itoa(pageNumber),
		"-l", strconv.Itoa(pageNumber),
		"-singlefile",
	}

	switch normalized {
	case "jpeg":
		outExt = "jpg"
		mediaType = "image/jpeg"
		args = append(args, "-jpeg")
		quality := 85
		if e.config != nil && e.config.ImageQuality > 0 {
			quality = e.config.ImageQuality
		}
		if quality < 1 {
			quality = 1
		}
		if quality > 100 {
			quality = 100
		}
		args = append(args, "-jpegopt", fmt.Sprintf("quality=%d", quality))
	case "png":
		outExt = "png"
		mediaType = "image/png"
		args = append(args, "-png")
	default:
		err = fmt.Errorf("unsupported PDF page image format: %s", format)
	}
	return
}

// ScaleDimension 根据配置缩放尺寸
func (e *PDFExtractor) ScaleDimension(dim domainmodel.Dimension) domainmodel.Dimension {
	scale := e.getScale(float64(dim.Width), float64(dim.Height))
	return domainmodel.Dimension{
		Width:  int(math.Round(float64(dim.Width) * scale)),
		Height: int(math.Round(float64(dim.Height) * scale)),
	}
}

// getScale 计算缩放比例
func (e *PDFExtractor) getScale(width, height float64) float64 {
	minDim := math.Min(width, height)
	if minDim == 0 {
		return 1.0
	}
	return e.config.Resolution / minDim
}

// GetMediaType 获取输出图片的 MIME 类型
func (e *PDFExtractor) GetMediaType() string {
	switch e.config.ImageType {
	case "png":
		return "image/png"
	case "jpeg", "jpg":
		return "image/jpeg"
	default:
		return "image/jpeg"
	}
}

// ValidatePDF 验证 PDF 文件
func (e *PDFExtractor) ValidatePDF(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("failed to open PDF: %w", err)
	}
	defer f.Close()

	return api.Validate(f, nil)
}

// GetPDFInfo 获取 PDF 信息
func (e *PDFExtractor) GetPDFInfo(path string) (*PDFInfo, error) {
	pdfCtx, err := api.ReadContextFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read PDF context: %w", err)
	}

	info := &PDFInfo{
		PageCount: pdfCtx.PageCount,
		Version:   pdfCtx.HeaderVersion.String(),
	}

	return info, nil
}

// IsPDFFile 检查是否为有效的 PDF 文件头
func IsPDFFile(r io.Reader) (bool, error) {
	header := make([]byte, 5)
	n, err := r.Read(header)
	if err != nil && err != io.EOF {
		return false, err
	}
	if n < 5 {
		return false, nil
	}
	return string(header) == "%PDF-", nil
}

// IsPDFFileByPath 通过路径检查是否为 PDF
func IsPDFFileByPath(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	return IsPDFFile(f)
}

// PDFInfo PDF 信息
type PDFInfo struct {
	PageCount int
	Title     string
	Author    string
	Subject   string
	Creator   string
	Producer  string
	Version   string
}
