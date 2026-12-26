//go:build ignore

// 纯 Go 桌面程序打包器（唯一发布路径）。
//
// 在 desktop 目录运行：
//
//	go run package.go -out ../build/package/win-x64
//
// 可选环境变量 TPMSMART_VERSION（两段版本号，如 2.1 或 v2.1）会通过 ldflags
// 注入到桌面后端；不设置时默认 2.0。
package main

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"tpmsmartcard/desktop/internal/procguard"
)

const defaultVersion = "2.0"

var twoPartVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

const manifestTemplate = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="TPMSmartCard.Desktop" version="%s" processorArchitecture="*"/>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges>
    <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
  </requestedPrivileges></security></trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application>
    <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
  </application></compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
    <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
    <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2,PerMonitor</dpiAwareness>
  </windowsSettings></application>
</assembly>`

// normalizeVersion 接受两段版本号 X.Y（允许 v 前缀），返回不带 v 的 X.Y。
func normalizeVersion(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return defaultVersion, nil
	}
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if !twoPartVersion.MatchString(v) {
		return "", errors.New("TPMSMART_VERSION 必须是两段版本号（例如 2.1，可带 v 前缀）")
	}
	return v, nil
}

func version4(v string) string {
	return v + ".0.0"
}

func injectResources(file, icon, version string) error {
	ico, err := os.ReadFile(filepath.Join("..", "Config", "iconer", icon))
	if err != nil {
		return err
	}
	if len(ico) < 6 || binary.LittleEndian.Uint32(ico) != 0x10000 {
		return errors.New("无效 ICO 文件")
	}
	count := int(binary.LittleEndian.Uint16(ico[4:]))
	if count == 0 || len(ico) < 6+count*16 {
		return errors.New("无效图标目录")
	}
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	update := kernel.NewProc("UpdateResourceW")
	end := kernel.NewProc("EndUpdateResourceW")
	path, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	handle, _, e := kernel.NewProc("BeginUpdateResourceW").Call(uintptr(unsafe.Pointer(path)), 0)
	if handle == 0 {
		return e
	}
	defer func() {
		if handle != 0 {
			end.Call(handle, 1)
		}
	}()
	put := func(kind, id uintptr, data []byte) error {
		if len(data) == 0 {
			return os.ErrInvalid
		}
		ok, _, e := update.Call(handle, kind, id, 0, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
		if ok == 0 {
			return e
		}
		return nil
	}
	if err := put(24, 1, []byte(fmt.Sprintf(manifestTemplate, version4(version)))); err != nil {
		return err
	}
	group := append([]byte{}, ico[:6]...)
	for i := range count {
		entry := ico[6+i*16:]
		size := int(binary.LittleEndian.Uint32(entry[8:]))
		offset := int(binary.LittleEndian.Uint32(entry[12:]))
		if offset+size > len(ico) {
			return errors.New("图标数据截断")
		}
		if err := put(3, uintptr(i+1), ico[offset:offset+size]); err != nil {
			return err
		}
		group = append(group, entry[:12]...)
		group = binary.LittleEndian.AppendUint16(group, uint16(i+1))
	}
	if err := put(14, 1, group); err != nil {
		return err
	}
	ok, _, e := end.Call(handle, 0)
	handle = 0
	if ok == 0 {
		return e
	}
	return nil
}

func copyFile(src, dest string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	perm := os.FileMode(0644)
	if info, err := os.Stat(src); err == nil && info.Mode()&0111 != 0 {
		perm = 0755
	}
	return os.WriteFile(dest, data, perm)
}

func copyDir(src, dest string) error {
	if err := os.MkdirAll(dest, 0755); err != nil {
		return err
	}
	return os.CopyFS(dest, os.DirFS(src))
}

// copyImportRuntime 只复制当前架构的 TPMImport 顶层运行时文件（不复制源码/其他架构目录）。
func copyImportRuntime(out, arch string) error {
	src := filepath.Join("..", "Import")
	switch arch {
	case "amd64":
	case "arm64":
		src = filepath.Join(src, "arm64")
	default:
		return fmt.Errorf("缺少 %s 对应的 Import 运行时", arch)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	copied := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err := copyFile(filepath.Join(src, entry.Name()), filepath.Join(out, "resources", "Import", entry.Name())); err != nil {
			return err
		}
		copied++
	}
	if copied == 0 {
		return fmt.Errorf("Import 运行时目录为空：%s", src)
	}
	return nil
}

// copyFidoRuntime 只带 x64 FIDO2 运行期文件（fido-go.exe 与 usbip 驱动/工具），不带 src 源码。
func copyFidoRuntime(out, arch string) error {
	if arch != "amd64" {
		return nil
	}
	src := filepath.Join("..", "Fido")
	if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	exe := filepath.Join(src, "fido-go.exe")
	if _, err := os.Stat(exe); err != nil {
		return err
	}
	if err := copyFile(exe, filepath.Join(out, "resources", "Fido", "fido-go.exe")); err != nil {
		return err
	}
	usbip := filepath.Join(src, "usbip")
	if _, err := os.Stat(usbip); err != nil {
		return err
	}
	return copyDir(usbip, filepath.Join(out, "resources", "Fido", "usbip"))
}

// copySSHAgent 按架构带上 SSH 密钥代理（arm64 无官方构建，跳过）。
func copySSHAgent(out, arch string) error {
	if arch != "amd64" {
		return nil
	}
	src := filepath.Join("..", "SSHCardAgent.exe")
	if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return copyFile(src, filepath.Join(out, "resources", "SSHCardAgent.exe"))
}

func goCommand() string {
	goexe := filepath.Join(runtime.GOROOT(), "bin", "go.exe")
	if _, err := os.Stat(goexe); err == nil {
		return goexe
	}
	if path, err := exec.LookPath("go"); err == nil {
		return path
	}
	return goexe
}

func build(out, arch string) error {
	if arch != "amd64" && arch != "arm64" {
		return fmt.Errorf("不支持的架构：%s（纯 Go 打包仅支持 amd64 / arm64）", arch)
	}
	if out == "" {
		return errors.New("需要 -out")
	}
	version, err := normalizeVersion(os.Getenv("TPMSMART_VERSION"))
	if err != nil {
		return err
	}
	if _, err := os.Stat(out); err == nil {
		return fmt.Errorf("输出目录已存在：%s（请换一个目录或先删除旧目录）", out)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	goexe := goCommand()
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		return err
	}
	outAbs, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if err := procguard.Terminate(repoRoot, outAbs, os.Stderr); err != nil {
		return fmt.Errorf("结束运行中的程序失败：%w", err)
	}
	tmp, err := os.MkdirTemp("", "tpmsc-package-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	binaryPath := filepath.Join(tmp, "SmartCardAPP.exe")
	flags := "-H=windowsgui -s -w -X tpmsmartcard/desktop/internal/backend.version=" + version
	cmd := exec.Command(goexe, "build", "-mod=readonly", "-trimpath", "-ldflags="+flags, "-o", binaryPath, ".")
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if err := injectResources(binaryPath, "icon02.ico", version); err != nil {
		return err
	}

	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	if err := copyFile(binaryPath, filepath.Join(out, "SmartCardAPP.exe")); err != nil {
		return err
	}

	// 配置目录完整随包（locales / myfont / iconer / desktop.json / global.json / tsb.reg / cacert 等）。
	resOut := filepath.Join(out, "resources")
	if err := copyDir(filepath.Join("..", "Config"), filepath.Join(resOut, "Config")); err != nil {
		return err
	}
	if err := copyDir(filepath.Join("..", "OpenSC"), filepath.Join(resOut, "OpenSC")); err != nil {
		return err
	}
	if err := copyImportRuntime(out, arch); err != nil {
		return err
	}
	if err := copyFidoRuntime(out, arch); err != nil {
		return err
	}
	if err := copySSHAgent(out, arch); err != nil {
		return err
	}
	licensesOut := filepath.Join(out, "licenses")
	if err := copyFile(filepath.Join("..", "LICENSE"), filepath.Join(licensesOut, "LICENSE")); err != nil {
		return err
	}

	module, err := exec.Command(goexe, "list", "-m", "-f", "{{.Dir}}", "github.com/nsgo-dev/nsgo").Output()
	if err != nil {
		return err
	}
	for src, name := range map[string]string{"LICENSE": "nsgo-LICENSE.txt", "NOTICE": "nsgo-NOTICE.txt", "icons/lucide/LICENSE": "lucide-LICENSE.txt"} {
		if err := copyFile(filepath.Join(strings.TrimSpace(string(module)), src), filepath.Join(licensesOut, name)); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	out := flag.String("out", "", "输出目录")
	arch := flag.String("arch", runtime.GOARCH, "目标架构（amd64 / arm64）")
	compat := flag.Bool("compat", false, "已废弃：Python 兼容打包已移除")
	flag.Parse()
	if flag.NArg() > 0 {
		log.Fatalf("未知参数：%s", strings.Join(flag.Args(), " "))
	}
	if *compat {
		log.Fatal("已统一为纯 Go 打包，-compat Python 兼容打包已移除；请去掉 -compat 后重新运行")
	}
	if err := build(*out, *arch); err != nil {
		log.Fatal(err)
	}
	fmt.Fprintf(os.Stderr, "已生成纯 Go 包：%s\n", *out)
}
