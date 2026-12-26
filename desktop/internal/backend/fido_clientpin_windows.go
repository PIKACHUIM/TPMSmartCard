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
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"hash"
	"math/big"
	"strings"
)

// CTAP2 clientPIN 的密码学部分（pinUvAuthProtocol 1 / 2）。
const (
	fidoProtocolOne = 1
	fidoProtocolTwo = 2

	fidoTokenLength = 32

	fidoAlgECDHESHKDF256 = -25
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

func fidoPad7816(data []byte) []byte {
	padded := make([]byte, 0, len(data)+1+15)
	padded = append(padded, data...)
	padded = append(padded, 0x80)
	if remain := len(padded) % 16; remain != 0 {
		padded = append(padded, make([]byte, 16-remain)...)
	}
	return padded
}

func fidoUnpad7816(data []byte) ([]byte, error) {
	index := bytes.LastIndexByte(data, 0x80)
	if index < 0 {
		return nil, fidoClientPinErrorf("填充不正确（找不到 0x80 结尾）")
	}
	return data[:index], nil
}

func fidoAESCBC(key, data []byte, encrypt bool) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(data)%aes.BlockSize != 0 {
		return nil, fidoClientPinErrorf("AES-CBC 数据长度不是块大小的整数倍: %d", len(data))
	}
	out := make([]byte, len(data))
	if encrypt {
		cipher.NewCBCEncrypter(block, fidoIVZero).CryptBlocks(out, data)
	} else {
		cipher.NewCBCDecrypter(block, fidoIVZero).CryptBlocks(out, data)
	}
	return out, nil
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

func fidoAuthCode(protocol int, hmacKey, message []byte) []byte {
	var newHash func() hash.Hash = sha256.New
	if protocol == fidoProtocolOne {
		newHash = sha1.New
	}
	mac := hmac.New(newHash, hmacKey)
	mac.Write(message)
	return mac.Sum(nil)[:16]
}

// fidoPinProtocol 保存设备临时密钥、sharedSecret 与 pinToken。
type fidoPinProtocol struct {
	protocol   int
	privateKey *ecdh.PrivateKey
	shared     []byte
	pinToken   []byte
}

func newFidoPinProtocol() *fidoPinProtocol {
	return &fidoPinProtocol{protocol: fidoProtocolTwo}
}

func (p *fidoPinProtocol) reset() {
	p.privateKey = nil
	p.shared = nil
	p.pinToken = nil
}

func (p *fidoPinProtocol) hasSecret() bool { return p.shared != nil }

func (p *fidoPinProtocol) pinTokenValue() []byte { return p.pinToken }

func (p *fidoPinProtocol) dropToken() { p.pinToken = nil }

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
	p.pinToken = nil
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

func (p *fidoPinProtocol) decryptPinHash(blob []byte) ([]byte, error) {
	key, err := p.aesKey()
	if err != nil {
		return nil, err
	}
	plain, err := fidoAESCBC(key, blob, false)
	if err != nil {
		return nil, fidoClientPinErrorf("pinHashEnc 长度不正确")
	}
	if len(plain) < 16 {
		return nil, fidoClientPinErrorf("pinHashEnc 长度不正确")
	}
	return plain[:16], nil
}

func (p *fidoPinProtocol) decryptNewPin(blob []byte) (string, error) {
	key, err := p.aesKey()
	if err != nil {
		return "", err
	}
	plain, err := fidoAESCBC(key, blob, false)
	if err != nil {
		return "", fidoClientPinErrorf("newPinEnc 长度不正确")
	}
	unpadded, err := fidoUnpad7816(plain)
	if err != nil {
		return "", err
	}
	text := string(unpadded)
	if !utf8Valid(unpadded) {
		text = strings.ToValidUTF8(text, "\uFFFD")
	}
	return text, nil
}

func utf8Valid(data []byte) bool {
	return strings.ToValidUTF8(string(data), "") == string(data)
}

func (p *fidoPinProtocol) encryptToken(token []byte) ([]byte, error) {
	if len(token) == 0 {
		token = make([]byte, fidoTokenLength)
		if _, err := rand.Read(token); err != nil {
			return nil, err
		}
	}
	p.pinToken = append([]byte(nil), token...)
	key, err := p.aesKey()
	if err != nil {
		return nil, err
	}
	return fidoAESCBC(key, token, true)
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

// 防止 binary 在某些构建下被判定未使用（供后续 protocol 2 调试辅助使用）。
var _ = binary.BigEndian
