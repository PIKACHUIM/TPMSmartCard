package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"tpmsmartcard/desktop/internal/appservice"
	"tpmsmartcard/desktop/internal/backend"
	"tpmsmartcard/desktop/internal/layout"
	"tpmsmartcard/desktop/internal/singleinstance"
	"tpmsmartcard/desktop/internal/ui"
)

// claimGUIInstance 为 GUI 模式抢占全局单实例锁；--service 由 SCM 管理，不参与 GUI 单实例锁。
func claimGUIInstance(opts launchOptions, name string) (*singleinstance.Lock, bool, error) {
	if opts.service {
		return nil, false, nil
	}
	return singleinstance.Acquire(name)
}

func hasConfigDir(root string) bool {
	for _, rel := range []string{"Config", filepath.Join("resources", "Config")} {
		if info, err := os.Stat(filepath.Join(root, rel)); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

func main() {
	opts := parseLaunchArgs(os.Args[1:])
	if opts.service {
		// 服务模式由 SCM 以 SYSTEM 启动，不初始化界面，在活动用户会话里拉起 GUI。
		if err := appservice.Run(); err != nil {
			os.Exit(1)
		}
		return
	}
	// 在 GUI 初始化前抢占单实例锁：已有实例时唤起其窗口并立即退出第二个进程。
	lock, already, err := claimGUIInstance(opts, singleinstance.DefaultMutexName)
	if err != nil {
		nsgo.Run(func(cx *core.Scope) core.Node {
			return core.Box("p-8", core.Text{Content: "启动失败: " + err.Error()})
		})
		return
	}
	if already {
		// 登录自启（--minimized）与手动启动并发时不强行唤起已有窗口。
		if !opts.minimized {
			singleinstance.ActivateExistingWindow()
		}
		return
	}
	if lock != nil {
		defer lock.Release()
	}
	exe, _ := os.Executable()
	base := filepath.Base(exe)
	installRoot := filepath.Dir(exe)
	if !hasConfigDir(installRoot) && !strings.EqualFold(base, "SmartCardAPP.exe") && !strings.EqualFold(base, "CertImport.exe") {
		installRoot, _ = filepath.Abs("..")
	}
	resRoot := layout.ResourceRoot(installRoot)
	a := &ui.App{Root: resRoot, InstallRoot: installRoot, Standalone: strings.EqualFold(base, "CertImport.exe")}
	a.Backup = opts.backup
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
	optsList := []nsgo.Option{nsgo.WindowSize(1600, 960), nsgo.WindowMaterial(core.WindowMaterialAcrylic), nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 550, MinHeight: 420}), nsgo.Appearance(a.Appearance())}
	if opts.minimized && !a.Standalone && a.Backup == "" {
		optsList = append(optsList, nsgo.StartHidden())
	}
	nsgo.Run(a.Render, optsList...)
}
