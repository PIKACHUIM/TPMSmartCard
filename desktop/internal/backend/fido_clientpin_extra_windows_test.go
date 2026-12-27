package backend

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// CTAP2.1 pinUvAuthProtocol 2 的 HKDF 测试向量（取自 FIDO2 CTAP2.1 迁移指南）。
func TestFidoCTAPClientPINKDFVectorAndAuthLengths(t *testing.T) {
	shared, _ := hex.DecodeString("ee33f2cb08a46d2ddcaf03214af14c31510fcaa4452b8e6e04710fbc66727bac")
	wantAES := "6e1db0c8ebc48dad977a81d26ca7e5bfb0243bd1a2aba6c45adc7a00729b2027"
	wantHMAC := "efe50001d97a7cf14096589e65147b108653683cc22aaf4d1f3bd91dc8e41cbd"
	aesKey, hmacKey, err := fidoDeriveKeys(fidoProtocolTwo, shared)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(aesKey); got != wantAES {
		t.Fatalf("protocol2 AES key = %s", got)
	}
	if got := hex.EncodeToString(hmacKey); got != wantHMAC {
		t.Fatalf("protocol2 HMAC key = %s", got)
	}
	// protocol 1 的 AES/HMAC 共用 SHA-256(sharedSecret)。
	sum := sha256.Sum256(shared)
	aes1, hmac1, err := fidoDeriveKeys(fidoProtocolOne, shared)
	if err != nil || !bytes.Equal(aes1, sum[:]) || !bytes.Equal(hmac1, sum[:]) {
		t.Fatalf("protocol1 密钥派生不正确: %v %x %x", err, aes1, hmac1)
	}

	key := bytes.Repeat([]byte{0x11}, 32)
	msg := []byte("clientDataHash")
	auth1 := fidoAuthCode(fidoProtocolOne, key, msg)
	auth2 := fidoAuthCode(fidoProtocolTwo, key, msg)
	if len(auth1) != 16 {
		t.Fatalf("protocol1 pinUvAuthParam 长度应为 16，实际 %d", len(auth1))
	}
	if len(auth2) != 32 {
		t.Fatalf("protocol2 pinUvAuthParam 长度应为 32，实际 %d", len(auth2))
	}
	if !bytes.Equal(auth1, fidoCTAPTestAuthCode(fidoProtocolOne, key, msg)) {
		t.Fatal("protocol1 应使用 HMAC-SHA-256 截断 16 字节")
	}
	if !bytes.Equal(auth2, fidoCTAPTestAuthCode(fidoProtocolTwo, key, msg)) {
		t.Fatal("protocol2 应返回完整 HMAC-SHA-256")
	}
}

// Windows 11 webauthn 在 protocol 2 下：pinHashEnc = 16 字节随机 IV + 16 字节密文，
// newPinEnc = 16 字节随机 IV + 64 字节密文（PIN 以 0x00 补齐到 64 字节）。
func TestFidoCTAPClientPINProtocol2WireFormat(t *testing.T) {
	for _, protocol := range []int{fidoProtocolTwo, fidoProtocolOne} {
		t.Run(protocolName(protocol), func(t *testing.T) {
			pin := newFidoPinProtocol()
			recorder := fidoCTAPTestNewVerifier()
			verifier := recorder.build()
			platform := fidoCTAPTestAgreement(t, pin, verifier, protocol)

			pinHashEnc := platform.pinHashEnc(t, "12345678")
			wantHashLen := 16
			if protocol == fidoProtocolTwo {
				wantHashLen = 32 // IV(16) + 密文(16)
			}
			if len(pinHashEnc) != wantHashLen {
				t.Fatalf("pinHashEnc 长度 = %d，期望 %d", len(pinHashEnc), wantHashLen)
			}
			if protocol == fidoProtocolTwo && bytes.Equal(pinHashEnc[:16], make([]byte, 16)) {
				t.Fatal("protocol2 pinHashEnc 应以随机 IV 开头，不能是零 IV")
			}

			newPinEnc := platform.newPinEnc(t, "12345678")
			wantNewLen := 64
			if protocol == fidoProtocolTwo {
				wantNewLen = 80 // IV(16) + 64
			}
			if len(newPinEnc) != wantNewLen {
				t.Fatalf("newPinEnc 长度 = %d，期望 %d", len(newPinEnc), wantNewLen)
			}

			// Windows 的 getPinToken 不带 pinAuth，也必须能按 pinHashEnc 校验。
			raw, err := fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINGetToken,
				3: platform.cose,
				6: pinHashEnc,
			}), pin, verifier)
			if err != nil {
				t.Fatalf("getPinToken 失败: %v", err)
			}
			response := fidoCTAPTestDecode(t, raw)
			encryptedValue, _ := fidoMapGet(response, 2)
			encrypted, _ := fidoCTAPAsBytes(encryptedValue)
			wantTokenLen := 32
			if protocol == fidoProtocolTwo {
				wantTokenLen = 48 // IV(16) + 32
			}
			if len(encrypted) != wantTokenLen {
				t.Fatalf("pinToken 密文长度 = %d，期望 %d", len(encrypted), wantTokenLen)
			}
			token := platform.decrypt(t, encrypted)
			if !bytes.Equal(token, pin.pinTokenValue()) {
				t.Fatal("pinToken 解密结果不一致")
			}
			got := recorder.tokens[len(recorder.tokens)-1]
			if !bytes.Equal(got, fidoPinDigest("12345678")) {
				t.Fatalf("摘要不正确: %x", got)
			}

			// pinAuth 长度/算法不匹配必须返回 PIN_AUTH_INVALID。
			platform = fidoCTAPTestAgreement(t, pin, verifier, protocol)
			pinHashEnc = platform.pinHashEnc(t, "12345678")
			badLen := 16
			if protocol == fidoProtocolTwo {
				badLen = 32
			}
			_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINGetToken,
				3: platform.cose,
				4: make([]byte, badLen),
				6: pinHashEnc,
			}), pin, verifier)
			fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)

			// setPIN：pinAuth 校验覆盖 newPinEnc；明文按 0x00 补齐到 64 字节。
			platform = fidoCTAPTestAgreement(t, pin, verifier, protocol)
			newPinEnc = platform.newPinEnc(t, "87654321")
			raw, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINSetPIN,
				3: platform.cose,
				4: platform.auth(newPinEnc),
				5: newPinEnc,
			}), pin, verifier)
			if err != nil {
				t.Fatalf("setPIN 失败: %v", err)
			}
			if len(recorder.setPINs) != 1 || recorder.setPINs[0] != "87654321" {
				t.Fatalf("setPIN 解析结果 = %v", recorder.setPINs)
			}
		})
	}
}

func protocolName(protocol int) string {
	if protocol == fidoProtocolOne {
		return "protocol1"
	}
	return "protocol2"
}

// pinAuth 未提供（Windows 的 getPinToken 请求不带 key 4）时必须仍按 pinHashEnc
// 校验 PIN；提供的 pinAuth 错误时必须返回 PIN_AUTH_INVALID。
func TestFidoCTAPClientPINWithoutPinAuth(t *testing.T) {
	pin := newFidoPinProtocol()
	recorder := fidoCTAPTestNewVerifier()
	verifier := recorder.build()
	platform := fidoCTAPTestAgreement(t, pin, verifier, fidoProtocolTwo)
	pinHashEnc := platform.pinHashEnc(t, "12345678")
	if _, err := fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
		1: fidoProtocolTwo,
		2: fidoCTAPClientPINGetToken,
		3: platform.cose,
		6: pinHashEnc,
	}), pin, verifier); err != nil {
		t.Fatalf("不带 pinAuth 的 getPinToken 应成功: %v", err)
	}
	if len(recorder.tokens) != 1 || !bytes.Equal(recorder.tokens[0], fidoPinDigest("12345678")) {
		t.Fatalf("摘要回调不正确: %x", recorder.tokens)
	}

	platform = fidoCTAPTestAgreement(t, pin, verifier, fidoProtocolTwo)
	pinHashEnc = platform.pinHashEnc(t, "12345678")
	_, err := fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
		1: fidoProtocolTwo,
		2: fidoCTAPClientPINGetToken,
		3: platform.cose,
		4: make([]byte, 32),
		6: pinHashEnc,
	}), pin, verifier)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)
}

func TestFidoCTAPClientPINSetPINPolicyAndPadding(t *testing.T) {
	pin := newFidoPinProtocol()
	recorder := fidoCTAPTestNewVerifier()
	verifier := recorder.build()

	// 少于 4 个字符、超过 63 字节都应返回 PIN_POLICY_VIOLATION。
	for _, text := range []string{"123", string(bytes.Repeat([]byte("a"), 64))} {
		platform := fidoCTAPTestAgreement(t, pin, verifier, fidoProtocolTwo)
		enc := platform.newPinEnc(t, text)
		_, err := fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
			1: fidoProtocolTwo,
			2: fidoCTAPClientPINSetPIN,
			3: platform.cose,
			4: platform.auth(enc),
			5: enc,
		}), pin, verifier)
		fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINPolicyViolation)
	}

	// 合法 PIN：确认 0x00 补齐与随机 IV 都被正确还原。
	platform := fidoCTAPTestAgreement(t, pin, verifier, fidoProtocolTwo)
	enc := platform.newPinEnc(t, "abcd")
	if len(enc) != 16+64 {
		t.Fatalf("newPinEnc 长度 = %d", len(enc))
	}
	if _, err := fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
		1: fidoProtocolTwo,
		2: fidoCTAPClientPINSetPIN,
		3: platform.cose,
		4: platform.auth(enc),
		5: enc,
	}), pin, verifier); err != nil {
		t.Fatalf("合法 PIN setPIN 失败: %v", err)
	}
	if len(recorder.setPINs) != 1 || recorder.setPINs[0] != "abcd" {
		t.Fatalf("PIN 解析结果 = %v", recorder.setPINs)
	}

	// protocol 2 随机 IV 不能被误当成密文：同一明文两次加密结果必须不同。
	first := platform.newPinEnc(t, "abcd")
	second := platform.newPinEnc(t, "abcd")
	if bytes.Equal(first, second) {
		t.Fatal("protocol2 每次加密应使用不同随机 IV")
	}
}

func TestFidoCTAPClientPINTokenPermissions(t *testing.T) {
	pin := newFidoPinProtocol()
	pin.protocol = fidoProtocolTwo
	pin.pinToken = bytes.Repeat([]byte{0x5A}, 32)
	pin.pinPerms = fidoPermissionGA
	hash := []byte("clientDataHash")
	params := map[any]any{
		fidoCTAPMCPinUvAuthParam:    fidoAuthCode(fidoProtocolTwo, pin.pinToken, hash),
		fidoCTAPMCPinUvAuthProtocol: fidoProtocolTwo,
	}
	// 只有 GA 权限时 MC 必须被拒。
	err := fidoCTAPRequireUV(params, pin, fidoCTAPPINModeClient, hash,
		fidoCTAPMCPinUvAuthParam, fidoCTAPMCPinUvAuthProtocol, false, fidoPermissionMC)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)
	// GA 权限允许 getAssertion。
	if err := fidoCTAPRequireUV(params, pin, fidoCTAPPINModeClient, hash,
		fidoCTAPMCPinUvAuthParam, fidoCTAPMCPinUvAuthProtocol, false, fidoPermissionGA); err != nil {
		t.Fatalf("GA 权限应通过: %v", err)
	}
}
