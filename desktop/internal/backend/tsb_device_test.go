package backend

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type tsbZipItem struct {
	name string
	data string
}

func tsbWriteZipItems(t *testing.T, path string, items []tsbZipItem) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, item := range items {
		member, err := w.CreateHeader(&zip.FileHeader{Name: item.name, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(member, item.data); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}

func tsbSHA(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

func tsbTestManifestBytes(t *testing.T, v any) string {
	t.Helper()
	raw, err := tsbJSONEncodeIndent(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTSBDevicePureHelpers(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{`ROOT\SMARTCARDREADER\0000`, "0000"},
		{"0003", "0003"},
		{"/dev/0007/", "0007"},
		{"12", "0012"},
		{"0000", "0000"},
		{"ROOT\\SMARTCARDREADER\\", ""},
		{"abc", ""},
		{"", ""},
	} {
		if got := tsbInstanceID(tc.in); got != tc.want {
			t.Fatalf("instance_id(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
	if got := tsbNormalizeName(`a:b/c*?"<>|`); got != "a_b_c______" {
		t.Fatalf("normalize_name=%q", got)
	}
	if got := tsbNormalizeName("   "); got != "card" {
		t.Fatalf("normalize_name empty=%q", got)
	}
	if got := tsbNormalizeName(strings.Repeat("卡", 70)); len([]rune(got)) != 60 {
		t.Fatalf("normalize_name length=%d", len([]rune(got)))
	}
	for _, tc := range []struct {
		size int64
		want string
	}{{0, "0 B"}, {1023, "1023 B"}, {1024, "1.0 KB"}, {1536, "1.5 KB"}, {1 << 20, "1.0 MB"}, {1 << 30, "1.0 GB"}} {
		if got := tsbHumanSize(tc.size); got != tc.want {
			t.Fatalf("human_size(%d)=%q want %q", tc.size, got, tc.want)
		}
	}
	dir := t.TempDir()
	cardDir := filepath.Join(dir, "卡片")
	if err := os.Mkdir(cardDir, 0755); err != nil {
		t.Fatal(err)
	}
	if got, err := tsbBackupPath(cardDir+string(os.PathSeparator), "演示:卡", "0003"); err != nil || filepath.Base(got) != "演示_卡-0003.tsb" {
		t.Fatal(got, err)
	}
	if got, err := tsbBackupPath(filepath.Join(dir, "raw"), "x", "0004"); err != nil || !strings.HasSuffix(got, ".tsb") {
		t.Fatal(got, err)
	}
	if _, err := tsbBackupPath("  ", "x", "0004"); err == nil {
		t.Fatal("空路径应报错")
	}

	regOut := strings.Join([]string{
		"HKEY_LOCAL_MACHINE\\SYSTEM\\CurrentControlSet\\Enum\\ROOT\\SMARTCARDREADER\\0003",
		"    FriendlyName    REG_SZ    演示卡",
		"    HardwareID    REG_MULTI_SZ    VirtualSmartcardReader\\reader",
		"",
	}, "\r\n")
	info := tsbParseRegCardInfo("0003", regOut)
	if info == nil || info.Name != "演示卡" || !info.IsVSC || !strings.Contains(info.Hardware, "VirtualSmartcardReader") {
		t.Fatalf("parse card info: %+v", info)
	}
	if tsbParseRegCardInfo("0003", "    HardwareID    REG_MULTI_SZ    Rockey\\R6Smc").IsVSC {
		t.Fatal("物理读卡器不应识别为 VSC")
	}
	listOut := "HKEY_LOCAL_MACHINE\\SYSTEM\\CurrentControlSet\\Enum\\ROOT\\SMARTCARDREADER\\0003\r\nHKEY_LOCAL_MACHINE\\SYSTEM\\CurrentControlSet\\Enum\\ROOT\\SMARTCARDREADER\\0001\r\nHKEY_LOCAL_MACHINE\\SYSTEM\\CurrentControlSet\\Enum\\ROOT\\SMARTCARDREADER\\bad\r\n"
	if got := tsbParseRegCardList(listOut); len(got) != 2 || got[0] != "0003" || got[1] != "0001" {
		t.Fatal(got)
	}

	// DPAPI blob 头解析（不调用 crypt32）。
	blob := make([]byte, 48)
	blob[0] = 1
	copy(blob[4:20], []byte{0xD0, 0x8C, 0x9D, 0xDF, 0x01, 0x15, 0xD1, 0x11, 0x8C, 0x7A, 0x00, 0xC0, 0x4F, 0xC2, 0x97, 0xEB})
	blob[20] = 2
	copy(blob[24:40], []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10})
	blob[40] = 4
	infoBlob := tsbDPAPIBlobInfo(blob)
	if infoBlob == nil || infoBlob.Flags != 4 || infoBlob.MasterKeyVersion != 2 || infoBlob.MasterKey != "04030201-0605-0807-090a-0b0c0d0e0f10" {
		t.Fatalf("blob info: %+v", infoBlob)
	}
	if tsbDPAPIBlobInfo([]byte("short")) != nil {
		t.Fatal("非 blob 应返回 nil")
	}
	if got := tsbDPAPISummary([]tsbDPAPIRecord{{Account: "", Flags: 0}, {Account: "SYSTEM", Flags: 4}, {Account: "", Flags: 0}}); got != "当前身份/SYSTEM，机器作用域" {
		t.Fatal(got)
	}

	oldRoot := `C:\OldWindows`
	newRoot := `D:\Windows`
	dateKey := tsbEncodeUTF16LEFull(oldRoot + `\System32\tpmvsc.dll`)
	rewritten := tsbRewriteSystemRootBlob(dateKey, tsbDevpropTypeString, oldRoot, newRoot)
	if string(utf16DecodeForTest(t, rewritten)) != newRoot+`\System32\tpmvsc.dll` {
		t.Fatal(string(utf16DecodeForTest(t, rewritten)))
	}
	other := []byte("not-utf16")
	if !bytes.Equal(tsbRewriteSystemRootBlob(other, tsbDevpropTypeString, oldRoot, newRoot), other) {
		t.Fatal("非字符串属性不应改写")
	}
	if !bytes.Equal(tsbRewriteSystemRootBlob(dateKey, tsbDevpropTypeString, newRoot, newRoot), dateKey) {
		t.Fatal("相同根目录不应改写")
	}
	if !tsbIsVendorFmtid("{2065F23D-D989-4F8F-B769-4A3D779FAF0B}") || tsbIsVendorFmtid("1234") {
		t.Fatal("厂商属性集识别错误")
	}
	if got := tsbVendorPropertyCount([]tsbDeviceProp{{Fmtid: "2065f23d-d989-4f8f-b769-4a3d779faf0b"}, {Fmtid: "2beed4a8-5721-4c27-af9a-82ec36181b4d"}, {Fmtid: "other"}}); got != 2 {
		t.Fatal(got)
	}

	checkDir := filepath.Join(t.TempDir(), "0dbe4f3a-1111-2222-3333-444455556666")
	if err := os.Mkdir(checkDir, 0755); err != nil {
		t.Fatal(err)
	}
	guid := filepath.Base(checkDir)
	if !tsbBindingOK(checkDir, guid) || tsbBindingOK(checkDir, "other") || tsbBindingOK(checkDir+`\`, guid) == false {
		t.Fatal("binding_ok 判断错误")
	}
	if tsbBindingOK(filepath.Join(checkDir, "missing"), guid) {
		t.Fatal("不存在的目录不应视为已绑定")
	}
	if !strings.Contains(tsbRestoreVerdict("started", "card", checkDir, guid, "ok"), "成功") ||
		!strings.Contains(tsbRestoreVerdict("missing", "absent", "", "", "ok"), "设备节点没能建出来") {
		t.Fatal("verdict 判断错误")
	}
}

func utf16DecodeForTest(t *testing.T, raw []byte) string {
	t.Helper()
	s, ok := tsbDecodeUTF16LESafe(raw)
	if !ok {
		t.Fatal("UTF-16 解码失败")
	}
	return s
}

func TestTSBCollectFilesAndStoreIndex(t *testing.T) {
	root := t.TempDir()
	store := filepath.Join(root, "Tpm")
	guid := "0dbe4f3a-1111-2222-3333-444455556666"
	entryDir := filepath.Join(store, guid)
	if err := os.MkdirAll(filepath.Join(entryDir, "blobs"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(entryDir, "b.bin"), []byte("bb"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(entryDir, "a.bin"), []byte("aaa"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(entryDir, "blobs", "c.bin"), []byte("c"), 0644); err != nil {
		t.Fatal(err)
	}
	items, err := tsbCollectFiles(entryDir, "files/"+guid, nil)
	if err != nil {
		t.Fatal(err)
	}
	var arcs []string
	for _, item := range items {
		arcs = append(arcs, item.Arc)
	}
	want := []string{"files/" + guid + "/a.bin", "files/" + guid + "/b.bin", "files/" + guid + "/blobs/c.bin"}
	if strings.Join(arcs, ",") != strings.Join(want, ",") {
		t.Fatalf("收集顺序错误: %v", arcs)
	}
	if items[0].SHA != tsbSHA("aaa") || items[0].Size != 3 {
		t.Fatal(items[0])
	}
	var skipped []string
	pcp, err := tsbCollectFiles(entryDir, "pcp/0", &skipped)
	if err != nil || len(pcp) != 3 || !strings.HasPrefix(pcp[0].Arc, "pcp/0/") {
		t.Fatalf("%v %v", err, pcp)
	}

	eng := tsbNewTSBEngine("")
	eng.paths.storeDir = store
	eng.isAdminFn = func() bool { return true }
	eng.deviceStorePathFn = func(uid string) string { return filepath.Join(store, guid) }
	lines := eng.storeIndex()
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "# 卡片数据目录: "+store) || !strings.Contains(joined, guid+`\a.bin`) || !strings.Contains(joined, "3") {
		t.Fatal(joined)
	}
	entries, err := eng.locateCardEntries("不存在的名字", "0003")
	if err != nil || len(entries) != 1 || entries[0] != guid {
		t.Fatal(entries, err)
	}
	eng.deviceStorePathFn = func(uid string) string { return "" }
	entries, err = eng.locateCardEntries("不存在", "0003")
	if err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestTSBBackupRoundTripWithGoEngine(t *testing.T) {
	root := t.TempDir()
	guid := "0dbe4f3a-1111-2222-3333-444455556666"
	storeDir := filepath.Join(root, "Tpm")
	entryDir := filepath.Join(storeDir, guid)
	if err := os.MkdirAll(filepath.Join(entryDir, "blobs"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(entryDir, "keymaps"), []byte("DPAPI-BLOB-keymaps"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(entryDir, "blobs", "k.dat"), []byte("plain-card-data"), 0644); err != nil {
		t.Fatal(err)
	}
	pcp0 := filepath.Join(root, "pcp0")
	if err := os.MkdirAll(filepath.Join(pcp0, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pcp0, "sub", "x.PCPKEY"), []byte("pcp-key"), 0644); err != nil {
		t.Fatal(err)
	}
	appdata := filepath.Join(root, "appdata")
	roaming := filepath.Join(root, "roaming")

	eng := tsbNewTSBEngine(root)
	eng.paths.storeRoot = root
	eng.paths.storeDir = storeDir
	eng.paths.pcpDirs = [3]string{pcp0, filepath.Join(root, "pcp1"), filepath.Join(root, "pcp2")}
	eng.paths.appDataLog = appdata
	eng.paths.roamingBase = roaming
	eng.paths.systemRoot = `C:\Windows`
	eng.paths.programData = root
	eng.isAdminFn = func() bool { return true }
	eng.listCardsFn = func() []tsbCardInfo {
		return []tsbCardInfo{{Instance: "0003", Name: "演示卡", Hardware: `VirtualSmartcardReader\reader`, IsVSC: true}}
	}
	eng.deviceStorePathFn = func(uid string) string {
		if tsbInstanceID(uid) == "0003" {
			return filepath.Join(storeDir, guid)
		}
		return ""
	}
	eng.readDevicePropsFn = func(uid string) ([]tsbDeviceProp, bool) {
		return []tsbDeviceProp{
			{Fmtid: "2065f23d-d989-4f8f-b769-4a3d779faf0b", PID: 2, Type: 18, Data: base64.StdEncoding.EncodeToString(tsbEncodeUTF16LEFull(filepath.Join(storeDir, guid)))},
			{Fmtid: "4340a6c5-93fa-4706-972c-7b648008a5a7", PID: 1, Type: 18, Data: base64.StdEncoding.EncodeToString(tsbEncodeUTF16LEFull("demo"))},
		}, true
	}
	fixedTime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	eng.nowFn = func() time.Time { return fixedTime }
	eng.tpmIdentityFn = func() tsbTPMIdentity { return tsbTPMIdentity{EK: strings.Repeat("ab", 20), Info: "测试 TPM"} }
	eng.dpapiBlobInfoFn = func(data []byte) *tsbDPAPIInfo {
		if bytes.HasPrefix(data, []byte("DPAPI-BLOB")) {
			return &tsbDPAPIInfo{MasterKey: "0dbe4f3a-1111-2222-3333-444455556666", Flags: 0}
		}
		return nil
	}
	eng.dpapiUnprotectFn = func(data []byte) ([]byte, string) { return []byte("plain-keymaps"), "已解密" }
	eng.dpapiMasterKeyOwnerFn = func(key string) (string, string) { return "SYSTEM", `C:\Protect\key` }
	var exportedKeys []string
	eng.runFn = func(timeout time.Duration, name string, args ...string) (int, string) {
		if name != "reg" || len(args) == 0 {
			return 1, "unexpected command"
		}
		switch args[0] {
		case "query":
			return 0, "exists"
		case "export":
			if len(args) < 3 {
				return 1, "bad export"
			}
			exportedKeys = append(exportedKeys, args[1])
			if err := os.WriteFile(args[2], []byte("Windows Registry Editor Version 5.00\r\n"), 0644); err != nil {
				return 1, err.Error()
			}
			return 0, ""
		}
		return 1, "bad reg"
	}
	fidoContent := []byte(`{"version":1,"credentials":[{"uuid":"u1","meta":{"credential_id":"AQID"},"secret":{"inner":"AwQ="}}]}`)
	eng.fidoCollectFn = func(guid, name string) (*tsbFidoSection, map[string][]byte, []string, error) {
		arc := "fido/guid-demo.json"
		sec := &tsbFidoSection{Key: "guid-demo", File: arc, Count: 1, Card: map[string]any{"guid": guid, "name": name}, ExportedAt: "2026-01-02 03:04:05", Size: len(fidoContent)}
		return sec, map[string][]byte{arc: fidoContent}, []string{"已备份 FIDO2 凭据 1 条（演示卡）"}, nil
	}

	out := filepath.Join(root, "out.tsb")
	report, err := eng.createBackup(out, "", "0003")
	if err != nil {
		t.Fatal(err)
	}
	if report.File != out || report.Card != "演示卡" || report.Instance != "0003" || report.Scope != "card" || report.FileCount != 3 || report.RegCount != 2 || report.Size != int64(len("DPAPI-BLOB-keymaps")+len("plain-card-data")+len("pcp-key")) {
		t.Fatalf("report: %+v", report)
	}
	if len(exportedKeys) != 2 || !strings.Contains(exportedKeys[0], "SMARTCARDREADER\\0003") || !strings.Contains(exportedKeys[1], "Microsoft Virtual Smart Card 3") {
		t.Fatal(exportedKeys)
	}
	if _, err := os.Stat(out + ".part"); !os.IsNotExist(err) {
		t.Fatal("不应残留 .part")
	}

	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	members := map[string]*zip.File{}
	for _, f := range zr.File {
		members[f.Name] = f
	}
	for _, name := range []string{
		manifestName, "store-index.txt",
		"files/" + guid + "/keymaps",
		"files/" + guid + "/blobs/k.dat",
		"dpapi/" + guid + "/keymaps",
		"pcp/0/sub/x.PCPKEY",
		"fido/guid-demo.json",
		"registry/SMARTCARDREADER-0003.reg",
		"registry/CalaisReader-0003.reg",
	} {
		if members[name] == nil {
			t.Fatalf("缺少归档成员 %s", name)
		}
	}
	manifestFile, err := members[manifestName].Open()
	if err != nil {
		t.Fatal(err)
	}
	manifestRaw, _ := io.ReadAll(manifestFile)
	manifestFile.Close()
	zr.Close()
	var manifest tsbDeviceManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Format.String() != "1" || manifest.Tool != "TPMSmartCard" || manifest.Card.Name != "演示卡" || manifest.instance() != "0003" ||
		manifest.Store.GUID != guid || manifest.Store.Scope != "card" || len(manifest.Store.Entries) != 1 ||
		manifest.TPM.EK == "" || manifest.TPM.Info != "测试 TPM" ||
		len(manifest.Files) != 3 || len(manifest.DPAPI) != 1 || len(manifest.PCP) != 1 || len(manifest.Registry) != 2 ||
		len(manifest.DeviceProperties) != 2 || manifest.Fido == nil || manifest.Fido.File != "fido/guid-demo.json" ||
		len(manifest.Notes) != 6 {
		t.Fatalf("manifest 不符合预期: %s", string(manifestRaw))
	}
	if manifest.DPAPI[0].Path != guid+"/keymaps" || manifest.DPAPI[0].File != "dpapi/"+guid+"/keymaps" || manifest.DPAPI[0].Account != "SYSTEM" || manifest.DPAPI[0].Size != int64(len("plain-keymaps")) {
		t.Fatal(manifest.DPAPI[0])
	}
	if manifest.CreatedAt != "2026-01-02 03:04:05" || manifest.Card.EnumKey != tsbVSCEnumKey+`\0003` {
		t.Fatal(manifest.CreatedAt, manifest.Card.EnumKey)
	}
	if !strings.Contains(strings.Join(report.Log, "\n"), "已生成备份文件: "+out) {
		t.Fatal(report.Log)
	}
	// 现有 publishBackup/inspectTSB 必须能验证 Go 引擎生成的包。
	if err := publishBackup(out, filepath.Join(root, "published.tsb")); err != nil {
		t.Fatal(err)
	}

	// 验证 archive(backup) 路径（临时目录 + publish + 消息路径替换 + 无 RPC）。
	oldEngine := tsbNewEngine
	defer func() { tsbNewEngine = oldEngine }()
	tsbNewEngine = func(rootArg string) *tsbEngine { return eng }
	c := Client{
		labels: Values{
			"msg_bak_ok": "备份完成 %s %s %s %s", "msg_bak_fail": "备份失败：%s", "msg_bak_admin": "需要管理员",
			"msg_reader_not_found": "未找到读卡器", "msg_rec_bad": "bad",
		},
		cards: []Item{{ID: "Microsoft Virtual Smart Card 3", Name: "Microsoft Virtual Smart Card 3", Summary: "0003",
			Fields: Values{"card_path": `ROOT\SMARTCARDREADER\0003`, "card_uuid": "uuid3"}}},
	}
	target := filepath.Join(root, "target.tsb")
	r, err := c.Call("backup", Values{"path": target, "card": "Microsoft Virtual Smart Card 3", "uuid": "uuid3"})
	if err != nil || r.Error != "" {
		t.Fatal(err, r.Error, r.Detail)
	}
	if !strings.Contains(r.Message, target) || strings.Contains(r.Message, "card.tsb") || !strings.Contains(r.Message, "3") || !strings.Contains(r.Detail, target) {
		t.Fatalf("message=%q detail=%q", r.Message, r.Detail)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tsb-") {
			t.Fatal("临时目录未清理: " + entry.Name())
		}
	}

	// 没有注册表导出时必须失败且清理 .part。
	eng.runFn = func(timeout time.Duration, name string, args ...string) (int, string) { return 1, "denied" }
	failOut := filepath.Join(root, "fail.tsb")
	if _, err := eng.createBackup(failOut, "", "0003"); err == nil {
		t.Fatal("注册表导出全部失败时应报错")
	}
	if _, err := os.Stat(failOut); !os.IsNotExist(err) {
		t.Fatal("失败不应留下目标文件")
	}
	if _, err := os.Stat(failOut + ".part"); !os.IsNotExist(err) {
		t.Fatal("失败不应留下 .part")
	}
}

func TestTSBDPAPILocalRoundTrip(t *testing.T) {
	plain := []byte("tpmsmartcard dpapi roundtrip 测试")
	blob, note := tsbDPAPIProtect(nil, plain, "", tsbDPAPIDefaultDesc, 0, true)
	if blob == nil {
		t.Skipf("当前用户/会话无法使用 DPAPI，跳过本地往返: %s", note)
	}
	info := tsbDPAPIBlobInfo(blob)
	if info == nil || info.Flags != 0 || info.MasterKey == "" {
		t.Fatalf("blob 头异常: %+v", info)
	}
	if desc := tsbDPAPIBlobDescription(blob); desc != tsbDPAPIDefaultDesc {
		t.Fatalf("描述=%q", desc)
	}
	back, errText := tsbDPAPIUnprotectWith(blob, nil, nil)
	if back == nil || !bytes.Equal(back, plain) {
		t.Fatalf("本地往返失败: %s", errText)
	}
	tampered := append([]byte{}, blob...)
	tampered[len(tampered)-1] ^= 0xFF
	if bad, _ := tsbDPAPIUnprotectWith(tampered, []string{""}, []uint32{0}); bad != nil {
		t.Fatal("篡改后的 blob 不应解密成功")
	}
}

func TestTSBDeviceManifestRejections(t *testing.T) {
	write := func(t *testing.T, path string, manifest map[string]any, extra []tsbZipItem) {
		t.Helper()
		items := []tsbZipItem{{name: manifestName, data: tsbTestManifestBytes(t, manifest)}}
		items = append(items, extra...)
		tsbWriteZipItems(t, path, items)
	}
	baseExtra := func() []tsbZipItem {
		return []tsbZipItem{{"files/a", "x"}, {"registry/a.reg", "r"}}
	}
	base := func() map[string]any {
		return map[string]any{
			"format":   1,
			"card":     map[string]any{"name": "演示卡", "instance": "0001"},
			"files":    []any{map[string]any{"path": "files/a", "size": 1, "sha256": tsbSHA("x")}},
			"registry": []any{map[string]any{"file": "registry/a.reg"}},
		}
	}
	dir := t.TempDir()
	check := func(t *testing.T, name string, manifest map[string]any, extra []tsbZipItem, ok bool) {
		t.Helper()
		path := filepath.Join(dir, name+".tsb")
		write(t, path, manifest, extra)
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, _, err := inspectTSB(f); (err == nil) != ok {
			t.Fatalf("%s: err=%v ok=%v", name, err, ok)
		}
	}
	check(t, "valid", base(), baseExtra(), true)

	cases := []struct {
		name   string
		mutate func(map[string]any)
		extra  []tsbZipItem
	}{
		{"format2", func(m map[string]any) { m["format"] = 2 }, nil},
		{"formatFloat", func(m map[string]any) { m["format"] = "1.0" }, nil},
		{"formatText", func(m map[string]any) { m["format"] = "x" }, nil},
		{"traversal", func(m map[string]any) { m["files"] = []any{map[string]any{"path": "../files/a"}} }, nil},
		{"absolute", func(m map[string]any) { m["files"] = []any{map[string]any{"path": "/abs/a"}} }, nil},
		{"colon", func(m map[string]any) { m["files"] = []any{map[string]any{"path": "files/C:evil"}} }, nil},
		{"trailingDot", func(m map[string]any) { m["files"] = []any{map[string]any{"path": "files/a."}} }, nil},
		{"trailingSpace", func(m map[string]any) { m["files"] = []any{map[string]any{"path": "files/a "}} }, nil},
		{"missingFile", func(m map[string]any) { m["files"] = []any{map[string]any{"path": "files/missing"}} }, nil},
		{"badCardName", func(m map[string]any) { m["card"].(map[string]any)["name"] = "bad\nname" }, nil},
		{"badInstance", func(m map[string]any) { m["card"].(map[string]any)["instance"] = "abcd" }, nil},
		{"missingFido", func(m map[string]any) { m["fido"] = map[string]any{"file": "fido/missing.json"} }, nil},
		{"missingDPAPI", func(m map[string]any) { m["dpapi"] = []any{map[string]any{"file": "dpapi/missing"}} }, nil},
		{"missingRegistry", func(m map[string]any) { m["registry"] = []any{map[string]any{"file": "registry/missing.reg"}} }, nil},
		{"empty", func(m map[string]any) { m["files"] = []any{}; m["registry"] = []any{} }, nil},
		{"sizeMismatch", func(m map[string]any) { m["files"] = []any{map[string]any{"path": "files/a", "size": 2}} }, nil},
		{"shaMismatch", func(m map[string]any) { m["files"] = []any{map[string]any{"path": "files/a", "sha256": tsbSHA("y")}} }, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := base()
			tc.mutate(m)
			extra := baseExtra()
			if tc.extra != nil {
				extra = tc.extra
			}
			check(t, tc.name, m, extra, false)
		})
	}
	// 大小写重复的 ZIP 成员也必须拒绝。
	t.Run("duplicateCase", func(t *testing.T) {
		path := filepath.Join(dir, "dup.tsb")
		items := []tsbZipItem{
			{name: manifestName, data: tsbTestManifestBytes(t, base())},
			{"files/a", "x"},
			{"files/A", "x"},
			{"registry/a.reg", "r"},
		}
		tsbWriteZipItems(t, path, items)
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, _, err := inspectTSB(f); err == nil {
			t.Fatal("大小写重复成员应拒绝")
		}
	})
}

func TestTSBDeviceFidoBackupRestore(t *testing.T) {
	guid := "0dbe4f3a-1111-2222-3333-444455556666"
	key := tsbFidoCardKey("{"+guid+"}", "", "")
	if key != "guid-0dbe4f3a111122223333444455556666" {
		t.Fatal(key)
	}
	if got := tsbFidoCardKey("", "AB-CD_EF", ""); got != "serial-abcdef" {
		t.Fatal(got)
	}
	if got := tsbFidoCardKey("", "", "演示卡"); !strings.HasPrefix(got, "name-") || len(got) != len("name-")+16 {
		t.Fatal(got)
	}

	root := t.TempDir()
	appdata := filepath.Join(root, "appdata")
	cardsDir := filepath.Join(appdata, "TPMSmartCard", "Fido", "cards")
	if err := os.MkdirAll(cardsDir, 0755); err != nil {
		t.Fatal(err)
	}
	innerNone := "inner-none-plain"
	innerWrapped := "inner-wrapped-plain"
	storeData := map[string]any{
		"version": 1,
		"card":    map[string]any{"guid": guid, "serial": "SER1", "name": "演示卡", "enabled": true},
		"kdf":     map[string]any{"algo": "pbkdf2-sha256", "iterations": 123456, "salt": base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))},
		"guard":   map[string]any{"outer": "dpapi-machine", "data": "Z3VhcmQ="},
		"credentials": []any{
			map[string]any{
				"uuid": "u1", "meta": map[string]any{"rp_id": "example.org", "credential_id": "AQIDBA"},
				"created_at": "2026-01-01 00:00:00", "last_used_at": "",
				"secret": map[string]any{"version": 1, "outer": "none", "temp_key_salt": base64.StdEncoding.EncodeToString([]byte("salt1")), "temp_key_enc": base64.StdEncoding.EncodeToString([]byte("enc1")), "data": base64.StdEncoding.EncodeToString([]byte(innerNone))},
			},
			map[string]any{
				"uuid": "u2", "meta": map[string]any{"rp_id": "example.net", "credential_id": "BQYHCA"},
				"created_at": "2026-01-01 00:00:00", "last_used_at": "",
				"secret": map[string]any{"version": 1, "outer": "dpapi-machine", "temp_key_salt": base64.StdEncoding.EncodeToString([]byte("salt2")), "temp_key_enc": base64.StdEncoding.EncodeToString([]byte("enc2")), "data": base64.StdEncoding.EncodeToString([]byte(innerWrapped))},
			},
		},
	}
	rawStore, err := tsbJSONEncodeIndent(storeData)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cardsDir, key+".json"), rawStore, 0644); err != nil {
		t.Fatal(err)
	}
	fixedTime := time.Date(2026, 2, 3, 4, 5, 6, 0, time.Local)
	eng := tsbNewTSBEngine("")
	eng.paths.roamingBase = appdata
	eng.nowFn = func() time.Time { return fixedTime }
	eng.dpapiUnprotectScopedFn = func(data []byte, accounts []string, flags []uint32) ([]byte, string) {
		if !bytes.Equal(data, []byte(innerWrapped)) || len(accounts) != 1 || accounts[0] != "" || len(flags) != 1 || flags[0] != tsbDPAPIFlagMachine {
			return nil, "unexpected scoped args"
		}
		return []byte("unwrapped-inner"), "已解密"
	}
	section, files, log, err := eng.fidoCollect(guid, "演示卡")
	if err != nil {
		t.Fatal(err)
	}
	if section == nil || section.Count != 2 || section.Key != key || section.File != "fido/"+key+".json" || section.Size != len(files[section.File]) || section.ExportedAt != "2026-02-03 04:05:06" {
		t.Fatalf("section=%+v", section)
	}
	if len(log) != 1 || !strings.Contains(log[0], "已备份 FIDO2 凭据 2 条") {
		t.Fatal(log)
	}
	payloadRaw := files[section.File]
	var payload map[string]any
	if err := json.Unmarshal(payloadRaw, &payload); err != nil {
		t.Fatal(err)
	}
	creds := payload["credentials"].([]any)
	first := creds[0].(map[string]any)["secret"].(map[string]any)
	second := creds[1].(map[string]any)["secret"].(map[string]any)
	if first["outer"] != "none" || first["inner"] != base64.StdEncoding.EncodeToString([]byte(innerNone)) {
		t.Fatal(first)
	}
	if second["outer"] != "none" || second["inner"] != base64.StdEncoding.EncodeToString([]byte("unwrapped-inner")) {
		t.Fatal(second)
	}

	// 还原到新的 APPDATA：DPAPI 外层用本机重新封装并合并凭据。
	root2 := t.TempDir()
	eng2 := tsbNewTSBEngine("")
	eng2.paths.roamingBase = root2
	eng2.nowFn = func() time.Time { return fixedTime }
	var protected []string
	eng2.dpapiProtectFn = func(data []byte, account, description string, flags uint32) ([]byte, string) {
		if description != tsbDPAPIFidoDesc || flags != tsbDPAPIFlagMachine || account != "" {
			t.Fatalf("protect 参数错误: %q %d %q", description, flags, account)
		}
		protected = append(protected, string(data))
		return []byte("WRAP:" + string(data)), "已加密，回验通过"
	}
	pkg := tsbTestPackage(t, map[string][]byte{"fido/" + key + ".json": payloadRaw})
	var restoreLog []string
	added, skipped := eng2.fidoRestore(pkg, section, guid, &restoreLog)
	if added != 2 || skipped != 0 {
		t.Fatal(added, skipped, restoreLog)
	}
	if len(protected) != 2 || protected[0] != innerNone || protected[1] != "unwrapped-inner" {
		t.Fatal(protected)
	}
	if !strings.Contains(strings.Join(restoreLog, "\n"), "已还原 FIDO2 凭据: 新增 2 条，跳过 0 条") {
		t.Fatal(restoreLog)
	}
	restored, err := eng2.fidoLoadStore(key)
	if err != nil || restored == nil {
		t.Fatal(err)
	}
	if strings.ToLower(tsbString(restored.card()["guid"])) != strings.ToLower(guid) {
		t.Fatal(restored.card())
	}
	if len(restored.credentials()) != 2 {
		t.Fatal(restored.credentials())
	}
	secret := tsbMap(tsbMap(restored.credentials()[0])["secret"])
	wrapped, _ := base64.StdEncoding.DecodeString(tsbString(secret["data"]))
	if tsbString(secret["outer"]) != "dpapi-machine" || string(wrapped) != "WRAP:"+innerNone {
		t.Fatal(secret)
	}
	// 第二次导入相同数据应全部跳过。
	var secondLog []string
	added, skipped = eng2.fidoRestore(pkg, section, guid, &secondLog)
	if added != 0 || skipped != 2 || !strings.Contains(strings.Join(secondLog, "\n"), "未重复导入") {
		t.Fatal(added, skipped, secondLog)
	}
}

func tsbTestPackage(t *testing.T, files map[string][]byte) *tsbPackage {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]*zip.File{}
	for _, f := range zr.File {
		m[f.Name] = f
	}
	return &tsbPackage{z: zr, files: m}
}

func TestTSBDeviceRestoreSequence(t *testing.T) {
	guid := "0dbe4f3a-1111-2222-3333-444455556666"
	keymapsCipher := "cipher-keymaps"
	keymapsPlain := "plain-keymaps"
	plainData := "plain-card-data"
	pcpExisting := "pcp-existing"
	pcpNew := "pcp-new"
	registryContent := "Windows Registry Editor Version 5.00\r\n\r\n[HKEY_LOCAL_MACHINE\\SYSTEM\\CurrentControlSet\\Enum\\ROOT\\SMARTCARDREADER\\0003]\r\n"

	manifest := map[string]any{
		"format":       1,
		"tool":         "TPMSmartCard",
		"tool_version": "1.7.0",
		"created_at":   "2026-01-02 03:04:05",
		"computer":     "source-pc",
		"tpm":          map[string]any{"ek": "source-ek", "info": "源机 TPM"},
		"card":         map[string]any{"name": "演示卡", "instance": "0003", "enum_key": tsbVSCEnumKey + `\0003`},
		"store":        map[string]any{"dir": `C:\Windows\SmartCard\Tpm`, "scope": "card", "guid": guid, "entries": []string{guid}, "index": "store-index.txt"},
		"registry":     []any{map[string]any{"key": tsbVSCEnumKey + `\0003`, "file": "registry/SMARTCARDREADER-0003.reg"}},
		"pcp":          []any{map[string]any{"index": 0, "dir": `C:\Windows\...\PCPKSP`, "files": 2}},
		"dpapi":        []any{map[string]any{"path": guid + "/keymaps", "file": "dpapi/" + guid + "/keymaps", "account": "SYSTEM", "flags": 0, "master_key": "mkey", "size": len(keymapsPlain)}},
		"fido":         nil,
		"system_root":  `C:\OldWin`,
		"device_properties": []any{map[string]any{
			"fmtid": "2065f23d-d989-4f8f-b769-4a3d779faf0b", "pid": 2, "type": 18,
			"data": base64.StdEncoding.EncodeToString(tsbEncodeUTF16LEFull(`C:\OldWin\ServiceProfiles\LocalService\AppData\Local\Microsoft\Windows\SmartCard\Tpm\` + guid)),
		}},
		"files": []any{
			map[string]any{"path": "files/" + guid + "/keymaps", "size": len(keymapsCipher), "sha256": tsbSHA(keymapsCipher)},
			map[string]any{"path": "files/" + guid + "/plain.dat", "size": len(plainData), "sha256": tsbSHA(plainData)},
			map[string]any{"path": "pcp/0/aaaaaaaa.PCPKEY", "size": len(pcpExisting), "sha256": tsbSHA(pcpExisting)},
			map[string]any{"path": "pcp/0/bbbbbbbb.PCPKEY", "size": len(pcpNew), "sha256": tsbSHA(pcpNew)},
		},
		"notes": []string{},
	}
	archivePath := filepath.Join(t.TempDir(), "restore.tsb")
	tsbWriteZipItems(t, archivePath, []tsbZipItem{
		{manifestName, tsbTestManifestBytes(t, manifest)},
		{"files/" + guid + "/keymaps", keymapsCipher},
		{"files/" + guid + "/plain.dat", plainData},
		{"dpapi/" + guid + "/keymaps", keymapsPlain},
		{"pcp/0/aaaaaaaa.PCPKEY", pcpExisting},
		{"pcp/0/bbbbbbbb.PCPKEY", pcpNew},
		{"registry/SMARTCARDREADER-0003.reg", registryContent},
	})

	root := t.TempDir()
	storeDir := filepath.Join(root, "Tpm")
	pcp0 := filepath.Join(root, "pcp0")
	if err := os.MkdirAll(pcp0, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pcp0, "aaaaaaaa.PCPKEY"), []byte("keep-existing"), 0644); err != nil {
		t.Fatal(err)
	}

	eng := tsbNewTSBEngine(root)
	eng.paths.storeDir = storeDir
	eng.paths.pcpDirs = [3]string{pcp0, filepath.Join(root, "pcp1"), filepath.Join(root, "pcp2")}
	eng.paths.appDataLog = filepath.Join(root, "appdata")
	eng.paths.roamingBase = filepath.Join(root, "roaming")
	eng.paths.systemRoot = `C:\NewWin`
	eng.isAdminFn = func() bool { return true }
	eng.tpmIdentityFn = func() tsbTPMIdentity { return tsbTPMIdentity{EK: "local-ek", Info: "本机 TPM"} }
	eng.nowFn = func() time.Time { return time.Date(2026, 3, 4, 5, 6, 7, 0, time.Local) }

	var events []string
	var imported string
	boundPath := ""
	var rescanCalls []string
	var propsUID, propsSource string
	var propsWritten []tsbDeviceProp
	var setStoreUID, setStoreTarget string
	restartCalled := false
	var savedReportLines []string

	eng.serviceFn = func(action string) string {
		events = append(events, "service:"+action)
		return "svc:" + action
	}
	eng.serviceStateFn = func(name string) string { return "RUNNING" }
	eng.runFn = func(timeout time.Duration, name string, args ...string) (int, string) {
		if name == "reg" && len(args) >= 2 && args[0] == "import" {
			raw, err := os.ReadFile(args[1])
			if err != nil {
				return 1, err.Error()
			}
			imported = string(raw)
			events = append(events, "regimport")
			return 0, ""
		}
		if name == "reg" && len(args) >= 1 && args[0] == "query" {
			return 1, ""
		}
		events = append(events, "unexpected:"+name+" "+strings.Join(args, " "))
		return 1, "unexpected"
	}
	eng.dpapiProtectFn = func(data []byte, account, description string, flags uint32) ([]byte, string) {
		if string(data) != keymapsPlain || account != "SYSTEM" || description != tsbDPAPIDefaultDesc || flags != 0 {
			t.Fatalf("DPAPI 参数错误: %q %q %q %d", data, account, description, flags)
		}
		events = append(events, "dpapi-protect")
		return []byte("NEWBLOCK:" + string(data)), "已加密，回验通过"
	}
	eng.rescanFn = func(uid string) []string {
		rescanCalls = append(rescanCalls, uid)
		events = append(events, "rescan")
		return []string{"rescan:" + uid}
	}
	eng.devnodeStateFn = func(uid string) (string, string) { return "started", "设备节点已创建且驱动已启动" }
	eng.readDevicePropsFn = func(uid string) ([]tsbDeviceProp, bool) { return nil, false }
	eng.writeDevicePropsFn = func(uid string, props []tsbDeviceProp, sourceRoot string) []string {
		propsUID, propsSource, propsWritten = uid, sourceRoot, props
		events = append(events, "writeprops")
		return []string{"props-written"}
	}
	eng.readerStateFn = func(uid string) (string, string) {
		events = append(events, "reader")
		return "card", "读卡器已出现且卡片可识别: Microsoft Virtual Smart Card 3"
	}
	eng.deviceStorePathFn = func(uid string) string { return boundPath }
	eng.setStorePathFn = func(uid, target string) (bool, string) {
		setStoreUID, setStoreTarget = uid, target
		boundPath = target
		events = append(events, "setstore")
		return true, "属性回读校验通过"
	}
	eng.restartDeviceFn = func(uid string) (bool, string) { restartCalled = true; return false, "unused" }
	eng.cardKeyObjectsFn = func(uid string) string { return "卡片私钥对象: ok" }
	eng.tpmKeyReportFn = func(guid string) (string, string) { return "unknown", "无法由软件判定" }
	eng.dpapiStateFn = func(guid string) (string, string) {
		return "ok", "卡片上的 1 个 DPAPI 保护文件在本机均可解开"
	}
	eng.diagnosticsFn = func(uid, guid string) []string { return []string{"diag:" + uid + ":" + guid} }
	eng.saveLogFn = func(lines []string, tag string) string {
		savedReportLines = append([]string{}, lines...)
		return filepath.Join(root, tag+"-test.log")
	}

	// TPM 不一致且未确认时必须中止，且不触碰服务/文件。
	if _, err := eng.restoreBackup(archivePath, false); err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Fatalf("TPM 不一致未确认应报错: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("中止时不应有副作用: %v", events)
	}

	report, err := eng.restoreBackup(archivePath, true)
	if err != nil {
		t.Fatal(err)
	}
	if report.Instance != "0003" || report.Card != "演示卡" || report.FileCount != 2 || report.RegCount != 1 || report.FidoAdded != 0 || report.FidoSkipped != 0 || len(report.Stale) != 0 {
		t.Fatalf("report: %+v", report)
	}
	if report.ReaderState != "card" || report.DPAPIState != "ok" || report.TPMState != "mismatch" || !strings.Contains(report.Verdict, "成功") {
		t.Fatalf("report 状态: %+v", report)
	}
	keymaps, err := os.ReadFile(filepath.Join(storeDir, guid, "keymaps"))
	if err != nil || string(keymaps) != "NEWBLOCK:"+keymapsPlain {
		t.Fatalf("keymaps=%q err=%v", keymaps, err)
	}
	plain, err := os.ReadFile(filepath.Join(storeDir, guid, "plain.dat"))
	if err != nil || string(plain) != plainData {
		t.Fatal(string(plain), err)
	}
	if existing, err := os.ReadFile(filepath.Join(pcp0, "aaaaaaaa.PCPKEY")); err != nil || string(existing) != "keep-existing" {
		t.Fatal("已存在的 TPM 密钥索引不应被覆盖:", string(existing), err)
	}
	if restoredPCP, err := os.ReadFile(filepath.Join(pcp0, "bbbbbbbb.PCPKEY")); err != nil || string(restoredPCP) != pcpNew {
		t.Fatal("新的 TPM 密钥索引未还原:", string(restoredPCP), err)
	}
	if imported != registryContent {
		t.Fatal("reg import 临时文件内容不一致")
	}
	if propsUID != "0003" || propsSource != `C:\OldWin` || len(propsWritten) != 1 {
		t.Fatalf("设备属性写回参数: %q %q %d", propsUID, propsSource, len(propsWritten))
	}
	if expectedTarget := filepath.Join(storeDir, guid) + string(os.PathSeparator); setStoreUID != "0003" || setStoreTarget != expectedTarget {
		t.Fatalf("store 绑定参数: %q %q want %q", setStoreUID, setStoreTarget, expectedTarget)
	}
	if restartCalled {
		t.Fatal("reader 已为 card 时不应重启设备")
	}
	if len(rescanCalls) == 0 || rescanCalls[0] != "0003" {
		t.Fatal(rescanCalls)
	}
	indexOf := func(event string) int {
		for i, item := range events {
			if item == event {
				return i
			}
		}
		return -1
	}
	firstStop := indexOf("service:stop")
	regImport := indexOf("regimport")
	firstStart := indexOf("service:start")
	if firstStop < 0 || regImport < 0 || firstStart < 0 || !(firstStop < regImport && regImport < firstStart) {
		t.Fatalf("调用顺序异常: %v", events)
	}
	if indexOf("dpapi-protect") < 0 || indexOf("writeprops") < 0 || indexOf("setstore") < 0 {
		t.Fatalf("缺少关键调用: %v", events)
	}
	joinedLog := strings.Join(report.Log, "\n")
	for _, want := range []string{
		"已按用户确认强制还原（TPM 不一致）",
		"已还原卡片数据文件: 2 个",
		"已还原 TPM 密钥索引文件: 1 个",
		"已用本机 DPAPI 重新加密 1 个卡片数据文件",
		"已导入注册表: " + tsbVSCEnumKey + `\0003`,
		"props-written",
		"已写回设备属性（store 路径）",
		"还原结论: 成功",
		"diag:0003:" + guid,
	} {
		if !strings.Contains(joinedLog, want) {
			t.Fatalf("日志缺少 %q:\n%s", want, joinedLog)
		}
	}
	if report.LogFile == "" || len(savedReportLines) == 0 || !strings.Contains(strings.Join(savedReportLines, "\n"), "还原结论: 成功") {
		t.Fatal("还原日志未落盘/内容异常")
	}
	// archive restore 使用同一套 pending 校验与消息格式。
	oldEngine := tsbNewEngine
	defer func() { tsbNewEngine = oldEngine }()
	tsbNewEngine = func(rootArg string) *tsbEngine { return eng }
	c := Client{labels: Values{"msg_rec_bad": "bad", "msg_rec_ok": "还原完成 文件=%s 注册表=%s", "msg_rec_fail": "还原失败：%s"}}
	origRestore := tsbRestoreBackup
	defer func() { tsbRestoreBackup = origRestore }()
	tsbRestoreBackup = func(e *tsbEngine, path string, force bool) (tsbRestoreReport, error) {
		return tsbRestoreReport{FileCount: 2, RegCount: 1, Log: []string{"line"}}, nil
	}
	if r, err := c.Call("restore", Values{"path": archivePath, "confirmed": "1"}); err != nil || r.Error == "" {
		t.Fatal("未预览的 restore 应被拒绝", err, r.Error)
	}
}

func TestTSBDeviceAdminRequirement(t *testing.T) {
	eng := tsbNewTSBEngine("")
	eng.isAdminFn = func() bool { return false }
	if _, err := eng.createBackup(filepath.Join(t.TempDir(), "x.tsb"), "", "0003"); err == nil || !strings.Contains(err.Error(), "管理员权限") {
		t.Fatal(err)
	}
	if _, err := eng.restoreBackup(filepath.Join(t.TempDir(), "missing.tsb"), false); err == nil || !strings.Contains(err.Error(), "管理员权限") {
		t.Fatal(err)
	}
	// 无效路径下的预览不需要管理员权限，且应拒绝损坏文件。
	bad := filepath.Join(t.TempDir(), "bad.tsb")
	if err := os.WriteFile(bad, []byte("not a zip"), 0644); err != nil {
		t.Fatal(err)
	}
	c := Client{labels: Values{"msg_rec_bad": "bad"}}
	if r, err := c.Call("preview", Values{"path": bad}); err != nil || r.Error != "bad" {
		t.Fatal(err, r.Error)
	}
}
