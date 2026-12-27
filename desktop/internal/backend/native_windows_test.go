package backend

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func rootForTest(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}
func TestNativeStartup(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("TPMSMART_LANG", "en")
	root := rootForTest(t)
	if p := os.Getenv("TPMSC_NATIVE_BUILD"); p != "" {
		root = p
	}
	c, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c == nil {
		t.Fatal("Start 返回空 Client")
	}
	r, err := c.Call("appearance", nil)
	if err != nil || r.Error != "" || r.Labels["navCert"] != "Certs" {
		t.Fatal(err, r.Error)
	}
	if r, err = c.Call("start", nil); err != nil || r.Error != "" {
		t.Fatal(err, r.Error)
	}
}

type releaseTransport func(*http.Request) (*http.Response, error)

func (rt releaseTransport) RoundTrip(req *http.Request) (*http.Response, error) { return rt(req) }
func TestSSHCatalogPayload(t *testing.T) {
	home := t.TempDir()
	appdata := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", appdata)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "Demo"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	sum := sha1.Sum(der)
	thumb := fmt.Sprintf("%X", sum[:])
	settingsPath := filepath.Join(appdata, "TPMSmartCard", "settings.json")
	if err := saveSettings(settingsPath, map[string]json.RawMessage{"keep": json.RawMessage(`{"n":123456789012345678}`)}); err != nil {
		t.Fatal(err)
	}
	c := Client{items: []Item{{ID: "one", Kind: "cert", Card: "lab", Name: "Demo", Fields: Values{"full_pem": raw}}}, labels: Values{"msg_no_cert": "missing"}}
	r, err := c.Call("ssh.catalog", Values{"system": "0"})
	if err != nil || len(r.Items) != 1 {
		t.Fatal(err, r)
	}
	it := r.Items[0]
	if it.ID != "v:"+thumb || it.Registered || it.Kind != "ssh" || it.Card != "lab" || it.Fields["card_name"] != "lab" || it.Fields["source"] != "virtual" || it.Fields["provider"] != "Virtual Smart Card / TPM" || it.Fields["fingerprint"] != thumb || !strings.HasPrefix(it.Fields["public_key"], "ecdsa-sha2-nistp256 ") || !strings.HasSuffix(it.Fields["public_key"], "tpmsmartcard:Demo:"+thumb[:16]) {
		t.Fatal(it)
	}
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatal(err)
	}
	authPath := filepath.Join(sshDir, "authorized_keys")
	userLine := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIuser user@example"
	if err := os.WriteFile(authPath, []byte(userLine+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err = c.Call("ssh.set", Values{"id": it.ID, "enable": "1"})
	if err != nil || r.Error != "" || r.Message == "" {
		t.Fatal(err, r)
	}
	data, err := os.ReadFile(authPath)
	if err != nil || !strings.Contains(string(data), userLine) || strings.Count(string(data), sshMarker) != 1 {
		t.Fatal(err, string(data))
	}
	var settings map[string]json.RawMessage
	if err := readJSON(settingsPath, &settings); err != nil {
		t.Fatal(err)
	}
	var list []sshRemembered
	var register bool
	var legacyThumb, legacyName, legacyPem string
	if json.Unmarshal(settings[settingSSHCertList], &list) != nil || len(list) != 1 || list[0].Thumb != thumb || list[0].Name != "Demo" || list[0].Pem == "" ||
		json.Unmarshal(settings[settingSSHReg], &register) != nil || !register ||
		json.Unmarshal(settings[settingSSHCert], &legacyThumb) != nil || legacyThumb != thumb ||
		json.Unmarshal(settings[settingSSHName], &legacyName) != nil || legacyName != "Demo" ||
		json.Unmarshal(settings[settingSSHPEM], &legacyPem) != nil || legacyPem == "" ||
		!strings.Contains(string(settings["keep"]), "123456789012345678") {
		t.Fatal(string(settings[settingSSHCertList]), string(settings[settingSSHReg]), string(settings["keep"]))
	}
	r, err = c.Call("ssh.catalog", Values{"system": "0"})
	if err != nil || len(r.Items) != 1 || !r.Items[0].Registered {
		t.Fatal(err, r)
	}
	r, err = c.Call("ssh.set", Values{"id": it.ID, "enable": "0"})
	if err != nil || r.Error != "" {
		t.Fatal(err, r)
	}
	data, err = os.ReadFile(authPath)
	if err != nil || !strings.Contains(string(data), userLine) || strings.Contains(string(data), sshMarker) {
		t.Fatal(err, string(data))
	}
	if err := readJSON(settingsPath, &settings); err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(settings[settingSSHCertList], &list) != nil || len(list) != 0 ||
		json.Unmarshal(settings[settingSSHReg], &register) != nil || register ||
		!strings.Contains(string(settings["keep"]), "123456789012345678") {
		t.Fatal(string(settings[settingSSHCertList]), string(settings[settingSSHReg]))
	}
	other := Client{labels: c.labels}
	if r, err = other.Call("ssh.set", Values{"id": "v:none", "enable": "1"}); err != nil || r.Error != "missing" {
		t.Fatal(err, r)
	}
}
func TestReleaseInfo(t *testing.T) {
	if versionParts("v1.7") != versionParts("1.7.0") {
		t.Fatal("版本比较错误")
	}
	for _, fallback := range []bool{false, true} {
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: releaseTransport(func(req *http.Request) (*http.Response, error) {
			resp := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v2.5"}`)), Header: make(http.Header), Request: req}
			if fallback {
				resp.StatusCode = 403
				if req.URL.String() == releases {
					resp.StatusCode = 302
					resp.Header.Set("Location", repository+"/releases/tag/v2.5")
				}
			}
			return resp, nil
		})}
		v, err := latestVersion(client)
		if err != nil || v != "2.5" {
			t.Fatal(v, err)
		}
	}
}
func TestEnrollment(t *testing.T) {
	p := Values{"CN": "测试卡", "bits": "2048", "hash": "SHA256", "advanced": "1", "DigitalSignature": "1", "Encipherment": "1", "dns": "example.org;127.0.0.1", "emails": "test@example.org"}
	text, err := enrollmentText(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"CN=测试卡", "RequestType = PKCS10", "0x00b0", "DNS=example.org", "IPAddress=127.0.0.1", "EMail=test@example.org", "Exportable = FALSE"} {
		if !strings.Contains(text, s) {
			t.Fatal(s)
		}
	}
	for _, input := range []struct{ k, v string }{{"CN", "Bad\nname"}, {"C", "USA"}, {"csp", "fake"}, {"dns", "bad&x"}, {"bits", "0"}, {"hash", "unknown"}} {
		old := p[input.k]
		p[input.k] = input.v
		if _, err := enrollmentText(p, nil); err == nil {
			t.Fatal(input.k)
		}
		p[input.k] = old
	}
	p["self"] = "1"
	p["start"] = "2026-01-01"
	p["end"] = "2025-01-01"
	if _, err := enrollmentText(p, nil); err == nil {
		t.Fatal("无效日期")
	}
	p["end"] = "2027-01-01"
	if text, err = enrollmentText(p, nil); err != nil || !strings.Contains(text, "NotAfter = \"2027/01/01") {
		t.Fatal(err)
	}
	c := Client{labels: Values{"msg_error_ut": "invalid", "msg_file_not_exist": "missing"}}
	r, err := c.Call("import", Values{"type": "p7b", "path": filepath.Join(t.TempDir(), "missing.p7b")})
	if err != nil || r.Error != "missing" {
		t.Fatal(err, r.Error)
	}
}
func TestGoPreferences(t *testing.T) {
	root := filepath.Join(rootForTest(t), "resources")
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("TPMSMART_LANG", "zh-TW")
	path := filepath.Join(dir, "TPMSmartCard", "settings.json")
	if err := saveSettings(path, map[string]json.RawMessage{"theme": json.RawMessage(`"darkly"`), "other": json.RawMessage(`{"id":123456789012345678}`)}); err != nil {
		t.Fatal(err)
	}
	r, e := appearance(root, nil)
	if e != nil || r.Locale != "zh-Hant" || r.Prefs["appearance"] != "dark" || len(r.Languages) != 11 {
		t.Fatal(e, r.Locale, r.Prefs)
	}
	for _, l := range r.Languages {
		r, e = appearance(root, Values{"language": l.Code})
		if e != nil || r.Locale != l.Code || r.Labels["navCert"] == "" || r.Labels["main_text"] == "" {
			t.Fatal(l, e)
		}
	}
	for _, s := range choices["preset"] {
		r, e = appearance(root, Values{"preset": s, "sidebar": "expanded", "font": "maple"})
		if e != nil || r.Prefs["preset"] != s {
			t.Fatal(e, s)
		}
	}
	t.Setenv("TPMSMART_LANG", "es-AR")
	r, e = appearance(root, Values{"language": "system", "background": filepath.Join(root, "Config", "iconer", "icon02.png"), "transparent": "on"})
	if e != nil || r.Locale != "es" || r.Prefs["font"] != "maple" || r.Prefs["sidebar"] != "expanded" || r.Prefs["background"] == "" {
		t.Fatal(e, r.Prefs)
	}
	var data map[string]json.RawMessage
	if err := readJSON(path, &data); err != nil || data["language"] != nil || !strings.Contains(string(data["other"]), "123456789012345678") {
		t.Fatal(err)
	}
	for _, bad := range []Values{{"language": "../en"}, {"font": "bad"}, {"sidebar": "hidden"}, {"background": path}, {"background": `\\host\share\a.png`}} {
		if _, err := appearance(root, bad); err == nil {
			t.Fatal(bad)
		}
	}
}
func TestReaderAndCertificate(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(123), Subject: pkix.Name{CommonName: "UI Test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"example.org"}, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	r, err := scanReaders(func(tool string, args ...string) (string, error) {
		switch strings.Join(args, " ") {
		case "--list-readers":
			return "Readers\n  1 Yes Microsoft Virtual Smart Card 3\n  2 No External Reader\n", nil
		case "--reader 1 --serial":
			return "  AB CD EF  sample\n", nil
		case "--reader 1 --list-pins":
			return "PIN [UserPIN]\n Flags : initialized\n Length : min_len:4\n", nil
		case "--reader 1 --list-keys":
			return "Private EC Key [lab]\n  ID : 0a\n  ModLength : 256\n  Usage : [0x06], decrypt, sign\nPrivate RSA Key [empty]\n ID : 03\n", nil
		case "--reader 1 --read-certificate 0a":
			return raw, nil
		case "--reader 1 --read-certificate 03":
			return "not found", nil
		}
		t.Fatalf("%s %v", tool, args)
		return "", nil
	})
	if err != nil || len(r.Cards) != 1 || r.Cards[0].Summary != "0003" || r.Cards[0].Fields["card_uuid"] != "abcdef" || len(r.Items) != 2 || r.Items[1].Kind != "key" {
		t.Fatal(err, r.Cards, len(r.Items))
	}
	it := r.Items[0]
	f := it.Fields
	digest := sha256.Sum256(der)
	if it.Kind != "cert" || it.Name != "UI Test" || !strings.Contains(f["subject_alt_names"], "example.org") || !strings.Contains(f["extensions"], "example.org") || !strings.HasPrefix(f["public_key"], "-----BEGIN PUBLIC KEY-----\n") || f["fingerprint_sha256"] != fmt.Sprintf("% X", digest[:]) {
		t.Fatal("证书字段不完整")
	}
	if f["cert_sig_alg"] != "ECDSAwithSHA256" || f["cert_digest_alg"] != "SHA-256" || f["cert_pub_alg"] != "ECDSA" || f["cert_pub_bits"] != "256" ||
		f["key_usage_codes"] != "digital_signature,key_encipherment" || f["ext_key_usage_codes"] != "server_auth,client_auth" ||
		f["key_usage_raw"] != "[0x06], decrypt, sign" || !strings.Contains(f["key_usages"], "Key Encipherment") || !strings.Contains(f["sub_usages"], "Server Authentication") {
		t.Fatalf("证书算法或用途字段不完整: %v", f)
	}
	c := Client{items: r.Items}
	p := Values{"id": it.ID, "card": "other", "path": filepath.Join(t.TempDir(), "test.crt")}
	if _, ok := c.containerArgs(p); ok {
		t.Fatal("不应允许操作另一张卡的容器")
	}
	if err := c.certificateAction("view", p); err == nil {
		t.Fatal("未校验所属卡片")
	}
	p["card"] = it.Card
	selection, _ := json.Marshal([]string{it.ID})
	p["selection"] = string(selection)
	if args, ok := c.containerArgs(p); !ok || args["id"] != "lab" || args["selection"] != `["lab"]` {
		t.Fatal("兼容接口容器映射错误")
	}
	if err := c.certificateAction("export", p); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(p["path"])
	if err != nil || string(saved) != raw {
		t.Fatal("导出不一致")
	}
}
func TestCertificateRSASignatureFields(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(9), Subject: pkix.Name{CommonName: "RSA Test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign | x509.KeyUsageCRLSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning}, UnknownExtKeyUsage: []asn1.ObjectIdentifier{{1, 2, 3, 4}}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	raw := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	it := Item{ID: "rsa", Kind: "key", Fields: Values{"key_usage_raw": "[0x06], decrypt, sign"}}
	if err = certificateFields(&it, raw); err != nil {
		t.Fatal(err)
	}
	f := it.Fields
	if f["cert_sig_alg"] != "SHA256withRSA" || f["cert_digest_alg"] != "SHA-256" || f["cert_pub_alg"] != "RSA" || f["cert_pub_bits"] != "1024" {
		t.Fatalf("RSA 证书算法字段异常: %v", f)
	}
	if f["key_usage_codes"] != "digital_signature,cert_sign,crl_sign" || f["ext_key_usage_codes"] != "code_signing,oid:1.2.3.4" {
		t.Fatalf("RSA 证书用途码异常: %v", f)
	}
	if f["key_usage_raw"] != "[0x06], decrypt, sign" {
		t.Fatalf("原始 OpenSC 用途未保留: %v", f)
	}
}
func TestCertificateAlgorithmNames(t *testing.T) {
	if signatureAlgorithmName(x509.SHA1WithRSA) != "SHA1withRSA" || digestAlgorithmName(x509.SHA1WithRSA) != "SHA-1" {
		t.Fatal("SHA1withRSA 映射异常")
	}
	if signatureAlgorithmName(x509.ECDSAWithSHA384) != "ECDSAwithSHA384" || digestAlgorithmName(x509.ECDSAWithSHA384) != "SHA-384" {
		t.Fatal("ECDSAwithSHA384 映射异常")
	}
	if signatureAlgorithmName(x509.SHA512WithRSAPSS) != "SHA512withRSA-PSS" || digestAlgorithmName(x509.SHA512WithRSAPSS) != "SHA-512" {
		t.Fatal("RSA-PSS 映射异常")
	}
}
