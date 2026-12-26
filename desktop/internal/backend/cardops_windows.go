package backend

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var cardNamePattern = regexp.MustCompile(`^[\w .()_-]{1,128}$`)
var adminKeyPattern = regexp.MustCompile(`^[0-9a-fA-F]{48}$`)

func isAdmin() bool {
	r, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("IsUserAnAdmin").Call()
	return r != 0
}
func isRemoteSession() bool {
	m, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("GetSystemMetrics").Call(0x1000)
	return m != 0
}

func (c *Client) cardFor(p Values) Item {
	for _, it := range c.cards {
		if it.ID == p["card"] && (p["uuid"] == "" || it.Fields["card_uuid"] == p["uuid"]) {
			return it
		}
	}
	return Item{}
}
func (c *Client) cardOps(method string, p Values) (r Result) {
	admin := func() string {
		if !isAdmin() {
			return c.labels["msg_need_admin"]
		}
		if isRemoteSession() {
			return c.labels["msg_remote_session"]
		}
		return ""
	}
	failed := func(err error) Result { return Result{Error: err.Error()} }
	switch method {
	case "deleteCard":
		if p["confirmed"] != "1" {
			return Result{Error: c.labels["msg_error_ut"]}
		}
		if msg := admin(); msg != "" {
			return Result{Error: msg}
		}
		card := c.cardFor(p)
		if card.ID == "" {
			return Result{Error: c.labels["msg_reader_not_found"]}
		}
		instance := card.Fields["card_path"]
		if instance == "" {
			instance = card.Summary
		}
		out, err := cardCommand("tpmvscmgr.exe", "destroy", "/quiet", "/instance", instance)
		if err != nil {
			return failed(errors.New(strings.TrimSpace(out + "\n" + err.Error())))
		}
		if c.fidoSvc != nil {
			c.fidoSvc.invalidate(true)
		}
		return Result{Message: strings.TrimSpace(out)}
	case "create":
		if msg := admin(); msg != "" {
			return Result{Error: msg}
		}
		name, pin, puk, key := strings.TrimSpace(p["name"]), p["pin"], p["puk"], p["admin"]
		if !cardNamePattern.MatchString(name) {
			return Result{Error: c.labels["msg_new_card_txt_e"]}
		}
		if n := len([]rune(pin)); n < 8 || n > 15 {
			return Result{Error: c.labels["msg_new_card_pin_e"]}
		}
		if puk != "" && len(puk) != 16 {
			return Result{Error: c.labels["msg_new_card_puk_e"]}
		}
		if !adminKeyPattern.MatchString(key) {
			return Result{Error: c.labels["msg_new_card_key_e"]}
		}
		out, err := createVirtualCard(name, pin, puk, key)
		if err != nil {
			return Result{Error: strings.TrimSpace(out + "\n" + err.Error())}
		}
		return Result{Message: out}
	case "deleteItem", "clear":
		if p["confirmed"] != "1" {
			return Result{Error: c.labels["msg_error_ut"]}
		}
		if strings.HasPrefix(p["id"], "fido:") || method == "clear" {
			return c.fidoDeleteOrClear(method, p)
		}
		args, ok := c.containerArgs(p)
		if !ok {
			return Result{Error: c.labels["msg_cert_out_ft_none"]}
		}
		out, err := cardCommand("certutil.exe", "-delkey", "-csp", defaultProvider, args["id"])
		if err != nil {
			return Result{Error: c.labels["fail"] + ": " + strings.TrimSpace(out)}
		}
		return Result{Message: strings.TrimSpace(out) + "\n" + c.labels["delete_cert_reboot"]}
	case "pin", "puk":
		if p["confirmed"] == "1" {
			return Result{Error: c.labels["msg_error_ut"]}
		}
		card := c.cardFor(p)
		if card.ID == "" {
			return Result{Error: c.labels["msg_reader_not_found"]}
		}
		old, new := p["old"], p["pin"]
		if len(old) < 8 {
			return Result{Error: c.labels["msg_pass_length_l1"]}
		}
		if n := len([]rune(new)); n < 8 || n > 15 {
			return Result{Error: c.labels["msg_pass_length_l2"]}
		}
		if method == "pin" && old == new {
			return Result{Error: c.labels["msg_pass_next_same"]}
		}
		idx := card.Fields["reader_index"]
		if idx == "" {
			return Result{Error: c.labels["msg_reader_not_found"]}
		}
		mode := "--change-pin"
		out, err := runOpenSC(filepath.Join(c.resourceRoot(), "OpenSC", "pkcs15-tool.exe"), "--reader", idx, mode, "--pin", old, "--new-pin", new)
		if err != nil {
			return Result{Error: strings.TrimSpace(out)}
		}
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = "OK"
		}
		modeName := "pin"
		if method == "puk" {
			modeName = "puk"
		}
		extra := c.fidoRewrap(Values{"mode": modeName, "card": card.ID, "old": old, "new": new})
		if extra.Error != "" {
			return Result{Error: extra.Error, Message: msg + "\n" + extra.Message}
		}
		if extra.Message != "" {
			msg += "\n" + extra.Message
		}
		return Result{Message: msg}
	}
	return Result{Error: c.labels["msg_error_ut"]}
}
func (c *Client) importPFX(p Values) Result {
	path := p["path"]
	if !filepath.IsAbs(path) || !slices.Contains([]string{".pfx", ".p12"}, strings.ToLower(filepath.Ext(path))) {
		return Result{Error: c.labels["msg_file_not_exist"]}
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return Result{Error: c.labels["msg_file_not_exist"]}
	}
	csp := p["csp"]
	if csp != "" {
		r, e := providers()
		if e != nil {
			return Result{Error: e.Error()}
		}
		if !slices.Contains(r.Options, csp) {
			return Result{Error: c.labels["msg_error_ut"]}
		}
	} else {
		csp = defaultProvider
	}
	out, err := cardCommand("certutil.exe", "-csp", csp, "-p", p["password"], "-importpfx", path)
	if err != nil {
		return Result{Error: c.labels["fail"], Detail: strings.TrimSpace(out)}
	}
	msg := c.labels["done"]
	if strings.Contains(strings.ToLower(out), "0x80092005") {
		msg = c.labels["msg_import_exists"]
	}
	return Result{Message: msg, Detail: strings.TrimSpace(out)}
}
func cardCommand(exe string, args ...string) (string, error) {
	out, err := systemCertTool(exe, args...)
	return out, err
}
func runOpenSC(exe string, args ...string) (string, error) {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	raw, err := cmd.CombinedOutput()
	return systemOutput(raw), err
}
func quoteWindowsArg(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t\n\v\"") {
		return arg
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for _, r := range arg {
		if r == '\\' {
			slashes++
			continue
		}
		if r == '"' {
			b.WriteString(strings.Repeat(`\`, slashes*2+1))
			b.WriteRune(r)
			slashes = 0
			continue
		}
		b.WriteString(strings.Repeat(`\`, slashes))
		slashes = 0
		b.WriteRune(r)
	}
	b.WriteString(strings.Repeat(`\`, slashes*2))
	b.WriteByte('"')
	return b.String()
}

func createVirtualCard(name, pin, puk, adminKey string) (string, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	exe := filepath.Join(dir, "tpmvscmgr.exe")
	args := []string{"create", "/name", name, "/AdminKey", "PROMPT"}
	if len(adminKey) != 48 {
		args[3] = "RANDOM"
	}
	var answers []string
	if len(adminKey) == 48 {
		answers = append(answers, adminKey, adminKey)
	}
	if len(puk) == 8 {
		args = append(args, "/PUK", "PROMPT")
		answers = append(answers, puk, puk)
	}
	args = append(args, "/PIN", "PROMPT", "/generate")
	answers = append(answers, pin, pin)
	return runConPTY(exe, args, answers, 5*time.Minute)
}

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

func runConPTY(exe string, args, answers []string, timeout time.Duration) (string, error) {
	inR, inW, err := makePipe()
	if err != nil {
		return "", err
	}
	var outR, outW windows.Handle
	if err = windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		windows.CloseHandle(inR)
		windows.CloseHandle(inW)
		return "", err
	}
	var console windows.Handle
	if err = windows.CreatePseudoConsole(windows.Coord{X: 120, Y: 30}, inR, outW, 0, &console); err != nil {
		windows.CloseHandle(inR)
		windows.CloseHandle(inW)
		windows.CloseHandle(outR)
		windows.CloseHandle(outW)
		return "", err
	}
	defer func() {
		if console != 0 {
			windows.ClosePseudoConsole(console)
		}
	}()
	windows.CloseHandle(inR)
	windows.CloseHandle(outW)
	defer windows.CloseHandle(inW)
	list, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return "", err
	}
	defer list.Delete()
	// HPCON 按值写入属性列表；经 uintptr 变量中转读取数据位，避免 uintptr 直接转 unsafe.Pointer。
	consoleValue := uintptr(console)
	if err = list.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&consoleValue)), unsafe.Sizeof(console)); err != nil {
		return "", err
	}
	cmdline := quoteWindowsArg(exe)
	for _, a := range args {
		cmdline += " " + quoteWindowsArg(a)
	}
	line, err := windows.UTF16PtrFromString(cmdline)
	if err != nil {
		return "", err
	}
	si := &windows.StartupInfoEx{StartupInfo: windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfoEx{}))}, ProcThreadAttributeList: list.List()}
	dir, _ := windows.GetSystemDirectory()
	cwd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return "", err
	}
	var pi windows.ProcessInformation
	if err = windows.CreateProcess(nil, line, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT, nil, cwd, &si.StartupInfo, &pi); err != nil {
		return "", err
	}
	windows.CloseHandle(pi.Thread)
	defer windows.CloseHandle(pi.Process)
	var mu sync.Mutex
	var buf bytes.Buffer
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		tmp := make([]byte, 4096)
		for {
			var n uint32
			e := windows.ReadFile(outR, tmp, &n, nil)
			if n > 0 {
				mu.Lock()
				buf.Write(tmp[:n])
				mu.Unlock()
			}
			if e != nil {
				return
			}
		}
	}()
	defer windows.CloseHandle(outR)
	time.Sleep(900 * time.Millisecond)
	for i, a := range answers {
		var written uint32
		if err = windows.WriteFile(inW, []byte(a+"\r"), &written, nil); err != nil {
			return "", err
		}
		if i < len(answers)-1 {
			time.Sleep(500 * time.Millisecond)
		}
	}
	deadline := time.Now().Add(timeout)
	for {
		ev, err := windows.WaitForSingleObject(pi.Process, 500)
		if err != nil {
			break
		}
		if ev == windows.WAIT_OBJECT_0 {
			break
		}
		if time.Now().After(deadline) {
			windows.TerminateProcess(pi.Process, 1)
			break
		}
	}
	time.Sleep(250 * time.Millisecond)
	windows.ClosePseudoConsole(console)
	console = 0
	mu.Lock()
	text := buf.String()
	mu.Unlock()
	text = ansiPattern.ReplaceAllString(text, "")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			lines = append(lines, t)
		}
	}
	return strings.Join(lines, "\n"), nil
}
func makePipe() (windows.Handle, windows.Handle, error) {
	var r, w windows.Handle
	if err := windows.CreatePipe(&r, &w, nil, 0); err != nil {
		return 0, 0, err
	}
	return r, w, nil
}
