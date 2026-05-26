package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
)

func mustOpen(path string) image.Image {
	file, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		panic(err)
	}
	return img
}

func mustSave(path string, img image.Image) {
	file, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		panic(err)
	}
}

func clearRect(img *image.RGBA, rect image.Rectangle) {
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			img.SetRGBA(x, y, color.RGBA{})
		}
	}
}

func cropToCanvas(src image.Image, crop image.Rectangle, size int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, size, size))
	cropW := crop.Dx()
	cropH := crop.Dy()
	scaleX := float64(cropW) / float64(size)
	scaleY := float64(cropH) / float64(size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			sx := crop.Min.X + int(float64(x)*scaleX)
			sy := crop.Min.Y + int(float64(y)*scaleY)
			out.Set(x, y, src.At(sx, sy))
		}
	}
	return out
}

func main() {
	const sourcePath = "web/public/assets/office-sprites/boss-seat.png"
	src := mustOpen(sourcePath)
	bounds := src.Bounds()
	empty := image.NewRGBA(bounds)
	draw.Draw(empty, bounds, src, bounds.Min, draw.Src)
	clearRect(empty, image.Rect(390, 0, 725, 390))
	clearRect(empty, image.Rect(425, 265, 690, 440))
	mustSave("web/public/assets/office-sprites/boss-seat-empty.png", empty)

	boss := cropToCanvas(src, image.Rect(345, 0, 765, 420), 512)
	clearRect(boss, image.Rect(125, 330, 385, 512))
	mustSave("web/public/assets/office-sprites/boss-character-walking.png", boss)
}
