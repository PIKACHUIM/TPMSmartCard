package backend

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

const defaultProvider = "Microsoft Base Smart Card Crypto Provider"

var unsafeINF = regexp.MustCompile(`["%&=+;,\\\x00-\x1f\x7f]`)
var country = regexp.MustCompile(`^[A-Za-z]{2}$`)
var dnsName = regexp.MustCompile(`^(?:\*\.)?[\pL\pN_.-]+$`)
var mailName = regexp.MustCompile(`^[\pL\pN_.+-]+@[\pL\pN_.-]+\.[\pL\pN_-]+$`)

func selfSignedRequest(p Values) bool {
	return p["self"] == "1" || p["mode"] == "self"
}
func enrollmentText(p Values, providers []string) (string, error) {
	advanced := p["advanced"] == "1"
	provider := defaultProvider
	if advanced && p["csp"] != "" {
		provider = p["csp"]
		if !slices.Contains(providers, provider) || strings.ContainsAny(provider, "\x00\r\n\"%") {
			return "", os.ErrInvalid
		}
	}
	if (p["bits"] != "2048" && p["bits"] != "1024") || (p["hash"] != "SHA256" && p["hash"] != "SHA1") {
		return "", os.ErrInvalid
	}
	var parts []string
	for _, k := range []string{"CN", "C", "ST", "L", "O", "OU", "Description"} {
		v := strings.TrimSpace(p[k])
		if unsafeINF.MatchString(p[k]) || k == "CN" && v == "" || k == "C" && v != "" && !country.MatchString(v) {
			return "", os.ErrInvalid
		}
		if v != "" {
			parts = append(parts, k+"="+v)
		}
	}
	usage := 0
	for key, bit := range map[string]int{"DigitalSignature": 128, "nonRepudiation": 64, "Encipherment": 48, "KeyAgreement": 8, "CertCRLsSign": 6, "EncipherOnly": 1, "DecipherOnly": 32768} {
		if p[key] == "1" {
			usage |= bit
		}
	}
	spec := "AT_SIGNATURE"
	if p["data"] == "1" {
		spec = "AT_KEYEXCHANGE"
	}
	lines := []string{"[Version]", `Signature="$Windows NT$"`, "[NewRequest]", `ProviderName = "` + provider + `"`, "ProviderType = 0", "Exportable = FALSE", "MachineKeySet = TRUE", `Subject = "` + strings.Join(parts, ",") + `,2.5.4.15=Private"`, "KeySpec = " + spec, fmt.Sprintf(`KeyUsage = "0x%04x"`, usage), `FriendlyName = "` + strings.TrimSpace(p["CN"]) + `"`, `KeyContainer = "C-` + rand.Text() + `"`, "HashAlgorithm = " + strings.ToLower(p["hash"]), "KeyLength = " + p["bits"]}
	signed := selfSignedRequest(p)
	ca := signed && p["ca"] == "1"
	if signed {
		from := p["start"]
		if from == "" {
			from = time.Now().Format(time.DateOnly)
		}
		start, err := time.Parse(time.DateOnly, from)
		if err != nil {
			return "", err
		}
		end := start.AddDate(0, 0, 365)
		if p["end"] != "" {
			end, err = time.Parse(time.DateOnly, p["end"])
		}
		if err != nil || !end.After(start) {
			return "", os.ErrInvalid
		}
		lines = append(lines, "RequestType = Cert", `NotBefore = "`+start.Format("2006/01/02")+` 00:00"`, `NotAfter = "`+end.Format("2006/01/02")+` 00:00"`)
	} else {
		lines = append(lines, "RequestType = PKCS10")
	}
	lines = append(lines, "[EnhancedKeyUsageExtension]")
	if ca {
		lines = append(lines, "OID=2.5.29.37", "OID=2.5.29.32")
	}
	for _, ext := range [][3]string{{"codeSign", "1.3.6.1.5.5.7.3.3", "2.23.140.1.4.1"}, {"fileSign", "1.2.840.113583.1.1.5", "1.3.6.1.4.1.311.10.3.12"}, {"mailSign", "1.3.6.1.5.5.7.3.4", "1.3.6.1.4.1.311.21.19"}, {"sslUsage", "1.3.6.1.5.5.7.3.1", "1.3.6.1.5.5.7.3.2"}, {"sshUsage", "1.3.6.1.5.5.7.3.10", "1.3.6.1.5.5.7.3.2"}, {"efsUsage", "1.3.6.1.4.1.311.10.3.4", "1.3.6.1.4.1.311.10.3.4.1"}, {"bitLocks", "1.3.6.1.4.1.311.67.1.1", "1.3.6.1.4.1.311.67.1.2"}} {
		if p[ext[0]] == "1" {
			lines = append(lines, "OID="+ext[1], "OID="+ext[2])
		}
	}
	var names []string
	if advanced {
		for _, key := range []string{"dns", "emails"} {
			for _, raw := range strings.FieldsFunc(p[key], func(r rune) bool { return r == ',' || r == ';' }) {
				v := strings.TrimSpace(raw)
				if v == "" {
					continue
				}
				kind := "DNS"
				if key == "emails" {
					if !mailName.MatchString(v) {
						return "", os.ErrInvalid
					}
					kind = "EMail"
				} else if addr, e := netip.ParseAddr(v); e == nil && addr.Zone() == "" {
					kind = "IPAddress"
				} else if !dnsName.MatchString(v) {
					return "", os.ErrInvalid
				}
				names = append(names, "_continue_ = "+kind+"="+v+"&")
			}
		}
	}
	if len(names) > 0 {
		lines = append(lines, "OID=1.2.840.113549.1.9.15")
	}
	lines = append(lines, "[Extensions]")
	if ca {
		lines = append(lines, `2.5.29.19 = "{text}ca=1"`)
	}
	if len(names) > 0 {
		lines = append(lines, "2.5.29.17 = {text}")
		lines = append(lines, names...)
	}
	return strings.Join(lines, "\r\n") + "\r\n", nil
}
func systemOutput(raw []byte) string {
	if utf8.Valid(raw) {
		return string(raw)
	}
	buf := make([]uint16, len(raw))
	n, err := windows.MultiByteToWideChar(0, 0, &raw[0], int32(len(raw)), &buf[0], int32(len(buf)))
	if err != nil {
		return strings.ToValidUTF8(string(raw), "?")
	}
	return windows.UTF16ToString(buf[:n])
}
func systemCertTool(exe string, args ...string) (string, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, exe), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	raw, err := cmd.CombinedOutput()
	return strings.TrimSpace(systemOutput(raw)), err
}
func providers() (Result, error) {
	text, err := systemCertTool("certutil.exe", "-csplist")
	if err != nil {
		return Result{}, err
	}
	var r Result
	for _, paragraph := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		first, _, _ := strings.Cut(strings.TrimSpace(paragraph), "\n")
		label, name, ok := strings.Cut(first, ": ")
		name = strings.TrimSpace(name)
		if ok && name != "" && !strings.EqualFold(label, "CertUtil") && !slices.Contains(r.Options, name) {
			r.Options = append(r.Options, name)
		}
	}
	return r, nil
}
func (c *Client) enroll(method string, p Values) Result {
	path := p["path"]
	bad := Result{Error: c.labels["msg_error_ut"]}
	if !filepath.IsAbs(path) || strings.Contains(filepath.Base(path), ":") {
		return bad
	}
	st, err := os.Lstat(path)
	if err == nil && !st.Mode().IsRegular() || err != nil && !errors.Is(err, os.ErrNotExist) {
		return bad
	}
	var args []string
	if method == "import" {
		if st == nil || !strings.EqualFold(filepath.Ext(path), ".p7b") {
			return Result{Error: c.labels["msg_file_not_exist"]}
		}
		args = []string{"-Accept", "-machine", path}
	} else {
		ext := strings.ToLower(filepath.Ext(path))
		signed := selfSignedRequest(p)
		if signed {
			if ext != ".cer" && ext != ".crt" {
				return bad
			}
		} else if ext != ".csr" && ext != ".req" {
			return bad
		}
		var options []string
		if p["csp"] != "" {
			r, e := providers()
			if e != nil {
				return Result{Error: e.Error()}
			}
			options = r.Options
		}
		text, e := enrollmentText(p, options)
		if e != nil {
			return bad
		}
		f, e := os.CreateTemp("", "tpm-*.inf")
		if e != nil {
			return Result{Error: e.Error()}
		}
		defer os.Remove(f.Name())
		// Windows INF 使用带 BOM 的 UTF-16LE，非英文主体无需依赖本机代码页。
		e = binary.Write(f, binary.LittleEndian, utf16.Encode([]rune("\ufeff"+text)))
		if closeErr := f.Close(); e == nil {
			e = closeErr
		}
		if e != nil {
			return Result{Error: e.Error()}
		}
		args = []string{"-new", "-f", f.Name(), path}
	}
	output, e := systemCertTool("certreq.exe", args...)
	if e != nil {
		return Result{Error: c.labels["fail"] + ": " + e.Error(), Detail: output}
	}
	msg := c.labels["done"]
	if method == "import" && strings.Contains(strings.ToLower(output), "0x80092005") {
		msg = c.labels["msg_import_exists"]
	}
	return Result{Message: msg, Detail: output}
}
