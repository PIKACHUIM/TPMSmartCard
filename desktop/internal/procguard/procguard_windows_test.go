package procguard

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectTargets(t *testing.T) {
	repo := filepath.Join(`C:\`, "Repo")
	out := filepath.Join(`D:\`, "OutDir")
	oldPkg := filepath.Join(repo, "artifacts", "go-unified-package")
	newPkg := filepath.Join(repo, "artifacts", "package", "win-x64")
	otherRepo := filepath.Join(`C:\`, "OtherRepo")

	processes := []Process{
		{PID: 100, Name: "SmartCardAPP.exe", Path: filepath.Join(oldPkg, "SmartCardAPP.exe")},
		{PID: 101, Name: "fido-go.exe", Path: filepath.Join(oldPkg, "Fido", "fido-go.exe")},
		{PID: 102, Name: "SmartCardAPP.exe", Path: filepath.Join(newPkg, "SmartCardAPP.exe")},
		{PID: 103, Name: "fido-go.exe", Path: filepath.Join(newPkg, "resources", "Fido", "fido-go.exe")},
		{PID: 104, Name: "SmartCardAPP.exe", Path: filepath.Join(otherRepo, "SmartCardAPP.exe")},
		{PID: 105, Name: "fido-go.exe", Path: filepath.Join(otherRepo, "Fido", "fido-go.exe")},
		{PID: 106, Name: "fido-go.exe", Path: filepath.Join(repo, "unrelated", "fido-go.exe")},
		{PID: 107, Name: "SmartCardAPP.exe", Path: filepath.Join(out, "SmartCardAPP.exe")},
		{PID: 108, Name: "fido-go.exe", Path: filepath.Join(out, "resources", "Fido", "fido-go.exe")},
		{PID: 109, Name: "fido-go.exe", Path: filepath.Join(out, "other", "fido-go.exe")},
		{PID: 110, Name: "notepad.exe", Path: filepath.Join(repo, "notepad.exe")},
		{PID: 111, Name: "SmartCardAPP.exe", Path: ""},
	}

	got := SelectTargets(processes, repo, out)
	wantPIDs := []uint32{100, 102, 107, 101, 103, 108}
	if len(got) != len(wantPIDs) {
		t.Fatalf("SelectTargets 得到 %d 项 %+v，期望 PID %v", len(got), got, wantPIDs)
	}
	seen := map[uint32]bool{}
	for _, proc := range got {
		seen[proc.PID] = true
	}
	for _, pid := range wantPIDs {
		if !seen[pid] {
			t.Fatalf("SelectTargets 缺少 PID %d：%+v", pid, got)
		}
	}
	for _, pid := range []uint32{104, 105, 106, 109, 110, 111} {
		if seen[pid] {
			t.Fatalf("SelectTargets 不应包含 PID %d：%+v", pid, got)
		}
	}
}

func TestSelectTargetsWithoutAppDoesNotKillFido(t *testing.T) {
	repo := filepath.Join(`C:\`, "Repo")
	processes := []Process{
		{PID: 1, Name: "fido-go.exe", Path: filepath.Join(repo, "resources", "Fido", "fido-go.exe")},
	}
	if got := SelectTargets(processes, repo); len(got) != 0 {
		t.Fatalf("没有运行中的 SmartCardAPP.exe 时不应结束 fido-go.exe：%+v", got)
	}
}

func TestTerminatePrintsOneLineAndSilentWhenEmpty(t *testing.T) {
	repo := filepath.Join(`C:\`, "Repo")
	proc := Process{PID: 42, Name: "SmartCardAPP.exe", Path: filepath.Join(repo, "SmartCardAPP.exe")}

	var buf bytes.Buffer
	killed := []uint32{}
	err := terminate([]Process{proc}, []string{repo}, func(pid uint32) error {
		killed = append(killed, pid)
		return nil
	}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(killed) != 1 || killed[0] != 42 {
		t.Fatalf("应结束 PID 42，实际 %v", killed)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "PID 42") {
		t.Fatalf("应只打印一行提示，实际 %q", buf.String())
	}

	buf.Reset()
	err = terminate(nil, []string{repo}, func(uint32) error {
		t.Fatal("没有目标进程时不应调用 kill")
		return nil
	}, &buf)
	if err != nil || buf.Len() != 0 {
		t.Fatalf("无进程时应静默成功：err=%v out=%q", err, buf.String())
	}
}

func TestTerminateReportsKillFailure(t *testing.T) {
	repo := filepath.Join(`C:\`, "Repo")
	proc := Process{PID: 7, Name: "SmartCardAPP.exe", Path: filepath.Join(repo, "SmartCardAPP.exe")}
	var buf bytes.Buffer
	err := terminate([]Process{proc}, []string{repo}, func(uint32) error {
		return errors.New("denied")
	}, &buf)
	if err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("kill 失败应返回错误：%v", err)
	}
}
