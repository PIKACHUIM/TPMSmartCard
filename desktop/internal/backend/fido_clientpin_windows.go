package backend

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"math/big"
	"unicode/utf8"
)

// CTAP2 clientPIN 的密码学部分（pinUvAuthProtocol 1 / 2）。
const (
	fidoProtocolOne = 1
	fidoProtocolTwo = 2

	fidoTokenLength = 32

	fidoAlgECDHESHKDF256 = -25

	// CTAP2 newPinEnc 明文固定 64 字节（PIN 用 0x00 补齐），PIN 最长 63 字节。
	fidoNewPinPaddedBytes = 64
	fidoMaxPINBytes       = 63
	fidoMinPINRunes       = 4
	// CTAP2 pinUvAuthToken 权限位（getPinUvAuthTokenUsingPinWithPermissions）。
	fidoPermissionMC  byte = 0x01
	fidoPermissionGA  byte = 0x02
	fidoPermissionAll byte = 0x03
)

var (
	fidoSupportedProtocols = []int{fidoProtocolTwo, fidoProtocolOne}
	fidoIVZero             = make([]byte, 16)
	fidoHKDFSalt           = make([]byte, 32)
)

const (
	fidoInfoHMAC = "CTAP2 HMAC key"
	fidoInfoAES  = "CTAP2 AES key"
)

// fidoClientPinError 对应 Python FidoClientPin.ClientPinError。
type fidoClientPinError struct{ Message string }

func (e *fidoClientPinError) Error() string { return e.Message }

func fidoClientPinErrorf(format string, args ...any) error {
	return &fidoClientPinError{Message: fmt.Sprintf(format, args...)}
}

func fidoPinDigest(pin string) []byte {
	sum := sha256.Sum256([]byte(pin))
	out := make([]byte, 16)
	copy(out, sum[:16])
	return out
}

// fidoAESCBCWithIV 做 AES-256-CBC 加解密（CTAP2 明文长度都是 16 字节整数倍，无额外填充）。
func fidoAESCBCWithIV(key, iv, data []byte, encrypt bool) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(iv) != aes.BlockSize {
		return nil, fidoClientPinErrorf("AES-CBC IV 长度不正确: %d", len(iv))
	}
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, fidoClientPinErrorf("AES-CBC 数据长度不是块大小的整数倍: %d", len(data))
	}
	out := make([]byte, len(data))
	if encrypt {
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, data)
	} else {
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
	}
	return out, nil
}

// fidoAESCBC 保留 protocol 1 的零 IV 语义（调用方需保证明文是整块）。
func fidoAESCBC(key, data []byte, encrypt bool) ([]byte, error) {
	return fidoAESCBCWithIV(key, fidoIVZero, data, encrypt)
}

func fidoDeriveKeys(protocol int, shared []byte) ([]byte, []byte, error) {
	if protocol == fidoProtocolOne {
		sum := sha256.Sum256(shared)
		return sum[:], sum[:], nil
	}
	aesKey, err := hkdf.Key(sha256.New, shared, fidoHKDFSalt, fidoInfoAES, 32)
	if err != nil {
		return nil, nil, err
	}
	hmacKey, err := hkdf.Key(sha256.New, shared, fidoHKDFSalt, fidoInfoHMAC, 32)
	if err != nil {
		return nil, nil, err
	}
	return aesKey, hmacKey, nil
}

// fidoAuthCode 按 CTAP2 pinUvAuthProtocol 计算 pinUvAuthParam：
//   - protocol 1：LEFT(HMAC-SHA-256(key, message), 16)；
//   - protocol 2：完整 HMAC-SHA-256(key, message)（32 字节）。
func fidoAuthCode(protocol int, hmacKey, message []byte) []byte {
	mac := hmac.New(sha256.New, hmacKey)
	mac.Write(message)
	sum := mac.Sum(nil)
	if protocol == fidoProtocolOne {
		return sum[:16]
	}
	return sum
}

// fidoPinProtocol 保存设备临时密钥、sharedSecret 与 pinToken。
type fidoPinProtocol struct {
	protocol   int
	privateKey *ecdh.PrivateKey
	shared     []byte
	pinToken   []byte
	pinPerms   byte
	pinRPID    string
}

func newFidoPinProtocol() *fidoPinProtocol {
	return &fidoPinProtocol{protocol: fidoProtocolTwo}
}

func (p *fidoPinProtocol) reset() {
	p.privateKey = nil
	p.shared = nil
	p.pinToken = nil
	p.pinPerms = 0
	p.pinRPID = ""
}

func (p *fidoPinProtocol) hasSecret() bool { return p.shared != nil }

func (p *fidoPinProtocol) pinTokenValue() []byte { return p.pinToken }

func (p *fidoPinProtocol) dropToken() {
	p.pinToken = nil
	p.pinPerms = 0
	p.pinRPID = ""
}

func (p *fidoPinProtocol) hasPermission(required byte) bool {
	if required == 0 {
		return true
	}
	return p.pinPerms&required == required
}

// matchesRPID 检查带 permissions RP ID 的 pinUvAuthToken 是否可用于该 RP。
func (p *fidoPinProtocol) matchesRPID(rpID string) bool {
	if p == nil || p.pinRPID == "" {
		return true
	}
	return p.pinRPID == rpID
}

func fidoProtocolArg(protocol any) (int, error) {
	value, ok := fidoAsInt(protocol)
	if !ok || value == 0 {
		value = fidoProtocolTwo
	}
	if value != fidoProtocolOne && value != fidoProtocolTwo {
		return 0, fidoClientPinErrorf("不支持的 pinUvAuthProtocol: %d", value)
	}
	return value, nil
}

// begin 生成设备临时密钥对，返回要回给平台的 COSE_Key。
func (p *fidoPinProtocol) begin(protocol any) (map[any]any, error) {
	value, err := fidoProtocolArg(protocol)
	if err != nil {
		return nil, err
	}
	p.protocol = value
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	p.privateKey = key
	p.shared = nil
	// begin 换新临时密钥的同时作废旧 pinToken，避免平台跨协商复用旧凭据。
	p.pinToken = nil
	p.pinPerms = 0
	p.pinRPID = ""
	public := key.PublicKey().Bytes()
	if len(public) != 65 || public[0] != 4 {
		return nil, fidoClientPinErrorf("P-256 公钥格式异常")
	}
	return map[any]any{
		1:  2,
		3:  fidoAlgECDHESHKDF256,
		-1: 1,
		-2: append([]byte(nil), public[1:33]...),
		-3: append([]byte(nil), public[33:65]...),
	}, nil
}

func fidoCoseCoord(value any) ([]byte, bool) {
	switch v := value.(type) {
	case []byte:
		return v, true
	case string:
		return []byte(v), true
	}
	return nil, false
}

// agree 用平台的 COSE_Key 算 sharedSecret。
func (p *fidoPinProtocol) agree(protocol any, coseKey any) ([]byte, error) {
	value, err := fidoProtocolArg(protocol)
	if err != nil {
		return nil, err
	}
	if p.privateKey == nil || value != p.protocol {
		if _, err := p.begin(value); err != nil {
			return nil, err
		}
	}
	keyMap, ok := fidoMapAny(coseKey)
	if !ok {
		return nil, fidoClientPinErrorf("缺少 keyAgreement 参数")
	}
	rawX, _ := fidoMapGet(keyMap, -2)
	rawY, _ := fidoMapGet(keyMap, -3)
	xBytes, _ := fidoCoseCoord(rawX)
	yBytes, _ := fidoCoseCoord(rawY)
	x := new(big.Int).SetBytes(xBytes)
	y := new(big.Int).SetBytes(yBytes)
	if len(xBytes) == 0 || len(yBytes) == 0 {
		return nil, fidoClientPinErrorf("平台公钥无效: 缺少坐标")
	}
	curve := ecdh.P256()
	if !elliptic.P256().IsOnCurve(x, y) {
		return nil, fidoClientPinErrorf("平台公钥无效: 点不在 P-256 上")
	}
	uncompressed := make([]byte, 65)
	uncompressed[0] = 4
	x.FillBytes(uncompressed[1:33])
	y.FillBytes(uncompressed[33:65])
	peer, err := curve.NewPublicKey(uncompressed)
	if err != nil {
		return nil, fidoClientPinErrorf("平台公钥无效: %s", err)
	}
	shared, err := p.privateKey.ECDH(peer)
	if err != nil {
		return nil, fidoClientPinErrorf("平台公钥无效: %s", err)
	}
	p.shared = shared
	return shared, nil
}

func (p *fidoPinProtocol) hmacKey() ([]byte, error) {
	if p.shared == nil {
		return nil, fidoClientPinErrorf("还没有协商 sharedSecret")
	}
	_, hmacKey, err := fidoDeriveKeys(p.protocol, p.shared)
	return hmacKey, err
}

func (p *fidoPinProtocol) aesKey() ([]byte, error) {
	if p.shared == nil {
		return nil, fidoClientPinErrorf("还没有协商 sharedSecret")
	}
	aesKey, _, err := fidoDeriveKeys(p.protocol, p.shared)
	return aesKey, err
}

// encrypt 按当前协议加密整块明文：
//   - protocol 1：零 IV，无 IV 前缀；
//   - protocol 2：随机 IV（前置于密文），无额外填充。
func (p *fidoPinProtocol) encrypt(plain []byte) ([]byte, error) {
	key, err := p.aesKey()
	if err != nil {
		return nil, err
	}
	if p.protocol == fidoProtocolTwo {
		iv := make([]byte, aes.BlockSize)
		if _, err := rand.Read(iv); err != nil {
			return nil, err
		}
		ciphertext, err := fidoAESCBCWithIV(key, iv, plain, true)
		if err != nil {
			return nil, err
		}
		return append(iv, ciphertext...), nil
	}
	return fidoAESCBCWithIV(key, fidoIVZero, plain, true)
}

// decrypt 按当前协议解密：protocol 2 的第一个 AES 块是随机 IV。
func (p *fidoPinProtocol) decrypt(blob []byte) ([]byte, error) {
	key, err := p.aesKey()
	if err != nil {
		return nil, err
	}
	if p.protocol == fidoProtocolTwo {
		if len(blob) < 2*aes.BlockSize {
			return nil, fidoClientPinErrorf("密文长度不正确（缺随机 IV 或密文）")
		}
		return fidoAESCBCWithIV(key, blob[:aes.BlockSize], blob[aes.BlockSize:], false)
	}
	return fidoAESCBCWithIV(key, fidoIVZero, blob, false)
}

func (p *fidoPinProtocol) decryptPinHash(blob []byte) ([]byte, error) {
	plain, err := p.decrypt(blob)
	if err != nil {
		return nil, fidoClientPinErrorf("pinHashEnc 长度不正确: %v", err)
	}
	if len(plain) < 16 {
		return nil, fidoClientPinErrorf("pinHashEnc 长度不正确")
	}
	return plain[:16], nil
}

func (p *fidoPinProtocol) decryptNewPin(blob []byte) (string, error) {
	plain, err := p.decrypt(blob)
	if err != nil {
		return "", fidoClientPinErrorf("newPinEnc 长度不正确: %v", err)
	}
	// CTAP2 规定 newPin 用 0x00 补齐到 64 字节，第一个 0x00 即 PIN 结束。
	unpadded := plain
	if index := bytes.IndexByte(plain, 0); index >= 0 {
		unpadded = plain[:index]
	}
	if !utf8.Valid(unpadded) {
		return "", fidoClientPinErrorf("newPinEnc 不是合法的 UTF-8 PIN")
	}
	return string(unpadded), nil
}

// encryptToken 生成并加密 pinUvAuthToken，同时记录本次 token 的权限位与可选的 RP ID 绑定。
func (p *fidoPinProtocol) encryptToken(token []byte, permissions byte, rpID string) ([]byte, error) {
	if len(token) == 0 {
		token = make([]byte, fidoTokenLength)
		if _, err := rand.Read(token); err != nil {
			return nil, err
		}
	}
	p.pinToken = append([]byte(nil), token...)
	p.pinPerms = permissions
	p.pinRPID = rpID
	return p.encrypt(token)
}

func (p *fidoPinProtocol) checkAuth(pinAuth, message []byte) bool {
	key, err := p.hmacKey()
	if err != nil {
		return false
	}
	expected := fidoAuthCode(p.protocol, key, message)
	return subtle.ConstantTimeCompare(expected, pinAuth) == 1
}

func (p *fidoPinProtocol) checkTokenAuth(param, message []byte) bool {
	if len(p.pinToken) == 0 {
		return false
	}
	expected := fidoAuthCode(p.protocol, p.pinToken, message)
	return subtle.ConstantTimeCompare(expected, param) == 1
}
