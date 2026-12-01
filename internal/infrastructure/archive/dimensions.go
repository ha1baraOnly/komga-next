package archive

import (
	"image"
	_ "image/gif"  // 注册 GIF 格式解码
	_ "image/jpeg" // 注册 JPEG 格式解码
	_ "image/png"  // 注册 PNG 格式解码
	"io"

	_ "golang.org/x/image/bmp"  // 注册 BMP 格式解码
	_ "golang.org/x/image/webp" // 注册 WebP 格式解码
)

// headerReadLimit 限制读取图片头部的最大字节数。
// JPEG 的 SOF 标记通常位于前几百字节,但部分编码器会嵌入较大的 JFIF/EXIF 头,
// 64 KiB 足以覆盖常规漫画页图片,同时避免为损坏文件读入过多数据。
const headerReadLimit = 64 * 1024

// DecodeImageDimensions 从图片流中解码尺寸。
// 只读取图片头部,调用方无需关闭或耗尽返回前的流。
// 无法识别或解码失败时返回 ok=false(如 AVIF/HEIC/JXL 等未注册格式)。
func DecodeImageDimensions(r io.Reader) (width, height int, ok bool) {
	config, _, err := image.DecodeConfig(io.LimitReader(r, headerReadLimit))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return 0, 0, false
	}
	return config.Width, config.Height, true
}
