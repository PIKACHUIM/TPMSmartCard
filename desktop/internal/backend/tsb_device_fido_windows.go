package backend

import (
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const (
	tsbFidoDir           = "fido"
	tsbFidoStoreVersion  = 1
	tsbFidoKDFIterations = 200000
)

type tsbFidoSection struct {
	Key        string `json:"key"`
	File       string `json:"file"`
	Count      int    `json:"count"`
	Card       any    `json:"card"`
	ExportedAt string `json:"exported_at"`
	Size       int    `json:"size"`
}

func tsbNowText(e *tsbEngine) string {
	return e.currentTime().Format("2006-01-02 15:04:05")
}

func tsbJSONEncodeIndent(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func tsbJSONDecodeUseNumber(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("trailing data")
	}
	return v, nil
}

func tsbMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func tsbSlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

func tsbString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "True"
		}
		return "False"
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

func tsbInt(v any, fallback int) int {
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return int(n)
		}
		if f, err := x.Float64(); err == nil {
			return int(f)
		}
	case float64:
		return int(x)
	case int:
		return x
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil {
			return n
		}
	}
	return fallback
}

func tsbB64Decode(text string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(strings.TrimSpace(text))
}

func tsbB64Encode(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

func tsbB64URLDecode(text string) ([]byte, error) {
	raw := strings.TrimRight(text, "=")
	raw = strings.NewReplacer("-", "+", "_", "/").Replace(raw)
	if pad := len(raw) % 4; pad != 0 {
		raw += strings.Repeat("=", 4-pad)
	}
	return base64.StdEncoding.DecodeString(raw)
}

func tsbFidoCardKey(guid, serial, name string) string {
	guid = strings.ToLower(strings.TrimSpace(strings.Trim(strings.TrimSpace(guid), "{}")))
	if guid != "" {
		return "guid-" + strings.ReplaceAll(guid, "-", "")
	}
	serial = strings.ToLower(strings.TrimSpace(serial))
	if serial != "" {
		var b strings.Builder
		for _, r := range serial {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
				if len([]rune(b.String())) >= 32 {
					break
				}
			}
		}
		if b.Len() > 0 {
			return "serial-" + b.String()
		}
	}
	sum := sha1.Sum([]byte(name))
	return "name-" + hex.EncodeToString(sum[:])[:16]
}

func tsbFidoUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("00000000-0000-4000-8000-%012x", os.Getpid())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (e *tsbEngine) fidoDir() string {
	return filepath.Join(e.paths.roamingBase, "TPMSmartCard", "Fido")
}

func (e *tsbEngine) fidoCardsDir() string {
	dir := filepath.Join(e.fidoDir(), "cards")
	_ = os.MkdirAll(dir, 0755)
	return dir
}

type tsbFidoStore struct {
	key  string
	data map[string]any
}

func (s *tsbFidoStore) credentials() []any {
	if s.data == nil {
		return nil
	}
	if items, ok := s.data["credentials"].([]any); ok {
		return items
	}
	items := []any{}
	s.data["credentials"] = items
	return items
}

func (s *tsbFidoStore) card() map[string]any {
	card := tsbMap(s.data["card"])
	if card == nil {
		card = map[string]any{}
		s.data["card"] = card
	}
	return card
}

func (s *tsbFidoStore) displayName() string {
	card := s.card()
	for _, field := range []string{"name", "serial"} {
		if v := tsbString(card[field]); v != "" {
			return v
		}
	}
	return s.key
}

func (e *tsbEngine) fidoLoadStore(key string) (*tsbFidoStore, error) {
	path := filepath.Join(e.fidoCardsDir(), key+".json")
	stat, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("凭据文件无法读取: %s (%s)", path, err)
	}
	if stat.IsDir() {
		return nil, fmt.Errorf("凭据文件无法读取: %s (is a directory)", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("凭据文件无法读取: %s (%s)", path, err)
	}
	decoded, err := tsbJSONDecodeUseNumber(raw)
	if err != nil {
		return nil, fmt.Errorf("凭据文件无法读取: %s (%s)", path, err)
	}
	data := tsbMap(decoded)
	if data == nil {
		return nil, fmt.Errorf("凭据文件格式不正确: %s", path)
	}
	if _, ok := data["credentials"]; !ok {
		return nil, fmt.Errorf("凭据文件格式不正确: %s", path)
	}
	return &tsbFidoStore{key: key, data: data}, nil
}

func (e *tsbEngine) fidoListAll() []*tsbFidoStore {
	var stores []*tsbFidoStore
	entries, err := os.ReadDir(e.fidoCardsDir())
	if err != nil {
		return stores
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		key := name[:len(name)-5]
		store, err := e.fidoLoadStore(key)
		if err != nil || store == nil {
			continue
		}
		stores = append(stores, store)
	}
	return stores
}

func (e *tsbEngine) fidoSaveStore(store *tsbFidoStore) error {
	store.data["updated_at"] = tsbNowText(e)
	content, err := tsbJSONEncodeIndent(store.data)
	if err != nil {
		return err
	}
	dir := e.fidoCardsDir()
	path := filepath.Join(dir, store.key+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, content, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (e *tsbEngine) fidoBlankStore(key, guid, serial, name string) *tsbFidoStore {
	salt := make([]byte, 32)
	_, _ = rand.Read(salt)
	now := tsbNowText(e)
	card := map[string]any{"guid": guid, "serial": serial, "name": name, "enabled": true}
	data := map[string]any{
		"version":      json.Number(strconv.Itoa(tsbFidoStoreVersion)),
		"card":         card,
		"kdf":          map[string]any{"algo": "pbkdf2-sha256", "iterations": json.Number(strconv.Itoa(tsbFidoKDFIterations)), "salt": tsbB64Encode(salt)},
		"guard":        nil,
		"pin_verifier": nil,
		"credentials":  []any{},
		"created_at":   now,
		"updated_at":   now,
	}
	return &tsbFidoStore{key: key, data: data}
}

func (e *tsbEngine) fidoFindByIdentity(serial, name string) *tsbFidoStore {
	wantedSerial := strings.ToLower(strings.TrimSpace(serial))
	wantedName := strings.TrimSpace(name)
	if wantedSerial == "" && wantedName == "" {
		return nil
	}
	var matches []*tsbFidoStore
	for _, store := range e.fidoListAll() {
		card := store.card()
		if wantedSerial != "" && strings.EqualFold(strings.TrimSpace(tsbString(card["serial"])), wantedSerial) {
			matches = append(matches, store)
			continue
		}
		if wantedName != "" && strings.TrimSpace(tsbString(card["name"])) == wantedName {
			matches = append(matches, store)
		}
	}
	if len(matches) == 0 {
		return nil
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return len(matches[i].credentials()) > len(matches[j].credentials())
	})
	return matches[0]
}

func (e *tsbEngine) fidoResolveStore(guid, serial, name string) (*tsbFidoStore, error) {
	key := tsbFidoCardKey(guid, serial, name)
	store, err := e.fidoLoadStore(key)
	if err != nil {
		return nil, err
	}
	created := false
	if store == nil {
		store = e.fidoFindByIdentity(serial, name)
	}
	if store == nil {
		store = e.fidoBlankStore(key, guid, serial, name)
		created = true
	}
	changed := created
	card := store.card()
	for _, field := range []struct{ key, value string }{{"guid", guid}, {"serial", serial}, {"name", name}} {
		if field.value != "" && tsbString(card[field.key]) != field.value {
			card[field.key] = field.value
			changed = true
		}
	}
	if changed {
		if err := e.fidoSaveStore(store); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func (e *tsbEngine) fidoCollect(guid, name string) (*tsbFidoSection, map[string][]byte, []string, error) {
	if e.fidoCollectFn != nil {
		return e.fidoCollectFn(guid, name)
	}
	log := []string{}
	var chosen *tsbFidoStore
	for _, store := range e.fidoListAll() {
		card := store.card()
		if guid != "" && strings.EqualFold(tsbString(card["guid"]), guid) {
			if chosen == nil || len(store.credentials()) > len(chosen.credentials()) {
				chosen = store
			}
			continue
		}
		if name != "" && tsbString(card["name"]) == name {
			if chosen == nil || len(store.credentials()) > len(chosen.credentials()) {
				chosen = store
			}
		}
	}
	if chosen == nil || len(chosen.credentials()) == 0 {
		log = append(log, "该卡片没有 FIDO2 凭据（跳过）")
		return nil, nil, log, nil
	}
	credentials := chosen.credentials()
	exported := make([]any, 0, len(credentials))
	var warnings []string
	for _, rawEntry := range credentials {
		entry := tsbMap(rawEntry)
		if entry == nil {
			entry = map[string]any{}
		}
		record := tsbMap(entry["secret"])
		if record == nil {
			record = map[string]any{}
		}
		dataBytes, err := tsbB64Decode(tsbString(record["data"]))
		if err != nil {
			return nil, nil, log, fmt.Errorf("FIDO2 凭据数据损坏: %s", err)
		}
		outer := tsbString(record["outer"])
		inner := dataBytes
		exportedOuter := "none"
		if outer == "dpapi-machine" {
			plain, note := e.dpapiUnprotectScoped(dataBytes, []string{""}, []uint32{tsbDPAPIFlagMachine})
			if plain == nil {
				msg := fmt.Sprintf("本机 DPAPI 解不开该凭据（备份来自其它电脑，或系统重装过）：%s", note)
				warnings = append(warnings, fmt.Sprintf("凭据 %s 的 DPAPI 外层无法解开，备份里保存的是原样密文（仅在当前系统可用）: %s", tsbString(entry["uuid"]), msg))
				inner = dataBytes
				exportedOuter = outer
			} else {
				inner = plain
				exportedOuter = "none"
			}
		}
		exported = append(exported, map[string]any{
			"uuid":         entry["uuid"],
			"meta":         entry["meta"],
			"created_at":   entry["created_at"],
			"last_used_at": entry["last_used_at"],
			"secret": map[string]any{
				"outer":         exportedOuter,
				"temp_key_salt": record["temp_key_salt"],
				"temp_key_enc":  record["temp_key_enc"],
				"inner":         tsbB64Encode(inner),
			},
		})
	}
	exportedAt := tsbNowText(e)
	payload := map[string]any{
		"version":     json.Number(strconv.Itoa(tsbFidoStoreVersion)),
		"key":         chosen.key,
		"card":        chosen.card(),
		"kdf":         chosen.data["kdf"],
		"exported_at": exportedAt,
		"credentials": exported,
	}
	content, err := tsbJSONEncodeIndent(payload)
	if err != nil {
		return nil, nil, log, err
	}
	arcname := fmt.Sprintf("%s/%s.json", tsbFidoDir, chosen.key)
	section := &tsbFidoSection{
		Key:        chosen.key,
		File:       arcname,
		Count:      len(credentials),
		Card:       chosen.card(),
		ExportedAt: exportedAt,
		Size:       len(content),
	}
	log = append(log, fmt.Sprintf("已备份 FIDO2 凭据 %d 条（%s）", len(credentials), chosen.displayName()))
	log = append(log, warnings...)
	return section, map[string][]byte{arcname: content}, log, nil
}

func (e *tsbEngine) fidoUnwrapOuter(data []byte, outer string) ([]byte, error) {
	if outer != "dpapi-machine" {
		return data, nil
	}
	plain, note := e.dpapiUnprotectScoped(data, []string{""}, []uint32{tsbDPAPIFlagMachine})
	if plain == nil {
		return nil, fmt.Errorf("本机 DPAPI 解不开该凭据（备份来自其它电脑，或系统重装过）：%s", note)
	}
	return plain, nil
}

func (e *tsbEngine) fidoRestore(pkg *tsbPackage, section *tsbFidoSection, guid string, log *[]string) (int, int) {
	if e.fidoRestoreFn != nil {
		return e.fidoRestoreFn(pkg, section, guid, log)
	}
	if section == nil {
		*log = append(*log, "备份里没有 FIDO2 凭据（跳过）")
		return 0, 0
	}
	rel := strings.ReplaceAll(section.File, `\`, "/")
	if rel == "" || !pkg.exists(rel) {
		*log = append(*log, fmt.Sprintf("FIDO2 凭据文件在备份包里缺失（跳过）: %s", rel))
		return 0, 0
	}
	raw, err := pkg.read(rel)
	if err != nil {
		*log = append(*log, fmt.Sprintf("FIDO2 凭据文件无法解析（跳过）: %s (%s)", rel, err))
		return 0, 0
	}
	decoded, err := tsbJSONDecodeUseNumber(raw)
	if err != nil {
		*log = append(*log, fmt.Sprintf("FIDO2 凭据文件无法解析（跳过）: %s (%s)", rel, err))
		return 0, 0
	}
	payload := tsbMap(decoded)
	if payload == nil {
		*log = append(*log, fmt.Sprintf("FIDO2 凭据文件无法解析（跳过）: %s (not an object)", rel))
		return 0, 0
	}
	card := tsbMap(payload["card"])
	if card == nil {
		card = map[string]any{}
	}
	targetGUID := guid
	if targetGUID == "" {
		targetGUID = tsbString(card["guid"])
	}
	store, err := e.fidoResolveStore(targetGUID, tsbString(card["serial"]), tsbString(card["name"]))
	if err != nil {
		*log = append(*log, "FIDO2 凭据还原失败: "+err.Error())
		return 0, 0
	}
	added, skipped, warnings := e.fidoImportFromBackup(store, payload)
	*log = append(*log, fmt.Sprintf("已还原 FIDO2 凭据: 新增 %d 条，跳过 %d 条", added, skipped))
	*log = append(*log, warnings...)
	if added > 0 {
		*log = append(*log, "提示：FIDO2 凭据仍由卡片 PIN 保护，第一次使用时需要用卡片 PIN 解锁；若 PIN 已修改，改用新 PIN 即可")
		*log = append(*log, "首次认证时 Windows 会要求输入卡片 PIN（还原后本机解锁材料需要重建一次）")
	}
	return added, skipped
}

func tsbCredentialID(m map[string]any) string {
	if m == nil {
		return ""
	}
	return tsbString(m["credential_id"])
}

func tsbHasCredentialID(credentials []any, credID string) bool {
	want, err := tsbB64URLDecode(credID)
	if err != nil {
		return false
	}
	for _, raw := range credentials {
		entry := tsbMap(raw)
		if entry == nil {
			continue
		}
		meta := tsbMap(entry["meta"])
		id := tsbCredentialID(meta)
		if id == "" {
			continue
		}
		have, err := tsbB64URLDecode(id)
		if err == nil && bytes.Equal(have, want) {
			return true
		}
	}
	return false
}

func (e *tsbEngine) fidoImportFromBackup(store *tsbFidoStore, payload map[string]any) (int, int, []string) {
	var warnings []string
	if source := tsbMap(payload["kdf"]); source != nil && tsbString(source["salt"]) != "" {
		existingKDF := tsbMap(store.data["kdf"])
		currentSalt := ""
		if existingKDF != nil {
			currentSalt = tsbString(existingKDF["salt"])
		}
		if tsbString(source["salt"]) != currentSalt && store.data["guard"] != nil {
			store.data["guard"] = nil
			warnings = append(warnings, "备份里的密钥派生盐与本机不同，已丢弃旧的解锁副本（下一次输入卡片 PIN 会自动重建）")
		}
		iterations := tsbInt(source["iterations"], tsbFidoKDFIterations)
		if iterations <= 0 {
			iterations = tsbFidoKDFIterations
		}
		store.data["kdf"] = map[string]any{
			"algo":       "pbkdf2-sha256",
			"iterations": json.Number(strconv.Itoa(iterations)),
			"salt":       source["salt"],
		}
	}
	if card := tsbMap(payload["card"]); card != nil {
		storeCard := store.card()
		for _, field := range []string{"guid", "serial", "name"} {
			if v := tsbString(card[field]); v != "" && tsbString(storeCard[field]) == "" {
				storeCard[field] = v
			}
		}
	}
	added, skipped := 0, 0
	credentials := store.credentials()
	for _, rawItem := range tsbSlice(payload["credentials"]) {
		item := tsbMap(rawItem)
		if item == nil {
			skipped++
			continue
		}
		meta := tsbMap(item["meta"])
		if meta == nil {
			meta = map[string]any{}
		}
		credID := tsbCredentialID(meta)
		if credID == "" {
			skipped++
			continue
		}
		if tsbHasCredentialID(credentials, credID) {
			skipped++
			continue
		}
		secret := tsbMap(item["secret"])
		if secret == nil {
			secret = map[string]any{}
		}
		inner, err := tsbB64Decode(tsbString(secret["inner"]))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("FIDO2 凭据 %s 的内层密文损坏，已跳过", tsbString(item["uuid"])))
			skipped++
			continue
		}
		data := inner
		outer := "none"
		if blob, _ := e.dpapiProtect(inner, "", tsbDPAPIFidoDesc, tsbDPAPIFlagMachine); blob != nil {
			data = blob
			outer = "dpapi-machine"
		}
		uuid := tsbString(item["uuid"])
		if uuid == "" {
			uuid = tsbFidoUUID()
		}
		createdAt := tsbString(item["created_at"])
		if createdAt == "" {
			createdAt = tsbNowText(e)
		}
		entry := map[string]any{
			"uuid": uuid,
			"meta": meta,
			"secret": map[string]any{
				"version":       json.Number("1"),
				"outer":         outer,
				"temp_key_salt": secret["temp_key_salt"],
				"temp_key_enc":  secret["temp_key_enc"],
				"data":          tsbB64Encode(data),
			},
			"created_at":   createdAt,
			"last_used_at": tsbString(item["last_used_at"]),
		}
		credentials = append(credentials, entry)
		store.data["credentials"] = credentials
		added++
	}
	if added > 0 {
		if err := e.fidoSaveStore(store); err != nil {
			warnings = append(warnings, "FIDO2 凭据保存失败: "+err.Error())
		}
	}
	if len(tsbSlice(payload["credentials"])) > 0 && added == 0 {
		warnings = append(warnings, "备份里的 FIDO 凭据都已存在，未重复导入")
	}
	return added, skipped, warnings
}
