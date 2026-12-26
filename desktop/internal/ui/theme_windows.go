package ui

import (
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// 与 XiaoheiFS 的 preset 保持同名；明暗、字体和导航宽度独立保存。
var presets = []string{"minimal", "executive", "tech", "gold", "cute", "glass"}

type tones struct{ accent, bg, paper, muted, line, ink, sub, selected uint32 }
type preset struct {
	radius, control, input, height, inset c.Points
	light, dark                           tones
}

var skins = map[string]preset{
	"minimal":   {8, 6, 6, 36, 10, tones{0x1677ff, 0xf5f7fa, 0xffffff, 0xf0f2f5, 0xd9dfe8, 0x1f2937, 0x667085, 0xe3eeff}, tones{0x69a9ff, 0x141a22, 0x1d2632, 0x263240, 0x394757, 0xedf2f7, 0xa4b1c1, 0x223e60}},
	"executive": {8, 6, 6, 38, 11, tones{0x147caf, 0xf0f5fa, 0xffffff, 0xeaf1f7, 0xd8e2ec, 0x10243a, 0x4c647b, 0xd9edf9}, tones{0x42c5ec, 0x081422, 0x0f2031, 0x11263a, 0x21405a, 0xedf6fc, 0x8eabc5, 0x123a50}},
	"tech":      {0, 0, 0, 32, 7, tones{0x0862d4, 0xedf5ff, 0xffffff, 0xe5f0ff, 0xb5cde9, 0x122b48, 0x526b87, 0xd5e9ff}, tones{0x54bcff, 0x081423, 0x102338, 0x163049, 0x285071, 0xe7f4ff, 0x9db9d0, 0x143e62}},
	"gold":      {10, 8, 8, 40, 11, tones{0xe8a020, 0xf7f8fa, 0xffffff, 0xeef1f6, 0xe2e8f0, 0x172033, 0x5b6a82, 0xffefd0}, tones{0xffb020, 0x0b1220, 0x121a29, 0x182335, 0x24314a, 0xe8eef7, 0x93a3b8, 0x49371e}},
	"cute":      {16, 22, 12, 44, 13, tones{0x187863, 0xedf9f3, 0xffffff, 0xddf4e9, 0xadd8c5, 0x20483c, 0x52756a, 0xd1f2e3}, tones{0x7bdfbc, 0x10231e, 0x1a352c, 0x24463b, 0x3f6b5a, 0xe5f7ed, 0xa1c9b8, 0x245345}},
	"glass":     {22, 14, 14, 42, 12, tones{0x435ac7, 0xeaf0fb, 0xf9fbff, 0xe3eafa, 0xb8c7e6, 0x243450, 0x586b8b, 0xdce5ff}, tones{0xa5b7ff, 0x10182d, 0x202d47, 0x2a3855, 0x516384, 0xeef3ff, 0xb2c0da, 0x354776}},
}

type palette struct {
	preset
	name                                                                             string
	bg, paper, ink, sub, accent, soft, line, on, danger, muted, active, nav, navText c.Color
}

func colors(name string, dark bool) palette {
	if _, ok := skins[name]; !ok {
		name = presets[0]
	}
	s := skins[name]
	t := s.light
	if dark {
		t = s.dark
	}
	p := palette{preset: s, name: name, bg: c.RGB(t.bg), paper: c.RGB(t.paper), ink: c.RGB(t.ink), sub: c.RGB(t.sub), accent: c.RGB(t.accent), soft: c.RGB(t.selected), line: c.RGB(t.line), muted: c.RGB(t.muted), on: c.RGB(0xffffff), danger: c.RGB(0xb83039)}
	p.active, p.nav, p.navText = p.accent, p.bg, p.sub
	if dark {
		p.on = c.RGB(0x081422)
		p.danger = c.RGB(0xffaca9)
	} else {
		switch name {
		case "gold":
			p.on = p.ink
			p.active = c.RGB(0x865400)
		case "minimal":
			p.active = c.RGB(0x075fce)
		case "executive":
			p.active = c.RGB(0x086994)
		}
	}
	if name == "executive" {
		p.nav = c.RGB(0x10243a)
		p.navText = c.RGB(0xc3d7ec)
	}
	return p
}
func (a *App) surface() S {
	s := S{Background: a.paper, BorderColor: a.line, BorderWidth: 1, CornerRadius: a.radius}
	if a.name == "glass" {
		s.Background = ui.Alpha(a.paper, 0.78)
		s.BackdropFilters = []c.Filter{c.Blur(14)}
		s.Gradients = []c.Gradient{c.LinearGradient(135, ui.Alpha(a.paper, 0.44), ui.Alpha(a.accent, 0.05))}
	}
	return s
}
func (a *App) transparent() bool { return a.config.Prefs["transparent"] == "on" }

// 与 CertumSigner 一样，让系统材质透过侧栏和卡片，文字不降透明度。
func (a *App) translucent(dark bool) {
	a.bg = c.Transparent
	a.navText = a.sub
	if dark {
		a.nav = c.RGBA(0x12151b, .58)
		a.paper = c.RGBA(0x161a20, .72)
		a.muted = c.RGBA(0x1b2028, .52)
		a.line = c.RGBA(0xffffff, .14)
	} else {
		a.nav = c.RGBA(0xffffff, .60)
		a.paper = c.RGBA(0xffffff, .74)
		a.muted = c.RGBA(0xf9fafb, .55)
		a.line = c.RGBA(0x101828, .12)
	}
}
func (a *App) applyMaterial() {
	material := c.WindowMaterialNone
	if a.transparent() {
		material = c.WindowMaterialAcrylic
	}
	desktop.SetWindowMaterial(a.cx, material)
	path := a.config.Prefs["background"]
	if !a.transparent() {
		path = ""
	}
	if path == a.wallpaperPath {
		return
	}
	a.wallpaperPath = path
	a.wallpaper = nil
	if path == "" {
		return
	}
	go func() {
		data := loadWallpaper(path)
		a.cx.Post(func() {
			if a.wallpaperPath == path {
				a.wallpaper = data
				if data == nil {
					a.warn("msg_file_not_found")
				} else {
					a.repaint()
				}
			}
		})
	}()
}
func loadWallpaper(path string) []byte {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	const limit = 16 << 20
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil
	}
	cfg, _, err := image.DecodeConfig(file)
	if err != nil || int64(cfg.Width)*int64(cfg.Height) > 40000000 {
		return nil
	}
	if _, err = file.Seek(0, 0); err != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(data) > limit {
		return nil
	}
	return data
}
func (a *App) background() []N {
	if !a.transparent() {
		return nil
	}
	full := S{Position: c.Absolute, Left: c.Pt(0), Top: c.Pt(0), Width: c.Pct(100), Height: c.Pct(100)}
	var layers []N
	if len(a.wallpaper) > 0 {
		layers = append(layers, c.Image{Source: c.ImageSource{Data: a.wallpaper}, ResizeMode: c.Cover, Style: full, TestID: "app-bg-image"})
	}
	full.Background = c.RGBA(0xffffff, .42)
	if a.cx.Dark() {
		full.Background = c.RGBA(0x0f1115, .52)
	}
	return append(layers, box(full))
}
func (a *App) chooseBackground() {
	a.cx.PickFiles(c.PickFilesOptions{Types: []string{".jpg", ".jpeg", ".png"}, Title: a.t("wallpaper"), TypesName: "JPEG / PNG"}, func(files []c.File, err error) {
		if err != nil {
			a.warn(err.Error())
			return
		}
		if len(files) > 0 {
			a.wallpaperPath = ""
			a.preference("background", files[0].Path)
		}
	})
}
