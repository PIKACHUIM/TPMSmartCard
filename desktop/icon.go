//go:build ignore

// 在 desktop 目录运行 go run icon.go，生成透明底预览和多分辨率 Windows 图标。
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func mix(a, b uint32, t float64) uint32 {
	t = min(1, max(0, t))
	var out uint32
	for shift := 0; shift <= 16; shift += 8 {
		out |= uint32(float64((a>>shift)&255)*(1-t)+float64((b>>shift)&255)*t+.5) << shift
	}
	return out
}
func pixel(x, y float64, small bool) uint32 {
	rect := func(cx, cy, w, h, r float64) bool {
		return math.Hypot(max(0, math.Abs(x-cx)-w/2+r), max(0, math.Abs(y-cy)-h/2+r)) <= r
	}
	// 后卡倾斜 14 度，留出透明切缝，在深浅背景下都保持两层轮廓。
	if !rect(51, 60, 90, 64, 13) {
		if rect(51, 60, 96, 70, 16) {
			return 0
		}
		dx, dy := x-47, y-43
		x, y = dx*.970296-dy*.241922, dx*.241922+dy*.970296
		if !rect(0, 0, 80, 57, 11) {
			return 0
		}
		return mix(0x00acbf, 0x6cf3d6, (x+39)/77)
	}
	// 白色 T 以三段铜箔触点收笔；小尺寸合并细线。
	base := mix(0x247fff, 0x3423b8, ((x-6)*.54+(y-28)*.84)/100)
	if !small && y < 30 {
		base = mix(base, 0x9fdcff, (30-y)*.23)
	}
	if rect(51, 48, 48, 10, 4) || rect(51, 61, 11, 35, 4) {
		return 0xffffff
	}
	if !small && (rect(34, 62, 11, 5, 2.5) || rect(68, 62, 11, 5, 2.5) || rect(34, 73, 11, 5, 2.5) || rect(68, 73, 11, 5, 2.5)) {
		return 0x99eaff
	}
	return base
}
func render(n int) []byte {
	im := image.NewNRGBA(image.Rect(0, 0, n, n))
	const samples = 5
	for j := range n {
		for i := range n {
			var r, g, b, a int
			for u := range samples {
				for v := range samples {
					scale := 100 / float64(n*samples)
					p := pixel((float64(i*samples+u)+.5)*scale, (float64(j*samples+v)+.5)*scale, n < 32)
					if p != 0 {
						r += int(p >> 16)
						g += int(p >> 8 & 255)
						b += int(p & 255)
						a++
					}
				}
			}
			if a > 0 {
				im.SetNRGBA(i, j, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a * 255 / (samples * samples))})
			}
		}
	}
	var buf bytes.Buffer
	must(png.Encode(&buf, im))
	return buf.Bytes()
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}
	var header, data bytes.Buffer
	put := func(v any) { must(binary.Write(&header, binary.LittleEndian, v)) }
	put([3]uint16{0, 1, uint16(len(sizes))})
	for _, n := range sizes {
		img := render(n)
		put([4]byte{byte(n), byte(n), 0, 0})
		put([2]uint16{1, 32})
		put([2]uint32{uint32(len(img)), uint32(6 + 16*len(sizes) + data.Len())})
		data.Write(img)
	}
	must(os.WriteFile("../resources/Config/iconer/icon02.png", render(512), 0644))
	must(os.WriteFile("../resources/Config/iconer/icon02.ico", append(header.Bytes(), data.Bytes()...), 0644))
}
