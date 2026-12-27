package packaging

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func desktopDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "package.go")); err != nil {
		t.Fatalf("找不到 desktop/package.go：%v", err)
	}
	return dir
}

func goCommand(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(runtime.GOROOT(), "bin", "go.exe")
	if _, err := os.Stat(exe); err == nil {
		return exe
	}
	if exe, err := exec.LookPath("go"); err == nil {
		return exe
	}
	t.Fatal("找不到 go 工具链")
	return ""
}

func runPackage(t *testing.T, env []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(goCommand(t), append([]string{"run", "package.go"}, args...)...)
	cmd.Dir = desktopDir(t)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestPackageRejectsCompatFlag(t *testing.T) {
	out := filepath.Join(t.TempDir(), "compat")
	text, err := runPackage(t, nil, "-compat", "-out", out)
	if err == nil {
		t.Fatal("仍接受已移除的 -compat 参数")
	}
	if !strings.Contains(text, "-compat") || !strings.Contains(text, "纯 Go") {
		t.Fatalf("-compat 报错信息不够明确：\n%s", text)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Fatal("-compat 失败时仍创建了输出目录")
	}
}

func TestPackageRejectsInvalidVersion(t *testing.T) {
	out := filepath.Join(t.TempDir(), "bad-version")
	text, err := runPackage(t, []string{"TPMSMART_VERSION=1.2.3"}, "-out", out)
	if err == nil {
		t.Fatal("三段版本号应被拒绝（统一为两段 vX.Y）")
	}
	if !strings.Contains(text, "两段版本号") {
		t.Fatalf("版本校验报错信息不够明确：\n%s", text)
	}
}

func TestPackageRejectsUnsupportedArch(t *testing.T) {
	out := filepath.Join(t.TempDir(), "x86")
	text, err := runPackage(t, nil, "-arch", "x86", "-out", out)
	if err == nil {
		t.Fatal("x86 不应由纯 Go 打包器接受")
	}
	if !strings.Contains(text, "不支持的架构") {
		t.Fatalf("架构报错信息不够明确：\n%s", text)
	}
}

func TestInstallerServiceAutoStart(t *testing.T) {
	root := filepath.Join(desktopDir(t), "..")
	data, err := os.ReadFile(filepath.Join(root, "install.iss"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, part := range []string{
		"PrivilegesRequired=admin",
		"Name: \"autostart\"",
		"TaskAutoStart",
		"AUTOSTART_SERVICE_NAME = 'TPMSmartCardAutoStart'",
		"CreateServiceW",
		"ChangeServiceConfigW",
		"StartServiceW",
		"DeleteService",
		`ExpandConstant('{app}\SmartCardAPP.exe') + '" --service'`,
		"CurUninstallStepChanged",
		"RemoveAutoStartService",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("install.iss 缺少关键内容 %q", part)
		}
	}
	if strings.Contains(text, "level=\"asInvoker\"") {
		t.Error("install.iss 注释仍声称主程序为 asInvoker")
	}
}

// TestPackageContents 是完整集成测试：需要能编译 desktop 主程序（可能耗时较久）。
// 默认跳过，设置 TPMSMART_PACKAGE_TEST=1 启用。
func TestPackageContents(t *testing.T) {
	if os.Getenv("TPMSMART_PACKAGE_TEST") != "1" {
		t.Skip("设置 TPMSMART_PACKAGE_TEST=1 运行完整打包集成测试")
	}
	out := filepath.Join(t.TempDir(), "go-unified-package")
	text, err := runPackage(t, []string{"TPMSMART_VERSION=v2.1"}, "-out", out)
	if err != nil {
		t.Fatalf("打包失败：%v\n%s", err, text)
	}

	required := []string{
		"SmartCardAPP.exe",
		"licenses/LICENSE",
		"licenses/nsgo-LICENSE.txt",
		"licenses/nsgo-NOTICE.txt",
		"licenses/lucide-LICENSE.txt",
		"resources/Config/desktop.json",
		"resources/Config/global.json",
		"resources/Config/tsb.reg",
		"resources/Config/locales/zh-Hans.json",
		"resources/Config/locales/en.json",
		"resources/Config/myfont/MapleMono-LICENSE.txt",
		"resources/Config/iconer/icon02.png",
		"resources/OpenSC/opensc-tool.exe",
		"resources/OpenSC/OpenSC-0.25.1_win64-Light.msi",
		"resources/Import/TPMImport.exe",
		"resources/SSHCardAgent.exe",
		"resources/Fido/fido-go.exe",
		"resources/Fido/usbip/usbip.exe",
	}
	for _, name := range required {
		info, err := os.Stat(filepath.Join(out, filepath.FromSlash(name)))
		if err != nil {
			t.Errorf("产物缺少 %s：%v", name, err)
			continue
		}
		if info.IsDir() {
			t.Errorf("产物中 %s 应为文件", name)
		}
	}

	forbiddenNames := map[string]bool{
		"DesktopBackend.exe": true,
		"SmartCardWEB.exe":   true,
		"CertImport.exe":     true,
	}
	err = filepath.WalkDir(out, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(out, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		name := d.Name()
		lower := strings.ToLower(name)
		if relSlash == "." {
			return nil
		}
		if d.IsDir() {
			switch relSlash {
			case "Module", "lib", "Fido/src",
				"resources/Module", "resources/lib", "resources/Fido/src",
				"resources/Import/src":
				return filepath.SkipDir
			}
			if strings.Contains(lower, "cx_freeze") {
				return filepath.SkipDir
			}
			return nil
		}
		if forbiddenNames[name] {
			t.Errorf("产物不应包含 %s", relSlash)
		}
		if strings.HasSuffix(lower, ".py") || strings.HasSuffix(lower, ".pyc") {
			t.Errorf("产物不应包含 Python 文件：%s", relSlash)
		}
		if strings.HasPrefix(lower, "python") && (strings.HasSuffix(lower, ".dll") || strings.HasSuffix(lower, ".exe")) {
			t.Errorf("产物不应包含 Python 运行库：%s", relSlash)
		}
		if strings.HasPrefix(relSlash, "Module/") || strings.HasPrefix(relSlash, "resources/Module/") {
			t.Errorf("产物不应包含 Python Module 目录：%s", relSlash)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
