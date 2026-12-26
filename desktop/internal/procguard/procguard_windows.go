// Package procguard 在打包/安装构建前结束本仓库或目标目录中运行的程序，
// 避免 SmartCardAPP.exe / fido-go.exe 占用文件导致构建或复制失败。
package procguard

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	appProcessName  = "SmartCardAPP.exe"
	fidoProcessName = "fido-go.exe"
)

// Process 描述一个运行中的进程及其可执行文件路径。
type Process struct {
	PID  uint32
	Name string
	Path string
}

// SelectTargets 从进程列表里挑出需要结束的进程：
//   - 可执行文件位于任一允许根目录下的 SmartCardAPP.exe；
//   - 与这些 SmartCardAPP.exe 关联的 fido-go.exe（位于其所在目录或其子目录内）。
func SelectTargets(processes []Process, roots ...string) []Process {
	allowed := make([]string, 0, len(roots))
	for _, root := range roots {
		if normalized := normalizePath(root); normalized != "" {
			allowed = append(allowed, normalized)
		}
	}
	var appDirs []string
	selected := map[uint32]Process{}
	var order []uint32
	for _, proc := range processes {
		if !isNamed(proc, appProcessName) || proc.Path == "" || !underAny(proc.Path, allowed) {
			continue
		}
		if _, exists := selected[proc.PID]; exists {
			continue
		}
		selected[proc.PID] = normalizedProcess(proc, appProcessName)
		order = append(order, proc.PID)
		appDirs = append(appDirs, filepath.Dir(normalizePath(proc.Path)))
	}
	if len(appDirs) == 0 {
		return nil
	}
	for _, proc := range processes {
		if !isNamed(proc, fidoProcessName) || proc.Path == "" {
			continue
		}
		if _, exists := selected[proc.PID]; exists {
			continue
		}
		dir := filepath.Dir(normalizePath(proc.Path))
		matched := false
		for _, appDir := range appDirs {
			if associatedFidoDir(dir, appDir) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		selected[proc.PID] = normalizedProcess(proc, fidoProcessName)
		order = append(order, proc.PID)
	}
	targets := make([]Process, 0, len(order))
	for _, pid := range order {
		targets = append(targets, selected[pid])
	}
	sort.SliceStable(targets, func(i, j int) bool {
		if targets[i].Name != targets[j].Name {
			return targets[i].Name < targets[j].Name
		}
		return targets[i].PID < targets[j].PID
	})
	return targets
}

// Terminate 枚举当前运行的进程并结束匹配项；没有匹配项时静默成功，
// 结束任意进程后向 log 输出一行提示。
func Terminate(repoRoot, outDir string, log io.Writer) error {
	processes, err := listWindowsProcesses()
	if err != nil {
		return err
	}
	return terminate(processes, []string{repoRoot, outDir}, killWindowsProcess, log)
}

func terminate(processes []Process, roots []string, kill func(uint32) error, log io.Writer) error {
	targets := SelectTargets(processes, roots...)
	if len(targets) == 0 {
		return nil
	}
	var killed []string
	var failures []error
	for _, proc := range targets {
		if err := kill(proc.PID); err != nil {
			failures = append(failures, fmt.Errorf("%s(PID %d): %w", proc.Name, proc.PID, err))
			continue
		}
		killed = append(killed, fmt.Sprintf("%s(PID %d)", proc.Name, proc.PID))
	}
	if len(killed) > 0 && log != nil {
		fmt.Fprintf(log, "已结束正在运行的程序：%s\n", strings.Join(killed, "、"))
	}
	return errors.Join(failures...)
}

func normalizedProcess(proc Process, fallbackName string) Process {
	name := proc.Name
	if name == "" {
		name = filepath.Base(proc.Path)
	}
	if name == "" {
		name = fallbackName
	}
	return Process{PID: proc.PID, Name: name, Path: proc.Path}
}

func isNamed(proc Process, want string) bool {
	if strings.EqualFold(proc.Name, want) {
		return true
	}
	return proc.Path != "" && strings.EqualFold(filepath.Base(proc.Path), want)
}

func normalizePath(path string) string {
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	path = filepath.Clean(path)
	trimmed := strings.TrimRight(path, `\/`)
	if trimmed == "" {
		return path
	}
	// 保留盘符根（如 C:\）末尾分隔符语义，避免变成 C:。
	if strings.HasSuffix(path, ":") {
		return path
	}
	return trimmed
}

// associatedFidoDir 判断 fido-go.exe 所在目录是否与 appDir 中运行的
// SmartCardAPP.exe 关联：同目录，或位于其 Fido / resources\Fido 子树。
func associatedFidoDir(dir, appDir string) bool {
	if strings.EqualFold(dir, appDir) {
		return true
	}
	for _, sub := range []string{"Fido", filepath.Join("resources", "Fido")} {
		if underOrEqual(dir, normalizePath(filepath.Join(appDir, sub))) {
			return true
		}
	}
	return false
}

func underAny(path string, roots []string) bool {
	for _, root := range roots {
		if underOrEqual(normalizePath(path), root) {
			return true
		}
	}
	return false
}

func underOrEqual(path, root string) bool {
	if path == "" || root == "" {
		return false
	}
	if strings.EqualFold(path, root) {
		return true
	}
	prefix := root
	if !strings.HasSuffix(prefix, string(filepath.Separator)) && !strings.HasSuffix(prefix, `\`) && !strings.HasSuffix(prefix, "/") {
		prefix += string(filepath.Separator)
	}
	return strings.HasPrefix(strings.ToLower(path), strings.ToLower(prefix))
}

func listWindowsProcesses() ([]Process, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var processes []Process
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if !strings.EqualFold(name, appProcessName) && !strings.EqualFold(name, fidoProcessName) {
			continue
		}
		processes = append(processes, Process{
			PID:  entry.ProcessID,
			Name: name,
			Path: processImagePath(entry.ProcessID),
		})
	}
	if err != nil && !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return processes, err
	}
	return processes, nil
}

func processImagePath(pid uint32) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(handle)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

func killWindowsProcess(pid uint32) error {
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) || errors.Is(err, windows.ERROR_NOT_FOUND) {
			return nil
		}
		return err
	}
	defer windows.CloseHandle(handle)
	if err := windows.TerminateProcess(handle, 1); err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) || errors.Is(err, windows.ERROR_NOT_FOUND) {
			return nil
		}
		return err
	}
	_, _ = windows.WaitForSingleObject(handle, 5000)
	return nil
}
