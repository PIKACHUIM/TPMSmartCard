package backend

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fidoTestEnv(t *testing.T) (string, string) {
	t.Helper()
	appdata := t.TempDir()
	home := t.TempDir()
	t.Setenv("APPDATA", appdata)
	t.Setenv("USERPROFILE", home)
	return appdata, t.TempDir()
}

func fidoTestLabels() Values {
	return Values{
		"fail":                    "fail",
		"warn":                    "warn",
		"msg_error_ut":            "invalid",
		"msg_fido_need_select":    "select a credential",
		"msg_fido_delete_ok":      "credential deleted",
		"msg_fido_delete_fail":    "delete failed",
		"msg_fido_runtime":        "Device: ",
		"msg_fido_check":          "Self-test",
		"msg_set_startup_off":     "Off",
		"msg_fido_pin_mode":       "PIN mode",
		"msg_fido_card_label":     "Card",
		"msg_fido_cred_rp":        "Site",
		"msg_fido_cred_rp_name":   "RP name",
		"msg_fido_cred_user":      "User",
		"msg_fido_cred_display":   "Display",
		"msg_fido_cred_created":   "Created",
		"msg_fido_cred_used":      "Last used",
		"msg_fido_cred_counter":   "Counter",
		"msg_fido_cred_id":        "Credential ID",
		"msg_fido_cred_uuid":      "UUID",
		"msg_fido_cred_card":      "Card",
		"msg_fido_pin_title":      "PIN title",
		"msg_fido_pin_card":       "PIN card",
		"msg_fido_pin_label":      "PIN label",
		"msg_fido_pin_ok":         "OK",
		"msg_fido_pin_cancel":     "Cancel",
		"msg_fido_pin_wrong":      "Wrong PIN",
		"msg_set_fido":            "FIDO2",
		"delete_cert_detail":      "detail",
		"msg_fido_confirm_delete": "confirm delete",
		"msg_fido_confirm_clear":  "confirm clear",
		"msg_fido_type":           "passkey",
	}
}

// fidoIsolatedService 返回不触碰真实设备/进程/网络的测试服务。
func fidoIsolatedService(root string, labels Values) *fidoService {
	svc := newFidoService(root)
	svc.setLabels(labels)
	svc.cardScanFn = func() []fidoCardIdentity { return nil }
	rt := svc.runtime
	rt.runtimeReadyFn = func() (bool, string) { return true, "运行文件齐全" }
	rt.driverStateFn = func() (string, string, *fidoDriverDef) {
		return "missing", "未安装 USB/IP 虚拟总线驱动（虚拟 FIDO 设备无法出现）", nil
	}
	rt.featuresFn = func() (bool, string) { return true, "clientpin v2" }
	rt.portOpenFn = func(int, time.Duration) bool { return false }
	rt.servicePIDFn = func() int { return 0 }
	rt.deviceAttachedFn = func() bool { return false }
	rt.isAdminFn = func() bool { return false }
	rt.sleepFn = func(time.Duration) {}
	rt.startWait = 20 * time.Millisecond
	rt.runFn = func(time.Duration, string, string, string, ...string) (int, string, error) {
		return 1, "", errors.New("unexpected command")
	}
	return svc
}

func fidoTestCredential(t *testing.T, guid, serial, name, pin, rp, user, credID string) (cardKey, entryUUID string) {
	t.Helper()
	store, err := fidoOpenStore(guid, serial, name, true)
	if err != nil {
		t.Fatal(err)
	}
	master, err := store.masterKey(pin)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := store.addCredential(master, map[string]any{
		"rp_id":             rp,
		"rp_name":           rp,
		"user_name":         user,
		"user_display_name": strings.ToUpper(user),
		"credential_id":     fidoStoreB64URLEncode([]byte(credID)),
		"counter":           2,
		"algorithm":         -7,
	}, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	return store.key, fidoStoreString(entry["uuid"])
}

func TestFidoDevnodeStatusClassification(t *testing.T) {
	cases := []struct {
		name       string
		status     uint32
		problem    uint32
		wantState  string
		wantText   string
		forbidText string
	}{
		{name: "started", status: 0x0180200B, problem: 0, wantState: "started", wantText: "设备已启动", forbidText: "未启动"},
		{name: "problem zero without DN_STARTED", status: 0x01802001, problem: 0, wantState: "present", wantText: "设备状态正常（问题码 0）", forbidText: "未启动"},
		{name: "disabled", status: 0x01802000, problem: 22, wantState: "problem", wantText: "设备已禁用（问题码 22）", forbidText: "未启动"},
		{name: "problem code", status: 0x01802400, problem: 10, wantState: "problem", wantText: "设备存在问题（问题码 10）", forbidText: "未启动"},
	}
	for _, tc := range cases {
		state, text := fidoClassifyDevnodeStatus(tc.status, tc.problem)
		if state != tc.wantState || !strings.Contains(text, tc.wantText) {
			t.Fatalf("%s: got (%q, %q), want state=%q text~%q", tc.name, state, text, tc.wantState, tc.wantText)
		}
		if tc.forbidText != "" && strings.Contains(text, tc.forbidText) {
			t.Fatalf("%s: text %q 不应包含 %q", tc.name, text, tc.forbidText)
		}
	}
}

func TestFidoDriverStateInstancesAndProblemZero(t *testing.T) {
	_, root := fidoTestEnv(t)
	rt := newFidoRuntime(root)
	rt.driverInstancesFn = func(d *fidoDriverDef) []string {
		if d.Name == "usbip_vhci_ude" {
			return []string{`ROOT\USB\0000`, `ROOT\VHCI_UDE\0000`}
		}
		return []string{d.Instance}
	}
	makeStates := func(states map[string][2]string) {
		rt.devnodeStateFn = func(instanceID string) (string, string) {
			if got, ok := states[instanceID]; ok {
				return got[0], got[1]
			}
			return "missing", "设备树里没有 " + instanceID
		}
	}

	// 本机形态：旧残留节点 problem=0 未置 DN_STARTED，真实实例已启动 -> 优先 ok。
	makeStates(map[string][2]string{
		`ROOT\USB\0000`:      {"started", "设备已启动"},
		`ROOT\VHCI_UDE\0000`: {"present", "设备状态正常（问题码 0）"},
	})
	if state, text, drv := rt.driverState(); state != "ok" || text != "USB/IP 虚拟总线已就绪（usbip_vhci_ude）" || drv == nil || drv.Name != "usbip_vhci_ude" {
		t.Fatalf("已启动实例应判定 ok: state=%q text=%q driver=%v", state, text, drv)
	}

	// 只有 problem=0 但未置 DN_STARTED 的节点：不应报“未启动”。
	makeStates(map[string][2]string{
		`ROOT\VHCI_UDE\0000`: {"present", "设备状态正常（问题码 0）"},
	})
	if state, text, _ := rt.driverState(); state != "ok" || strings.Contains(text, "未启动") || strings.Contains(text, "设备异常") {
		t.Fatalf("problem=0 的在场节点应判定可接受: state=%q text=%q", state, text)
	}

	// 禁用节点：明确异常，保留问题码说明。
	makeStates(map[string][2]string{
		`ROOT\VHCI_UDE\0000`: {"problem", "设备已禁用（问题码 22）"},
	})
	if state, text, drv := rt.driverState(); state != "stopped" || !strings.Contains(text, "设备异常") || !strings.Contains(text, "问题码 22") || drv == nil || drv.Name != "usbip_vhci_ude" {
		t.Fatalf("禁用节点应判定 stopped: state=%q text=%q", state, text)
	}

	// 第一候选缺失、第二候选正常/启动：应能回退到可用实例。
	makeStates(map[string][2]string{
		`USBIPWIN\VHCI\0000`: {"started", "设备已启动"},
	})
	if state, text, drv := rt.driverState(); state != "ok" || text != "USB/IP 虚拟总线已就绪（usbip_vhci）" || drv == nil || drv.Name != "usbip_vhci" {
		t.Fatalf("第二驱动实例应判定 ok: state=%q text=%q driver=%v", state, text, drv)
	}

	// 全部缺失：missing 文案不变。
	makeStates(map[string][2]string{})
	if state, text, drv := rt.driverState(); state != "missing" || text != "未安装 USB/IP 虚拟总线驱动（虚拟 FIDO 设备无法出现）" || drv != nil {
		t.Fatalf("全部缺失应判定 missing: state=%q text=%q driver=%v", state, text, drv)
	}

	// 状态查询失败：stopped 且说明原因。
	makeStates(map[string][2]string{
		`ROOT\USB\0000`: {"unknown", "设备节点存在，状态查询失败"},
	})
	if state, text, _ := rt.driverState(); state != "stopped" || !strings.Contains(text, "驱动状态未知") || !strings.Contains(text, "状态查询失败") {
		t.Fatalf("未知状态应判定 stopped: state=%q text=%q", state, text)
	}
}

func TestFidoSettingsAndMigration(t *testing.T) {
	_, root := fidoTestEnv(t)
	svc := fidoIsolatedService(root, fidoTestLabels())
	if got := svc.settings(); !got.Enabled || got.PinMode != "clientpin" || got.SettingsVersion != 1 {
		t.Fatalf("默认设置异常: %+v", got)
	}
	if _, err := svc.updateSettings(map[string]any{"pin_mode": "builtin", "active_card": "Card A", "session_timeout": 600}); err != nil {
		t.Fatal(err)
	}
	if got := svc.settings(); got.PinMode != "builtin" || got.ActiveCard != "Card A" || got.SessionTimeout != 600 || got.SettingsVersion != 1 {
		t.Fatalf("设置读写异常: %+v", got)
	}
	if svc.pinMode() != "builtin" {
		t.Fatalf("pinMode=%q", svc.pinMode())
	}

	// 1.7.0 迁移：旧版本 builtin + 支持 clientPIN -> 迁移到 clientpin，并写入 settings_version=2。
	if _, err := svc.updateSettings(map[string]any{"pin_mode": "builtin"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.migrateStartSettingsLocked(true, "clientpin v2"); err != nil {
		t.Fatal(err)
	}
	if got := svc.settings(); got.PinMode != "clientpin" || got.SettingsVersion != 2 {
		t.Fatalf("旧设置迁移不符: %+v", got)
	}
	// 已迁移后不再覆盖用户改回 builtin 的选择。
	if _, err := svc.updateSettings(map[string]any{"pin_mode": "builtin"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.migrateStartSettingsLocked(true, "clientpin v2"); err != nil {
		t.Fatal(err)
	}
	if got := svc.settings(); got.PinMode != "builtin" || got.SettingsVersion != 2 {
		t.Fatalf("已迁移版本不应再改 pin_mode: %+v", got)
	}

	// 设备端不支持 clientPIN：clientpin 自动退回 builtin，且版本号升到 2。
	appdata, _ := fidoTestEnv(t)
	_ = appdata
	if _, err := svc.updateSettings(map[string]any{"pin_mode": "clientpin", "settings_version": 1}); err != nil {
		t.Fatal(err)
	}
	if err := svc.migrateStartSettingsLocked(false, "旧设备端"); err != nil {
		t.Fatal(err)
	}
	if got := svc.settings(); got.PinMode != "builtin" || got.SettingsVersion != 2 {
		t.Fatalf("不支持 clientPIN 时应退回 builtin: %+v", got)
	}
}

func TestFidoServiceStatusMapping(t *testing.T) {
	_, root := fidoTestEnv(t)
	svc := fidoIsolatedService(root, fidoTestLabels())
	if _, err := svc.updateSettings(map[string]any{"pin_mode": "builtin", "active_card": "Card B"}); err != nil {
		t.Fatal(err)
	}
	svc.runtime.driverStateFn = func() (string, string, *fidoDriverDef) {
		return "ok", "USB/IP 虚拟总线已就绪（usbip_vhci_ude）", &fidoDrivers[0]
	}
	svc.runtime.featuresFn = func() (bool, string) { return true, "fido-go 2.0 clientpin" }
	svc.runtime.deviceAttachedFn = func() bool { return true }
	svc.cardScanFn = func() []fidoCardIdentity {
		return []fidoCardIdentity{{Name: "Card A", UUID: "SER-A", Reader: 0, Key: "key-a", Enabled: true, Bound: true, Count: 1}}
	}
	status := svc.status()
	if !status.Runtime || status.RuntimeText != "运行文件齐全" || status.Driver != "ok" ||
		status.DriverText != "USB/IP 虚拟总线已就绪（usbip_vhci_ude）" ||
		!status.Device || !status.ClientPINReady || status.ClientPINText != "fido-go 2.0 clientpin" ||
		status.Service || status.Session || status.Process || status.PID != 0 ||
		status.Settings["pin_mode"] != "builtin" || status.Settings["active_card"] != "Card B" {
		t.Fatalf("status 映射不符: %+v", status)
	}
	// 卡片枚举缓存与 include_disabled 过滤。
	if got := svc.cards(false, true); len(got) != 1 || got[0].Name != "Card A" || !got[0].Bound || got[0].Count != 1 {
		t.Fatalf("cards 结果不符: %+v", got)
	}
	svc.cardScanFn = func() []fidoCardIdentity { return nil } // 缓存命中，不应调用
	enabled := svc.cards(false, true)
	if len(enabled) != 1 || enabled[0].Name != "Card A" || !enabled[0].Bound || enabled[0].Count != 1 {
		t.Fatalf("cards 缓存结果不符: %+v", enabled)
	}
	svc.cardScanFn = func() []fidoCardIdentity {
		return []fidoCardIdentity{
			{Name: "Disabled Card", Enabled: false, Key: "key-b"},
			{Name: "Enabled Card", Enabled: true, Key: "key-c"},
		}
	}
	svc.invalidateCards()
	if got := svc.cards(false, false); len(got) != 1 || got[0].Name != "Enabled Card" {
		t.Fatalf("默认应过滤禁用卡: %+v", got)
	}
	if got := svc.cards(true, false); len(got) != 2 {
		t.Fatalf("include_disabled 应返回全部卡片: %+v", got)
	}
	// activeCard 只从启用的卡片中挑选（prefer 命中第一张）。
	if card, ok := svc.activeCardLocked("Disabled Card"); !ok || card.Name != "Enabled Card" {
		t.Fatalf("activeCard prefer 失败: %+v %v", card, ok)
	}
	svc.cardsCache = nil
	svc.cardScanFn = func() []fidoCardIdentity {
		return []fidoCardIdentity{{Name: "Enabled 1", Enabled: true}, {Name: "Enabled 2", Enabled: true}}
	}
	svc.pinCard = ""
	svc.settings()
	if _, err := svc.updateSettings(map[string]any{"active_card": "Enabled 2"}); err != nil {
		t.Fatal(err)
	}
	if card, ok := svc.activeCardLocked(""); !ok || card.Name != "Enabled 2" {
		t.Fatalf("activeCard 应使用设置卡片: %+v %v", card, ok)
	}
}

func TestFidoServicesAndCredentialDeleteClear(t *testing.T) {
	_, root := fidoTestEnv(t)
	keyA, uuidA := fidoTestCredential(t, "GUID-A", "SER-A", "Alpha", "12345678", "alpha.example", "alice", "cred-a")
	_, uuidB := fidoTestCredential(t, "GUID-B", "SER-B", "Beta", "12345678", "beta.example", "bob", "cred-b")

	c := &Client{root: root, labels: fidoTestLabels()}
	r, err := c.Call("services", Values{"public": "ignored"})
	if err != nil || r.Error != "" || len(r.Items) != 2 {
		t.Fatalf("services 失败: err=%v r=%+v", err, r)
	}
	if r.State["admin"] != "True" && r.State["admin"] != "False" {
		t.Fatalf("services.admin 格式异常: %v", r.State)
	}
	if _, ok := r.State["remote"]; !ok {
		t.Fatalf("services 缺少 remote: %v", r.State)
	}
	if _, ok := r.State["reg:one"]; ok {
		t.Fatalf("services 不应返回 reg: 键: %v", r.State)
	}
	first := r.Items[0]
	if first.Kind != "fido" || first.ID != "fido:"+uuidA || first.Card != "Alpha" ||
		first.Name != "alpha.example" || first.Summary != "alice" ||
		first.Fields["msg_fido_cred_rp"] != "alpha.example" ||
		first.Fields["msg_fido_cred_display"] != "ALICE" ||
		first.Fields["msg_fido_cred_counter"] != "2" ||
		first.Fields["msg_fido_cred_card"] != "Alpha" ||
		first.Fields["msg_fido_cred_uuid"] != uuidA ||
		first.Fields["msg_fido_cred_id"] != fidoStoreB64URLEncode([]byte("cred-a")) {
		t.Fatalf("passkey 映射不符: %+v", first)
	}

	// deleteItem / clear 参数校验。
	r, _ = c.Call("deleteItem", Values{"id": "fido:" + uuidA, "card": "Alpha"})
	if r.Error != "invalid" {
		t.Fatalf("未确认应返回无效参数: %+v", r)
	}
	r, _ = c.Call("clear", Values{"id": "bad", "card": "Alpha", "confirmed": "1"})
	if r.Error != "select a credential" {
		t.Fatalf("非 fido 的清空应提示选择凭据: %+v", r)
	}
	r, _ = c.Call("deleteItem", Values{"id": "fido:missing", "card": "Alpha", "confirmed": "1"})
	if r.Error != "select a credential" {
		t.Fatalf("找不到凭据应提示选择凭据: %+v", r)
	}

	// 删除单个（uuid）。
	r, _ = c.Call("deleteItem", Values{"id": "fido:" + uuidA, "card": "Alpha", "confirmed": "1"})
	if r.Error != "" || r.Message != "credential deleted" {
		t.Fatalf("deleteItem 结果不符: %+v", r)
	}
	rows := fidoListCredentials()
	if len(rows) != 1 || rows[0].UUID != uuidB {
		t.Fatalf("删除后凭据不符: %+v", rows)
	}

	// 按 credential_id 删除（复用的服务方法同时支持 uuid 与 credential_id）。
	svc := c.fidoService()
	if ok, err := svc.deleteCredential(keyA, "missing"); err != nil || ok {
		t.Fatalf("删除不存在凭据应 false,nil: %v %v", ok, err)
	}
	// 重新添加一条用于 credential_id 删除与 clear 测试。
	_, uuidC := fidoTestCredential(t, "GUID-A", "SER-A", "Alpha", "12345678", "gamma.example", "carol", "cred-c")
	if ok, err := svc.deleteCredential(keyA, fidoStoreB64URLEncode([]byte("cred-c"))); err != nil || !ok {
		t.Fatalf("按 credential_id 删除失败: %v %v", ok, err)
	}
	_, _ = uuidC, uuidB

	// clear：针对 fido 项清空整张卡并返回 FIDO2: 条数。
	_, _ = fidoTestCredential(t, "GUID-B", "SER-B", "Beta", "12345678", "beta2.example", "bob2", "cred-d")
	rows = fidoListCredentials()
	var betaRow fidoCredentialRow
	for _, row := range rows {
		if row.Card == "Beta" {
			betaRow = row
			break
		}
	}
	r, _ = c.Call("clear", Values{"id": "fido:" + betaRow.UUID, "card": "Beta", "confirmed": "1"})
	if r.Error != "" || r.Message != "FIDO2: 2" {
		t.Fatalf("clear 结果不符: %+v", r)
	}
	if rows = fidoListCredentials(); len(rows) != 0 {
		t.Fatalf("clear 后应无凭据: %+v", rows)
	}
}

func TestFidoCardScopeClearByCardIdentity(t *testing.T) {
	_, root := fidoTestEnv(t)
	fidoTestCredential(t, "GUID-C1", "SER-C1", "Card One", "12345678", "one.example", "alice", "cred-1")
	fidoTestCredential(t, "GUID-C1", "SER-C1", "Card One", "12345678", "two.example", "alice", "cred-2")
	fidoTestCredential(t, "GUID-C2", "SER-C2", "Card Two", "12345678", "other.example", "bob", "cred-3")

	labels := fidoTestLabels()
	labels["msg_fido_clear_ok"] = "cleared %d credential(s)"
	c := &Client{root: root, labels: labels}
	r, _ := c.Call("services", nil)
	if r.Error != "" || len(r.Items) != 3 {
		t.Fatalf("services 失败: %+v", r)
	}
	if r.Items[0].Fields["fido_card_serial"] == "" || r.Items[0].Fields["fido_card_guid"] == "" || r.Items[0].Fields["fido_card_key"] == "" {
		t.Fatalf("services 缺少卡片关联字段: %+v", r.Items[0].Fields)
	}

	// 未确认仍拒绝。
	r, _ = c.Call("clear", Values{"scope": "card", "card": "Card One", "card_name": "Card One", "confirmed": ""})
	if r.Error == "" {
		t.Fatal("未确认的卡片清空应被拒绝")
	}
	// 按扫描卡的序列号（card_uuid）匹配并清空，只影响该卡。
	r, _ = c.Call("clear", Values{"scope": "card", "card": "Microsoft Virtual Smart Card 0", "card_name": "Microsoft Virtual Smart Card 0", "uuid": "SER-C1", "confirmed": "1"})
	if r.Error != "" || r.Message != "cleared 2 credential(s)" {
		t.Fatalf("按序列号清空结果不符: %+v", r)
	}
	rows := fidoListCredentials()
	if len(rows) != 1 || rows[0].Card != "Card Two" {
		t.Fatalf("清空应只影响目标卡片: %+v", rows)
	}
	// 目标卡已有 0 条时保持幂等。
	r, _ = c.Call("clear", Values{"scope": "card", "card_name": "Card One", "uuid": "SER-C1", "confirmed": "1"})
	if r.Error != "" || r.Message != "cleared 0 credential(s)" {
		t.Fatalf("空卡清空结果不符: %+v", r)
	}
	// 只有名称也能匹配旧凭据库。
	fidoTestCredential(t, "GUID-C2", "SER-C2", "Card Two", "12345678", "third.example", "bob", "cred-4")
	r, _ = c.Call("clear", Values{"scope": "card", "card": "Card Two", "confirmed": "1"})
	if r.Error != "" || r.Message != "cleared 2 credential(s)" {
		t.Fatalf("按名称清空结果不符: %+v", r)
	}
	if rows = fidoListCredentials(); len(rows) != 0 {
		t.Fatalf("按名称清空后应无凭据: %+v", rows)
	}
}

func TestFidoStartStopFailureSemantics(t *testing.T) {
	_, root := fidoTestEnv(t)
	// 缺少运行文件：真实 runtimeReady 检查临时 root（不存在 Fido 目录）。
	svc := newFidoService(root)
	svc.setLabels(fidoTestLabels())
	ok, text := svc.start(false)
	if ok || !strings.Contains(text, "缺少运行文件") || !strings.Contains(text, "fido-go.exe") {
		t.Fatalf("缺少 fido-go.exe 应明确失败: ok=%v text=%q", ok, text)
	}
	if svc.lastError != text {
		t.Fatalf("lastError 未记录: %q vs %q", svc.lastError, text)
	}

	// 缺少驱动（未自动安装）应明确失败，且不会启动设备服务。
	svc2 := fidoIsolatedService(root, fidoTestLabels())
	ok, text = svc2.start(false)
	if ok || !strings.Contains(text, "USB/IP 虚拟总线驱动未就绪") {
		t.Fatalf("驱动未就绪应失败: ok=%v text=%q", ok, text)
	}

	// 无管理员权限：安装驱动失败信息可读。
	ok, lines := svc2.installDriver()
	if ok || len(lines) == 0 || !strings.Contains(lines[0], "需要管理员权限") {
		t.Fatalf("无管理员权限安装驱动应失败: ok=%v lines=%v", ok, lines)
	}

	// 启动设备服务：spawn 失败给出真实错误。
	rt := svc2.runtime
	rt.runtimeReadyFn = func() (bool, string) { return true, "运行文件齐全" }
	rt.driverStateFn = func() (string, string, *fidoDriverDef) {
		return "ok", "USB/IP 虚拟总线已就绪", &fidoDrivers[0]
	}
	rt.portOpenFn = func(int, time.Duration) bool { return false }
	rt.servicePIDFn = func() int { return 0 }
	rt.spawnFn = func(string, []string, string) error { return errors.New("access denied") }
	if ok, text := rt.startService(map[string]string{}, false, 20*time.Millisecond); ok || !strings.Contains(text, "启动设备服务失败: access denied") {
		t.Fatalf("spawn 失败应返回真实错误: ok=%v text=%q", ok, text)
	}

	// 进程启动但端口未监听：超时后明确失败（使用注入时钟/睡眠，不真正等待 8 秒）。
	rt.spawnFn = func(string, []string, string) error { return nil }
	rt.sleepFn = func(time.Duration) {}
	rt.servicePIDFn = func() int { return 0 }
	if ok, text := rt.startService(map[string]string{}, false, 15*time.Millisecond); ok || !strings.Contains(text, "设备服务启动失败") {
		t.Fatalf("端口未监听应失败: ok=%v text=%q", ok, text)
	}

	// 停止无法结束进程：返回可读错误。
	rt.servicePIDFn = func() int { return 4321 }
	rt.killPIDFn = func(int) bool { return false }
	if ok, text := rt.stopService(); ok || !strings.Contains(text, "无法结束设备服务进程（PID 4321）") {
		t.Fatalf("停止失败语义不符: ok=%v text=%q", ok, text)
	}
}

func TestFidoSettingsActionFields(t *testing.T) {
	_, root := fidoTestEnv(t)
	_, _ = fidoTestCredential(t, "GUID-F", "SER-F", "Fido Card", "12345678", "example.org", "demo", "cred-f")
	svc := fidoIsolatedService(root, fidoTestLabels())
	svc.cardScanFn = func() []fidoCardIdentity {
		return []fidoCardIdentity{
			{Name: "Fido Card", UUID: "SER-F", Reader: 0, Key: fidoStoreCardKey("GUID-F", "SER-F", "Fido Card"), Enabled: true, Bound: true, Count: 1},
			{Name: "Disabled Card", UUID: "SER-D", Reader: 1, Key: "key-d", Enabled: false},
		}
	}
	svc.runtime.driverStateFn = func() (string, string, *fidoDriverDef) {
		return "ok", "USB/IP 虚拟总线已就绪（usbip_vhci_ude）", &fidoDrivers[0]
	}
	svc.runtime.featuresFn = func() (bool, string) { return true, "clientpin v2" }
	svc.runtime.deviceAttachedFn = func() bool { return true }
	if _, err := svc.updateSettings(map[string]any{"pin_mode": "builtin", "active_card": "Fido Card"}); err != nil {
		t.Fatal(err)
	}
	c := &Client{root: root, labels: fidoTestLabels(), fidoSvc: svc}
	r, err := c.Call("settings.fido", Values{"action": "", "value": ""})
	if err != nil || r.Error != "" {
		t.Fatalf("settings.fido 读取失败: %v %+v", err, r)
	}
	if r.State["running"] != "False" || r.State["auto"] != "True" || r.State["mode"] != "builtin" || r.State["card"] != "Fido Card" {
		t.Fatalf("settings.fido State 不符: %+v", r.State)
	}
	if !strings.Contains(r.State["summary"], "USB/IP 虚拟总线已就绪") ||
		!strings.Contains(r.State["summary"], "Device: clientpin v2") ||
		!strings.Contains(r.State["summary"], "Self-test: Off") {
		t.Fatalf("settings.fido summary 不符: %q", r.State["summary"])
	}
	if len(r.Options) != 2 || r.Options[0] != "Fido Card" || r.Options[1] != "Disabled Card" {
		t.Fatalf("settings.fido Options 不符: %v", r.Options)
	}
	if len(r.Items) != 1 || r.Items[0].ID != "fido:"+fidoListCredentials()[0].UUID || r.Items[0].Fields["msg_fido_cred_rp"] != "example.org" {
		t.Fatalf("settings.fido Items 不符: %+v", r.Items)
	}

	// 开关 / 模式 / 卡片选择都写入设置，且不触碰服务进程（当前未运行）。
	r, _ = c.Call("settings.fido", Values{"action": "auto", "value": "0"})
	if r.Error != "" || r.State["auto"] != "False" || svc.settings().Enabled {
		t.Fatalf("auto 关闭失败: %+v settings=%+v", r, svc.settings())
	}
	r, _ = c.Call("settings.fido", Values{"action": "mode", "value": "clientpin"})
	if r.Error != "" || r.State["mode"] != "clientpin" || svc.settings().PinMode != "clientpin" {
		t.Fatalf("mode 切换失败: %+v", r)
	}
	r, _ = c.Call("settings.fido", Values{"action": "card", "value": ""})
	if r.Error != "" || r.State["card"] != "" || svc.settings().ActiveCard != "" {
		t.Fatalf("card=auto 失败: %+v", r)
	}
	r, _ = c.Call("settings.fido", Values{"action": "card", "value": "Fido Card"})
	if r.Error != "" || r.State["card"] != "Fido Card" {
		t.Fatalf("card 选择失败: %+v", r)
	}
	// 非法卡片/模式值不应写入。
	r, _ = c.Call("settings.fido", Values{"action": "card", "value": "Not A Card"})
	if r.Error != "" || r.State["card"] != "Fido Card" {
		t.Fatalf("非法卡片不应写入: %+v", r)
	}

	// start 在缺少 exe 时返回真实可读错误（消息 + fail 标签）。
	missing := newFidoService(root)
	missing.setLabels(fidoTestLabels())
	missing.cardScanFn = func() []fidoCardIdentity { return []fidoCardIdentity{} }
	missing.runtime.driverStateFn = func() (string, string, *fidoDriverDef) {
		return "missing", "未安装 USB/IP 虚拟总线驱动", nil
	}
	missing.runtime.featuresFn = func() (bool, string) { return false, "缺少 fido-go.exe" }
	missing.runtime.portOpenFn = func(int, time.Duration) bool { return false }
	missing.runtime.servicePIDFn = func() int { return 0 }
	missing.runtime.deviceAttachedFn = func() bool { return false }
	c2 := &Client{root: root, labels: fidoTestLabels(), fidoSvc: missing}
	r, _ = c2.Call("settings.fido", Values{"action": "start", "value": ""})
	if r.Error != "fail" || !strings.Contains(r.Message, "缺少运行文件") {
		t.Fatalf("settings.fido start 失败字段不符: %+v", r)
	}
}

func TestFidoCardForRequestAndDispatch(t *testing.T) {
	_, root := fidoTestEnv(t)
	_, _ = fidoTestCredential(t, "GUID-C", "SER-C", "Card C", "12345678", "login.example", "alice", "cred-c")
	svc := fidoIsolatedService(root, fidoTestLabels())
	svc.cardScanFn = func() []fidoCardIdentity {
		return []fidoCardIdentity{{Name: "Card C", UUID: "SER-C", Reader: 0, Key: fidoStoreCardKey("GUID-C", "SER-C", "Card C"), Enabled: true}}
	}
	// 无会话且卡片已有凭据但未绑定：需要弹窗绑定。
	req, err := fidoCBOREncode(map[any]any{1: "login.example", 2: []byte("hash")})
	if err != nil {
		t.Fatal(err)
	}
	card, needPIN, ok := svc.cardForRequestLocked(fidoCTAPCommandGetAssertion, req)
	if !ok || card.Name != "Card C" || !needPIN {
		t.Fatalf("cardForRequest 不符: card=%+v need=%v ok=%v", card, needPIN, ok)
	}
	// 无卡片时 MC/GA 交给平台弹 PIN（clientpin）或返回 cards 列表（builtin）。
	svc.cardScanFn = func() []fidoCardIdentity { return nil }
	svc.invalidateCards()
	resp := svc.dispatchIPC(fidoIPCCmdGetAssertion, []byte(`{"cbor_req":"`+fidoStoreB64Encode(req)+`"}`))
	if rv, _ := fidoAnyInt(resp["rv"]); rv != fidoCTAPStatusPINRequired {
		t.Fatalf("无卡片应返回 PIN_REQUIRED: %v", resp)
	}
	data, _ := resp["data"].(map[string]any)
	if clientPin, _ := data["platform_pin"].(bool); !clientPin {
		t.Fatalf("clientpin 模式应 platform_pin=true: %v", resp)
	}
	// GetInfo 与 Login（找不到卡片返回 0xA2）。
	infoResp := svc.dispatchIPC(fidoIPCCmdGetInfo, nil)
	if rv, _ := fidoAnyInt(infoResp["rv"]); rv != 0 {
		t.Fatalf("GetInfo 应成功: %v", infoResp)
	}
	loginResp := svc.dispatchIPC(fidoIPCCmdLogin, []byte(`{"card_uuid":"missing","pin":"12345678"}`))
	if rv, _ := fidoAnyInt(loginResp["rv"]); rv != 0xA2 {
		t.Fatalf("找不到卡片登录应返回 0xA2: %v", loginResp)
	}
}

func TestFidoFreshCardPromptsCardSelectionAndPIN(t *testing.T) {
	_, root := fidoTestEnv(t)
	svc := fidoIsolatedService(root, fidoTestLabels())
	card := fidoCardIdentity{
		Name: "Card New", UUID: "SER-NEW", Reader: 0, GUID: "GUID-NEW", Serial: "SER-NEW",
		Key: fidoStoreCardKey("GUID-NEW", "SER-NEW", "Card New"), Enabled: true,
	}
	svc.cardScanFn = func() []fidoCardIdentity { return []fidoCardIdentity{card} }
	if _, err := svc.updateSettings(map[string]any{"pin_mode": "clientpin"}); err != nil {
		t.Fatal(err)
	}
	// 卡片 PIN 校验成功（不碰真实 OpenSC）。
	if err := os.MkdirAll(filepath.Join(root, "OpenSC"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "OpenSC", "pkcs15-tool.exe"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
	svc.runtime.runFn = func(_ time.Duration, _ string, _ string, input string, args ...string) (int, string, error) {
		pin := strings.TrimSpace(input)
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--pin" {
				pin = args[i+1]
			}
		}
		if pin == "12345678" {
			return 0, "Verified PIN", nil
		}
		return 1, "Verification failed", nil
	}

	params, err := fidoCBOREncode(map[any]any{
		1: make([]byte, 32),
		2: map[any]any{"id": "www.token2.com", "name": "TOKEN2 FIDO2 Demo"},
		3: map[any]any{"id": []byte("token2_user"), "name": "token2_user", "displayName": "token2_user"},
		4: []any{map[any]any{"type": "public-key", "alg": fidoCTAPAlgorithmES256}},
		7: map[any]any{"rk": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	mcPayload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(params)})

	// clientpin 模式下 PIN 完全交给 Windows 安全中心对话框：未绑定的新卡也必须
	// 返回 platform_pin=true（不得带 cards 让 fido-go 再弹一个自定义 PIN 框）。
	resp := svc.dispatchIPC(fidoIPCCmdMakeCredential, mcPayload)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != fidoCTAPStatusPINRequired {
		t.Fatalf("全新卡片注册应先要求 PIN: %v", resp)
	}
	data, _ := resp["data"].(map[string]any)
	if platform, _ := data["platform_pin"].(bool); !platform {
		t.Fatalf("clientpin 模式应交回平台 PIN 对话框: %v", resp)
	}
	if cards, ok := data["cards"]; ok && cards != nil {
		t.Fatalf("平台 PIN 流程不应携带选卡/弹窗数据: %v", data)
	}

	// 平台先查剩余次数：还没有 PIN 时按 CTAP 规范返回 PIN_NOT_SET(0x35)，
	// 由平台走 setPIN 子命令把用户输入的 PIN 明文送进来。
	pinResp := dispatchFidoClientPIN(t, svc, map[any]any{1: 2, 2: fidoCTAPClientPINGetRetries}, fidoCTAPStatusPINNotSet)
	if pinResp != nil {
		t.Fatal("getRetries 应返回 PIN_NOT_SET 错误")
	}

	// setPIN：模拟 Windows 对话框把 PIN 明文加密后送入，后端用卡片校验。
	deviceKey := dispatchFidoGetKeyAgreement(t, svc, 2)
	platform := fidoCTAPTestNewPlatform(t, 2, deviceKey)
	wrongEnc := platform.newPinEnc(t, "00000000")
	wrongResp := dispatchFidoClientPIN(t, svc, map[any]any{
		1: 2, 2: fidoCTAPClientPINSetPIN, 3: platform.cose, 4: platform.auth(wrongEnc), 5: wrongEnc,
	}, fidoCTAPStatusPINInvalid)
	if wrongResp != nil {
		t.Fatal("错误 PIN 的 setPIN 应被拒")
	}
	if store, err := fidoResolveStore(card.GUID, card.Serial, card.Name, false); err != nil || (store != nil && store.hasPinVerifier()) {
		t.Fatalf("错误 PIN 不应写入 pin_verifier: %v %+v", err, store)
	}

	deviceKey = dispatchFidoGetKeyAgreement(t, svc, 2)
	platform = fidoCTAPTestNewPlatform(t, 2, deviceKey)
	goodEnc := platform.newPinEnc(t, "12345678")
	_ = dispatchFidoClientPIN(t, svc, map[any]any{
		1: 2, 2: fidoCTAPClientPINSetPIN, 3: platform.cose, 4: platform.auth(goodEnc), 5: goodEnc,
	}, 0)
	store, err := fidoResolveStore(card.GUID, card.Serial, card.Name, false)
	if err != nil || store == nil {
		t.Fatalf("未创建凭据库: %v", err)
	}
	if !store.bound() || !store.hasPinVerifier() || !store.checkPinVerifier(fidoPinDigest("12345678")) {
		t.Fatal("setPIN 成功后应写入 guard 与 pin_verifier")
	}
	if got := dispatchFidoGetRetries(t, svc); got != 8 {
		t.Fatalf("setPIN 成功后重试次数应恢复 8: %d", got)
	}

	// 平台拿 pinToken 后重试 MakeCredential（带 pinUvAuthParam），注册成功。
	deviceKey = dispatchFidoGetKeyAgreement(t, svc, 2)
	platform = fidoCTAPTestNewPlatform(t, 2, deviceKey)
	token := dispatchFidoGetToken(t, svc, platform, 2, "12345678")
	if len(token) != fidoTokenLength {
		t.Fatalf("pinToken 长度不正确: %d", len(token))
	}
	signed := map[any]any{
		1: make([]byte, 32),
		2: map[any]any{"id": "www.token2.com", "name": "TOKEN2 FIDO2 Demo"},
		3: map[any]any{"id": []byte("token2_user"), "name": "token2_user", "displayName": "token2_user"},
		4: []any{map[any]any{"type": "public-key", "alg": fidoCTAPAlgorithmES256}},
		7: map[any]any{"rk": true},
		8: fidoAuthCode(2, token, make([]byte, 32)),
		9: 2,
	}
	signedRaw, _ := fidoCBOREncode(signed)
	signedPayload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(signedRaw)})
	resp = dispatchFidoIPCTimed(t, svc, fidoIPCCmdMakeCredential, signedPayload, 2*time.Second)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != 0 {
		t.Fatalf("带 pinUvAuthParam 的注册失败: %v", resp)
	}
	if store, err = fidoResolveStore(card.GUID, card.Serial, card.Name, false); err != nil || store == nil || len(store.credentials()) != 1 {
		t.Fatalf("凭据未写入: %v %+v", err, store)
	}

	// 会话失效后，已绑定卡片回到平台 PIN 流程（platform_pin=true）。
	svc.invalidate(true)
	resp = svc.dispatchIPC(fidoIPCCmdMakeCredential, mcPayload)
	data, _ = resp["data"].(map[string]any)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != fidoCTAPStatusPINRequired {
		t.Fatalf("会话失效后应要求 PIN: %v", resp)
	}
	if platform, _ := data["platform_pin"].(bool); !platform {
		t.Fatalf("已绑定卡片应走平台 PIN 流程: %v", resp)
	}
}

func TestFidoRewrapAndInvalidateLocalBranches(t *testing.T) {
	_, root := fidoTestEnv(t)
	key, _ := fidoTestCredential(t, "GUID-RE", "SER-RE", "Rewrap Card", "12345678", "rewrap.example", "alice", "cred-re")
	store, err := fidoLoadStore(key)
	if err != nil || store == nil {
		t.Fatal(err)
	}
	oldMaster, err := store.masterKey("12345678")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.rememberMaster(oldMaster); err != nil {
		t.Fatal(err)
	}
	svc := fidoIsolatedService(root, fidoTestLabels())
	svc.cardScanFn = func() []fidoCardIdentity {
		return []fidoCardIdentity{{Name: "Rewrap Card", UUID: "SER-RE", Reader: 0, GUID: "GUID-RE", Serial: "SER-RE", Key: key, Enabled: true, Bound: true, Count: 1}}
	}

	// 找不到活跃卡片：明确失败，不伪造成功。
	ok, text := svc.rewrapAfterPinChange("No Such Card", "12345678", "87654321")
	if ok || !strings.Contains(text, "找不到卡片的凭据库") {
		t.Fatalf("无活跃卡应失败: %v %q", ok, text)
	}
	ok, text = svc.rewrapAfterUnblock("No Such Card", "87654321")
	if ok || !strings.Contains(text, "找不到卡片的凭据库") {
		t.Fatalf("无活跃卡 PUK 应失败: %v %q", ok, text)
	}
	// 改 PIN 后重新封装成功。
	ok, text = svc.rewrapAfterPinChange("Rewrap Card", "12345678", "87654321")
	if !ok || !strings.Contains(text, "已把 1 条 FIDO2 凭据重新封装到新 PIN") {
		t.Fatalf("rewrap 失败: %v %q", ok, text)
	}
	reloaded, err := fidoLoadStore(key)
	if err != nil || reloaded == nil {
		t.Fatal(err)
	}
	if master, err := reloaded.unlock("12345678"); err != nil || len(master) != 0 {
		t.Fatalf("旧 PIN 不应再能解锁: %v %x", err, master)
	}
	if master, err := reloaded.unlock("87654321"); err != nil || len(master) == 0 {
		t.Fatalf("新 PIN 应能解锁: %v", err)
	}
	if !reloaded.checkPinVerifier(fidoPinDigest("87654321")) {
		t.Fatal("PIN 校验材料未更新为新 PIN")
	}

	// Client fido.rewrap 包装返回：失败带 warn 标签，成功 Message 透传。
	c := &Client{root: root, labels: fidoTestLabels(), fidoSvc: svc}
	r, _ := c.Call("fido.rewrap", Values{"mode": "pin", "card": "Missing", "old": "12345678", "new": "87654321"})
	if r.Error != "warn" || !strings.Contains(r.Message, "找不到卡片的凭据库") {
		t.Fatalf("fido.rewrap 失败包装不符: %+v", r)
	}
	r, _ = c.Call("fido.rewrap", Values{"mode": "pin", "card": "Rewrap Card", "old": "87654321", "new": "87654321"})
	if r.Error != "" || !strings.Contains(r.Message, "已把 1 条 FIDO2 凭据重新封装到新 PIN") {
		t.Fatalf("fido.rewrap 成功包装不符: %+v", r)
	}

	// PUK 解锁：guard 缺失时应明确失败。
	key2, _ := fidoTestCredential(t, "GUID-PK", "SER-PK", "PUK Card", "12345678", "puk.example", "bob", "cred-pk")
	svc.cardScanFn = func() []fidoCardIdentity {
		return []fidoCardIdentity{{Name: "PUK Card", UUID: "SER-PK", Reader: 0, GUID: "GUID-PK", Serial: "SER-PK", Key: key2, Enabled: true}}
	}
	svc.invalidateCards()
	// 删除 guard 模拟换机丢失。
	store2, err := fidoLoadStore(key2)
	if err != nil || store2 == nil {
		t.Fatal(err)
	}
	store2.data["guard"] = nil
	if _, err := store2.save(); err != nil {
		t.Fatal(err)
	}
	ok, text = svc.rewrapAfterUnblock("PUK Card", "87654321")
	if ok || !strings.Contains(text, "拿不到旧 PIN 派生的密钥") {
		t.Fatalf("guard 缺失应失败: %v %q", ok, text)
	}

	// 无凭据卡：无需处理。
	key3, _ := fidoOpenStore("GUID-EMPTY", "SER-EMPTY", "Empty Card", true)
	_ = key3
	svc.cardScanFn = func() []fidoCardIdentity {
		return []fidoCardIdentity{{Name: "Empty Card", UUID: "SER-EMPTY", Reader: 0, GUID: "GUID-EMPTY", Serial: "SER-EMPTY", Key: fidoStoreCardKey("GUID-EMPTY", "SER-EMPTY", "Empty Card"), Enabled: true}}
	}
	svc.invalidateCards()
	ok, text = svc.rewrapAfterPinChange("Empty Card", "12345678", "87654321")
	if !ok || !strings.Contains(text, "该卡没有 FIDO2 凭据，无需处理") {
		t.Fatalf("无凭据卡应直接成功: %v %q", ok, text)
	}
	// 无凭据卡改 PIN 后也要建立 verifier / guard，作为平台不发 setPIN 时的兜底。
	emptyReload, err := fidoLoadStore(fidoStoreCardKey("GUID-EMPTY", "SER-EMPTY", "Empty Card"))
	if err != nil || emptyReload == nil || !emptyReload.bound() || !emptyReload.hasPinVerifier() ||
		!emptyReload.checkPinVerifier(fidoPinDigest("87654321")) {
		t.Fatalf("无凭据卡改 PIN 后未建立 FIDO PIN 材料: %v %+v", err, emptyReload)
	}

	// invalidate：清卡片缓存与运行会话（fido.invalidate 走 Go）。
	svc.mu.Lock()
	svc.cardsCache = []fidoCardIdentity{{Name: "cached"}}
	svc.cardsCacheStamp = time.Now()
	svc.pinCard = "Rewrap Card"
	svc.uvCard = "Rewrap Card"
	svc.uvUntil = time.Now().Add(time.Minute)
	svc.session = &fidoSession{card: fidoCardIdentity{Name: "Rewrap Card"}, expires: time.Now().Add(time.Minute)}
	svc.mu.Unlock()
	r, _ = c.Call("fido.invalidate", nil)
	if r.Error != "" {
		t.Fatalf("fido.invalidate 不应报错: %+v", r)
	}
	svc.mu.Lock()
	cleared := svc.session == nil && len(svc.cardsCache) == 0 && svc.pinCard == "" && svc.uvCard == "" && svc.uvUntil.IsZero()
	svc.mu.Unlock()
	if !cleared {
		t.Fatal("invalidate 未清空会话与卡片缓存")
	}
}

func TestFidoScanAppendsGoCredentials(t *testing.T) {
	_, root := fidoTestEnv(t)
	key, uuid := fidoTestCredential(t, "GUID-S", "SER-S", "Scan Card", "12345678", "scan.example", "scanner", "cred-s")
	_ = key
	// 临时 root 缺少 OpenSC 工具，scanReaders 会返回错误消息，但仍应追加 Go FIDO 凭据。
	c := &Client{root: root, labels: fidoTestLabels()}
	r, err := c.Call("scan", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Error != "" {
		t.Fatalf("scan 不应返回错误: %+v", r)
	}
	if r.State == nil || r.State["admin"] == "" || r.State["remote"] == "" {
		t.Fatalf("scan State 缺少 admin/remote: %v", r.State)
	}
	found := false
	for _, it := range r.Items {
		if it.Kind == "fido" && it.ID == "fido:"+uuid {
			found = true
			if it.Name != "scan.example" || it.Summary != "scanner" || it.Card != "Scan Card" {
				t.Fatalf("scan fido Item 映射不符: %+v", it)
			}
		}
	}
	if !found {
		t.Fatalf("scan 未追加 Go FIDO 凭据: %+v", r.Items)
	}
}

func TestFidoPipeServerRoundTrip(t *testing.T) {
	name := `\\.\pipe\TPMFIDOTEST-` + strings.ReplaceAll(t.Name(), "/", "_") + "-" + fidoStoreUUID()
	server := newFidoPipeServer(func(cmd int, payload []byte) map[string]any {
		if cmd == fidoIPCCmdGetInfo {
			return map[string]any{"rv": 0, "data": map[string]any{"echo": string(payload)}}
		}
		return map[string]any{"rv": fidoCTAPStatusInvalidCommand}
	}, name, nil)
	if !server.start() {
		t.Fatalf("管道服务启动失败: %s", server.errorText())
	}
	defer server.stop()
	resp, err := fidoCallPipe(fidoIPCCmdGetInfo, map[string]any{"hello": "world"}, name, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if rv, _ := fidoAnyInt(resp["rv"]); rv != 0 {
		t.Fatalf("管道响应 rv=%v", resp["rv"])
	}
	data, _ := resp["data"].(map[string]any)
	if data == nil || !strings.Contains(data["echo"].(string), "world") {
		t.Fatalf("管道响应内容不符: %v", resp)
	}
	server.stop()
	if server.isRunning() {
		t.Fatal("stop 后管道服务仍显示运行")
	}
	_ = os.Getenv("APPDATA")
}
