package backend

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type tsbRestoreReport struct {
	Card        string
	Instance    string
	FileCount   int
	RegCount    int
	Stale       []string
	TPMState    string
	KeyState    string
	DevState    string
	ReaderState string
	DPAPIState  string
	Bound       string
	FidoAdded   int
	FidoSkipped int
	Verdict     string
	LogFile     string
	Log         []string
}

func tsbClearReadonly(path string) {
	if _, err := os.Lstat(path); err != nil {
		return
	}
	_ = os.Chmod(path, 0666)
}

func tsbRemoveEntry(path string) {
	tsbClearReadonly(path)
	st, err := os.Lstat(path)
	if err != nil {
		return
	}
	if st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
		_ = os.RemoveAll(path)
		return
	}
	_ = os.Remove(path)
}

func (e *tsbEngine) takeControl(directory string) []string {
	var log []string
	if directory == "" {
		return log
	}
	if st, err := os.Stat(directory); err != nil || !st.IsDir() {
		return log
	}
	commands := [][]string{
		{"takeown", "/f", directory, "/r", "/d", "y", "/a"},
		{"icacls", directory, "/grant", "*S-1-5-32-544:(OI)(CI)F", "/t", "/c", "/q"},
	}
	for _, command := range commands {
		code, output := e.run(120*time.Second, command[0], command[1:]...)
		detail := "成功"
		if code != 0 {
			if output != "" {
				detail = firstOutputLine(output)
			} else {
				detail = strconv.Itoa(code)
			}
		}
		log = append(log, fmt.Sprintf("修复访问控制 %s %s: %s", command[0], directory, detail))
	}
	return log
}

func (e *tsbEngine) writeData(data []byte, target string, log *[]string) error {
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0755); err != nil {
		*log = append(*log, e.takeControl(parent)...)
		if st, statErr := os.Lstat(parent); statErr == nil && !st.IsDir() {
			*log = append(*log, "目标父级被同名文件占用，已移除后重建: "+parent)
			tsbRemoveEntry(parent)
		}
		if err := os.MkdirAll(parent, 0755); err != nil {
			return tsbErr("创建卡片数据目录失败: %s\n请先删除同名卡片或重启系统后重试。", err)
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		tsbClearReadonly(target)
		err := os.WriteFile(target, data, 0666)
		if err == nil {
			return nil
		}
		if !tsbIsPermissionErr(err) {
			return tsbErr("写入卡片数据失败: %s\n请先删除同名卡片或重启系统后重试", err)
		}
		if attempt == 1 {
			return tsbErr("写入卡片数据失败: %s\n目标可能只允许 SYSTEM 访问，或被智能卡服务占用。\n请确认以管理员身份运行、先删除同名卡片，或重启系统后重试。", err)
		}
		if st, statErr := os.Lstat(target); statErr == nil && st.IsDir() {
			*log = append(*log, "目标被同名目录占用，已移除后重写: "+target)
		}
		tsbRemoveEntry(target)
		*log = append(*log, e.takeControl(parent)...)
	}
	return tsbErr("写入卡片数据失败: %s", target)
}

func firstOutputLine(output string) string {
	output = strings.TrimSpace(output)
	if output == "" {
		return ""
	}
	return strings.TrimSpace(strings.Split(output, "\n")[0])
}

func tsbServiceStateRaw(e *tsbEngine, name string) string {
	_, output := e.run(120*time.Second, "sc", "query", name)
	re := regexp.MustCompile(`(?m)^\s*STATE\s*:\s*\d+\s+(\S+)`)
	if m := re.FindStringSubmatch(output); m != nil {
		return m[1]
	}
	return ""
}

func (e *tsbEngine) serviceState() string {
	if e.serviceStateFn != nil {
		return e.serviceStateFn(tsbCardService)
	}
	return tsbServiceStateRaw(e, tsbCardService)
}

func tsbServiceRaw(e *tsbEngine, action string) string {
	if action == "stop" && e.serviceState() == "STOPPED" {
		return fmt.Sprintf("智能卡服务 %s stop: 已经是停止状态", tsbCardService)
	}
	code, output := e.run(120*time.Second, "sc", action, tsbCardService)
	detail := strconv.Itoa(code)
	if output != "" {
		detail = firstOutputLine(output)
	}
	if code != 0 && action == "start" && strings.Contains(output, "1056") {
		return fmt.Sprintf("智能卡服务 %s start: 已在运行（1056）", tsbCardService)
	}
	if code != 0 && action == "stop" && strings.Contains(output, "1062") {
		return fmt.Sprintf("智能卡服务 %s stop: 未在运行（1062）", tsbCardService)
	}
	return fmt.Sprintf("智能卡服务 %s %s: %s", tsbCardService, action, detail)
}

func (e *tsbEngine) service(action string) string {
	if e.serviceFn != nil {
		return e.serviceFn(action)
	}
	return tsbServiceRaw(e, action)
}

func (e *tsbEngine) logDir() string {
	return filepath.Join(e.paths.appDataLog, "TPMSmartCard", "logs")
}

func (e *tsbEngine) saveLog(lines []string, tag string) string {
	if e.saveLogFn != nil {
		return e.saveLogFn(lines, tag)
	}
	folder := e.logDir()
	if err := os.MkdirAll(folder, 0755); err != nil {
		return ""
	}
	stamp := e.currentTime().Format("20060102-150405")
	path := filepath.Join(folder, fmt.Sprintf("%s-%s.log", tag, stamp))
	content := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return ""
	}
	return path
}

func tsbDropOrphanEnumKeyRaw(e *tsbEngine, uid string) (bool, string) {
	uid = tsbInstanceID(uid)
	if uid == "" {
		return false, "缺少实例编号，无法清理孤儿注册表项"
	}
	key := tsbVSCEnumKey + `\` + uid
	if code, _ := e.run(120*time.Second, "reg", "query", key); code != 0 {
		return true, fmt.Sprintf("Enum 项 %s 不存在，无需清理", key)
	}
	keep := filepath.Join(e.logDir(), fmt.Sprintf("enum-orphan-%s.reg", uid))
	e.run(120*time.Second, "reg", "export", key, keep, "/y")
	code, output := e.run(120*time.Second, "reg", "delete", key, "/f")
	if code != 0 {
		detail := strconv.Itoa(code)
		if first := firstOutputLine(output); first != "" {
			detail = first
		}
		return false, fmt.Sprintf("删除孤儿 Enum 项失败（%s）: %s", key, detail)
	}
	return true, fmt.Sprintf("已删除没有设备节点的 Enum 项 %s（原内容留底 %s）", key, keep)
}

func (e *tsbEngine) pcpDirOf(rel string) string {
	parts := strings.Split(strings.ReplaceAll(rel, `\`, "/"), "/")
	if len(parts) < 3 || parts[0] != tsbPCPDir {
		return ""
	}
	index, err := strconv.Atoi(parts[1])
	if err != nil || index < 0 || index >= len(e.paths.pcpDirs) {
		return ""
	}
	return e.paths.pcpDirs[index]
}

func (e *tsbEngine) restorePCPEntry(pkg *tsbPackage, rel string, item tsbFileRecord, log *[]string) int {
	folder := e.pcpDirOf(rel)
	if folder == "" {
		*log = append(*log, "跳过无法识别的 TPM 密钥索引条目: "+rel)
		return 0
	}
	parts := strings.Split(strings.ReplaceAll(rel, `\`, "/"), "/")
	inner := strings.Join(parts[2:], "/")
	if inner == "" {
		return 0
	}
	clean, err := entryPath(inner)
	if err != nil {
		*log = append(*log, "跳过无法识别的 TPM 密钥索引条目: "+rel)
		return 0
	}
	target := filepath.Join(folder, filepath.FromSlash(clean))
	if _, err := os.Stat(target); err == nil {
		*log = append(*log, "TPM 密钥索引已存在，按原样保留（未覆盖）: "+target)
		return 0
	}
	data, err := pkg.read(rel)
	if err != nil {
		*log = append(*log, fmt.Sprintf("读取备份里的 TPM 密钥索引失败，已跳过: %s (%s)", rel, err))
		return 0
	}
	if item.SHA256 != "" {
		sum := sha256.Sum256(data)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), item.SHA256) {
			*log = append(*log, "TPM 密钥索引校验不通过，已跳过: "+rel)
			return 0
		}
	}
	if err := e.writeData(data, target, log); err != nil {
		*log = append(*log, fmt.Sprintf("写入 TPM 密钥索引失败，已跳过: %s (%s)", target, err))
		return 0
	}
	*log = append(*log, "已还原 TPM 密钥索引: "+target)
	return 1
}

func (e *tsbEngine) reprotectDPAPI(pkg *tsbPackage, record tsbDPAPIRecord, fallback []byte, log *[]string) []byte {
	arcname := record.File
	inner := record.Path
	account := record.Account
	if account == "" {
		account = "SYSTEM"
	}
	flags := uint32(record.Flags)
	if arcname == "" || !pkg.exists(arcname) {
		*log = append(*log, "DPAPI 明文条目缺失，按原始密文写回: "+inner)
		return fallback
	}
	plain, err := pkg.read(arcname)
	if err != nil {
		*log = append(*log, fmt.Sprintf("读取 DPAPI 明文失败，按原始密文写回: %s (%s)", inner, err))
		return fallback
	}
	blob, note := e.dpapiProtect(plain, account, tsbDPAPIDefaultDesc, flags)
	if blob == nil {
		*log = append(*log, fmt.Sprintf("DPAPI 重新加密失败（%s），按原始密文写回: %s", note, inner))
		return fallback
	}
	return blob
}

func tsbBindingOK(bound, guid string) bool {
	if bound == "" {
		return false
	}
	tail := strings.TrimRight(strings.ReplaceAll(bound, "/", `\`), `\`)
	parts := strings.Split(tail, `\`)
	tail = parts[len(parts)-1]
	if guid != "" && !strings.EqualFold(tail, guid) {
		return false
	}
	st, err := os.Stat(bound)
	return err == nil && st.IsDir()
}

func (e *tsbEngine) dpapiState(guid string) (string, string) {
	if e.dpapiStateFn != nil {
		return e.dpapiStateFn(guid)
	}
	target := e.paths.storeDir
	if guid != "" {
		target = filepath.Join(e.paths.storeDir, guid)
	}
	if st, err := os.Stat(target); err != nil || !st.IsDir() {
		return "unknown", "卡片数据目录不存在，无法判断 DPAPI 状态"
	}
	blobs := 0
	var failed []string
	_ = filepath.WalkDir(target, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		var info *tsbDPAPIInfo
		func() {
			defer func() { _ = recover() }()
			info = e.dpapiBlobInfo(raw)
		}()
		if info == nil {
			return nil
		}
		blobs++
		plain, _ := e.dpapiUnprotect(raw)
		if plain == nil {
			rel, err := filepath.Rel(target, path)
			if err != nil {
				rel = path
			}
			failed = append(failed, strings.ReplaceAll(rel, `\`, "/"))
		}
		return nil
	})
	if blobs == 0 {
		return "none", "卡片数据里没有 DPAPI 保护的内容"
	}
	if len(failed) > 0 {
		shown := failed
		if len(shown) > 4 {
			shown = shown[:4]
		}
		return "fail", fmt.Sprintf("卡片上有 %d 个 DPAPI 保护的文件，其中 %d 个在本机解不开（%s）—— 这些数据的 DPAPI 主密钥不在本机；旧版工具做的备份会这样，需要用新版工具在源系统重新备份", blobs, len(failed), strings.Join(shown, ", "))
	}
	return "ok", fmt.Sprintf("卡片上的 %d 个 DPAPI 保护文件在本机均可解开", blobs)
}

func (e *tsbEngine) pcpIndexLines() []string {
	var lines []string
	for index, folder := range e.paths.pcpDirs {
		if st, err := os.Stat(folder); err != nil || !st.IsDir() {
			lines = append(lines, fmt.Sprintf("TPM 密钥索引目录[%d] 不存在: %s", index, folder))
			continue
		}
		var names []string
		_ = filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.HasSuffix(strings.ToUpper(d.Name()), ".PCPKEY") {
				rel, err := filepath.Rel(folder, path)
				if err != nil {
					rel = path
				}
				names = append(names, rel)
			}
			return nil
		})
		sort.Strings(names)
		shown := names
		if len(shown) > 6 {
			shown = shown[:6]
		}
		lines = append(lines, fmt.Sprintf("TPM 密钥索引目录[%d] %s: %d 个 .PCPKEY %s", index, folder, len(names), strings.Join(shown, ", ")))
	}
	return lines
}

func (e *tsbEngine) diagnostics(uid, guid string) []string {
	if e.diagnosticsFn != nil {
		return e.diagnosticsFn(uid, guid)
	}
	return e.diagnosticsRaw(uid, guid)
}

func (e *tsbEngine) diagnosticsRaw(uid, guid string) []string {
	uid = tsbInstanceID(uid)
	lines := []string{"---- 现场诊断 ----"}
	if uid != "" {
		enumKey := tsbVSCEnumKey + `\` + uid
		code, _ := e.run(120*time.Second, "reg", "query", enumKey)
		state := "不存在"
		if code == 0 {
			state = "存在"
		}
		lines = append(lines, fmt.Sprintf("设备枚举注册表项 %s: %s", enumKey, state))
		readerKey := fmt.Sprintf("%s\\Microsoft Virtual Smart Card %d", tsbVSCReaderKey, atoiLoose(uid))
		code, _ = e.run(120*time.Second, "reg", "query", readerKey)
		state = "不存在"
		if code == 0 {
			state = "存在"
		}
		lines = append(lines, fmt.Sprintf("读卡器注册项 %s: %s", readerKey, state))
	} else {
		lines = append(lines, "备份里没有实例编号，跳过注册表项检查")
	}
	stateText := map[string]string{"ok": "可访问", "missing": "不存在", "denied": "无法访问（需要管理员权限）"}[e.storeState()]
	lines = append(lines, fmt.Sprintf("卡片数据目录 %s: %s", e.paths.storeDir, stateText))
	if guid != "" {
		target := filepath.Join(e.paths.storeDir, guid)
		if st, err := os.Stat(target); err == nil && st.IsDir() {
			entries, _ := os.ReadDir(target)
			names := make([]string, 0, len(entries))
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
			sort.Strings(names)
			shown := names
			if len(shown) > 8 {
				shown = shown[:8]
			}
			lines = append(lines, fmt.Sprintf("卡片数据目录 %s: 存在，含 %d 个条目 %s", target, len(names), strings.Join(shown, ", ")))
		} else {
			lines = append(lines, fmt.Sprintf("卡片数据目录 %s: 不存在（备份未写进去）", target))
		}
	}
	serviceText := e.serviceState()
	if serviceText == "" {
		serviceText = "查询失败"
	}
	lines = append(lines, fmt.Sprintf("智能卡服务 %s: %s", tsbCardService, serviceText))
	devState, devText := e.devnodeState(uid)
	lines = append(lines, fmt.Sprintf("设备节点 ROOT\\SMARTCARDREADER\\%s: %s（%s）", uid, devState, devText))
	boundStore := e.deviceStorePath(uid)
	if boundStore == "" {
		boundStore = "（空）"
	}
	lines = append(lines, "设备绑定的 store 路径: "+boundStore)
	props, ok := e.readDeviceProperties(uid)
	if !ok || props == nil {
		lines = append(lines, "设备属性: 读取失败（无法判断卡片身份属性是否齐全）")
	} else {
		vendor := tsbVendorPropertyCount(props)
		suffix := ""
		if vendor == 0 {
			suffix = "  ← 缺少卡片身份属性，读卡器不会被发布到 PC/SC"
		}
		lines = append(lines, fmt.Sprintf("设备属性: %d 项，其中厂商卡片身份 %d 项%s", len(props), vendor, suffix))
	}
	lines = append(lines, e.pcpIndexLines()...)
	dpapiState, dpapiText := e.dpapiState(guid)
	lines = append(lines, fmt.Sprintf("卡片数据 DPAPI（%s）: %s", dpapiState, dpapiText))
	return lines
}

func (e *tsbEngine) openscTool(name string) string {
	var roots []string
	if home := os.Getenv("TPMSMART_HOME"); home != "" {
		if st, err := os.Stat(home); err == nil && st.IsDir() {
			roots = append(roots, home)
		}
	}
	if e.root != "" {
		roots = append(roots, e.root)
	}
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(exe))
	}
	for _, root := range roots {
		for _, base := range []string{root, filepath.Join(root, "resources")} {
			path := filepath.Join(base, "OpenSC", name)
			if st, err := os.Stat(path); err == nil && !st.IsDir() {
				return path
			}
		}
	}
	return ""
}

func (e *tsbEngine) readerIndex(uid string) int {
	uid = tsbInstanceID(uid)
	tool := e.openscTool("opensc-tool.exe")
	if uid == "" || tool == "" {
		return -1
	}
	code, output := e.run(60*time.Second, tool, "--list-readers")
	if code != 0 && output == "" {
		return -1
	}
	name := fmt.Sprintf("Microsoft Virtual Smart Card %d", atoiLoose(uid))
	prefixRe := regexp.MustCompile(`^(\d+)\s`)
	nameRe := regexp.MustCompile(regexp.QuoteMeta(name) + `(?!\d)`)
	for _, line := range strings.Split(output, "\n") {
		text := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		m := prefixRe.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		if nameRe.MatchString(text) {
			index, err := strconv.Atoi(m[1])
			if err == nil {
				return index
			}
		}
	}
	return -1
}

func (e *tsbEngine) readerState(uid string) (string, string) {
	if e.readerStateFn != nil {
		return e.readerStateFn(uid)
	}
	uid = tsbInstanceID(uid)
	if uid == "" {
		return "unknown", "读卡器状态未知：备份里没有实例编号"
	}
	tool := e.openscTool("opensc-tool.exe")
	if tool == "" {
		return "unknown", "读卡器状态未知：未找到 resources\\OpenSC\\opensc-tool.exe"
	}
	code, output := e.run(60*time.Second, tool, "--list-readers")
	if code != 0 && output == "" {
		return "unknown", fmt.Sprintf("读卡器状态未知：调用 %s 失败(%d)", tool, code)
	}
	name := fmt.Sprintf("Microsoft Virtual Smart Card %d", atoiLoose(uid))
	pattern := regexp.MustCompile(regexp.QuoteMeta(name) + `(?!\d)`)
	for _, line := range strings.Split(output, "\n") {
		loc := pattern.FindStringIndex(line)
		if loc == nil {
			continue
		}
		flag := strings.ToLower(strings.TrimRight(line[:loc[0]], " \t\r\n"))
		if strings.HasSuffix(flag, "yes") {
			return "card", "读卡器已出现且卡片可识别: " + name
		}
		if strings.HasSuffix(flag, "no") {
			return "reader_only", fmt.Sprintf("读卡器已出现但没有卡片: %s（设备或卡片数据未正确加载）", name)
		}
		return "reader_only", fmt.Sprintf("读卡器已出现: %s（无法确认卡片是否加载）", name)
	}
	return "absent", "读卡器尚未出现: " + name
}

func (e *tsbEngine) cardKeyObjects(uid string) string {
	if e.cardKeyObjectsFn != nil {
		return e.cardKeyObjectsFn(uid)
	}
	index := e.readerIndex(uid)
	if index < 0 {
		return "卡片私钥对象: 未找到读卡器，跳过"
	}
	tool := e.openscTool("pkcs15-tool.exe")
	if tool == "" {
		return "卡片私钥对象: 未找到 resources\\OpenSC\\pkcs15-tool.exe，跳过"
	}
	code, output := e.run(60*time.Second, tool, "--reader", strconv.Itoa(index), "--list-keys")
	var keys []string
	for _, line := range strings.Split(output, "\n") {
		text := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if strings.HasPrefix(text, "Private") {
			keys = append(keys, text)
		}
	}
	if len(keys) == 0 {
		detail := fmt.Sprintf("退出码 %d", code)
		if trimmed := strings.TrimSpace(output); trimmed != "" {
			detail = strings.TrimSpace(strings.Split(trimmed, "\n")[0])
		}
		return "卡片私钥对象: 未发现（卡片数据可能不完整）: " + detail
	}
	if len(keys) > 3 {
		keys = keys[:3]
	}
	return "卡片私钥对象: " + strings.Join(keys, "; ")
}

func tsbRestoreVerdict(devState, readerCode, bound, guid, dpapi string) string {
	if readerCode == "card" {
		if dpapi == "fail" {
			return "卡片已出现，但卡上的密钥 / PIN 数据在本机解不开（DPAPI 主密钥不在本机）：证书与私钥都不会显示。旧版工具做的备份会这样，请用新版工具在源系统重新备份后再还原"
		}
		return "成功：读卡器已出现且卡片可识别，可以直接使用（建议用 PIN 做一次签名验证私钥）"
	}
	if devState == "missing" {
		return "设备节点没能建出来：注册表已写回，但系统没有把它枚举成设备（工具已尝试用 SetupDi 重建，结果见日志）。请把日志发出来定位；重启系统后再执行一次还原也可能完成"
	}
	if readerCode == "reader_only" {
		if !tsbBindingOK(bound, guid) {
			return "读卡器已出现但卡片没加载：设备到 store 目录的绑定没有生效。重启系统后再执行一次还原即可完成绑定"
		}
		return "读卡器已出现但卡片没加载：store 绑定正常，问题在卡片数据或 TPM 密钥。请确认备份与 TPM 均来自同一台机器（换机 / 清过 TPM 时私钥无法恢复）"
	}
	if readerCode == "absent" {
		return fmt.Sprintf("读卡器未出现（设备节点状态 %s）：设备建出来了但驱动没有向 PC/SC 发布读卡器。最常见原因是缺少该卡片的「卡片身份属性」或「TPM 密钥索引」——换系统 / 重装时需要备份里带上它们（见诊断里的「设备属性」「TPM 密钥索引目录」）。请把日志发出来定位", devState)
	}
	return "无法判定结果，请查看下方日志与诊断信息"
}

func (e *tsbEngine) restoreBackup(packagePath string, force bool) (tsbRestoreReport, error) {
	var report tsbRestoreReport
	if !e.isAdmin() {
		return report, tsbErr("需要管理员权限：请以管理员身份运行本工具后再还原")
	}
	pkg, err := tsbOpenPackage(packagePath)
	if err != nil {
		return report, err
	}
	defer pkg.close()
	manifest := pkg.manifest
	card := manifest.Card
	cardName := card.Name
	uid := tsbInstanceID(tsbCardInstanceRaw(card.Instance))
	tpmState, tpmText := e.checkTPM(manifest.TPM)
	log := []string{"TPM 校验: " + tpmText}
	if tpmState == "mismatch" {
		if !force {
			return report, tsbErr("备份的 TPM 与本机不一致，已中止还原（确认风险后可强制还原）：%s", tpmText)
		}
		log = append(log, "已按用户确认强制还原（TPM 不一致）")
	}

	log = append(log, e.service("stop"))
	stale := []string{}
	fileCount, regCount, pcpCount, dpapiCount := 0, 0, 0, 0
	fidoAdded, fidoSkipped := 0, 0
	restoreErr := func() error {
		dpapiMap := map[string]tsbDPAPIRecord{}
		for _, item := range manifest.DPAPI {
			dpapiMap[item.Path] = item
		}
		entries := manifest.Files
		if len(entries) > 0 {
			if e.storeState() == "denied" {
				return tsbErr("无权访问卡片数据目录，请以管理员身份运行本工具: %s", e.paths.storeDir)
			}
			for _, item := range entries {
				rel := strings.ReplaceAll(item.Path, `\`, "/")
				if strings.HasPrefix(rel, tsbPCPDir+"/") {
					pcpCount += e.restorePCPEntry(pkg, rel, item, &log)
					continue
				}
				if !strings.HasPrefix(rel, tsbFilesDir+"/") {
					continue
				}
				inner := rel[len(tsbFilesDir)+1:]
				if !pkg.exists(rel) {
					return tsbErr("备份文件缺失: %s", rel)
				}
				data, err := pkg.read(rel)
				if err != nil {
					return err
				}
				if item.SHA256 != "" {
					sum := sha256.Sum256(data)
					if !strings.EqualFold(hex.EncodeToString(sum[:]), item.SHA256) {
						stale = append(stale, inner)
					}
				}
				if record, ok := dpapiMap[inner]; ok {
					data = e.reprotectDPAPI(pkg, record, data, &log)
					dpapiCount++
				}
				clean, err := entryPath(inner)
				if err != nil {
					return tsbErr("备份文件路径非法: %s", rel)
				}
				target := filepath.Join(e.paths.storeDir, filepath.FromSlash(clean))
				if err := e.writeData(data, target, &log); err != nil {
					return err
				}
				fileCount++
			}
			log = append(log, fmt.Sprintf("已还原卡片数据文件: %d 个", fileCount))
			if pcpCount > 0 {
				log = append(log, fmt.Sprintf("已还原 TPM 密钥索引文件: %d 个", pcpCount))
			}
			if dpapiCount > 0 {
				log = append(log, fmt.Sprintf("已用本机 DPAPI 重新加密 %d 个卡片数据文件", dpapiCount))
			}
		} else {
			log = append(log, "备份中没有卡片数据文件，仅还原注册表")
		}

		fidoAdded, fidoSkipped = e.fidoRestore(pkg, manifest.Fido, manifest.Store.GUID, &log)

		regDir, err := os.MkdirTemp("", "tpmvsc-reg-*")
		if err != nil {
			return err
		}
		func() {
			defer os.RemoveAll(regDir)
			for _, item := range manifest.Registry {
				rel := strings.ReplaceAll(item.File, `\`, "/")
				if !pkg.exists(rel) {
					log = append(log, fmt.Sprintf("注册表备份缺失，已跳过: %s", item.File))
					continue
				}
				base := filepath.Base(rel)
				if base == "" || base == "." || base == `\` || base == "/" {
					base = "restore.reg"
				}
				regFile := filepath.Join(regDir, base)
				data, err := pkg.read(rel)
				if err != nil {
					log = append(log, fmt.Sprintf("读写注册表备份失败，已跳过: %s (%s)", rel, err))
					continue
				}
				if err := os.WriteFile(regFile, data, 0644); err != nil {
					log = append(log, fmt.Sprintf("写入临时注册表文件失败，已跳过: %s (%s)", rel, err))
					continue
				}
				code, output := e.run(120*time.Second, "reg", "import", regFile)
				if code != 0 {
					log = append(log, fmt.Sprintf("导入注册表失败: %s (%s)", item.Key, output))
					continue
				}
				regCount++
				log = append(log, "已导入注册表: "+item.Key)
			}
		}()
		return nil
	}()
	log = append(log, e.service("start"))
	if restoreErr != nil {
		return report, restoreErr
	}

	log = append(log, e.rescanDevices(uid)...)
	devState, devText := e.devnodeState(uid)
	if devState == "missing" {
		log = append(log, fmt.Sprintf("PnP 没有创建 ROOT\\SMARTCARDREADER\\%s 设备节点（%s），改用 SetupDi 设备注册接口重建", uid, devText))
		cleaned, text := e.dropOrphanEnumKey(uid)
		log = append(log, text)
		if cleaned {
			made, text := e.registerCardDevice(uid, cardName)
			log = append(log, text)
			if made {
				log = append(log, e.rescanDevices(uid)...)
				devState, devText = e.devnodeState(uid)
				log = append(log, fmt.Sprintf("重建后设备节点状态: %s（%s）", devState, devText))
			}
		}
	} else {
		log = append(log, fmt.Sprintf("设备节点状态: %s（%s）", devState, devText))
	}

	if devState != "missing" {
		log = append(log, e.writeDeviceProperties(uid, manifest.DeviceProperties, manifest.SystemRoot)...)
		log = append(log, e.rescanDevices(uid)...)
	}

	log = append(log, e.service("stop"))
	log = append(log, e.service("start"))

	readerCode, readerText := e.readerState(uid)
	log = append(log, readerText)

	guid := manifest.Store.GUID
	if guid == "" {
		guid = e.cardStoreGUID(uid)
	}
	bound := e.deviceStorePath(uid)
	if tsbBindingOK(bound, guid) {
		log = append(log, "设备已绑定 store: "+bound)
	} else if guid == "" {
		log = append(log, "备份里没有 store GUID，跳过设备绑定修复")
	} else {
		target := filepath.Join(e.paths.storeDir, guid) + string(os.PathSeparator)
		if bound != "" {
			log = append(log, fmt.Sprintf("设备当前绑定的 store 不是备份里的这张卡（%s），按备份写回: %s", bound, target))
		}
		ok, text := e.setDeviceStorePath(uid, target)
		if ok {
			log = append(log, fmt.Sprintf("已写回设备属性（store 路径）: %s（%s）", target, text))
			log = append(log, e.rescanDevices(uid)...)
			readerCode, readerText = e.readerState(uid)
			log = append(log, readerText)
		} else {
			log = append(log, "未能写回设备属性（store 路径）: "+text)
		}
	}
	bound = e.deviceStorePath(uid)

	if readerCode != "card" {
		ok, text := e.restartDevice(uid)
		log = append(log, "重启卡片设备: "+text)
		if ok {
			log = append(log, e.service("stop"))
			e.sleepFor(time.Second)
			log = append(log, e.service("start"))
			readerCode, readerText = e.readerState(uid)
			log = append(log, readerText)
		}
	}

	log = append(log, e.cardKeyObjects(uid))
	keyState, keyText := e.tpmKeyReport(guid)
	log = append(log, "TPM 密钥自检: "+keyText)

	devState, devText = e.devnodeState(uid)
	log = append(log, fmt.Sprintf("设备节点状态: %s（%s）", devState, devText))
	dpapiCode, dpapiText := e.dpapiState(guid)
	log = append(log, "卡片数据 DPAPI 检查: "+dpapiText)
	verdict := tsbRestoreVerdict(devState, readerCode, bound, guid, dpapiCode)

	absPath, err := filepath.Abs(packagePath)
	if err != nil {
		absPath = packagePath
	}
	reportLog := []string{"还原结论: " + verdict, "备份文件: " + absPath}
	reportLog = append(reportLog, log...)
	reportLog = append(reportLog, e.diagnostics(uid, guid)...)
	logFile := e.saveLog(reportLog, "restore")
	if logFile == "" {
		reportLog = append(reportLog, "还原日志文件: （写入失败）")
	} else {
		reportLog = append(reportLog, "还原日志文件: "+logFile)
	}
	report = tsbRestoreReport{
		Card:        cardName,
		Instance:    uid,
		FileCount:   fileCount,
		RegCount:    regCount,
		Stale:       stale,
		TPMState:    tpmState,
		KeyState:    keyState,
		DevState:    devState,
		ReaderState: readerCode,
		DPAPIState:  dpapiCode,
		Bound:       bound,
		FidoAdded:   fidoAdded,
		FidoSkipped: fidoSkipped,
		Verdict:     verdict,
		LogFile:     logFile,
		Log:         reportLog,
	}
	return report, nil
}
