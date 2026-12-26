package attachment

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestCompressIfPossible_LargePNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2200, 1400))
	var seed uint32 = 123456789
	next := func() uint8 {
		seed = seed*1664525 + 1013904223
		return uint8(seed >> 24)
	}
	for y := 0; y < 1400; y++ {
		for x := 0; x < 2200; x++ {
			n := int(next()) % 24
			baseR := uint8(min(255, (x*255)/2200+n))
			baseG := uint8(min(255, (y*255)/1400+n))
			baseB := uint8(min(255, ((x+y)*128)/3600+n))
			img.SetRGBA(x, y, color.RGBA{baseR, baseG, baseB, 255})
		}
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	out, outName, ct, compressed := CompressIfPossible("scan_invoice.png", raw.Bytes())
	if !compressed {
		t.Fatalf("expected compression to succeed (orig=%d bytes)", raw.Len())
	}
	if len(out) >= raw.Len() {
		t.Fatalf("expected compressed size < original (%d >= %d)", len(out), raw.Len())
	}
	if outName != "scan_invoice.jpg" || ct != "image/jpeg" {
		t.Fatalf("unexpected output metadata: name=%q ct=%q", outName, ct)
	}
}

func TestCompressIfPossible_NonImageUnchanged(t *testing.T) {
	pdf := []byte("%PDF-1.4 sample content")
	out, outName, ct, compressed := CompressIfPossible("faktur.pdf", pdf)
	if compressed {
		t.Fatal("expected PDF to remain uncompressed")
	}
	if outName != "faktur.pdf" || ct != "application/pdf" || !bytes.Equal(out, pdf) {
		t.Fatalf("unexpected PDF output: name=%q ct=%q len=%d", outName, ct, len(out))
	}
}
