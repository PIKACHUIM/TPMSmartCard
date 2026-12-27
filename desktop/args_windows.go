package main

import (
	"path/filepath"
	"strings"
)

type launchOptions struct {
	service   bool
	minimized bool
	backup    string
}

// parseLaunchArgs 解析命令行：--service 为 Windows 服务模式（不初始化界面），
// --minimized 启动后隐藏到托盘，.tsb 参数直接进入还原流程。
func parseLaunchArgs(args []string) launchOptions {
	var opts launchOptions
	for _, arg := range args {
		switch strings.ToLower(arg) {
		case "--service":
			opts.service = true
		case "--minimized":
			opts.minimized = true
		default:
			if strings.EqualFold(filepath.Ext(arg), ".tsb") {
				if abs, err := filepath.Abs(arg); err == nil {
					opts.backup = abs
				} else {
					opts.backup = arg
				}
			}
		}
	}
	return opts
}
