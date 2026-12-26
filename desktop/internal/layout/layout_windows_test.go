package layout

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResourceRoot(t *testing.T) {
	oldRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(oldRoot, "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := ResourceRoot(oldRoot); got != oldRoot {
		t.Fatalf("旧布局 ResourceRoot = %q，期望 %q", got, oldRoot)
	}

	newRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(newRoot, "resources", "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := ResourceRoot(newRoot), filepath.Join(newRoot, "resources"); got != want {
		t.Fatalf("新布局 ResourceRoot = %q，期望 %q", got, want)
	}

	fileRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(fileRoot, "resources"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fileRoot, "resources", "Config"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ResourceRoot(fileRoot); got != fileRoot {
		t.Fatalf("resources/Config 不是目录时应回退 installRoot，得到 %q", got)
	}
	if got := ResourceRoot(""); got != "" {
		t.Fatalf("空 installRoot 应返回空，得到 %q", got)
	}
}

func TestLicensesRoot(t *testing.T) {
	oldRoot := t.TempDir()
	if got := LicensesRoot(oldRoot); got != oldRoot {
		t.Fatalf("缺少 licenses 目录时应返回 installRoot，得到 %q", got)
	}

	newRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(newRoot, "licenses"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := LicensesRoot(newRoot), filepath.Join(newRoot, "licenses"); got != want {
		t.Fatalf("LicensesRoot = %q，期望 %q", got, want)
	}

	fileRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(fileRoot, "licenses"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LicensesRoot(fileRoot); got != fileRoot {
		t.Fatalf("licenses 为文件时应返回 installRoot，得到 %q", got)
	}
	if got := LicensesRoot(""); got != "" {
		t.Fatalf("空 installRoot 应返回空，得到 %q", got)
	}
}
