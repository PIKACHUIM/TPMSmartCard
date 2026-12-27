package backend

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func testSSHCert(t *testing.T, name string) (string, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(11),
		Subject:      pkix.Name{CommonName: name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), der
}

func TestSSHSelectionAndSettings(t *testing.T) {
	home := t.TempDir()
	appdata := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", appdata)
	raw, der := testSSHCert(t, "Demo")
	sum := sha1.Sum(der)
	thumb := strings.ToUpper(hex.EncodeToString(sum[:]))
	c := &Client{
		items:  []Item{{ID: "one", Card: "lab", Kind: "cert", Name: "Demo", Fields: Values{"full_pem": raw, "cert_guid": "lab"}}},
		labels: Values{"msg_ssh_reg_done": "enabled %d", "msg_ssh_unreg_done": "disabled %d", "msg_cert_out_ft_none": "missing", "msg_no_cert": "nocert", "msg_error_ut": "invalid", "fail": "fail", "msg_set_ssh_state_running": "running", "msg_set_ssh_state_stopped": "stopped", "msg_set_ssh_cert": "cert: %s", "msg_set_ssh_cert_none": "none", "msg_set_ssh_keys": "keys: %d", "msg_set_ssh_check_git": "git: %s (%s)", "msg_set_ssh_git_native": "native"},
	}
	selection, _ := json.Marshal([]string{"one"})
	p := Values{"id": "one", "card": "lab", "selection": string(selection)}
	pub := c.sshSelection("public", p)
	if pub.Error != "" || !strings.HasPrefix(pub.Copy, "ecdsa-sha2-nistp256 ") || !strings.HasSuffix(pub.Copy, "tpmsmartcard:Demo") {
		t.Fatal(pub)
	}
	on := c.sshSelection("sshOn", p)
	if on.Error != "" || on.Message != "enabled 1" {
		t.Fatal(on)
	}
	lines := readRegisteredLines()
	if len(lines) != 1 || !strings.Contains(lines[0], thumb[:16]) {
		t.Fatal(lines)
	}
	settings := sshSettingMap()
	remembered := sshReadRemembered(settings)
	if len(remembered) != 1 || remembered[0].Thumb != thumb || !sshRegisterEnabled() {
		t.Fatal(remembered)
	}
	state := c.sshSettings(Values{})
	if state.Error != "" || state.State["running"] != "False" || state.State["register"] != "True" || !strings.Contains(state.State["summary"], "stopped") || !strings.Contains(state.State["summary"], "cert: Demo") {
		t.Fatal(state)
	}
	if state.State["cert"] != "Demo" || state.State["keys"] != "0" || state.State["ssh_git"] == "" ||
		state.State["ssh_source"] == "" || state.State["authorized_keys"] == "" {
		t.Fatalf("settings.ssh 结构化字段不完整: %v", state.State)
	}
	off := c.sshSelection("sshOff", p)
	if off.Error != "" || off.Message != "disabled 1" {
		t.Fatal(off)
	}
	if len(readRegisteredLines()) != 0 || len(sshRememberedList()) != 0 || sshRegisterEnabled() {
		t.Fatal("取消登记后未清理")
	}
	missing := c.sshSelection("sshOn", Values{"id": "v:none", "card": "lab", "selection": `["v:none"]`})
	if missing.Error != "missing" {
		t.Fatal(missing)
	}
}

func pipeRoundTrip(t *testing.T, h windows.Handle, payload []byte) []byte {
	t.Helper()
	frame := append(sshU32(len(payload)), payload...)
	if err := sshWriteAll(h, frame); err != nil {
		t.Fatal(err)
	}
	head, err := sshReadExact(h, 4)
	if err != nil {
		t.Fatal(err)
	}
	length := int(binary.BigEndian.Uint32(head))
	body, err := sshReadExact(h, length)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestSSHAgentPipeProtocol(t *testing.T) {
	home := t.TempDir()
	appdata := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", appdata)
	t.Cleanup(func() {
		if sshAgentRunning() {
			sshStopAgent()
		}
	})
	c := &Client{labels: Values{"fail": "fail", "msg_set_ssh_state_running": "running", "msg_set_ssh_state_stopped": "stopped", "msg_set_ssh_cert": "cert: %s", "msg_set_ssh_cert_none": "none", "msg_set_ssh_keys": "keys: %d", "msg_set_ssh_check_git": "git: %s (%s)", "msg_file_not_found": "missing"}}
	r := c.sshSettings(Values{"action": "builtin", "value": "1"})
	if r.Error != "" {
		t.Fatal(r)
	}
	if !sshAgentRunning() || r.State["running"] != "True" || r.State["builtin"] != "True" {
		t.Fatal(r.State)
	}
	ptr, _ := windows.UTF16PtrFromString(sshPipeName)
	handle, err := windows.CreateFile(ptr, genericReadWrite, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	ids := pipeRoundTrip(t, handle, []byte{sshAgentRequestIDs})
	if len(ids) != 5 || ids[0] != sshAgentIdentitiesAns || binary.BigEndian.Uint32(ids[1:]) != 0 {
		t.Fatal(ids)
	}
	bad := pipeRoundTrip(t, handle, []byte{17, 0, 0, 0, 0})
	if len(bad) != 1 || bad[0] != sshAgentFailure {
		t.Fatal(bad)
	}
	sign := pipeRoundTrip(t, handle, []byte{sshAgentSignRequest, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	if len(sign) != 1 || sign[0] != sshAgentFailure {
		t.Fatal(sign)
	}
	windows.CloseHandle(handle)
	stop := c.sshSettings(Values{"action": "builtin", "value": "0"})
	if stop.Error != "" || sshAgentRunning() || stop.State["running"] != "False" {
		t.Fatal(stop)
	}
	settingsPath := filepath.Join(appdata, "TPMSmartCard", "settings.json")
	var settings map[string]json.RawMessage
	if err := readJSON(settingsPath, &settings); err != nil {
		t.Fatal(err)
	}
	var builtin bool
	if err := json.Unmarshal(settings[settingSSHBuiltin], &builtin); err != nil || builtin {
		t.Fatal(fmt.Sprintf("%s %v", settings[settingSSHBuiltin], err))
	}
	_ = os.Remove(settingsPath)
}
