package backend

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	cloudTimeout      = 15 * time.Second
	cloudMaxBody      = 64 << 20
	cloudExistsMarker = "0x80092005"
)

// errCloudInvalid 对应 Python 侧被 cert_action 统一归类为
// msg_code_invalid / msg_cloud_data 的错误（协议错误、解密失败等）。
var errCloudInvalid = errors.New("cloud: invalid response")

// cloudTransportError 对应 requests.RequestException 子类；仅把类型名
// 交给 msg_cloud_net 模板，不暴露底层包含 URL 等细节的错误文本。
type cloudTransportError struct{ kind string }

func (e *cloudTransportError) Error() string { return "cloud: " + e.kind }

var cloudHTTPClient = &http.Client{
	Timeout: cloudTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// cloudTempDir 与 cloudApplyPFX 用于测试隔离，默认不落系统证书存储。
var cloudTempDir = os.TempDir

var cloudApplyPFX = func(c *Client, path, password string) (string, bool) {
	out, err := cardCommand("certutil.exe", "-csp", defaultProvider, "-p", password, "-importpfx", path)
	return out, err == nil
}

var (
	cloudSessionsMu sync.Mutex
	cloudSessions   = map[*Client]*ecdh.PrivateKey{}
)

func cloudLabel(c *Client, key string) string {
	if c != nil && c.labels != nil {
		if text, ok := c.labels[key]; ok && text != "" {
			return text
		}
	}
	return key
}

func cloudNetLabel(c *Client, kind string) string {
	template := cloudLabel(c, "msg_cloud_net")
	if strings.Contains(template, "%") {
		formatted := fmt.Sprintf(template, kind)
		if !strings.Contains(formatted, "%!") {
			return formatted
		}
	}
	return template
}

func cloudSetExchange(c *Client, key *ecdh.PrivateKey) {
	cloudSessionsMu.Lock()
	defer cloudSessionsMu.Unlock()
	if key == nil {
		delete(cloudSessions, c)
		return
	}
	cloudSessions[c] = key
}

func cloudGetExchange(c *Client) *ecdh.PrivateKey {
	cloudSessionsMu.Lock()
	defer cloudSessionsMu.Unlock()
	return cloudSessions[c]
}

func cloudClearExchange(c *Client) {
	cloudSessionsMu.Lock()
	defer cloudSessionsMu.Unlock()
	delete(cloudSessions, c)
}

func cloudGenerateExchange() (*ecdh.PrivateKey, error) {
	return ecdh.X25519().GenerateKey(rand.Reader)
}

// cloudNormalizeCode 与 Module/Cryptography.py 的 normalize_code 保持一致。
func cloudNormalizeCode(in string) string {
	up := strings.ToUpper(in)
	var b strings.Builder
	for _, r := range up {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') {
			switch r {
			case 'O':
				r = '0'
			case 'I', 'L':
				r = '1'
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// cloudCodeKey 对应 Crypto.code_key（PBKDF2-HMAC-SHA256，32 字节）。
func cloudCodeKey(code string, salt []byte, iterations int) ([]byte, error) {
	if iterations < 1 {
		return nil, errCloudInvalid
	}
	key, err := pbkdf2.Key(sha256.New, cloudNormalizeCode(code), salt, iterations, 32)
	if err != nil {
		return nil, errCloudInvalid
	}
	return key, nil
}

// cloudBase64 模拟 base64.b64decode(validate=False)：忽略非字母表字符，
// 但仍要求正确的 '=' 填充。
func cloudBase64(text string) ([]byte, error) {
	clean := make([]byte, 0, len(text))
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= 0x80 {
			return nil, errCloudInvalid
		}
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '/' || c == '=' {
			clean = append(clean, c)
		}
	}
	data, err := base64.StdEncoding.DecodeString(string(clean))
	if err != nil {
		return nil, errCloudInvalid
	}
	return data, nil
}

func cloudAESEncrypt(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errCloudInvalid
	}
	padding := aes.BlockSize - len(plaintext)%aes.BlockSize
	padded := make([]byte, len(plaintext)+padding)
	copy(padded, plaintext)
	for i := len(plaintext); i < len(padded); i++ {
		padded[i] = byte(padding)
	}
	out := make([]byte, len(padded))
	iv := make([]byte, aes.BlockSize) // 与 Python 相同：固定全零 IV
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, padded)
	return out, nil
}

func cloudAESDecrypt(key, ciphertext []byte) ([]byte, error) {
	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, errCloudInvalid
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errCloudInvalid
	}
	out := make([]byte, len(ciphertext))
	iv := make([]byte, aes.BlockSize)
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, ciphertext)
	pad := int(out[len(out)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(out) {
		return nil, errCloudInvalid
	}
	for _, b := range out[len(out)-pad:] {
		if int(b) != pad {
			return nil, errCloudInvalid
		}
	}
	return out[:len(out)-pad], nil
}

func cloudExchangeShared(private *ecdh.PrivateKey, peerBase64 string) ([]byte, error) {
	raw, err := cloudBase64(peerBase64)
	if err != nil {
		return nil, err
	}
	peer, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil, errCloudInvalid
	}
	shared, err := private.ECDH(peer)
	if err != nil {
		return nil, errCloudInvalid
	}
	return shared, nil
}

func cloudClientError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return &cloudTransportError{kind: "Timeout"}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &cloudTransportError{kind: "Timeout"}
	}
	var verifyErr *tls.CertificateVerificationError
	if errors.As(err, &verifyErr) {
		return &cloudTransportError{kind: "SSLError"}
	}
	var unknownErr x509.UnknownAuthorityError
	if errors.As(err, &unknownErr) {
		return &cloudTransportError{kind: "SSLError"}
	}
	var hostErr x509.HostnameError
	if errors.As(err, &hostErr) {
		return &cloudTransportError{kind: "SSLError"}
	}
	var headerErr tls.RecordHeaderError
	if errors.As(err, &headerErr) {
		return &cloudTransportError{kind: "SSLError"}
	}
	return &cloudTransportError{kind: "ConnectionError"}
}

func cloudFetch(client *http.Client, rawURL, field, value string) ([]byte, error) {
	uri := strings.TrimSpace(rawURL)
	parsed, err := url.Parse(uri)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") {
		return nil, errCloudInvalid
	}
	if parsed.Host == "" {
		return nil, &cloudTransportError{kind: "InvalidURL"}
	}
	if client == nil {
		client = cloudHTTPClient
	}
	form := url.Values{}
	form.Set(field, value)
	req, err := http.NewRequest(http.MethodGet, uri, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, &cloudTransportError{kind: "InvalidURL"}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// 与 requests.get(..., allow_redirects=False) 一致，始终不跟随重定向。
	cl := *client
	cl.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, cloudClientError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errCloudInvalid
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, cloudMaxBody+1))
	if err != nil {
		return nil, cloudClientError(err)
	}
	if len(body) > cloudMaxBody {
		return nil, errCloudInvalid
	}
	return body, nil
}

func cloudJSONTruthy(raw json.RawMessage) bool {
	if len(bytes.TrimSpace(raw)) == 0 {
		return false
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return true
}

func cloudJSONString(obj map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := obj[key]
	if !ok {
		return "", false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '"' {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

func cloudIterations(raw json.RawMessage) (int, bool) {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return 0, false
	}
	wasString := strings.HasPrefix(text, `"`)
	if wasString {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return 0, false
		}
		text = strings.TrimSpace(s)
		if text == "" {
			return 0, false
		}
	}
	if n, err := strconv.Atoi(text); err == nil {
		return n, n > 0 && n <= math.MaxInt32
	}
	if wasString {
		return 0, false
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 1 || f > math.MaxInt32 {
		return 0, false
	}
	return int(f), true
}

func cloudWriteAndImport(c *Client, raw []byte, password string) (string, bool, error) {
	dir, err := os.MkdirTemp(cloudTempDir(), "tpm-cloud-")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "import.pfx")
	if err = os.WriteFile(path, raw, 0o600); err != nil {
		return "", false, err
	}
	defer func() {
		// 覆写销毁临时文件中的私钥材料。
		if file, e := os.OpenFile(path, os.O_WRONLY, 0); e == nil {
			zeros := make([]byte, len(raw))
			_, _ = file.WriteAt(zeros, 0)
			_ = file.Close()
		}
	}()
	text, ok := cloudApplyPFX(c, path, password)
	return text, ok, nil
}

func (c *Client) cloudImportData(p Values) (string, bool, error) {
	rawURL, ok := p["url"]
	if !ok {
		return "", false, errCloudInvalid
	}
	kind := p["type"]
	var field, value string
	var private *ecdh.PrivateKey
	if kind == "code" {
		code, ok := p["password"]
		if !ok {
			return "", false, errCloudInvalid
		}
		field, value = "code", strings.TrimSpace(code)
	} else {
		private = cloudGetExchange(c)
		if private == nil {
			return "", false, errCloudInvalid
		}
		public, ok := p["public"]
		if !ok {
			return "", false, errCloudInvalid
		}
		field, value = "pubkey", public
	}
	body, err := cloudFetch(cloudHTTPClient, rawURL, field, value)
	if err != nil {
		return "", false, err
	}
	var root map[string]json.RawMessage
	if err = json.Unmarshal(body, &root); err != nil {
		var syntaxErr *json.SyntaxError
		if errors.As(err, &syntaxErr) || errors.Is(err, io.ErrUnexpectedEOF) {
			return "", false, &cloudTransportError{kind: "JSONDecodeError"}
		}
		return "", false, errCloudInvalid
	}
	if !cloudJSONTruthy(root["flag"]) {
		return "", false, errCloudInvalid
	}
	dataRaw, ok := root["data"]
	if !ok {
		return "", false, errCloudInvalid
	}
	var data map[string]json.RawMessage
	if err = json.Unmarshal(dataRaw, &data); err != nil || data == nil {
		return "", false, errCloudInvalid
	}
	var raw []byte
	var password string
	if kind == "code" {
		saltText, ok := cloudJSONString(data, "salt")
		if !ok {
			return "", false, errCloudInvalid
		}
		iterRaw, ok := data["iterations"]
		if !ok {
			return "", false, errCloudInvalid
		}
		iterations, ok := cloudIterations(iterRaw)
		if !ok {
			return "", false, errCloudInvalid
		}
		vaultsText, ok := cloudJSONString(data, "vaults")
		if !ok {
			return "", false, errCloudInvalid
		}
		salt, err := cloudBase64(saltText)
		if err != nil {
			return "", false, err
		}
		vaults, err := cloudBase64(vaultsText)
		if err != nil {
			return "", false, err
		}
		key, err := cloudCodeKey(value, salt, iterations)
		if err != nil {
			return "", false, err
		}
		plain, err := cloudAESDecrypt(key, vaults)
		if err != nil {
			return "", false, err
		}
		plain = bytes.TrimPrefix(plain, []byte{0xef, 0xbb, 0xbf})
		var content map[string]json.RawMessage
		if err = json.Unmarshal(plain, &content); err != nil || content == nil {
			return "", false, errCloudInvalid
		}
		pfxText, ok := cloudJSONString(content, "pfx")
		if !ok {
			return "", false, errCloudInvalid
		}
		raw, err = cloudBase64(pfxText)
		if err != nil {
			return "", false, err
		}
		if _, exists := content["pfxkey"]; exists {
			password, ok = cloudJSONString(content, "pfxkey")
			if !ok {
				return "", false, errCloudInvalid
			}
		}
	} else {
		pubText, ok := cloudJSONString(data, "pubkey")
		if !ok {
			return "", false, errCloudInvalid
		}
		vaultsText, ok := cloudJSONString(data, "vaults")
		if !ok {
			return "", false, errCloudInvalid
		}
		password, ok = cloudJSONString(data, "pfxkey")
		if !ok {
			return "", false, errCloudInvalid
		}
		shared, err := cloudExchangeShared(private, pubText)
		if err != nil {
			return "", false, err
		}
		vaults, err := cloudBase64(vaultsText)
		if err != nil {
			return "", false, err
		}
		raw, err = cloudAESDecrypt(shared, vaults)
		if err != nil {
			return "", false, err
		}
	}
	text, ok, err := cloudWriteAndImport(c, raw, password)
	if err != nil {
		return "", false, err
	}
	return text, ok, nil
}

// cloudExchange 生成 X25519 交换密钥并返回 base64 公钥（Result.Copy）。
func (c *Client) cloudExchange() Result {
	key, err := cloudGenerateExchange()
	if err != nil {
		return Result{Error: cloudLabel(c, "fail")}
	}
	cloudSetExchange(c, key)
	return Result{Copy: base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())}
}

// cloudImport 处理取件码（type=code）与交换密钥（type=exchange）云端导入。
func (c *Client) cloudImport(p Values) Result {
	if p["csp"] != "" {
		r, err := providers()
		if err != nil || !slices.Contains(r.Options, p["csp"]) {
			return Result{Error: cloudLabel(c, "msg_error_ut")}
		}
	}
	kind := p["type"]
	if kind != "code" && kind != "exchange" {
		return Result{Error: cloudLabel(c, "msg_error_ut")}
	}
	text, ok, err := c.cloudImportData(p)
	if err != nil {
		var transportErr *cloudTransportError
		if errors.As(err, &transportErr) {
			return Result{Error: cloudNetLabel(c, transportErr.kind)}
		}
		if kind == "code" {
			return Result{Error: cloudLabel(c, "msg_code_invalid")}
		}
		return Result{Error: cloudLabel(c, "msg_cloud_data")}
	}
	if !ok {
		return Result{Error: cloudLabel(c, "fail"), Detail: text}
	}
	cloudClearExchange(c)
	message := cloudLabel(c, "done")
	if strings.Contains(text, cloudExistsMarker) {
		message = cloudLabel(c, "msg_import_exists")
	}
	return Result{Message: message, Detail: text}
}

// cloudCall 供 Client.Call 接线：exchange 返回公钥，import 的 code/exchange 走云端导入。
func (c *Client) cloudCall(method string, p Values) (Result, bool) {
	switch method {
	case "exchange":
		return c.cloudExchange(), true
	case "import":
		if p["type"] == "code" || p["type"] == "exchange" {
			return c.cloudImport(p), true
		}
	}
	return Result{}, false
}
