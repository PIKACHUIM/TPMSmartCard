package main

import (
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"os"
	"path/filepath"
	"strings"
	"tpmsmartcard/desktop/internal/backend"
	"tpmsmartcard/desktop/internal/layout"
	"tpmsmartcard/desktop/internal/ui"
)

func hasConfigDir(root string) bool {
	for _, rel := range []string{"Config", filepath.Join("resources", "Config")} {
		if info, err := os.Stat(filepath.Join(root, rel)); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

func main() {
	exe, _ := os.Executable()
	base := filepath.Base(exe)
	installRoot := filepath.Dir(exe)
	if !hasConfigDir(installRoot) && !strings.EqualFold(base, "SmartCardAPP.exe") && !strings.EqualFold(base, "CertImport.exe") {
		installRoot, _ = filepath.Abs("..")
	}
	resRoot := layout.ResourceRoot(installRoot)
	a := &ui.App{Root: resRoot, InstallRoot: installRoot, Standalone: strings.EqualFold(base, "CertImport.exe")}
	hidden := false
	for _, arg := range os.Args[1:] {
		switch strings.ToLower(arg) {
		case "--minimized":
			hidden = true
		default:
			if strings.EqualFold(filepath.Ext(arg), ".tsb") {
				a.Backup, _ = filepath.Abs(arg)
			}
		}
	}
	c, err := backend.Start(installRoot)
	if err != nil {
		nsgo.Run(func(cx *core.Scope) core.Node {
			return core.Box("p-8", core.Text{Content: "启动失败: " + err.Error()})
		})
		return
	}
	defer c.Close()
	a.Call = c.Call
	a.NativeOnly = true
	if err := a.Init(); err != nil {
		nsgo.Run(func(cx *core.Scope) core.Node { return core.Box("p-8", core.Text{Content: err.Error()}) })
		return
	}
	opts := []nsgo.Option{nsgo.WindowSize(1600, 960), nsgo.WindowMaterial(core.WindowMaterialAcrylic), nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 550, MinHeight: 420}), nsgo.Appearance(a.Appearance())}
	if hidden && !a.Standalone && a.Backup == "" {
		opts = append(opts, nsgo.StartHidden())
	}
	nsgo.Run(a.Render, opts...)
}
