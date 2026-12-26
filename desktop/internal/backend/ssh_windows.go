package backend

import (
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	sshMarker          = "tpmsmartcard:"
	settingSSHReg      = "ssh_agent_register"
	settingSSHCert     = "ssh_agent_cert"
	settingSSHName     = "ssh_agent_cert_name"
	settingSSHPEM      = "ssh_agent_cert_pem"
	settingSSHCertList = "ssh_agent_certs"
)

type sshEntry struct {
	DER   []byte
	Name  string
	Thumb string
	PEM   string
}

type sshRemembered struct {
	Thumb string `json:"thumb"`
	Name  string `json:"name"`
	Pem   string `json:"pem"`
}

type sshStoreCert struct {
	DER      []byte
	Thumb    string
	Name     string
	Provider string
}

func sshU32(n int) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(n))
	return b[:]
}

func sshString(data []byte) []byte {
	out := sshU32(len(data))
	return append(out, data...)
}

func sshMPInt(n *big.Int) []byte {
	if n == nil || n.Sign() == 0 {
		return sshString(nil)
	}
	body := n.Bytes()
	if body[0]&0x80 != 0 {
		body = append([]byte{0}, body...)
	}
	return sshString(body)
}

func sshPublicKey(der []byte) (string, []byte, error) {
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return "", nil, err
	}
	switch key := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		blob := sshString([]byte("ssh-rsa"))
		blob = append(blob, sshMPInt(big.NewInt(int64(key.E)))...)
		blob = append(blob, sshMPInt(key.N)...)
		return "ssh-rsa", blob, nil
	case *ecdsa.PublicKey:
		var alg, curveName string
		var half int
		switch key.Curve.Params().Name {
		case "P-256":
			alg, curveName, half = "ecdsa-sha2-nistp256", "nistp256", 32
		case "P-384":
			alg, curveName, half = "ecdsa-sha2-nistp384", "nistp384", 48
		case "P-521":
			alg, curveName, half = "ecdsa-sha2-nistp521", "nistp521", 66
		default:
			return "", nil, errors.New("不支持的椭圆曲线：" + key.Curve.Params().Name)
		}
		point := make([]byte, 1+half*2)
		point[0] = 4
		key.X.FillBytes(point[1 : 1+half])
		key.Y.FillBytes(point[1+half:])
		blob := sshString([]byte(alg))
		blob = append(blob, sshString([]byte(curveName))...)
		blob = append(blob, sshString(point)...)
		return alg, blob, nil
	default:
		return "", nil, fmt.Errorf("不支持的密钥类型：%T", cert.PublicKey)
	}
}

func sshComment(name, thumb string) string {
	if name == "" {
		name = "ssh"
	}
	if len(thumb) > 16 {
		thumb = thumb[:16]
	}
	comment := sshMarker + strings.ReplaceAll(name, " ", "_") + ":" + thumb
	comment = strings.NewReplacer("\r", " ", "\n", " ").Replace(comment)
	return strings.TrimSpace(comment)
}

func sshPublicKeyLine(alg string, blob []byte, name, thumb string) string {
	return strings.TrimSpace(fmt.Sprintf("%s %s %s", alg, base64.StdEncoding.EncodeToString(blob), sshComment(name, thumb)))
}

func sshKeyBlobBase64(der []byte) (string, error) {
	_, blob, err := sshPublicKey(der)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(blob), nil
}

func sshHomeDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home
	}
	return os.Getenv("USERPROFILE")
}

func sshDir() string {
	return filepath.Join(sshHomeDir(), ".ssh")
}

func authorizedKeysPath() string {
	return filepath.Join(sshDir(), "authorized_keys")
}

func splitSSHLines(text string) []string {
	if text == "" {
		return nil
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSuffix(text, "\n")
	return strings.Split(text, "\n")
}

func readAuthorizedKeys() []string {
	data, err := os.ReadFile(authorizedKeysPath())
	if err != nil {
		return nil
	}
	return splitSSHLines(string(data))
}

func readRegisteredLines() []string {
	var lines []string
	for _, line := range readAuthorizedKeys() {
		if strings.Contains(line, sshMarker) {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}

func sshIsRegistered(b64 string, lines []string) bool {
	for _, line := range lines {
		if strings.Contains(line, b64) {
			return true
		}
	}
	return false
}

func writeAuthorizedKeys(lines []string) error {
	if err := os.MkdirAll(sshDir(), 0700); err != nil {
		return err
	}
	path := authorizedKeysPath()
	text := strings.Join(lines, "\n")
	if text != "" {
		text += "\n"
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		return err
	}
	_ = os.Chmod(path, 0600)
	return nil
}

func sshSettingsPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "TPMSmartCard", "settings.json"), nil
}

func sshReadSettings(path string) (map[string]json.RawMessage, error) {
	settings := map[string]json.RawMessage{}
	if err := readJSON(path, &settings); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if settings == nil {
		return nil, errors.New("settings.json: invalid object")
	}
	return settings, nil
}

func sshReadRemembered(settings map[string]json.RawMessage) []sshRemembered {
	var items []sshRemembered
	if raw, ok := settings[settingSSHCertList]; ok {
		_ = json.Unmarshal(raw, &items)
	}
	result := []sshRemembered{}
	seen := map[string]bool{}
	for _, it := range items {
		it.Thumb = strings.ToUpper(it.Thumb)
		if it.Thumb == "" || seen[it.Thumb] {
			continue
		}
		seen[it.Thumb] = true
		result = append(result, it)
	}
	if len(result) > 0 {
		return result
	}
	get := func(key string) string {
		var s string
		_ = json.Unmarshal(settings[key], &s)
		return s
	}
	old := sshRemembered{Thumb: strings.ToUpper(get(settingSSHCert)), Name: get(settingSSHName), Pem: get(settingSSHPEM)}
	if old.Thumb != "" {
		return []sshRemembered{old}
	}
	return result
}

func sshWriteRemembered(settings map[string]json.RawMessage, items []sshRemembered) {
	list := make([]sshRemembered, 0, len(items))
	seen := map[string]bool{}
	for _, it := range items {
		it.Thumb = strings.ToUpper(it.Thumb)
		if it.Thumb == "" || seen[it.Thumb] {
			continue
		}
		seen[it.Thumb] = true
		list = append(list, it)
	}
	settings[settingSSHCertList], _ = json.Marshal(list)
	first := sshRemembered{}
	if len(list) > 0 {
		first = list[0]
	}
	settings[settingSSHCert], _ = json.Marshal(first.Thumb)
	settings[settingSSHName], _ = json.Marshal(first.Name)
	settings[settingSSHPEM], _ = json.Marshal(first.Pem)
}

func sshRemember(entry sshEntry, enable bool) error {
	path, err := sshSettingsPath()
	if err != nil {
		return err
	}
	settings, err := sshReadSettings(path)
	if err != nil {
		return err
	}
	items := sshReadRemembered(settings)
	kept := make([]sshRemembered, 0, len(items)+1)
	for _, it := range items {
		if !strings.EqualFold(it.Thumb, entry.Thumb) {
			kept = append(kept, it)
		}
	}
	if enable {
		kept = append(kept, sshRemembered{Thumb: entry.Thumb, Name: entry.Name, Pem: entry.PEM})
		sshWriteRemembered(settings, kept)
		settings[settingSSHReg], _ = json.Marshal(true)
	} else {
		sshWriteRemembered(settings, kept)
		if len(kept) == 0 {
			settings[settingSSHReg], _ = json.Marshal(false)
		}
	}
	return saveSettings(path, settings)
}

func (c *Client) markSSHRegistered(items []Item) {
	lines := readRegisteredLines()
	for i := range items {
		if items[i].Kind != "cert" {
			continue
		}
		text := items[i].Fields["full_pem"]
		if text == "" {
			continue
		}
		der, err := sshDERFromBytes([]byte(text))
		if err != nil {
			continue
		}
		b64, err := sshKeyBlobBase64(der)
		if err != nil {
			continue
		}
		items[i].Registered = sshIsRegistered(b64, lines)
	}
}

func (c *Client) sshCatalog(p Values) (Result, error) {
	lines := readRegisteredLines()
	seen := map[string]bool{}
	cache := map[string]sshEntry{}
	var items []Item
	warning := ""

	add := func(ident string, der []byte, name, thumb string, item Item, fields Values) {
		alg, blob, err := sshPublicKey(der)
		if err != nil {
			return
		}
		line := sshPublicKeyLine(alg, blob, name, thumb)
		fields["fingerprint"] = thumb
		fields["public_key"] = line
		item.ID, item.Name, item.Kind, item.Fields = ident, name, "ssh", fields
		item.Registered = sshIsRegistered(base64.StdEncoding.EncodeToString(blob), lines)
		cache[ident] = sshEntry{
			DER:   append([]byte(nil), der...),
			Name:  name,
			Thumb: thumb,
			PEM:   string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		}
		items = append(items, item)
	}

	for _, it := range c.items {
		if it.Kind != "cert" || it.Fields["full_pem"] == "" {
			continue
		}
		block, _ := pem.Decode([]byte(it.Fields["full_pem"]))
		if block == nil || block.Type != "CERTIFICATE" {
			continue
		}
		der := block.Bytes
		sum := sha1.Sum(der)
		thumb := strings.ToUpper(hex.EncodeToString(sum[:]))
		Name := it.Name
		if Name == "" {
			Name = thumb[:16]
		}
		if seen[thumb] {
			continue
		}
		if _, _, err := sshPublicKey(der); err != nil {
			continue
		}
		seen[thumb] = true
		add("v:"+thumb, der, Name, thumb,
			Item{Card: it.Card, Summary: ""},
			Values{"source": "virtual", "card_name": it.Card, "provider": "Virtual Smart Card / TPM"})
	}

	if p["system"] == "1" {
		stored, err := sshStoreCertificates()
		if err != nil {
			warning = err.Error()
		} else {
			for _, row := range stored {
				thumb := strings.ToUpper(row.Thumb)
				if thumb == "" || seen[thumb] {
					continue
				}
				seen[thumb] = true
				Name := row.Name
				if Name == "" {
					Name = thumb[:16]
				}
				add("s:"+thumb, row.DER, Name, thumb,
					Item{Summary: row.Provider},
					Values{"source": "system", "provider": row.Provider})
			}
		}
	}
	c.sshCache = cache
	return Result{Items: items, Message: warning}, nil
}

func (c *Client) sshSet(p Values) Result {
	entry, ok := c.sshCache[p["id"]]
	if !ok {
		return Result{Error: c.labels["msg_no_cert"]}
	}
	alg, blob, err := sshPublicKey(entry.DER)
	if err != nil {
		return Result{Error: "证书公钥解析失败：" + err.Error()}
	}
	b64 := base64.StdEncoding.EncodeToString(blob)
	thumb := strings.ToUpper(entry.Thumb)
	path := authorizedKeysPath()
	if p["enable"] == "1" {
		line := sshPublicKeyLine(alg, blob, entry.Name, thumb)
		lines := readAuthorizedKeys()
		kept := make([]string, 0, len(lines)+1)
		for _, item := range lines {
			if strings.Contains(item, sshMarker) && strings.Contains(item, b64) {
				continue
			}
			kept = append(kept, item)
		}
		kept = append(kept, line)
		if err := writeAuthorizedKeys(kept); err != nil {
			return Result{Error: fmt.Sprintf("写入 %s 失败：%s", path, err)}
		}
		if err := sshRemember(entry, true); err != nil {
			return Result{Error: "写入设置失败：" + err.Error()}
		}
		note := ""
		found := false
		if stored, err := sshStoreCertificates(); err == nil {
			for _, row := range stored {
				if strings.EqualFold(row.Thumb, thumb) {
					found = true
					break
				}
			}
		}
		if !found {
			note = "\n（注意：该证书不在 Windows「个人」证书存储里，SSH 代理签不了名）"
		}
		text := fmt.Sprintf("%s\n%s %s%s", path, alg, thumb[:16], note)
		if sshBuiltinEnabled() && !sshAgentRunning() {
			if started, startNote := sshStartAgent(); !started {
				text += "\n" + startNote
			}
		}
		return Result{Message: text}
	}
	lines := readAuthorizedKeys()
	kept := make([]string, 0, len(lines))
	for _, item := range lines {
		if strings.Contains(item, sshMarker) && strings.Contains(item, b64) {
			continue
		}
		kept = append(kept, item)
	}
	text := "authorized_keys 里没有这张证书的公钥"
	if len(kept) != len(lines) {
		if err := writeAuthorizedKeys(kept); err != nil {
			return Result{Error: fmt.Sprintf("写入 %s 失败：%s", path, err)}
		}
		text = "已从 " + path + " 移除该证书的公钥"
	}
	if err := sshRemember(entry, false); err != nil {
		return Result{Error: "写入设置失败：" + err.Error()}
	}
	return Result{Message: text}
}

var procCertGetCertificateContextProperty = windows.NewLazySystemDLL("crypt32.dll").NewProc("CertGetCertificateContextProperty")

const certKeyProvInfoPropID = 2

type cryptKeyProvInfo struct {
	ContainerName  *uint16
	ProvName       *uint16
	ProvType       uint32
	Flags          uint32
	ProvParamCount uint32
	ProvParam      uintptr
}

func sshKeyProvider(ctx *windows.CertContext) (string, bool) {
	var size uint32
	ok, _, _ := procCertGetCertificateContextProperty.Call(
		uintptr(unsafe.Pointer(ctx)), certKeyProvInfoPropID, 0, uintptr(unsafe.Pointer(&size)))
	if ok == 0 || size == 0 {
		return "", false
	}
	buf := make([]byte, size)
	ok, _, _ = procCertGetCertificateContextProperty.Call(
		uintptr(unsafe.Pointer(ctx)), certKeyProvInfoPropID,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return "", false
	}
	info := (*cryptKeyProvInfo)(unsafe.Pointer(&buf[0]))
	provider := ""
	if info.ProvName != nil {
		provider = windows.UTF16PtrToString(info.ProvName)
	}
	runtime.KeepAlive(buf)
	return provider, true
}

func sshStoreCertificates() ([]sshStoreCert, error) {
	name, err := windows.UTF16PtrFromString("MY")
	if err != nil {
		return nil, err
	}
	store, err := windows.CertOpenStore(
		windows.CERT_STORE_PROV_SYSTEM_W, 0, 0,
		uint32(windows.CERT_SYSTEM_STORE_CURRENT_USER|windows.CERT_STORE_READONLY_FLAG),
		uintptr(unsafe.Pointer(name)))
	if err != nil {
		return nil, fmt.Errorf("打不开证书存储：%w", err)
	}
	defer windows.CertCloseStore(store, 0)
	var result []sshStoreCert
	var prev *windows.CertContext
	for {
		ctx, err := windows.CertEnumCertificatesInStore(store, prev)
		if err != nil || ctx == nil {
			break
		}
		prev = ctx
		der := append([]byte(nil), unsafe.Slice(ctx.EncodedCert, ctx.Length)...)
		provider, ok := sshKeyProvider(ctx)
		if !ok {
			continue
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			continue
		}
		sum := sha1.Sum(der)
		result = append(result, sshStoreCert{
			DER:      der,
			Thumb:    strings.ToUpper(hex.EncodeToString(sum[:])),
			Name:     cert.Subject.CommonName,
			Provider: provider,
		})
	}
	return result, nil
}
