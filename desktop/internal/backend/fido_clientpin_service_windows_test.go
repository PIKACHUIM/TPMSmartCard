package backend

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fidoTestClientPINCall(t *testing.T, svc *fidoService, params map[any]any) (int, map[any]any, string) {
	t.Helper()
	raw, err := fidoCBOREncode(params)
	if err != nil {
		t.Fatalf("CBOR 编码失败: %v", err)
	}
	payload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(raw)})
	resp := svc.dispatchIPC(fidoIPCCmdClientPIN, payload)
	rv, _ := fidoAnyInt(resp["rv"])
	if rv != 0 {
		return rv, nil, ""
	}
	data, _ := resp["data"].(map[string]any)
	text, _ := data["cbor_resp"].(string)
	decoded, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		t.Fatalf("cbor_resp base64 解码失败: %v", err)
	}
	value, err := fidoCBORDecode(decoded)
	if err != nil {
		t.Fatalf("cbor_resp 解码失败: %v", err)
	}
	m, _ := fidoMapAny(value)
	return rv, m, text
}

// dispatchFidoIPCTimed 限时执行 IPC 分发，防止回归到「Windows 点击确定后无限等待」。
func dispatchFidoIPCTimed(t *testing.T, svc *fidoService, cmd int, payload []byte, timeout time.Duration) map[string]any {
	t.Helper()
	done := make(chan map[string]any, 1)
	go func() {
		done <- svc.dispatchIPC(cmd, payload)
	}()
	select {
	case resp := <-done:
		return resp
	case <-time.After(timeout):
		t.Fatalf("IPC 命令 0x%04X 在 %s 内未返回（疑似卡死）", cmd, timeout)
		return nil
	}
}

func dispatchFidoClientPIN(t *testing.T, svc *fidoService, params map[any]any, wantStatus int) map[any]any {
	t.Helper()
	rv, m, _ := fidoTestClientPINCall(t, svc, params)
	if wantStatus == 0 {
		if rv != 0 {
			t.Fatalf("clientPIN 期望成功，实际 rv=0x%02X", rv)
		}
		return m
	}
	if rv != wantStatus {
		t.Fatalf("clientPIN 期望 0x%02X，实际 rv=0x%02X (%v)", wantStatus, rv, m)
	}
	return nil
}

func dispatchFidoGetKeyAgreement(t *testing.T, svc *fidoService, protocol int) any {
	t.Helper()
	m := dispatchFidoClientPIN(t, svc, map[any]any{
		1: protocol,
		2: fidoCTAPClientPINGetKeyAgreement,
	}, 0)
	if m == nil {
		t.Fatal("getKeyAgreement 响应为空")
	}
	key, ok := fidoMapGet(m, 1)
	if !ok {
		t.Fatalf("getKeyAgreement 响应缺少 1 键: %v", m)
	}
	return key
}

func dispatchFidoGetRetries(t *testing.T, svc *fidoService) int {
	t.Helper()
	m := dispatchFidoClientPIN(t, svc, map[any]any{2: fidoCTAPClientPINGetRetries}, 0)
	if m == nil {
		t.Fatal("getRetries 响应为空")
	}
	value, _ := fidoMapGet(m, 3)
	retries, ok := fidoAsInt(value)
	if !ok {
		t.Fatalf("getRetries 返回类型异常: %v", m)
	}
	return retries
}

func dispatchFidoGetToken(t *testing.T, svc *fidoService, platform *fidoCTAPTestPlatform, protocol int, pin string) []byte {
	t.Helper()
	enc := platform.pinHashEnc(t, pin)
	m := dispatchFidoClientPIN(t, svc, map[any]any{
		1: protocol,
		2: fidoCTAPClientPINGetToken,
		3: platform.cose,
		4: platform.auth(enc),
		6: enc,
	}, 0)
	if m == nil {
		t.Fatal("getPinToken 响应为空")
	}
	value, _ := fidoMapGet(m, 2)
	encrypted, ok := fidoCTAPAsBytes(value)
	if !ok {
		t.Fatalf("getPinToken 响应缺少 2 键: %v", m)
	}
	return platform.decrypt(t, encrypted)
}

func TestFidoClientPINExistingCardFlowAndRetries(t *testing.T) {
	_, root := fidoTestEnv(t)
	svc := fidoIsolatedService(root, fidoTestLabels())
	card := fidoCardIdentity{
		Name: "Card A", UUID: "SER-A", Reader: 0, GUID: "GUID-A", Serial: "SER-A",
		Key: fidoStoreCardKey("GUID-A", "SER-A", "Card A"), Enabled: true,
	}
	svc.cardScanFn = func() []fidoCardIdentity { return []fidoCardIdentity{card} }
	if _, err := svc.updateSettings(map[string]any{"pin_mode": "clientpin", "active_card": card.Name}); err != nil {
		t.Fatal(err)
	}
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

	clientDataHash := make([]byte, 32)
	clientDataHash[0] = 0x42
	params := map[any]any{
		1: clientDataHash,
		2: map[any]any{"id": "www.token2.com", "name": "TOKEN2 FIDO2 Demo"},
		3: map[any]any{"id": []byte("token2_user"), "name": "token2_user", "displayName": "token2_user"},
		4: []any{map[any]any{"type": "public-key", "alg": fidoCTAPAlgorithmES256}},
		7: map[any]any{"rk": true},
	}
	raw, _ := fidoCBOREncode(params)
	payload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(raw)})

	// 没有会话时，MakeCredential 必须让平台走 Windows PIN 对话框，不弹自定义框。
	resp := svc.dispatchIPC(fidoIPCCmdMakeCredential, payload)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != fidoCTAPStatusPINRequired {
		t.Fatalf("未认证的注册应返回 PIN_REQUIRED: %v", resp)
	}
	data, _ := resp["data"].(map[string]any)
	if platform, _ := data["platform_pin"].(bool); !platform {
		t.Fatalf("clientpin 模式应 platform_pin=true: %v", resp)
	}
	if _, exists := data["cards"]; exists {
		t.Fatalf("clientpin 模式不应返回选卡/自定义 PIN 弹窗数据: %v", data)
	}

	if got := dispatchFidoGetRetries(t, svc); got != fidoDefaultPINRetry {
		t.Fatalf("初始重试次数 = %d", got)
	}

	// 错误 PIN：返回 PIN_INVALID(0x31)，重试次数递减。
	deviceKey := dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	wrongPlatform := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	wrongEnc := wrongPlatform.pinHashEnc(t, "00000000")
	dispatchFidoClientPIN(t, svc, map[any]any{
		1: fidoProtocolTwo,
		2: fidoCTAPClientPINGetToken,
		3: wrongPlatform.cose,
		4: wrongPlatform.auth(wrongEnc),
		6: wrongEnc,
	}, fidoCTAPStatusPINInvalid)
	if got := dispatchFidoGetRetries(t, svc); got != fidoDefaultPINRetry-1 {
		t.Fatalf("错误 PIN 后重试次数应为 %d，实际 %d", fidoDefaultPINRetry-1, got)
	}

	// 正确 PIN：返回加密 pinToken，随后带 pinUvAuthParam 的注册应成功。
	deviceKey = dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	platform := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	token := dispatchFidoGetToken(t, svc, platform, fidoProtocolTwo, "12345678")
	if len(token) != fidoTokenLength {
		t.Fatalf("pinToken 长度不正确: %d", len(token))
	}
	if got := dispatchFidoGetRetries(t, svc); got != fidoDefaultPINRetry {
		t.Fatalf("正确 PIN 后重试次数应复位: %d", got)
	}

	// 缺少 pinUvAuthParam：仍要求 PIN，不能跳过校验。
	resp = svc.dispatchIPC(fidoIPCCmdMakeCredential, payload)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != fidoCTAPStatusPINRequired {
		t.Fatalf("缺少 pinUvAuthParam 应返回 PIN_REQUIRED: %v", resp)
	}
	// 错误的 pinUvAuthParam：PIN_AUTH_INVALID(0x33)。
	badSigned := fidoCTAPTestCloneMap(params)
	badSigned[fidoCTAPMCPinUvAuthParam] = make([]byte, 16)
	badSigned[fidoCTAPMCPinUvAuthProtocol] = fidoProtocolTwo
	badRaw, _ := fidoCBOREncode(badSigned)
	badPayload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(badRaw)})
	resp = svc.dispatchIPC(fidoIPCCmdMakeCredential, badPayload)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != fidoCTAPStatusPINAuthInvalid {
		t.Fatalf("错误 pinUvAuthParam 应返回 0x33: %v", resp)
	}
	// protocol 2 的 pinUvAuthParam 必须是完整 32 字节 HMAC-SHA-256；截断 16 字节应拒绝。
	fullAuth := fidoAuthCode(fidoProtocolTwo, token, clientDataHash)
	if len(fullAuth) != 32 {
		t.Fatalf("protocol2 pinUvAuthParam 长度 = %d", len(fullAuth))
	}
	truncated := fidoCTAPTestCloneMap(params)
	truncated[fidoCTAPMCPinUvAuthParam] = fullAuth[:16]
	truncated[fidoCTAPMCPinUvAuthProtocol] = fidoProtocolTwo
	truncatedRaw, _ := fidoCBOREncode(truncated)
	truncatedPayload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(truncatedRaw)})
	resp = svc.dispatchIPC(fidoIPCCmdMakeCredential, truncatedPayload)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != fidoCTAPStatusPINAuthInvalid {
		t.Fatalf("截断的 pinUvAuthParam 应返回 0x33: %v", resp)
	}
	// 正确的 pinUvAuthParam：注册成功并写入凭据。
	signed := fidoCTAPTestCloneMap(params)
	signed[fidoCTAPMCPinUvAuthParam] = fullAuth
	signed[fidoCTAPMCPinUvAuthProtocol] = fidoProtocolTwo
	signedRaw, _ := fidoCBOREncode(signed)
	signedPayload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(signedRaw)})
	resp = svc.dispatchIPC(fidoIPCCmdMakeCredential, signedPayload)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != 0 {
		t.Fatalf("带有效 pinUvAuthParam 的注册失败: %v", resp)
	}
	reloaded, err := fidoResolveStore(card.GUID, card.Serial, card.Name, false)
	if err != nil || reloaded == nil || len(reloaded.credentials()) != 1 {
		t.Fatalf("凭据未写入: %v %+v", err, reloaded)
	}

	// CTAP2.1 权限路径（getInfo 声明 pinUvAuthToken 后 Windows 会发 0x09）：
	// 同一 token 连续用于多次 makeCredential 必须成功，权限不足必须返回 0x33。
	deviceKey = dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	permPlatform := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	permEnc := permPlatform.pinHashEnc(t, "12345678")
	permResp := dispatchFidoClientPIN(t, svc, map[any]any{
		1: fidoProtocolTwo, 2: fidoCTAPClientPINGetTokenWithPerms,
		3: permPlatform.cose, 4: permPlatform.auth(permEnc), 6: permEnc,
		9: int(fidoPermissionAll),
	}, 0)
	permTokenValue, _ := fidoMapGet(permResp, 2)
	permEncrypted, _ := fidoCTAPAsBytes(permTokenValue)
	permToken := permPlatform.decrypt(t, permEncrypted)
	for i := 0; i < 2; i++ {
		reuse := fidoCTAPTestCloneMap(params)
		reuse[fidoCTAPMCPinUvAuthParam] = fidoAuthCode(fidoProtocolTwo, permToken, clientDataHash)
		reuse[fidoCTAPMCPinUvAuthProtocol] = fidoProtocolTwo
		reuseRaw, _ := fidoCBOREncode(reuse)
		reusePayload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(reuseRaw)})
		resp = svc.dispatchIPC(fidoIPCCmdMakeCredential, reusePayload)
		if rv, _ := fidoAnyInt(resp["rv"]); rv != 0 {
			t.Fatalf("第 %d 次复用带权限 token 注册失败: %v", i, resp)
		}
	}
	deviceKey = dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	gaPlatform := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	gaEnc := gaPlatform.pinHashEnc(t, "12345678")
	gaResp := dispatchFidoClientPIN(t, svc, map[any]any{
		1: fidoProtocolTwo, 2: fidoCTAPClientPINGetTokenWithPerms,
		3: gaPlatform.cose, 4: gaPlatform.auth(gaEnc), 6: gaEnc,
		9: int(fidoPermissionGA),
	}, 0)
	gaTokenValue, _ := fidoMapGet(gaResp, 2)
	gaEncrypted, _ := fidoCTAPAsBytes(gaTokenValue)
	gaToken := gaPlatform.decrypt(t, gaEncrypted)
	noPerm := fidoCTAPTestCloneMap(params)
	noPerm[fidoCTAPMCPinUvAuthParam] = fidoAuthCode(fidoProtocolTwo, gaToken, clientDataHash)
	noPerm[fidoCTAPMCPinUvAuthProtocol] = fidoProtocolTwo
	noPermRaw, _ := fidoCBOREncode(noPerm)
	noPermPayload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(noPermRaw)})
	resp = svc.dispatchIPC(fidoIPCCmdMakeCredential, noPermPayload)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != fidoCTAPStatusPINAuthInvalid {
		t.Fatalf("仅 GA 权限的 token 做注册应返回 0x33: %v", resp)
	}

	// 连续错误直到锁定：返回 PIN_BLOCKED(0x32)。
	svc.invalidate(true)
	for i := 0; i < fidoDefaultPINRetry; i++ {
		deviceKey = dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
		wp := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
		enc := wp.pinHashEnc(t, "99999999")
		rv, _, _ := fidoTestClientPINCall(t, svc, map[any]any{
			1: fidoProtocolTwo,
			2: fidoCTAPClientPINGetToken,
			3: wp.cose,
			4: wp.auth(enc),
			6: enc,
		})
		if i < fidoDefaultPINRetry-1 && rv != fidoCTAPStatusPINInvalid {
			t.Fatalf("第 %d 次错误 PIN 应返回 0x31，实际 0x%02X", i+1, rv)
		}
		if i == fidoDefaultPINRetry-1 && rv != fidoCTAPStatusPINBlocked {
			t.Fatalf("最后一次错误 PIN 应返回 0x32，实际 0x%02X", rv)
		}
	}
	_, _, _ = fidoTestClientPINCall(t, svc, map[any]any{2: fidoCTAPClientPINGetRetries})
}

func TestFidoClientPINFreshCardSetPINVerifiesCard(t *testing.T) {
	_, root := fidoTestEnv(t)
	svc := fidoIsolatedService(root, fidoTestLabels())
	card := fidoCardIdentity{
		Name: "Card Fresh", UUID: "SER-FRESH", Reader: 0, GUID: "GUID-FRESH", Serial: "SER-FRESH",
		Key: fidoStoreCardKey("GUID-FRESH", "SER-FRESH", "Card Fresh"), Enabled: true,
	}
	svc.cardScanFn = func() []fidoCardIdentity { return []fidoCardIdentity{card} }
	if _, err := svc.updateSettings(map[string]any{"pin_mode": "clientpin", "active_card": card.Name}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "OpenSC"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "OpenSC", "pkcs15-tool.exe"), []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}
	verifyCalls := 0
	svc.runtime.runFn = func(_ time.Duration, _ string, _ string, input string, args ...string) (int, string, error) {
		verifyCalls++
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

	// 新卡没有 pin_verifier：getRetries 返回 PIN_NOT_SET(0x35)。
	dispatchFidoClientPIN(t, svc, map[any]any{2: fidoCTAPClientPINGetRetries}, fidoCTAPStatusPINNotSet)

	// setPIN 的明文必须交给卡片校验：错误 PIN 被拒且不写 pin_verifier。
	deviceKey := dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	platform := fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	wrongEnc := platform.newPinEnc(t, "00000000")
	dispatchFidoClientPIN(t, svc, map[any]any{
		1: fidoProtocolTwo, 2: fidoCTAPClientPINSetPIN,
		3: platform.cose, 4: platform.auth(wrongEnc), 5: wrongEnc,
	}, fidoCTAPStatusPINInvalid)
	if verifyCalls == 0 {
		t.Fatal("setPIN 没有调用卡片校验")
	}
	if store, err := fidoResolveStore(card.GUID, card.Serial, card.Name, false); err != nil || (store != nil && store.hasPinVerifier()) {
		t.Fatalf("错误 PIN 不应生成 verifier: %v %+v", err, store)
	}

	// 正确卡片 PIN：setPIN 通过并记录 verifier / guard。
	deviceKey = dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	platform = fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	goodEnc := platform.newPinEnc(t, "12345678")
	dispatchFidoClientPIN(t, svc, map[any]any{
		1: fidoProtocolTwo, 2: fidoCTAPClientPINSetPIN,
		3: platform.cose, 4: platform.auth(goodEnc), 5: goodEnc,
	}, 0)
	store, err := fidoResolveStore(card.GUID, card.Serial, card.Name, false)
	if err != nil || store == nil || !store.bound() || !store.hasPinVerifier() || !store.checkPinVerifier(fidoPinDigest("12345678")) {
		t.Fatalf("setPIN 成功后绑定材料不完整: %v %+v", err, store)
	}
	if got := dispatchFidoGetRetries(t, svc); got != fidoDefaultPINRetry {
		t.Fatalf("setPIN 后重试次数 = %d", got)
	}

	// 后续 Windows 对话框再次输入同一 PIN：getPinToken 通过。
	deviceKey = dispatchFidoGetKeyAgreement(t, svc, fidoProtocolTwo)
	platform = fidoCTAPTestNewPlatform(t, fidoProtocolTwo, deviceKey)
	token := dispatchFidoGetToken(t, svc, platform, fidoProtocolTwo, "12345678")
	if len(token) != fidoTokenLength {
		t.Fatalf("pinToken 长度不正确: %d", len(token))
	}

	// Windows 拿到 pinToken 后发送带规范键位（0x08 参数 / 0x09 协议）的
	// MakeCredential：必须及时返回 attestation 写入凭据，而不是 0x33/挂起。
	clientDataHash := make([]byte, 32)
	clientDataHash[0] = 0x7A
	mcParams := map[any]any{
		1: clientDataHash,
		2: map[any]any{"id": "www.token2.com", "name": "TOKEN2 FIDO2 Demo"},
		3: map[any]any{"id": []byte("token2_user_03bb7bec"), "name": "token2_user_03bb7bec", "displayName": "token2_user_03bb7bec"},
		4: []any{map[any]any{"type": "public-key", "alg": fidoCTAPAlgorithmES256}},
		7: map[any]any{"rk": true},
	}
	// 错误 pinUvAuthParam：立即返回 0x33，不能卡住。
	badMC := fidoCTAPTestCloneMap(mcParams)
	badMC[8] = make([]byte, 32)
	badMC[9] = fidoProtocolTwo
	badRaw, _ := fidoCBOREncode(badMC)
	badPayload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(badRaw)})
	resp := dispatchFidoIPCTimed(t, svc, fidoIPCCmdMakeCredential, badPayload, 2*time.Second)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != fidoCTAPStatusPINAuthInvalid {
		t.Fatalf("错误 pinUvAuthParam 应返回 0x33: %v", resp)
	}

	signedMC := fidoCTAPTestCloneMap(mcParams)
	signedMC[8] = fidoAuthCode(fidoProtocolTwo, token, clientDataHash)
	signedMC[9] = fidoProtocolTwo
	signedRaw, _ := fidoCBOREncode(signedMC)
	signedPayload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(signedRaw)})
	resp = dispatchFidoIPCTimed(t, svc, fidoIPCCmdMakeCredential, signedPayload, 2*time.Second)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != 0 {
		t.Fatalf("规范键位的 makeCredential 失败: %v", resp)
	}
	if store, err = fidoResolveStore(card.GUID, card.Serial, card.Name, false); err != nil || store == nil || len(store.credentials()) != 1 {
		t.Fatalf("凭据未写入: %v %+v", err, store)
	}
}

func TestFidoClientPINNoCardMakeCredentialReturnsPromptly(t *testing.T) {
	_, root := fidoTestEnv(t)
	svc := fidoIsolatedService(root, fidoTestLabels())
	svc.cardScanFn = func() []fidoCardIdentity { return nil }
	if _, err := svc.updateSettings(map[string]any{"pin_mode": "clientpin"}); err != nil {
		t.Fatal(err)
	}
	raw, err := fidoCBOREncode(map[any]any{
		1: make([]byte, 32),
		2: map[any]any{"id": "www.token2.com", "name": "TOKEN2 FIDO2 Demo"},
		3: map[any]any{"id": []byte("token2_user"), "name": "token2_user"},
		4: []any{map[any]any{"type": "public-key", "alg": fidoCTAPAlgorithmES256}},
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"cbor_req": base64.StdEncoding.EncodeToString(raw)})
	resp := dispatchFidoIPCTimed(t, svc, fidoIPCCmdMakeCredential, payload, 2*time.Second)
	if rv, _ := fidoAnyInt(resp["rv"]); rv != fidoCTAPStatusPINRequired {
		t.Fatalf("无卡片应返回 PIN_REQUIRED: %v", resp)
	}
	data, _ := resp["data"].(map[string]any)
	if platform, _ := data["platform_pin"].(bool); !platform {
		t.Fatalf("无卡片时 clientpin 模式应交回平台 PIN: %v", resp)
	}
	if cards, ok := data["cards"]; ok && cards != nil {
		t.Fatalf("平台 PIN 流程不应携带选卡数据: %v", data)
	}
}

func trimTrailingNewline(text string) string {
	for len(text) > 0 && (text[len(text)-1] == '\n' || text[len(text)-1] == '\r') {
		text = text[:len(text)-1]
	}
	return text
}
