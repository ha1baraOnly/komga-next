package image

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	_ "image/gif"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// ImageService 图片处理服务
type ImageService struct {
	thumbnailWidth  int
	thumbnailHeight int
	quality         int
}

// NewImageService 创建图片服务
func NewImageService() *ImageService {
	return &ImageService{
		thumbnailWidth:  300,
		thumbnailHeight: 0, // 自动计算高度保持比例
		quality:         85,
	}
}

// WithSize 设置缩略图尺寸
func (s *ImageService) WithSize(width, height int) *ImageService {
	s.thumbnailWidth = width
	s.thumbnailHeight = height
	return s
}

// WithQuality 设置 JPEG 质量
func (s *ImageService) WithQuality(quality int) *ImageService {
	s.quality = quality
	return s
}

// GenerateThumbnail 生成缩略图
func (s *ImageService) GenerateThumbnail(data []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	// 计算缩略图尺寸
	bounds := img.Bounds()
	width := s.thumbnailWidth
	height := s.thumbnailHeight

	if height == 0 {
		// 保持宽高比
		ratio := float64(bounds.Dy()) / float64(bounds.Dx())
		height = int(float64(width) * ratio)
	}

	// 简单缩放（实际项目中应使用更好的缩放算法）
	thumbnail := resize(img, width, height)

	// 编码为 JPEG
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, thumbnail, &jpeg.Options{Quality: s.quality}); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// GenerateThumbnailMaxEdge creates a JPEG at quality 85 without upscaling.
// Formats without a decoder retain their bytes and MIME until resizing support is added.
// Unlike WithSize, this operation does not mutate shared service configuration.
func (s *ImageService) GenerateThumbnailMaxEdge(ctx context.Context, data []byte, mediaType string, maxEdge int) ([]byte, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if maxEdge < 1 {
		return nil, "", fmt.Errorf("thumbnail max edge must be positive")
	}
	baseType, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(mediaType)), ";")
	switch baseType {
	case "image/avif", "image/heif", "image/heic", "image/jxl", "image/svg+xml":
		return data, mediaType, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("decode thumbnail image: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if largest := max(width, height); largest > maxEdge {
		width = max(1, int(float64(width)*float64(maxEdge)/float64(largest)))
		height = max(1, int(float64(height)*float64(maxEdge)/float64(largest)))
		dst := image.NewRGBA(image.Rect(0, 0, width, height))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, bounds, draw.Src, nil)
		img = dst
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, "", fmt.Errorf("encode thumbnail JPEG: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "image/jpeg", nil
}

// GenerateThumbnailFromFile 从文件生成缩略图
func (s *ImageService) GenerateThumbnailFromFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return s.GenerateThumbnail(data)
}

// SaveThumbnail 保存缩略图
func (s *ImageService) SaveThumbnail(data []byte, outputPath string) error {
	// 确保目录存在
	dir := filepath.Dir(outputPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	return os.WriteFile(outputPath, data, 0644)
}

// GetImageDimensions 获取图片尺寸
func (s *ImageService) GetImageDimensions(data []byte) (width, height int, err error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	return config.Width, config.Height, nil
}

// GetImageDimensionsFromReader 从 Reader 获取图片尺寸
func (s *ImageService) GetImageDimensionsFromReader(r io.Reader) (width, height int, err error) {
	config, _, err := image.DecodeConfig(r)
	if err != nil {
		return 0, 0, err
	}
	return config.Width, config.Height, nil
}

// ConvertToJPEG 转换为 JPEG
func (s *ImageService) ConvertToJPEG(data []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: s.quality}); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// ConvertToPNG 转换为 PNG
func (s *ImageService) ConvertToPNG(data []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// DetectMediaType 检测图片类型
func (s *ImageService) DetectMediaType(data []byte) string {
	if len(data) < 8 {
		return ""
	}

	// JPEG
	if data[0] == 0xFF && data[1] == 0xD8 {
		return "image/jpeg"
	}

	// PNG
	if data[0] == 0x89 && string(data[1:4]) == "PNG" {
		return "image/png"
	}

	// GIF
	if string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a" {
		return "image/gif"
	}

	// WebP
	if string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp"
	}

	return ""
}

// IsSupportedImage 检查是否支持的图片格式
func (s *ImageService) IsSupportedImage(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return true
	default:
		return false
	}
}

// resize 简单缩放实现
func resize(img image.Image, width, height int) image.Image {
	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()

	// 创建新图像
	dst := image.NewRGBA(image.Rect(0, 0, width, height))

	// 简单最近邻缩放
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			srcX := x * srcW / width
			srcY := y * srcH / height
			dst.Set(x, y, img.At(bounds.Min.X+srcX, bounds.Min.Y+srcY))
		}
	}

	return dst
}
