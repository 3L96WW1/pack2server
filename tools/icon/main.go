package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	out := "cmd/pack2server/app.ico"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	var images [][]byte
	for _, size := range sizes {
		img := render(size)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			panic(err)
		}
		images = append(images, buf.Bytes())
	}
	var file bytes.Buffer
	binary.Write(&file, binary.LittleEndian, uint16(0))
	binary.Write(&file, binary.LittleEndian, uint16(1))
	binary.Write(&file, binary.LittleEndian, uint16(len(images)))
	offset := 6 + 16*len(images)
	for i, data := range images {
		size := sizes[i]
		w := byte(size)
		h := byte(size)
		if size == 256 {
			w, h = 0, 0
		}
		file.WriteByte(w)
		file.WriteByte(h)
		file.WriteByte(0)
		file.WriteByte(0)
		binary.Write(&file, binary.LittleEndian, uint16(1))
		binary.Write(&file, binary.LittleEndian, uint16(32))
		binary.Write(&file, binary.LittleEndian, uint32(len(data)))
		binary.Write(&file, binary.LittleEndian, uint32(offset))
		offset += len(data)
	}
	for _, data := range images {
		file.Write(data)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(out, file.Bytes(), 0o644); err != nil {
		panic(err)
	}
}

func render(size int) *image.NRGBA {
	s := float64(size)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	// transparent background
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 0})
		}
	}
	// rounded gradient tile
	radius := s * 0.20
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if !insideRoundRect(float64(x)+0.5, float64(y)+0.5, s*0.035, s*0.035, s*0.93, s*0.93, radius) {
				continue
			}
			t := float64(y) / s
			c := lerp(color.NRGBA{18, 49, 45, 255}, color.NRGBA{24, 113, 91, 255}, t)
			// subtle diagonal highlight
			if x+y < size {
				c = lighten(c, 8)
			}
			img.SetNRGBA(x, y, c)
		}
	}
	// soft package shadow
	fillRoundRect(img, s*0.18, s*0.38, s*0.64, s*0.43, s*0.06, color.NRGBA{0, 0, 0, 55})
	// package body
	fillRoundRect(img, s*0.17, s*0.34, s*0.66, s*0.45, s*0.055, color.NRGBA{246, 251, 248, 255})
	// package top flap
	fillRect(img, s*0.17, s*0.32, s*0.83, s*0.45, color.NRGBA{223, 242, 234, 255})
	fillRect(img, s*0.17, s*0.43, s*0.83, s*0.455, color.NRGBA{184, 222, 209, 255})
	// server slots on package
	slotColor := color.NRGBA{25, 68, 61, 255}
	ledColor := color.NRGBA{117, 236, 176, 255}
	for i := 0; i < 3; i++ {
		y := s * (0.52 + float64(i)*0.085)
		fillRoundRect(img, s*0.24, y, s*0.52, s*0.052, s*0.018, slotColor)
		fillCircle(img, s*0.69, y+s*0.026, s*0.014, ledColor)
		fillRect(img, s*0.28, y+s*0.018, s*0.22, s*0.012, color.NRGBA{153, 202, 190, 255})
	}
	// arrow: small lime chevron top right
	drawChevron(img, s*0.76, s*0.22, s*0.12, color.NRGBA{174, 244, 170, 255})
	// bottom accent bar
	fillRoundRect(img, s*0.28, s*0.86, s*0.44, s*0.035, s*0.017, color.NRGBA{120, 220, 180, 255})
	return img
}

func insideRoundRect(x, y, rx, ry, rw, rh, r float64) bool {
	if x < rx || y < ry || x > rx+rw || y > ry+rh {
		return false
	}
	cx := math.Max(rx+r, math.Min(x, rx+rw-r))
	cy := math.Max(ry+r, math.Min(y, ry+rh-r))
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= r*r
}

func fillRoundRect(img *image.NRGBA, x, y, w, h, r float64, c color.NRGBA) {
	for py := int(y); py < int(y+h); py++ {
		for px := int(x); px < int(x+w); px++ {
			if insideRoundRect(float64(px)+0.5, float64(py)+0.5, x, y, w, h, r) {
				blendPixel(img, px, py, c)
			}
		}
	}
}

func fillRect(img *image.NRGBA, x, y, w, h float64, c color.NRGBA) {
	for py := int(y); py < int(y+h); py++ {
		for px := int(x); px < int(x+w); px++ {
			blendPixel(img, px, py, c)
		}
	}
}

func fillCircle(img *image.NRGBA, cx, cy, r float64, c color.NRGBA) {
	for py := int(cy - r); py <= int(cy+r); py++ {
		for px := int(cx - r); px <= int(cx+r); px++ {
			dx, dy := float64(px)+0.5-cx, float64(py)+0.5-cy
			if dx*dx+dy*dy <= r*r {
				blendPixel(img, px, py, c)
			}
		}
	}
}

func drawChevron(img *image.NRGBA, x, y, size float64, c color.NRGBA) {
	thickness := size * 0.28
	for i := 0; i < int(size); i++ {
		fillCircle(img, x+float64(i)*0.55, y+float64(i)*0.55, thickness*0.55, c)
		fillCircle(img, x+float64(i)*0.55, y+size-float64(i)*0.55, thickness*0.55, c)
	}
}

func blendPixel(img *image.NRGBA, x, y int, c color.NRGBA) {
	if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
		return
	}
	dst := img.NRGBAAt(x, y)
	a := float64(c.A) / 255
	img.SetNRGBA(x, y, color.NRGBA{
		R: uint8(float64(c.R)*a + float64(dst.R)*(1-a)),
		G: uint8(float64(c.G)*a + float64(dst.G)*(1-a)),
		B: uint8(float64(c.B)*a + float64(dst.B)*(1-a)),
		A: uint8(math.Max(float64(c.A), float64(dst.A))),
	})
}

func lerp(a, b color.NRGBA, t float64) color.NRGBA {
	return color.NRGBA{
		R: uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		G: uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		B: uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t),
		A: 255,
	}
}

func lighten(c color.NRGBA, n uint8) color.NRGBA {
	return color.NRGBA{min255(c.R + n), min255(c.G + n), min255(c.B + n), c.A}
}

func min255(v uint8) uint8 {
	if v > 245 {
		return 255
	}
	return v
}
