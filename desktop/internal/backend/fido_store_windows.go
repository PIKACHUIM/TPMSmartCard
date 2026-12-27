package backend

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// FIDO2 凭据存储与设置/备份数据层。
//
// 与 Python Module/FidoStore.py、Module/Paths.py、Module/FidoBackup.py 保持
// 路径与文件格式兼容：
//
//	%APPDATA%\TPMSmartCard\Fido\settings.json
//	%APPDATA%\TPMSmartCard\Fido\cards\<card_key>.json
//
// store JSON 用 map[string]any 承载，读写时保留未知字段（与 Python 原样透传一致）。
const (
	fidoStoreVersion       = 1
	fidoStoreKDFIterations = 200000
	fidoStoreCardsSubdir   = "cards"
	fidoStoreSettingsName  = "settings.json"
	fidoStoreBackupDir     = "fido"

	fidoStoreOuterDPAPI = "dpapi-machine"
	fidoStoreOuterNone  = "none"
)

// fidoStoreError 对应 Python FidoStore.StoreError：可预期的存储错误，message 可展示。
type fidoStoreError struct{ Message string }

func (e *fidoStoreError) Error() string { return e.Message }

func fidoStoreErrorf(format string, args ...any) error {
	return &fidoStoreError{Message: fmt.Sprintf(format, args...)}
}

var fidoStoreErrAuth = errors.New("fido store aead authentication failed")

// --------------------------------------------------------------------------- //
// 基础工具
// --------------------------------------------------------------------------- //

func fidoStoreNow() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

func fidoStoreB64Encode(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

func fidoStoreB64Decode(text string) ([]byte, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return []byte{}, nil
	}
	return base64.StdEncoding.DecodeString(text)
}

func fidoStoreB64URLEncode(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}

func fidoStoreB64URLDecode(text string) ([]byte, error) {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return []byte{}, nil
	}
	raw = strings.NewReplacer("-", "+", "_", "/").Replace(raw)
	raw = strings.TrimRight(raw, "=")
	if pad := len(raw) % 4; pad != 0 {
		raw += strings.Repeat("=", 4-pad)
	}
	return base64.StdEncoding.DecodeString(raw)
}

func fidoStoreJSONEncode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func fidoStoreJSONDecode(data []byte) (any, error) {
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

func fidoStoreMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func fidoStoreSlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

func fidoStoreString(v any) string {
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

func fidoStoreInt(v any, fallback int) int {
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

func fidoStoreBool(v any, fallback bool) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "true", "yes":
			return true
		case "", "0", "false", "no":
			return false
		}
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n != 0
		}
		if f, err := x.Float64(); err == nil {
			return f != 0
		}
	case float64:
		return x != 0
	case int:
		return x != 0
	}
	return fallback
}

// fidoStoreTruthy 近似 Python 的真值判断（用于 guard/pin_verifier/optional 字段）。
func fidoStoreTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n != 0
		}
		if f, err := x.Float64(); err == nil {
			return f != 0
		}
		return x.String() != ""
	case float64:
		return x != 0
	case int:
		return x != 0
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	default:
		return true
	}
}

func fidoStoreUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("00000000-0000-4000-8000-%012x", os.Getpid())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func fidoStoreHMACSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

// --------------------------------------------------------------------------- //
// 路径
// --------------------------------------------------------------------------- //

// fidoStoreRoot 返回 FIDO 数据目录 %APPDATA%\TPMSmartCard\Fido（与 Paths.fido_dir 一致）。
func fidoStoreRoot() string {
	base := strings.TrimSpace(os.Getenv("APPDATA"))
	if base == "" {
		home := strings.TrimSpace(os.Getenv("USERPROFILE"))
		if home == "" {
			if dir, err := os.UserHomeDir(); err == nil {
				home = dir
			}
		}
		if home == "" {
			home = "."
		}
		base = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(base, "TPMSmartCard", "Fido")
}

func fidoStoreCardsDir() string {
	dir := filepath.Join(fidoStoreRoot(), fidoStoreCardsSubdir)
	_ = os.MkdirAll(dir, 0755)
	return dir
}

func fidoStoreSettingsPath() string {
	return filepath.Join(fidoStoreRoot(), fidoStoreSettingsName)
}

func fidoStoreCardPath(key string) string {
	return filepath.Join(fidoStoreCardsDir(), key+".json")
}

func fidoStoreValidKey(key string) bool {
	return key != "" && key != "." && key != ".." &&
		!strings.ContainsAny(key, "/\\:") && !strings.ContainsRune(key, 0)
}

// --------------------------------------------------------------------------- //
// 卡片标识（对应 FidoStore.card_key）
// --------------------------------------------------------------------------- //

func fidoStoreCardKey(guid, serial, name string) string {
	g := strings.ToLower(strings.Trim(strings.TrimSpace(guid), "{}"))
	if g != "" {
		return "guid-" + strings.ReplaceAll(g, "-", "")
	}
	s := strings.ToLower(strings.TrimSpace(serial))
	if s != "" {
		var b strings.Builder
		count := 0
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
				count++
				if count >= 32 {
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

// --------------------------------------------------------------------------- //
// 外层 DPAPI 封装（与 FidoStore._wrap_outer / _unwrap_outer 一致）
// --------------------------------------------------------------------------- //

func fidoStoreWrapOuter(inner []byte) ([]byte, string) {
	blob, _ := tsbDPAPICrypt(inner, true, tsbDPAPIFidoDesc, tsbDPAPIFlagMachine, "")
	if blob != nil {
		return blob, fidoStoreOuterDPAPI
	}
	return append([]byte(nil), inner...), fidoStoreOuterNone
}

func fidoStoreUnwrapOuter(blob []byte, outer string) ([]byte, error) {
	if outer != fidoStoreOuterDPAPI {
		return blob, nil
	}
	plain, note := tsbDPAPIUnprotectWith(blob, []string{""}, []uint32{tsbDPAPIFlagMachine})
	if plain == nil {
		return nil, fidoStoreErrorf("本机 DPAPI 解不开该凭据（备份来自其它电脑，或系统重装过）：%s", note)
	}
	return plain, nil
}

// AES-256-GCM：nonce(12) + ciphertext + tag，对应 Python _aes_encrypt / _aes_decrypt。
func fidoStoreAESEncrypt(key, plaintext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return append(nonce, gcm.Seal(nil, nonce, plaintext, aad)...), nil
}

func fidoStoreAESDecrypt(key, blob, aad []byte) ([]byte, error) {
	if len(blob) <= 12 {
		return nil, fidoStoreErrorf("密文长度不正确")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, blob[:12], blob[12:], aad)
	if err != nil {
		return nil, fidoStoreErrAuth
	}
	return plain, nil
}

// --------------------------------------------------------------------------- //
// 全局设置（settings.json）
// --------------------------------------------------------------------------- //

type fidoStoreSettings struct {
	Enabled         bool   `json:"enabled"`
	Autostart       bool   `json:"autostart"`
	SessionTimeout  int    `json:"session_timeout"`
	DriverHintShown bool   `json:"driver_hint_shown"`
	SettingsVersion int    `json:"settings_version"`
	PinMode         string `json:"pin_mode"`
	ActiveCard      string `json:"active_card"`
}

func fidoStoreDefaultSettings() map[string]any {
	return map[string]any{
		"enabled":           true,
		"autostart":         false,
		"session_timeout":   json.Number("900"),
		"driver_hint_shown": false,
		"settings_version":  json.Number("1"),
		"pin_mode":          "clientpin",
		"active_card":       "",
	}
}

func fidoStoreSettingsFromMap(m map[string]any) fidoStoreSettings {
	return fidoStoreSettings{
		Enabled:         fidoStoreBool(m["enabled"], true),
		Autostart:       fidoStoreBool(m["autostart"], false),
		SessionTimeout:  fidoStoreInt(m["session_timeout"], 900),
		DriverHintShown: fidoStoreBool(m["driver_hint_shown"], false),
		SettingsVersion: fidoStoreInt(m["settings_version"], 1),
		PinMode:         fidoStoreString(m["pin_mode"]),
		ActiveCard:      fidoStoreString(m["active_card"]),
	}
}

func fidoStoreSettingsToMap(s fidoStoreSettings) map[string]any {
	return map[string]any{
		"enabled":           s.Enabled,
		"autostart":         s.Autostart,
		"session_timeout":   json.Number(strconv.Itoa(s.SessionTimeout)),
		"driver_hint_shown": s.DriverHintShown,
		"settings_version":  json.Number(strconv.Itoa(s.SettingsVersion)),
		"pin_mode":          s.PinMode,
		"active_card":       s.ActiveCard,
	}
}

// fidoStoreReadSettingsMap 对应 FidoStore.read_settings：只合并 DEFAULT_SETTINGS 中的键，
// 文件缺失或损坏时返回默认值。
func fidoStoreReadSettingsMap() map[string]any {
	settings := fidoStoreDefaultSettings()
	raw, err := os.ReadFile(fidoStoreSettingsPath())
	if err != nil {
		return settings
	}
	decoded, err := fidoStoreJSONDecode(raw)
	if err != nil {
		return settings
	}
	data, ok := decoded.(map[string]any)
	if !ok {
		return settings
	}
	for key := range settings {
		if v, ok := data[key]; ok {
			settings[key] = v
		}
	}
	return settings
}

func fidoStoreWriteSettingsMap(settings map[string]any) (map[string]any, error) {
	payload := fidoStoreDefaultSettings()
	for k, v := range settings {
		payload[k] = v
	}
	content, err := fidoStoreJSONEncode(payload)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(fidoStoreRoot(), 0755); err != nil {
		return nil, err
	}
	path := fidoStoreSettingsPath()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, content, 0644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return payload, nil
}

// fidoReadSettings 读取 FIDO 服务设置（默认值 + settings.json）。
func fidoReadSettings() fidoStoreSettings {
	return fidoStoreSettingsFromMap(fidoStoreReadSettingsMap())
}

// fidoWriteSettings 写入 FIDO 服务设置（其余字段用默认值补齐，原子写入）。
func fidoWriteSettings(settings fidoStoreSettings) (fidoStoreSettings, error) {
	payload, err := fidoStoreWriteSettingsMap(fidoStoreSettingsToMap(settings))
	if err != nil {
		return fidoStoreSettings{}, err
	}
	return fidoStoreSettingsFromMap(payload), nil
}

// fidoUpdateSettings 对应 FidoService.update_settings：读取现有设置后合并 patch 再写回。
func fidoUpdateSettings(patch map[string]any) (fidoStoreSettings, error) {
	current := fidoStoreReadSettingsMap()
	for k, v := range patch {
		current[k] = v
	}
	payload, err := fidoStoreWriteSettingsMap(current)
	if err != nil {
		return fidoStoreSettings{}, err
	}
	return fidoStoreSettingsFromMap(payload), nil
}

// fidoStorePinMode 对应 FidoService.pin_mode：非法值回退 clientpin。
func fidoStorePinMode(settings fidoStoreSettings) string {
	value := strings.ToLower(strings.TrimSpace(settings.PinMode))
	if value != "clientpin" && value != "builtin" {
		return "clientpin"
	}
	return value
}

// --------------------------------------------------------------------------- //
// 单张卡的凭据库
// --------------------------------------------------------------------------- //

type fidoStore struct {
	key  string
	data map[string]any
}

func fidoStoreBlank(key string) *fidoStore {
	salt := make([]byte, 32)
	_, _ = rand.Read(salt)
	now := fidoStoreNow()
	return &fidoStore{
		key: key,
		data: map[string]any{
			"version": json.Number(strconv.Itoa(fidoStoreVersion)),
			"card": map[string]any{
				"guid":    "",
				"serial":  "",
				"name":    "",
				"enabled": true,
			},
			"kdf": map[string]any{
				"algo":       "pbkdf2-sha256",
				"iterations": json.Number(strconv.Itoa(fidoStoreKDFIterations)),
				"salt":       fidoStoreB64Encode(salt),
			},
			"guard":        nil,
			"pin_verifier": nil,
			"credentials":  []any{},
			"created_at":   now,
			"updated_at":   now,
		},
	}
}

// fidoLoadStore 对应 FidoStore.load：文件不存在返回 (nil, nil)，格式损坏返回 StoreError。
func fidoLoadStore(key string) (*fidoStore, error) {
	if !fidoStoreValidKey(key) {
		return nil, fidoStoreErrorf("凭据文件无法读取: %s (invalid card key)", key)
	}
	path := fidoStoreCardPath(key)
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fidoStoreErrorf("凭据文件无法读取: %s (%s)", path, err)
	}
	if info.IsDir() {
		return nil, fidoStoreErrorf("凭据文件无法读取: %s (is a directory)", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fidoStoreErrorf("凭据文件无法读取: %s (%s)", path, err)
	}
	decoded, err := fidoStoreJSONDecode(raw)
	if err != nil {
		return nil, fidoStoreErrorf("凭据文件无法读取: %s (%s)", path, err)
	}
	data, ok := decoded.(map[string]any)
	if !ok {
		return nil, fidoStoreErrorf("凭据文件格式不正确: %s", path)
	}
	if _, ok := data["credentials"]; !ok {
		return nil, fidoStoreErrorf("凭据文件格式不正确: %s", path)
	}
	return &fidoStore{key: key, data: data}, nil
}

func (s *fidoStore) save() (string, error) {
	if s == nil || !fidoStoreValidKey(s.key) {
		return "", fidoStoreErrorf("凭据文件格式不正确: invalid card key")
	}
	if s.data == nil {
		s.data = map[string]any{}
	}
	s.data["updated_at"] = fidoStoreNow()
	content, err := fidoStoreJSONEncode(s.data)
	if err != nil {
		return "", err
	}
	dir := fidoStoreCardsDir()
	path := filepath.Join(dir, s.key+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, content, 0644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return path, nil
}

func (s *fidoStore) deleteFile() bool {
	if s == nil || !fidoStoreValidKey(s.key) {
		return false
	}
	if err := os.Remove(fidoStoreCardPath(s.key)); err != nil {
		return false
	}
	return true
}

// fidoListStores 对应 FidoStore.list_all：按文件名排序，跳过损坏文件。
func fidoListStores() []*fidoStore {
	stores := []*fidoStore{}
	entries, err := os.ReadDir(fidoStoreCardsDir())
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
		store, err := fidoLoadStore(key)
		if err != nil || store == nil {
			continue
		}
		stores = append(stores, store)
	}
	return stores
}

// fidoOpenStore 对应 FidoStore.open：按卡片身份打开（必要时新建）。
func fidoOpenStore(guid, serial, name string, create bool) (*fidoStore, error) {
	key := fidoStoreCardKey(guid, serial, name)
	store, err := fidoLoadStore(key)
	if err != nil {
		return nil, err
	}
	if store != nil {
		changed := false
		card := store.card()
		for _, pair := range []struct{ field, value string }{{"guid", guid}, {"serial", serial}, {"name", name}} {
			if pair.value != "" && fidoStoreString(card[pair.field]) != pair.value {
				card[pair.field] = pair.value
				changed = true
			}
		}
		if changed {
			if _, err := store.save(); err != nil {
				return nil, err
			}
		}
		return store, nil
	}
	if !create {
		return nil, nil
	}
	store = fidoStoreBlank(key)
	card := store.card()
	card["guid"] = guid
	card["serial"] = serial
	card["name"] = name
	if _, err := store.save(); err != nil {
		return nil, err
	}
	return store, nil
}

func fidoStoreFindByIdentity(serial, name string) (*fidoStore, error) {
	wantedSerial := strings.ToLower(strings.TrimSpace(serial))
	wantedName := strings.TrimSpace(name)
	if wantedSerial == "" && wantedName == "" {
		return nil, nil
	}
	matches := []*fidoStore{}
	for _, store := range fidoListStores() {
		card := store.card()
		if wantedSerial != "" && strings.EqualFold(strings.TrimSpace(fidoStoreString(card["serial"])), wantedSerial) {
			matches = append(matches, store)
			continue
		}
		if wantedName != "" && strings.TrimSpace(fidoStoreString(card["name"])) == wantedName {
			matches = append(matches, store)
		}
	}
	if len(matches) == 0 {
		return nil, nil
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return len(matches[i].credentials()) > len(matches[j].credentials())
	})
	return matches[0], nil
}

// fidoResolveStore 对应 FidoStore.resolve：标准 key 找不到时按 serial/name 兜底匹配旧库。
func fidoResolveStore(guid, serial, name string, create bool) (*fidoStore, error) {
	key := fidoStoreCardKey(guid, serial, name)
	store, err := fidoLoadStore(key)
	if err != nil {
		return nil, err
	}
	if store == nil {
		store, err = fidoStoreFindByIdentity(serial, name)
		if err != nil {
			return nil, err
		}
	}
	if store != nil {
		changed := false
		card := store.card()
		for _, pair := range []struct{ field, value string }{{"guid", guid}, {"serial", serial}, {"name", name}} {
			if pair.value != "" && fidoStoreString(card[pair.field]) != pair.value {
				card[pair.field] = pair.value
				changed = true
			}
		}
		if changed {
			if _, err := store.save(); err != nil {
				return nil, err
			}
		}
		return store, nil
	}
	if !create {
		return nil, nil
	}
	return fidoOpenStore(guid, serial, name, true)
}

func (s *fidoStore) credentials() []any {
	if s.data == nil {
		s.data = map[string]any{}
	}
	items, ok := s.data["credentials"].([]any)
	if !ok {
		items = []any{}
		s.data["credentials"] = items
	}
	return items
}

func (s *fidoStore) card() map[string]any {
	if s.data == nil {
		s.data = map[string]any{}
	}
	card, ok := s.data["card"].(map[string]any)
	if !ok {
		card = map[string]any{}
		s.data["card"] = card
	}
	return card
}

func (s *fidoStore) displayName() string {
	card := s.card()
	if name := fidoStoreString(card["name"]); name != "" {
		return name
	}
	if serial := fidoStoreString(card["serial"]); serial != "" {
		return serial
	}
	return s.key
}

func (s *fidoStore) enabled() bool {
	card := s.card()
	v, ok := card["enabled"]
	if !ok {
		return true
	}
	return fidoStoreBool(v, false)
}

func (s *fidoStore) setEnabled(enabled bool) error {
	s.card()["enabled"] = enabled
	_, err := s.save()
	return err
}

func (s *fidoStore) bound() bool {
	return fidoStoreTruthy(s.data["guard"])
}

// ---- 密钥派生 / 解锁 ------------------------------------------------------ //

func (s *fidoStore) salt() ([]byte, error) {
	kdf := fidoStoreMap(s.data["kdf"])
	if kdf == nil {
		return []byte{}, nil
	}
	return fidoStoreB64Decode(fidoStoreString(kdf["salt"]))
}

func (s *fidoStore) iterations() int {
	kdf := fidoStoreMap(s.data["kdf"])
	if kdf == nil {
		return fidoStoreKDFIterations
	}
	raw, ok := kdf["iterations"]
	if !ok || !fidoStoreTruthy(raw) {
		return fidoStoreKDFIterations
	}
	value := fidoStoreInt(raw, fidoStoreKDFIterations)
	if value <= 0 {
		return fidoStoreKDFIterations
	}
	return value
}

// masterKey 由 PIN 派生 masterKey（不校验）。
func (s *fidoStore) masterKey(pin string) ([]byte, error) {
	salt, err := s.salt()
	if err != nil {
		return nil, fidoStoreErrorf("凭据文件格式不正确: %s", s.key)
	}
	key, err := pbkdf2.Key(sha256.New, pin, salt, s.iterations(), 32)
	if err != nil {
		return nil, err
	}
	return key, nil
}

// unlock 校验 PIN 并返回 masterKey；PIN 不匹配时返回 (nil, nil)。
func (s *fidoStore) unlock(pin string) ([]byte, error) {
	master, err := s.masterKey(pin)
	if err != nil {
		return nil, err
	}
	if guard := fidoStoreMap(s.data["guard"]); guard != nil {
		blob, decodeErr := fidoStoreB64Decode(fidoStoreString(guard["data"]))
		if decodeErr == nil {
			if plain, unwrapErr := fidoStoreUnwrapOuter(blob, fidoStoreString(guard["outer"])); unwrapErr == nil {
				if subtle.ConstantTimeCompare(plain, master) == 1 {
					return master, nil
				}
				return nil, nil
			}
		}
	}
	creds := s.credentials()
	if len(creds) == 0 {
		return master, nil
	}
	entry := fidoStoreMap(creds[0])
	if entry == nil {
		return nil, nil
	}
	record := fidoStoreMap(entry["secret"])
	if record == nil {
		record = map[string]any{}
	}
	if _, err := s.unwrapSecret(master, record); err != nil {
		return nil, nil
	}
	return master, nil
}

// rememberMaster 把 masterKey 用 DPAPI 封装存进 guard。
func (s *fidoStore) rememberMaster(master []byte) error {
	blob, outer := fidoStoreWrapOuter(master)
	s.data["guard"] = map[string]any{
		"algo":  "dpapi-machine",
		"outer": outer,
		"data":  fidoStoreB64Encode(blob),
	}
	_, err := s.save()
	return err
}

// recoverMaster 从 guard 取回 masterKey；缺失或本机解不开返回 nil。
func (s *fidoStore) recoverMaster() []byte {
	if !fidoStoreTruthy(s.data["guard"]) {
		return nil
	}
	guard := fidoStoreMap(s.data["guard"])
	if guard == nil {
		return nil
	}
	blob, err := fidoStoreB64Decode(fidoStoreString(guard["data"]))
	if err != nil {
		return nil
	}
	plain, err := fidoStoreUnwrapOuter(blob, fidoStoreString(guard["outer"]))
	if err != nil {
		return nil
	}
	return plain
}

// ---- PIN 校验材料（clientPIN） ------------------------------------------- //

func (s *fidoStore) hasPinVerifier() bool {
	return fidoStoreTruthy(s.data["pin_verifier"])
}

// fidoPinVerifierVersion 标记当前 CTAP2 pinHash 校验材料格式；旧自定义 PIN 框
// 写入的记录没有该字段，视为 legacy（内容兼容，仅在首次成功时升级，不匹配时失效）。
const fidoPinVerifierVersion = 2

func (s *fidoStore) setPinVerifier(pin string) error {
	sum := sha256.Sum256([]byte(pin))
	blob, outer := fidoStoreWrapOuter(sum[:16])
	s.data["pin_verifier"] = map[string]any{
		"version": json.Number(strconv.Itoa(fidoPinVerifierVersion)),
		"algo":    "sha256-16",
		"outer":   outer,
		"data":    fidoStoreB64Encode(blob),
	}
	_, err := s.save()
	return err
}

// pinVerifierLegacy 判断现有 pin_verifier 是否缺少版本标记（旧流程写入）。
func (s *fidoStore) pinVerifierLegacy() bool {
	record := fidoStoreMap(s.data["pin_verifier"])
	if record == nil {
		return false
	}
	value, ok := record["version"]
	if !ok || value == nil {
		return true
	}
	return fidoStoreInt(value, 0) < fidoPinVerifierVersion
}

// upgradePinVerifier 在旧 verifier 验证成功后补写版本号，避免下次再走兼容分支。
func (s *fidoStore) upgradePinVerifier() error {
	record := fidoStoreMap(s.data["pin_verifier"])
	if record == nil {
		return nil
	}
	record["version"] = json.Number(strconv.Itoa(fidoPinVerifierVersion))
	_, err := s.save()
	return err
}

func fidoStoreCompareDigest(a, b []byte) bool {
	if len(a) > 16 {
		a = a[:16]
	}
	if len(b) > 16 {
		b = b[:16]
	}
	return subtle.ConstantTimeCompare(a, b) == 1
}

func (s *fidoStore) checkPinVerifier(digest []byte) bool {
	if !fidoStoreTruthy(s.data["pin_verifier"]) {
		return false
	}
	record := fidoStoreMap(s.data["pin_verifier"])
	if record == nil {
		return false
	}
	blob, err := fidoStoreB64Decode(fidoStoreString(record["data"]))
	if err != nil {
		return false
	}
	plain, err := fidoStoreUnwrapOuter(blob, fidoStoreString(record["outer"]))
	if err != nil {
		return false
	}
	return fidoStoreCompareDigest(plain, digest)
}

func (s *fidoStore) clearPinVerifier() error {
	if v, ok := s.data["pin_verifier"]; ok && v != nil {
		s.data["pin_verifier"] = nil
		_, err := s.save()
		return err
	}
	return nil
}

// pinRetries 读取持久化的本机 PIN 重试计数；字段缺失按默认 8 次处理。
func (s *fidoStore) pinRetries() int {
	value, ok := s.data["pin_retries"]
	if !ok || value == nil {
		return fidoDefaultPINRetry
	}
	retries := fidoStoreInt(value, fidoDefaultPINRetry)
	if retries < 0 {
		retries = 0
	}
	if retries > fidoDefaultPINRetry {
		retries = fidoDefaultPINRetry
	}
	return retries
}

// setPinRetries 持久化 PIN 重试计数，避免重启服务后本地锁定被重置。
func (s *fidoStore) setPinRetries(retries int) error {
	if retries < 0 {
		retries = 0
	}
	if retries > fidoDefaultPINRetry {
		retries = fidoDefaultPINRetry
	}
	s.data["pin_retries"] = json.Number(strconv.Itoa(retries))
	_, err := s.save()
	return err
}

// ---- 凭据加解密 ----------------------------------------------------------- //

func (s *fidoStore) unwrapSecret(master []byte, record map[string]any) ([]byte, error) {
	if record == nil {
		record = map[string]any{}
	}
	tempSalt, err := fidoStoreB64Decode(fidoStoreString(record["temp_key_salt"]))
	if err != nil {
		return nil, fidoStoreErrorf("密文长度不正确")
	}
	tempKeyEnc, err := fidoStoreB64Decode(fidoStoreString(record["temp_key_enc"]))
	if err != nil {
		return nil, fidoStoreErrorf("密文长度不正确")
	}
	tempKey, err := fidoStoreAESDecrypt(fidoStoreHMACSHA256(master, tempSalt), tempKeyEnc, nil)
	if err != nil {
		if errors.Is(err, fidoStoreErrAuth) {
			return nil, fidoStoreErrorf("PIN 与凭据库不匹配（解密认证失败）")
		}
		return nil, err
	}
	dataBytes, err := fidoStoreB64Decode(fidoStoreString(record["data"]))
	if err != nil {
		return nil, fidoStoreErrorf("密文长度不正确")
	}
	inner, err := fidoStoreUnwrapOuter(dataBytes, fidoStoreString(record["outer"]))
	if err != nil {
		return nil, err
	}
	plain, err := fidoStoreAESDecrypt(tempKey, inner, nil)
	if err != nil {
		if errors.Is(err, fidoStoreErrAuth) {
			return nil, fidoStoreErrorf("PIN 与凭据库不匹配（解密认证失败）")
		}
		return nil, err
	}
	return plain, nil
}

func (s *fidoStore) packSecret(master, payload []byte) (map[string]any, error) {
	tempKey := make([]byte, 32)
	if _, err := rand.Read(tempKey); err != nil {
		return nil, err
	}
	tempSalt := make([]byte, 16)
	if _, err := rand.Read(tempSalt); err != nil {
		return nil, err
	}
	tempKeyEnc, err := fidoStoreAESEncrypt(fidoStoreHMACSHA256(master, tempSalt), tempKey, nil)
	if err != nil {
		return nil, err
	}
	inner, err := fidoStoreAESEncrypt(tempKey, payload, nil)
	if err != nil {
		return nil, err
	}
	data, outer := fidoStoreWrapOuter(inner)
	return map[string]any{
		"version":       json.Number("1"),
		"outer":         outer,
		"temp_key_salt": fidoStoreB64Encode(tempSalt),
		"temp_key_enc":  fidoStoreB64Encode(tempKeyEnc),
		"data":          fidoStoreB64Encode(data),
	}, nil
}

// ---- 凭据操作 ------------------------------------------------------------- //

// refreshFromDisk 在写操作前对齐磁盘，避免内存旧副本把已删除条目写回来。
func (s *fidoStore) refreshFromDisk() error {
	latest, err := fidoLoadStore(s.key)
	if err != nil {
		return err
	}
	if latest != nil {
		s.data = latest.data
	}
	return nil
}

func (s *fidoStore) addCredential(master []byte, meta map[string]any, secretPayload []byte) (map[string]any, error) {
	if err := s.refreshFromDisk(); err != nil {
		return nil, err
	}
	secret, err := s.packSecret(master, secretPayload)
	if err != nil {
		return nil, err
	}
	metaCopy := map[string]any{}
	for k, v := range meta {
		metaCopy[k] = v
	}
	entry := map[string]any{
		"uuid":         fidoStoreUUID(),
		"meta":         metaCopy,
		"secret":       secret,
		"created_at":   fidoStoreNow(),
		"last_used_at": "",
	}
	items := append(s.credentials(), entry)
	s.data["credentials"] = items
	if _, err := s.save(); err != nil {
		return nil, err
	}
	return entry, nil
}

func (s *fidoStore) getSecret(master []byte, entryUUID string) ([]byte, error) {
	entry := s.findByUUID(entryUUID)
	if entry == nil {
		return nil, fidoStoreErrorf("找不到凭据: %s", entryUUID)
	}
	record := fidoStoreMap(entry["secret"])
	if record == nil {
		record = map[string]any{}
	}
	plain, err := s.unwrapSecret(master, record)
	if err != nil {
		return nil, fidoStoreErrorf("凭据解密失败（PIN 与凭据库不匹配）: %s", err)
	}
	return plain, nil
}

func (s *fidoStore) findByUUID(entryUUID string) map[string]any {
	for _, raw := range s.credentials() {
		entry := fidoStoreMap(raw)
		if entry == nil {
			continue
		}
		if v, ok := entry["uuid"]; ok && fidoStoreString(v) == entryUUID {
			return entry
		}
	}
	return nil
}

func (s *fidoStore) findByCredentialID(credentialID string) map[string]any {
	want, err := fidoStoreB64URLDecode(credentialID)
	if err != nil {
		return nil
	}
	return s.findByCredentialIDBytes(want)
}

func (s *fidoStore) findByCredentialIDBytes(want []byte) map[string]any {
	for _, raw := range s.credentials() {
		entry := fidoStoreMap(raw)
		if entry == nil {
			continue
		}
		meta := fidoStoreMap(entry["meta"])
		if meta == nil {
			continue
		}
		current, err := fidoStoreB64URLDecode(fidoStoreString(meta["credential_id"]))
		if err != nil {
			continue
		}
		if subtle.ConstantTimeCompare(current, want) == 1 {
			return entry
		}
	}
	return nil
}

func (s *fidoStore) findForRP(rpID string, allowIDs [][]byte) []map[string]any {
	matches := []map[string]any{}
	for _, raw := range s.credentials() {
		entry := fidoStoreMap(raw)
		if entry == nil {
			continue
		}
		meta := fidoStoreMap(entry["meta"])
		rp := ""
		credIDText := ""
		if meta != nil {
			rp = fidoStoreString(meta["rp_id"])
			credIDText = fidoStoreString(meta["credential_id"])
		}
		if rp != rpID {
			continue
		}
		if len(allowIDs) > 0 {
			credID, err := fidoStoreB64URLDecode(credIDText)
			if err != nil {
				continue
			}
			ok := false
			for _, item := range allowIDs {
				if subtle.ConstantTimeCompare(credID, item) == 1 {
					ok = true
					break
				}
			}
			if !ok {
				continue
			}
		}
		matches = append(matches, entry)
	}
	return matches
}

func (s *fidoStore) bumpCounter(entryUUID string, value *int) (int, error) {
	if err := s.refreshFromDisk(); err != nil {
		return 0, err
	}
	entry := s.findByUUID(entryUUID)
	if entry == nil {
		return 0, nil
	}
	meta := fidoStoreMap(entry["meta"])
	if meta == nil {
		meta = map[string]any{}
		entry["meta"] = meta
	}
	counter := fidoStoreInt(meta["counter"], 0)
	if value == nil {
		counter++
	} else {
		counter = *value
	}
	counter = int(uint32(counter))
	meta["counter"] = json.Number(strconv.Itoa(counter))
	entry["last_used_at"] = fidoStoreNow()
	if _, err := s.save(); err != nil {
		return 0, err
	}
	return counter, nil
}

func (s *fidoStore) deleteCredential(entryUUID string) (bool, error) {
	if err := s.refreshFromDisk(); err != nil {
		return false, err
	}
	items := s.credentials()
	kept := make([]any, 0, len(items))
	removed := false
	for _, raw := range items {
		entry := fidoStoreMap(raw)
		if entry != nil {
			if v, ok := entry["uuid"]; ok && fidoStoreString(v) == entryUUID {
				removed = true
				continue
			}
		}
		kept = append(kept, raw)
	}
	if !removed {
		return false, nil
	}
	s.data["credentials"] = kept
	if _, err := s.save(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *fidoStore) deleteCredentialByID(credentialID string) (bool, error) {
	if err := s.refreshFromDisk(); err != nil {
		return false, err
	}
	want, err := fidoStoreB64URLDecode(credentialID)
	if err != nil {
		return false, nil
	}
	items := s.credentials()
	kept := make([]any, 0, len(items))
	removed := false
	for _, raw := range items {
		entry := fidoStoreMap(raw)
		matched := false
		if !removed && entry != nil {
			if meta := fidoStoreMap(entry["meta"]); meta != nil {
				if have, err := fidoStoreB64URLDecode(fidoStoreString(meta["credential_id"])); err == nil {
					matched = subtle.ConstantTimeCompare(have, want) == 1
				}
			}
		}
		if matched {
			removed = true
			continue
		}
		kept = append(kept, raw)
	}
	if !removed {
		return false, nil
	}
	s.data["credentials"] = kept
	if _, err := s.save(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *fidoStore) clearCredentials() error {
	if err := s.refreshFromDisk(); err != nil {
		return err
	}
	s.data["credentials"] = []any{}
	_, err := s.save()
	return err
}

func (s *fidoStore) rotateMaster(oldMaster, newMaster []byte) (int, error) {
	if len(oldMaster) == 0 || len(newMaster) == 0 {
		return 0, fidoStoreErrorf("缺少旧/新 PIN 派生的密钥")
	}
	changed := 0
	for _, raw := range s.credentials() {
		entry := fidoStoreMap(raw)
		if entry == nil {
			continue
		}
		record := fidoStoreMap(entry["secret"])
		if record == nil {
			record = map[string]any{}
		}
		plain, err := s.unwrapSecret(oldMaster, record)
		if err != nil {
			return changed, fidoStoreErrorf("有凭据无法用旧 PIN 解开，已中止改 PIN 后的重新封装: %s", err)
		}
		packed, err := s.packSecret(newMaster, plain)
		if err != nil {
			return changed, err
		}
		entry["secret"] = packed
		changed++
	}
	if err := s.rememberMaster(newMaster); err != nil {
		return changed, err
	}
	return changed, nil
}

// ---- 备份 / 还原 ---------------------------------------------------------- //

// exportForBackup 对应 FidoStore.export_for_backup：去掉仅本机可用的 DPAPI 外层。
func (s *fidoStore) exportForBackup() (map[string]any, []string, error) {
	exported := []any{}
	warnings := []string{}
	for _, raw := range s.credentials() {
		entry := fidoStoreMap(raw)
		if entry == nil {
			entry = map[string]any{}
		}
		record := fidoStoreMap(entry["secret"])
		if record == nil {
			record = map[string]any{}
		}
		dataBytes, err := fidoStoreB64Decode(fidoStoreString(record["data"]))
		if err != nil {
			return nil, nil, fidoStoreErrorf("FIDO2 凭据数据损坏: %s", err)
		}
		inner := dataBytes
		recordOuter := fidoStoreString(record["outer"])
		exportedOuter := fidoStoreOuterNone
		if recordOuter == fidoStoreOuterDPAPI {
			plain, unwrapErr := fidoStoreUnwrapOuter(dataBytes, recordOuter)
			if unwrapErr != nil {
				inner = dataBytes
				exportedOuter = recordOuter
				warnings = append(warnings, fmt.Sprintf("凭据 %s 的 DPAPI 外层无法解开，备份里保存的是原样密文（仅在当前系统可用）: %s", fidoStoreString(entry["uuid"]), unwrapErr))
			} else {
				inner = plain
				exportedOuter = fidoStoreOuterNone
			}
		}
		meta := fidoStoreMap(entry["meta"])
		if meta == nil {
			meta = map[string]any{}
		}
		var createdAt any = ""
		if v, ok := entry["created_at"]; ok {
			createdAt = v
		}
		var lastUsedAt any = ""
		if v, ok := entry["last_used_at"]; ok {
			lastUsedAt = v
		}
		exported = append(exported, map[string]any{
			"uuid":         entry["uuid"],
			"meta":         meta,
			"created_at":   createdAt,
			"last_used_at": lastUsedAt,
			"secret": map[string]any{
				"outer":         exportedOuter,
				"temp_key_salt": record["temp_key_salt"],
				"temp_key_enc":  record["temp_key_enc"],
				"inner":         fidoStoreB64Encode(inner),
			},
		})
	}
	payload := map[string]any{
		"version":     json.Number(strconv.Itoa(fidoStoreVersion)),
		"key":         s.key,
		"card":        s.card(),
		"kdf":         s.data["kdf"],
		"exported_at": fidoStoreNow(),
		"credentials": exported,
	}
	return payload, warnings, nil
}

func fidoStoreValidateBackup(payload map[string]any) error {
	if payload == nil {
		return fidoStoreErrorf("备份里的 FIDO 数据格式不正确")
	}
	if kdf, ok := payload["kdf"]; ok && kdf != nil {
		if _, ok := kdf.(map[string]any); !ok {
			return fidoStoreErrorf("备份里的 FIDO 数据格式不正确")
		}
	}
	if card, ok := payload["card"]; ok && card != nil {
		if _, ok := card.(map[string]any); !ok {
			return fidoStoreErrorf("备份里的 FIDO 数据格式不正确")
		}
	}
	rawCredentials, exists := payload["credentials"]
	if !exists || rawCredentials == nil {
		return nil
	}
	credentials, ok := rawCredentials.([]any)
	if !ok {
		return fidoStoreErrorf("备份里的 FIDO 数据格式不正确")
	}
	for _, rawItem := range credentials {
		item, ok := rawItem.(map[string]any)
		if !ok {
			return fidoStoreErrorf("备份里的 FIDO 数据格式不正确")
		}
		if metaVal, exists := item["meta"]; exists && metaVal != nil {
			if _, ok := metaVal.(map[string]any); !ok {
				return fidoStoreErrorf("备份里的 FIDO 数据格式不正确")
			}
		}
		secretVal, exists := item["secret"]
		if !exists || secretVal == nil {
			return fidoStoreErrorf("备份里的 FIDO 数据格式不正确")
		}
		secret, ok := secretVal.(map[string]any)
		if !ok {
			return fidoStoreErrorf("备份里的 FIDO 数据格式不正确")
		}
		innerText, ok := secret["inner"].(string)
		if !ok || strings.TrimSpace(innerText) == "" {
			return fidoStoreErrorf("备份里的 FIDO 数据格式不正确")
		}
		if _, err := fidoStoreB64Decode(innerText); err != nil {
			return fidoStoreErrorf("备份里的 FIDO 数据格式不正确: %s", err)
		}
	}
	return nil
}

// fidoStoreDecodeBackup 解析并校验 .tsb 内 fido/<key>.json 的文本内容。
func fidoStoreDecodeBackup(raw []byte) (map[string]any, error) {
	decoded, err := fidoStoreJSONDecode(raw)
	if err != nil {
		return nil, fidoStoreErrorf("FIDO2 凭据文件无法解析: %s", err)
	}
	payload, ok := decoded.(map[string]any)
	if !ok {
		return nil, fidoStoreErrorf("备份里的 FIDO 数据格式不正确")
	}
	if err := fidoStoreValidateBackup(payload); err != nil {
		return nil, err
	}
	return payload, nil
}

// importFromBackup 对应 FidoStore.import_from_backup，返回 (新增, 跳过, 警告, 错误)。
func (s *fidoStore) importFromBackup(payload map[string]any) (int, int, []string, error) {
	warnings := []string{}
	if err := fidoStoreValidateBackup(payload); err != nil {
		return 0, 0, warnings, err
	}
	if sourceKDF := fidoStoreMap(payload["kdf"]); sourceKDF != nil {
		saltRaw := sourceKDF["salt"]
		if fidoStoreTruthy(saltRaw) {
			currentKDF := fidoStoreMap(s.data["kdf"])
			var currentSalt any
			if currentKDF != nil {
				currentSalt = currentKDF["salt"]
			}
			sameSalt := fidoStoreString(saltRaw) == fidoStoreString(currentSalt)
			if !sameSalt && fidoStoreTruthy(s.data["guard"]) {
				s.data["guard"] = nil
				warnings = append(warnings, "备份里的密钥派生盐与本机不同，已丢弃旧的解锁副本（下一次输入卡片 PIN 会自动重建）")
			}
			iterations := fidoStoreKDFIterations
			if fidoStoreTruthy(sourceKDF["iterations"]) {
				iterations = fidoStoreInt(sourceKDF["iterations"], fidoStoreKDFIterations)
			}
			if iterations <= 0 {
				iterations = fidoStoreKDFIterations
			}
			s.data["kdf"] = map[string]any{
				"algo":       "pbkdf2-sha256",
				"iterations": json.Number(strconv.Itoa(iterations)),
				"salt":       saltRaw,
			}
		}
	}
	if card := fidoStoreMap(payload["card"]); card != nil {
		storeCard := s.card()
		for _, field := range []string{"guid", "serial", "name"} {
			if fidoStoreTruthy(card[field]) && !fidoStoreTruthy(storeCard[field]) {
				storeCard[field] = card[field]
			}
		}
	}
	added, skipped := 0, 0
	items := s.credentials()
	rawCredentials := fidoStoreSlice(payload["credentials"])
	for _, rawItem := range rawCredentials {
		item := fidoStoreMap(rawItem)
		meta := fidoStoreMap(item["meta"])
		if meta == nil {
			meta = map[string]any{}
		}
		credID := fidoStoreString(meta["credential_id"])
		if credID == "" {
			skipped++
			continue
		}
		if s.findByCredentialID(credID) != nil {
			skipped++
			continue
		}
		secret := fidoStoreMap(item["secret"])
		inner, err := fidoStoreB64Decode(fidoStoreString(secret["inner"]))
		if err != nil {
			return added, skipped, warnings, fidoStoreErrorf("备份里的 FIDO 数据格式不正确: %s", err)
		}
		dataBytes, outer := fidoStoreWrapOuter(inner)
		uuid := fidoStoreString(item["uuid"])
		if uuid == "" {
			uuid = fidoStoreUUID()
		}
		createdAt := fidoStoreString(item["created_at"])
		if createdAt == "" {
			createdAt = fidoStoreNow()
		}
		entry := map[string]any{
			"uuid": uuid,
			"meta": meta,
			"secret": map[string]any{
				"version":       json.Number("1"),
				"outer":         outer,
				"temp_key_salt": secret["temp_key_salt"],
				"temp_key_enc":  secret["temp_key_enc"],
				"data":          fidoStoreB64Encode(dataBytes),
			},
			"created_at":   createdAt,
			"last_used_at": fidoStoreString(item["last_used_at"]),
		}
		items = append(items, entry)
		s.data["credentials"] = items
		added++
	}
	if added > 0 {
		if _, err := s.save(); err != nil {
			return added, skipped, warnings, err
		}
	}
	if len(rawCredentials) > 0 && added == 0 {
		warnings = append(warnings, "备份里的 FIDO 凭据都已存在，未重复导入")
	}
	return added, skipped, warnings, nil
}

// ---- 展示用 --------------------------------------------------------------- //

type fidoCardSummary struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	GUID      string `json:"guid"`
	Serial    string `json:"serial"`
	Enabled   bool   `json:"enabled"`
	Count     int    `json:"count"`
	UpdatedAt string `json:"updated_at"`
}

func (s *fidoStore) summary() fidoCardSummary {
	card := s.card()
	updated := ""
	if v, ok := s.data["updated_at"]; ok {
		updated = fidoStoreString(v)
	}
	return fidoCardSummary{
		Key:       s.key,
		Name:      s.displayName(),
		GUID:      fidoStoreString(card["guid"]),
		Serial:    fidoStoreString(card["serial"]),
		Enabled:   s.enabled(),
		Count:     len(s.credentials()),
		UpdatedAt: updated,
	}
}

// fidoListCards 等价于 Python Service.status 中的 [store.summary() for store in list_all()]。
func fidoListCards() []fidoCardSummary {
	stores := fidoListStores()
	cards := make([]fidoCardSummary, 0, len(stores))
	for _, store := range stores {
		cards = append(cards, store.summary())
	}
	return cards
}

type fidoCredentialRow struct {
	CardKey         string `json:"card_key"`
	Card            string `json:"card"`
	CardGUID        string `json:"card_guid,omitempty"`
	CardSerial      string `json:"card_serial,omitempty"`
	UUID            string `json:"uuid"`
	RPID            string `json:"rp_id"`
	RPName          string `json:"rp_name"`
	UserName        string `json:"user_name"`
	UserDisplayName string `json:"user_display_name"`
	CredentialID    string `json:"credential_id"`
	Counter         int    `json:"counter"`
	Algorithm       int    `json:"algorithm"`
	CreatedAt       string `json:"created_at"`
	LastUsedAt      string `json:"last_used_at"`
}

// fidoListCredentials 对应 FidoService.list_credentials（字段与排序一致，不含私钥）。
func fidoListCredentials() []fidoCredentialRow {
	rows := []fidoCredentialRow{}
	for _, store := range fidoListStores() {
		cardName := store.displayName()
		card := store.card()
		cardGUID := fidoStoreString(card["guid"])
		cardSerial := fidoStoreString(card["serial"])
		for _, raw := range store.credentials() {
			entry := fidoStoreMap(raw)
			if entry == nil {
				continue
			}
			meta := fidoStoreMap(entry["meta"])
			row := fidoCredentialRow{
				CardKey:    store.key,
				Card:       cardName,
				CardGUID:   cardGUID,
				CardSerial: cardSerial,
				UUID:       fidoStoreString(entry["uuid"]),
				CreatedAt:  fidoStoreString(entry["created_at"]),
				LastUsedAt: fidoStoreString(entry["last_used_at"]),
			}
			if meta != nil {
				row.RPID = fidoStoreString(meta["rp_id"])
				row.RPName = fidoStoreString(meta["rp_name"])
				row.UserName = fidoStoreString(meta["user_name"])
				row.UserDisplayName = fidoStoreString(meta["user_display_name"])
				row.CredentialID = fidoStoreString(meta["credential_id"])
				row.Counter = fidoStoreInt(meta["counter"], 0)
				row.Algorithm = fidoStoreInt(meta["algorithm"], 0)
			}
			rows = append(rows, row)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Card != rows[j].Card {
			return rows[i].Card < rows[j].Card
		}
		return rows[i].RPID < rows[j].RPID
	})
	return rows
}

// ---- 包级便捷操作（对应 FidoService 的凭据管理） -------------------------- //

// fidoDeleteCredential 按 uuid 删除指定卡上的凭据。
func fidoDeleteCredential(cardKey, entryUUID string) (bool, error) {
	store, err := fidoLoadStore(cardKey)
	if err != nil {
		return false, err
	}
	if store == nil {
		return false, nil
	}
	return store.deleteCredential(entryUUID)
}

// fidoDeleteCredentialByID 按 base64url credential_id 删除指定卡上的凭据。
func fidoDeleteCredentialByID(cardKey, credentialID string) (bool, error) {
	store, err := fidoLoadStore(cardKey)
	if err != nil {
		return false, err
	}
	if store == nil {
		return false, nil
	}
	return store.deleteCredentialByID(credentialID)
}

// fidoFindCardKey 按卡片名称、序列号（扫描得到的 card_uuid）或 GUID 找到已有凭据库。
// 扫描页和 FIDO 服务使用不同的标识来源，因此按优先级逐项匹配，避免写死某一种字段。
func fidoFindCardKey(name, serial, guid string) string {
	normName := strings.ToLower(strings.TrimSpace(name))
	normSerial := strings.ToLower(strings.TrimSpace(serial))
	normGUID := strings.ToLower(strings.Trim(strings.TrimSpace(guid), "{}"))
	if normName == "" && normSerial == "" && normGUID == "" {
		return ""
	}
	bestKey, bestScore := "", 0
	for _, store := range fidoListStores() {
		card := store.card()
		score := 0
		storeGUID := strings.ToLower(strings.Trim(strings.TrimSpace(fidoStoreString(card["guid"])), "{}"))
		storeSerial := strings.ToLower(strings.TrimSpace(fidoStoreString(card["serial"])))
		if normGUID != "" && storeGUID != "" && normGUID == storeGUID {
			score = 4
		}
		if normSerial != "" && storeSerial != "" && normSerial == storeSerial && score < 3 {
			score = 3
		}
		if score == 0 && normName != "" {
			if storeName := strings.ToLower(strings.TrimSpace(fidoStoreString(card["name"]))); storeName == normName {
				score = 2
			} else if display := strings.ToLower(strings.TrimSpace(store.displayName())); display == normName {
				score = 2
			}
		}
		if score > bestScore {
			bestKey, bestScore = store.key, score
		}
	}
	return bestKey
}

// fidoClearCredentials 清空整张卡的凭据，返回清空前的条数。
func fidoClearCredentials(cardKey string) (int, error) {
	store, err := fidoLoadStore(cardKey)
	if err != nil {
		return 0, err
	}
	if store == nil {
		return 0, nil
	}
	count := len(store.credentials())
	if count == 0 {
		return 0, nil
	}
	if err := store.clearCredentials(); err != nil {
		return 0, err
	}
	return count, nil
}

// fidoSetCardEnabled 打开/关闭某张卡的 FIDO 凭据库。
func fidoSetCardEnabled(cardKey string, enabled bool) error {
	store, err := fidoLoadStore(cardKey)
	if err != nil {
		return err
	}
	if store == nil {
		return fidoStoreErrorf("找不到凭据库: %s", cardKey)
	}
	return store.setEnabled(enabled)
}

// --------------------------------------------------------------------------- //
// FidoBackup.py：.tsb 内 fido/<key>.json 的收集/还原
// --------------------------------------------------------------------------- //

type fidoStoreBackupSection struct {
	Key        string         `json:"key"`
	File       string         `json:"file"`
	Count      int            `json:"count"`
	Card       map[string]any `json:"card"`
	ExportedAt string         `json:"exported_at"`
	Size       int            `json:"size"`
}

// fidoStoreBackupFind 对应 FidoBackup._store_of_card：按 guid（忽略大小写）或读卡器名
// 找同一张卡，多条命中时取凭据最多的那条。
func fidoStoreBackupFind(stores []*fidoStore, guid, name string) *fidoStore {
	candidates := []*fidoStore{}
	for _, store := range stores {
		if store == nil {
			continue
		}
		card := store.card()
		if guid != "" && strings.EqualFold(fidoStoreString(card["guid"]), guid) {
			candidates = append(candidates, store)
			continue
		}
		if name != "" && fidoStoreString(card["name"]) == name {
			candidates = append(candidates, store)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return len(candidates[i].credentials()) > len(candidates[j].credentials())
	})
	return candidates[0]
}

// fidoStoreBackupCollect 对应 FidoBackup.collect（纯函数：stores 由调用方传入）。
// 返回 section、包内文件（arcname -> 内容）、日志；section 为 nil 表示没有凭据。
func fidoStoreBackupCollect(stores []*fidoStore, guid, name string) (*fidoStoreBackupSection, map[string][]byte, []string, error) {
	log := []string{}
	store := fidoStoreBackupFind(stores, guid, name)
	if store == nil || len(store.credentials()) == 0 {
		log = append(log, "该卡片没有 FIDO2 凭据（跳过）")
		return nil, map[string][]byte{}, log, nil
	}
	payload, warnings, err := store.exportForBackup()
	if err != nil {
		return nil, nil, log, err
	}
	content, err := fidoStoreJSONEncode(payload)
	if err != nil {
		return nil, nil, log, err
	}
	arcname := fmt.Sprintf("%s/%s.json", fidoStoreBackupDir, store.key)
	section := &fidoStoreBackupSection{
		Key:        store.key,
		File:       arcname,
		Count:      len(store.credentials()),
		Card:       store.card(),
		ExportedAt: fidoStoreString(payload["exported_at"]),
		Size:       len(content),
	}
	log = append(log, fmt.Sprintf("已备份 FIDO2 凭据 %d 条（%s）", len(store.credentials()), store.displayName()))
	log = append(log, warnings...)
	return section, map[string][]byte{arcname: content}, log, nil
}

// fidoStoreBackupCollectAll 读取本机全部凭据库并执行 collect。
func fidoStoreBackupCollectAll(guid, name string) (*fidoStoreBackupSection, map[string][]byte, []string, error) {
	return fidoStoreBackupCollect(fidoListStores(), guid, name)
}

// fidoStoreBackupRestore 对应 FidoBackup.restore 的数据部分：校验 payload、按 guid
// 或备份内卡片身份 resolve 目标库并合并凭据，日志追加到 log。
func fidoStoreBackupRestore(payload map[string]any, guid string, log *[]string) (int, int, error) {
	appendLog := func(lines ...string) {
		if log != nil {
			*log = append(*log, lines...)
		}
	}
	if err := fidoStoreValidateBackup(payload); err != nil {
		appendLog("FIDO2 凭据还原失败: " + err.Error())
		return 0, 0, err
	}
	card := fidoStoreMap(payload["card"])
	cardGUID, cardSerial, cardName := "", "", ""
	if card != nil {
		cardGUID = fidoStoreString(card["guid"])
		cardSerial = fidoStoreString(card["serial"])
		cardName = fidoStoreString(card["name"])
	}
	targetGUID := guid
	if targetGUID == "" {
		targetGUID = cardGUID
	}
	store, err := fidoResolveStore(targetGUID, cardSerial, cardName, true)
	if err != nil {
		appendLog("FIDO2 凭据还原失败: " + err.Error())
		return 0, 0, err
	}
	added, skipped, warnings, err := store.importFromBackup(payload)
	if err != nil {
		appendLog("FIDO2 凭据还原失败: " + err.Error())
		return 0, 0, err
	}
	appendLog(fmt.Sprintf("已还原 FIDO2 凭据: 新增 %d 条，跳过 %d 条", added, skipped))
	appendLog(warnings...)
	if added > 0 {
		appendLog("提示：FIDO2 凭据仍由卡片 PIN 保护，第一次使用时需要用卡片 PIN 解锁；若 PIN 已修改，改用新 PIN 即可")
		appendLog("首次认证时 Windows 会要求输入卡片 PIN（还原后本机解锁材料需要重建一次）")
	}
	return added, skipped, nil
}
