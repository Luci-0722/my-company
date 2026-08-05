package socialattachment

import (
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModelDataURLPreservesSmallPNG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "small.png")
	writeModelTestPNG(t, path, image.Rect(0, 0, 8, 8))
	dataURL, err := ModelDataURL(path, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(dataURL, "data:image/png;base64,") {
		t.Fatalf("小图片应保留原始 PNG：%s", dataURL[:min(len(dataURL), 64)])
	}
}

func TestModelDataURLUsesFirstGIFFrame(t *testing.T) {
	path := filepath.Join(t.TempDir(), "animated.gif")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	palette := color.Palette{color.Black, color.White}
	frames := &gif.GIF{
		Image: []*image.Paletted{
			image.NewPaletted(image.Rect(0, 0, 4, 4), palette),
			image.NewPaletted(image.Rect(0, 0, 4, 4), palette),
		},
		Delay: []int{0, 10},
	}
	if err := gif.EncodeAll(file, frames); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	dataURL, err := ModelDataURL(path, "image/gif")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(dataURL, "data:image/jpeg;base64,") {
		t.Fatalf("GIF 应转换为首帧 JPEG：%s", dataURL[:min(len(dataURL), 64)])
	}
	encoded := strings.TrimPrefix(dataURL, "data:image/jpeg;base64,")
	content, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(content) > maxModelImageBytes {
		t.Fatalf("模型图片大小无效：bytes=%d err=%v", len(content), err)
	}
}

func TestFitModelImageLimitsLongEdge(t *testing.T) {
	width, height := fitModelImage(4096, 1024, maxModelImageDimension)
	if width != 2048 || height != 512 {
		t.Fatalf("缩放尺寸不正确：%dx%d", width, height)
	}
}

func writeModelTestPNG(t *testing.T, path string, bounds image.Rectangle) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	picture := image.NewRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			picture.Set(x, y, color.RGBA{R: 20, G: 60, B: 100, A: 255})
		}
	}
	if err := png.Encode(file, picture); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
