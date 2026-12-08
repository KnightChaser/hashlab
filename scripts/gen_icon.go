//go:build ignore

package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
)

var bits = [4][4]int{
	{1, 0, 1, 0},
	{0, 1, 0, 1},
	{1, 1, 0, 1},
	{0, 0, 1, 1},
}

func fillRect(img *image.RGBA, x0, y0, w, h int, c color.RGBA) {
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func strokeRect(img *image.RGBA, x0, y0, w, h, t int, c color.RGBA) {
	fillRect(img, x0, y0, w, t, c)
	fillRect(img, x0, y0+h-t, w, t, c)
	fillRect(img, x0, y0, t, h, c)
	fillRect(img, x0+w-t, y0, t, h, c)
}

func main() {
	const size = 512
	bg := color.RGBA{R: 0x10, G: 0x13, B: 0x18, A: 0xFF}
	panel := color.RGBA{R: 0x19, G: 0x1E, B: 0x26, A: 0xFF}
	border := color.RGBA{R: 0x34, G: 0x3D, B: 0x49, A: 0xFF}
	accent := color.RGBA{R: 0xE5, G: 0xC4, B: 0x5C, A: 0xFF}

	img := image.NewRGBA(image.Rect(0, 0, size, size))
	fillRect(img, 0, 0, size, size, panel)
	fillRect(img, 16, 16, size-32, size-32, bg)
	strokeRect(img, 16, 16, size-32, size-32, 4, border)

	const cell = 76
	const gap = 24
	const gridW = 4*cell + 3*gap // 376
	const start = (size - gridW) / 2

	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			x := start + c*(cell+gap)
			y := start + r*(cell+gap)
			if bits[r][c] == 1 {
				fillRect(img, x, y, cell, cell, accent)
			} else {
				fillRect(img, x, y, cell, cell, bg)
				strokeRect(img, x, y, cell, cell, 6, border)
			}
		}
	}

	f, err := os.Create("build/appicon.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}
