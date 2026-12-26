package attachment

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"path/filepath"
	"strings"
)

const (
	maxScanDimension = 1800
	scanJPEGQuality  = 75
)

// CompressIfPossible shrinks scanned JPG/PNG images (downscaling when larger
// than 1800px and re-encoding as JPEG q=75) when the result is strictly smaller
// than the input. Non-image files (PDF, Excel, etc.) are returned unchanged.
func CompressIfPossible(filename string, content []byte) (out []byte, outName string, contentType string, compressed bool) {
	ext := strings.ToLower(filepath.Ext(filename))
	if ct, ok := allowed[ext]; ok {
		contentType = ct
	} else {
		contentType = "application/octet-stream"
	}
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
		return content, filename, contentType, false
	}

	img, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return content, filename, contentType, false
	}

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return content, filename, contentType, false
	}

	resized := img
	if w > maxScanDimension || h > maxScanDimension {
		var nw, nh int
		if w >= h {
			nw = maxScanDimension
			nh = int(float64(h) * float64(maxScanDimension) / float64(w))
		} else {
			nh = maxScanDimension
			nw = int(float64(w) * float64(maxScanDimension) / float64(h))
		}
		if nw < 1 {
			nw = 1
		}
		if nh < 1 {
			nh = 1
		}
		resized = resizeNearest(img, nw, nh)
	}

	// Flatten alpha onto white background so scanned transparent PNGs render cleanly in JPEG.
	flat := flattenToWhite(resized)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: scanJPEGQuality}); err != nil {
		return content, filename, contentType, false
	}
	if buf.Len() >= len(content) {
		return content, filename, contentType, false
	}

	base := strings.TrimSuffix(filename, filepath.Ext(filename))
	if base == "" {
		base = "document"
	}
	return buf.Bytes(), base + ".jpg", "image/jpeg", true
}

func resizeNearest(src image.Image, newW, newH int) image.Image {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	for y := 0; y < newH; y++ {
		sy := sb.Min.Y + (y * sh / newH)
		for x := 0; x < newW; x++ {
			sx := sb.Min.X + (x * sw / newW)
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

func flattenToWhite(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			if a == 0xffff {
				dst.SetRGBA(x, y, color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), 255})
				continue
			}
			alpha := float64(a) / 65535.0
			inv := 1.0 - alpha
			nr := uint8(float64(r>>8)*alpha + 255.0*inv)
			ng := uint8(float64(g>>8)*alpha + 255.0*inv)
			nb := uint8(float64(bl>>8)*alpha + 255.0*inv)
			dst.SetRGBA(x, y, color.RGBA{nr, ng, nb, 255})
		}
	}
	return dst
}
