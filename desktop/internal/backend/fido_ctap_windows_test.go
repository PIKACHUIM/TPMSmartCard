package backend

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/big"
	"testing"
)

// --------------------------------------------------------------------------- //
// 测试辅助
// --------------------------------------------------------------------------- //

type fidoCTAPTestFakeBackend struct {
	entries       []*fidoCTAPCredential
	secrets       map[string][]byte
	addedMeta     []fidoCTAPCredentialMeta
	addedSecret   [][]byte
	lastMasterKey []byte

	findByIDErr error
	addErr      error
	findErr     error
	secretErr   error
	bumpErr     error
}

func (b *fidoCTAPTestFakeBackend) FindByCredentialID(credentialID []byte) (bool, error) {
	if b.findByIDErr != nil {
		return false, b.findByIDErr
	}
	for _, entry := range b.entries {
		if bytes.Equal(entry.Meta.CredentialID, credentialID) {
			return true, nil
		}
	}
	return false, nil
}

func (b *fidoCTAPTestFakeBackend) AddCredential(masterKey []byte, meta fidoCTAPCredentialMeta, secret []byte) error {
	if b.addErr != nil {
		return b.addErr
	}
	copied := meta
	copied.UserID = append([]byte(nil), meta.UserID...)
	copied.CredentialID = append([]byte(nil), meta.CredentialID...)
	copied.Transports = append([]string(nil), meta.Transports...)
	uuid := fmt.Sprintf("uuid-%d", len(b.entries)+1)
	b.entries = append(b.entries, &fidoCTAPCredential{UUID: uuid, Meta: copied})
	if b.secrets == nil {
		b.secrets = map[string][]byte{}
	}
	b.secrets[uuid] = append([]byte(nil), secret...)
	b.addedMeta = append(b.addedMeta, copied)
	b.addedSecret = append(b.addedSecret, append([]byte(nil), secret...))
	b.lastMasterKey = append([]byte(nil), masterKey...)
	return nil
}

func (b *fidoCTAPTestFakeBackend) FindForRP(rpID string, allowIDs [][]byte) ([]fidoCTAPCredential, error) {
	if b.findErr != nil {
		return nil, b.findErr
	}
	var out []fidoCTAPCredential
	if len(allowIDs) > 0 {
		for _, want := range allowIDs {
			for _, entry := range b.entries {
				if entry.Meta.RPID == rpID && bytes.Equal(entry.Meta.CredentialID, want) {
					out = append(out, *entry)
					break
				}
			}
		}
		return out, nil
	}
	for _, entry := range b.entries {
		if entry.Meta.RPID == rpID {
			out = append(out, *entry)
		}
	}
	return out, nil
}

func (b *fidoCTAPTestFakeBackend) GetSecret(masterKey []byte, uuid string) ([]byte, error) {
	if b.secretErr != nil {
		return nil, b.secretErr
	}
	secret, ok := b.secrets[uuid]
	if !ok {
		return nil, fmt.Errorf("凭据不存在: %s", uuid)
	}
	return append([]byte(nil), secret...), nil
}

func (b *fidoCTAPTestFakeBackend) BumpCounter(uuid string) (uint32, error) {
	if b.bumpErr != nil {
		return 0, b.bumpErr
	}
	for _, entry := range b.entries {
		if entry.UUID == uuid {
			entry.Meta.Counter++
			return entry.Meta.Counter, nil
		}
	}
	return 0, fmt.Errorf("凭据不存在: %s", uuid)
}

func fidoCTAPTestEncode(t *testing.T, m map[any]any) []byte {
	t.Helper()
	raw, err := fidoCBOREncode(m)
	if err != nil {
		t.Fatalf("CBOR 编码失败: %v", err)
	}
	return raw
}

func fidoCTAPTestDecode(t *testing.T, raw []byte) map[any]any {
	t.Helper()
	value, err := fidoCBORDecode(raw)
	if err != nil {
		t.Fatalf("CBOR 解码失败: %v", err)
	}
	m, ok := fidoMapAny(value)
	if !ok {
		t.Fatalf("解码结果不是 map: %T", value)
	}
	return m
}

func fidoCTAPTestExpectCode(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望 CTAP 错误 0x%02X，实际没有错误", want)
	}
	code, ok := fidoCTAPStatusCode(err)
	if !ok {
		t.Fatalf("期望 CTAP 错误 0x%02X，实际错误 %v", want, err)
	}
	if code != want {
		t.Fatalf("期望 CTAP 错误 0x%02X，实际 0x%02X（%v）", want, code, err)
	}
}

func fidoCTAPTestCloneMap(m map[any]any) map[any]any {
	out := make(map[any]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

type fidoCTAPTestVerifier struct {
	retriesState fidoCTAPPinVerifyState
	setPINState  fidoCTAPPinVerifyState
	tokenState   fidoCTAPPinVerifyState
	setPINs      []string
	tokens       [][]byte
}

func fidoCTAPTestNewVerifier() *fidoCTAPTestVerifier {
	ok := fidoCTAPPinVerifyState{Status: "ok", Retries: 8}
	return &fidoCTAPTestVerifier{
		retriesState: ok,
		setPINState:  ok,
		tokenState:   ok,
	}
}

func (v *fidoCTAPTestVerifier) build() *fidoCTAPPinVerifier {
	return &fidoCTAPPinVerifier{
		Retries: func() fidoCTAPPinVerifyState { return v.retriesState },
		SetPIN: func(pin string) fidoCTAPPinVerifyState {
			v.setPINs = append(v.setPINs, pin)
			return v.setPINState
		},
		Token: func(digest []byte) fidoCTAPPinVerifyState {
			v.tokens = append(v.tokens, append([]byte(nil), digest...))
			return v.tokenState
		},
	}
}

type fidoCTAPTestPlatform struct {
	protocol   int
	privateKey *ecdh.PrivateKey
	aesKey     []byte
	hmacKey    []byte
	cose       map[any]any
}

func fidoCTAPTestNewPlatform(t *testing.T, protocol int, deviceKey any) *fidoCTAPTestPlatform {
	t.Helper()
	privateKey, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成平台临时密钥失败: %v", err)
	}
	public := privateKey.PublicKey().Bytes()
	if len(public) != 65 || public[0] != 4 {
		t.Fatalf("平台公钥格式异常: %d 字节", len(public))
	}
	cose := map[any]any{
		1:  2,
		3:  fidoAlgECDHESHKDF256,
		-1: 1,
		-2: append([]byte(nil), public[1:33]...),
		-3: append([]byte(nil), public[33:65]...),
	}
	deviceMap, ok := fidoMapAny(deviceKey)
	if !ok {
		t.Fatalf("设备 keyAgreement 不是 map: %T", deviceKey)
	}
	rawX, _ := fidoMapGet(deviceMap, -2)
	rawY, _ := fidoMapGet(deviceMap, -3)
	deviceX, okX := fidoCTAPAsBytes(rawX)
	deviceY, okY := fidoCTAPAsBytes(rawY)
	if !okX || !okY || len(deviceX) != 32 || len(deviceY) != 32 {
		t.Fatalf("设备公钥坐标异常: x=%d y=%d", len(deviceX), len(deviceY))
	}
	uncompressed := make([]byte, 65)
	uncompressed[0] = 4
	copy(uncompressed[1:33], deviceX)
	copy(uncompressed[33:65], deviceY)
	devicePublic, err := ecdh.P256().NewPublicKey(uncompressed)
	if err != nil {
		t.Fatalf("设备公钥无效: %v", err)
	}
	shared, err := privateKey.ECDH(devicePublic)
	if err != nil {
		t.Fatalf("ECDH 失败: %v", err)
	}
	aesKey, hmacKey, err := fidoDeriveKeys(protocol, shared)
	if err != nil {
		t.Fatalf("派生密钥失败: %v", err)
	}
	return &fidoCTAPTestPlatform{
		protocol:   protocol,
		privateKey: privateKey,
		aesKey:     aesKey,
		hmacKey:    hmacKey,
		cose:       cose,
	}
}

func fidoCTAPTestAESCBC(t *testing.T, key, iv, data []byte, encrypt bool) []byte {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatalf("AES 初始化失败: %v", err)
	}
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		t.Fatalf("AES 数据长度错误: %d", len(data))
	}
	out := make([]byte, len(data))
	if encrypt {
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, data)
	} else {
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
	}
	return out
}

// fidoCTAPTestAuthCode 按 CTAP2.1 规范独立实现 pinUvAuthParam：
// protocol 1 取 HMAC-SHA-256 前 16 字节，protocol 2 取完整 32 字节。
func fidoCTAPTestAuthCode(protocol int, key, message []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(message)
	sum := mac.Sum(nil)
	if protocol == fidoProtocolOne {
		return sum[:16]
	}
	return sum
}

// encrypt 模拟平台侧 CTAP2 加密：protocol 2 使用随机 IV 并前置于密文，
// protocol 1 使用零 IV；明文必须是整块。
func (p *fidoCTAPTestPlatform) encrypt(t *testing.T, data []byte) []byte {
	t.Helper()
	if p.protocol == fidoProtocolTwo {
		iv := make([]byte, aes.BlockSize)
		if _, err := rand.Read(iv); err != nil {
			t.Fatalf("生成 IV 失败: %v", err)
		}
		ciphertext := fidoCTAPTestAESCBC(t, p.aesKey, iv, data, true)
		return append(iv, ciphertext...)
	}
	return fidoCTAPTestAESCBC(t, p.aesKey, make([]byte, aes.BlockSize), data, true)
}

func (p *fidoCTAPTestPlatform) decrypt(t *testing.T, data []byte) []byte {
	t.Helper()
	if p.protocol == fidoProtocolTwo {
		if len(data) < 2*aes.BlockSize {
			t.Fatalf("protocol 2 密文缺少随机 IV: %d 字节", len(data))
		}
		return fidoCTAPTestAESCBC(t, p.aesKey, data[:aes.BlockSize], data[aes.BlockSize:], false)
	}
	return fidoCTAPTestAESCBC(t, p.aesKey, make([]byte, aes.BlockSize), data, false)
}

func (p *fidoCTAPTestPlatform) pinHashEnc(t *testing.T, pin string) []byte {
	t.Helper()
	return p.encrypt(t, fidoPinDigest(pin))
}

func (p *fidoCTAPTestPlatform) newPinEnc(t *testing.T, pin string) []byte {
	t.Helper()
	padded := make([]byte, fidoNewPinPaddedBytes)
	copy(padded, []byte(pin))
	return p.encrypt(t, padded)
}

func (p *fidoCTAPTestPlatform) auth(message []byte) []byte {
	return fidoCTAPTestAuthCode(p.protocol, p.hmacKey, message)
}

func fidoCTAPTestAgreement(t *testing.T, pin *fidoPinProtocol, verifier *fidoCTAPPinVerifier, protocol int) *fidoCTAPTestPlatform {
	t.Helper()
	raw, err := fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
		1: protocol,
		2: fidoCTAPClientPINGetKeyAgreement,
	}), pin, verifier)
	if err != nil {
		t.Fatalf("getKeyAgreement 失败: %v", err)
	}
	response := fidoCTAPTestDecode(t, raw)
	deviceKey, ok := fidoMapGet(response, 1)
	if !ok {
		t.Fatalf("getKeyAgreement 响应缺少 1 键")
	}
	return fidoCTAPTestNewPlatform(t, protocol, deviceKey)
}

func fidoCTAPTestIssueToken(t *testing.T, pin *fidoPinProtocol, verifier *fidoCTAPPinVerifier, protocol int, pinText string) []byte {
	t.Helper()
	platform := fidoCTAPTestAgreement(t, pin, verifier, protocol)
	pinHashEnc := platform.pinHashEnc(t, pinText)
	raw, err := fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
		1: protocol,
		2: fidoCTAPClientPINGetToken,
		3: platform.cose,
		4: platform.auth(pinHashEnc),
		6: pinHashEnc,
	}), pin, verifier)
	if err != nil {
		t.Fatalf("getPINToken 失败: %v", err)
	}
	response := fidoCTAPTestDecode(t, raw)
	encryptedValue, ok := fidoMapGet(response, 2)
	if !ok {
		t.Fatalf("getPINToken 响应缺少 2 键")
	}
	encrypted, ok := fidoCTAPAsBytes(encryptedValue)
	if !ok {
		t.Fatalf("pinToken 类型不正确: %T", encryptedValue)
	}
	token := platform.decrypt(t, encrypted)
	if len(token) != fidoTokenLength {
		t.Fatalf("pinToken 长度不正确: %d", len(token))
	}
	return token
}

func fidoCTAPTestIssueTokenWithPerms(t *testing.T, pin *fidoPinProtocol, verifier *fidoCTAPPinVerifier, protocol int, pinText string, permissions byte, rpID string) []byte {
	t.Helper()
	platform := fidoCTAPTestAgreement(t, pin, verifier, protocol)
	pinHashEnc := platform.pinHashEnc(t, pinText)
	params := map[any]any{
		1: protocol,
		2: fidoCTAPClientPINGetTokenWithPerms,
		3: platform.cose,
		4: platform.auth(pinHashEnc),
		6: pinHashEnc,
		9: int(permissions),
	}
	if rpID != "" {
		params[0x0A] = rpID
	}
	raw, err := fidoCTAPClientPIN(fidoCTAPTestEncode(t, params), pin, verifier)
	if err != nil {
		t.Fatalf("getPinUvAuthTokenUsingPinWithPermissions 失败: %v", err)
	}
	response := fidoCTAPTestDecode(t, raw)
	encryptedValue, ok := fidoMapGet(response, 2)
	if !ok {
		t.Fatalf("带权限 token 响应缺少 2 键")
	}
	encrypted, ok := fidoCTAPAsBytes(encryptedValue)
	if !ok {
		t.Fatalf("带权限 token 类型不正确: %T", encryptedValue)
	}
	token := platform.decrypt(t, encrypted)
	if len(token) != fidoTokenLength || !bytes.Equal(token, pin.pinTokenValue()) {
		t.Fatalf("带权限 token 解密结果不一致")
	}
	return token
}

func fidoCTAPTestMakeCredParams(clientDataHash []byte, rpID, rpName string, userID []byte, rk bool) map[any]any {
	rp := map[any]any{"id": rpID}
	if rpName != "" {
		rp["name"] = rpName
	}
	return map[any]any{
		1: clientDataHash,
		2: rp,
		3: map[any]any{"id": userID, "name": "alice", "displayName": "Alice"},
		4: []any{map[any]any{"type": "public-key", "alg": fidoCTAPAlgorithmES256}},
		7: map[any]any{"rk": rk},
	}
}

func fidoCTAPTestParseAttestation(t *testing.T, raw []byte) (credID []byte, cose map[any]any, authData []byte) {
	t.Helper()
	attestation := fidoCTAPTestDecode(t, raw)
	formatValue, _ := fidoMapGet(attestation, 1)
	if fidoCTAPAsString(formatValue) != "none" {
		t.Fatalf("fmt 应为 none，实际 %v", formatValue)
	}
	rawAuthData, _ := fidoMapGet(attestation, 2)
	authData, ok := fidoCTAPAsBytes(rawAuthData)
	if !ok || len(authData) < 37+16+2 {
		t.Fatalf("authData 无效: %d 字节", len(authData))
	}
	rawStmt, ok := fidoMapGet(attestation, 3)
	if !ok {
		t.Fatalf("响应缺少 attStmt")
	}
	stmt, ok := fidoMapAny(rawStmt)
	if !ok || len(stmt) != 0 {
		t.Fatalf("attStmt 应为空 map，实际 %v", rawStmt)
	}
	credLen := int(binary.BigEndian.Uint16(authData[53:55]))
	start := 55
	end := start + credLen
	if len(authData) < end {
		t.Fatalf("authData 的 credentialId 截断")
	}
	credID = append([]byte(nil), authData[start:end]...)
	value, err := fidoCBORDecode(authData[end:])
	if err != nil {
		t.Fatalf("COSE_Key 解码失败: %v", err)
	}
	cose, ok = fidoMapAny(value)
	if !ok {
		t.Fatalf("COSE_Key 不是 map")
	}
	return credID, cose, authData
}

func fidoCTAPTestVerifyAssertion(t *testing.T, assertion map[any]any, cose map[any]any, clientDataHash []byte, rpID string) (authData []byte) {
	t.Helper()
	rawAuthData, _ := fidoMapGet(assertion, 2)
	authData, ok := fidoCTAPAsBytes(rawAuthData)
	if !ok || len(authData) < 37 {
		t.Fatalf("断言 authData 无效")
	}
	expectedRP := sha256.Sum256([]byte(rpID))
	if !bytes.Equal(authData[:32], expectedRP[:]) {
		t.Fatalf("rpIdHash 不一致")
	}
	if authData[32] != fidoCTAPFlagUP|fidoCTAPFlagUV {
		t.Fatalf("断言 flags 应为 0x05，实际 0x%02X", authData[32])
	}
	rawSig, _ := fidoMapGet(assertion, 3)
	signature, ok := fidoCTAPAsBytes(rawSig)
	if !ok {
		t.Fatalf("签名类型不正确")
	}
	rawX, _ := fidoMapGet(cose, -2)
	rawY, _ := fidoMapGet(cose, -3)
	xBytes, _ := fidoCTAPAsBytes(rawX)
	yBytes, _ := fidoCTAPAsBytes(rawY)
	publicKey := &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(xBytes),
		Y:     new(big.Int).SetBytes(yBytes),
	}
	signed := make([]byte, 0, len(authData)+len(clientDataHash))
	signed = append(signed, authData...)
	signed = append(signed, clientDataHash...)
	digest := sha256.Sum256(signed)
	if !ecdsa.VerifyASN1(publicKey, digest[:], signature) {
		t.Fatalf("断言签名验签失败")
	}
	return authData
}

func fidoCTAPTestCreateCredential(t *testing.T, backend *fidoCTAPTestFakeBackend, masterKey []byte, rpID string, userID []byte) ([]byte, map[any]any) {
	t.Helper()
	session := &fidoCTAPSession{
		Backend:   backend,
		MasterKey: masterKey,
		PinMode:   fidoCTAPPINModeBuiltin,
	}
	challenge := sha256.Sum256([]byte("challenge"))
	params := fidoCTAPTestMakeCredParams(challenge[:], rpID, "Example", userID, true)
	raw, err := session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, params))
	if err != nil {
		t.Fatalf("注册凭据失败: %v", err)
	}
	credID, cose, _ := fidoCTAPTestParseAttestation(t, raw)
	return credID, cose
}

// --------------------------------------------------------------------------- //
// 测试用例
// --------------------------------------------------------------------------- //

func TestFidoCTAPCBORMessageCodec(t *testing.T) {
	params := map[any]any{
		1: []byte{1, 2, 3},
		2: "example.com",
		3: map[any]any{"rk": true},
	}
	raw, err := fidoCTAPEncodeRequest(fidoCTAPCommandMakeCredential, params)
	if err != nil {
		t.Fatalf("编码请求失败: %v", err)
	}
	if len(raw) < 2 || raw[0] != fidoCTAPCommandMakeCredential {
		t.Fatalf("请求首字节应为命令码: %x", raw)
	}
	command, body, err := fidoCTAPParseRequest(raw)
	if err != nil {
		t.Fatalf("解析请求失败: %v", err)
	}
	if command != fidoCTAPCommandMakeCredential {
		t.Fatalf("命令码 = 0x%02X", command)
	}
	decoded := fidoCTAPTestDecode(t, body)
	value, _ := fidoMapGet(decoded, 2)
	if fidoCTAPAsString(value) != "example.com" {
		t.Fatalf("参数 2 = %v", value)
	}

	onlyCommand, err := fidoCTAPEncodeRequest(fidoCTAPCommandGetInfo, nil)
	if err != nil || len(onlyCommand) != 1 || onlyCommand[0] != fidoCTAPCommandGetInfo {
		t.Fatalf("空参数请求编码异常: %x, %v", onlyCommand, err)
	}

	if _, _, err := fidoCTAPParseRequest(nil); err == nil {
		t.Fatalf("空请求应报错")
	} else {
		fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidCommand)
	}

	empty, err := fidoCTAPDecodeParams(nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("空参数应解码为空 map: %v, %v", empty, err)
	}

	if _, err := fidoCTAPDecodeParams([]byte{0xFF}); err == nil {
		t.Fatalf("非法 CBOR 应报错")
	} else {
		fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)
	}

	if _, err := fidoCTAPDecodeParams([]byte{0xA1, 0x01}); err == nil {
		t.Fatalf("截断 CBOR 应报错")
	} else {
		fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)
	}

	notMap, err := fidoCBOREncode("hello")
	if err != nil {
		t.Fatalf("编码字符串失败: %v", err)
	}
	if _, err := fidoCTAPDecodeParams(notMap); err == nil {
		t.Fatalf("非 map 参数应报错")
	} else {
		fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)
	}

	message := fidoCTAPEncodeMessage(fidoCTAPStatusOK, []byte{0xA0})
	if !bytes.Equal(message, []byte{0x00, 0xA0}) {
		t.Fatalf("响应帧编码异常: %x", message)
	}
}

func TestFidoCTAPGetInfo(t *testing.T) {
	raw, err := fidoCTAPGetInfo("")
	if err != nil {
		t.Fatalf("GetInfo(clientPIN) 失败: %v", err)
	}
	info := fidoCTAPTestDecode(t, raw)

	versionsValue, _ := fidoMapGet(info, 1)
	versions, _ := versionsValue.([]any)
	if len(versions) != 2 || fidoCTAPAsString(versions[0]) != "FIDO_2_0" || fidoCTAPAsString(versions[1]) != "FIDO_2_1" {
		t.Fatalf("versions = %v", versionsValue)
	}
	aaguidValue, _ := fidoMapGet(info, 3)
	aaguid, ok := fidoCTAPAsBytes(aaguidValue)
	if !ok || !bytes.Equal(aaguid, []byte(fidoCTAPAAGUID)) || len(aaguid) != 16 {
		t.Fatalf("aaguid = %x", aaguid)
	}
	capabilitiesValue, _ := fidoMapGet(info, 4)
	capabilities, ok := fidoMapAny(capabilitiesValue)
	if !ok {
		t.Fatalf("capabilities 不是 map")
	}
	checks := map[string]bool{"rk": true, "up": true, "uv": false, "plat": false, "clientPin": true, "pinUvAuthToken": true}
	for key, want := range checks {
		value, present := fidoMapGet(capabilities, key)
		if !present {
			t.Fatalf("capabilities 缺少 %s", key)
		}
		got, ok := value.(bool)
		if !ok || got != want {
			t.Fatalf("capabilities[%s] = %v，期望 %v", key, value, want)
		}
	}
	maxMsgValue, _ := fidoMapGet(info, 5)
	if maxMsg, _ := fidoAsInt(maxMsgValue); maxMsg != fidoCTAPMaxMessageSize {
		t.Fatalf("maxMsgSize = %v", maxMsgValue)
	}
	protocolsValue, present := fidoMapGet(info, 6)
	if !present {
		t.Fatalf("clientPIN 模式缺少 pinUvAuthProtocols")
	}
	protocolsList, _ := protocolsValue.([]any)
	if len(protocolsList) != 2 {
		t.Fatalf("pinUvAuthProtocols = %v", protocolsValue)
	}
	p0, _ := fidoAsInt(protocolsList[0])
	p1, _ := fidoAsInt(protocolsList[1])
	if p0 != fidoProtocolTwo || p1 != fidoProtocolOne {
		t.Fatalf("pinUvAuthProtocols = [%d %d]", p0, p1)
	}
	transportsValue, _ := fidoMapGet(info, 9)
	transports, _ := transportsValue.([]any)
	if len(transports) != 1 || fidoCTAPAsString(transports[0]) != "usb" {
		t.Fatalf("transports = %v", transportsValue)
	}
	algListValue, _ := fidoMapGet(info, 0x0A)
	algList, _ := algListValue.([]any)
	if len(algList) != 1 {
		t.Fatalf("algorithms = %v", algListValue)
	}
	algEntry, _ := fidoMapAny(algList[0])
	algTypeValue, _ := fidoMapGet(algEntry, "type")
	if fidoCTAPAsString(algTypeValue) != "public-key" {
		t.Fatalf("算法 type = %v", algTypeValue)
	}
	algValue, _ := fidoMapGet(algEntry, "alg")
	if alg, _ := fidoAsInt(algValue); alg != fidoCTAPAlgorithmES256 {
		t.Fatalf("算法 alg = %v", algValue)
	}

	builtinRaw, err := fidoCTAPGetInfo("builtin")
	if err != nil {
		t.Fatalf("GetInfo(builtin) 失败: %v", err)
	}
	builtinInfo := fidoCTAPTestDecode(t, builtinRaw)
	if _, present := fidoMapGet(builtinInfo, 6); present {
		t.Fatalf("builtin 模式不应声明 pinUvAuthProtocols")
	}
	builtinCapsValue, _ := fidoMapGet(builtinInfo, 4)
	builtinCaps, _ := fidoMapAny(builtinCapsValue)
	uvValue, _ := fidoMapGet(builtinCaps, "uv")
	clientPinValue, _ := fidoMapGet(builtinCaps, "clientPin")
	if uv, _ := uvValue.(bool); !uv {
		t.Fatalf("builtin 模式 uv 应为 true")
	}
	if clientPin, _ := clientPinValue.(bool); clientPin {
		t.Fatalf("builtin 模式 clientPin 应为 false")
	}
	if tokenValue, present := fidoMapGet(builtinCaps, "pinUvAuthToken"); present {
		if tokenSupported, _ := tokenValue.(bool); tokenSupported {
			t.Fatalf("builtin 模式不应声明 pinUvAuthToken")
		}
	}

	// ProcessMessage 的 GetInfo 响应帧：[0x00][CBOR]
	session := &fidoCTAPSession{}
	response := session.ProcessMessage([]byte{fidoCTAPCommandGetInfo})
	if len(response) < 2 || response[0] != fidoCTAPStatusOK {
		t.Fatalf("GetInfo 响应帧异常: %x", response)
	}
	wireInfo := fidoCTAPTestDecode(t, response[1:])
	if rawCaps, _ := fidoMapGet(wireInfo, 4); rawCaps == nil {
		t.Fatalf("GetInfo 响应帧缺少 capabilities")
	}
}

func TestFidoCTAPClientPINSubcommands(t *testing.T) {
	pin := newFidoPinProtocol()
	recorder := fidoCTAPTestNewVerifier()
	verifier := recorder.build()

	raw, err := fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{2: fidoCTAPClientPINGetRetries}), pin, verifier)
	if err != nil {
		t.Fatalf("getPinRetries 失败: %v", err)
	}
	response := fidoCTAPTestDecode(t, raw)
	retriesValue, _ := fidoMapGet(response, 3)
	if retries, _ := fidoAsInt(retriesValue); retries != 8 {
		t.Fatalf("retries = %v", retriesValue)
	}

	recorder.retriesState = fidoCTAPPinVerifyState{Status: "not_set"}
	_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{2: fidoCTAPClientPINGetRetries}), pin, verifier)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINNotSet)

	recorder.retriesState = fidoCTAPPinVerifyState{Status: "locked"}
	_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{2: fidoCTAPClientPINGetRetries}), pin, verifier)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINBlocked)
	recorder.retriesState = fidoCTAPPinVerifyState{Status: "ok", Retries: 8}

	_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{2: fidoCTAPClientPINChangePIN}), pin, verifier)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusNotAllowed)

	for _, sub := range []int{fidoCTAPClientPINGetTokenUV, fidoCTAPClientPINGetUVRetries} {
		_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{2: sub}), pin, verifier)
		fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidSubcommand)
	}
	_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{2: 0x7F}), pin, verifier)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidSubcommand)

	_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{1: 2}), pin, verifier)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)

	_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{2: fidoCTAPClientPINGetRetries}), nil, verifier)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusOther)

	_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{2: fidoCTAPClientPINGetRetries}), pin, nil)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINNotSet)

	_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
		1: 3,
		2: fidoCTAPClientPINGetKeyAgreement,
	}), pin, verifier)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)

	_, err = fidoCTAPClientPIN([]byte{0xFF}, pin, verifier)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)
}

func TestFidoCTAPClientPINProtocolFlows(t *testing.T) {
	for _, protocol := range []int{fidoProtocolTwo, fidoProtocolOne} {
		t.Run(fmt.Sprintf("protocol%d", protocol), func(t *testing.T) {
			pin := newFidoPinProtocol()
			recorder := fidoCTAPTestNewVerifier()
			verifier := recorder.build()

			// getKeyAgreement：验证返回的 COSE_Key 结构
			raw, err := fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINGetKeyAgreement,
			}), pin, verifier)
			if err != nil {
				t.Fatalf("getKeyAgreement 失败: %v", err)
			}
			agreement := fidoCTAPTestDecode(t, raw)
			deviceKeyValue, ok := fidoMapGet(agreement, 1)
			if !ok {
				t.Fatalf("响应缺少 keyAgreement")
			}
			deviceKey, ok := fidoMapAny(deviceKeyValue)
			if !ok {
				t.Fatalf("keyAgreement 不是 map")
			}
			ktyValue, _ := fidoMapGet(deviceKey, 1)
			algValue, _ := fidoMapGet(deviceKey, 3)
			crvValue, _ := fidoMapGet(deviceKey, -1)
			if v, _ := fidoAsInt(ktyValue); v != 2 {
				t.Fatalf("kty = %v", ktyValue)
			}
			if v, _ := fidoAsInt(algValue); v != fidoAlgECDHESHKDF256 {
				t.Fatalf("alg = %v", algValue)
			}
			if v, _ := fidoAsInt(crvValue); v != 1 {
				t.Fatalf("crv = %v", crvValue)
			}
			for _, coordKey := range []int{-2, -3} {
				coordValue, _ := fidoMapGet(deviceKey, coordKey)
				coord, ok := fidoCTAPAsBytes(coordValue)
				if !ok || len(coord) != 32 {
					t.Fatalf("坐标 %d 长度异常: %d", coordKey, len(coord))
				}
			}

			// setPIN：平台侧加密 PIN 并校验 pinAuth
			platform := fidoCTAPTestNewPlatform(t, protocol, deviceKeyValue)
			newPinEnc := platform.newPinEnc(t, "12345678")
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
			setResult := fidoCTAPTestDecode(t, raw)
			if len(setResult) != 0 {
				t.Fatalf("setPIN 响应应为空 map: %v", setResult)
			}
			if len(recorder.setPINs) != 1 || recorder.setPINs[0] != "12345678" {
				t.Fatalf("回调收到的 PIN = %v", recorder.setPINs)
			}

			// setPIN：错误的 pinAuth 必须被拒
			platform = fidoCTAPTestAgreement(t, pin, verifier, protocol)
			newPinEnc = platform.newPinEnc(t, "87654321")
			_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINSetPIN,
				3: platform.cose,
				4: make([]byte, 16),
				5: newPinEnc,
			}), pin, verifier)
			fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)
			if len(recorder.setPINs) != 1 {
				t.Fatalf("pinAuth 错误时不应调用设置回调")
			}

			// setPIN：少于 4 个字符触发策略错误
			platform = fidoCTAPTestAgreement(t, pin, verifier, protocol)
			shortEnc := platform.newPinEnc(t, "123")
			_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINSetPIN,
				3: platform.cose,
				4: platform.auth(shortEnc),
				5: shortEnc,
			}), pin, verifier)
			fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINPolicyViolation)

			// setPIN：缺少 keyAgreement / newPinEnc
			_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINSetPIN,
				3: platform.cose,
			}), pin, verifier)
			fidoCTAPTestExpectCode(t, err, fidoCTAPStatusMissingParameter)

			// setPIN：非法 keyAgreement
			_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINSetPIN,
				3: "bad",
				5: shortEnc,
			}), pin, verifier)
			fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)

			// getPINToken：错误的 pinAuth 必须被拒
			platform = fidoCTAPTestAgreement(t, pin, verifier, protocol)
			pinHashEnc := platform.pinHashEnc(t, "12345678")
			_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINGetToken,
				3: platform.cose,
				4: make([]byte, 16),
				6: pinHashEnc,
			}), pin, verifier)
			fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)

			// getPINToken：缺少 pinHashEnc
			_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINGetToken,
				3: platform.cose,
			}), pin, verifier)
			fidoCTAPTestExpectCode(t, err, fidoCTAPStatusMissingParameter)

			// getPINToken：回调返回 wrong / locked / not_set
			recorder.tokenState = fidoCTAPPinVerifyState{Status: "wrong", Message: "PIN 不正确"}
			platform = fidoCTAPTestAgreement(t, pin, verifier, protocol)
			pinHashEnc = platform.pinHashEnc(t, "12345678")
			_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINGetToken,
				3: platform.cose,
				4: platform.auth(pinHashEnc),
				6: pinHashEnc,
			}), pin, verifier)
			fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINInvalid)

			recorder.tokenState = fidoCTAPPinVerifyState{Status: "locked"}
			platform = fidoCTAPTestAgreement(t, pin, verifier, protocol)
			pinHashEnc = platform.pinHashEnc(t, "12345678")
			_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINGetToken,
				3: platform.cose,
				4: platform.auth(pinHashEnc),
				6: pinHashEnc,
			}), pin, verifier)
			fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINBlocked)

			recorder.tokenState = fidoCTAPPinVerifyState{Status: "not_set"}
			platform = fidoCTAPTestAgreement(t, pin, verifier, protocol)
			pinHashEnc = platform.pinHashEnc(t, "12345678")
			_, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINGetToken,
				3: platform.cose,
				4: platform.auth(pinHashEnc),
				6: pinHashEnc,
			}), pin, verifier)
			fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINNotSet)
			recorder.tokenState = fidoCTAPPinVerifyState{Status: "ok", Retries: 8}

			// getPINToken：正常流程，平台解密出的 token 与设备 pinToken 一致
			token := fidoCTAPTestIssueToken(t, pin, verifier, protocol, "12345678")
			if !bytes.Equal(token, pin.pinTokenValue()) {
				t.Fatalf("平台解出的 pinToken 与设备不一致")
			}
			if len(recorder.tokens) == 0 || !bytes.Equal(recorder.tokens[len(recorder.tokens)-1], fidoPinDigest("12345678")) {
				t.Fatalf("token 回调收到的摘要不正确")
			}

			// getPINUvAuthTokenUsingPinWithPermissions（0x09）走同一流程
			platform = fidoCTAPTestAgreement(t, pin, verifier, protocol)
			pinHashEnc = platform.pinHashEnc(t, "12345678")
			raw, err = fidoCTAPClientPIN(fidoCTAPTestEncode(t, map[any]any{
				1: protocol,
				2: fidoCTAPClientPINGetTokenWithPerms,
				3: platform.cose,
				4: platform.auth(pinHashEnc),
				6: pinHashEnc,
				9: int(fidoPermissionAll),
			}), pin, verifier)
			if err != nil {
				t.Fatalf("getPINUvAuthTokenUsingPinWithPermissions 失败: %v", err)
			}
			tokenResponse := fidoCTAPTestDecode(t, raw)
			encryptedValue, _ := fidoMapGet(tokenResponse, 2)
			encrypted, _ := fidoCTAPAsBytes(encryptedValue)
			if !bytes.Equal(platform.decrypt(t, encrypted), pin.pinTokenValue()) {
				t.Fatalf("带权限 token 解密结果不一致")
			}
		})
	}
}

func TestFidoCTAPMakeCredentialUsesWindowsSpecPinAuthKeys(t *testing.T) {
	backend := &fidoCTAPTestFakeBackend{}
	masterKey := bytes.Repeat([]byte{0x33}, 32)
	pin := newFidoPinProtocol()
	verifier := fidoCTAPTestNewVerifier().build()
	session := &fidoCTAPSession{
		Backend:     backend,
		MasterKey:   masterKey,
		Pin:         pin,
		PinMode:     fidoCTAPPINModeClient,
		PinVerifier: verifier,
	}
	challenge := sha256.Sum256([]byte("windows-native-pin"))
	clientDataHash := challenge[:]
	token := fidoCTAPTestIssueToken(t, pin, verifier, fidoProtocolTwo, "12345678")

	// 按 Windows 实际发送的请求：字面键 0x08 = pinUvAuthParam，0x09 = pinUvAuthProtocol。
	// 回归旧 bug：把 0x09/0x0A 当参数键会导致 0x33「pinUvAuthParam 格式不正确」。
	params := fidoCTAPTestMakeCredParams(clientDataHash, "www.token2.com", "TOKEN2 FIDO2 Demo",
		[]byte("token2_user_03bb7bec"), true)
	params[8] = fidoCTAPTestAuthCode(fidoProtocolTwo, token, clientDataHash)
	params[9] = fidoProtocolTwo
	raw, err := session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, params))
	if err != nil {
		t.Fatalf("规范键位的 makeCredential 失败: %v", err)
	}
	credID, _, _ := fidoCTAPTestParseAttestation(t, raw)
	if len(credID) != 32 {
		t.Fatalf("credentialId 长度 = %d", len(credID))
	}
	if len(backend.addedMeta) != 1 {
		t.Fatalf("凭据写入数量 = %d", len(backend.addedMeta))
	}

	// 旧的错误键位（0x09 放 HMAC、0x0A 放协议号）不能再被接受为 PIN 认证。
	oldParams := fidoCTAPTestMakeCredParams(clientDataHash, "old.example", "Old",
		[]byte("old-user"), true)
	oldParams[9] = fidoCTAPTestAuthCode(fidoProtocolTwo, token, clientDataHash)
	oldParams[10] = fidoProtocolTwo
	_, err = session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, oldParams))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINRequired)
}

func TestFidoCTAPClientPINAuthForCredentialCommands(t *testing.T) {
	backend := &fidoCTAPTestFakeBackend{}
	masterKey := bytes.Repeat([]byte{0x22}, 32)
	pin := newFidoPinProtocol()
	recorder := fidoCTAPTestNewVerifier()
	verifier := recorder.build()
	session := &fidoCTAPSession{
		Backend:     backend,
		MasterKey:   masterKey,
		Pin:         pin,
		PinMode:     fidoCTAPPINModeClient,
		PinVerifier: verifier,
	}
	challenge := sha256.Sum256([]byte("challenge"))
	clientDataHash := challenge[:]
	params := fidoCTAPTestMakeCredParams(clientDataHash, "example.com", "Example", []byte("user-1"), true)
	rawMC := fidoCTAPTestEncode(t, params)

	// 还没有 pinToken：必须报 PIN_REQUIRED
	_, err := session.Handle(fidoCTAPCommandMakeCredential, rawMC)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINRequired)

	// 走 clientPIN 拿 token
	token := fidoCTAPTestIssueToken(t, pin, verifier, fidoProtocolTwo, "12345678")
	if len(backend.addedMeta) != 0 {
		t.Fatalf("getPINToken 不应写入凭据")
	}

	// 缺少 pinUvAuthParam：仍报 PIN_REQUIRED
	_, err = session.Handle(fidoCTAPCommandMakeCredential, rawMC)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINRequired)

	// 错误的 pinUvAuthParam：PIN_AUTH_INVALID
	bad := fidoCTAPTestCloneMap(params)
	bad[fidoCTAPMCPinUvAuthParam] = make([]byte, 16)
	bad[fidoCTAPMCPinUvAuthProtocol] = fidoProtocolTwo
	_, err = session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, bad))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)

	// pinUvAuthProtocol 不一致：PIN_AUTH_INVALID
	badProtocol := fidoCTAPTestCloneMap(params)
	badProtocol[fidoCTAPMCPinUvAuthParam] = fidoAuthCode(fidoProtocolTwo, token, clientDataHash)
	badProtocol[fidoCTAPMCPinUvAuthProtocol] = fidoProtocolOne
	_, err = session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, badProtocol))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)

	// 正确 pinUvAuthParam：注册成功
	signed := fidoCTAPTestCloneMap(params)
	signed[fidoCTAPMCPinUvAuthParam] = fidoAuthCode(fidoProtocolTwo, token, clientDataHash)
	signed[fidoCTAPMCPinUvAuthProtocol] = fidoProtocolTwo
	mcResponse, err := session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, signed))
	if err != nil {
		t.Fatalf("带 pinUvAuthParam 的 makeCredential 失败: %v", err)
	}
	credID, cose, _ := fidoCTAPTestParseAttestation(t, mcResponse)
	if len(credID) != 32 {
		t.Fatalf("credentialId 长度 = %d", len(credID))
	}

	// pinToken 在会话结束前可复用（不再一次性作废）
	if _, err := session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, signed)); err != nil {
		t.Fatalf("同一 pinToken 复用时 makeCredential 失败: %v", err)
	}

	gaParams := map[any]any{
		1: "example.com",
		2: clientDataHash,
		3: []any{map[any]any{"type": "public-key", "id": credID}},
	}
	// 未带 pinUvAuthParam
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINRequired)

	// 错误 pinUvAuthParam
	gaBad := fidoCTAPTestCloneMap(gaParams)
	gaBad[fidoCTAPGAPinUvAuthParam] = make([]byte, 16)
	gaBad[fidoCTAPGAPinUvAuthProtocol] = fidoProtocolTwo
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaBad))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)

	// 正确 pinUvAuthParam
	gaSigned := fidoCTAPTestCloneMap(gaParams)
	gaSigned[fidoCTAPGAPinUvAuthParam] = fidoAuthCode(fidoProtocolTwo, token, clientDataHash)
	gaSigned[fidoCTAPGAPinUvAuthProtocol] = fidoProtocolTwo
	gaResponse, err := session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaSigned))
	if err != nil {
		t.Fatalf("带 pinUvAuthParam 的 getAssertion 失败: %v", err)
	}
	assertion := fidoCTAPTestDecode(t, gaResponse)
	credentialValue, _ := fidoMapGet(assertion, 1)
	credential, _ := fidoMapAny(credentialValue)
	assertionIDValue, _ := fidoMapGet(credential, "id")
	assertionID, _ := fidoCTAPAsBytes(assertionIDValue)
	if !bytes.Equal(assertionID, credID) {
		t.Fatalf("断言 credentialId 不一致")
	}
	authData := fidoCTAPTestVerifyAssertion(t, assertion, cose, clientDataHash, "example.com")
	if counter := binary.BigEndian.Uint32(authData[33:37]); counter == 0 {
		t.Fatalf("断言计数器未递增")
	}

	// 作废 token 后必须重新要求 PIN
	pin.dropToken()
	_, err = session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, signed))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINRequired)

	// uv_ok=True 时（本程序弹窗刚校验过 PIN）可跳过 pinUvAuthParam
	sessionUVOK := &fidoCTAPSession{
		Backend:   backend,
		MasterKey: masterKey,
		PinMode:   fidoCTAPPINModeClient,
		UVOK:      true,
	}
	if _, err := sessionUVOK.Handle(fidoCTAPCommandMakeCredential, rawMC); err != nil {
		t.Fatalf("uv_ok 的 makeCredential 失败: %v", err)
	}
	if _, err := sessionUVOK.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams)); err != nil {
		t.Fatalf("uv_ok 的 getAssertion 失败: %v", err)
	}

	// builtin 模式跳过 pinUvAuthParam 校验
	sessionBuiltin := &fidoCTAPSession{
		Backend:   backend,
		MasterKey: masterKey,
		PinMode:   fidoCTAPPINModeBuiltin,
	}
	if _, err := sessionBuiltin.Handle(fidoCTAPCommandMakeCredential, rawMC); err != nil {
		t.Fatalf("builtin 模式 makeCredential 失败: %v", err)
	}
	if _, err := sessionBuiltin.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams)); err != nil {
		t.Fatalf("builtin 模式 getAssertion 失败: %v", err)
	}
}

// CTAP2.1 权限模型：getPinUvAuthTokenUsingPinWithPermissions 签发的 token
// 必须按其权限位与 permissions RP ID 限制用途，同一 token 可在会话内复用，
// 重新签发 token / 重新协商密钥 / dropToken 后旧 token 立即失效。
func TestFidoCTAP2_1TokenPermissionsReuseAndInvalidation(t *testing.T) {
	backend := &fidoCTAPTestFakeBackend{}
	masterKey := bytes.Repeat([]byte{0x45}, 32)
	pin := newFidoPinProtocol()
	verifier := fidoCTAPTestNewVerifier().build()
	session := &fidoCTAPSession{
		Backend:     backend,
		MasterKey:   masterKey,
		Pin:         pin,
		PinMode:     fidoCTAPPINModeClient,
		PinVerifier: verifier,
	}
	exampleID, _ := fidoCTAPTestCreateCredential(t, backend, masterKey, "example.com", []byte("user-a"))
	otherID, _ := fidoCTAPTestCreateCredential(t, backend, masterKey, "other.example", []byte("user-b"))
	hashFor := func(label string) []byte {
		sum := sha256.Sum256([]byte(label))
		return sum[:]
	}
	signMC := func(token, hash []byte, rp string, user []byte) map[any]any {
		params := fidoCTAPTestMakeCredParams(hash, rp, "RP", user, true)
		params[fidoCTAPMCPinUvAuthParam] = fidoAuthCode(fidoProtocolTwo, token, hash)
		params[fidoCTAPMCPinUvAuthProtocol] = fidoProtocolTwo
		return params
	}
	signGA := func(token, hash []byte, rp string, credID []byte) map[any]any {
		params := map[any]any{
			1: rp,
			2: hash,
			3: []any{map[any]any{"type": "public-key", "id": credID}},
		}
		params[fidoCTAPGAPinUvAuthParam] = fidoAuthCode(fidoProtocolTwo, token, hash)
		params[fidoCTAPGAPinUvAuthProtocol] = fidoProtocolTwo
		return params
	}

	// 0x09 必须带非零且受支持的 permissions，RP ID 类型也需合法。
	platform := fidoCTAPTestAgreement(t, pin, verifier, fidoProtocolTwo)
	pinHashEnc := platform.pinHashEnc(t, "12345678")
	base := map[any]any{
		1: fidoProtocolTwo,
		2: fidoCTAPClientPINGetTokenWithPerms,
		3: platform.cose,
		4: platform.auth(pinHashEnc),
		6: pinHashEnc,
	}
	for _, bad := range []map[any]any{
		{1: fidoProtocolTwo, 2: fidoCTAPClientPINGetTokenWithPerms, 3: platform.cose, 6: pinHashEnc},
		func() map[any]any { m := fidoCTAPTestCloneMap(base); m[9] = 0; return m }(),
		func() map[any]any { m := fidoCTAPTestCloneMap(base); m[9] = 0x04; return m }(),
		func() map[any]any { m := fidoCTAPTestCloneMap(base); m[9] = 0x100; return m }(),
		func() map[any]any { m := fidoCTAPTestCloneMap(base); m[9] = 3; m[0x0A] = 123; return m }(),
	} {
		_, err := fidoCTAPClientPIN(fidoCTAPTestEncode(t, bad), pin, verifier)
		fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)
	}

	// 仅 GA 权限且绑定 example.com：MC 被拒，GA 仅限该 RP，且可重复使用。
	gaToken := fidoCTAPTestIssueTokenWithPerms(t, pin, verifier, fidoProtocolTwo, "12345678", fidoPermissionGA, "example.com")
	hash := hashFor("ga-example")
	_, err := session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t,
		signMC(gaToken, hash, "example.com", []byte("u1"))))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)
	for i := 0; i < 2; i++ {
		next := hashFor(fmt.Sprintf("ga-example-%d", i))
		if _, err := session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t,
			signGA(gaToken, next, "example.com", exampleID))); err != nil {
			t.Fatalf("第 %d 次复用 GA token 失败: %v", i, err)
		}
	}
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t,
		signGA(gaToken, hashFor("ga-other"), "other.example", otherID)))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)

	// 仅 MC 权限：GA 被拒，MC 可以连续复用。
	mcToken := fidoCTAPTestIssueTokenWithPerms(t, pin, verifier, fidoProtocolTwo, "12345678", fidoPermissionMC, "")
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t,
		signGA(mcToken, hashFor("ga-mc"), "example.com", exampleID)))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)
	for i := 0; i < 2; i++ {
		h := hashFor(fmt.Sprintf("mc-%d", i))
		if _, err := session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t,
			signMC(mcToken, h, "example.com", []byte(fmt.Sprintf("m-user-%d", i))))); err != nil {
			t.Fatalf("第 %d 次复用 MC token 失败: %v", i, err)
		}
	}

	// MC|GA 无 RP 绑定：GA 可用于任意 RP。
	allToken := fidoCTAPTestIssueTokenWithPerms(t, pin, verifier, fidoProtocolTwo, "12345678", fidoPermissionAll, "")
	if _, err := session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t,
		signGA(allToken, hashFor("all-other"), "other.example", otherID))); err != nil {
		t.Fatalf("无 RP 绑定的 GA 失败: %v", err)
	}

	// 重新签发新 token 后旧 token 立即失效。
	if _, err := session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t,
		signGA(gaToken, hashFor("stale-ga"), "example.com", exampleID))); err == nil {
		t.Fatal("旧 GA token 在新 token 签发后仍被接受")
	} else {
		fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINAuthInvalid)
	}
	for i := 0; i < 2; i++ {
		if _, err := session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t,
			signGA(allToken, hashFor(fmt.Sprintf("new-all-%d", i)), "example.com", exampleID))); err != nil {
			t.Fatalf("新 token 连续使用失败: %v", err)
		}
	}

	// 重新 getKeyAgreement 或 dropToken 后 token 失效，必须重新走 PIN。
	fidoCTAPTestAgreement(t, pin, verifier, fidoProtocolTwo)
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t,
		signGA(allToken, hashFor("after-agree"), "example.com", exampleID)))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINRequired)
	refreshed := fidoCTAPTestIssueTokenWithPerms(t, pin, verifier, fidoProtocolTwo, "12345678", fidoPermissionGA, "")
	pin.dropToken()
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t,
		signGA(refreshed, hashFor("after-drop"), "example.com", exampleID)))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusPINRequired)
}

func TestFidoCTAPHandleErrorMapping(t *testing.T) {
	var nilSession *fidoCTAPSession
	response := nilSession.ProcessMessage([]byte{fidoCTAPCommandGetInfo})
	if len(response) < 2 || response[0] != fidoCTAPStatusOK {
		t.Fatalf("nil 会话 GetInfo 应成功: %x", response)
	}

	if got := nilSession.ProcessMessage(nil); !bytes.Equal(got, []byte{fidoCTAPStatusInvalidCommand}) {
		t.Fatalf("空消息应返回 0x01: %x", got)
	}
	for _, command := range []byte{0x99, fidoCTAPCommandGetNextAssertion, fidoCTAPCommandCancel} {
		if got := nilSession.ProcessMessage([]byte{command}); !bytes.Equal(got, []byte{fidoCTAPStatusInvalidCommand}) {
			t.Fatalf("命令 0x%02X 应返回 0x01: %x", command, got)
		}
		_, err := nilSession.Handle(command, nil)
		fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidCommand)
	}
	if got := nilSession.ProcessMessage([]byte{fidoCTAPCommandReset}); !bytes.Equal(got, []byte{fidoCTAPStatusNotAllowed}) {
		t.Fatalf("reset 应返回 0x30: %x", got)
	}
	if got := nilSession.ProcessMessage([]byte{fidoCTAPCommandMakeCredential}); !bytes.Equal(got, []byte{fidoCTAPStatusPINRequired}) {
		t.Fatalf("缺少会话时 makeCredential 应返回 0x36: %x", got)
	}
	if got := nilSession.ProcessMessage([]byte{fidoCTAPCommandGetAssertion}); !bytes.Equal(got, []byte{fidoCTAPStatusPINRequired}) {
		t.Fatalf("缺少会话时 getAssertion 应返回 0x36: %x", got)
	}
	if got := nilSession.ProcessMessage([]byte{fidoCTAPCommandClientPIN}); !bytes.Equal(got, []byte{fidoCTAPStatusPINNotSet}) {
		t.Fatalf("未启用 clientPIN 时应返回 0x35: %x", got)
	}

	_, err := nilSession.Handle(fidoCTAPCommandMakeCredential, nil)
	if !fidoCTAPIsPinRequired(err) {
		t.Fatalf("缺少会话应返回 PinRequired: %v", err)
	}

	backend := &fidoCTAPTestFakeBackend{}
	noMaster := &fidoCTAPSession{Backend: backend, PinMode: fidoCTAPPINModeBuiltin}
	_, err = noMaster.Handle(fidoCTAPCommandMakeCredential, nil)
	if !fidoCTAPIsPinRequired(err) {
		t.Fatalf("缺少 masterKey 应返回 PinRequired: %v", err)
	}
	_, err = fidoCTAPHandle(fidoCTAPCommandGetAssertion, nil, noMaster)
	if !fidoCTAPIsPinRequired(err) {
		t.Fatalf("缺少 masterKey 时 getAssertion 应返回 PinRequired: %v", err)
	}

	badParams := &fidoCTAPSession{Backend: backend, MasterKey: make([]byte, 32), PinMode: fidoCTAPPINModeBuiltin}
	response = badParams.ProcessMessage([]byte{fidoCTAPCommandMakeCredential})
	if !bytes.Equal(response, []byte{fidoCTAPStatusInvalidParameter}) {
		t.Fatalf("空参数 makeCredential 应返回 0x02: %x", response)
	}
	fidoCTAPTestExpectCode(t, &fidoCTAPError{code: fidoCTAPStatusPINAuthInvalid}, fidoCTAPStatusPINAuthInvalid)
	if s := (&fidoCTAPError{code: fidoCTAPStatusPINAuthInvalid}).Error(); s != "CTAP 错误 0x33" {
		t.Fatalf("默认错误文案 = %q", s)
	}
	if s := (&fidoCTAPError{code: fidoCTAPStatusOther, message: "自定义"}).Error(); s != "自定义" {
		t.Fatalf("自定义错误文案 = %q", s)
	}
	if code, ok := fidoCTAPStatusCode(fmt.Errorf("普通错误")); ok || code != 0 {
		t.Fatalf("普通错误不应映射 CTAP 状态码")
	}
	if e := (&fidoCTAPError{code: fidoCTAPStatusPINBlocked}); e.Code() != fidoCTAPStatusPINBlocked {
		t.Fatalf("Code() = %d", e.Code())
	}
}

func TestFidoCTAPMakeCredentialViaBackend(t *testing.T) {
	backend := &fidoCTAPTestFakeBackend{}
	masterKey := bytes.Repeat([]byte{0x33}, 32)
	session := &fidoCTAPSession{
		Backend:   backend,
		MasterKey: masterKey,
		PinMode:   fidoCTAPPINModeBuiltin,
	}
	challenge := sha256.Sum256([]byte("challenge"))
	clientDataHash := challenge[:]
	params := fidoCTAPTestMakeCredParams(clientDataHash, "example.com", "Example", []byte("user-1"), true)
	raw, err := session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, params))
	if err != nil {
		t.Fatalf("makeCredential 失败: %v", err)
	}
	credID, cose, authData := fidoCTAPTestParseAttestation(t, raw)

	expectedRP := sha256.Sum256([]byte("example.com"))
	if !bytes.Equal(authData[:32], expectedRP[:]) {
		t.Fatalf("rpIdHash 不一致")
	}
	if authData[32] != fidoCTAPFlagUP|fidoCTAPFlagUV|fidoCTAPFlagAT {
		t.Fatalf("flags = 0x%02X", authData[32])
	}
	if counter := binary.BigEndian.Uint32(authData[33:37]); counter != 0 {
		t.Fatalf("counter = %d", counter)
	}
	if !bytes.Equal(authData[37:53], []byte(fidoCTAPAAGUID)) {
		t.Fatalf("AAGUID 不一致: %x", authData[37:53])
	}
	if len(credID) != 32 {
		t.Fatalf("credentialId 长度 = %d", len(credID))
	}
	ktyValue, _ := fidoMapGet(cose, 1)
	algValue, _ := fidoMapGet(cose, 3)
	crvValue, _ := fidoMapGet(cose, -1)
	if v, _ := fidoAsInt(ktyValue); v != 2 {
		t.Fatalf("COSE kty = %v", ktyValue)
	}
	if v, _ := fidoAsInt(algValue); v != fidoCTAPAlgorithmES256 {
		t.Fatalf("COSE alg = %v", algValue)
	}
	if v, _ := fidoAsInt(crvValue); v != 1 {
		t.Fatalf("COSE crv = %v", crvValue)
	}
	rawX, _ := fidoMapGet(cose, -2)
	rawY, _ := fidoMapGet(cose, -3)
	coseX, _ := fidoCTAPAsBytes(rawX)
	coseY, _ := fidoCTAPAsBytes(rawY)
	if len(coseX) != 32 || len(coseY) != 32 {
		t.Fatalf("COSE 坐标长度异常: %d/%d", len(coseX), len(coseY))
	}

	if len(backend.entries) != 1 || len(backend.addedMeta) != 1 {
		t.Fatalf("后端应收到 1 条凭据: %d", len(backend.entries))
	}
	if !bytes.Equal(backend.lastMasterKey, masterKey) {
		t.Fatalf("后端收到的 masterKey 不一致")
	}
	meta := backend.entries[0].Meta
	if meta.RPID != "example.com" || meta.RPName != "Example" {
		t.Fatalf("RP 元数据不正确: %+v", meta)
	}
	if !bytes.Equal(meta.UserID, []byte("user-1")) || meta.UserName != "alice" || meta.UserDisplayName != "Alice" {
		t.Fatalf("用户元数据不正确: %+v", meta)
	}
	if !bytes.Equal(meta.CredentialID, credID) || meta.Algorithm != fidoCTAPAlgorithmES256 || meta.Counter != 0 {
		t.Fatalf("凭据元数据不正确: %+v", meta)
	}
	if !meta.Discoverable || len(meta.Transports) != 1 || meta.Transports[0] != "usb" ||
		meta.BackupEligible || meta.BackupState {
		t.Fatalf("凭据标志不正确: %+v", meta)
	}
	secret := backend.secrets[backend.entries[0].UUID]
	if len(secret) != 33 || secret[0] != fidoCTAPKeyKindP256 {
		t.Fatalf("私钥封装格式不正确: len=%d kind=%d", len(secret), secret[0])
	}
	publicX, publicY := elliptic.P256().ScalarBaseMult(secret[1:])
	derivedX := make([]byte, 32)
	derivedY := make([]byte, 32)
	publicX.FillBytes(derivedX)
	publicY.FillBytes(derivedY)
	if !bytes.Equal(derivedX, coseX) || !bytes.Equal(derivedY, coseY) {
		t.Fatalf("私钥导出的公钥与 COSE_Key 不一致")
	}

	// options.rk=false，且 rp.name 缺省时回落到 rp.id
	rkFalse := map[any]any{
		1: clientDataHash,
		2: map[any]any{"id": "rk.example"},
		3: map[any]any{"id": []byte("user-2")},
		4: []any{map[any]any{"type": "public-key", "alg": fidoCTAPAlgorithmES256}},
		7: map[any]any{"rk": false},
	}
	if _, err := session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, rkFalse)); err != nil {
		t.Fatalf("rk=false 注册失败: %v", err)
	}
	second := backend.addedMeta[len(backend.addedMeta)-1]
	if second.Discoverable || second.RPID != "rk.example" || second.RPName != "rk.example" {
		t.Fatalf("rk=false 元数据不正确: %+v", second)
	}

	// 未提供 options 时 rk 默认 true
	noOptions := fidoCTAPTestCloneMap(params)
	delete(noOptions, 7)
	if _, err := session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, noOptions)); err != nil {
		t.Fatalf("默认 options 注册失败: %v", err)
	}
	if latest := backend.addedMeta[len(backend.addedMeta)-1]; !latest.Discoverable {
		t.Fatalf("未提供 options 时 rk 应默认 true")
	}

	// excludeList 命中已有凭据：CREDENTIAL_EXCLUDED
	excluded := fidoCTAPTestCloneMap(params)
	excluded[5] = []any{map[any]any{"type": "public-key", "id": credID}}
	_, err = session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, excluded))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusCredentialExcluded)
	notExcluded := fidoCTAPTestCloneMap(params)
	notExcluded[5] = []any{map[any]any{"type": "public-key", "id": []byte("unknown-credential")}}
	if _, err := session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, notExcluded)); err != nil {
		t.Fatalf("excludeList 未命中时应成功: %v", err)
	}

	// 仅支持 ES256
	unsupported := fidoCTAPTestCloneMap(params)
	unsupported[4] = []any{map[any]any{"type": "public-key", "alg": -8}}
	_, err = session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, unsupported))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusUnsupportedAlgorithm)

	emptyAlgs := fidoCTAPTestCloneMap(params)
	emptyAlgs[4] = []any{}
	_, err = session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, emptyAlgs))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusUnsupportedAlgorithm)

	wrongType := fidoCTAPTestCloneMap(params)
	wrongType[4] = []any{map[any]any{"type": "other", "alg": fidoCTAPAlgorithmES256}}
	_, err = session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, wrongType))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusUnsupportedAlgorithm)

	// 缺少必填参数 / 非法字段
	for _, key := range []int{1, 2, 3, 4} {
		missing := fidoCTAPTestCloneMap(params)
		delete(missing, key)
		_, err := session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, missing))
		fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)
	}
	emptyRP := fidoCTAPTestCloneMap(params)
	emptyRP[2] = map[any]any{"id": ""}
	_, err = session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, emptyRP))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)

	emptyUserID := fidoCTAPTestCloneMap(params)
	emptyUserID[3] = map[any]any{"id": []byte{}}
	_, err = session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, emptyUserID))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)

	nonMapRP := fidoCTAPTestCloneMap(params)
	nonMapRP[2] = "not-a-map"
	_, err = session.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, nonMapRP))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)

	_, err = session.Handle(fidoCTAPCommandMakeCredential, []byte{0xFF})
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)

	nonMapParams, _ := fidoCBOREncode("hello")
	_, err = session.Handle(fidoCTAPCommandMakeCredential, nonMapParams)
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)

	// 后端错误映射为 CTAP1_ERR_OTHER
	addErrBackend := &fidoCTAPTestFakeBackend{addErr: fmt.Errorf("写入失败")}
	addErrSession := &fidoCTAPSession{Backend: addErrBackend, MasterKey: masterKey, PinMode: fidoCTAPPINModeBuiltin}
	_, err = addErrSession.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, params))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusOther)

	findErrBackend := &fidoCTAPTestFakeBackend{findByIDErr: fmt.Errorf("查询失败")}
	findErrSession := &fidoCTAPSession{Backend: findErrBackend, MasterKey: masterKey, PinMode: fidoCTAPPINModeBuiltin}
	_, err = findErrSession.Handle(fidoCTAPCommandMakeCredential, fidoCTAPTestEncode(t, excluded))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusOther)

	// 整条 CTAP2 消息：[命令码][CBOR 参数] -> [0x00][CBOR 响应]
	frame, err := fidoCTAPEncodeRequest(fidoCTAPCommandMakeCredential, params)
	if err != nil {
		t.Fatalf("编码请求失败: %v", err)
	}
	wire := session.ProcessMessage(frame)
	if len(wire) < 2 || wire[0] != fidoCTAPStatusOK {
		t.Fatalf("makeCredential 响应帧异常: %x", wire)
	}
	wireCredID, _, _ := fidoCTAPTestParseAttestation(t, wire[1:])
	if len(wireCredID) != 32 {
		t.Fatalf("响应帧里的 credentialId 长度异常")
	}
}

func TestFidoCTAPGetAssertionViaBackend(t *testing.T) {
	backend := &fidoCTAPTestFakeBackend{}
	masterKey := bytes.Repeat([]byte{0x44}, 32)
	session := &fidoCTAPSession{
		Backend:   backend,
		MasterKey: masterKey,
		PinMode:   fidoCTAPPINModeBuiltin,
	}
	challenge := sha256.Sum256([]byte("challenge"))
	clientDataHash := challenge[:]

	credID1, cose1 := fidoCTAPTestCreateCredential(t, backend, masterKey, "example.com", []byte("user-1"))
	credID2, _ := fidoCTAPTestCreateCredential(t, backend, masterKey, "example.com", []byte("user-2"))

	gaParams := map[any]any{
		1: "example.com",
		2: clientDataHash,
		3: []any{map[any]any{"type": "public-key", "id": credID1}},
	}
	raw, err := session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams))
	if err != nil {
		t.Fatalf("getAssertion 失败: %v", err)
	}
	assertion := fidoCTAPTestDecode(t, raw)
	credentialValue, _ := fidoMapGet(assertion, 1)
	credential, _ := fidoMapAny(credentialValue)
	typeValue, _ := fidoMapGet(credential, "type")
	if fidoCTAPAsString(typeValue) != "public-key" {
		t.Fatalf("credential type = %v", typeValue)
	}
	idValue, _ := fidoMapGet(credential, "id")
	assertionID, _ := fidoCTAPAsBytes(idValue)
	if !bytes.Equal(assertionID, credID1) {
		t.Fatalf("断言 credentialId 不一致")
	}
	authData := fidoCTAPTestVerifyAssertion(t, assertion, cose1, clientDataHash, "example.com")
	if counter := binary.BigEndian.Uint32(authData[33:37]); counter != 1 {
		t.Fatalf("断言 counter = %d，期望 1", counter)
	}
	if _, present := fidoMapGet(assertion, 5); present {
		t.Fatalf("只有一条匹配凭据时不应返回 numberOfCredentials")
	}
	rawUser, present := fidoMapGet(assertion, 4)
	if !present {
		t.Fatalf("断言应包含 user 实体")
	}
	userEntity, _ := fidoMapAny(rawUser)
	userIDValue, _ := fidoMapGet(userEntity, "id")
	userID, _ := fidoCTAPAsBytes(userIDValue)
	if !bytes.Equal(userID, []byte("user-1")) {
		t.Fatalf("user.id 不一致: %x", userID)
	}
	userNameValue, _ := fidoMapGet(userEntity, "name")
	displayNameValue, _ := fidoMapGet(userEntity, "displayName")
	if fidoCTAPAsString(userNameValue) != "alice" || fidoCTAPAsString(displayNameValue) != "Alice" {
		t.Fatalf("user 实体名称不正确: %v / %v", userNameValue, displayNameValue)
	}

	// 没有 allowList：按 RP 查找全部凭据，返回最近使用的一条并带上 numberOfCredentials
	noAllow := map[any]any{1: "example.com", 2: clientDataHash}
	raw, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, noAllow))
	if err != nil {
		t.Fatalf("无 allowList 的 getAssertion 失败: %v", err)
	}
	multiAssertion := fidoCTAPTestDecode(t, raw)
	countValue, present := fidoMapGet(multiAssertion, 5)
	if !present {
		t.Fatalf("多条匹配凭据时应返回 numberOfCredentials")
	}
	if count, _ := fidoAsInt(countValue); count != 2 {
		t.Fatalf("numberOfCredentials = %v", countValue)
	}
	fidoCTAPTestVerifyAssertion(t, multiAssertion, cose1, clientDataHash, "example.com")

	// allowList 顺序决定选择顺序
	allowOrdered := map[any]any{
		1: "example.com",
		2: clientDataHash,
		3: []any{
			map[any]any{"type": "public-key", "id": credID2},
			map[any]any{"type": "public-key", "id": credID1},
		},
	}
	raw, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, allowOrdered))
	if err != nil {
		t.Fatalf("按 allowList 顺序的 getAssertion 失败: %v", err)
	}
	orderedAssertion := fidoCTAPTestDecode(t, raw)
	orderedCredentialValue, _ := fidoMapGet(orderedAssertion, 1)
	orderedCredential, _ := fidoMapAny(orderedCredentialValue)
	orderedIDValue, _ := fidoMapGet(orderedCredential, "id")
	orderedID, _ := fidoCTAPAsBytes(orderedIDValue)
	if !bytes.Equal(orderedID, credID2) {
		t.Fatalf("应选择 allowList 中排在前面的 credID2")
	}

	// 只允许单条凭据：不再返回 numberOfCredentials
	allowSingle := map[any]any{
		1: "example.com",
		2: clientDataHash,
		3: []any{map[any]any{"type": "public-key", "id": credID2}},
	}
	raw, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, allowSingle))
	if err != nil {
		t.Fatalf("单条 allowList getAssertion 失败: %v", err)
	}
	singleAssertion := fidoCTAPTestDecode(t, raw)
	if _, present := fidoMapGet(singleAssertion, 5); present {
		t.Fatalf("单条 allowList 不应返回 numberOfCredentials")
	}

	// 未知 RP / 未知 credentialId：NO_CREDENTIALS
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, map[any]any{
		1: "other.example",
		2: clientDataHash,
	}))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusNoCredentials)

	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, map[any]any{
		1: "example.com",
		2: clientDataHash,
		3: []any{map[any]any{"type": "public-key", "id": []byte("missing")}},
	}))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusNoCredentials)

	// 缺少必填参数
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, map[any]any{2: clientDataHash}))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, map[any]any{1: "example.com"}))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusInvalidParameter)

	// 私钥封装格式异常
	uuid := backend.entries[0].UUID
	originalSecret := append([]byte(nil), backend.secrets[uuid]...)
	backend.secrets[uuid] = append([]byte{2}, bytes.Repeat([]byte{1}, 32)...)
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusOther)
	backend.secrets[uuid] = []byte{1, 2, 3}
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusOther)
	backend.secrets[uuid] = append([]byte{fidoCTAPKeyKindP256}, bytes.Repeat([]byte{0xFF}, 32)...)
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusOther)
	backend.secrets[uuid] = originalSecret

	// 后端错误映射
	backend.findErr = fmt.Errorf("查询失败")
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusOther)
	backend.findErr = nil

	backend.secretErr = fmt.Errorf("解密失败")
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusOther)
	backend.secretErr = nil

	backend.bumpErr = fmt.Errorf("计数器失败")
	_, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams))
	fidoCTAPTestExpectCode(t, err, fidoCTAPStatusOther)
	backend.bumpErr = nil

	// 元数据缺省：用户名为空时省略 name/displayName；user_id 为空时整个 field 4 省略
	first := backend.entries[0]
	first.Meta.UserName = ""
	first.Meta.UserDisplayName = ""
	raw, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams))
	if err != nil {
		t.Fatalf("用户名为空的 getAssertion 失败: %v", err)
	}
	noNameUserValue, present := fidoMapGet(fidoCTAPTestDecode(t, raw), 4)
	if !present {
		t.Fatalf("user_id 非空时仍应返回 user 实体")
	}
	noNameUser, _ := fidoMapAny(noNameUserValue)
	if _, exists := fidoMapGet(noNameUser, "name"); exists {
		t.Fatalf("用户名为空时不应包含 name")
	}
	if _, exists := fidoMapGet(noNameUser, "displayName"); exists {
		t.Fatalf("displayName 为空时不应包含 displayName")
	}

	first.Meta.UserID = nil
	raw, err = session.Handle(fidoCTAPCommandGetAssertion, fidoCTAPTestEncode(t, gaParams))
	if err != nil {
		t.Fatalf("user_id 为空的 getAssertion 失败: %v", err)
	}
	if _, present := fidoMapGet(fidoCTAPTestDecode(t, raw), 4); present {
		t.Fatalf("user_id 为空时不应返回 user 实体")
	}
}
