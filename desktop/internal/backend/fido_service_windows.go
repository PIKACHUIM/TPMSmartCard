package backend

// FIDO2 服务运行时：卡片枚举、会话、CTAP2 管道服务、凭据管理与设置操作。
//
// 对应 Python Module/FidoService.py + Module/FidoIpc.py：
//   - 凭据数据直接复用 fido_store_windows.go；
//   - CTAP2 协议复用 fido_ctap_windows.go / fido_clientpin_windows.go；
//   - start/stop/status/selfcheck/install_driver 复用 fido_runtime_windows.go；
//   - 命名管道服务（\\.\pipe\TPMFIDO）用 Go 原生实现，不依赖 Python。

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	fidoIPCCmdGetInfo        = 0x0300
	fidoIPCCmdMakeCredential = 0x0301
	fidoIPCCmdGetAssertion   = 0x0302
	fidoIPCCmdCancel         = 0x0303
	fidoIPCCmdLogin          = 0x0304
	fidoIPCCmdClientPIN      = 0x0305

	fidoIPCMagic        = 0x504B3131
	fidoIPCHeaderSize   = 12
	fidoIPCMaxPayload   = 4 * 1024 * 1024
	fidoPipeBuffer      = 64 * 1024
	fidoCardCacheTTL    = 4 * time.Second
	fidoDefaultPINRetry = 8
)

type fidoCardIdentity struct {
	Name    string
	UUID    string
	Reader  int
	Key     string
	GUID    string
	Serial  string
	Enabled bool
	Bound   bool
	Count   int
}

type fidoSession struct {
	store   *fidoStore
	master  []byte
	card    fidoCardIdentity
	expires time.Time
}

type fidoService struct {
	mu      sync.Mutex
	logMu   sync.Mutex
	runtime *fidoRuntime
	labels  Values

	server    *fidoPipeServer
	session   *fidoSession
	startedAt string
	lastError string

	pin             *fidoPinProtocol
	cardsCache      []fidoCardIdentity
	cardsCacheStamp time.Time
	pinCard         string
	uvCard          string
	uvUntil         time.Time
	pinStdinState   int // 0 未知 / 1 可用 / -1 不可用

	// 测试注入：卡片枚举（默认真实 OpenSC + 设备属性读取）与管道调用。
	cardScanFn func() []fidoCardIdentity
	callPipeFn func(cmd int, payload map[string]any, name string, timeout time.Duration) (map[string]any, error)
}

func newFidoService(root string) *fidoService {
	return &fidoService{
		runtime: newFidoRuntime(root),
		pin:     newFidoPinProtocol(),
	}
}

func (s *fidoService) setLabels(labels Values) {
	s.mu.Lock()
	s.labels = labels
	s.mu.Unlock()
}

func (s *fidoService) log(text string) {
	line := "[" + s.runtime.now().Format("2006-01-02 15:04:05") + "] " + text
	s.logMu.Lock()
	defer s.logMu.Unlock()
	dir := s.runtime.logDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return
	}
	handle, err := os.OpenFile(filepath.Join(dir, fidoServiceLog), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return
	}
	defer handle.Close()
	_, _ = handle.WriteString(line + "\n")
}

// --------------------------------------------------------------------------- //
// 设置
// --------------------------------------------------------------------------- //

func (s *fidoService) settings() fidoStoreSettings {
	return fidoReadSettings()
}

func (s *fidoService) updateSettings(patch map[string]any) (fidoStoreSettings, error) {
	return fidoUpdateSettings(patch)
}

func (s *fidoService) pinMode() string {
	return fidoStorePinMode(s.settings())
}

func (s *fidoService) sessionTimeout() time.Duration {
	seconds := s.settings().SessionTimeout
	if seconds == 0 {
		seconds = 900
	}
	if seconds < 60 {
		seconds = 60
	}
	return time.Duration(seconds) * time.Second
}

// --------------------------------------------------------------------------- //
// 卡片枚举
// --------------------------------------------------------------------------- //

func (s *fidoService) scanCardsLocked() []fidoCardIdentity {
	if s.cardScanFn != nil {
		return s.cardScanFn()
	}
	items := []fidoCardIdentity{}
	tool := filepath.Join(s.runtime.root, "OpenSC", "opensc-tool.exe")
	if info, err := os.Stat(tool); err != nil || info.IsDir() {
		return items
	}
	_, output, err := s.runtime.run(15*time.Second, tool, "", "", "--list-readers")
	if err != nil {
		s.log("枚举读卡器失败: " + err.Error())
		return items
	}
	engine := tsbNewEngine(s.runtime.root)
	for _, line := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		parts := strings.Fields(line)
		if len(parts) < 3 || !fidoAllDigits(parts[0]) {
			continue
		}
		name := strings.Join(parts[2:], " ")
		if !strings.Contains(name, "Microsoft Virtual Smart Card") {
			continue
		}
		reader, _ := strconv.Atoi(parts[0])
		nameParts := strings.Fields(name)
		cardID := nameParts[len(nameParts)-1]
		guid := ""
		if fidoAllDigits(cardID) {
			guid = engine.cardStoreGUID(cardID)
		}
		serial := ""
		if guid == "" {
			serial = s.readSerialLocked(reader)
		}
		store, err := fidoResolveStore(guid, serial, name, false)
		if err != nil {
			s.log(fmt.Sprintf("读取凭据库失败(%s): %s", name, err))
			store = nil
		}
		key := fidoStoreCardKey(guid, serial, name)
		enabled := true
		bound := false
		count := 0
		if store != nil {
			key = store.key
			enabled = store.enabled()
			bound = store.bound()
			count = len(store.credentials())
		}
		uuid := serial
		if uuid == "" {
			uuid = name
		}
		items = append(items, fidoCardIdentity{
			Name: name, UUID: uuid, Reader: reader, Key: key, GUID: guid, Serial: serial,
			Enabled: enabled, Bound: bound, Count: count,
		})
	}
	return items
}

func fidoAllDigits(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (s *fidoService) readSerialLocked(reader int) string {
	tool := filepath.Join(s.runtime.root, "OpenSC", "opensc-tool.exe")
	_, output, err := s.runtime.run(10*time.Second, tool, "", "", "--reader", strconv.Itoa(reader), "--serial")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		if m := serialLine.FindStringSubmatch(line); m != nil {
			serial := strings.ToLower(strings.Join(strings.Fields(m[1]), ""))
			if len(serial) > 32 {
				serial = serial[:32]
			}
			return serial
		}
	}
	return ""
}

func (s *fidoService) cardsLocked(includeDisabled, useCache bool) []fidoCardIdentity {
	now := s.runtime.now()
	var items []fidoCardIdentity
	if useCache && len(s.cardsCache) > 0 && now.Sub(s.cardsCacheStamp) < fidoCardCacheTTL {
		items = s.cardsCache
	} else {
		items = s.scanCardsLocked()
		s.cardsCache = items
		s.cardsCacheStamp = now
	}
	result := make([]fidoCardIdentity, 0, len(items))
	for _, item := range items {
		if !item.Enabled && !includeDisabled {
			continue
		}
		result = append(result, item)
	}
	return result
}

func (s *fidoService) cards(includeDisabled, useCache bool) []fidoCardIdentity {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cardsLocked(includeDisabled, useCache)
}

func (s *fidoService) cardIdentityLocked(name string, useCache bool) (fidoCardIdentity, bool) {
	for _, item := range s.cardsLocked(true, useCache) {
		if item.Name == name {
			return item, true
		}
	}
	return fidoCardIdentity{}, false
}

func (s *fidoService) storeOfLocked(card fidoCardIdentity, create bool) *fidoStore {
	store, err := fidoResolveStore(card.GUID, card.Serial, card.Name, create)
	if err != nil {
		s.log(fmt.Sprintf("读取凭据库失败(%s): %s", card.Name, err))
		return nil
	}
	return store
}

func (s *fidoService) storeForCardLocked(name string) *fidoStore {
	info, ok := s.cardIdentityLocked(name, true)
	if !ok {
		return nil
	}
	return s.storeOfLocked(info, true)
}

func (s *fidoService) activeCardLocked(prefer string) (fidoCardIdentity, bool) {
	items := s.cardsLocked(false, true)
	if len(items) == 0 {
		return fidoCardIdentity{}, false
	}
	name := prefer
	if name == "" {
		name = s.pinCard
	}
	if name == "" {
		name = s.settings().ActiveCard
	}
	for _, item := range items {
		if item.Name == name {
			return item, true
		}
	}
	return items[0], true
}

// --------------------------------------------------------------------------- //
// 卡片 PIN 校验
// --------------------------------------------------------------------------- //

func fidoTruncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func fidoPinVerdict(code int, text, pin string) string {
	lowered := strings.ToLower(text)
	if strings.Contains(lowered, "locked") || strings.Contains(lowered, "blocked") {
		return "locked"
	}
	if strings.Contains(lowered, "verification failed") || strings.Contains(lowered, "not satisfied") ||
		strings.Contains(lowered, "incorrect") || strings.Contains(lowered, "wrong pin") {
		return "wrong"
	}
	if strings.Contains(lowered, "please enter pin") || strings.Contains(lowered, "pin:") {
		return "retry"
	}
	if code == 0 {
		if strings.Contains(lowered, "verified") || strings.Contains(lowered, "succeed") {
			return "ok"
		}
		// 0 退出但没有成功标记时不敢当作通过，避免任意 PIN 被接受。
		return "error"
	}
	return "error"
}

func (s *fidoService) verifyPinLocked(reader int, pin string) (string, string) {
	tool := filepath.Join(s.runtime.root, "OpenSC", "pkcs15-tool.exe")
	if info, err := os.Stat(tool); err != nil || info.IsDir() {
		return "error", "缺少 OpenSC 工具: " + tool
	}
	base := []string{"--verify-pin", "--reader", strconv.Itoa(reader)}
	if s.pinStdinState != -1 {
		code, text, err := s.runtime.run(4*time.Second, tool, "", pin+"\n", base...)
		if err != nil {
			s.pinStdinState = -1
			s.log("PIN 校验（stdin）失败: " + err.Error())
		} else {
			state := fidoPinVerdict(code, text, pin)
			if state != "retry" {
				s.pinStdinState = 1
				s.log("PIN 校验（stdin）: " + state)
				return state, fidoTruncateRunes(strings.TrimSpace(text), 400)
			}
			s.pinStdinState = -1
			s.log("PIN 校验：该 OpenSC 构建不读 stdin，改用 --pin 参数")
		}
	}
	args := append(append([]string{}, base...), "--pin", pin)
	code, text, err := s.runtime.run(20*time.Second, tool, "", "", args...)
	if err != nil {
		return "error", err.Error()
	}
	state := fidoPinVerdict(code, text, pin)
	s.log("PIN 校验（命令行）: " + state)
	return state, fidoTruncateRunes(strings.TrimSpace(text), 400)
}

// --------------------------------------------------------------------------- //
// 会话与登录
// --------------------------------------------------------------------------- //

func (s *fidoService) sessionLocked() *fidoSession {
	session := s.session
	if session == nil {
		return nil
	}
	if !s.runtime.now().After(session.expires) {
		return session
	}
	if s.pin != nil {
		s.pin.dropToken()
	}
	s.session = nil
	return nil
}

func (s *fidoService) touchSessionLocked() {
	if s.session != nil {
		s.session.expires = s.runtime.now().Add(s.sessionTimeout())
	}
}

func (s *fidoService) bindSessionLocked(card fidoCardIdentity, store *fidoStore, master []byte) {
	s.session = &fidoSession{
		store:   store,
		master:  append([]byte(nil), master...),
		card:    card,
		expires: s.runtime.now().Add(s.sessionTimeout()),
	}
	if _, err := s.updateSettings(map[string]any{"active_card": card.Name}); err != nil {
		// Python 忽略 active_card 写入失败。
	}
}

func (s *fidoService) logoutLocked() {
	if s.session != nil {
		s.log("会话已结束: " + s.session.card.Name)
	}
	s.session = nil
	if s.pin != nil {
		s.pin.dropToken()
	}
}

func (s *fidoService) logout() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logoutLocked()
}

func (s *fidoService) invalidateLocked(logout bool) {
	s.cardsCache = nil
	s.cardsCacheStamp = time.Time{}
	s.pinCard = ""
	s.uvCard = ""
	s.uvUntil = time.Time{}
	if logout {
		s.session = nil
		if s.pin != nil {
			s.pin.dropToken()
		}
	}
}

func (s *fidoService) invalidate(logout bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invalidateLocked(logout)
}

func (s *fidoService) invalidateCards() {
	s.mu.Lock()
	s.cardsCache = nil
	s.cardsCacheStamp = time.Time{}
	s.mu.Unlock()
}

func (s *fidoService) loginLocked(cardUUID, pin string) int {
	items := []fidoCardIdentity{}
	for _, item := range s.cardsLocked(false, false) {
		if cardUUID == item.UUID || cardUUID == item.Name {
			items = append(items, item)
		}
	}
	if len(items) == 0 {
		s.log("登录失败：找不到卡片 " + cardUUID)
		return 0xA2
	}
	card := items[0]
	state, text := s.verifyPinLocked(card.Reader, pin)
	if state == "locked" {
		s.log("PIN 已锁定: " + card.Name)
		return 0xA1
	}
	if state != "ok" {
		s.log(fmt.Sprintf("PIN 校验未通过（%s）: %s", state, fidoTruncateRunes(text, 200)))
		return 0xA0
	}
	store := s.storeOfLocked(card, true)
	if store == nil {
		s.log("登录失败：找不到凭据库（" + card.Name + "）")
		return 0xA0
	}
	master, err := store.unlock(pin)
	if err != nil || len(master) == 0 {
		s.log("PIN 正确但凭据库解不开：凭据是用另一个 PIN 封装的")
		return 0xA0
	}
	if err := store.setPinVerifier(pin); err != nil {
		s.log("登录失败：记录 PIN 校验材料出错: " + err.Error())
		return 0x7F
	}
	if err := store.rememberMaster(master); err != nil {
		s.log("登录失败：保存本机解锁副本出错: " + err.Error())
		return 0x7F
	}
	s.resetPinRetriesLocked(store)
	s.bindSessionLocked(card, store, master)
	s.pinCard = card.Name
	s.uvCard = card.Name
	s.uvUntil = s.runtime.now().Add(s.sessionTimeout())
	s.log(fmt.Sprintf("PIN 认证成功: %s（凭据 %d 条）", card.Name, len(store.credentials())))
	return 0
}

func (s *fidoService) login(cardUUID, pin string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loginLocked(cardUUID, pin)
}

// --------------------------------------------------------------------------- //
// clientPIN 回调
// --------------------------------------------------------------------------- //

func (s *fidoService) ctapPinVerifierLocked() *fidoCTAPPinVerifier {
	return &fidoCTAPPinVerifier{
		Retries: func() fidoCTAPPinVerifyState { return s.pinVerifyActionLocked("retries", nil) },
		SetPIN:  func(pin string) fidoCTAPPinVerifyState { return s.pinVerifyActionLocked("set_pin", pin) },
		Token:   func(digest []byte) fidoCTAPPinVerifyState { return s.pinVerifyActionLocked("token", digest) },
	}
}

func (s *fidoService) pinVerifyActionLocked(action string, payload any) fidoCTAPPinVerifyState {
	if s.pinMode() != fidoCTAPPINModeClient {
		return fidoCTAPPinVerifyState{Status: "not_set", Message: "当前不是 clientPIN 模式"}
	}
	card, ok := s.activeCardLocked(s.pinCard)
	if !ok {
		return fidoCTAPPinVerifyState{Status: "not_set", Message: "没有可用的 TPM 虚拟卡"}
	}
	s.pinCard = card.Name
	store := s.storeOfLocked(card, true)
	if store == nil {
		return fidoCTAPPinVerifyState{Status: "not_set", Message: "找不到卡片对应的凭据库"}
	}
	switch action {
	case "retries":
		retries := store.pinRetries()
		if retries <= 0 {
			return fidoCTAPPinVerifyState{Status: "locked", Message: "PIN 已锁定"}
		}
		if !store.hasPinVerifier() {
			return fidoCTAPPinVerifyState{Status: "not_set"}
		}
		return fidoCTAPPinVerifyState{Status: "ok", Retries: retries}
	case "set_pin":
		pin, _ := payload.(string)
		return s.clientpinSetPINLocked(card, store, pin)
	case "token":
		digest, _ := payload.([]byte)
		return s.clientpinTokenLocked(card, store, digest)
	}
	return fidoCTAPPinVerifyState{Status: "not_set"}
}

func (s *fidoService) decrementPinRetriesLocked(store *fidoStore) int {
	retries := store.pinRetries() - 1
	if retries < 0 {
		retries = 0
	}
	if err := store.setPinRetries(retries); err != nil {
		s.log("保存 PIN 重试计数失败: " + err.Error())
	}
	return retries
}

func (s *fidoService) resetPinRetriesLocked(store *fidoStore) {
	if err := store.setPinRetries(fidoDefaultPINRetry); err != nil {
		s.log("复位 PIN 重试计数失败: " + err.Error())
	}
}

func (s *fidoService) clientpinSetPINLocked(card fidoCardIdentity, store *fidoStore, pin string) fidoCTAPPinVerifyState {
	if store.hasPinVerifier() {
		return fidoCTAPPinVerifyState{Status: "not_allowed", Message: "PIN 已设置；修改卡片 PIN 请在主程序进行"}
	}
	if store.pinRetries() <= 0 {
		return fidoCTAPPinVerifyState{Status: "locked", Message: "PIN 尝试次数已用尽，请先在主程序验证卡片 PIN 或修改一次 PIN"}
	}
	if pin == "" {
		return fidoCTAPPinVerifyState{Status: "wrong", Message: "PIN 不能为空"}
	}
	state, text := s.verifyPinLocked(card.Reader, pin)
	if state == "locked" {
		_ = store.setPinRetries(0)
		s.log("clientPIN：卡片 PIN 已锁定")
		return fidoCTAPPinVerifyState{Status: "locked", Message: "PIN 已锁定，请先用 PUK 解锁"}
	}
	if state == "error" {
		s.log("clientPIN：卡片 PIN 校验工具失败：" + fidoTruncateRunes(text, 200))
		return fidoCTAPPinVerifyState{Status: "error", Message: fidoTruncateRunes(text, 120)}
	}
	if state != "ok" {
		retries := s.decrementPinRetriesLocked(store)
		s.log(fmt.Sprintf("clientPIN：卡片 PIN 校验未通过（%s）：%s", state, fidoTruncateRunes(text, 200)))
		if retries <= 0 {
			return fidoCTAPPinVerifyState{Status: "locked", Message: fidoTruncateRunes(text, 120)}
		}
		return fidoCTAPPinVerifyState{Status: "wrong", Message: fidoTruncateRunes(text, 120)}
	}
	master, err := store.unlock(pin)
	if err != nil || len(master) == 0 {
		s.log("clientPIN：PIN 正确但凭据库解不开（PIN 与库不匹配）")
		return fidoCTAPPinVerifyState{Status: "wrong", Message: "PIN 与凭据库不匹配"}
	}
	if err := store.setPinVerifier(pin); err != nil {
		s.log("clientPIN：保存 PIN 校验材料失败: " + err.Error())
		return fidoCTAPPinVerifyState{Status: "error", Message: "保存 PIN 校验材料失败"}
	}
	_ = store.rememberMaster(master)
	s.bindSessionLocked(card, store, master)
	s.pinCard = card.Name
	s.resetPinRetriesLocked(store)
	s.log("clientPIN：卡片校验通过，已记录 PIN 校验材料（" + card.Name + "）")
	return fidoCTAPPinVerifyState{Status: "ok", Retries: fidoDefaultPINRetry}
}

func (s *fidoService) clientpinTokenLocked(card fidoCardIdentity, store *fidoStore, digest []byte) fidoCTAPPinVerifyState {
	if !store.hasPinVerifier() {
		s.log("clientPIN：本机还没有 PIN 校验材料，需要平台重新设置 PIN")
		return fidoCTAPPinVerifyState{Status: "not_set"}
	}
	if store.pinRetries() <= 0 {
		if s.pin != nil {
			s.pin.dropToken()
		}
		return fidoCTAPPinVerifyState{Status: "locked", Message: "PIN 已锁定"}
	}
	if !store.checkPinVerifier(digest) {
		if store.pinVerifierLegacy() {
			// 旧版自定义 PIN 框写入的 verifier 虽使用相同 sha256-16 格式，但若与
			// 当前平台 PIN 对不上，不能继续消耗重试直到锁卡：直接失效并让平台
			// 走 setPIN 重新建立（setPIN 仍由 OpenSC 校验卡片 PIN）。
			_ = store.clearPinVerifier()
			if s.pin != nil {
				s.pin.dropToken()
			}
			s.log("clientPIN：旧版 PIN 校验材料不匹配，已失效并等待平台重新设置 PIN")
			return fidoCTAPPinVerifyState{Status: "not_set", Message: "旧版 PIN 校验材料已失效"}
		}
		retries := s.decrementPinRetriesLocked(store)
		if s.pin != nil {
			s.pin.dropToken()
		}
		s.log(fmt.Sprintf("clientPIN：PIN 哈希不匹配（本机记录剩余 %d 次）", retries))
		if retries <= 0 {
			return fidoCTAPPinVerifyState{Status: "locked", Message: "PIN 连续错误"}
		}
		return fidoCTAPPinVerifyState{Status: "wrong", Message: "PIN 不正确", Retries: retries}
	}
	master := store.recoverMaster()
	if len(master) == 0 {
		_ = store.clearPinVerifier()
		s.log("clientPIN：缺少本机解锁副本，已要求重新设置 PIN")
		return fidoCTAPPinVerifyState{Status: "not_set", Message: "凭据库缺少本机解锁副本"}
	}
	session := s.sessionLocked()
	if session == nil || session.card.Name != card.Name {
		s.bindSessionLocked(card, store, master)
	} else {
		session.store = store
		session.master = master
		s.touchSessionLocked()
	}
	s.pinCard = card.Name
	if store.pinVerifierLegacy() {
		if err := store.upgradePinVerifier(); err != nil {
			s.log("升级 PIN 校验材料版本失败: " + err.Error())
		}
	}
	s.resetPinRetriesLocked(store)
	return fidoCTAPPinVerifyState{Status: "ok", Retries: fidoDefaultPINRetry}
}

// --------------------------------------------------------------------------- //
// CTAP2 请求分发
// --------------------------------------------------------------------------- //

func (s *fidoService) requestHintsLocked(command byte, cbor []byte) (string, [][]byte) {
	if len(cbor) == 0 {
		return "", nil
	}
	decoded, err := fidoCBORDecode(cbor)
	if err != nil {
		return "", nil
	}
	params, ok := fidoMapAny(decoded)
	if !ok {
		return "", nil
	}
	rpID := ""
	var listed []any
	if command == fidoCTAPCommandMakeCredential {
		if rawRP, exists := fidoMapGet(params, 2); exists {
			if rp, ok := fidoMapAny(rawRP); ok {
				if idValue, ok := fidoMapGet(rp, "id"); ok && fidoCTAPTruthy(idValue) {
					rpID = fidoCTAPAsString(idValue)
				}
			}
		}
		if raw, exists := fidoMapGet(params, 5); exists {
			listed = fidoCTAPAsList(raw)
		}
	} else {
		if raw, exists := fidoMapGet(params, 1); exists && fidoCTAPTruthy(raw) {
			rpID = fidoCTAPAsString(raw)
		}
		if raw, exists := fidoMapGet(params, 3); exists {
			listed = fidoCTAPAsList(raw)
		}
	}
	credIDs := [][]byte{}
	for _, item := range listed {
		entry, ok := fidoMapAny(item)
		if !ok {
			continue
		}
		idValue, exists := fidoMapGet(entry, "id")
		if !exists || !fidoCTAPTruthy(idValue) {
			continue
		}
		if id, ok := fidoCTAPAsBytes(idValue); ok {
			credIDs = append(credIDs, id)
		}
	}
	return rpID, credIDs
}

func (s *fidoService) cardForRequestLocked(command byte, cbor []byte) (fidoCardIdentity, bool, bool) {
	items := s.cardsLocked(false, true)
	if len(items) == 0 {
		return fidoCardIdentity{}, false, false
	}
	session := s.sessionLocked()
	rpID, credIDs := s.requestHintsLocked(command, cbor)
	matches := []fidoCardIdentity{}
	for _, card := range items {
		store := s.storeOfLocked(card, false)
		if store == nil {
			continue
		}
		hit := false
		for _, credID := range credIDs {
			if store.findByCredentialIDBytes(credID) != nil {
				hit = true
				break
			}
		}
		if !hit && rpID != "" {
			hit = len(store.findForRP(rpID, nil)) > 0
		}
		if hit {
			matches = append(matches, card)
		}
	}
	if session != nil {
		name := session.card.Name
		alive := false
		for _, card := range items {
			if card.Name == name {
				alive = true
				break
			}
		}
		allowed := len(matches) == 0
		if !allowed {
			for _, card := range matches {
				if card.Name == name {
					allowed = true
					break
				}
			}
		}
		if alive && allowed {
			return session.card, false, true
		}
	}
	var card fidoCardIdentity
	if len(matches) == 1 {
		card = matches[0]
	} else {
		var ok bool
		card, ok = s.activeCardLocked("")
		if !ok {
			return fidoCardIdentity{}, false, false
		}
	}
	store := s.storeOfLocked(card, false)
	// 缺少完整本机 PIN 材料（新卡、空库或还原/换机后缺 guard / pin_verifier）时
	// 不能直接拿旧会话处理：clientpin 模式返回 PIN_REQUIRED 交给 Windows 安全
	// 对话框（平台据此走 getRetries / setPIN / getPinToken）。
	needBind := store == nil || !store.bound() || !store.hasPinVerifier()
	return card, needBind, true
}

func (s *fidoService) dialogCardsLocked() []map[string]any {
	items := s.cardsLocked(false, true)
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		result = append(result, map[string]any{"card_uuid": item.UUID, "card_name": item.Name})
	}
	return result
}

func (s *fidoService) askUserLocked(reason string) map[string]any {
	if reason != "" {
		s.log("要求用户选卡并输入 PIN：" + reason)
	}
	return map[string]any{
		"rv": fidoCTAPStatusPINRequired,
		"data": map[string]any{
			"platform_pin": false,
			"cards":        s.dialogCardsLocked(),
		},
	}
}

func (s *fidoService) handleCTAPLocked(ipcCmd int, body map[string]any) map[string]any {
	cborText := fidoBodyString(body, "cbor_req")
	cbor, err := base64.StdEncoding.DecodeString(cborText)
	if err != nil {
		s.log("解析 CBOR 请求失败: " + err.Error())
		return map[string]any{"rv": fidoCTAPStatusOther}
	}
	var command byte
	switch ipcCmd {
	case fidoIPCCmdMakeCredential:
		command = fidoCTAPCommandMakeCredential
	case fidoIPCCmdGetAssertion:
		command = fidoCTAPCommandGetAssertion
	case fidoIPCCmdClientPIN:
		command = fidoCTAPCommandClientPIN
	default:
		command = fidoCTAPCommandGetAssertion
	}
	mode := s.pinMode()
	clientPIN := mode == fidoCTAPPINModeClient
	if command == fidoCTAPCommandClientPIN {
		return s.runCTAPLocked(command, cbor, clientPIN, mode, false)
	}
	card, needPIN, hasCard := s.cardForRequestLocked(command, cbor)
	if hasCard {
		s.pinCard = card.Name
	}
	if needPIN {
		if clientPIN {
			if s.pin != nil {
				s.pin.dropToken()
			}
			// clientPIN 模式下 PIN 只能由 Windows 安全中心对话框收集；
			// 返回 platform_pin=true 让 fido-go 直接把 0x36 交给平台，
			// 绝不再弹 fido-go 自带对话框（否则会出现两个 PIN 输入框）。
			return map[string]any{
				"rv":   fidoCTAPStatusPINRequired,
				"data": map[string]any{"platform_pin": true},
			}
		}
		if s.sessionLocked() == nil {
			reason := "没有可用卡片"
			if hasCard {
				reason = card.Name
			}
			return s.askUserLocked(reason)
		}
	}
	// 会话属于另一张卡时，不能拿旧会话的密钥处理当前请求：交回平台重新
	// 走 clientPIN（或弹选卡），避免跨卡使用错误凭据库。
	if session := s.sessionLocked(); session != nil && hasCard && session.card.Name != card.Name {
		if clientPIN {
			if s.pin != nil {
				s.pin.dropToken()
			}
			if s.pinCard == "" {
				s.pinCard = card.Name
			}
			return map[string]any{
				"rv":   fidoCTAPStatusPINRequired,
				"data": map[string]any{"platform_pin": true},
			}
		}
	}
	// 任何情况下都要求 MC/GA 携带并校验 pinUvAuthParam，不因最近登录过而跳过。
	return s.runCTAPLocked(command, cbor, clientPIN, mode, false)
}

func (s *fidoService) runCTAPLocked(command byte, cbor []byte, clientPIN bool, mode string, uvOK bool) map[string]any {
	session := s.sessionLocked()
	ctapSession := &fidoCTAPSession{PinMode: mode, UVOK: uvOK}
	if session != nil {
		ctapSession.Backend = &fidoStoreCTAPBackend{store: session.store}
		ctapSession.MasterKey = session.master
	}
	if clientPIN {
		if s.pin == nil {
			s.pin = newFidoPinProtocol()
		}
		ctapSession.Pin = s.pin
		ctapSession.PinVerifier = s.ctapPinVerifierLocked()
	}
	result, err := fidoCTAPHandle(command, cbor, ctapSession)
	if err == nil {
		s.touchSessionLocked()
		return map[string]any{
			"rv": 0,
			"data": map[string]any{
				"cbor_resp": base64.StdEncoding.EncodeToString(result),
			},
		}
	}
	if fidoCTAPIsPinRequired(err) {
		if clientPIN {
			return map[string]any{
				"rv":   fidoCTAPStatusPINRequired,
				"data": map[string]any{"platform_pin": true},
			}
		}
		return s.askUserLocked("")
	}
	if code, ok := fidoCTAPStatusCode(err); ok {
		s.log(fmt.Sprintf("CTAP 命令 0x%02X 失败（0x%02X）: %s", command, code, err))
		if code == fidoCTAPStatusPINRequired && clientPIN {
			return map[string]any{"rv": code, "data": map[string]any{"platform_pin": true}}
		}
		return map[string]any{"rv": code}
	}
	s.log(fmt.Sprintf("CTAP 命令 0x%02X 失败: %s", command, err))
	return map[string]any{"rv": fidoCTAPStatusOther}
}

func fidoBodyString(body map[string]any, key string) string {
	if body == nil {
		return ""
	}
	value, ok := body[key]
	if !ok || value == nil {
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	default:
		return fmt.Sprint(v)
	}
}

func (s *fidoService) dispatchIPC(cmd int, payload []byte) (response map[string]any) {
	defer func() {
		if recovered := recover(); recovered != nil {
			s.log(fmt.Sprintf("处理 IPC 命令 0x%04X 异常: %v", cmd, recovered))
			response = map[string]any{"rv": fidoCTAPStatusOther}
		}
	}()
	body := map[string]any{}
	if len(payload) > 0 {
		dec := json.NewDecoder(bytes.NewReader(payload))
		dec.UseNumber()
		var value any
		if err := dec.Decode(&value); err == nil {
			if m, ok := value.(map[string]any); ok {
				body = m
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch cmd {
	case fidoIPCCmdGetInfo:
		info, err := fidoCTAPGetInfo(s.pinMode())
		if err != nil {
			return map[string]any{"rv": fidoCTAPStatusOther}
		}
		return map[string]any{
			"rv":   0,
			"data": map[string]any{"cbor_info": base64.StdEncoding.EncodeToString(info)},
		}
	case fidoIPCCmdCancel:
		return map[string]any{"rv": 0}
	case fidoIPCCmdLogin:
		rv := s.loginLocked(fidoBodyString(body, "card_uuid"), fidoBodyString(body, "pin"))
		return map[string]any{"rv": rv}
	case fidoIPCCmdMakeCredential, fidoIPCCmdGetAssertion, fidoIPCCmdClientPIN:
		return s.handleCTAPLocked(cmd, body)
	default:
		s.log(fmt.Sprintf("未知 IPC 命令 0x%04X", cmd))
		return map[string]any{"rv": fidoCTAPStatusInvalidCommand}
	}
}

// --------------------------------------------------------------------------- //
// 真实存储适配器（fidoCTAPBackend）
// --------------------------------------------------------------------------- //

type fidoStoreCTAPBackend struct {
	store *fidoStore
}

func (b *fidoStoreCTAPBackend) FindByCredentialID(credentialID []byte) (bool, error) {
	if b == nil || b.store == nil {
		return false, nil
	}
	return b.store.findByCredentialIDBytes(credentialID) != nil, nil
}

func (b *fidoStoreCTAPBackend) AddCredential(masterKey []byte, meta fidoCTAPCredentialMeta, secret []byte) error {
	if b == nil || b.store == nil {
		return fidoStoreErrorf("凭据库不可用")
	}
	transports := make([]any, 0, len(meta.Transports))
	for _, transport := range meta.Transports {
		transports = append(transports, transport)
	}
	metaMap := map[string]any{
		"rp_id":             meta.RPID,
		"rp_name":           meta.RPName,
		"user_id":           fidoStoreB64URLEncode(meta.UserID),
		"user_name":         meta.UserName,
		"user_display_name": meta.UserDisplayName,
		"credential_id":     fidoStoreB64URLEncode(meta.CredentialID),
		"algorithm":         meta.Algorithm,
		"counter":           meta.Counter,
		"discoverable":      meta.Discoverable,
		"transports":        transports,
		"backup_eligible":   meta.BackupEligible,
		"backup_state":      meta.BackupState,
	}
	_, err := b.store.addCredential(masterKey, metaMap, secret)
	return err
}

func (b *fidoStoreCTAPBackend) FindForRP(rpID string, allowIDs [][]byte) ([]fidoCTAPCredential, error) {
	if b == nil || b.store == nil {
		return nil, nil
	}
	entries := b.store.findForRP(rpID, allowIDs)
	result := make([]fidoCTAPCredential, 0, len(entries))
	for _, entry := range entries {
		meta := fidoStoreMap(entry["meta"])
		if meta == nil {
			meta = map[string]any{}
		}
		credentialID, _ := fidoStoreB64URLDecode(fidoStoreString(meta["credential_id"]))
		userID, _ := fidoStoreB64URLDecode(fidoStoreString(meta["user_id"]))
		transports := []string{}
		for _, raw := range fidoStoreSlice(meta["transports"]) {
			if text, ok := raw.(string); ok {
				transports = append(transports, text)
			}
		}
		result = append(result, fidoCTAPCredential{
			UUID: fidoStoreString(entry["uuid"]),
			Meta: fidoCTAPCredentialMeta{
				RPID:            fidoStoreString(meta["rp_id"]),
				RPName:          fidoStoreString(meta["rp_name"]),
				UserID:          userID,
				UserName:        fidoStoreString(meta["user_name"]),
				UserDisplayName: fidoStoreString(meta["user_display_name"]),
				CredentialID:    credentialID,
				Algorithm:       fidoStoreInt(meta["algorithm"], 0),
				Counter:         uint32(fidoStoreInt(meta["counter"], 0)),
				Discoverable:    fidoStoreBool(meta["discoverable"], false),
				Transports:      transports,
				BackupEligible:  fidoStoreBool(meta["backup_eligible"], false),
				BackupState:     fidoStoreBool(meta["backup_state"], false),
			},
		})
	}
	return result, nil
}

func (b *fidoStoreCTAPBackend) GetSecret(masterKey []byte, uuid string) ([]byte, error) {
	if b == nil || b.store == nil {
		return nil, fidoStoreErrorf("凭据库不可用")
	}
	return b.store.getSecret(masterKey, uuid)
}

func (b *fidoStoreCTAPBackend) BumpCounter(uuid string) (uint32, error) {
	if b == nil || b.store == nil {
		return 0, fidoStoreErrorf("凭据库不可用")
	}
	counter, err := b.store.bumpCounter(uuid, nil)
	return uint32(counter), err
}

// --------------------------------------------------------------------------- //
// 启停 / 状态 / 自检
// --------------------------------------------------------------------------- //

func (s *fidoService) migrateStartSettingsLocked(supported bool, note string) error {
	settings := s.settings()
	oldSettings := settings.SettingsVersion < 2
	if s.pinMode() == fidoCTAPPINModeClient {
		if !supported {
			s.log(fmt.Sprintf("设备端程序不支持 clientPIN（%s），本次自动退回内置 PIN 弹窗", note))
			if _, err := s.updateSettings(map[string]any{"pin_mode": fidoCTAPPINModeBuiltin}); err != nil {
				return err
			}
		} else {
			s.log("设备端程序支持 clientPIN：" + note)
		}
	} else if supported && oldSettings {
		if _, err := s.updateSettings(map[string]any{"pin_mode": fidoCTAPPINModeClient}); err != nil {
			return err
		}
		s.log("设置迁移（1.7.0）：PIN 改由 Windows 安全对话框收集")
	}
	if oldSettings {
		if _, err := s.updateSettings(map[string]any{"settings_version": 2}); err != nil {
			return err
		}
	}
	return nil
}

func (s *fidoService) pinStrings() map[string]string {
	get := func(key, fallback string) string {
		if s.labels != nil {
			if value := s.labels[key]; value != "" {
				return value
			}
		}
		return fallback
	}
	return map[string]string{
		"title":  get("msg_fido_pin_title", "TPM 智能卡 - FIDO2 认证"),
		"card":   get("msg_fido_pin_card", "选择智能卡(&C):"),
		"pin":    get("msg_fido_pin_label", "PIN 码(&P):"),
		"ok":     get("msg_fido_pin_ok", "确定"),
		"cancel": get("msg_fido_pin_cancel", "取消"),
		"wrong":  get("msg_fido_pin_wrong", "PIN 不正确，请重试"),
	}
}

func (s *fidoService) start(autoInstallDriver bool) (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ok, text := s.runtime.runtimeReady()
	if !ok {
		s.lastError = text
		return false, text
	}
	state, stateText, _ := s.runtime.driverState()
	if state != "ok" {
		if autoInstallDriver {
			ok, lines := s.runtime.installDriver()
			if len(lines) > 0 {
				s.log("自动安装驱动: " + lines[len(lines)-1])
			}
			if !ok {
				if len(lines) > 4 {
					lines = lines[len(lines)-4:]
				}
				text := strings.Join(lines, "\n")
				s.lastError = text
				return false, text
			}
		} else {
			text := "USB/IP 虚拟总线驱动未就绪：" + stateText
			s.lastError = text
			return false, text
		}
	}
	if s.server == nil {
		s.server = newFidoPipeServer(s.dispatchIPC, fidoPipeName, s.log)
	}
	if !s.server.isRunning() {
		if !s.server.start() {
			s.lastError = s.server.errorText()
			if s.lastError == "" {
				s.lastError = "管道服务启动失败"
			}
			return false, s.lastError
		}
	}
	supported, note := s.runtime.runtimeFeatures()
	if err := s.migrateStartSettingsLocked(supported, note); err != nil {
		s.lastError = err.Error()
		return false, s.lastError
	}
	s.runtime.clearOldLog()
	ok, text = s.runtime.startService(s.pinStrings(), false, s.runtime.startWait)
	if !ok {
		s.lastError = text
		return false, text
	}
	s.invalidateLocked(true)
	s.pinStdinState = 0
	if _, err := s.updateSettings(map[string]any{"enabled": true}); err != nil {
		s.lastError = err.Error()
		return false, s.lastError
	}
	s.startedAt = s.runtime.now().Format("2006-01-02 15:04:05")
	s.log("FIDO2 服务已启动: " + text)
	return true, text
}

func (s *fidoService) stop() (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logoutLocked()
	ok, text := s.runtime.stopService()
	if s.server != nil && s.server.isRunning() {
		s.server.stop()
	}
	s.log("FIDO2 服务已停止: " + text)
	return ok, text
}

func (s *fidoService) restart() (bool, string) {
	s.stop()
	return s.start(false)
}

func (s *fidoService) running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runningLocked()
}

func (s *fidoService) runningLocked() bool {
	return s.server != nil && s.server.isRunning() && s.runtime.serviceRunning()
}

func (s *fidoService) installDriver() (bool, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log("开始安装虚拟总线驱动（需要管理员权限）")
	ok, lines := s.runtime.installDriver()
	result := "成功"
	if !ok {
		result = "失败"
	}
	s.log("驱动安装结果: " + result)
	start := len(lines) - 6
	if start < 0 {
		start = 0
	}
	for _, line := range lines[start:] {
		s.log("  " + line)
	}
	return ok, lines
}

func (s *fidoService) uninstallDriver() (bool, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ok, lines := s.runtime.uninstallDriver()
	result := "成功"
	if !ok {
		result = "失败"
	}
	s.log("驱动卸载结果: " + result)
	return ok, lines
}

type fidoServiceStatus struct {
	Runtime         bool
	RuntimeText     string
	Driver          string
	DriverText      string
	PID             int
	Process         bool
	Port            bool
	Device          bool
	Admin           bool
	Log             string
	RuntimeDir      string
	ClientPINReady  bool
	ClientPINText   string
	Service         bool
	Session         bool
	SessionCard     string
	StartedAt       string
	Settings        map[string]any
	Cards           []fidoCardSummary
	CredentialCount int
	Error           string
}

func (s *fidoService) statusLocked() fidoServiceStatus {
	rt := s.runtime.status()
	clientPinReady, clientPinText := s.runtime.runtimeFeatures()
	session := s.sessionLocked()
	cards := fidoListCards()
	credentialCount := 0
	for _, card := range cards {
		credentialCount += card.Count
	}
	status := fidoServiceStatus{
		Runtime:         rt.Runtime,
		RuntimeText:     rt.RuntimeText,
		Driver:          rt.Driver,
		DriverText:      rt.DriverText,
		PID:             rt.PID,
		Process:         rt.Process,
		Port:            rt.Port,
		Device:          rt.Device,
		Admin:           rt.Admin,
		Log:             rt.Log,
		RuntimeDir:      rt.RuntimeDir,
		ClientPINReady:  clientPinReady,
		ClientPINText:   clientPinText,
		Service:         s.server != nil && s.server.isRunning(),
		StartedAt:       s.startedAt,
		Settings:        fidoStoreReadSettingsMap(),
		Cards:           cards,
		CredentialCount: credentialCount,
		Error:           s.lastError,
	}
	if session != nil {
		status.Session = true
		status.SessionCard = session.card.Name
	}
	return status
}

func (s *fidoService) status() fidoServiceStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked()
}

func (s *fidoService) selfcheck() (bool, []string) {
	info := s.status()
	lines := []string{}
	if info.Runtime {
		lines = append(lines, "[OK] 运行文件："+info.RuntimeText)
	} else {
		lines = append(lines, "[失败] "+info.RuntimeText)
	}
	if info.Driver == "ok" {
		lines = append(lines, "[OK] 虚拟总线驱动："+info.DriverText)
	} else {
		lines = append(lines, "[失败] 虚拟总线驱动："+info.DriverText)
	}
	if info.Process {
		lines = append(lines, fmt.Sprintf("[OK] 设备端进程：PID %d", info.PID))
	} else {
		lines = append(lines, "[失败] 设备端进程：未运行")
	}
	if info.Device {
		lines = append(lines, "[OK] 虚拟设备挂载：已挂载")
	} else {
		lines = append(lines, "[失败] 虚拟设备挂载：未挂载")
	}
	if info.Service {
		lines = append(lines, "[OK] 命名管道服务：运行中")
	} else {
		lines = append(lines, "[失败] 命名管道服务：未启动")
	}
	if info.Driver != "ok" {
		report := s.runtime.signatureReport()
		lines = append(lines, "签名诊断：测试签名="+report.TestSigning)
		for _, file := range report.Files {
			lines = append(lines, "  "+file.Name+"："+file.State)
		}
	}
	callPipe := fidoCallPipe
	if s.callPipeFn != nil {
		callPipe = s.callPipeFn
	}
	response, err := callPipe(fidoIPCCmdGetInfo, map[string]any{}, fidoPipeName, 3*time.Second)
	if err != nil {
		lines = append(lines, "[失败] GetInfo 往返失败："+err.Error())
	} else if rv, ok := fidoAnyInt(response["rv"]); ok && rv != 0 {
		lines = append(lines, fmt.Sprintf("[失败] GetInfo 返回错误码 %d", rv))
	} else if data, ok := response["data"].(map[string]any); ok {
		rawText, _ := data["cbor_info"].(string)
		raw, decodeErr := base64.StdEncoding.DecodeString(rawText)
		if decodeErr != nil {
			lines = append(lines, "[失败] GetInfo 往返失败："+decodeErr.Error())
		} else {
			decoded, decodeErr := fidoCBORDecode(raw)
			if decodeErr != nil {
				lines = append(lines, "[失败] GetInfo 往返失败："+decodeErr.Error())
			} else if parsed, ok := fidoMapAny(decoded); ok {
				versions := []string{}
				if rawVersions, exists := fidoMapGet(parsed, 1); exists {
					for _, item := range fidoCTAPAsList(rawVersions) {
						versions = append(versions, fidoCTAPAsString(item))
					}
				}
				algorithms := []any{}
				if rawAlgorithms, exists := fidoMapGet(parsed, 0x0A); exists {
					for _, item := range fidoCTAPAsList(rawAlgorithms) {
						if m, ok := fidoMapAny(item); ok {
							if alg, exists := fidoMapGet(m, "alg"); exists {
								if v, ok := fidoAsInt(alg); ok {
									algorithms = append(algorithms, v)
								} else {
									algorithms = append(algorithms, alg)
								}
							}
						}
					}
				}
				rk, uv := any(nil), any(nil)
				if rawOptions, exists := fidoMapGet(parsed, 4); exists {
					if options, ok := fidoMapAny(rawOptions); ok {
						if v, exists := fidoMapGet(options, "rk"); exists {
							rk = v
						}
						if v, exists := fidoMapGet(options, "uv"); exists {
							uv = v
						}
					}
				}
				lines = append(lines, fmt.Sprintf("[OK] GetInfo：版本=%s，算法=%v，rk=%v，uv=%v",
					strings.Join(versions, "/"), algorithms, rk, uv))
			}
		}
	} else {
		lines = append(lines, "[失败] GetInfo 往返失败：响应格式不正确")
	}
	cardTexts := []string{}
	for _, card := range info.Cards {
		cardTexts = append(cardTexts, fmt.Sprintf("%s:%d", card.Name, card.Count))
	}
	summary := strings.Join(cardTexts, "；")
	if summary == "" {
		summary = "无卡片记录"
	}
	lines = append(lines, fmt.Sprintf("凭据：%d 条（%s）", info.CredentialCount, summary))
	ok := true
	for _, line := range lines {
		if strings.HasPrefix(line, "[失败]") {
			ok = false
			break
		}
	}
	return ok, lines
}

// --------------------------------------------------------------------------- //
// 凭据管理
// --------------------------------------------------------------------------- //

func (s *fidoService) deleteCredential(cardKey, identifier string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ok bool
	var err error
	if session := s.sessionLocked(); session != nil && session.store != nil && session.store.key == cardKey {
		if session.store.findByUUID(identifier) != nil {
			ok, err = session.store.deleteCredential(identifier)
		} else {
			ok, err = session.store.deleteCredentialByID(identifier)
		}
	} else {
		ok, err = fidoDeleteCredential(cardKey, identifier)
		if err == nil && !ok {
			ok, err = fidoDeleteCredentialByID(cardKey, identifier)
		}
	}
	if err != nil {
		return false, err
	}
	if ok {
		s.cardsCache = nil
		s.cardsCacheStamp = time.Time{}
		name := cardKey
		if store, loadErr := fidoLoadStore(cardKey); loadErr == nil && store != nil {
			name = store.displayName()
		}
		s.log(fmt.Sprintf("已删除凭据: %s（%s）", identifier, name))
	}
	return ok, nil
}

func (s *fidoService) clearCredentials(cardKey string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	var err error
	if session := s.sessionLocked(); session != nil && session.store != nil && session.store.key == cardKey {
		count = len(session.store.credentials())
		if count > 0 {
			err = session.store.clearCredentials()
		}
	} else {
		count, err = fidoClearCredentials(cardKey)
	}
	if err != nil {
		return 0, err
	}
	if count > 0 {
		s.cardsCache = nil
		s.cardsCacheStamp = time.Time{}
		name := cardKey
		if store, loadErr := fidoLoadStore(cardKey); loadErr == nil && store != nil {
			name = store.displayName()
		}
		s.log(fmt.Sprintf("已清空卡片凭据: %s（%d 条）", name, count))
	}
	return count, nil
}

func (s *fidoService) rewrapAfterPinChange(cardName, oldPIN, newPIN string) (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	store := s.storeForCardLocked(cardName)
	if store == nil {
		return false, "找不到卡片的凭据库"
	}
	if len(store.credentials()) == 0 {
		// 即使还没有凭据，也把卡片 PIN 同步为 FIDO PIN 校验材料：这样在平台
		// 不发送 setPIN 的机器上，用户改一次卡片 PIN 即可建立 verifier。
		master, err := store.masterKey(newPIN)
		if err != nil {
			return false, "PIN 已修改，但初始化 FIDO2 校验材料失败：" + err.Error()
		}
		if err := store.rememberMaster(master); err != nil {
			return false, "PIN 已修改，但保存 FIDO2 解锁副本失败：" + err.Error()
		}
		if err := store.setPinVerifier(newPIN); err != nil {
			return false, "PIN 已修改，但保存 FIDO2 PIN 校验材料失败：" + err.Error()
		}
		s.resetPinRetriesLocked(store)
		return true, "该卡没有 FIDO2 凭据，无需处理"
	}
	oldMaster, err := store.masterKey(oldPIN)
	if err != nil {
		return false, fmt.Sprintf("PIN 已修改，但 FIDO2 凭据重新封装失败：%s\n（这些凭据仍用旧 PIN 封装，请保留旧 PIN 或重新注册）", err)
	}
	newMaster, err := store.masterKey(newPIN)
	if err != nil {
		return false, fmt.Sprintf("PIN 已修改，但 FIDO2 凭据重新封装失败：%s\n（这些凭据仍用旧 PIN 封装，请保留旧 PIN 或重新注册）", err)
	}
	count, err := store.rotateMaster(oldMaster, newMaster)
	if err != nil {
		return false, fmt.Sprintf("PIN 已修改，但 FIDO2 凭据重新封装失败：%s\n（这些凭据仍用旧 PIN 封装，请保留旧 PIN 或重新注册）", err)
	}
	if err := store.setPinVerifier(newPIN); err != nil {
		return false, fmt.Sprintf("PIN 已修改，但 FIDO2 凭据重新封装失败：%s\n（这些凭据仍用旧 PIN 封装，请保留旧 PIN 或重新注册）", err)
	}
	s.log(fmt.Sprintf("改 PIN 后重新封装 %d 条 FIDO2 凭据（%s）", count, cardName))
	return true, fmt.Sprintf("已把 %d 条 FIDO2 凭据重新封装到新 PIN", count)
}

func (s *fidoService) rewrapAfterUnblock(cardName, newPIN string) (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	store := s.storeForCardLocked(cardName)
	if store == nil {
		return false, "找不到卡片的凭据库"
	}
	if len(store.credentials()) == 0 {
		master, err := store.masterKey(newPIN)
		if err != nil {
			return false, "FIDO2 校验材料初始化失败：" + err.Error()
		}
		if err := store.rememberMaster(master); err != nil {
			return false, "FIDO2 解锁副本保存失败：" + err.Error()
		}
		if err := store.setPinVerifier(newPIN); err != nil {
			return false, "FIDO2 PIN 校验材料保存失败：" + err.Error()
		}
		s.resetPinRetriesLocked(store)
		return true, "该卡没有 FIDO2 凭据，无需处理"
	}
	oldMaster := store.recoverMaster()
	if len(oldMaster) == 0 {
		return false, "拿不到旧 PIN 派生的密钥（guard 缺失或不在本机），已有 FIDO2 凭据将无法使用，请重新注册 passkey"
	}
	newMaster, err := store.masterKey(newPIN)
	if err != nil {
		return false, "FIDO2 凭据重新封装失败：" + err.Error()
	}
	count, err := store.rotateMaster(oldMaster, newMaster)
	if err != nil {
		return false, "FIDO2 凭据重新封装失败：" + err.Error()
	}
	if err := store.setPinVerifier(newPIN); err != nil {
		return false, "FIDO2 凭据重新封装失败：" + err.Error()
	}
	s.log(fmt.Sprintf("解锁后重新封装 %d 条 FIDO2 凭据（%s）", count, cardName))
	return true, fmt.Sprintf("已把 %d 条 FIDO2 凭据重新封装到新 PIN", count)
}

// --------------------------------------------------------------------------- //
// settings.fido（对应 Module/DesktopSettings.py settings_action）
// --------------------------------------------------------------------------- //

func fidoBoolText(value bool) string {
	if value {
		return "True"
	}
	return "False"
}

func (s *fidoService) settingsAction(p Values, labels Values) Result {
	action, value := p["action"], p["value"]
	on := value == "1"
	ok, text := true, ""
	switch action {
	case "start":
		ok, text = s.start(false)
	case "stop":
		ok, text = s.stop()
	case "install":
		var lines []string
		ok, lines = s.installDriver()
		text = strings.Join(lines, "\n")
		if ok && !s.running() {
			ok, text = s.start(false)
		}
	case "check":
		var lines []string
		ok, lines = s.selfcheck()
		text = strings.Join(lines, "\n")
	case "auto", "enabled":
		if _, err := s.updateSettings(map[string]any{"enabled": on}); err != nil {
			ok, text = false, err.Error()
		} else if on != s.running() {
			if on {
				ok, text = s.start(false)
			} else {
				ok, text = s.stop()
			}
		}
	}
	options := []string{}
	for _, card := range s.cards(true, true) {
		options = append(options, card.Name)
	}
	if (action == "mode" || action == "pin_mode") && (value == fidoCTAPPINModeClient || value == fidoCTAPPINModeBuiltin) {
		if _, err := s.updateSettings(map[string]any{"pin_mode": value}); err != nil {
			ok, text = false, err.Error()
		} else if s.running() {
			ok, text = s.restart()
		}
	}
	if action == "card" || action == "active_card" {
		valid := value == ""
		if !valid {
			for _, option := range options {
				if option == value {
					valid = true
					break
				}
			}
		}
		if valid {
			if _, err := s.updateSettings(map[string]any{"active_card": value}); err != nil {
				ok, text = false, err.Error()
			} else if s.running() {
				ok, text = s.restart()
			}
		}
	}
	info := s.status()
	settings := s.settings()
	mode := settings.PinMode
	if mode == "" {
		mode = "clientpin"
	}
	checkText := labels["msg_set_startup_off"]
	if info.Device && info.Service {
		checkText = "OK"
	}
	summary := strings.Join([]string{
		info.DriverText,
		labels["msg_fido_runtime"] + info.ClientPINText,
		labels["msg_fido_check"] + ": " + checkText,
	}, "\n")
	ready := info.Device && info.Service
	state := Values{
		"running":      fidoBoolText(info.Service && info.Process),
		"auto":         fidoBoolText(settings.Enabled),
		"autostart":    fidoBoolText(settings.Autostart),
		"mode":         mode,
		"card":         settings.ActiveCard,
		"driver":       info.Driver,
		"driver_text":  info.DriverText,
		"runtime_ok":   fidoBoolText(info.ClientPINReady),
		"runtime_text": info.ClientPINText,
		"service":      fidoBoolText(info.Service),
		"process":      fidoBoolText(info.Process),
		"device":       fidoBoolText(info.Device),
		"ready":        fidoBoolText(ready),
		"log":          info.Log,
		"error":        info.Error,
		"summary":      summary,
	}
	items := []Item{}
	for _, row := range fidoListCredentials() {
		items = append(items, fidoPasskey(row))
	}
	result := Result{State: state, Options: options, Items: items, Message: text}
	if !ok {
		result.Error = labels["fail"]
	}
	return result
}

// --------------------------------------------------------------------------- //
// 命名管道服务（\\.\pipe\TPMFIDO，协议与 Module/FidoIpc.py 一致）
// --------------------------------------------------------------------------- //

type fidoPipeServer struct {
	name    string
	handler func(int, []byte) map[string]any
	logger  func(string)

	handlerMu    sync.Mutex
	stateMu      sync.Mutex
	running      bool
	external     bool
	stopCh       chan struct{}
	doneCh       chan struct{}
	listenHandle windows.Handle
	handles      map[windows.Handle]struct{}
	errText      string
}

func newFidoPipeServer(handler func(int, []byte) map[string]any, name string, logger func(string)) *fidoPipeServer {
	return &fidoPipeServer{
		name:    name,
		handler: handler,
		logger:  logger,
		handles: map[windows.Handle]struct{}{},
	}
}

func (s *fidoPipeServer) log(text string) {
	if s != nil && s.logger != nil {
		s.logger(text)
	}
}

func (s *fidoPipeServer) errorText() string {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.errText
}

func (s *fidoPipeServer) setError(text string) {
	s.stateMu.Lock()
	s.errText = text
	s.stateMu.Unlock()
}

func (s *fidoPipeServer) isRunning() bool {
	s.stateMu.Lock()
	external := s.external
	running := s.running
	s.stateMu.Unlock()
	if external {
		return fidoPipePresent(s.name)
	}
	return running
}

func (s *fidoPipeServer) start() bool {
	if s.isRunning() {
		return true
	}
	s.stateMu.Lock()
	s.stopCh = make(chan struct{})
	s.doneCh = make(chan struct{})
	s.errText = ""
	s.running = false
	s.external = false
	s.stateMu.Unlock()
	go s.listen()
	for i := 0; i < 150; i++ {
		if s.errorText() != "" {
			return false
		}
		if s.isRunning() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.setError("管道未能启动")
	return false
}

func (s *fidoPipeServer) stop() {
	s.stateMu.Lock()
	if !s.running && !s.external {
		s.stateMu.Unlock()
		return
	}
	stopCh := s.stopCh
	doneCh := s.doneCh
	if stopCh != nil {
		select {
		case <-stopCh:
		default:
			close(stopCh)
		}
	}
	s.stateMu.Unlock()
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if handle, err := fidoPipeConnect(s.name, 100*time.Millisecond); err == nil {
			windows.CloseHandle(handle)
			break
		}
		select {
		case <-doneCh:
			return
		default:
			time.Sleep(20 * time.Millisecond)
		}
	}
	select {
	case <-doneCh:
	case <-time.After(3 * time.Second):
	}
	s.stateMu.Lock()
	s.running = false
	s.external = false
	s.stateMu.Unlock()
}

func (s *fidoPipeServer) createInstance(first bool) (windows.Handle, error) {
	ptr, err := windows.UTF16PtrFromString(s.name)
	if err != nil {
		return 0, err
	}
	flags := uint32(windows.PIPE_ACCESS_DUPLEX)
	if first {
		flags |= windows.FILE_FLAG_FIRST_PIPE_INSTANCE
	}
	mode := uint32(windows.PIPE_TYPE_BYTE | windows.PIPE_READMODE_BYTE | windows.PIPE_WAIT | windows.PIPE_REJECT_REMOTE_CLIENTS)
	return windows.CreateNamedPipe(ptr, flags, mode, windows.PIPE_UNLIMITED_INSTANCES, fidoPipeBuffer, fidoPipeBuffer, 0, nil)
}

func (s *fidoPipeServer) listen() {
	defer func() {
		s.stateMu.Lock()
		s.running = false
		s.listenHandle = 0
		done := s.doneCh
		s.stateMu.Unlock()
		if done != nil {
			close(done)
		}
	}()
	first := true
	for {
		select {
		case <-s.stopCh:
			return
		default:
		}
		handle, err := s.createInstance(first)
		if err != nil {
			if first && errors.Is(err, windows.ERROR_ACCESS_DENIED) && fidoPipePresent(s.name) {
				s.stateMu.Lock()
				s.external = true
				s.running = true
				s.stateMu.Unlock()
				s.log("命名管道已由另一个进程提供，本实例只做客户端")
				return
			}
			hint := ""
			if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
				hint = "（权限不足：该管道由管理员进程创建，本进程没有访问权限）"
			}
			s.setError(fmt.Sprintf("创建命名管道失败（错误码 %d）%s", fidoLastErrorNumber(err), hint))
			s.log(s.errorText())
			return
		}
		first = false
		s.stateMu.Lock()
		s.listenHandle = handle
		s.running = true
		doneCh := s.doneCh
		s.stateMu.Unlock()
		connected := windows.ConnectNamedPipe(handle, nil)
		if connected != nil && !errors.Is(connected, windows.ERROR_PIPE_CONNECTED) {
			windows.CloseHandle(handle)
			select {
			case <-s.stopCh:
				return
			case <-doneCh:
				return
			default:
			}
			s.log(fmt.Sprintf("等待管道连接失败（错误码 %d）", fidoLastErrorNumber(connected)))
			continue
		}
		select {
		case <-s.stopCh:
			windows.CloseHandle(handle)
			return
		default:
		}
		s.stateMu.Lock()
		s.handles[handle] = struct{}{}
		s.listenHandle = 0
		s.stateMu.Unlock()
		go s.serve(handle)
	}
}

func fidoReadExact(handle windows.Handle, size int) ([]byte, error) {
	buf := make([]byte, size)
	offset := 0
	for offset < size {
		var n uint32
		err := windows.ReadFile(handle, buf[offset:], &n, nil)
		if n > 0 {
			offset += int(n)
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, errors.New("管道连接已关闭")
		}
	}
	return buf, nil
}

func fidoWriteAll(handle windows.Handle, data []byte) error {
	for len(data) > 0 {
		var n uint32
		if err := windows.WriteFile(handle, data, &n, nil); err != nil {
			return err
		}
		if n == 0 {
			return errors.New("写入管道返回 0 字节")
		}
		data = data[n:]
	}
	return nil
}

func (s *fidoPipeServer) serve(handle windows.Handle) {
	defer func() {
		s.stateMu.Lock()
		delete(s.handles, handle)
		s.stateMu.Unlock()
		_ = windows.FlushFileBuffers(handle)
		_ = windows.DisconnectNamedPipe(handle)
		_ = windows.CloseHandle(handle)
	}()
	header, err := fidoReadExact(handle, fidoIPCHeaderSize)
	if err != nil {
		return
	}
	magic := binary.BigEndian.Uint32(header[0:4])
	cmd := int(binary.BigEndian.Uint32(header[4:8]))
	length := int(binary.BigEndian.Uint32(header[8:12]))
	if magic != fidoIPCMagic {
		s.log(fmt.Sprintf("收到非法请求（魔数 0x%08X）", magic))
		return
	}
	if length < 0 || length > fidoIPCMaxPayload {
		s.log(fmt.Sprintf("请求体过大: %d 字节", length))
		return
	}
	payload := []byte{}
	if length > 0 {
		payload, err = fidoReadExact(handle, length)
		if err != nil {
			return
		}
	}
	s.handlerMu.Lock()
	response := func() (out map[string]any) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.log(fmt.Sprintf("处理 FIDO 请求失败: %v", recovered))
				out = map[string]any{"rv": fidoCTAPStatusOther}
			}
		}()
		return s.handler(cmd, payload)
	}()
	s.handlerMu.Unlock()
	body, err := json.Marshal(response)
	if err != nil {
		return
	}
	frame := make([]byte, fidoIPCHeaderSize+len(body))
	binary.BigEndian.PutUint32(frame[0:4], fidoIPCMagic)
	binary.BigEndian.PutUint32(frame[4:8], uint32(cmd))
	binary.BigEndian.PutUint32(frame[8:12], uint32(len(body)))
	copy(frame[fidoIPCHeaderSize:], body)
	_ = fidoWriteAll(handle, frame)
}

var (
	fidoKernel32DLL       = windows.NewLazySystemDLL("kernel32.dll")
	fidoProcWaitNamedPipe = fidoKernel32DLL.NewProc("WaitNamedPipeW")
)

func fidoPipeConnect(name string, timeout time.Duration) (windows.Handle, error) {
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	ms := timeout.Milliseconds()
	if ms < 1 {
		ms = 1
	}
	if r, _, callErr := fidoProcWaitNamedPipe.Call(uintptr(unsafe.Pointer(ptr)), uintptr(ms)); r == 0 {
		if callErr == nil {
			callErr = errors.New("WaitNamedPipe 失败")
		}
		return 0, callErr
	}
	handle, err := windows.CreateFile(ptr, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, err
	}
	return handle, nil
}

func fidoPipePresent(name string) bool {
	handle, err := fidoPipeConnect(name, 100*time.Millisecond)
	if err != nil {
		return false
	}
	windows.CloseHandle(handle)
	return true
}

func fidoCallPipe(cmd int, payload map[string]any, name string, timeout time.Duration) (map[string]any, error) {
	handle, err := fidoPipeConnect(name, timeout)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(handle)
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	frame := make([]byte, fidoIPCHeaderSize+len(body))
	binary.BigEndian.PutUint32(frame[0:4], fidoIPCMagic)
	binary.BigEndian.PutUint32(frame[4:8], uint32(cmd))
	binary.BigEndian.PutUint32(frame[8:12], uint32(len(body)))
	copy(frame[fidoIPCHeaderSize:], body)
	if err := fidoWriteAll(handle, frame); err != nil {
		return nil, err
	}
	header, err := fidoReadExact(handle, fidoIPCHeaderSize)
	if err != nil {
		return nil, errors.New("服务端没有响应")
	}
	length := int(binary.BigEndian.Uint32(header[8:12]))
	if length < 0 || length > fidoIPCMaxPayload {
		return nil, errors.New("响应长度不正确")
	}
	data := []byte{}
	if length > 0 {
		data, err = fidoReadExact(handle, length)
		if err != nil {
			return nil, err
		}
	}
	result := map[string]any{}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&result); err != nil {
		return nil, err
	}
	return result, nil
}
