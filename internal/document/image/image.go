// Package image 提供打印用图像解码（PNG/JPEG → RGBA）。
package image

import (
	"fmt"
	gimage "image"
	"image/jpeg"
	"image/png"
	"os"

	"github.com/print-agent/print-agent/internal/document"
)

// Load 按 MIME 解码图像文件为 RGBA。
func Load(path, mime string) (*gimage.RGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var img gimage.Image
	switch mime {
	case document.MIMEPNG:
		img, err = png.Decode(f)
	case document.MIMEJPEG:
		img, err = jpeg.Decode(f)
	default:
		return nil, fmt.Errorf("image: 不支持的图像格式 %q", mime)
	}
	if err != nil {
		return nil, fmt.Errorf("image: 解码失败: %w", err)
	}
	// 统一转 RGBA
	if rgba, ok := img.(*gimage.RGBA); ok {
		return rgba, nil
	}
	b := img.Bounds()
	out := gimage.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out, nil
}
