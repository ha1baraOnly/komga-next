package image

import (
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"

	_ "image/gif" // 支持 GIF 解码
	_ "image/png" // 支持 PNG 解码

	"golang.org/x/image/webp"
)

// MosaicGenerator 马赛克图像生成器
// 用于生成合集/阅读列表的缩略图
type MosaicGenerator struct {
	tileSize   int
	outputSize int
}

// NewMosaicGenerator 创建马赛克生成器
func NewMosaicGenerator(tileSize, outputSize int) *MosaicGenerator {
	if tileSize <= 0 {
		tileSize = 256
	}
	if outputSize <= 0 {
		outputSize = 512
	}
	return &MosaicGenerator{
		tileSize:   tileSize,
		outputSize: outputSize,
	}
}

// GenerateMosaic 从多个图片生成马赛克图
// images: 输入图片路径列表（最多使用前4张）
// outputPath: 输出图片路径
func (m *MosaicGenerator) GenerateMosaic(imagePaths []string, outputPath string) error {
	// 限制最多使用 4 张图片
	maxImages := 4
	if len(imagePaths) > maxImages {
		imagePaths = imagePaths[:maxImages]
	}

	// 如果没有图片，返回空白图
	if len(imagePaths) == 0 {
		return m.createBlankImage(outputPath)
	}

	// 如果只有 1 张图片，直接复制和缩放
	if len(imagePaths) == 1 {
		return m.createSingleImage(imagePaths[0], outputPath)
	}

	// 加载图片
	images := make([]image.Image, 0, len(imagePaths))
	for _, path := range imagePaths {
		img, err := m.loadImage(path)
		if err != nil {
			continue // 跳过无法加载的图片
		}
		images = append(images, img)
	}

	if len(images) == 0 {
		return m.createBlankImage(outputPath)
	}

	// 根据图片数量选择布局
	var mosaic image.Image
	switch len(images) {
	case 1:
		mosaic = m.resizeImage(images[0], m.outputSize, m.outputSize)
	case 2:
		mosaic = m.createTwoColumnMosaic(images)
	case 3:
		mosaic = m.createThreeImageMosaic(images)
	default: // 4 张或更多
		mosaic = m.createFourGridMosaic(images[:4])
	}

	return m.saveImage(mosaic, outputPath)
}

// loadImage 加载图片
func (m *MosaicGenerator) loadImage(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	// 尝试解码（支持 JPEG, PNG, GIF, WebP）
	img, _, err := image.Decode(file)
	if err != nil {
		// 尝试 WebP
		file.Seek(0, 0)
		img, err = webp.Decode(file)
		if err != nil {
			return nil, err
		}
	}

	return img, nil
}

// createBlankImage 创建空白图片
func (m *MosaicGenerator) createBlankImage(outputPath string) error {
	img := image.NewRGBA(image.Rect(0, 0, m.outputSize, m.outputSize))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.Gray{128}}, image.Point{}, draw.Src)
	return m.saveImage(img, outputPath)
}

// createSingleImage 创建单张图片的缩略图
func (m *MosaicGenerator) createSingleImage(imagePath, outputPath string) error {
	img, err := m.loadImage(imagePath)
	if err != nil {
		return m.createBlankImage(outputPath)
	}
	resized := m.resizeImage(img, m.outputSize, m.outputSize)
	return m.saveImage(resized, outputPath)
}

// createTwoColumnMosaic 创建两列布局
func (m *MosaicGenerator) createTwoColumnMosaic(images []image.Image) image.Image {
	mosaic := image.NewRGBA(image.Rect(0, 0, m.outputSize, m.outputSize))
	halfWidth := m.outputSize / 2

	for i, img := range images {
		if i >= 2 {
			break
		}
		resized := m.resizeImage(img, halfWidth, m.outputSize)
		x := i * halfWidth
		draw.Draw(mosaic, image.Rect(x, 0, x+halfWidth, m.outputSize), resized, image.Point{}, draw.Src)
	}

	return mosaic
}

// createThreeImageMosaic 创建三图布局（左边一大图，右边两小图）
func (m *MosaicGenerator) createThreeImageMosaic(images []image.Image) image.Image {
	mosaic := image.NewRGBA(image.Rect(0, 0, m.outputSize, m.outputSize))
	halfSize := m.outputSize / 2

	// 左边大图
	resized := m.resizeImage(images[0], halfSize, m.outputSize)
	draw.Draw(mosaic, image.Rect(0, 0, halfSize, m.outputSize), resized, image.Point{}, draw.Src)

	// 右上小图
	resized = m.resizeImage(images[1], halfSize, halfSize)
	draw.Draw(mosaic, image.Rect(halfSize, 0, m.outputSize, halfSize), resized, image.Point{}, draw.Src)

	// 右下小图
	resized = m.resizeImage(images[2], halfSize, halfSize)
	draw.Draw(mosaic, image.Rect(halfSize, halfSize, m.outputSize, m.outputSize), resized, image.Point{}, draw.Src)

	return mosaic
}

// createFourGridMosaic 创建四格布局
func (m *MosaicGenerator) createFourGridMosaic(images []image.Image) image.Image {
	mosaic := image.NewRGBA(image.Rect(0, 0, m.outputSize, m.outputSize))
	halfSize := m.outputSize / 2

	positions := []image.Point{
		{0, 0},
		{halfSize, 0},
		{0, halfSize},
		{halfSize, halfSize},
	}

	for i, img := range images {
		if i >= 4 {
			break
		}
		resized := m.resizeImage(img, halfSize, halfSize)
		pos := positions[i]
		draw.Draw(mosaic, image.Rect(pos.X, pos.Y, pos.X+halfSize, pos.Y+halfSize), resized, image.Point{}, draw.Src)
	}

	return mosaic
}

// resizeImage 缩放图片（简单的最近邻缩放）
func (m *MosaicGenerator) resizeImage(img image.Image, width, height int) image.Image {
	bounds := img.Bounds()
	srcWidth := bounds.Dx()
	srcHeight := bounds.Dy()

	dst := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			srcX := x * srcWidth / width
			srcY := y * srcHeight / height
			dst.Set(x, y, img.At(bounds.Min.X+srcX, bounds.Min.Y+srcY))
		}
	}

	return dst
}

// saveImage 保存图片为 JPEG
func (m *MosaicGenerator) saveImage(img image.Image, outputPath string) error {
	file, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer file.Close()

	return jpeg.Encode(file, img, &jpeg.Options{Quality: 85})
}
