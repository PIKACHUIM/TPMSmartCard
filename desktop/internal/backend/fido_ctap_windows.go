package backend

// CTAP2 设备端核心：GetInfo / MakeCredential / GetAssertion / ClientPIN。
//
// 与 Python Module/FidoCtap.py 一一对应（只实现实际支持的那条子集）：
//   - 算法：ES256（ECDSA P-256 + SHA-256），fmt = "none"；
//   - 凭据：可发现凭据（rk），私钥格式 [0x01][32 字节 BE 私钥]，由注入的
//     fidoCTAPBackend 负责持久化/加解密（本文件不直接引用 fido_store 符号）；
//   - clientPIN：复用 fido_clientpin_windows.go 的 fidoPinProtocol 完成
//     pinUvAuthProtocol 1/2 的协商、加解密与 MAC 校验；
//   - 需要卡片/凭据库参与的动作（PIN 校验、凭据读写、计数器递增）全部通过
//     回调接口注入，便于独立编译与单测。

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"unicode/utf8"
)

// CTAP2 状态码（与 FidoCtap.py 一致）。
const (
	fidoCTAPStatusOK                   = 0x00
	fidoCTAPStatusInvalidCommand       = 0x01
	fidoCTAPStatusInvalidParameter     = 0x02
	fidoCTAPStatusMissingParameter     = 0x14
	fidoCTAPStatusCredentialExcluded   = 0x19
	fidoCTAPStatusUnsupportedAlgorithm = 0x26
	fidoCTAPStatusOperationDenied      = 0x27
	fidoCTAPStatusNoCredentials        = 0x2E
	fidoCTAPStatusNotAllowed           = 0x30
	fidoCTAPStatusPINInvalid           = 0x31
	fidoCTAPStatusPINBlocked           = 0x32
	fidoCTAPStatusPINAuthInvalid       = 0x33
	fidoCTAPStatusPINAuthBlocked       = 0x34
	fidoCTAPStatusPINNotSet            = 0x35
	fidoCTAPStatusPINRequired          = 0x36
	fidoCTAPStatusPINPolicyViolation   = 0x37
	fidoCTAPStatusInvalidSubcommand    = 0x3E
	fidoCTAPStatusOther                = 0x7F
)

// CTAP2 命令码。
const (
	fidoCTAPCommandMakeCredential   byte = 0x01
	fidoCTAPCommandGetAssertion     byte = 0x02
	fidoCTAPCommandGetInfo          byte = 0x04
	fidoCTAPCommandClientPIN        byte = 0x06
	fidoCTAPCommandReset            byte = 0x07
	fidoCTAPCommandGetNextAssertion byte = 0x08
	fidoCTAPCommandCancel           byte = 0x11
)

// authenticatorClientPIN 子命令。
const (
	fidoCTAPClientPINGetRetries        = 0x01
	fidoCTAPClientPINGetKeyAgreement   = 0x02
	fidoCTAPClientPINSetPIN            = 0x03
	fidoCTAPClientPINChangePIN         = 0x04
	fidoCTAPClientPINGetToken          = 0x05
	fidoCTAPClientPINGetTokenUV        = 0x06
	fidoCTAPClientPINGetUVRetries      = 0x07
	fidoCTAPClientPINGetTokenWithPerms = 0x09
)

// PIN 模式。
const (
	fidoCTAPPINModeClient  = "clientpin"
	fidoCTAPPINModeBuiltin = "builtin"
)

// MC / GA 里 pinUvAuthParam 与 protocol 的参数键（两者编号不同）。
// MakeCredential 按 CTAP2.1：0x08 = pinUvAuthParam，0x09 = pinUvAuthProtocol
// （0x0A 是 enterpriseAttestation，不能拿来当 protocol）。
const (
	fidoCTAPMCPinUvAuthParam    = 0x08
	fidoCTAPMCPinUvAuthProtocol = 0x09
	fidoCTAPGAPinUvAuthParam    = 0x06
	fidoCTAPGAPinUvAuthProtocol = 0x07
)

// 认证器数据标志位与能力常量。
const (
	fidoCTAPFlagUP byte = 0x01
	fidoCTAPFlagUV byte = 0x04
	fidoCTAPFlagAT byte = 0x40
	fidoCTAPFlagED byte = 0x80

	fidoCTAPKeyKindP256    = 1
	fidoCTAPMaxMessageSize = 1200
	fidoCTAPAlgorithmES256 = -7

	// fidoCTAPAAGUID 与 Python FidoStore.AAGUID 相同（16 字节）。
	fidoCTAPAAGUID = "TPMSmartCardFIDO"
)

// fidoCTAPError 对应 Python FidoCtap.CtapError。
type fidoCTAPError struct {
	code    int
	message string
}

func (e *fidoCTAPError) Error() string {
	if e == nil {
		return ""
	}
	if e.message != "" {
		return e.message
	}
	return fmt.Sprintf("CTAP 错误 0x%02X", e.code)
}

// Code 返回 CTAP2 状态码。
func (e *fidoCTAPError) Code() int {
	if e == nil {
		return fidoCTAPStatusOther
	}
	return e.code
}

func fidoCTAPErrorf(code int, format string, args ...any) error {
	return &fidoCTAPError{code: code, message: fmt.Sprintf(format, args...)}
}

// fidoCTAPStatusCode 从错误链里取出 CTAP2 状态码。
func fidoCTAPStatusCode(err error) (int, bool) {
	var target *fidoCTAPError
	if errors.As(err, &target) {
		return target.code, true
	}
	return 0, false
}

// fidoCTAPPinRequiredError 对应 Python FidoCtap.PinRequired：
// 当前还没有可用的凭据库会话，需要先让用户选卡 + 输 PIN。
type fidoCTAPPinRequiredError struct{}

func (*fidoCTAPPinRequiredError) Error() string { return "需要先完成 PIN 认证" }

// fidoCTAPIsPinRequired 判断错误是否是「需要先认证 PIN」。
func fidoCTAPIsPinRequired(err error) bool {
	var target *fidoCTAPPinRequiredError
	return errors.As(err, &target)
}

// fidoCTAPCredentialMeta 是凭据元数据（与 FidoStore meta 字段含义一致，
// 但 ID 用原始字节表示；落盘所需的 base64url 转换由存储适配层负责）。
type fidoCTAPCredentialMeta struct {
	RPID            string
	RPName          string
	UserID          []byte
	UserName        string
	UserDisplayName string
	CredentialID    []byte
	Algorithm       int
	Counter         uint32
	Discoverable    bool
	Transports      []string
	BackupEligible  bool
	BackupState     bool
}

// fidoCTAPCredential 是存储层返回的一条凭据。
type fidoCTAPCredential struct {
	UUID string
	Meta fidoCTAPCredentialMeta
}

// fidoCTAPBackend 抽象凭据存储与签名所需的私钥读取/计数器更新。
// 默认实现不引用 fido_store 符号，后续 runtime worker 用真实存储适配它。
type fidoCTAPBackend interface {
	// FindByCredentialID 对应 store.find_by_credential_id，用于 excludeList 判重。
	FindByCredentialID(credentialID []byte) (bool, error)
	// AddCredential 对应 store.add_credential；secret 为 [0x01][32 字节私钥]。
	AddCredential(masterKey []byte, meta fidoCTAPCredentialMeta, secret []byte) error
	// FindForRP 对应 store.find_for_rp：有 allowIDs 时按 allowList 顺序返回
	// 匹配项，否则返回该 RP 的全部凭据（最近使用的在前）。
	FindForRP(rpID string, allowIDs [][]byte) ([]fidoCTAPCredential, error)
	// GetSecret 对应 store.get_secret。
	GetSecret(masterKey []byte, uuid string) ([]byte, error)
	// BumpCounter 对应 store.bump_counter，递增并返回新的签名计数器。
	BumpCounter(uuid string) (uint32, error)
}

// fidoCTAPPinVerifyState 是 PIN 校验回调的返回状态。
type fidoCTAPPinVerifyState struct {
	Status  string // ok / wrong / locked / not_set
	Retries int
	Message string
}

// fidoCTAPPinVerifier 对应 Python FidoService._pin_verifier 回调。
// 任一字段为 nil 时按空状态处理（retries 返回 0；set_pin/token 按 PIN 不正确处理）。
type fidoCTAPPinVerifier struct {
	Retries func() fidoCTAPPinVerifyState
	SetPIN  func(pin string) fidoCTAPPinVerifyState
	Token   func(digest []byte) fidoCTAPPinVerifyState
}

func (v *fidoCTAPPinVerifier) retries() fidoCTAPPinVerifyState {
	if v == nil || v.Retries == nil {
		return fidoCTAPPinVerifyState{}
	}
	return v.Retries()
}

func (v *fidoCTAPPinVerifier) setPIN(pin string) fidoCTAPPinVerifyState {
	if v == nil || v.SetPIN == nil {
		return fidoCTAPPinVerifyState{}
	}
	return v.SetPIN(pin)
}

func (v *fidoCTAPPinVerifier) token(digest []byte) fidoCTAPPinVerifyState {
	if v == nil || v.Token == nil {
		return fidoCTAPPinVerifyState{}
	}
	return v.Token(digest)
}

// fidoCTAPSession 是一条 CTAP2 请求的处理上下文，对应 Python FidoCtap.handle 的参数。
type fidoCTAPSession struct {
	Backend     fidoCTAPBackend
	MasterKey   []byte
	Pin         *fidoPinProtocol
	PinMode     string
	PinVerifier *fidoCTAPPinVerifier
	UVOK        bool
}

func (s *fidoCTAPSession) pinMode() string {
	if s == nil {
		return fidoCTAPPINModeClient
	}
	return s.PinMode
}

func fidoCTAPIsBuiltinMode(pinMode string) bool {
	if pinMode == "" {
		return false
	}
	return strings.ToLower(pinMode) == fidoCTAPPINModeBuiltin
}

// --------------------------------------------------------------------------- //
// 基础工具
// --------------------------------------------------------------------------- //

// fidoCTAPTruthy 模拟 Python 真值判断（nil / false / 0 / 空串 / 空字节串 / 空容器为假）。
func fidoCTAPTruthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case int:
		return v != 0
	case int64:
		return v != 0
	case uint64:
		return v != 0
	case float64:
		return v != 0
	case string:
		return v != ""
	case []byte:
		return len(v) != 0
	case []any:
		return len(v) != 0
	case map[any]any:
		return len(v) != 0
	case map[string]any:
		return len(v) != 0
	}
	return true
}

// fidoCTAPAsBytes 对应 Python bytes(value)：支持 CBOR 字节串与字符串。
func fidoCTAPAsBytes(value any) ([]byte, bool) {
	switch v := value.(type) {
	case []byte:
		return append([]byte(nil), v...), true
	case string:
		return []byte(v), true
	}
	return nil, false
}

// fidoCTAPAsString 对应 Python str(value) 的常用场景。
func fidoCTAPAsString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func fidoCTAPAsList(value any) []any {
	if items, ok := value.([]any); ok {
		return items
	}
	return nil
}

func fidoCTAPMapOptionalString(m map[any]any, key string) string {
	value, ok := fidoMapGet(m, key)
	if !ok || !fidoCTAPTruthy(value) {
		return ""
	}
	return fidoCTAPAsString(value)
}

// fidoCTAPDecodeParams 对应 Python _decode_params。
func fidoCTAPDecodeParams(raw []byte) (map[any]any, error) {
	if len(raw) == 0 {
		return map[any]any{}, nil
	}
	value, err := fidoCBORDecode(raw)
	if err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "CBOR 解析失败: %v", err)
	}
	params, ok := fidoMapAny(value)
	if !ok {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "参数必须是 CBOR map")
	}
	return params, nil
}

// fidoCTAPEncodeMessage 把状态码与响应数据拼成 CTAP2 响应帧。
func fidoCTAPEncodeMessage(status int, payload []byte) []byte {
	out := make([]byte, 0, 1+len(payload))
	out = append(out, byte(status))
	out = append(out, payload...)
	return out
}

// fidoCTAPEncodeRequest 编码一条 CTAP2 请求体：[命令码(1B)][CBOR 参数]。
// params 为 nil 时只输出命令码（如 GetInfo）。
func fidoCTAPEncodeRequest(command byte, params map[any]any) ([]byte, error) {
	if params == nil {
		return []byte{command}, nil
	}
	body, err := fidoCBOREncode(params)
	if err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "CBOR 编码失败: %v", err)
	}
	out := make([]byte, 0, len(body)+1)
	out = append(out, command)
	out = append(out, body...)
	return out, nil
}

// fidoCTAPParseRequest 解析 CTAP2 请求体，返回命令码与参数 CBOR 原文。
func fidoCTAPParseRequest(data []byte) (byte, []byte, error) {
	if len(data) == 0 {
		return 0, nil, fidoCTAPErrorf(fidoCTAPStatusInvalidCommand, "空请求")
	}
	return data[0], data[1:], nil
}

func fidoCTAPEncodeResponseMap(m map[any]any) ([]byte, error) {
	encoded, err := fidoCBOREncode(m)
	if err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "CBOR 编码失败: %v", err)
	}
	return encoded, nil
}

func fidoCTAPRequire(params map[any]any, key int, name string) (any, error) {
	if params == nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "缺少参数: %s", name)
	}
	value, ok := fidoMapGet(params, key)
	if !ok {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "缺少参数: %s", name)
	}
	return value, nil
}

func fidoCTAPRequireBytes(params map[any]any, key int, name string) ([]byte, error) {
	value, err := fidoCTAPRequire(params, key, name)
	if err != nil {
		return nil, err
	}
	data, ok := fidoCTAPAsBytes(value)
	if !ok {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "参数类型不正确: %s", name)
	}
	return data, nil
}

// --------------------------------------------------------------------------- //
// GetInfo
// --------------------------------------------------------------------------- //

// fidoCTAPGetInfo 生成 authenticatorGetInfo 的 CBOR 响应字节串。
// pinMode 为 "builtin" 时声明 uv=true / clientPin=false，否则走 clientPIN。
func fidoCTAPGetInfo(pinMode string) ([]byte, error) {
	clientPIN := !fidoCTAPIsBuiltinMode(pinMode)
	options := map[any]any{
		"rk":        true,
		"up":        true,
		"uv":        !clientPIN,
		"plat":      false,
		"clientPin": clientPIN,
	}
	if clientPIN {
		// CTAP2.1：声明支持带权限的 pinUvAuthToken，平台据此改用
		// getPinUvAuthTokenUsingPinWithPermissions（0x09）而不是旧 getPinToken。
		options["pinUvAuthToken"] = true
	}
	info := map[any]any{
		1:    []string{"FIDO_2_0", "FIDO_2_1"},
		3:    []byte(fidoCTAPAAGUID),
		4:    options,
		5:    fidoCTAPMaxMessageSize,
		9:    []string{"usb"},
		0x0A: []any{map[any]any{"type": "public-key", "alg": fidoCTAPAlgorithmES256}},
	}
	if clientPIN {
		info[6] = append([]int(nil), fidoSupportedProtocols...)
	}
	return fidoCTAPEncodeResponseMap(info)
}

// --------------------------------------------------------------------------- //
// pinUvAuthParam 校验
// --------------------------------------------------------------------------- //

func fidoCTAPRequireUV(params map[any]any, pin *fidoPinProtocol, pinMode string,
	clientDataHash []byte, paramKey, protocolKey int, uvOK bool, requiredPermission byte) error {
	if fidoCTAPIsBuiltinMode(pinMode) {
		return nil
	}
	if uvOK {
		return nil
	}
	if pin == nil || len(pin.pinToken) == 0 {
		return fidoCTAPErrorf(fidoCTAPStatusPINRequired, "需要 PIN（还没有有效的 pinToken）")
	}
	if !pin.hasPermission(requiredPermission) {
		return fidoCTAPErrorf(fidoCTAPStatusPINAuthInvalid, "pinUvAuthToken 权限不足")
	}
	rawParam, ok := fidoMapGet(params, paramKey)
	if !ok || !fidoCTAPTruthy(rawParam) {
		return fidoCTAPErrorf(fidoCTAPStatusPINRequired, "请求里没有 pinUvAuthParam")
	}
	param, ok := fidoCTAPAsBytes(rawParam)
	if !ok {
		return fidoCTAPErrorf(fidoCTAPStatusPINAuthInvalid, "pinUvAuthParam 格式不正确")
	}
	if rawProtocol, exists := fidoMapGet(params, protocolKey); exists && rawProtocol != nil {
		protocol, ok := fidoAsInt(rawProtocol)
		if !ok || protocol != pin.protocol {
			return fidoCTAPErrorf(fidoCTAPStatusPINAuthInvalid, "pinUvAuthProtocol 不一致")
		}
	}
	if !pin.checkTokenAuth(param, clientDataHash) {
		return fidoCTAPErrorf(fidoCTAPStatusPINAuthInvalid, "pinUvAuthParam 校验失败")
	}
	return nil
}

// --------------------------------------------------------------------------- //
// authenticatorData / COSE
// --------------------------------------------------------------------------- //

// fidoCTAPBuildAuthData 拼 authenticatorData；coseKey 为 nil 时是断言
// （无 attestedCredentialData），否则附带 AAGUID + credentialId + COSE_Key。
func fidoCTAPBuildAuthData(rpID string, flags byte, counter uint32,
	credentialID []byte, coseKey map[any]any) ([]byte, error) {
	digest := sha256.Sum256([]byte(rpID))
	var buf bytes.Buffer
	buf.Write(digest[:])
	buf.WriteByte(flags & 0xFF)
	var rawCounter [4]byte
	binary.BigEndian.PutUint32(rawCounter[:], counter)
	buf.Write(rawCounter[:])
	if coseKey != nil {
		buf.WriteString(fidoCTAPAAGUID)
		if len(credentialID) > 0xFFFF {
			return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "credentialId 过长")
		}
		var rawLen [2]byte
		binary.BigEndian.PutUint16(rawLen[:], uint16(len(credentialID)))
		buf.Write(rawLen[:])
		buf.Write(credentialID)
		encoded, err := fidoCBOREncode(coseKey)
		if err != nil {
			return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "CBOR 编码失败: %v", err)
		}
		buf.Write(encoded)
	}
	return buf.Bytes(), nil
}

func fidoCTAPCoseP256(publicX, publicY []byte) map[any]any {
	return map[any]any{
		1:  2,
		3:  fidoCTAPAlgorithmES256,
		-1: 1,
		-2: append([]byte(nil), publicX...),
		-3: append([]byte(nil), publicY...),
	}
}

// --------------------------------------------------------------------------- //
// MakeCredential
// --------------------------------------------------------------------------- //

func (s *fidoCTAPSession) makeCredential(rawParams []byte) ([]byte, error) {
	params, err := fidoCTAPDecodeParams(rawParams)
	if err != nil {
		return nil, err
	}
	clientDataHash, err := fidoCTAPRequireBytes(params, 1, "clientDataHash")
	if err != nil {
		return nil, err
	}
	if err := fidoCTAPRequireUV(params, s.Pin, s.PinMode, clientDataHash,
		fidoCTAPMCPinUvAuthParam, fidoCTAPMCPinUvAuthProtocol, s.UVOK, fidoPermissionMC); err != nil {
		return nil, err
	}
	rawRP, err := fidoCTAPRequire(params, 2, "rp")
	if err != nil {
		return nil, err
	}
	rawUser, err := fidoCTAPRequire(params, 3, "user")
	if err != nil {
		return nil, err
	}
	rawAlgorithms, err := fidoCTAPRequire(params, 4, "pubKeyCredParams")
	if err != nil {
		return nil, err
	}
	rp, ok := fidoMapAny(rawRP)
	if !ok {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "rp.id 不能为空")
	}
	rpIDValue, _ := fidoMapGet(rp, "id")
	if !fidoCTAPTruthy(rpIDValue) {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "rp.id 不能为空")
	}
	rpID := fidoCTAPAsString(rpIDValue)

	user, ok := fidoMapAny(rawUser)
	if !ok {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "user.id 不能为空")
	}
	userIDValue, _ := fidoMapGet(user, "id")
	if !fidoCTAPTruthy(userIDValue) {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "user.id 不能为空")
	}
	userID, ok := fidoCTAPAsBytes(userIDValue)
	if !ok {
		userID = []byte(fidoCTAPAsString(userIDValue))
	}

	supported := false
	for _, item := range fidoCTAPAsList(rawAlgorithms) {
		itemMap, ok := fidoMapAny(item)
		if !ok {
			continue
		}
		rawAlg, _ := fidoMapGet(itemMap, "alg")
		alg, _ := fidoAsInt(rawAlg)
		typ := "public-key"
		if rawType, exists := fidoMapGet(itemMap, "type"); exists {
			typ = fidoCTAPAsString(rawType)
		}
		if alg == fidoCTAPAlgorithmES256 && typ == "public-key" {
			supported = true
			break
		}
	}
	if !supported {
		return nil, fidoCTAPErrorf(fidoCTAPStatusUnsupportedAlgorithm, "只支持 ES256(-7)")
	}

	if rawExclude, exists := fidoMapGet(params, 5); exists && fidoCTAPTruthy(rawExclude) {
		for _, item := range fidoCTAPAsList(rawExclude) {
			itemMap, ok := fidoMapAny(item)
			if !ok {
				continue
			}
			credValue, _ := fidoMapGet(itemMap, "id")
			if !fidoCTAPTruthy(credValue) {
				continue
			}
			credID, ok := fidoCTAPAsBytes(credValue)
			if !ok {
				continue
			}
			found, err := s.Backend.FindByCredentialID(credID)
			if err != nil {
				return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "%v", err)
			}
			if found {
				return nil, fidoCTAPErrorf(fidoCTAPStatusCredentialExcluded, "该凭据已存在")
			}
		}
	}

	rk := true
	if rawOptions, exists := fidoMapGet(params, 7); exists {
		if options, ok := fidoMapAny(rawOptions); ok {
			if value, hasRK := fidoMapGet(options, "rk"); hasRK {
				rk = fidoCTAPTruthy(value)
			}
		}
	}

	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "生成凭据密钥失败: %v", err)
	}
	privateValue := make([]byte, 32)
	privateKey.D.FillBytes(privateValue)
	publicX := make([]byte, 32)
	publicY := make([]byte, 32)
	privateKey.PublicKey.X.FillBytes(publicX)
	privateKey.PublicKey.Y.FillBytes(publicY)

	credentialID := make([]byte, 32)
	if _, err := rand.Read(credentialID); err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "生成 credentialId 失败: %v", err)
	}

	rpName := rpID
	if rawName, exists := fidoMapGet(rp, "name"); exists && fidoCTAPTruthy(rawName) {
		rpName = fidoCTAPAsString(rawName)
	}
	meta := fidoCTAPCredentialMeta{
		RPID:            rpID,
		RPName:          rpName,
		UserID:          append([]byte(nil), userID...),
		UserName:        fidoCTAPMapOptionalString(user, "name"),
		UserDisplayName: fidoCTAPMapOptionalString(user, "displayName"),
		CredentialID:    append([]byte(nil), credentialID...),
		Algorithm:       fidoCTAPAlgorithmES256,
		Counter:         0,
		Discoverable:    rk,
		Transports:      []string{"usb"},
		BackupEligible:  false,
		BackupState:     false,
	}
	secret := make([]byte, 1+len(privateValue))
	secret[0] = fidoCTAPKeyKindP256
	copy(secret[1:], privateValue)
	if err := s.Backend.AddCredential(s.MasterKey, meta, secret); err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "%v", err)
	}

	coseKey := fidoCTAPCoseP256(publicX, publicY)
	authData, err := fidoCTAPBuildAuthData(rpID, fidoCTAPFlagUP|fidoCTAPFlagUV|fidoCTAPFlagAT,
		0, credentialID, coseKey)
	if err != nil {
		return nil, err
	}
	return fidoCTAPEncodeResponseMap(map[any]any{
		1: "none",
		2: authData,
		3: map[any]any{},
	})
}

// --------------------------------------------------------------------------- //
// GetAssertion
// --------------------------------------------------------------------------- //

func (s *fidoCTAPSession) getAssertion(rawParams []byte) ([]byte, error) {
	params, err := fidoCTAPDecodeParams(rawParams)
	if err != nil {
		return nil, err
	}
	rawRPID, err := fidoCTAPRequire(params, 1, "rpId")
	if err != nil {
		return nil, err
	}
	rpID := fidoCTAPAsString(rawRPID)
	clientDataHash, err := fidoCTAPRequireBytes(params, 2, "clientDataHash")
	if err != nil {
		return nil, err
	}
	if err := fidoCTAPRequireUV(params, s.Pin, s.PinMode, clientDataHash,
		fidoCTAPGAPinUvAuthParam, fidoCTAPGAPinUvAuthProtocol, s.UVOK, fidoPermissionGA); err != nil {
		return nil, err
	}
	if !fidoCTAPIsBuiltinMode(s.PinMode) && !s.UVOK && s.Pin != nil && !s.Pin.matchesRPID(rpID) {
		return nil, fidoCTAPErrorf(fidoCTAPStatusPINAuthInvalid, "pinUvAuthToken 与 RP ID 不匹配")
	}

	var allowIDs [][]byte
	if rawAllow, exists := fidoMapGet(params, 3); exists && fidoCTAPTruthy(rawAllow) {
		for _, item := range fidoCTAPAsList(rawAllow) {
			itemMap, ok := fidoMapAny(item)
			if !ok {
				continue
			}
			idValue, _ := fidoMapGet(itemMap, "id")
			if !fidoCTAPTruthy(idValue) {
				continue
			}
			if idBytes, ok := fidoCTAPAsBytes(idValue); ok {
				allowIDs = append(allowIDs, idBytes)
			}
		}
	}

	entries, err := s.Backend.FindForRP(rpID, allowIDs)
	if err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "%v", err)
	}
	if len(entries) == 0 {
		return nil, fidoCTAPErrorf(fidoCTAPStatusNoCredentials, "没有匹配的凭据")
	}
	entry := entries[0]
	meta := entry.Meta
	secret, err := s.Backend.GetSecret(s.MasterKey, entry.UUID)
	if err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "%v", err)
	}
	if len(secret) != 1+32 || secret[0] != fidoCTAPKeyKindP256 {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "凭据算法不受支持")
	}
	rawKey := secret[1:]
	d := new(big.Int).SetBytes(rawKey)
	curve := elliptic.P256()
	if d.Sign() <= 0 || d.Cmp(curve.Params().N) >= 0 {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "凭据算法不受支持")
	}
	publicX, publicY := curve.ScalarBaseMult(rawKey)
	privateKey := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{Curve: curve, X: publicX, Y: publicY},
		D:         d,
	}

	counter, err := s.Backend.BumpCounter(entry.UUID)
	if err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "%v", err)
	}
	authData, err := fidoCTAPBuildAuthData(rpID, fidoCTAPFlagUP|fidoCTAPFlagUV, counter, nil, nil)
	if err != nil {
		return nil, err
	}
	signed := make([]byte, 0, len(authData)+len(clientDataHash))
	signed = append(signed, authData...)
	signed = append(signed, clientDataHash...)
	digest := sha256.Sum256(signed)
	signature, err := ecdsa.SignASN1(rand.Reader, privateKey, digest[:])
	if err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "签名失败: %v", err)
	}

	assertion := map[any]any{
		1: map[any]any{
			"type": "public-key",
			"id":   append([]byte(nil), meta.CredentialID...),
		},
		2: authData,
		3: signature,
	}
	if len(meta.UserID) > 0 {
		userEntity := map[any]any{"id": append([]byte(nil), meta.UserID...)}
		if meta.UserName != "" {
			userEntity["name"] = meta.UserName
		}
		if meta.UserDisplayName != "" {
			userEntity["displayName"] = meta.UserDisplayName
		}
		assertion[4] = userEntity
	}
	if len(entries) > 1 {
		assertion[5] = len(entries)
	}
	return fidoCTAPEncodeResponseMap(assertion)
}

// --------------------------------------------------------------------------- //
// authenticatorClientPIN（0x06）
// --------------------------------------------------------------------------- //

// fidoCTAPClientPIN 对应 Python FidoCtap.client_pin。
func fidoCTAPClientPIN(rawParams []byte, pin *fidoPinProtocol, verifier *fidoCTAPPinVerifier) ([]byte, error) {
	if verifier == nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusPINNotSet, "未启用 clientPIN")
	}
	params, err := fidoCTAPDecodeParams(rawParams)
	if err != nil {
		return nil, err
	}
	rawSubCommand, err := fidoCTAPRequire(params, 2, "subCommand")
	if err != nil {
		return nil, err
	}
	subCommand, ok := fidoAsInt(rawSubCommand)
	if !ok {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "参数类型不正确: subCommand")
	}
	if pin == nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "clientPIN 上下文不可用")
	}

	switch subCommand {
	case fidoCTAPClientPINGetRetries:
		state := verifier.retries()
		switch state.Status {
		case "not_set":
			return nil, fidoCTAPErrorf(fidoCTAPStatusPINNotSet, "还没有可用的 PIN")
		case "locked":
			return nil, fidoCTAPErrorf(fidoCTAPStatusPINBlocked, "PIN 已锁定")
		}
		return fidoCTAPEncodeResponseMap(map[any]any{3: state.Retries})

	case fidoCTAPClientPINGetKeyAgreement:
		protocolArg, _ := fidoMapGet(params, 1)
		coseKey, err := pin.begin(protocolArg)
		if err != nil {
			return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "%v", err)
		}
		return fidoCTAPEncodeResponseMap(map[any]any{1: coseKey})

	case fidoCTAPClientPINSetPIN:
		return fidoCTAPClientPINSet(params, pin, verifier)

	case fidoCTAPClientPINGetToken:
		return fidoCTAPClientPINToken(params, pin, verifier, fidoPermissionAll, "")
	case fidoCTAPClientPINGetTokenWithPerms:
		rawPermissions, ok := fidoMapGet(params, 9)
		if !ok || !fidoCTAPTruthy(rawPermissions) {
			return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "缺少 permissions")
		}
		value, ok := fidoAsInt(rawPermissions)
		if !ok || value <= 0 || value > 0xFF {
			return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "permissions 格式不正确")
		}
		permissions := byte(value)
		if permissions&(fidoPermissionMC|fidoPermissionGA) == 0 {
			return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "permissions 不包含支持的权限")
		}
		rpID := ""
		if rawRPID, exists := fidoMapGet(params, 0x0A); exists && fidoCTAPTruthy(rawRPID) {
			text, ok := rawRPID.(string)
			if !ok {
				return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "permissions RP ID 格式不正确")
			}
			rpID = text
		}
		return fidoCTAPClientPINToken(params, pin, verifier, permissions, rpID)

	case fidoCTAPClientPINChangePIN:
		return nil, fidoCTAPErrorf(fidoCTAPStatusNotAllowed, "请在主程序里修改卡片 PIN")
	case fidoCTAPClientPINGetTokenUV, fidoCTAPClientPINGetUVRetries:
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidSubcommand, "不支持内置 UV")
	default:
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidSubcommand,
			"未知 clientPIN 子命令 0x%02X", subCommand)
	}
}

func fidoCTAPClientPINSet(params map[any]any, pin *fidoPinProtocol, verifier *fidoCTAPPinVerifier) ([]byte, error) {
	rawKeyAgreement, hasKeyAgreement := fidoMapGet(params, 3)
	rawNewPinEnc, hasNewPinEnc := fidoMapGet(params, 5)
	if !hasKeyAgreement || !fidoCTAPTruthy(rawKeyAgreement) ||
		!hasNewPinEnc || !fidoCTAPTruthy(rawNewPinEnc) {
		return nil, fidoCTAPErrorf(fidoCTAPStatusMissingParameter, "缺少 keyAgreement / newPinEnc")
	}
	newPinEnc, ok := fidoCTAPAsBytes(rawNewPinEnc)
	if !ok {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "newPinEnc 格式不正确")
	}
	protocolArg, _ := fidoMapGet(params, 1)
	if _, err := pin.agree(protocolArg, rawKeyAgreement); err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "%v", err)
	}
	if rawPinAuth, exists := fidoMapGet(params, 4); exists && fidoCTAPTruthy(rawPinAuth) {
		pinAuth, ok := fidoCTAPAsBytes(rawPinAuth)
		if !ok || !pin.checkAuth(pinAuth, newPinEnc) {
			return nil, fidoCTAPErrorf(fidoCTAPStatusPINAuthInvalid, "pinAuth 校验失败")
		}
	}
	newPIN, err := pin.decryptNewPin(newPinEnc)
	if err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "%v", err)
	}
	if len(newPIN) > fidoMaxPINBytes || utf8.RuneCountInString(newPIN) < fidoMinPINRunes {
		return nil, fidoCTAPErrorf(fidoCTAPStatusPINPolicyViolation, "PIN 需为 4 个字符以上且不超过 63 字节")
	}
	state := verifier.setPIN(newPIN)
	switch state.Status {
	case "locked":
		message := state.Message
		if message == "" {
			message = "PIN 已锁定"
		}
		return nil, fidoCTAPErrorf(fidoCTAPStatusPINBlocked, "%s", message)
	case "not_allowed":
		message := state.Message
		if message == "" {
			message = "PIN 已设置"
		}
		return nil, fidoCTAPErrorf(fidoCTAPStatusNotAllowed, "%s", message)
	case "error":
		message := state.Message
		if message == "" {
			message = "卡片 PIN 校验失败"
		}
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "%s", message)
	case "ok":
		return fidoCTAPEncodeResponseMap(map[any]any{})
	default:
		message := state.Message
		if message == "" {
			message = "PIN 不正确"
		}
		return nil, fidoCTAPErrorf(fidoCTAPStatusPINInvalid, "%s", message)
	}
}

func fidoCTAPClientPINToken(params map[any]any, pin *fidoPinProtocol, verifier *fidoCTAPPinVerifier, permissions byte, rpID string) ([]byte, error) {
	rawKeyAgreement, hasKeyAgreement := fidoMapGet(params, 3)
	rawPinHashEnc, hasPinHashEnc := fidoMapGet(params, 6)
	if !hasKeyAgreement || !fidoCTAPTruthy(rawKeyAgreement) ||
		!hasPinHashEnc || !fidoCTAPTruthy(rawPinHashEnc) {
		return nil, fidoCTAPErrorf(fidoCTAPStatusMissingParameter, "缺少 keyAgreement / pinHashEnc")
	}
	pinHashEnc, ok := fidoCTAPAsBytes(rawPinHashEnc)
	if !ok {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "pinHashEnc 格式不正确")
	}
	protocolArg, _ := fidoMapGet(params, 1)
	if _, err := pin.agree(protocolArg, rawKeyAgreement); err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "%v", err)
	}
	if rawPinAuth, exists := fidoMapGet(params, 4); exists && fidoCTAPTruthy(rawPinAuth) {
		pinAuth, ok := fidoCTAPAsBytes(rawPinAuth)
		if !ok || !pin.checkAuth(pinAuth, pinHashEnc) {
			return nil, fidoCTAPErrorf(fidoCTAPStatusPINAuthInvalid, "pinAuth 校验失败")
		}
	}
	digest, err := pin.decryptPinHash(pinHashEnc)
	if err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidParameter, "%v", err)
	}
	state := verifier.token(digest)
	switch state.Status {
	case "not_set":
		return nil, fidoCTAPErrorf(fidoCTAPStatusPINNotSet, "还没有可用的 PIN")
	case "locked":
		message := state.Message
		if message == "" {
			message = "PIN 已锁定"
		}
		return nil, fidoCTAPErrorf(fidoCTAPStatusPINBlocked, "%s", message)
	case "ok":
		// 继续生成 token
	default:
		message := state.Message
		if message == "" {
			message = "PIN 不正确"
		}
		return nil, fidoCTAPErrorf(fidoCTAPStatusPINInvalid, "%s", message)
	}
	encrypted, err := pin.encryptToken(nil, permissions, rpID)
	if err != nil {
		return nil, fidoCTAPErrorf(fidoCTAPStatusOther, "%v", err)
	}
	return fidoCTAPEncodeResponseMap(map[any]any{2: encrypted})
}

// --------------------------------------------------------------------------- //
// 命令分发
// --------------------------------------------------------------------------- //

// Handle 对应 Python FidoCtap.handle：处理一条 CTAP2 命令，返回 CBOR 响应字节串。
// CTAP 层面的错误以 *fidoCTAPError 返回；缺少会话时返回 *fidoCTAPPinRequiredError。
func (s *fidoCTAPSession) Handle(command byte, rawParams []byte) ([]byte, error) {
	switch command {
	case fidoCTAPCommandGetInfo:
		return fidoCTAPGetInfo(s.pinMode())
	case fidoCTAPCommandReset:
		// 规范允许返回 NOT_ALLOWED；刻意不支持通过协议清空所有凭据。
		return nil, fidoCTAPErrorf(fidoCTAPStatusNotAllowed, "不支持通过协议重置")
	case fidoCTAPCommandClientPIN:
		if s == nil || s.PinVerifier == nil {
			return nil, fidoCTAPErrorf(fidoCTAPStatusPINNotSet, "未启用 clientPIN")
		}
		return fidoCTAPClientPIN(rawParams, s.Pin, s.PinVerifier)
	case fidoCTAPCommandGetNextAssertion:
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidCommand, "只返回一条断言")
	case fidoCTAPCommandMakeCredential, fidoCTAPCommandGetAssertion:
		if s == nil || s.Backend == nil || len(s.MasterKey) == 0 {
			return nil, &fidoCTAPPinRequiredError{}
		}
		if command == fidoCTAPCommandMakeCredential {
			return s.makeCredential(rawParams)
		}
		return s.getAssertion(rawParams)
	default:
		return nil, fidoCTAPErrorf(fidoCTAPStatusInvalidCommand, "未知命令 0x%02X", command)
	}
}

// fidoCTAPHandle 是 Handle 的包级入口，签名与 Python FidoCtap.handle 对齐。
func fidoCTAPHandle(command byte, rawParams []byte, session *fidoCTAPSession) ([]byte, error) {
	return session.Handle(command, rawParams)
}

// ProcessMessage 处理一条 CTAP2 请求体（[1 字节命令码][CBOR 参数]），
// 返回 CTAP2 响应帧：
//   - 成功：[0x00][CBOR 响应数据]
//   - 失败：[状态码]（需要 PIN 时为 0x36）
func (s *fidoCTAPSession) ProcessMessage(data []byte) []byte {
	if len(data) == 0 {
		return []byte{fidoCTAPStatusInvalidCommand}
	}
	result, err := s.Handle(data[0], data[1:])
	if err != nil {
		if code, ok := fidoCTAPStatusCode(err); ok {
			return []byte{byte(code)}
		}
		if fidoCTAPIsPinRequired(err) {
			return []byte{fidoCTAPStatusPINRequired}
		}
		return []byte{fidoCTAPStatusOther}
	}
	return fidoCTAPEncodeMessage(fidoCTAPStatusOK, result)
}
