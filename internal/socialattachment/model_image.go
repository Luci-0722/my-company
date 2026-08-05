package socialattachment

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxModelImageDimension = 2048
	maxModelImageBytes     = 4 << 20
	maxDecodedImagePixels  = 100_000_000
)

// ModelDataURL 读取本机缓存图片并生成适合模型输入的 data URL。
func ModelDataURL(path, mediaType string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(content) < 1 || int64(len(content)) > MaxFileBytes {
		return "", errors.New("图片大小无效")
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > maxDecodedImagePixels {
		return "", errors.New("图片尺寸无效")
	}
	decoded, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return "", errors.New("图片内容无法识别")
	}
	bounds := decoded.Bounds()
	if mediaType != "image/gif" && len(content) <= maxModelImageBytes && bounds.Dx() <= maxModelImageDimension && bounds.Dy() <= maxModelImageDimension {
		return fmt.Sprintf("data:%s;base64,%s", mediaType, base64.StdEncoding.EncodeToString(content)), nil
	}
	width, height := fitModelImage(bounds.Dx(), bounds.Dy(), maxModelImageDimension)
	for width >= 1 && height >= 1 {
		canvas := image.NewRGBA(image.Rect(0, 0, width, height))
		for index := range canvas.Pix {
			canvas.Pix[index] = 0xff
		}
		xdraw.CatmullRom.Scale(canvas, canvas.Bounds(), decoded, bounds, xdraw.Over, nil)
		for _, quality := range []int{88, 76, 64, 52} {
			var encoded bytes.Buffer
			if err := jpeg.Encode(&encoded, canvas, &jpeg.Options{Quality: quality}); err != nil {
				return "", err
			}
			if encoded.Len() <= maxModelImageBytes {
				return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes()), nil
			}
		}
		width = width * 3 / 4
		height = height * 3 / 4
	}
	return "", errors.New("图片无法压缩到模型输入限制内")
}

func fitModelImage(width, height, maximum int) (int, int) {
	if width < 1 || height < 1 {
		return 0, 0
	}
	if width <= maximum && height <= maximum {
		return width, height
	}
	if width >= height {
		return maximum, max(1, height*maximum/width)
	}
	return max(1, width*maximum/height), maximum
}
