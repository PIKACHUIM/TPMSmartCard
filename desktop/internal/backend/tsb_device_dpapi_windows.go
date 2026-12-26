package backend

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	tsbDPAPIBlobHeaderSize  = 40
	tsbDPAPIFlagMachine     = 0x4
	tsbDPAPIFlagUIForbidden = 0x1
	tsbDPAPIDefaultDesc     = "TPMVSC"
	tsbDPAPIFidoDesc        = "TPMSMART-FIDO"
	tsbDPAPIProviderGUID    = "{DF9D8CD0-1501-11D1-8C7A-00C04FC297EB}"
)

type tsbDPAPIInfo struct {
	MasterKey        string
	MasterKeyVersion uint32
	Flags            uint32
}

type tsbDataBlob struct {
	cbData uint32
	pbData unsafe.Pointer
}

var (
	tsbCrypt32           = windows.NewLazySystemDLL("crypt32.dll")
	tsbProcProtectData   = tsbCrypt32.NewProc("CryptProtectData")
	tsbProcUnprotectData = tsbCrypt32.NewProc("CryptUnprotectData")
)

// tsbDPAPIBlobInfo 对应 Python Module/DPAPI.py 的 blob_info：只认标准 DPAPI provider 头。
func tsbDPAPIBlobInfo(data []byte) *tsbDPAPIInfo {
	if len(data) < tsbDPAPIBlobHeaderSize {
		return nil
	}
	if binary.LittleEndian.Uint32(data[0:4]) != 1 {
		return nil
	}
	provider := []byte{0xD0, 0x8C, 0x9D, 0xDF, 0x01, 0x15, 0xD1, 0x11, 0x8C, 0x7A, 0x00, 0xC0, 0x4F, 0xC2, 0x97, 0xEB}
	if !bytes.Equal(data[4:20], provider) {
		return nil
	}
	var flags uint32
	if len(data) >= tsbDPAPIBlobHeaderSize+4 {
		flags = binary.LittleEndian.Uint32(data[40:44])
	}
	return &tsbDPAPIInfo{
		MasterKey:        tsbGUIDFromBytesLE(data[24:40]),
		MasterKeyVersion: binary.LittleEndian.Uint32(data[20:24]),
		Flags:            flags,
	}
}

func tsbDPAPIBlobDescription(data []byte) string {
	if len(data) < tsbDPAPIBlobHeaderSize+4 {
		return ""
	}
	size := int(binary.LittleEndian.Uint32(data[44:48]))
	if size <= 0 || size > 512 || len(data) < tsbDPAPIBlobHeaderSize+4+size {
		return ""
	}
	return strings.TrimRight(tsbDecodeUTF16LE(data[48:48+size]), "\x00")
}

func tsbGUIDFromBytesLE(raw []byte) string {
	if len(raw) < 16 {
		return ""
	}
	d1 := binary.LittleEndian.Uint32(raw[0:4])
	d2 := binary.LittleEndian.Uint16(raw[4:6])
	d3 := binary.LittleEndian.Uint16(raw[6:8])
	return fmt.Sprintf("%08x-%04x-%04x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		d1, d2, d3, raw[8], raw[9], raw[10], raw[11], raw[12], raw[13], raw[14], raw[15])
}

func tsbDecodeUTF16LE(raw []byte) string {
	n := len(raw) / 2
	if n == 0 {
		return ""
	}
	units := make([]uint16, n)
	for i := 0; i < n; i++ {
		units[i] = binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
	}
	return windows.UTF16ToString(units)
}

func tsbEncodeUTF16LE(text string) []byte {
	units := windows.StringToUTF16(text)
	if len(units) > 0 && units[len(units)-1] == 0 {
		units = units[:len(units)-1]
	}
	out := make([]byte, len(units)*2)
	for i, u := range units {
		binary.LittleEndian.PutUint16(out[i*2:], u)
	}
	return out
}

func tsbDPAPICrypt(data []byte, protect bool, description string, flags uint32, account string) ([]byte, string) {
	release := func() {}
	if account != "" {
		ok, tip, rel := tsbDPAPIImpersonate(account)
		if !ok {
			return nil, tip
		}
		release = rel
		defer release()
	}
	var src tsbDataBlob
	if len(data) > 0 {
		src.cbData = uint32(len(data))
		src.pbData = unsafe.Pointer(&data[0])
	}
	var out tsbDataBlob
	var r uintptr
	var lastErr error
	if protect {
		var desc *uint16
		if description != "" {
			desc, _ = windows.UTF16PtrFromString(description)
		}
		r, _, lastErr = tsbProcProtectData.Call(
			uintptr(unsafe.Pointer(&src)),
			uintptr(unsafe.Pointer(desc)),
			0, 0, 0,
			uintptr(flags),
			uintptr(unsafe.Pointer(&out)),
		)
	} else {
		r, _, lastErr = tsbProcUnprotectData.Call(
			uintptr(unsafe.Pointer(&src)),
			0, 0, 0, 0,
			uintptr(flags),
			uintptr(unsafe.Pointer(&out)),
		)
	}
	runtime.KeepAlive(data)
	if r == 0 {
		code := uint32(0)
		if lastErr != nil {
			var errno syscall.Errno
			if errors.As(lastErr, &errno) {
				code = uint32(errno)
			}
		}
		verb := "解密"
		if protect {
			verb = "加密"
		}
		return nil, fmt.Sprintf("%s 失败（err=%d 0x%X）", verb, code, code)
	}
	result := []byte{}
	if out.pbData != nil && out.cbData > 0 {
		result = append(result, unsafe.Slice((*byte)(out.pbData), int(out.cbData))...)
	}
	if out.pbData != nil {
		windows.LocalFree(windows.Handle(out.pbData))
	}
	return result, ""
}

func tsbDPAPIDisplayAccount(account string) string {
	if account == "" {
		return "当前身份"
	}
	return account
}

func tsbDPAPIProtect(e *tsbEngine, data []byte, account, description string, flags uint32, verify bool) ([]byte, string) {
	if description == "" {
		description = tsbDPAPIDefaultDesc
	}
	blob, text := tsbDPAPICrypt(data, true, description, flags, account)
	if blob == nil {
		return nil, text
	}
	tip := fmt.Sprintf("已加密（%s，%d 字节）", tsbDPAPIDisplayAccount(account), len(blob))
	if verify {
		back, note := tsbDPAPICrypt(blob, false, description, flags, account)
		if back == nil {
			return nil, fmt.Sprintf("%s；但回验失败，不可用：%s", tip, note)
		}
		if !bytes.Equal(back, data) {
			return nil, tip + "；但回验内容不一致，不可用"
		}
		tip += "，回验通过"
	}
	return blob, tip
}

func tsbDPAPIUnprotectWith(data []byte, accounts []string, flagsSeq []uint32) ([]byte, string) {
	info := tsbDPAPIBlobInfo(data)
	if info == nil {
		return nil, "不是 DPAPI blob，无需解密"
	}
	if accounts == nil {
		accounts = []string{"", "SYSTEM", "LOCAL SERVICE", "NETWORK SERVICE"}
	}
	if flagsSeq == nil {
		flagsSeq = []uint32{info.Flags, 0, tsbDPAPIFlagMachine}
	}
	var tried []string
	for _, account := range accounts {
		for _, scope := range flagsSeq {
			plain, note := tsbDPAPICrypt(data, false, "", scope, account)
			if plain != nil {
				scopeText := "用户作用域"
				if scope&tsbDPAPIFlagMachine != 0 {
					scopeText = "机器作用域"
				}
				tip := fmt.Sprintf("已解密（%s，%s，%d 字节）", tsbDPAPIDisplayAccount(account), scopeText, len(plain))
				if note != "" {
					tip = note + "，" + tip
				}
				return plain, tip
			}
			tried = append(tried, fmt.Sprintf("%s/%d: %s", tsbDPAPIDisplayAccount(account), scope, note))
		}
	}
	if len(tried) > 4 {
		tried = tried[:4]
	}
	return nil, "解密失败（主密钥不在本机或账户不对）: " + strings.Join(tried, "；")
}

func (e *tsbEngine) dpapiBlobInfo(data []byte) *tsbDPAPIInfo {
	if e != nil && e.dpapiBlobInfoFn != nil {
		return e.dpapiBlobInfoFn(data)
	}
	return tsbDPAPIBlobInfo(data)
}

func (e *tsbEngine) dpapiUnprotect(data []byte) ([]byte, string) {
	if e != nil && e.dpapiUnprotectFn != nil {
		return e.dpapiUnprotectFn(data)
	}
	return tsbDPAPIUnprotectWith(data, nil, nil)
}

func (e *tsbEngine) dpapiProtect(data []byte, account, description string, flags uint32) ([]byte, string) {
	if e != nil && e.dpapiProtectFn != nil {
		return e.dpapiProtectFn(data, account, description, flags)
	}
	return tsbDPAPIProtect(e, data, account, description, flags, true)
}

func (e *tsbEngine) dpapiUnprotectScoped(data []byte, accounts []string, flags []uint32) ([]byte, string) {
	if e != nil && e.dpapiUnprotectScopedFn != nil {
		return e.dpapiUnprotectScopedFn(data, accounts, flags)
	}
	return tsbDPAPIUnprotectWith(data, accounts, flags)
}

func (e *tsbEngine) dpapiMasterKeyOwner(masterKey string) (string, string) {
	if e != nil && e.dpapiMasterKeyOwnerFn != nil {
		return e.dpapiMasterKeyOwnerFn(masterKey)
	}
	var dirs []string
	if e != nil {
		dirs = []string{e.paths.protectDirs[0], e.paths.protectDirs[1], e.paths.protectDirs[2]}
	} else {
		defaults := tsbDefaultPaths()
		dirs = defaults.protectDirs[:]
	}
	return tsbDPAPIMasterKeyOwner(dirs, masterKey)
}

func tsbDPAPIMasterKeyOwner(dirs []string, masterKey string) (string, string) {
	want := strings.ToLower(masterKey)
	if want == "" {
		return "", ""
	}
	type accountSID struct{ account, sid string }
	accountList := []accountSID{
		{"SYSTEM", "S-1-5-18"},
		{"LOCAL SERVICE", "S-1-5-19"},
		{"NETWORK SERVICE", "S-1-5-20"},
	}
	for _, root := range dirs {
		st, err := os.Stat(root)
		if err != nil || !st.IsDir() {
			continue
		}
		var foundAccount, foundPath string
		found := false
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if found || err != nil || d.IsDir() {
				return nil
			}
			if strings.ToLower(d.Name()) != want {
				return nil
			}
			parts := strings.Split(strings.ReplaceAll(path, "/", "\\"), "\\")
			for i := len(parts) - 1; i >= 0; i-- {
				for _, item := range accountList {
					if strings.EqualFold(parts[i], item.sid) {
						foundAccount, foundPath, found = item.account, path, true
						return fs.SkipAll
					}
				}
			}
			foundAccount, foundPath, found = "", path, true
			return fs.SkipAll
		})
		if found {
			return foundAccount, foundPath
		}
	}
	return "", ""
}

func tsbDPAPITokenAccounts() map[string]string {
	return map[string]string{
		"SYSTEM":          "S-1-5-18",
		"LOCAL SERVICE":   "S-1-5-19",
		"NETWORK SERVICE": "S-1-5-20",
	}
}

func tsbDPAPIPreferredProcesses() map[string][]string {
	return map[string][]string{
		"SYSTEM":          {"services.exe", "winlogon.exe", "lsass.exe", "wininit.exe", "svchost.exe"},
		"LOCAL SERVICE":   {"svchost.exe", "searchindexer.exe"},
		"NETWORK SERVICE": {"svchost.exe", "msdtc.exe"},
	}
}

type tsbTokenCandidate struct {
	rank int
	pid  uint32
	name string
}

func tsbTokenSID(token windows.Token) string {
	user, err := token.GetTokenUser()
	if err != nil || user == nil || user.User.Sid == nil {
		return ""
	}
	return user.User.Sid.String()
}

func tsbProcessName(handle windows.Handle) string {
	buf := make([]uint16, 260)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil {
		return ""
	}
	return strings.ToLower(filepath.Base(windows.UTF16ToString(buf[:size])))
}

// tsbDPAPIImpersonate 借用 SYSTEM / LOCAL SERVICE / NETWORK SERVICE 的线程令牌。
// 调用期间锁定当前 OS 线程（Go 运行时默认会把 goroutine 在系统线程间迁移，
// 而 SetThreadToken 只作用于当前系统线程）。
func tsbDPAPIImpersonate(account string) (bool, string, func()) {
	key := strings.ToUpper(strings.TrimSpace(account))
	accounts := tsbDPAPITokenAccounts()
	want, ok := accounts[key]
	if !ok {
		return false, fmt.Sprintf("没能借用到 %s 的令牌（未找到可用进程或权限不足）", account), func() {}
	}
	preferred := tsbDPAPIPreferredProcesses()[key]

	ids := make([]uint32, 8192)
	var used uint32
	if err := windows.EnumProcesses(ids, &used); err != nil {
		return false, fmt.Sprintf("没能借用到 %s 的令牌（未找到可用进程或权限不足）", account), func() {}
	}
	count := int(used / 4)
	if count > len(ids) {
		count = len(ids)
	}
	var candidates []tsbTokenCandidate
	for _, pid := range ids[:count] {
		if pid <= 4 {
			continue
		}
		handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			continue
		}
		name := tsbProcessName(handle)
		windows.CloseHandle(handle)
		if name == "" {
			continue
		}
		rank := len(preferred)
		for i, p := range preferred {
			if name == p {
				rank = i
				break
			}
		}
		candidates = append(candidates, tsbTokenCandidate{rank: rank, pid: pid, name: name})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].rank != candidates[j].rank {
			return candidates[i].rank < candidates[j].rank
		}
		return candidates[i].pid < candidates[j].pid
	})

	for _, cand := range candidates {
		handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, cand.pid)
		if err != nil {
			continue
		}
		var token windows.Token
		err = windows.OpenProcessToken(handle, windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &token)
		windows.CloseHandle(handle)
		if err != nil || token == 0 {
			continue
		}
		if tsbTokenSID(token) != want {
			token.Close()
			continue
		}
		var dup windows.Token
		err = windows.DuplicateTokenEx(token, windows.TOKEN_QUERY|windows.TOKEN_IMPERSONATE, nil, windows.SecurityImpersonation, windows.TokenImpersonation, &dup)
		token.Close()
		if err != nil || dup == 0 {
			continue
		}
		runtime.LockOSThread()
		if err := windows.SetThreadToken(nil, dup); err != nil {
			runtime.UnlockOSThread()
			dup.Close()
			continue
		}
		thread, _ := windows.GetCurrentThread()
		var threadToken windows.Token
		threadSID := ""
		if err := windows.OpenThreadToken(thread, windows.TOKEN_QUERY, false, &threadToken); err == nil {
			threadSID = tsbTokenSID(threadToken)
			threadToken.Close()
		}
		if threadSID != want || !tsbDPAPIProbe() {
			_ = windows.RevertToSelf()
			runtime.UnlockOSThread()
			dup.Close()
			continue
		}
		tip := fmt.Sprintf("已借用 %s 令牌（来自 %s）", account, cand.name)
		released := false
		release := func() {
			if released {
				return
			}
			released = true
			_ = windows.RevertToSelf()
			dup.Close()
			runtime.UnlockOSThread()
		}
		return true, tip, release
	}
	return false, fmt.Sprintf("没能借用到 %s 的令牌（未找到可用进程或权限不足）", account), func() {}
}

func tsbDPAPIProbe() bool {
	sample := []byte("dpapi-probe")
	blob, _ := tsbDPAPICrypt(sample, true, "probe", 0, "")
	if blob == nil {
		return false
	}
	back, _ := tsbDPAPICrypt(blob, false, "", 0, "")
	return back != nil && bytes.Equal(back, sample)
}
