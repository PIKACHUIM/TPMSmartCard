// Package layout 解析安装目录布局：兼容旧布局（资源直接在安装根）与新布局
// （资源位于 <installRoot>/resources，许可证位于 <installRoot>/licenses）。
package layout

import (
	"os"
	"path/filepath"
)

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// ResourceRoot 返回资源根目录：若 <installRoot>/resources/Config 是目录，
// 返回 <installRoot>/resources，否则返回 installRoot（旧布局）。
func ResourceRoot(installRoot string) string {
	if installRoot == "" {
		return ""
	}
	res := filepath.Join(installRoot, "resources")
	if isDir(filepath.Join(res, "Config")) {
		return res
	}
	return installRoot
}

// LicensesRoot 返回许可证根目录：若 <installRoot>/licenses 是目录，返回它，
// 否则返回 installRoot（旧布局）。
func LicensesRoot(installRoot string) string {
	if installRoot == "" {
		return ""
	}
	licenses := filepath.Join(installRoot, "licenses")
	if isDir(licenses) {
		return licenses
	}
	return installRoot
}
