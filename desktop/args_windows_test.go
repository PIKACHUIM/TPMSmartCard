package main

import (
	"path/filepath"
	"testing"
)

func TestParseLaunchArgsService(t *testing.T) {
	got := parseLaunchArgs([]string{"--service"})
	if !got.service || got.minimized || got.backup != "" {
		t.Fatalf("--service 解析错误：%+v", got)
	}
	got = parseLaunchArgs([]string{"--SERVICE", "--minimized"})
	if !got.service || !got.minimized {
		t.Fatalf("大小写与组合参数解析错误：%+v", got)
	}
}

func TestParseLaunchArgsGUI(t *testing.T) {
	got := parseLaunchArgs([]string{"--minimized"})
	if got.service || !got.minimized || got.backup != "" {
		t.Fatalf("--minimized 解析错误：%+v", got)
	}
	tsb := filepath.Join(t.TempDir(), "backup.tsb")
	got = parseLaunchArgs([]string{tsb, "--minimized"})
	if got.service || !got.minimized {
		t.Fatalf("tsb 参数解析错误：%+v", got)
	}
	if want, _ := filepath.Abs(tsb); got.backup != want {
		t.Fatalf("tsb 路径 = %q，期望 %q", got.backup, want)
	}
	got = parseLaunchArgs([]string{"--unknown"})
	if got.service || got.minimized || got.backup != "" {
		t.Fatalf("未知参数不应产生副作用：%+v", got)
	}
}
