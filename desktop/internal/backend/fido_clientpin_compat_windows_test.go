package backend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fidoCompatService(t *testing.T, root string, card fidoCardIdentity) *fidoService {
	t.Helper()
	svc := fidoIsolatedService(root, fidoTestLabels())
	svc.cardScanFn = func() []fidoCardIdentity { return []fidoCardIdentity{card} }
	if _, err := svc.updateSettings(map[string]any{"pin_mode": "clientpin", "active_card": card.Name}); err != nil {
		t.Fatal(err)
	}
	return svc
}

func fidoCompatCard() fidoCardIdentity {
	return fidoCardIdentity{
		Name: "Card A", UUID: "SER-A", Reader: 0, GUID: "GUID-A", Serial: "SER-A",
		Key: fidoStoreCardKey("GUID-A", "SER-A", "Card A"), Enabled: true,
	}
}

// 旧版自定义 PIN 框写入的 pin_verifier（仅 algo/outer/data，sha256-16）与 CTAP2
// pinHash 算法一致；配合 Windows 真实 protocol 2 报文（随机 IV + 32 字节 HMAC）
// 应直接通过，无需清空或降级。
func TestFidoClientPINLegacyVerifierCompatibleWithProtocol2(t *testing.T) {
	_, root := fidoTestEnv(t)
	card := fidoCompatCard()
	svc := fidoCompatService(t, root, card)
	store, err := fidoOpenStore(card.GUID, card.Serial, card.Name, true)
	if err != nil {
		t.Fatal(err)
	}
	master, err := store.masterKey("12345678")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.rememberMaster(master); err != nil {
		t.Fatal(err)
	}
	if err := store.setPinVerifier("12345678"); err != nil {
		t.Fatal(err)
	}
	// 还原成 14:09 旧自定义框流程写入的格式：只有 algo/outer/data，没有 version。
	legacyRecord := fidoStoreMap(store.data["pin_verifier"])
	delete(legacyRecord, "version")
	if _, err := store.save(); err != nil {
		t.Fatal(err)
	}
	record := fidoStoreMap(store.data["pin_verifier"])
	if len(record) != 3 || record["algo"] != "sha256-16" || !store.pinVerifierLegacy() {
		t.Fatalf("旧 verifier 记录格式异常: %v", record)
	}
	if got := dispatchFidoGetRetries(t, svc); got != fidoDefaultPINRetry {
		t.Fatalf("旧 verifier 初始重试 = %d", got)
	}

	// 模拟 Windows 对话框：protocol 2，pinHashEnc 32 字节，不带 pinAuth。
	deviceKey := dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	platform := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	enc := platform.pinHashEnc(t, "12345678")
	if len(enc) != 32 {
		t.Fatalf("protocol2 pinHashEnc 长度 = %d", len(enc))
	}
	m := dispatchFidoClientPIN(t, svc, map[any]any{
		1: fidoProtocolTwo,
		2: fidoCTAPClientPINGetToken,
		3: platform.cose,
		6: enc,
	}, 0)
	value, _ := fidoMapGet(m, 2)
	encrypted, _ := fidoCTAPAsBytes(value)
	if token := platform.decrypt(t, encrypted); len(token) != fidoTokenLength {
		t.Fatalf("pinToken 长度 = %d", len(token))
	}
	reloaded, err := fidoResolveStore(card.GUID, card.Serial, card.Name, false)
	if err != nil || reloaded == nil || reloaded.pinVerifierLegacy() {
		t.Fatalf("旧 verifier 首次成功后应升级版本: %v %+v", err, reloaded)
	}

	// 错误 PIN：返回 0x31，并把剩余次数持久化到凭据库。
	deviceKey = dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	wrong := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	wrongEnc := wrong.pinHashEnc(t, "00000000")
	dispatchFidoClientPIN(t, svc, map[any]any{
		1: fidoProtocolTwo,
		2: fidoCTAPClientPINGetToken,
		3: wrong.cose,
		6: wrongEnc,
	}, fidoCTAPStatusPINInvalid)
	reloaded, err = fidoResolveStore(card.GUID, card.Serial, card.Name, false)
	if err != nil || reloaded == nil || reloaded.pinRetries() != fidoDefaultPINRetry-1 {
		t.Fatalf("重试计数未持久化: %v %+v", err, reloaded)
	}

	// 重启服务后旧 verifier 仍兼容，且重试次数不会回到 8。
	svc2 := fidoCompatService(t, root, card)
	if got := dispatchFidoGetRetries(t, svc2); got != fidoDefaultPINRetry-1 {
		t.Fatalf("重启后重试次数 = %d", got)
	}
	deviceKey = dispatchFidoGetKeyAgreement(t, svc2, fidoProtocolTwo)
	platform = fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	enc = platform.pinHashEnc(t, "12345678")
	dispatchFidoClientPIN(t, svc2, map[any]any{
		1: fidoProtocolTwo,
		2: fidoCTAPClientPINGetToken,
		3: platform.cose,
		6: enc,
	}, 0)
	reloaded, _ = fidoResolveStore(card.GUID, card.Serial, card.Name, false)
	if reloaded == nil || reloaded.pinRetries() != fidoDefaultPINRetry {
		t.Fatalf("正确 PIN 未复位重试计数: %+v", reloaded)
	}
}

func TestFidoClientPINLegacyVerifierMismatchInvalidatesWithoutLockout(t *testing.T) {
	_, root := fidoTestEnv(t)
	card := fidoCompatCard()
	svc := fidoCompatService(t, root, card)
	store, err := fidoOpenStore(card.GUID, card.Serial, card.Name, true)
	if err != nil {
		t.Fatal(err)
	}
	master, _ := store.masterKey("12345678")
	_ = store.rememberMaster(master)
	_ = store.setPinVerifier("12345678")
	record := fidoStoreMap(store.data["pin_verifier"])
	delete(record, "version")
	if _, err := store.save(); err != nil {
		t.Fatal(err)
	}

	deviceKey := dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	platform := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	wrongEnc := platform.pinHashEnc(t, "00000000")
	// 旧 verifier 不匹配：失效并返回 PIN_NOT_SET(0x35)，不扣减重试、不锁卡。
	dispatchFidoClientPIN(t, svc, map[any]any{
		1: fidoProtocolTwo,
		2: fidoCTAPClientPINGetToken,
		3: platform.cose,
		6: wrongEnc,
	}, fidoCTAPStatusPINNotSet)
	reloaded, err := fidoResolveStore(card.GUID, card.Serial, card.Name, false)
	if err != nil || reloaded == nil {
		t.Fatal(err)
	}
	if reloaded.hasPinVerifier() || reloaded.pinRetries() != fidoDefaultPINRetry {
		t.Fatalf("旧 verifier 应失效且保留重试次数: verifier=%v retries=%d", reloaded.hasPinVerifier(), reloaded.pinRetries())
	}
	dispatchFidoClientPIN(t, svc, map[any]any{2: fidoCTAPClientPINGetRetries}, fidoCTAPStatusPINNotSet)
}

func TestFidoClientPINRetryPersistLockAndAdminUnlock(t *testing.T) {
	_, root := fidoTestEnv(t)
	card := fidoCompatCard()
	svc := fidoCompatService(t, root, card)
	store, err := fidoOpenStore(card.GUID, card.Serial, card.Name, true)
	if err != nil {
		t.Fatal(err)
	}
	master, err := store.masterKey("12345678")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.rememberMaster(master); err != nil {
		t.Fatal(err)
	}
	if err := store.setPinVerifier("12345678"); err != nil {
		t.Fatal(err)
	}

	// 连续错误直到锁定：最后一次返回 PIN_BLOCKED(0x32)。
	for i := 0; i < fidoDefaultPINRetry; i++ {
		deviceKey := dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
		platform := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
		enc := platform.pinHashEnc(t, "99999999")
		rv, _, _ := fidoTestClientPINCall(t, svc, map[any]any{
			1: fidoProtocolTwo,
			2: fidoCTAPClientPINGetToken,
			3: platform.cose,
			6: enc,
		})
		if i < fidoDefaultPINRetry-1 && rv != fidoCTAPStatusPINInvalid {
			t.Fatalf("第 %d 次错误应返回 0x31，实际 0x%02X", i+1, rv)
		}
		if i == fidoDefaultPINRetry-1 && rv != fidoCTAPStatusPINBlocked {
			t.Fatalf("锁定应返回 0x32，实际 0x%02X", rv)
		}
	}

	// 锁定后即使输入正确 PIN 也必须返回 0x32，不能自动复位。
	deviceKey := dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	platform := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	enc := platform.pinHashEnc(t, "12345678")
	dispatchFidoClientPIN(t, svc, map[any]any{
		1: fidoProtocolTwo,
		2: fidoCTAPClientPINGetToken,
		3: platform.cose,
		6: enc,
	}, fidoCTAPStatusPINBlocked)
	dispatchFidoClientPIN(t, svc, map[any]any{2: fidoCTAPClientPINGetRetries}, fidoCTAPStatusPINBlocked)

	// 重启服务仍保持锁定。
	svc2 := fidoCompatService(t, root, card)
	rv, _, _ := fidoTestClientPINCall(t, svc2, map[any]any{2: fidoCTAPClientPINGetRetries})
	if rv != fidoCTAPStatusPINBlocked {
		t.Fatalf("重启后应仍为 0x32，实际 0x%02X", rv)
	}

	// 管理员在主程序用卡片 PIN 登录（OpenSC 校验通过）后解除本机锁定。
	if err := os.MkdirAll(filepath.Join(root, "OpenSC"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "OpenSC", "pkcs15-tool.exe"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
	svc2.runtime.runFn = func(_ time.Duration, _ string, _ string, input string, args ...string) (int, string, error) {
		pin := input
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--pin" {
				pin = args[i+1]
			}
		}
		pin = trimTrailingNewline(pin)
		if pin == "12345678" {
			return 0, "Verified PIN", nil
		}
		return 1, "Verification failed", nil
	}
	payload, _ := json.Marshal(map[string]any{"card_uuid": card.UUID, "pin": "12345678"})
	resp := svc2.dispatchIPC(fidoIPCCmdLogin, payload)
	if got, _ := fidoAnyInt(resp["rv"]); got != 0 {
		t.Fatalf("管理员登录失败: %v", resp)
	}
	if got := dispatchFidoGetRetries(t, svc2); got != fidoDefaultPINRetry {
		t.Fatalf("管理员登录后重试次数 = %d", got)
	}
}

func TestFidoClientPINSetPINRejectsExistingAndToolErrors(t *testing.T) {
	_, root := fidoTestEnv(t)
	card := fidoCompatCard()
	svc := fidoCompatService(t, root, card)
	store, err := fidoOpenStore(card.GUID, card.Serial, card.Name, true)
	if err != nil {
		t.Fatal(err)
	}
	master, _ := store.masterKey("12345678")
	_ = store.rememberMaster(master)
	_ = store.setPinVerifier("12345678")

	// 已有 verifier 时不允许再次 setPIN（修改卡片 PIN 走主程序）。
	deviceKey := dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	platform := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	enc := platform.newPinEnc(t, "12345678")
	dispatchFidoClientPIN(t, svc, map[any]any{
		1: fidoProtocolTwo, 2: fidoCTAPClientPINSetPIN,
		3: platform.cose, 4: platform.auth(enc), 5: enc,
	}, fidoCTAPStatusNotAllowed)

	// 新卡 + OpenSC 工具异常：不能误判通过，也不能扣减 PIN 重试。
	freshCard := fidoCardIdentity{
		Name: "Card B", UUID: "SER-B", Reader: 1, GUID: "GUID-B", Serial: "SER-B",
		Key: fidoStoreCardKey("GUID-B", "SER-B", "Card B"), Enabled: true,
	}
	svc2 := fidoIsolatedService(root, fidoTestLabels())
	svc2.cardScanFn = func() []fidoCardIdentity { return []fidoCardIdentity{freshCard} }
	if _, err := svc2.updateSettings(map[string]any{"pin_mode": "clientpin", "active_card": freshCard.Name}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "OpenSC"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "OpenSC", "pkcs15-tool.exe"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
	svc2.runtime.runFn = func(time.Duration, string, string, string, ...string) (int, string, error) {
		return 0, "", nil // 退出码 0 但没有 Verified 标记
	}
	deviceKey = dispatchFidoGetKeyAgreement(t, svc2, fidoProtocolTwo)
	platform = fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	enc = platform.newPinEnc(t, "12345678")
	dispatchFidoClientPIN(t, svc2, map[any]any{
		1: fidoProtocolTwo, 2: fidoCTAPClientPINSetPIN,
		3: platform.cose, 4: platform.auth(enc), 5: enc,
	}, fidoCTAPStatusOther)
	freshStore, err := fidoResolveStore(freshCard.GUID, freshCard.Serial, freshCard.Name, false)
	if err != nil || freshStore == nil {
		t.Fatalf("凭据库未创建: %v", err)
	}
	if freshStore.hasPinVerifier() || freshStore.pinRetries() != fidoDefaultPINRetry {
		t.Fatalf("工具异常不应写入 verifier 或扣减重试: verifier=%v retries=%d", freshStore.hasPinVerifier(), freshStore.pinRetries())
	}
}
