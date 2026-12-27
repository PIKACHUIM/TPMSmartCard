package backend

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func migrationRepoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// migrationTempRoot 构造只包含界面文案配置的临时 root，不读写真实安装目录。
func migrationTempRoot(t *testing.T) string {
	t.Helper()
	src := migrationRepoRoot(t)
	root := t.TempDir()
	locales := filepath.Join(src, "resources", "Config", "locales")
	entries, err := os.ReadDir(locales)
	if err != nil {
		t.Fatal(err)
	}
	dstLocales := filepath.Join(root, "Config", "locales")
	if err := os.MkdirAll(dstLocales, 0700); err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(locales, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dstLocales, entry.Name()), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	desktop, err := os.ReadFile(filepath.Join(src, "resources", "Config", "desktop.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Config", "desktop.json"), desktop, 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

// migrationIsolateUserState 把用户配置和家目录重定向到临时目录，避免污染真实环境。
func migrationIsolateUserState(t *testing.T) (home, appdata string) {
	t.Helper()
	home = t.TempDir()
	appdata = t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", appdata)
	t.Setenv("TPMSMART_LANG", "en")
	gitConfig := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", gitConfig)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_SSH_COMMAND", "")
	t.Setenv("GIT_SSH", "")
	return home, appdata
}

// migrationNewClient 创建纯 Go 后端客户端并注册清理；label 为 nil 时保留 appearance 加载出的文案。
func migrationNewClient(t *testing.T, labels Values) *Client {
	t.Helper()
	c, err := Start(migrationTempRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if c == nil {
		t.Fatal("Start 返回空 Client")
	}
	if labels != nil {
		c.labels = labels
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Errorf("关闭 Client 失败: %v", err)
		}
	})
	return c
}

func migrationAssertMigrated(t *testing.T, method string, r Result, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s 返回 Go 错误: %v", method, err)
	}
	migrationAssertNoCompat(t, method, r)
	if r.Error != "" {
		t.Fatalf("%s 返回错误: %q", method, r.Error)
	}
}

func migrationAssertNoCompat(t *testing.T, method string, r Result) {
	t.Helper()
	for _, bad := range []string{"msg_file_not_found", "DesktopBackend.exe", "完整兼容性", "兼容性才支持"} {
		if strings.Contains(r.Error, bad) || strings.Contains(r.Message, bad) {
			t.Fatalf("%s 命中未迁移兜底文案 %q: error=%q message=%q", method, bad, r.Error, r.Message)
		}
	}
}

func migrationTestCert(t *testing.T, name string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(20261227),
		Subject:      pkix.Name{CommonName: name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func TestMigrationAppearanceContract(t *testing.T) {
	_, appdata := migrationIsolateUserState(t)
	c := migrationNewClient(t, nil)

	// 只读查询：不得创建或改动任何用户配置文件。
	r, err := c.Call("appearance", nil)
	migrationAssertMigrated(t, "appearance", r, err)
	if r.Locale != "en" {
		t.Fatalf("appearance Locale = %q, 期望 en", r.Locale)
	}
	if r.Version != version || len(r.Languages) < 2 || len(r.Labels) == 0 || r.Labels["navCert"] == "" {
		t.Fatalf("appearance 元数据缺失: version=%q languages=%d labels=%d", r.Version, len(r.Languages), len(r.Labels))
	}
	for _, key := range []string{"language", "background", "appearance", "font", "sidebar", "transparent", "preset"} {
		if _, ok := r.Prefs[key]; !ok {
			t.Fatalf("appearance Prefs 缺少 UI 需要的键 %q: %v", key, r.Prefs)
		}
	}
	if r.Prefs["language"] != "system" {
		t.Fatalf("appearance 默认 language = %q", r.Prefs["language"])
	}
	settingsPath := filepath.Join(appdata, "TPMSmartCard", "settings.json")
	if _, err := os.Stat(settingsPath); !os.IsNotExist(err) {
		t.Fatalf("只读 appearance 不应写 settings.json: %v", err)
	}

	// 写入也只在重定向后的临时 APPDATA 内进行。
	r, err = c.Call("appearance", Values{
		"language": "en", "appearance": "dark", "font": "maple",
		"sidebar": "expanded", "transparent": "on", "preset": "tech", "background": "",
	})
	migrationAssertMigrated(t, "appearance(change)", r, err)
	if r.Locale != "en" || r.Prefs["language"] != "en" || r.Prefs["appearance"] != "dark" ||
		r.Prefs["font"] != "maple" || r.Prefs["sidebar"] != "expanded" ||
		r.Prefs["transparent"] != "on" || r.Prefs["preset"] != "tech" {
		t.Fatalf("appearance 写入回显不符合预期: locale=%q prefs=%v", r.Locale, r.Prefs)
	}
	var saved map[string]string
	if err := readJSON(settingsPath, &saved); err != nil {
		t.Fatalf("appearance 应写入临时 APPDATA: %v", err)
	}
	if saved["language"] != "en" || saved["preset"] != "tech" || saved["appearance"] != "dark" {
		t.Fatalf("settings.json 内容不符合预期: %v", saved)
	}
}

func TestMigrationStartupStatusContract(t *testing.T) {
	_, appdata := migrationIsolateUserState(t)
	c := migrationNewClient(t, nil)

	// 仅查询状态，不执行任何会写注册表或计划任务的 action。
	r, err := c.Call("settings.startup", nil)
	migrationAssertMigrated(t, "settings.startup", r, err)
	if r.State == nil {
		t.Fatal("settings.startup 未返回 State")
	}
	for _, key := range []string{"app", "builtin", "opensc"} {
		if r.State[key] == "" {
			t.Fatalf("settings.startup State 缺少 UI 需要的键 %q: %v", key, r.State)
		}
	}
	for _, key := range []string{"app", "builtin"} {
		if v := r.State[key]; v != "True" && v != "False" {
			t.Fatalf("settings.startup State[%q] = %q, 期望 True/False", key, v)
		}
	}
	if r.State["builtin"] != "False" {
		t.Fatalf("隔离配置下 builtin 应为 False: %q", r.State["builtin"])
	}
	if _, err := os.Stat(filepath.Join(appdata, "TPMSmartCard", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("settings.startup 查询不应创建 settings.json: %v", err)
	}
}

func TestMigrationSSHSettingsReadOnlyContract(t *testing.T) {
	home, appdata := migrationIsolateUserState(t)
	// 隔离 PATH 与 git 配置，状态查询不会调用真实 git 或系统 ssh。
	t.Setenv("PATH", t.TempDir())
	c := migrationNewClient(t, Values{
		"fail":                      "fail",
		"msg_set_ssh_state_running": "running",
		"msg_set_ssh_state_stopped": "stopped",
		"msg_set_ssh_cert":          "cert: %s",
		"msg_set_ssh_cert_none":     "none",
		"msg_set_ssh_keys":          "keys: %d",
		"msg_set_ssh_check_git":     "git: %s (%s)",
		"msg_set_ssh_git_native":    "native",
	})

	for _, p := range []Values{nil, {}, {"action": "migration-unknown-action"}} {
		r, err := c.Call("settings.ssh", p)
		migrationAssertMigrated(t, "settings.ssh", r, err)
		if r.State == nil {
			t.Fatalf("settings.ssh(%v) 未返回 State", p)
		}
		for _, key := range []string{"summary", "running", "builtin", "register", "git"} {
			if _, ok := r.State[key]; !ok {
				t.Fatalf("settings.ssh(%v) State 缺少 UI 需要的键 %q: %v", p, key, r.State)
			}
		}
		for _, key := range []string{"running", "builtin", "register", "git"} {
			if v := r.State[key]; v != "True" && v != "False" {
				t.Fatalf("settings.ssh(%v) State[%q] = %q, 期望 True/False", p, key, v)
			}
		}
		if r.State["running"] != "False" || r.State["builtin"] != "False" || r.State["register"] != "False" || r.State["git"] != "False" {
			t.Fatalf("隔离环境下 SSH 状态应为全 False: %v", r.State)
		}
		if !strings.Contains(r.State["summary"], "stopped") || !strings.Contains(r.State["summary"], "cert: none") ||
			!strings.Contains(r.State["summary"], "git: - (PATH)") {
			t.Fatalf("settings.ssh summary 不符合预期: %q", r.State["summary"])
		}
		if r.State["summary"] == "" {
			t.Fatal("settings.ssh summary 为空")
		}
	}
	if sshAgentRunning() {
		t.Fatal("settings.ssh 只读查询不应启动 SSH agent")
	}
	if _, err := os.Stat(filepath.Join(home, ".ssh", "authorized_keys")); !os.IsNotExist(err) {
		t.Fatalf("settings.ssh 查询不应写 authorized_keys: %v", err)
	}
	if _, err := os.Stat(filepath.Join(appdata, "TPMSmartCard", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("settings.ssh 查询不应写 settings.json: %v", err)
	}
}

func TestMigrationProvidersAndTPMContract(t *testing.T) {
	migrationIsolateUserState(t)
	c := migrationNewClient(t, Values{
		"msg_set_tpm_fail":    "tpm query failed",
		"msg_set_startup_on":  "on",
		"msg_set_startup_off": "off",
		"msg_na":              "n/a",
	})

	// providers 调用系统 certutil -csplist，只读但受环境影响，允许失败，仅要求不 panic、不回落兼容层。
	// 注：Client.Call 统一返回 err == nil，环境错误放在 r.Error。
	r, err := c.Call("providers", nil)
	migrationAssertNoCompat(t, "providers", r)
	if err != nil {
		t.Fatalf("providers 返回了 Go 错误: %v", err)
	}
	if r.Error != "" {
		t.Logf("providers 在当前环境执行失败（已忽略，仅验证不 panic/不回落兼容层）: %q", r.Error)
	} else {
		for _, option := range r.Options {
			if strings.TrimSpace(option) == "" {
				t.Fatalf("providers 返回了空 Options 项: %v", r.Options)
			}
		}
	}

	// settings.tpm 调用系统 PowerShell Get-Tpm，只读；权限或 TPM 不可用时允许返回失败文案。
	r, err = c.Call("settings.tpm", nil)
	migrationAssertNoCompat(t, "settings.tpm", r)
	if err != nil {
		t.Fatalf("settings.tpm 返回 Go 错误: %v", err)
	}
	if r.Error != "" {
		if r.Error != "tpm query failed" {
			t.Fatalf("settings.tpm 返回了意外错误: %q", r.Error)
		}
		t.Log("settings.tpm 在当前环境无法读取 TPM（已忽略，仅验证不 panic/不回落兼容层）")
	} else {
		for _, key := range strings.Fields("manufacturer version present ready enabled activated owned") {
			if r.State[key] == "" {
				t.Fatalf("settings.tpm State 缺少 UI 需要的键 %q: %v", key, r.State)
			}
		}
	}
}

func TestMigrationPublicAndSSHOffContract(t *testing.T) {
	home, appdata := migrationIsolateUserState(t)
	raw := migrationTestCert(t, "Migration Demo")
	c := migrationNewClient(t, Values{
		"msg_ssh_reg_done":     "registered %d",
		"msg_ssh_unreg_done":   "unregistered %d",
		"msg_cert_out_ft_none": "missing cert",
		"msg_no_cert":          "no cert",
		"msg_error_ut":         "invalid",
		"msg_file_not_found":   "file not found",
	})
	c.items = []Item{{
		ID: "cert-1", Card: "card-1", Kind: "cert", Name: "Migration Demo",
		Fields: Values{"full_pem": raw, "cert_guid": "lab"},
	}}
	selection, err := json.Marshal([]string{"cert-1"})
	if err != nil {
		t.Fatal(err)
	}
	p := Values{"id": "cert-1", "card": "card-1", "selection": string(selection)}

	r, err := c.Call("public", p)
	migrationAssertMigrated(t, "public", r, err)
	if !strings.HasPrefix(r.Copy, "ecdsa-sha2-nistp256 ") || !strings.HasSuffix(r.Copy, "tpmsmartcard:Migration Demo") {
		t.Fatalf("public 结果不符合预期: %q", r.Copy)
	}

	// 未登记状态下 sshOff 只读取临时 authorized_keys，并把 register=false 写入临时 APPDATA。
	r, err = c.Call("sshOff", p)
	migrationAssertMigrated(t, "sshOff", r, err)
	if r.Message != "unregistered 1" {
		t.Fatalf("sshOff Message = %q", r.Message)
	}
	if _, err := os.Stat(filepath.Join(home, ".ssh", "authorized_keys")); !os.IsNotExist(err) {
		t.Fatalf("sshOff 不应创建 authorized_keys: %v", err)
	}
	settingsPath := filepath.Join(appdata, "TPMSmartCard", "settings.json")
	var settings map[string]json.RawMessage
	if err := readJSON(settingsPath, &settings); err != nil {
		t.Fatalf("sshOff 应只在临时 APPDATA 写 settings.json: %v", err)
	}
	var register bool
	if err := json.Unmarshal(settings[settingSSHReg], &register); err != nil || register {
		t.Fatalf("sshOff 后 ssh_agent_register 应为 false: %s %v", settings[settingSSHReg], err)
	}
	if sshAgentRunning() {
		t.Fatal("sshOff 不应启动 SSH agent")
	}
}

func TestMigrationSafeLocalContract(t *testing.T) {
	_, _ = migrationIsolateUserState(t)
	raw := migrationTestCert(t, "Local Export")
	c := migrationNewClient(t, Values{
		"msg_error_ut":         "invalid",
		"msg_cert_out_ft_none": "missing cert",
		"msg_no_cert":          "no cert",
		"fail":                 "fail",
	})
	c.items = []Item{{
		ID: "cert-1", Card: "card-1", Kind: "cert", Name: "Local Export",
		Fields: Values{"full_pem": raw, "cert_guid": "lab"},
	}}

	// about_update 无 action：纯本地信息，不访问网络。
	r, err := c.Call("settings.about_update", nil)
	migrationAssertMigrated(t, "settings.about_update", r, err)
	if r.Version != version || !strings.Contains(r.State["summary"], version) || !strings.Contains(r.State["summary"], repository) {
		t.Fatalf("settings.about_update 返回不符合预期: %+v", r)
	}

	// cardOps 参数校验分支：未确认时直接返回错误，不调用 admin/系统工具。
	r, err = c.Call("deleteCard", Values{"card": "card-1"})
	if err != nil {
		t.Fatalf("deleteCard(guard) 返回 Go 错误: %v", err)
	}
	migrationAssertNoCompat(t, "deleteCard(guard)", r)
	if r.Error != "invalid" {
		t.Fatalf("deleteCard 未确认应返回 invalid，实际 %q", r.Error)
	}

	// export：仅写临时目录中的 .crt 文件。
	dir := t.TempDir()
	target := filepath.Join(dir, "migration.crt")
	r, err = c.Call("export", Values{"id": "cert-1", "card": "card-1", "path": target})
	migrationAssertMigrated(t, "export", r, err)
	saved, err := os.ReadFile(target)
	if err != nil || string(saved) != raw {
		t.Fatalf("export 写入内容不一致: err=%v len=%d", err, len(saved))
	}
	r, err = c.Call("export", Values{"id": "cert-1", "card": "other", "path": filepath.Join(dir, "other.crt")})
	migrationAssertNoCompat(t, "export(cross-card)", r)
	if err != nil || r.Error != "missing cert" {
		t.Fatalf("export 跨卡应被拒绝: err=%v error=%q", err, r.Error)
	}
}
