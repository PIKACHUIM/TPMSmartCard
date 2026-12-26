package backend

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	tsbBackupFormat = 1
	tsbFilesDir     = "files"
	tsbRegistryDir  = "registry"
	tsbBackupSuffix = ".tsb"
	tsbPCPDir       = "pcp"
	tsbDPAPIDir     = "dpapi"
	tsbPCPName      = "Microsoft Platform Crypto Provider"
	tsbCardService  = "SCardSvr"

	tsbVSCEnumKey   = `HKLM\SYSTEM\CurrentControlSet\Enum\ROOT\SMARTCARDREADER`
	tsbVSCReaderKey = `HKLM\SOFTWARE\Microsoft\Cryptography\Calais\Readers`
)

type tsbBackupError struct{ msg string }

func (e *tsbBackupError) Error() string { return e.msg }

func tsbErr(format string, args ...any) error {
	return &tsbBackupError{msg: fmt.Sprintf(format, args...)}
}

type tsbPaths struct {
	systemRoot  string
	storeRoot   string
	storeDir    string
	readerInf   string
	programData string
	appDataLog  string
	roamingBase string
	pcpDirs     [3]string
	protectDirs [3]string
}

func tsbDefaultPaths() tsbPaths {
	sys := os.Getenv("SystemRoot")
	if sys == "" {
		sys = `C:\Windows`
	}
	home, _ := os.UserHomeDir()
	programData := os.Getenv("ProgramData")
	if programData == "" {
		programData = `C:\ProgramData`
	}
	appData := os.Getenv("APPDATA")
	logBase := appData
	roaming := appData
	if logBase == "" {
		logBase = filepath.Join(home, ".config")
	}
	if roaming == "" {
		roaming = filepath.Join(home, "AppData", "Roaming")
	}
	storeRoot := filepath.Join(sys, "ServiceProfiles", "LocalService", "AppData", "Local", "Microsoft", "Windows", "SmartCard")
	return tsbPaths{
		systemRoot:  sys,
		storeRoot:   storeRoot,
		storeDir:    filepath.Join(storeRoot, "Tpm"),
		readerInf:   filepath.Join(sys, "inf", "tpmvsc.inf"),
		programData: programData,
		appDataLog:  logBase,
		roamingBase: roaming,
		pcpDirs: [3]string{
			filepath.Join(sys, "ServiceProfiles", "LocalService", "AppData", "Local", "Microsoft", "Crypto", "PCPKSP"),
			filepath.Join(sys, "System32", "config", "systemprofile", "AppData", "Local", "Microsoft", "Crypto", "PCPKSP"),
			filepath.Join(programData, "Microsoft", "Crypto", "PCPKSP"),
		},
		protectDirs: [3]string{
			filepath.Join(sys, "ServiceProfiles", "LocalService", "AppData", "Roaming", "Microsoft", "Protect"),
			filepath.Join(sys, "ServiceProfiles", "NetworkService", "AppData", "Roaming", "Microsoft", "Protect"),
			filepath.Join(sys, "System32", "Microsoft", "Protect"),
		},
	}
}

type tsbEngine struct {
	root  string
	paths tsbPaths

	nowFn          func() time.Time
	sleepFn        func(time.Duration)
	isAdminFn      func() bool
	runFn          func(time.Duration, string, ...string) (int, string)
	listCardsFn    func() []tsbCardInfo
	readCardInfoFn func(string) *tsbCardInfo

	deviceStorePathFn  func(string) string
	setStorePathFn     func(string, string) (bool, string)
	devnodeStateFn     func(string) (string, string)
	readDevicePropsFn  func(string) ([]tsbDeviceProp, bool)
	writeDevicePropsFn func(string, []tsbDeviceProp, string) []string
	registerDeviceFn   func(string, string) (bool, string)
	dropOrphanFn       func(string) (bool, string)
	rescanFn           func(string) []string
	restartDeviceFn    func(string) (bool, string)
	readerStateFn      func(string) (string, string)
	cardKeyObjectsFn   func(string) string
	serviceStateFn     func(string) string
	serviceFn          func(string) string

	tpmIdentityFn  func() tsbTPMIdentity
	tpmKeyReportFn func(string) (string, string)

	dpapiBlobInfoFn        func([]byte) *tsbDPAPIInfo
	dpapiUnprotectFn       func([]byte) ([]byte, string)
	dpapiUnprotectScopedFn func([]byte, []string, []uint32) ([]byte, string)
	dpapiProtectFn         func([]byte, string, string, uint32) ([]byte, string)
	dpapiMasterKeyOwnerFn  func(string) (string, string)
	dpapiStateFn           func(string) (string, string)

	fidoCollectFn func(string, string) (*tsbFidoSection, map[string][]byte, []string, error)
	fidoRestoreFn func(*tsbPackage, *tsbFidoSection, string, *[]string) (int, int)

	diagnosticsFn func(string, string) []string
	saveLogFn     func([]string, string) string
}

var tsbNewEngine = func(root string) *tsbEngine { return tsbNewTSBEngine(root) }

func tsbNewTSBEngine(root string) *tsbEngine {
	return &tsbEngine{
		root:      root,
		paths:     tsbDefaultPaths(),
		nowFn:     time.Now,
		sleepFn:   time.Sleep,
		isAdminFn: isAdmin,
	}
}

func (e *tsbEngine) currentTime() time.Time {
	if e != nil && e.nowFn != nil {
		return e.nowFn()
	}
	return time.Now()
}

func (e *tsbEngine) sleepFor(d time.Duration) {
	if e != nil && e.sleepFn != nil {
		e.sleepFn(d)
		return
	}
	time.Sleep(d)
}

func (e *tsbEngine) isAdmin() bool {
	if e != nil && e.isAdminFn != nil {
		return e.isAdminFn()
	}
	return isAdmin()
}

func (e *tsbEngine) run(timeout time.Duration, name string, args ...string) (int, string) {
	if e != nil && e.runFn != nil {
		return e.runFn(timeout, name, args...)
	}
	return tsbRunCommand(timeout, name, args...)
}

func tsbIs64BitOS() bool {
	if os.Getenv("PROCESSOR_ARCHITEW6432") != "" {
		return true
	}
	switch strings.ToLower(os.Getenv("PROCESSOR_ARCHITECTURE")) {
	case "amd64", "ia64", "arm64":
		return true
	}
	return runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64"
}

func tsbRunCommand(timeout time.Duration, name string, args ...string) (int, string) {
	if strings.EqualFold(filepath.Base(name), "reg") || strings.EqualFold(filepath.Base(name), "reg.exe") {
		hasView := false
		for _, a := range args {
			if strings.HasPrefix(strings.ToLower(a), "/reg:") {
				hasView = true
				break
			}
		}
		if !hasView && tsbIs64BitOS() {
			args = append(append([]string{}, args...), "/reg:64")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return 1, "命令执行超时"
	}
	if err != nil {
		var execErr *exec.Error
		if errors.As(err, &execErr) {
			return 1, "命令不存在: " + execErr.Error()
		}
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return 1, "命令执行失败: " + err.Error()
		}
		output := stdout.String() + "\n" + stderr.String()
		return exitErr.ExitCode(), strings.TrimSpace(output)
	}
	output := stdout.String() + "\n" + stderr.String()
	return 0, strings.TrimSpace(output)
}

func tsbHumanSize(size int64) string {
	value := float64(size)
	units := []string{"B", "KB", "MB", "GB"}
	for _, unit := range units {
		if value < 1024 || unit == "GB" {
			if unit == "B" {
				return fmt.Sprintf("%d B", int64(value))
			}
			return fmt.Sprintf("%.1f %s", value, unit)
		}
		value /= 1024
	}
	return fmt.Sprintf("%d B", size)
}

func tsbInstanceID(raw string) string {
	text := strings.TrimSpace(raw)
	text = strings.ReplaceAll(text, "/", `\`)
	text = strings.TrimRight(text, `\`)
	if text == "" {
		return ""
	}
	parts := strings.Split(text, `\`)
	tail := parts[len(parts)-1]
	if tail == "" {
		return ""
	}
	for _, r := range tail {
		if r < '0' || r > '9' {
			return ""
		}
	}
	trimmed := strings.TrimLeft(tail, "0")
	if trimmed == "" {
		return "0000"
	}
	if len(trimmed) < 4 {
		trimmed = strings.Repeat("0", 4-len(trimmed)) + trimmed
	}
	return trimmed
}

var tsbBadNameRe = regexp.MustCompile(`[\\/:*?"<>|]`)

func tsbNormalizeName(raw string) string {
	text := tsbBadNameRe.ReplaceAllString(strings.TrimSpace(raw), "_")
	runes := []rune(text)
	if len(runes) > 60 {
		runes = runes[:60]
	}
	if len(runes) == 0 {
		return "card"
	}
	return string(runes)
}

func tsbBackupPath(destPath, cardName, instance string) (string, error) {
	raw := strings.TrimSpace(destPath)
	if raw == "" {
		return "", tsbErr("未指定备份文件的保存路径")
	}
	dirLike := strings.HasSuffix(raw, `\`) || strings.HasSuffix(raw, "/")
	if !dirLike {
		if st, err := os.Stat(raw); err == nil && st.IsDir() {
			dirLike = true
		}
	}
	dest, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	if dirLike {
		return filepath.Join(dest, fmt.Sprintf("%s-%s%s", tsbNormalizeName(cardName), instance, tsbBackupSuffix)), nil
	}
	if !strings.HasSuffix(strings.ToLower(dest), tsbBackupSuffix) {
		dest += tsbBackupSuffix
	}
	return dest, nil
}

func tsbDiscard(path string) {
	if _, err := os.Lstat(path); err == nil {
		_ = os.Remove(path)
	}
}

type tsbCardInfo struct {
	Instance string
	Name     string
	Hardware string
	IsVSC    bool
}

func tsbCardInfoFromValues(uid, name, hardware string) *tsbCardInfo {
	uid = tsbInstanceID(uid)
	if uid == "" {
		return nil
	}
	hardware = strings.TrimSpace(hardware)
	return &tsbCardInfo{
		Instance: uid,
		Name:     strings.TrimSpace(name),
		Hardware: hardware,
		IsVSC:    strings.Contains(strings.ToLower(hardware), "virtualsmartcardreader"),
	}
}

func (e *tsbEngine) readCardInfo(uid string) *tsbCardInfo {
	if e.readCardInfoFn != nil {
		return e.readCardInfoFn(uid)
	}
	uid = tsbInstanceID(uid)
	if uid == "" {
		return nil
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Enum\ROOT\SMARTCARDREADER\`+uid,
		registry.READ|registry.WOW64_64KEY)
	if err != nil {
		return nil
	}
	defer key.Close()
	name, _, _ := key.GetStringValue("FriendlyName")
	hardware := ""
	if values, _, err := key.GetStringsValue("HardwareID"); err == nil && len(values) > 0 {
		hardware = strings.Join(values, "\n")
	} else if value, _, err := key.GetStringValue("HardwareID"); err == nil {
		hardware = value
	}
	return tsbCardInfoFromValues(uid, name, hardware)
}

func (e *tsbEngine) listCards() []tsbCardInfo {
	if e.listCardsFn != nil {
		return e.listCardsFn()
	}
	root, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Enum\ROOT\SMARTCARDREADER`,
		registry.READ|registry.WOW64_64KEY)
	if err != nil {
		return nil
	}
	defer root.Close()
	names, err := root.ReadSubKeyNames(-1)
	if err != nil {
		return nil
	}
	var cards []tsbCardInfo
	for _, name := range names {
		uid := tsbInstanceID(name)
		if uid == "" {
			continue
		}
		info := e.readCardInfo(uid)
		if info != nil && info.IsVSC {
			cards = append(cards, *info)
		}
	}
	sort.Slice(cards, func(i, j int) bool { return cards[i].Instance < cards[j].Instance })
	return cards
}

func (e *tsbEngine) findCard(name, uid string) *tsbCardInfo {
	targetUID := tsbInstanceID(uid)
	targetName := strings.ToLower(strings.TrimSpace(name))
	for _, card := range e.listCards() {
		if targetUID != "" && card.Instance == targetUID {
			return &card
		}
		if targetName != "" && strings.ToLower(strings.TrimSpace(card.Name)) == targetName {
			return &card
		}
	}
	return nil
}

func (e *tsbEngine) readCardName(uid string) string {
	info := e.readCardInfo(uid)
	if info == nil {
		return ""
	}
	return info.Name
}

func tsbParseRegCardInfo(uid, output string) *tsbCardInfo {
	friendlyRe := regexp.MustCompile(`(?m)^\s*FriendlyName\s+REG_SZ\s+(.*?)\s*$`)
	hardwareRe := regexp.MustCompile(`(?m)^\s*HardwareID\s+REG_MULTI_SZ\s+(.*?)\s*$`)
	name := ""
	if m := friendlyRe.FindStringSubmatch(output); m != nil {
		name = strings.TrimSpace(m[1])
	}
	hardware := ""
	if m := hardwareRe.FindStringSubmatch(output); m != nil {
		hardware = strings.TrimSpace(m[1])
	}
	return tsbCardInfoFromValues(uid, name, hardware)
}

func tsbParseRegCardList(output string) []string {
	var result []string
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(strings.ToUpper(line), "HKEY_") {
			continue
		}
		parts := strings.Split(strings.TrimRight(line, `\`), `\`)
		tail := parts[len(parts)-1]
		uid := tsbInstanceID(tail)
		if uid == "" || seen[uid] {
			continue
		}
		seen[uid] = true
		result = append(result, uid)
	}
	return result
}

func (e *tsbEngine) deviceStorePath(uid string) string {
	if e.deviceStorePathFn != nil {
		return e.deviceStorePathFn(uid)
	}
	return tsbDeviceStorePathRaw(uid)
}

func (e *tsbEngine) cardStoreGUID(uid string) string {
	tail := strings.TrimRight(strings.ReplaceAll(e.deviceStorePath(uid), "/", `\`), `\`)
	parts := strings.Split(tail, `\`)
	tail = parts[len(parts)-1]
	if tsbGUIDLine.MatchString(tail) && len(tail) >= 9 {
		return tail
	}
	return ""
}

func tsbStoreExists(storeDir string) bool {
	st, err := os.Stat(storeDir)
	return err == nil && st.IsDir()
}

func (e *tsbEngine) storeState() string {
	if tsbStoreExists(e.paths.storeDir) {
		return "ok"
	}
	if !e.isAdmin() {
		return "denied"
	}
	return "missing"
}

func tsbIsPermissionErr(err error) bool {
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

func (e *tsbEngine) locateCardEntries(name, uid string) ([]string, error) {
	entries, err := os.ReadDir(e.paths.storeDir)
	if err != nil {
		if tsbIsPermissionErr(err) {
			return nil, tsbErr("读取卡片数据目录失败（需要管理员权限）: %s", err)
		}
		return nil, tsbErr("读取卡片数据目录失败: %s", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	targetUID := tsbInstanceID(uid)
	guid := e.cardStoreGUID(targetUID)
	if guid != "" {
		for _, entry := range names {
			if strings.EqualFold(entry, guid) {
				return []string{entry}, nil
			}
		}
	}
	targetName := strings.ToLower(strings.TrimSpace(name))
	var hits []string
	for _, entry := range names {
		lowered := strings.ToLower(entry)
		if targetUID != "" && strings.Contains(lowered, targetUID) {
			hits = append(hits, entry)
			continue
		}
		if targetName != "" && strings.Contains(lowered, targetName) {
			hits = append(hits, entry)
		}
	}
	return hits, nil
}

func (e *tsbEngine) storeIndex() []string {
	lines := []string{"# 卡片数据目录: " + e.paths.storeDir}
	state := e.storeState()
	if state != "ok" {
		reason := "无法访问，需要管理员权限"
		if state == "missing" {
			reason = "不存在"
		}
		lines = append(lines, "("+"目录"+reason+")")
		return lines
	}
	var walk func(dir string, err *error)
	walk = func(dir string, errOut *error) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			*errOut = err
			return
		}
		var files, dirs []os.DirEntry
		for _, entry := range entries {
			if entry.IsDir() {
				dirs = append(dirs, entry)
			} else {
				files = append(files, entry)
			}
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Name() < files[j].Name() })
		sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name() < dirs[j].Name() })
		for _, entry := range files {
			full := filepath.Join(dir, entry.Name())
			info, err := os.Stat(full)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(e.paths.storeDir, full)
			if err != nil {
				rel = full
			}
			stamp := info.ModTime().Format("2006-01-02 15:04:05")
			lines = append(lines, fmt.Sprintf("%-70s %10d  %s", rel, info.Size(), stamp))
		}
		for _, entry := range dirs {
			walk(filepath.Join(dir, entry.Name()), errOut)
		}
	}
	var walkErr error
	walk(e.paths.storeDir, &walkErr)
	if walkErr != nil {
		lines = append(lines, fmt.Sprintf("(遍历失败: %s)", walkErr))
	}
	if len(lines) == 1 {
		lines = append(lines, "(目录为空)")
	}
	return lines
}

type tsbFileEntry struct {
	Arc  string
	Full string
	Size int64
	SHA  string
}

func tsbFileEntryOf(path, arcname string) (tsbFileEntry, error) {
	info, err := os.Stat(path)
	if err != nil {
		return tsbFileEntry{}, tsbErr("读取文件失败: %s (%s)", path, err)
	}
	file, err := os.Open(path)
	if err != nil {
		return tsbFileEntry{}, tsbErr("读取文件失败: %s (%s)", path, err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return tsbFileEntry{}, tsbErr("读取文件失败: %s (%s)", path, err)
	}
	return tsbFileEntry{
		Arc:  strings.ReplaceAll(arcname, `\`, "/"),
		Full: path,
		Size: info.Size(),
		SHA:  hex.EncodeToString(hash.Sum(nil)),
	}, nil
}

func tsbCollectFiles(sourceRoot, prefix string, skipped *[]string) ([]tsbFileEntry, error) {
	results := []tsbFileEntry{}
	var walk func(dir string) error
	walk = func(dir string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			message := fmt.Sprintf("遍历目录失败: %s (%s)", dir, err)
			if skipped == nil {
				return tsbErr("%s", message)
			}
			*skipped = append(*skipped, message)
			return nil
		}
		var files, dirs []os.DirEntry
		for _, entry := range entries {
			if entry.IsDir() {
				dirs = append(dirs, entry)
			} else {
				files = append(files, entry)
			}
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Name() < files[j].Name() })
		sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name() < dirs[j].Name() })
		for _, entry := range files {
			full := filepath.Join(dir, entry.Name())
			rel, err := filepath.Rel(sourceRoot, full)
			if err != nil {
				rel = full
			}
			rel = strings.ReplaceAll(rel, `\`, "/")
			if prefix != "" {
				rel = strings.Trim(prefix, "/") + "/" + rel
			}
			item, err := tsbFileEntryOf(full, rel)
			if err != nil {
				return err
			}
			results = append(results, item)
		}
		for _, entry := range dirs {
			if err := walk(filepath.Join(dir, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(sourceRoot); err != nil {
		return nil, err
	}
	return results, nil
}

type tsbManifestCardIn struct {
	Name     string          `json:"name"`
	Instance json.RawMessage `json:"instance"`
	EnumKey  string          `json:"enum_key"`
}

func tsbCardInstanceRaw(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return tsbInstanceID(s)
	}
	return tsbInstanceID(string(raw))
}

type tsbStoreRecord struct {
	Dir     string   `json:"dir"`
	Scope   string   `json:"scope"`
	GUID    string   `json:"guid"`
	Entries []string `json:"entries"`
	Index   string   `json:"index"`
}

type tsbRegistryRecord struct {
	Key  string `json:"key"`
	File string `json:"file"`
}

type tsbPCPRecord struct {
	Index int    `json:"index"`
	Dir   string `json:"dir"`
	Files int    `json:"files"`
}

type tsbDPAPIRecord struct {
	Path      string `json:"path"`
	File      string `json:"file"`
	Account   string `json:"account"`
	Flags     int64  `json:"flags"`
	MasterKey string `json:"master_key"`
	Size      int64  `json:"size"`
}

type tsbFileRecord struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type tsbDeviceManifest struct {
	Format           json.Number         `json:"format"`
	Tool             string              `json:"tool"`
	ToolVersion      string              `json:"tool_version"`
	CreatedAt        string              `json:"created_at"`
	Computer         string              `json:"computer"`
	TPM              tsbTPMIdentity      `json:"tpm"`
	Card             tsbManifestCardIn   `json:"card"`
	Store            tsbStoreRecord      `json:"store"`
	Registry         []tsbRegistryRecord `json:"registry"`
	PCP              []tsbPCPRecord      `json:"pcp"`
	DPAPI            []tsbDPAPIRecord    `json:"dpapi"`
	Fido             *tsbFidoSection     `json:"fido"`
	SystemRoot       string              `json:"system_root"`
	DeviceProperties []tsbDeviceProp     `json:"device_properties"`
	Files            []tsbFileRecord     `json:"files"`
	Notes            []string            `json:"notes"`
}

func (m tsbDeviceManifest) instance() string {
	return tsbCardInstanceRaw(m.Card.Instance)
}

type tsbManifestCardOut struct {
	Name     string `json:"name"`
	Instance string `json:"instance"`
	EnumKey  string `json:"enum_key"`
}

type tsbManifestStoreOut struct {
	Dir     string   `json:"dir"`
	Scope   string   `json:"scope"`
	GUID    string   `json:"guid"`
	Entries []string `json:"entries"`
	Index   string   `json:"index"`
}

type tsbManifestOut struct {
	Format           int                 `json:"format"`
	Tool             string              `json:"tool"`
	ToolVersion      string              `json:"tool_version"`
	CreatedAt        string              `json:"created_at"`
	Computer         string              `json:"computer"`
	TPM              tsbTPMIdentity      `json:"tpm"`
	Card             tsbManifestCardOut  `json:"card"`
	Store            tsbManifestStoreOut `json:"store"`
	Registry         []tsbRegistryRecord `json:"registry"`
	PCP              []tsbPCPRecord      `json:"pcp"`
	DPAPI            []tsbDPAPIRecord    `json:"dpapi"`
	Fido             any                 `json:"fido"`
	SystemRoot       string              `json:"system_root"`
	DeviceProperties []tsbDeviceProp     `json:"device_properties"`
	Files            []tsbFileRecord     `json:"files"`
	Notes            []string            `json:"notes"`
}

type tsbPackage struct {
	z        *zip.Reader
	files    map[string]*zip.File
	manifest tsbDeviceManifest
	closer   io.Closer
}

func tsbOpenPackage(path string) (*tsbPackage, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, tsbErr("找不到备份文件: %s", path)
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !st.Mode().IsRegular() {
		f.Close()
		return nil, tsbErr("该文件不是有效的 .tsb 备份文件: %s", path)
	}
	z, err := zip.NewReader(f, st.Size())
	if err != nil {
		f.Close()
		return nil, tsbErr("该文件不是有效的 .tsb 备份文件: %s", path)
	}
	if _, err := verifyManifest(z); err != nil {
		f.Close()
		return nil, err
	}
	files := map[string]*zip.File{}
	for _, entry := range z.File {
		name, err := entryPath(strings.TrimSuffix(entry.Name, "/"))
		if err != nil {
			f.Close()
			return nil, fs.ErrInvalid
		}
		if entry.FileInfo().IsDir() {
			continue
		}
		files[name] = entry
	}
	manifestFile := files[manifestName]
	if manifestFile == nil {
		f.Close()
		return nil, fs.ErrInvalid
	}
	src, err := manifestFile.Open()
	if err != nil {
		f.Close()
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(src, maxManifest+1))
	src.Close()
	if err != nil || len(raw) > maxManifest {
		f.Close()
		return nil, fs.ErrInvalid
	}
	var manifest tsbDeviceManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		f.Close()
		return nil, fs.ErrInvalid
	}
	return &tsbPackage{z: z, files: files, manifest: manifest, closer: f}, nil
}

func (p *tsbPackage) close() {
	if p != nil && p.closer != nil {
		_ = p.closer.Close()
	}
}

func (p *tsbPackage) exists(rel string) bool {
	name := strings.ReplaceAll(rel, `\`, "/")
	_, ok := p.files[name]
	return ok
}

func (p *tsbPackage) read(rel string) ([]byte, error) {
	name := strings.ReplaceAll(rel, `\`, "/")
	entry := p.files[name]
	if entry == nil {
		return nil, tsbErr("读取备份文件失败: %s (missing)", rel)
	}
	src, err := entry.Open()
	if err != nil {
		return nil, tsbErr("读取备份文件失败: %s (%s)", rel, err)
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, int64(entry.UncompressedSize64)+1))
	if err != nil || uint64(len(data)) != entry.UncompressedSize64 {
		return nil, tsbErr("读取备份文件失败: %s (checksum)", rel)
	}
	return data, nil
}

func tsbToolVersion() string {
	if v := os.Getenv("TPMSMART_VERSION"); v != "" {
		return v
	}
	return version
}

type tsbBackupReport struct {
	File      string
	Card      string
	Instance  string
	Scope     string
	Warning   string
	FileCount int
	Size      int64
	RegCount  int
	Fido      *tsbFidoSection
	Log       []string
}

type tsbPlainBlob struct {
	Arc  string
	Data []byte
}

func (e *tsbEngine) createBackup(destPath, name, uid string) (tsbBackupReport, error) {
	var report tsbBackupReport
	if !e.isAdmin() {
		return report, tsbErr("需要管理员权限：请以管理员身份运行本工具后再备份")
	}
	card := e.findCard(name, uid)
	if card == nil {
		return report, tsbErr("未在注册表中找到该虚拟智能卡，请确认卡片名称或实例编号")
	}
	cardName := card.Name
	if cardName == "" {
		cardName = strings.TrimSpace(name)
	}
	if cardName == "" {
		cardName = "卡 " + card.Instance
	}
	tsbPath, err := tsbBackupPath(destPath, cardName, card.Instance)
	if err != nil {
		return report, err
	}
	log := []string{}
	scope := "none"
	entries := []string{}
	var copied []tsbFileEntry
	warning := ""
	guid := ""
	state := e.storeState()
	if state == "denied" {
		return report, tsbErr("无权访问卡片数据目录，请以管理员身份运行本工具: %s", e.paths.storeDir)
	}
	if state == "ok" {
		guid = e.cardStoreGUID(card.Instance)
		if guid != "" {
			log = append(log, "卡片 store 目录: "+guid)
		} else {
			log = append(log, "未读到卡片 store 目录（设备属性不可用），按名称/实例模糊匹配")
		}
		entries, err = e.locateCardEntries(cardName, card.Instance)
		if err != nil {
			return report, err
		}
		if len(entries) > 0 {
			scope = "card"
			for _, entry := range entries {
				source := filepath.Join(e.paths.storeDir, entry)
				arcname := tsbFilesDir + "/" + entry
				if st, statErr := os.Stat(source); statErr == nil && st.IsDir() {
					items, err := tsbCollectFiles(source, arcname, nil)
					if err != nil {
						return report, err
					}
					copied = append(copied, items...)
				} else {
					item, err := tsbFileEntryOf(source, arcname)
					if err != nil {
						return report, err
					}
					copied = append(copied, item)
				}
			}
		} else {
			scope = "store"
			items, err := tsbCollectFiles(e.paths.storeDir, tsbFilesDir, nil)
			if err != nil {
				return report, err
			}
			copied = items
			warning = "未能在数据目录中按名称定位到本卡条目，已整目录备份；还原时会覆盖整个卡片数据目录，请仅在本机所有卡片均来自同一份备份时还原"
			log = append(log, "未能按名称定位到具体条目，已整目录备份: "+e.paths.storeDir)
		}
	} else {
		log = append(log, "卡片数据目录不存在，跳过文件备份: "+e.paths.storeDir)
	}

	pcp := []tsbPCPRecord{}
	for index, folder := range e.paths.pcpDirs {
		if st, err := os.Stat(folder); err != nil || !st.IsDir() {
			log = append(log, "TPM 密钥索引目录不存在（跳过）: "+folder)
			continue
		}
		var pcpSkipped []string
		picked, err := tsbCollectFiles(folder, fmt.Sprintf("%s/%d", tsbPCPDir, index), &pcpSkipped)
		if err != nil {
			log = append(log, fmt.Sprintf("读取 TPM 密钥索引目录失败（跳过）: %s (%s)", folder, err))
			continue
		}
		if len(pcpSkipped) > 0 {
			shown := pcpSkipped
			if len(shown) > 2 {
				shown = shown[:2]
			}
			log = append(log, fmt.Sprintf("TPM 密钥索引目录内有读不进去的子目录（少收 %d 处）: %s", len(pcpSkipped), strings.Join(shown, "；")))
		}
		copied = append(copied, picked...)
		pcp = append(pcp, tsbPCPRecord{Index: index, Dir: folder, Files: len(picked)})
	}
	if len(pcp) > 0 {
		total := 0
		counts := make([]string, 0, len(pcp))
		for _, item := range pcp {
			total += item.Files
			counts = append(counts, strconv.Itoa(item.Files))
		}
		log = append(log, fmt.Sprintf("已备份 TPM 密钥索引: 共 %d 个文件（各目录 %s）", total, strings.Join(counts, " / ")))
	} else {
		log = append(log, "警告: 没有备份到任何 TPM 密钥索引，换系统 / 重装后卡片将无法启动")
	}

	properties, propsOK := e.readDeviceProperties(card.Instance)
	if !propsOK || properties == nil {
		properties = []tsbDeviceProp{}
		log = append(log, "警告: 读取设备属性失败，这次备份缺少卡片身份 / store 绑定信息，还原后读卡器可能不会出现；请把这份日志发出来定位")
	} else {
		vendorProps := tsbVendorPropertyCount(properties)
		log = append(log, fmt.Sprintf("已备份设备属性: %d 项（其中厂商卡片身份 %d 项）", len(properties), vendorProps))
		if vendorProps == 0 {
			log = append(log, "警告: 这台设备缺少卡片身份属性（卡片名 / 卡片 GUID），还原后读卡器不会被发布到 PC/SC —— 该卡片多半是手动重建的设备节点，而不是卡片管理里正常创建 / 还原出来的")
		}
	}

	dpapiRecords := []tsbDPAPIRecord{}
	plainBlobs := []tsbPlainBlob{}
	dpapiFailed := 0
	for _, item := range copied {
		rel := item.Arc
		if !strings.HasPrefix(rel, tsbFilesDir+"/") {
			continue
		}
		raw, err := os.ReadFile(item.Full)
		if err != nil {
			log = append(log, fmt.Sprintf("读取卡片数据失败，跳过 DPAPI 处理: %s (%s)", rel, err))
			continue
		}
		info := e.dpapiBlobInfo(raw)
		if info == nil {
			continue
		}
		inner := rel[len(tsbFilesDir)+1:]
		plain, note := e.dpapiUnprotect(raw)
		account, _ := e.dpapiMasterKeyOwner(info.MasterKey)
		if plain == nil {
			log = append(log, fmt.Sprintf("DPAPI 解密失败: %s（%s）", inner, note))
			dpapiFailed++
			continue
		}
		arcname := tsbDPAPIDir + "/" + inner
		plainBlobs = append(plainBlobs, tsbPlainBlob{Arc: arcname, Data: plain})
		dpapiRecords = append(dpapiRecords, tsbDPAPIRecord{
			Path:      inner,
			File:      arcname,
			Account:   account,
			Flags:     int64(info.Flags),
			MasterKey: info.MasterKey,
			Size:      int64(len(plain)),
		})
	}
	if len(dpapiRecords) > 0 {
		log = append(log, fmt.Sprintf("已解密 %d 个 DPAPI 保护文件（%s），还原时用目标机 DPAPI 重新加密", len(dpapiRecords), tsbDPAPISummary(dpapiRecords)))
	} else if dpapiFailed > 0 {
		log = append(log, fmt.Sprintf("卡片上有 %d 个 DPAPI 保护文件，但**全部解密失败**（见上文）：这次备份里它们只是密文，换系统还原时无法用目标机 DPAPI 重新加密，卡片密钥仍然不可用", dpapiFailed))
	} else {
		log = append(log, "卡片数据里没有 DPAPI 保护的内容（无需解密）")
	}

	fidoSection, fidoFiles, fidoLog, err := e.fidoCollect(guid, cardName)
	if err != nil {
		return report, err
	}
	log = append(log, fidoLog...)
	fidoNote := ""
	if fidoSection != nil {
		fidoNote = fmt.Sprintf("备份包含 %d 条 FIDO2/WebAuthn 凭据（fido/ 目录）：私钥用「卡片 PIN 派生的密钥」加密，外面那层本机 DPAPI 已剥掉，还原时由目标机重新封装。还原后仍需要用同一张卡片的 PIN 解锁；PIN 已改过的话用新 PIN。", fidoSection.Count)
	}

	indexLines := e.storeIndex()

	partPath := tsbPath + ".part"
	registry := []tsbRegistryRecord{}
	var outFile *os.File
	zw := (*zip.Writer)(nil)
	cleanupPart := true
	defer func() {
		if cleanupPart {
			tsbDiscard(partPath)
		}
	}()
	failWrite := func(err error) (tsbBackupReport, error) {
		if zw != nil {
			_ = zw.Close()
		}
		if outFile != nil {
			_ = outFile.Close()
		}
		return report, tsbErr("写入备份文件失败: %s", err)
	}
	outFile, err = os.Create(partPath)
	if err != nil {
		return report, tsbErr("写入备份文件失败: %s", err)
	}
	zw = zip.NewWriter(outFile)
	writeZipBytes := func(name string, data []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	writeZipFile := func(arc, full string) error {
		info, err := os.Stat(full)
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = arc
		header.Method = zip.Deflate
		w, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		src, err := os.Open(full)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(w, src)
		return err
	}
	for _, item := range copied {
		if err := writeZipFile(item.Arc, item.Full); err != nil {
			return failWrite(fmt.Errorf("%s (%s)", item.Arc, err))
		}
	}
	for _, item := range plainBlobs {
		if err := writeZipBytes(item.Arc, item.Data); err != nil {
			return failWrite(err)
		}
	}
	fidoKeys := make([]string, 0, len(fidoFiles))
	for key := range fidoFiles {
		fidoKeys = append(fidoKeys, key)
	}
	sort.Strings(fidoKeys)
	for _, key := range fidoKeys {
		if err := writeZipBytes(key, fidoFiles[key]); err != nil {
			return failWrite(err)
		}
	}
	if err := writeZipBytes("store-index.txt", []byte(strings.Join(indexLines, "\n"))); err != nil {
		return failWrite(err)
	}

	type regKey struct{ tag, key string }
	keys := []regKey{{fmt.Sprintf("SMARTCARDREADER-%s", card.Instance), tsbVSCEnumKey + `\` + card.Instance}}
	readerKey := fmt.Sprintf("%s\\Microsoft Virtual Smart Card %d", tsbVSCReaderKey, atoiLoose(card.Instance))
	if code, _ := e.run(120*time.Second, "reg", "query", readerKey); code == 0 {
		keys = append(keys, regKey{fmt.Sprintf("CalaisReader-%s", card.Instance), readerKey})
	}
	regDir, err := os.MkdirTemp("", "tpmvsc-reg-*")
	if err != nil {
		return failWrite(err)
	}
	defer os.RemoveAll(regDir)
	for _, item := range keys {
		regFile := filepath.Join(regDir, item.tag+".reg")
		if code, _ := e.run(120*time.Second, "reg", "export", item.key, regFile, "/y"); code != 0 {
			log = append(log, "导出注册表失败（已跳过）: "+item.key)
			continue
		}
		arc := fmt.Sprintf("%s/%s.reg", tsbRegistryDir, item.tag)
		if err := writeZipFile(arc, regFile); err != nil {
			return failWrite(fmt.Errorf("%s (%s)", arc, err))
		}
		registry = append(registry, tsbRegistryRecord{Key: item.key, File: arc})
	}
	if len(registry) == 0 {
		return failWrite(tsbErr("注册表导出失败：未拿到任何卡片设备节点，请确认卡片存在且以管理员运行"))
	}
	log = append(log, fmt.Sprintf("已导出注册表: %d 项", len(registry)))

	tpm := e.tpmIdentity()
	ek := tpm.EK
	ekLog := "读取失败（需管理员权限）"
	if ek != "" {
		short := ek
		if len(short) > 16 {
			short = short[:16]
		}
		ekLog = short + "…"
	}
	infoText := tpm.Info
	if infoText == "" {
		infoText = "型号未知"
	}
	log = append(log, fmt.Sprintf("本机 TPM: %s | EK=%s", infoText, ekLog))
	computer, _ := os.Hostname()
	filesOut := make([]tsbFileRecord, 0, len(copied))
	var totalSize int64
	for _, item := range copied {
		filesOut = append(filesOut, tsbFileRecord{Path: item.Arc, Size: item.Size, SHA256: item.SHA})
		totalSize += item.Size
	}
	notes := []string{
		"备份包含五部分：卡片数据目录（Tpm）、设备注册表、TPM 密钥索引（PCPKSP 下的 *.PCPKEY）、设备属性（卡片身份：卡片名与卡片 GUID）、以及卡片数据的 DPAPI 明文（dpapi/，见下）；不含 TPM 内部的密钥材料。",
		"卡片里的 keymaps / pinmaps / pinpolicy / blobs\\* 是 DPAPI 保护的，备份时用本机 DPAPI 解开成明文收进 dpapi/；还原时用目标机的 DPAPI 重新加密写回。因此备份包包含卡上密钥与 PIN 映射的明文，请把它当作与 PIN / 管理密钥同等敏感的文件保管。",
		"设备属性存在 Enum 下受 ACL 保护的 Properties 子键里，注册表导出带不回来，必须单独备份——少了它驱动不会向 PC/SC 发布读卡器。",
		"卡片私钥由 TPM 保护，磁盘上只有 TPM 封装后的数据；TPM 密钥索引只记录「KSP 密钥名 → TPM 对象」的映射，少了它换系统 / 重装后卡片起不来（读卡器都不会出现）。",
		"仅在「同一台电脑 + 同一 TPM（未清除）」上可以还原；换机、清除 TPM、删除卡片后再还原都可能无法恢复私钥，请同时保留卡片名称、PIN、PUK 与管理密码。",
	}
	if warning != "" {
		notes = append(notes, warning)
	}
	if fidoNote != "" {
		notes = append(notes, fidoNote)
	}
	manifestOut := tsbManifestOut{
		Format:      tsbBackupFormat,
		Tool:        "TPMSmartCard",
		ToolVersion: tsbToolVersion(),
		CreatedAt:   e.currentTime().Format("2006-01-02 15:04:05"),
		Computer:    computer,
		TPM:         tpm,
		Card: tsbManifestCardOut{
			Name:     cardName,
			Instance: card.Instance,
			EnumKey:  tsbVSCEnumKey + `\` + card.Instance,
		},
		Store: tsbManifestStoreOut{
			Dir:     e.paths.storeDir,
			Scope:   scope,
			GUID:    guid,
			Entries: entries,
			Index:   "store-index.txt",
		},
		Registry:         registry,
		PCP:              pcp,
		DPAPI:            dpapiRecords,
		Fido:             fidoSection,
		SystemRoot:       e.paths.systemRoot,
		DeviceProperties: properties,
		Files:            filesOut,
		Notes:            notes,
	}
	manifestBytes, err := tsbJSONEncodeIndent(manifestOut)
	if err != nil {
		return failWrite(err)
	}
	if err := writeZipBytes(manifestName, manifestBytes); err != nil {
		return failWrite(err)
	}
	if err := zw.Close(); err != nil {
		_ = outFile.Close()
		return report, tsbErr("写入备份文件失败: %s", err)
	}
	zw = nil
	if err := outFile.Close(); err != nil {
		outFile = nil
		return report, tsbErr("写入备份文件失败: %s", err)
	}
	outFile = nil
	if err := os.Rename(partPath, tsbPath); err != nil {
		return report, tsbErr("写入备份文件失败: %s", err)
	}
	cleanupPart = false
	log = append(log, "已生成备份文件: "+tsbPath)
	report = tsbBackupReport{
		File:      tsbPath,
		Card:      cardName,
		Instance:  card.Instance,
		Scope:     scope,
		Warning:   warning,
		FileCount: len(copied),
		Size:      totalSize,
		RegCount:  len(registry),
		Fido:      fidoSection,
		Log:       log,
	}
	return report, nil
}

func atoiLoose(text string) int {
	n, _ := strconv.Atoi(strings.TrimLeft(text, "0"))
	return n
}

func tsbDPAPISummary(records []tsbDPAPIRecord) string {
	var accounts []string
	machine := false
	for _, item := range records {
		name := item.Account
		if name == "" {
			name = "当前身份"
		}
		found := false
		for _, existing := range accounts {
			if existing == name {
				found = true
				break
			}
		}
		if !found {
			accounts = append(accounts, name)
		}
		if item.Flags&tsbDPAPIFlagMachine != 0 {
			machine = true
		}
	}
	scope := "用户"
	if machine {
		scope = "机器"
	}
	joined := strings.Join(accounts, "/")
	if joined == "" {
		joined = "当前身份"
	}
	return fmt.Sprintf("%s，%s作用域", joined, scope)
}

func (e *tsbEngine) readDeviceProperties(uid string) ([]tsbDeviceProp, bool) {
	if e.readDevicePropsFn != nil {
		return e.readDevicePropsFn(uid)
	}
	return tsbReadDevicePropertiesRaw(uid)
}

func (e *tsbEngine) writeDeviceProperties(uid string, props []tsbDeviceProp, sourceRoot string) []string {
	if e.writeDevicePropsFn != nil {
		return e.writeDevicePropsFn(uid, props, sourceRoot)
	}
	return tsbWriteDevicePropertiesRaw(uid, props, sourceRoot, e.paths.systemRoot)
}

func (e *tsbEngine) setDeviceStorePath(uid, storePath string) (bool, string) {
	if e.setStorePathFn != nil {
		return e.setStorePathFn(uid, storePath)
	}
	return tsbSetDeviceStorePathRaw(uid, storePath)
}

func (e *tsbEngine) devnodeState(uid string) (string, string) {
	if e.devnodeStateFn != nil {
		return e.devnodeStateFn(uid)
	}
	return tsbDevnodeStateRaw(uid)
}

func (e *tsbEngine) registerCardDevice(uid, friendlyName string) (bool, string) {
	if e.registerDeviceFn != nil {
		return e.registerDeviceFn(uid, friendlyName)
	}
	return tsbRegisterCardDeviceRaw(e, uid, friendlyName)
}

func (e *tsbEngine) dropOrphanEnumKey(uid string) (bool, string) {
	if e.dropOrphanFn != nil {
		return e.dropOrphanFn(uid)
	}
	return tsbDropOrphanEnumKeyRaw(e, uid)
}

func (e *tsbEngine) rescanDevices(uid string) []string {
	if e.rescanFn != nil {
		return e.rescanFn(uid)
	}
	return tsbRescanDevicesRaw(e, uid, 3)
}

func (e *tsbEngine) restartDevice(uid string) (bool, string) {
	if e.restartDeviceFn != nil {
		return e.restartDeviceFn(uid)
	}
	return tsbRestartDeviceRaw(e, uid)
}
