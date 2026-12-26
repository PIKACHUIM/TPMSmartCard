package backend

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setupFidoStoreTestEnv(t *testing.T) string {
	t.Helper()
	appdata := t.TempDir()
	home := t.TempDir()
	t.Setenv("APPDATA", appdata)
	t.Setenv("USERPROFILE", home)
	return appdata
}

func assertFidoStoreTime(t *testing.T, value string) {
	t.Helper()
	if _, err := time.Parse("2006-01-02 15:04:05", value); err != nil {
		t.Fatalf("时间格式不正确: %q (%v)", value, err)
	}
}

func assertFidoStoreNoTemp(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("残留临时文件: %s.tmp", path)
	}
}

func TestFidoStorePathsAndLegacyFormat(t *testing.T) {
	appdata := setupFidoStoreTestEnv(t)
	root := filepath.Join(appdata, "TPMSmartCard", "Fido")
	if got := fidoStoreRoot(); got != root {
		t.Fatalf("root=%q want %q", got, root)
	}
	if got := fidoStoreSettingsPath(); got != filepath.Join(root, "settings.json") {
		t.Fatalf("settings path=%q", got)
	}
	if got := fidoStoreCardsDir(); got != filepath.Join(root, "cards") {
		t.Fatalf("cards dir=%q", got)
	}
	if info, err := os.Stat(filepath.Join(root, "cards")); err != nil || !info.IsDir() {
		t.Fatalf("cards 目录未创建: %v", err)
	}
	if got := fidoStoreCardPath("guid-abc"); got != filepath.Join(root, "cards", "guid-abc.json") {
		t.Fatalf("card path=%q", got)
	}
	if store, err := fidoLoadStore("ghost"); err != nil || store != nil {
		t.Fatalf("不存在的库应返回 nil,nil: %v %v", store, err)
	}

	// 旧格式：缺 version/kdf/guard/pin_verifier/created_at/updated_at，多了未知字段。
	legacy := `{
  "card": {"serial": "SER-1"},
  "credentials": [
    {
      "uuid": "u1",
      "meta": {"rp_id": "legacy.example", "credential_id": "AQID", "counter": 3, "algorithm": -7, "user_name": "old"},
      "secret": {"version": 1, "outer": "none", "temp_key_salt": "AA==", "temp_key_enc": "AA==", "data": "AA=="},
      "created_at": "2020-01-02 03:04:05",
      "last_used_at": "2021-01-01 00:00:00",
      "legacy_entry_field": "keep"
    }
  ],
  "legacy_top_field": {"nested": true}
}`
	path := fidoStoreCardPath("legacy")
	if err := os.WriteFile(path, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	store, err := fidoLoadStore("legacy")
	if err != nil || store == nil {
		t.Fatalf("读取旧格式失败: %v", err)
	}
	if store.key != "legacy" || !store.enabled() || store.displayName() != "SER-1" {
		t.Fatalf("旧格式卡片信息异常: key=%q enabled=%v name=%q", store.key, store.enabled(), store.displayName())
	}
	if len(store.credentials()) != 1 {
		t.Fatalf("凭据数=%d", len(store.credentials()))
	}
	if salt, err := store.salt(); err != nil || len(salt) != 0 {
		t.Fatalf("缺 kdf 时 salt 应为空: %v %q", err, salt)
	}
	if store.iterations() != fidoStoreKDFIterations {
		t.Fatalf("默认迭代次数=%d", store.iterations())
	}
	if store.bound() || store.hasPinVerifier() {
		t.Fatal("旧格式缺 guard/pin_verifier 应视为未绑定")
	}

	// save 保留未知字段、补 updated_at，不写坏旧 entry。
	if _, err := store.save(); err != nil {
		t.Fatal(err)
	}
	assertFidoStoreNoTemp(t, path)
	reloaded, err := fidoLoadStore("legacy")
	if err != nil || reloaded == nil {
		t.Fatal(err)
	}
	if nested := fidoStoreMap(reloaded.data["legacy_top_field"]); nested == nil || nested["nested"] != true {
		t.Fatalf("未知顶层字段丢失: %#v", reloaded.data["legacy_top_field"])
	}
	entry := fidoStoreMap(reloaded.credentials()[0])
	if entry["legacy_entry_field"] != "keep" {
		t.Fatalf("未知凭据字段丢失: %#v", entry)
	}
	if entry["created_at"] != "2020-01-02 03:04:05" || entry["last_used_at"] != "2021-01-01 00:00:00" {
		t.Fatalf("凭据时间字段异常: %#v", entry)
	}
	assertFidoStoreTime(t, fidoStoreString(reloaded.data["updated_at"]))

	// 损坏与格式不符。
	bad := fidoStoreCardPath("badjson")
	if err := os.WriteFile(bad, []byte("{not json"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := fidoLoadStore("badjson"); err == nil {
		t.Fatal("损坏 JSON 应报错")
	} else {
		var se *fidoStoreError
		if !errors.As(err, &se) || !strings.Contains(se.Message, "凭据文件无法读取") {
			t.Fatalf("错误类型/文案不符: %v", err)
		}
	}
	if err := os.WriteFile(fidoStoreCardPath("notdict"), []byte("[]"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := fidoLoadStore("notdict"); err == nil {
		t.Fatal("非对象应报错")
	}
	if err := os.WriteFile(fidoStoreCardPath("nocreds"), []byte(`{"version":1}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := fidoLoadStore("nocreds"); err == nil || !strings.Contains(err.Error(), "凭据文件格式不正确") {
		t.Fatalf("缺 credentials 应报格式错误: %v", err)
	}
}

func TestFidoStoreSaveAtomicPreservesUnknownFields(t *testing.T) {
	setupFidoStoreTestEnv(t)
	guid := "11223344-5566-7788-99aa-bbccddeeff00"
	store, err := fidoOpenStore(guid, "SER-9", "Save Card", true)
	if err != nil || store == nil {
		t.Fatal(err)
	}
	key := fidoStoreCardKey(guid, "", "")
	if store.key != key {
		t.Fatalf("key=%q want %q", store.key, key)
	}
	path := fidoStoreCardPath(key)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := fidoStoreJSONDecode(raw)
	if err != nil {
		t.Fatal(err)
	}
	data := fidoStoreMap(decoded)
	for _, field := range []string{"version", "card", "kdf", "guard", "pin_verifier", "credentials", "created_at", "updated_at"} {
		if _, ok := data[field]; !ok {
			t.Fatalf("新建库缺字段 %s: %s", field, raw)
		}
	}
	if fidoStoreInt(data["version"], 0) != fidoStoreVersion {
		t.Fatalf("version=%v", data["version"])
	}
	kdf := fidoStoreMap(data["kdf"])
	if kdf["algo"] != "pbkdf2-sha256" || fidoStoreInt(kdf["iterations"], 0) != fidoStoreKDFIterations {
		t.Fatalf("kdf=%#v", kdf)
	}
	salt, err := fidoStoreB64Decode(fidoStoreString(kdf["salt"]))
	if err != nil || len(salt) != 32 {
		t.Fatalf("salt 长度=%d err=%v", len(salt), err)
	}

	// 写入未知字段 + HTML 字符 + 旧时间，保存后应保留未知字段且原子替换。
	store.data["custom_top"] = map[string]any{"keep": "yes"}
	card := store.card()
	card["custom_card"] = json.Number("42")
	card["name"] = "A<B>&C"
	store.data["updated_at"] = "2000-01-01 00:00:00"
	if _, err := store.save(); err != nil {
		t.Fatal(err)
	}
	assertFidoStoreNoTemp(t, path)
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "A<B>&C") || strings.Contains(text, `\u003c`) {
		t.Fatalf("不应 HTML 转义: %s", text)
	}
	if !strings.Contains(text, "\n  \"") {
		t.Fatalf("应为 2 空格缩进: %s", text)
	}
	if fidoStoreString(store.data["updated_at"]) == "2000-01-01 00:00:00" {
		t.Fatal("updated_at 应刷新")
	}
	reloaded, err := fidoLoadStore(key)
	if err != nil || reloaded == nil {
		t.Fatal(err)
	}
	if fidoStoreString(fidoStoreMap(reloaded.data["custom_top"])["keep"]) != "yes" {
		t.Fatalf("未知顶层字段丢失: %#v", reloaded.data)
	}
	if fidoStoreInt(reloaded.card()["custom_card"], 0) != 42 {
		t.Fatalf("未知 card 字段丢失: %#v", reloaded.card())
	}
	if reloaded.displayName() != "A<B>&C" {
		t.Fatalf("name=%q", reloaded.displayName())
	}

	if !store.deleteFile() {
		t.Fatal("删除文件应成功")
	}
	if store.deleteFile() {
		t.Fatal("重复删除应返回 false")
	}
	if again, err := fidoLoadStore(key); err != nil || again != nil {
		t.Fatalf("删除后应不存在: %v %v", again, err)
	}
}

func TestFidoStoreCardKeyRules(t *testing.T) {
	cases := []struct {
		guid, serial, name string
		want               string
	}{
		{"{AABBCCDD-EEFF-0011-2233-445566778899}", "ser", "name", "guid-aabbccddeeff00112233445566778899"},
		{"  {abc}  ", "", "", "guid-abc"},
		{"a-b-c", "", "", "guid-abc"},
		{"", " 00:11-AB cd ", "name", "serial-0011abcd"},
		{"", strings.Repeat("A", 40) + "----", "name", "serial-" + strings.Repeat("a", 32)},
		{"", "---", "Test Card", "name-afa09f6dded4e193"},
		{"", "", "Test Card", "name-afa09f6dded4e193"},
		{"", "", "", "name-da39a3ee5e6b4b0d"},
		{"", "序号12-", "", "serial-序号12"},
	}
	for _, tc := range cases {
		if got := fidoStoreCardKey(tc.guid, tc.serial, tc.name); got != tc.want {
			t.Fatalf("cardKey(%q,%q,%q)=%q want %q", tc.guid, tc.serial, tc.name, got, tc.want)
		}
	}
}

func TestFidoStoreOpenResolveIdentity(t *testing.T) {
	setupFidoStoreTestEnv(t)
	if store, err := fidoOpenStore("", "", "Card Name", false); err != nil || store != nil {
		t.Fatalf("create=false 不存在应返回 nil,nil: %v %v", store, err)
	}
	storeA, err := fidoOpenStore("GUID-A", "SER-A", "Card Name", true)
	if err != nil || storeA == nil {
		t.Fatal(err)
	}
	if storeA.key != "guid-guida" || storeA.displayName() != "Card Name" || !storeA.enabled() {
		t.Fatalf("storeA=%+v", storeA.summary())
	}
	card := storeA.card()
	if card["guid"] != "GUID-A" || card["serial"] != "SER-A" || card["name"] != "Card Name" {
		t.Fatalf("card=%#v", card)
	}
	assertFidoStoreTime(t, fidoStoreString(storeA.data["created_at"]))
	assertFidoStoreTime(t, fidoStoreString(storeA.data["updated_at"]))

	// 再次 open 只补非空身份字段并保存。
	upgraded, err := fidoOpenStore("GUID-A", "SER-NEW", "", false)
	if err != nil || upgraded == nil {
		t.Fatal(err)
	}
	if upgraded.card()["serial"] != "SER-NEW" || upgraded.card()["name"] != "Card Name" {
		t.Fatalf("open 更新身份失败: %#v", upgraded.card())
	}

	// 兜底：旧 GUID 的库被新 GUID 找不到时按 serial/name 找回，不换文件名。
	oldKey := fidoStoreCardKey("GUID-OLD", "SER-FALLBACK", "Old Card")
	storeOld := fidoStoreBlank(oldKey)
	storeOld.card()["guid"] = "GUID-OLD"
	storeOld.card()["serial"] = "SER-FALLBACK"
	storeOld.card()["name"] = "Old Card"
	storeOld.data["credentials"] = []any{
		map[string]any{"uuid": "o1", "meta": map[string]any{}, "secret": map[string]any{}},
		map[string]any{"uuid": "o2", "meta": map[string]any{}, "secret": map[string]any{}},
	}
	if _, err := storeOld.save(); err != nil {
		t.Fatal(err)
	}
	// 另一条同身份但凭据更少的记录不应被选中。
	dupKey := fidoStoreCardKey("GUID-DUP", "SER-FALLBACK", "Old Card")
	storeDup := fidoStoreBlank(dupKey)
	storeDup.card()["guid"] = "GUID-DUP"
	storeDup.card()["serial"] = "SER-FALLBACK"
	storeDup.card()["name"] = "Old Card"
	if _, err := storeDup.save(); err != nil {
		t.Fatal(err)
	}

	resolved, err := fidoResolveStore("GUID-NEW", " ser-fallback ", "Old Card", false)
	if err != nil || resolved == nil {
		t.Fatal(err)
	}
	if resolved.key != oldKey {
		t.Fatalf("应按身份命中旧库 %q，实际 %q", oldKey, resolved.key)
	}
	if resolved.card()["guid"] != "GUID-NEW" || resolved.card()["serial"] != " ser-fallback " {
		t.Fatalf("resolve 应更新卡身份: %#v", resolved.card())
	}
	if _, err := os.Stat(fidoStoreCardPath(oldKey)); err != nil {
		t.Fatalf("旧库文件应保留在原 key: %v", err)
	}
	if _, err := fidoLoadStore(fidoStoreCardKey("GUID-NEW", "", "")); err != nil {
		t.Fatal(err)
	}

	if store, err := fidoResolveStore("GUID-NONE", "", "No Such Card", false); err != nil || store != nil {
		t.Fatalf("不存在的卡 create=false 应返回 nil: %v %v", store, err)
	}
	created, err := fidoResolveStore("GUID-NONE", "", "No Such Card", true)
	if err != nil || created == nil || created.key != fidoStoreCardKey("GUID-NONE", "", "No Such Card") {
		t.Fatalf("create=true 应创建: %+v %v", created, err)
	}
	if stores := fidoListStores(); len(stores) != 4 {
		t.Fatalf("listStores=%d", len(stores))
	}
}

func TestFidoStoreSettingsReadWrite(t *testing.T) {
	setupFidoStoreTestEnv(t)
	defaults := fidoReadSettings()
	if !defaults.Enabled || defaults.Autostart || defaults.SessionTimeout != 900 ||
		defaults.DriverHintShown || defaults.SettingsVersion != 1 ||
		defaults.PinMode != "clientpin" || defaults.ActiveCard != "" {
		t.Fatalf("默认设置不符: %+v", defaults)
	}
	if fidoStorePinMode(fidoStoreSettings{PinMode: "weird"}) != "clientpin" ||
		fidoStorePinMode(fidoStoreSettings{PinMode: " BUILTIN "}) != "builtin" {
		t.Fatal("pin_mode 归一化不符")
	}

	path := fidoStoreSettingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	// 旧/部分设置文件：字符串数字、未知键、缺省键。
	legacy := `{"pin_mode":"builtin","enabled":false,"session_timeout":"1200","active_card":"Reader 1","unknown":"x"}`
	if err := os.WriteFile(path, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	read := fidoReadSettings()
	if read.Enabled || read.PinMode != "builtin" || read.SessionTimeout != 1200 || read.ActiveCard != "Reader 1" ||
		read.Autostart || read.DriverHintShown || read.SettingsVersion != 1 {
		t.Fatalf("读取旧设置不符: %+v", read)
	}
	rawMap := fidoStoreReadSettingsMap()
	if _, ok := rawMap["unknown"]; ok {
		t.Fatal("read_settings 不应带未知键")
	}

	// 损坏/非对象回退默认。
	for _, content := range []string{"{", "[]"} {
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		if got := fidoReadSettings(); got != defaults {
			t.Fatalf("损坏设置应回退默认: %+v", got)
		}
	}

	// update 合并 patch，保留现有值。
	if err := os.WriteFile(path, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	updated, err := fidoUpdateSettings(map[string]any{
		"active_card":     "Reader 2",
		"session_timeout": json.Number("600"),
		"pin_mode":        "clientpin",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Enabled || updated.ActiveCard != "Reader 2" || updated.SessionTimeout != 600 || updated.PinMode != "clientpin" {
		t.Fatalf("update 结果不符: %+v", updated)
	}
	assertFidoStoreNoTemp(t, path)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := fidoStoreJSONDecode(raw)
	if err != nil {
		t.Fatal(err)
	}
	fileMap := fidoStoreMap(decoded)
	if fidoStoreInt(fileMap["session_timeout"], -1) != 600 || fileMap["active_card"] != "Reader 2" ||
		fileMap["enabled"] != false || fileMap["pin_mode"] != "clientpin" {
		t.Fatalf("设置文件内容不符: %s", raw)
	}
	if _, ok := fileMap["driver_hint_shown"]; !ok {
		t.Fatalf("write_settings 应写全默认字段: %s", raw)
	}

	// 完整写入。
	full := fidoReadSettings()
	full.Enabled = true
	full.Autostart = true
	full.SessionTimeout = 300
	full.PinMode = "builtin"
	full.ActiveCard = "Reader 3"
	written, err := fidoWriteSettings(full)
	if err != nil {
		t.Fatal(err)
	}
	if !written.Enabled || !written.Autostart || written.SessionTimeout != 300 ||
		written.PinMode != "builtin" || written.ActiveCard != "Reader 3" {
		t.Fatalf("write 结果不符: %+v", written)
	}
	if got := fidoReadSettings(); got != written {
		t.Fatalf("写后重读不一致: %+v vs %+v", got, written)
	}
}

func TestFidoStoreCredentialsListDeleteClear(t *testing.T) {
	setupFidoStoreTestEnv(t)
	store1, err := fidoOpenStore("GUID-C1", "S1", "Alpha", true)
	if err != nil {
		t.Fatal(err)
	}
	store2, err := fidoOpenStore("GUID-C2", "S2", "Beta", true)
	if err != nil {
		t.Fatal(err)
	}
	master1, err := store1.masterKey("12345678")
	if err != nil {
		t.Fatal(err)
	}
	master2, err := store2.masterKey("12345678")
	if err != nil {
		t.Fatal(err)
	}
	credA := fidoStoreB64URLEncode([]byte("cred-a"))
	credB := fidoStoreB64URLEncode([]byte("cred-b"))
	credC := fidoStoreB64URLEncode([]byte("cred-c"))
	entryZeta, err := store1.addCredential(master1, map[string]any{
		"rp_id":             "zeta.example",
		"rp_name":           "Zeta",
		"user_name":         "alice",
		"user_display_name": "Alice",
		"credential_id":     credA,
		"counter":           json.Number("2"),
		"algorithm":         -7,
	}, []byte("secret-a"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store1.addCredential(master1, map[string]any{
		"rp_id":         "alpha.example",
		"rp_name":       "Alpha",
		"user_name":     "bob",
		"credential_id": credB,
		"counter":       0,
		"algorithm":     -7,
	}, []byte("secret-b")); err != nil {
		t.Fatal(err)
	}
	if _, err := store2.addCredential(master2, map[string]any{
		"rp_id":         "mid.example",
		"rp_name":       "Mid",
		"user_name":     "carol",
		"credential_id": credC,
		"counter":       0,
		"algorithm":     -8,
	}, []byte("secret-c")); err != nil {
		t.Fatal(err)
	}

	rows := fidoListCredentials()
	if len(rows) != 3 {
		t.Fatalf("rows=%d: %#v", len(rows), rows)
	}
	if rows[0].Card != "Alpha" || rows[0].RPID != "alpha.example" ||
		rows[1].Card != "Alpha" || rows[1].RPID != "zeta.example" ||
		rows[2].Card != "Beta" || rows[2].RPID != "mid.example" {
		t.Fatalf("排序不符: %#v", rows)
	}
	zeta := rows[1]
	if zeta.CardKey != store1.key || zeta.UUID != fidoStoreString(entryZeta["uuid"]) ||
		zeta.RPName != "Zeta" || zeta.UserName != "alice" || zeta.UserDisplayName != "Alice" ||
		zeta.CredentialID != credA || zeta.Counter != 2 || zeta.Algorithm != -7 ||
		zeta.LastUsedAt != "" {
		t.Fatalf("字段不符: %#v", zeta)
	}
	assertFidoStoreTime(t, zeta.CreatedAt)

	cards := fidoListCards()
	if len(cards) != 2 {
		t.Fatalf("cards=%d", len(cards))
	}
	var alphaCard fidoCardSummary
	for _, card := range cards {
		if card.Key == store1.key {
			alphaCard = card
		}
	}
	if alphaCard.Name != "Alpha" || alphaCard.GUID != "GUID-C1" || alphaCard.Serial != "S1" ||
		!alphaCard.Enabled || alphaCard.Count != 2 {
		t.Fatalf("summary 不符: %+v", alphaCard)
	}
	assertFidoStoreTime(t, alphaCard.UpdatedAt)

	if err := fidoSetCardEnabled(store1.key, false); err != nil {
		t.Fatal(err)
	}
	if reloaded, err := fidoLoadStore(store1.key); err != nil || reloaded.enabled() {
		t.Fatalf("enabled=false 未持久化: %v", err)
	}
	if err := fidoSetCardEnabled(store1.key, true); err != nil {
		t.Fatal(err)
	}

	// 删除前先拿一份“陈旧”内存副本，验证删除会先对齐磁盘（不会复活）。
	stale, err := fidoLoadStore(store1.key)
	if err != nil || stale == nil {
		t.Fatal(err)
	}
	uuidZeta := fidoStoreString(entryZeta["uuid"])
	if ok, err := fidoDeleteCredential(store1.key, uuidZeta); err != nil || !ok {
		t.Fatalf("按 uuid 删除失败: %v %v", ok, err)
	}
	if ok, err := fidoDeleteCredential(store1.key, uuidZeta); err != nil || ok {
		t.Fatalf("重复删除应 false: %v %v", ok, err)
	}
	if ok, err := fidoDeleteCredential("guid-missing", "x"); err != nil || ok {
		t.Fatalf("不存在的卡删除应 false,nil: %v %v", ok, err)
	}
	reloaded, err := fidoLoadStore(store1.key)
	if err != nil || len(reloaded.credentials()) != 1 {
		t.Fatalf("删除后条数=%d err=%v", len(reloaded.credentials()), err)
	}
	var remainingUUID string
	for _, raw := range reloaded.credentials() {
		remainingUUID = fidoStoreString(fidoStoreMap(raw)["uuid"])
	}
	if ok, err := stale.deleteCredential(remainingUUID); err != nil || !ok {
		t.Fatalf("陈旧副本删除应刷新磁盘后成功: %v %v", ok, err)
	}
	reloaded, err = fidoLoadStore(store1.key)
	if err != nil || len(reloaded.credentials()) != 0 {
		t.Fatalf("陈旧副本删除后条数=%d err=%v", len(reloaded.credentials()), err)
	}

	// 按 credential_id 删除与清空。
	master1, err = reloaded.masterKey("12345678")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.addCredential(master1, map[string]any{"rp_id": "a.example", "credential_id": credA}, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.addCredential(master1, map[string]any{"rp_id": "b.example", "credential_id": credB}, []byte("y")); err != nil {
		t.Fatal(err)
	}
	if ok, err := fidoDeleteCredentialByID(store1.key, credA); err != nil || !ok {
		t.Fatalf("按 credential_id 删除失败: %v %v", ok, err)
	}
	if ok, err := fidoDeleteCredentialByID(store1.key, credA); err != nil || ok {
		t.Fatalf("重复按 credential_id 删除应 false: %v %v", ok, err)
	}
	if count, err := fidoClearCredentials(store1.key); err != nil || count != 1 {
		t.Fatalf("clear 返回 %d err=%v", count, err)
	}
	if count, err := fidoClearCredentials(store1.key); err != nil || count != 0 {
		t.Fatalf("空库 clear 应返回 0: %d %v", count, err)
	}
	if count, err := fidoClearCredentials("guid-missing"); err != nil || count != 0 {
		t.Fatalf("不存在卡 clear 应返回 0,nil: %d %v", count, err)
	}
	reloaded, err = fidoLoadStore(store1.key)
	if err != nil || len(reloaded.credentials()) != 0 {
		t.Fatalf("清空后仍有凭据: %v", err)
	}
}

func TestFidoCredentialCryptoRoundTrip(t *testing.T) {
	setupFidoStoreTestEnv(t)
	store, err := fidoOpenStore("GUID-CRYPTO", "SER-CRYPTO", "Crypto Card", true)
	if err != nil {
		t.Fatal(err)
	}
	master, err := store.masterKey("12345678")
	if err != nil || len(master) != 32 {
		t.Fatalf("master=%x err=%v", master, err)
	}
	salt, err := store.salt()
	if err != nil || len(salt) != 32 {
		t.Fatalf("salt 长度=%d err=%v", len(salt), err)
	}
	if store.iterations() != fidoStoreKDFIterations {
		t.Fatalf("iterations=%d", store.iterations())
	}

	// 空库：任意 PIN 都算新建。
	otherMaster, err := store.masterKey("87654321")
	if err != nil {
		t.Fatal(err)
	}
	if unlocked, err := store.unlock("87654321"); err != nil || string(unlocked) != string(otherMaster) {
		t.Fatalf("空库应接受任意 PIN: %x %v", unlocked, err)
	}
	if store.bound() {
		t.Fatal("空库不应已绑定")
	}
	if err := store.rememberMaster(master); err != nil {
		t.Fatal(err)
	}
	if !store.bound() {
		t.Fatal("rememberMaster 后应 bound")
	}
	if unlocked, err := store.unlock("12345678"); err != nil || string(unlocked) != string(master) {
		t.Fatalf("正确 PIN 解锁失败: %v", err)
	}
	if unlocked, err := store.unlock("87654321"); err != nil || unlocked != nil {
		t.Fatalf("错误 PIN 应返回 nil,nil: %x %v", unlocked, err)
	}

	credIDBytes := []byte{1, 2, 3, 4, 5}
	credID := fidoStoreB64URLEncode(credIDBytes)
	secretPayload := []byte("super secret private key bytes 0123456789")
	meta := map[string]any{
		"rp_id":             "example.com",
		"rp_name":           "Example",
		"user_name":         "u1",
		"user_display_name": "User One",
		"credential_id":     credID,
		"counter":           json.Number("0"),
		"algorithm":         -7,
	}
	entry, err := store.addCredential(master, meta, secretPayload)
	if err != nil {
		t.Fatal(err)
	}
	entryUUID := fidoStoreString(entry["uuid"])
	if len(entryUUID) != 36 || strings.Count(entryUUID, "-") != 4 {
		t.Fatalf("uuid 格式异常: %q", entryUUID)
	}
	assertFidoStoreTime(t, fidoStoreString(entry["created_at"]))
	if entry["last_used_at"] != "" {
		t.Fatalf("last_used_at=%q", entry["last_used_at"])
	}
	secret := fidoStoreMap(entry["secret"])
	if secret == nil || fidoStoreInt(secret["version"], 0) != 1 {
		t.Fatalf("secret=%#v", secret)
	}
	if outer := fidoStoreString(secret["outer"]); outer != fidoStoreOuterDPAPI && outer != fidoStoreOuterNone {
		t.Fatalf("outer=%q", outer)
	}
	if saltBytes, err := fidoStoreB64Decode(fidoStoreString(secret["temp_key_salt"])); err != nil || len(saltBytes) != 16 {
		t.Fatalf("temp_key_salt 长度=%d err=%v", len(saltBytes), err)
	}
	for _, field := range []string{"temp_key_enc", "data"} {
		if fidoStoreString(secret[field]) == "" {
			t.Fatalf("secret.%s 为空", field)
		}
	}
	if entryMeta := fidoStoreMap(entry["meta"]); fidoStoreString(entryMeta["rp_id"]) != "example.com" {
		t.Fatalf("meta=%#v", entryMeta)
	}

	got, err := store.getSecret(master, entryUUID)
	if err != nil || string(got) != string(secretPayload) {
		t.Fatalf("解密失败: %q %v", got, err)
	}
	if _, err := store.getSecret(otherMaster, entryUUID); err == nil || !strings.Contains(err.Error(), "PIN 与凭据库不匹配") {
		t.Fatalf("错误密钥应报解密错误: %v", err)
	}
	if _, err := store.getSecret(master, "missing"); err == nil || !strings.Contains(err.Error(), "找不到凭据") {
		t.Fatalf("缺失 uuid 错误不符: %v", err)
	}

	// 重读磁盘后仍可解锁并解密。
	reloaded, err := fidoLoadStore(store.key)
	if err != nil || reloaded == nil {
		t.Fatal(err)
	}
	unlocked, err := reloaded.unlock("12345678")
	if err != nil || string(unlocked) != string(master) {
		t.Fatalf("重读后解锁失败: %v", err)
	}
	if plain, err := reloaded.getSecret(master, entryUUID); err != nil || string(plain) != string(secretPayload) {
		t.Fatalf("重读后解密失败: %q %v", plain, err)
	}

	// guard 不可用（换机/损坏）时退回“拿第一条凭据试解”。
	if guard, ok := reloaded.data["guard"]; ok {
		reloaded.data["guard"] = map[string]any{"outer": fidoStoreOuterDPAPI, "data": fidoStoreB64Encode([]byte("broken"))}
		if unlocked, err := reloaded.unlock("12345678"); err != nil || string(unlocked) != string(master) {
			t.Fatalf("guard 损坏时应回退凭据试解: %v", err)
		}
		if unlocked, err := reloaded.unlock("87654321"); err != nil || unlocked != nil {
			t.Fatalf("guard 损坏时错误 PIN 仍应失败: %v", err)
		}
		reloaded.data["guard"] = guard
	}

	// PIN 校验材料。
	if reloaded.hasPinVerifier() {
		t.Fatal("初始不应有 pin_verifier")
	}
	if err := reloaded.setPinVerifier("12345678"); err != nil {
		t.Fatal(err)
	}
	if !reloaded.hasPinVerifier() {
		t.Fatal("setPinVerifier 后应存在")
	}
	sum := sha256.Sum256([]byte("12345678"))
	if !reloaded.checkPinVerifier(sum[:16]) {
		t.Fatal("正确 PIN 摘要应通过")
	}
	wrongSum := sha256.Sum256([]byte("00000000"))
	if reloaded.checkPinVerifier(wrongSum[:16]) {
		t.Fatal("错误 PIN 摘要不应通过")
	}
	if err := reloaded.clearPinVerifier(); err != nil {
		t.Fatal(err)
	}
	if reloaded.hasPinVerifier() || reloaded.checkPinVerifier(sum[:16]) {
		t.Fatal("clearPinVerifier 后应失效")
	}

	// 按 RP / credential_id 查找。
	if entry := reloaded.findByCredentialID(credID); entry == nil || fidoStoreString(entry["uuid"]) != entryUUID {
		t.Fatalf("findByCredentialID 失败: %#v", entry)
	}
	if entry := reloaded.findByCredentialID(fidoStoreB64URLEncode([]byte("nope"))); entry != nil {
		t.Fatal("不存在的 credential_id 应返回 nil")
	}
	if matches := reloaded.findForRP("example.com", nil); len(matches) != 1 {
		t.Fatalf("findForRP 数量=%d", len(matches))
	}
	if matches := reloaded.findForRP("other.com", nil); len(matches) != 0 {
		t.Fatalf("findForRP 错误 RP 数量=%d", len(matches))
	}
	if matches := reloaded.findForRP("example.com", [][]byte{credIDBytes}); len(matches) != 1 {
		t.Fatalf("findForRP allowList 命中数量=%d", len(matches))
	}
	if matches := reloaded.findForRP("example.com", [][]byte{[]byte("other")}); len(matches) != 0 {
		t.Fatalf("findForRP allowList 未命中数量=%d", len(matches))
	}

	// 计数器递增与掩码。
	if counter, err := reloaded.bumpCounter(entryUUID, nil); err != nil || counter != 1 {
		t.Fatalf("bump=%d err=%v", counter, err)
	}
	if counter, err := reloaded.bumpCounter(entryUUID, nil); err != nil || counter != 2 {
		t.Fatalf("bump=%d err=%v", counter, err)
	}
	explicit := 10
	if counter, err := reloaded.bumpCounter(entryUUID, &explicit); err != nil || counter != 10 {
		t.Fatalf("bump explicit=%d err=%v", counter, err)
	}
	big := 4294967297
	if counter, err := reloaded.bumpCounter(entryUUID, &big); err != nil || counter != 1 {
		t.Fatalf("bump 掩码=%d err=%v", counter, err)
	}
	if counter, err := reloaded.bumpCounter("missing", nil); err != nil || counter != 0 {
		t.Fatalf("缺失条目 bump 应返回 0,nil: %d %v", counter, err)
	}
	afterBump, err := fidoLoadStore(store.key)
	if err != nil {
		t.Fatal(err)
	}
	bumpedEntry := afterBump.findByUUID(entryUUID)
	if bumpedEntry == nil {
		t.Fatal("bump 后条目丢失")
	}
	if meta := fidoStoreMap(bumpedEntry["meta"]); fidoStoreInt(meta["counter"], -1) != 1 {
		t.Fatalf("counter 未保存: %#v", meta)
	}
	assertFidoStoreTime(t, fidoStoreString(bumpedEntry["last_used_at"]))

	// 改 PIN 后重新封装。
	newMaster, err := reloaded.masterKey("87654321")
	if err != nil {
		t.Fatal(err)
	}
	changed, err := reloaded.rotateMaster(master, newMaster)
	if err != nil || changed != 1 {
		t.Fatalf("rotate=%d err=%v", changed, err)
	}
	if plain, err := reloaded.getSecret(newMaster, entryUUID); err != nil || string(plain) != string(secretPayload) {
		t.Fatalf("rotate 后新密钥解密失败: %q %v", plain, err)
	}
	if _, err := reloaded.getSecret(master, entryUUID); err == nil {
		t.Fatal("rotate 后旧密钥应无法解密")
	}
	if unlocked, err := reloaded.unlock("87654321"); err != nil || string(unlocked) != string(newMaster) {
		t.Fatalf("rotate 后新 PIN 解锁失败: %v", err)
	}
	if unlocked, err := reloaded.unlock("12345678"); err != nil || unlocked != nil {
		t.Fatalf("rotate 后旧 PIN 应失败: %x %v", unlocked, err)
	}
	if _, err := reloaded.rotateMaster(nil, newMaster); err == nil || !strings.Contains(err.Error(), "缺少旧/新 PIN") {
		t.Fatalf("空密钥 rotate 应报错: %v", err)
	}

	rereloaded, err := fidoLoadStore(store.key)
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := rereloaded.getSecret(newMaster, entryUUID); err != nil || string(plain) != string(secretPayload) {
		t.Fatalf("rotate 后重读解密失败: %q %v", plain, err)
	}
	if ok, err := rereloaded.deleteCredential(entryUUID); err != nil || !ok {
		t.Fatalf("删除凭据失败: %v %v", ok, err)
	}
	if _, err := rereloaded.getSecret(newMaster, entryUUID); err == nil {
		t.Fatal("删除后仍能取到凭据")
	}
}

func TestFidoStoreBackupExportImportRoundTrip(t *testing.T) {
	setupFidoStoreTestEnv(t)
	storeA, err := fidoOpenStore("GUID-BK-A", "SER-BK-A", "Backup Card", true)
	if err != nil {
		t.Fatal(err)
	}
	masterA, err := storeA.masterKey("12345678")
	if err != nil {
		t.Fatal(err)
	}
	secretPayload := []byte("backup secret payload 0123456789")
	credIDBytes := []byte{10, 20, 30, 40, 50, 60}
	credID := fidoStoreB64URLEncode(credIDBytes)
	meta := map[string]any{
		"rp_id":             "backup.example",
		"rp_name":           "Backup",
		"user_name":         "backup-user",
		"user_display_name": "Backup User",
		"credential_id":     credID,
		"counter":           json.Number("5"),
		"algorithm":         -7,
	}
	entry, err := storeA.addCredential(masterA, meta, secretPayload)
	if err != nil {
		t.Fatal(err)
	}
	entryUUID := fidoStoreString(entry["uuid"])

	payload, warnings, err := storeA.exportForBackup()
	if err != nil {
		t.Fatal(err)
	}
	if fidoStoreInt(payload["version"], 0) != 1 || payload["key"] != storeA.key ||
		fidoStoreMap(payload["card"]) == nil || fidoStoreMap(payload["kdf"]) == nil {
		t.Fatalf("导出顶层字段不符: %#v", payload)
	}
	assertFidoStoreTime(t, fidoStoreString(payload["exported_at"]))
	exported := fidoStoreSlice(payload["credentials"])
	if len(exported) != 1 {
		t.Fatalf("导出凭据数=%d", len(exported))
	}
	exportedItem := fidoStoreMap(exported[0])
	exportedSecret := fidoStoreMap(exportedItem["secret"])
	if len(warnings) == 0 {
		if exportedSecret["outer"] != fidoStoreOuterNone {
			t.Fatalf("本机可解密时导出应剥掉 DPAPI 外层: %#v warnings=%v", exportedSecret, warnings)
		}
	} else {
		if exportedSecret["outer"] != fidoStoreOuterDPAPI || len(warnings) != 1 {
			t.Fatalf("DPAPI 不可用时应保留原样外层并告警: %#v warnings=%v", exportedSecret, warnings)
		}
	}
	if fidoStoreString(exportedSecret["inner"]) == "" || exportedItem["uuid"] != entryUUID ||
		exportedItem["last_used_at"] != "" {
		t.Fatalf("导出凭据字段不符: %#v", exportedItem)
	}
	if err := fidoStoreValidateBackup(payload); err != nil {
		t.Fatalf("导出的 payload 校验失败: %v", err)
	}

	// 导入到不同盐/已有 guard 的库：替换 kdf、丢弃旧 guard 并告警。
	storeB, err := fidoOpenStore("GUID-BK-B", "SER-BK-B", "Other Card", true)
	if err != nil {
		t.Fatal(err)
	}
	masterB, err := storeB.masterKey("12345678")
	if err != nil {
		t.Fatal(err)
	}
	if err := storeB.rememberMaster(masterB); err != nil {
		t.Fatal(err)
	}
	added, skipped, importWarnings, err := storeB.importFromBackup(payload)
	if err != nil || added != 1 || skipped != 0 {
		t.Fatalf("import added=%d skipped=%d err=%v", added, skipped, err)
	}
	foundSaltWarning := false
	for _, warn := range importWarnings {
		if strings.Contains(warn, "备份里的密钥派生盐与本机不同") {
			foundSaltWarning = true
		}
	}
	if !foundSaltWarning || storeB.data["guard"] != nil {
		t.Fatalf("不同盐应告警并丢弃 guard: warnings=%v guard=%#v", importWarnings, storeB.data["guard"])
	}
	if storeB.data["kdf"].(map[string]any)["salt"] != storeA.data["kdf"].(map[string]any)["salt"] {
		t.Fatal("应保留备份的 kdf 盐")
	}
	masterBAfter, err := storeB.masterKey("12345678")
	if err != nil || string(masterBAfter) != string(masterA) {
		t.Fatal("导入后应按备份盐派生同一个 masterKey")
	}
	plain, err := storeB.getSecret(masterA, entryUUID)
	if err != nil || string(plain) != string(secretPayload) {
		t.Fatalf("导入后解密失败: %q %v", plain, err)
	}
	reloadedB, err := fidoLoadStore(storeB.key)
	if err != nil || reloadedB == nil {
		t.Fatal(err)
	}
	importedEntry := reloadedB.findByUUID(entryUUID)
	if importedEntry == nil {
		t.Fatal("导入条目未落盘")
	}
	if fidoStoreString(fidoStoreMap(importedEntry["meta"])["credential_id"]) != credID ||
		fidoStoreString(importedEntry["created_at"]) != fidoStoreString(entry["created_at"]) ||
		fidoStoreString(importedEntry["last_used_at"]) != "" {
		t.Fatalf("导入条目字段不符: %#v", importedEntry)
	}
	if secret := fidoStoreMap(importedEntry["secret"]); fidoStoreInt(secret["version"], 0) != 1 ||
		fidoStoreString(secret["data"]) == "" ||
		(fidoStoreString(secret["outer"]) != fidoStoreOuterDPAPI && fidoStoreString(secret["outer"]) != fidoStoreOuterNone) {
		t.Fatalf("导入 secret 不符: %#v", secret)
	}

	// 重复导入跳过并提示。
	added, skipped, importWarnings, err = reloadedB.importFromBackup(payload)
	if err != nil || added != 0 || skipped != 1 {
		t.Fatalf("重复导入 added=%d skipped=%d err=%v", added, skipped, err)
	}
	hasDupWarning := false
	for _, warn := range importWarnings {
		if strings.Contains(warn, "都已存在") {
			hasDupWarning = true
		}
	}
	if !hasDupWarning {
		t.Fatalf("重复导入应提示: %v", importWarnings)
	}

	// 缺 credential_id 的条目跳过；正常条目导入。
	storeC, err := fidoOpenStore("GUID-BK-C", "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	payload2 := map[string]any{
		"version": json.Number("1"),
		"key":     "x",
		"kdf":     storeC.data["kdf"],
		"credentials": []any{
			map[string]any{
				"uuid":   "u-missing",
				"meta":   map[string]any{},
				"secret": map[string]any{"inner": fidoStoreB64Encode([]byte("z")), "temp_key_salt": fidoStoreB64Encode(make([]byte, 16)), "temp_key_enc": fidoStoreB64Encode([]byte("enc"))},
			},
			map[string]any{
				"uuid": "u-ok",
				"meta": map[string]any{"rp_id": "r", "credential_id": fidoStoreB64URLEncode([]byte("new-cred"))},
				"secret": map[string]any{
					"inner":         fidoStoreB64Encode([]byte("inner-bytes")),
					"temp_key_salt": fidoStoreB64Encode(make([]byte, 16)),
					"temp_key_enc":  fidoStoreB64Encode([]byte("enc")),
				},
				"created_at": "2024-01-01 00:00:00",
			},
		},
	}
	added, skipped, _, err = storeC.importFromBackup(payload2)
	if err != nil || added != 1 || skipped != 1 {
		t.Fatalf("mixed import added=%d skipped=%d err=%v", added, skipped, err)
	}
	if entry := storeC.findByUUID("u-ok"); entry == nil || entry["created_at"] != "2024-01-01 00:00:00" {
		t.Fatalf("u-ok=%#v", entry)
	}
}

func TestFidoStoreBackupRejectsCorrupted(t *testing.T) {
	setupFidoStoreTestEnv(t)
	badPayloads := [][]byte{
		[]byte("{not json"),
		[]byte("[]"),
		[]byte(`{"credentials":{}}`),
		[]byte(`{"card":"oops","credentials":[]}`),
		[]byte(`{"kdf":[],"credentials":[]}`),
		[]byte(`{"credentials":[123]}`),
		[]byte(`{"credentials":[{"meta":[],"secret":{"inner":"eA=="}}]}`),
		[]byte(`{"credentials":[{"meta":{},"secret":{"inner":"!!!"}}]}`),
		[]byte(`{"credentials":[{"meta":{},"secret":{"inner":""}}]}`),
		[]byte(`{"credentials":[{"meta":{}}]}`),
	}
	for i, raw := range badPayloads {
		if _, err := fidoStoreDecodeBackup(raw); err == nil {
			t.Fatalf("坏备份 #%d 应被拒绝: %s", i, raw)
		}
	}
	if _, err := fidoStoreDecodeBackup([]byte(`{"credentials":[]}`)); err != nil {
		t.Fatalf("空凭据列表的备份应可解析: %v", err)
	}

	store, err := fidoOpenStore("GUID-BAD", "", "Guard Card", true)
	if err != nil {
		t.Fatal(err)
	}
	origSalt := fidoStoreString(fidoStoreMap(store.data["kdf"])["salt"])
	store.card()["name"] = "Guard Card"
	if _, err := store.save(); err != nil {
		t.Fatal(err)
	}

	// 第一条合法、第二条损坏：整包拒绝，且 store 不应被部分修改（kdf/card/credentials 保持原样）。
	payload := map[string]any{
		"version": json.Number("1"),
		"key":     "bad",
		"kdf": map[string]any{
			"algo":       "pbkdf2-sha256",
			"iterations": json.Number("200000"),
			"salt":       fidoStoreB64Encode([]byte("different-salt-0123456789abcdef")),
		},
		"card": map[string]any{"guid": "GUID-OTHER", "serial": "S-OTHER", "name": "Other"},
		"credentials": []any{
			map[string]any{
				"uuid": "u1",
				"meta": map[string]any{"rp_id": "ok.example", "credential_id": fidoStoreB64URLEncode([]byte("ok"))},
				"secret": map[string]any{
					"inner":         fidoStoreB64Encode([]byte("abc")),
					"temp_key_salt": fidoStoreB64Encode(make([]byte, 16)),
					"temp_key_enc":  fidoStoreB64Encode([]byte("enc")),
				},
			},
			map[string]any{
				"uuid": "u2",
				"meta": map[string]any{"rp_id": "bad.example", "credential_id": fidoStoreB64URLEncode([]byte("bad"))},
				"secret": map[string]any{
					"inner": "%%%",
				},
			},
		},
	}
	added, skipped, _, err := store.importFromBackup(payload)
	if err == nil || added != 0 || skipped != 0 {
		t.Fatalf("损坏备份导入应报错且不写入: added=%d skipped=%d err=%v", added, skipped, err)
	}
	if fidoStoreString(fidoStoreMap(store.data["kdf"])["salt"]) != origSalt {
		t.Fatal("损坏备份不应修改 kdf")
	}
	if store.card()["name"] != "Guard Card" || store.card()["serial"] != "" {
		t.Fatalf("损坏备份不应修改 card: %#v", store.card())
	}
	reloaded, err := fidoLoadStore(store.key)
	if err != nil || len(reloaded.credentials()) != 0 {
		t.Fatalf("损坏备份不应落盘凭据: %v", err)
	}
	if _, _, _, err := store.importFromBackup(nil); err == nil {
		t.Fatal("nil payload 应报错")
	}
}

func TestFidoStoreBackupCollectRestore(t *testing.T) {
	setupFidoStoreTestEnv(t)
	storeA, err := fidoOpenStore("GUID-COL-A", "SER-COL-A", "Collect Card", true)
	if err != nil {
		t.Fatal(err)
	}
	masterA, err := storeA.masterKey("12345678")
	if err != nil {
		t.Fatal(err)
	}
	secretPayload := []byte("collect secret")
	entry, err := storeA.addCredential(masterA, map[string]any{
		"rp_id":         "collect.example",
		"user_name":     "collector",
		"credential_id": fidoStoreB64URLEncode([]byte("collect-cred")),
		"algorithm":     -7,
	}, secretPayload)
	if err != nil {
		t.Fatal(err)
	}
	entryUUID := fidoStoreString(entry["uuid"])
	storeB, err := fidoOpenStore("GUID-COL-B", "", "Empty Card", true)
	if err != nil {
		t.Fatal(err)
	}

	stores := []*fidoStore{storeA, storeB}
	// 同 guid 但凭据更少的副本不应被选中。
	dup := fidoStoreBlank("guid-dup")
	dup.card()["guid"] = "GUID-COL-A"
	dup.card()["serial"] = "SER-COL-A"
	dup.card()["name"] = "Collect Card"
	if got := fidoStoreBackupFind([]*fidoStore{dup, storeA}, "guid-col-a", ""); got != storeA {
		t.Fatalf("应选凭据更多的库: %#v", got)
	}
	if got := fidoStoreBackupFind(stores, "", "Collect Card"); got != storeA {
		t.Fatalf("按名称查找失败: %#v", got)
	}
	if got := fidoStoreBackupFind(stores, "GUID-NONE", "Nope"); got != nil {
		t.Fatalf("不应命中: %#v", got)
	}

	section, files, log, err := fidoStoreBackupCollect(stores, "guid-col-a", "")
	if err != nil || section == nil {
		t.Fatalf("collect err=%v section=%v", err, section)
	}
	arcname := "fido/" + storeA.key + ".json"
	if section.Key != storeA.key || section.File != arcname || section.Count != 1 ||
		section.Card == nil || len(files) != 1 || len(files[arcname]) != section.Size {
		t.Fatalf("section=%+v files=%v", section, files)
	}
	assertFidoStoreTime(t, section.ExportedAt)
	if len(log) == 0 || !strings.Contains(log[0], "已备份 FIDO2 凭据 1 条") {
		t.Fatalf("collect log=%v", log)
	}
	content, ok := files[arcname]
	if !ok {
		t.Fatalf("缺少包内文件 %s", arcname)
	}
	payload, err := fidoStoreDecodeBackup(content)
	if err != nil {
		t.Fatalf("收集出的备份解析失败: %v", err)
	}
	if payload["key"] != storeA.key || len(fidoStoreSlice(payload["credentials"])) != 1 {
		t.Fatalf("备份内容不符: %#v", payload)
	}

	// 没凭据/没匹配：返回 nil section 与提示。
	section, files, log, err = fidoStoreBackupCollect(stores, "", "Empty Card")
	if err != nil || section != nil || len(files) != 0 || len(log) != 1 || !strings.Contains(log[0], "没有 FIDO2 凭据") {
		t.Fatalf("空卡 collect 结果不符: section=%v files=%v log=%v err=%v", section, files, log, err)
	}

	// 还原到新卡片身份（避免按 serial/name 兜底命中已有库）。
	restorePayload := map[string]any{}
	for k, v := range payload {
		restorePayload[k] = v
	}
	restorePayload["card"] = map[string]any{
		"guid":   "GUID-RESTORED",
		"serial": "SER-RESTORED",
		"name":   "Restored Card",
	}
	restoreLog := []string{}
	beforeCount := len(fidoListStores())
	added, skipped, err := fidoStoreBackupRestore(restorePayload, "GUID-RESTORED", &restoreLog)
	if err != nil || added != 1 || skipped != 0 {
		t.Fatalf("restore added=%d skipped=%d err=%v log=%v", added, skipped, err, restoreLog)
	}
	if len(fidoListStores()) != beforeCount+1 {
		t.Fatalf("还原应创建新库: before=%d after=%d", beforeCount, len(fidoListStores()))
	}
	hasRestoredLine, hasPinHint := false, false
	for _, line := range restoreLog {
		if strings.Contains(line, "已还原 FIDO2 凭据: 新增 1 条，跳过 0 条") {
			hasRestoredLine = true
		}
		if strings.Contains(line, "首次认证时 Windows 会要求输入卡片 PIN") {
			hasPinHint = true
		}
	}
	if !hasRestoredLine || !hasPinHint {
		t.Fatalf("restore 日志不符: %v", restoreLog)
	}
	restored, err := fidoResolveStore("GUID-RESTORED", "SER-RESTORED", "Restored Card", false)
	if err != nil || restored == nil {
		t.Fatalf("找不到还原后的库: %v", err)
	}
	restoredMaster, err := restored.masterKey("12345678")
	if err != nil || string(restoredMaster) != string(masterA) {
		t.Fatal("还原后应按备份盐复用 PIN 派生密钥")
	}
	if plain, err := restored.getSecret(restoredMaster, entryUUID); err != nil || string(plain) != string(secretPayload) {
		t.Fatalf("还原后解密失败: %q %v", plain, err)
	}

	// 空 payload 的还原：无凭据；损坏 payload 拒绝且不创建新库。
	beforeCount = len(fidoListStores())
	restoreLog = nil
	if added, skipped, err := fidoStoreBackupRestore(nil, "GUID-NIL", &restoreLog); err == nil || added != 0 || skipped != 0 {
		t.Fatalf("nil restore 应报错: %d %d %v", added, skipped, err)
	}
	if len(restoreLog) == 0 || !strings.Contains(restoreLog[0], "FIDO2 凭据还原失败") {
		t.Fatalf("nil restore 日志=%v", restoreLog)
	}
	if len(fidoListStores()) != beforeCount {
		t.Fatal("损坏还原不应创建新库")
	}

	// 还原到已有同身份库（serial/name 兜底命中 storeA）：重复条目应跳过。
	restoreLog = nil
	added, skipped, err = fidoStoreBackupRestore(payload, "", &restoreLog)
	if err != nil || added != 0 || skipped != 1 {
		t.Fatalf("重复还原 added=%d skipped=%d err=%v", added, skipped, err)
	}
	if strings.Contains(strings.Join(restoreLog, "\n"), "备份里的 FIDO 凭据都已存在") == false {
		t.Fatalf("重复还原日志=%v", restoreLog)
	}
}
