package image

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestNewMosaicGenerator(t *testing.T) {
	gen := NewMosaicGenerator(0, 0)
	if gen == nil {
		t.Fatal("Expected non-nil generator")
	}
	if gen.tileSize != 256 {
		t.Errorf("Expected default tileSize 256, got %d", gen.tileSize)
	}
	if gen.outputSize != 512 {
		t.Errorf("Expected default outputSize 512, got %d", gen.outputSize)
	}

	gen = NewMosaicGenerator(128, 256)
	if gen.tileSize != 128 {
		t.Errorf("Expected tileSize 128, got %d", gen.tileSize)
	}
	if gen.outputSize != 256 {
		t.Errorf("Expected outputSize 256, got %d", gen.outputSize)
	}
}

func TestMosaicGenerator_ResizeImage(t *testing.T) {
	gen := NewMosaicGenerator(100, 100)

	// 创建测试图片
	src := image.NewRGBA(image.Rect(0, 0, 200, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 200; x++ {
			src.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 0, A: 255})
		}
	}

	// 缩放
	resized := gen.resizeImage(src, 50, 50)
	bounds := resized.Bounds()

	if bounds.Dx() != 50 || bounds.Dy() != 50 {
		t.Errorf("Expected 50x50, got %dx%d", bounds.Dx(), bounds.Dy())
	}
}

func TestMosaicGenerator_CreateBlankImage(t *testing.T) {
	gen := NewMosaicGenerator(100, 100)
	tmpDir := t.TempDir()
	outputPath := filepath.Join(tmpDir, "blank.jpg")

	err := gen.createBlankImage(outputPath)
	if err != nil {
		t.Fatalf("createBlankImage failed: %v", err)
	}

	// 验证文件存在
	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Error("Output file should exist")
	}
}

func createTestImage(t *testing.T, path string, width, height int, c color.Color) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, c)
		}
	}

	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	if err := jpeg.Encode(file, img, nil); err != nil {
		t.Fatal(err)
	}
}

func TestMosaicGenerator_GenerateMosaic_Empty(t *testing.T) {
	gen := NewMosaicGenerator(100, 200)
	tmpDir := t.TempDir()
	outputPath := filepath.Join(tmpDir, "mosaic.jpg")

	// 空列表
	err := gen.GenerateMosaic([]string{}, outputPath)
	if err != nil {
		t.Fatalf("GenerateMosaic failed: %v", err)
	}

	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Error("Output file should exist")
	}
}

func TestMosaicGenerator_GenerateMosaic_SingleImage(t *testing.T) {
	gen := NewMosaicGenerator(100, 200)
	tmpDir := t.TempDir()

	// 创建测试图片
	inputPath := filepath.Join(tmpDir, "input.jpg")
	createTestImage(t, inputPath, 300, 300, color.RGBA{R: 255, G: 0, B: 0, A: 255})

	outputPath := filepath.Join(tmpDir, "mosaic.jpg")
	err := gen.GenerateMosaic([]string{inputPath}, outputPath)
	if err != nil {
		t.Fatalf("GenerateMosaic failed: %v", err)
	}

	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Error("Output file should exist")
	}
}

func TestMosaicGenerator_GenerateMosaic_FourImages(t *testing.T) {
	gen := NewMosaicGenerator(100, 200)
	tmpDir := t.TempDir()

	// 创建 4 张测试图片
	colors := []color.Color{
		color.RGBA{R: 255, G: 0, B: 0, A: 255},
		color.RGBA{R: 0, G: 255, B: 0, A: 255},
		color.RGBA{R: 0, G: 0, B: 255, A: 255},
		color.RGBA{R: 255, G: 255, B: 0, A: 255},
	}

	var inputPaths []string
	for i, c := range colors {
		path := filepath.Join(tmpDir, "input"+string(rune('a'+i))+".jpg")
		createTestImage(t, path, 100, 100, c)
		inputPaths = append(inputPaths, path)
	}

	outputPath := filepath.Join(tmpDir, "mosaic.jpg")
	err := gen.GenerateMosaic(inputPaths, outputPath)
	if err != nil {
		t.Fatalf("GenerateMosaic failed: %v", err)
	}

	// 验证输出文件
	file, err := os.Open(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		t.Fatalf("Failed to decode output: %v", err)
	}

	bounds := img.Bounds()
	if bounds.Dx() != 200 || bounds.Dy() != 200 {
		t.Errorf("Expected 200x200 output, got %dx%d", bounds.Dx(), bounds.Dy())
	}
}

func TestMosaicGenerator_LoadImage_Nonexistent(t *testing.T) {
	gen := NewMosaicGenerator(100, 100)

	_, err := gen.loadImage("/nonexistent/file.jpg")
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}
