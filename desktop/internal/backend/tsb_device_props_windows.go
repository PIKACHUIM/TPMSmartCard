package backend

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	tsbVSCDevpropSet      = "{2065F23D-D989-4F8F-B769-4A3D779FAF0B}"
	tsbVSCDevpropStorePID = 2
	tsbDevpropTypeString  = 0x00000012
	tsbDevpropTypeStrList = 0x00002012
	tsbCRBufferSmall      = 0x1A

	tsbPropSetTPMVSC    = "{2065F23D-D989-4F8F-B769-4A3D779FAF0B}"
	tsbPropSetSimulator = "{2BEED4A8-5721-4C27-AF9A-82EC36181B4D}"
	tsbDevpropKeySize   = 20

	tsbReaderClassGUID  = "{50DD5230-BA8A-11D1-BF5D-0000F805F530}"
	tsbReaderHardwareID = `VirtualSmartcardReader\reader`

	tsbDIFRegisterDevice = 0x19
	tsbSPDRPHardwareID   = 0x01
	tsbSPDRPFriendlyName = 0x0C
	tsbInstallFlagForce  = 0x01

	tsbDIFPropertyChange = 0x12
	tsbDICSPropChange    = 0x02
	tsbDICSFlagGlobal    = 0x01
)

var tsbVendorPropSets = []string{
	tsbNormalizeFmtid(tsbPropSetTPMVSC),
	tsbNormalizeFmtid(tsbPropSetSimulator),
}

type tsbSPDevInfoData struct {
	cbSize    uint32
	ClassGuid windows.GUID
	DevInst   uint32
	Reserved  uintptr
}

type tsbDevPropKey struct {
	Fmtid windows.GUID
	PID   uint32
}

type tsbSPClassInstallHeader struct {
	cbSize          uint32
	InstallFunction uint32
}

type tsbSPPropChangeParams struct {
	Header      tsbSPClassInstallHeader
	StateChange uint32
	Scope       uint32
	HwProfile   uint32
}

type tsbRawDeviceProp struct {
	Key  tsbDevPropKey
	Type uint32
	Data []byte
}

type tsbDeviceProp struct {
	Fmtid string `json:"fmtid"`
	PID   int64  `json:"pid"`
	Type  int64  `json:"type"`
	Data  string `json:"data"`
}

var (
	tsbSetupapi = windows.NewLazySystemDLL("setupapi.dll")
	tsbNewdev   = windows.NewLazySystemDLL("newdev.dll")
	tsbCfgmgr32 = windows.NewLazySystemDLL("cfgmgr32.dll")

	tsbProcSetupDiCreateDeviceInfoList   = tsbSetupapi.NewProc("SetupDiCreateDeviceInfoList")
	tsbProcSetupDiDestroyDeviceInfoList  = tsbSetupapi.NewProc("SetupDiDestroyDeviceInfoList")
	tsbProcSetupDiOpenDeviceInfoW        = tsbSetupapi.NewProc("SetupDiOpenDeviceInfoW")
	tsbProcSetupDiCreateDeviceInfoW      = tsbSetupapi.NewProc("SetupDiCreateDeviceInfoW")
	tsbProcSetupDiSetDeviceRegistryProp  = tsbSetupapi.NewProc("SetupDiSetDeviceRegistryPropertyW")
	tsbProcSetupDiCallClassInstaller     = tsbSetupapi.NewProc("SetupDiCallClassInstaller")
	tsbProcSetupDiGetDevicePropertyKeys  = tsbSetupapi.NewProc("SetupDiGetDevicePropertyKeys")
	tsbProcSetupDiGetDevicePropertyW     = tsbSetupapi.NewProc("SetupDiGetDevicePropertyW")
	tsbProcSetupDiSetDevicePropertyW     = tsbSetupapi.NewProc("SetupDiSetDevicePropertyW")
	tsbProcSetupDiSetClassInstallParamsW = tsbSetupapi.NewProc("SetupDiSetClassInstallParamsW")
	tsbProcUpdateDriverForPnPDevicesW    = tsbNewdev.NewProc("UpdateDriverForPlugAndPlayDevicesW")

	tsbProcCMLocateDevNodeW     = tsbCfgmgr32.NewProc("CM_Locate_DevNodeW")
	tsbProcCMGetDevNodeStatus   = tsbCfgmgr32.NewProc("CM_Get_DevNode_Status")
	tsbProcCMGetDevNodeProperty = tsbCfgmgr32.NewProc("CM_Get_DevNode_PropertyW")
	tsbProcCMSetDevNodeProperty = tsbCfgmgr32.NewProc("CM_Set_DevNode_PropertyW")
	tsbProcCMReenumerateDevNode = tsbCfgmgr32.NewProc("CM_Reenumerate_DevNode")
)

func tsbLastErrorCode(err error) uint32 {
	if err == nil {
		return 0
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return uint32(errno)
	}
	return 0
}

func tsbParseGUID(text string) (windows.GUID, bool) {
	s := strings.TrimSpace(strings.Trim(text, "{}"))
	parts := strings.Split(s, "-")
	if len(parts) != 5 || len(parts[0]) != 8 || len(parts[1]) != 4 || len(parts[2]) != 4 || len(parts[3]) != 4 || len(parts[4]) != 12 {
		return windows.GUID{}, false
	}
	v1, err1 := strconv.ParseUint(parts[0], 16, 32)
	v2, err2 := strconv.ParseUint(parts[1], 16, 16)
	v3, err3 := strconv.ParseUint(parts[2], 16, 16)
	if err1 != nil || err2 != nil || err3 != nil {
		return windows.GUID{}, false
	}
	var g windows.GUID
	g.Data1, g.Data2, g.Data3 = uint32(v1), uint16(v2), uint16(v3)
	rest := parts[3] + parts[4]
	for i := 0; i < 8; i++ {
		b, err := strconv.ParseUint(rest[i*2:i*2+2], 16, 8)
		if err != nil {
			return windows.GUID{}, false
		}
		g.Data4[i] = byte(b)
	}
	return g, true
}

func tsbGUIDToString(g windows.GUID) string {
	return fmt.Sprintf("%08x-%04x-%04x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		g.Data1, g.Data2, g.Data3, g.Data4[0], g.Data4[1], g.Data4[2], g.Data4[3], g.Data4[4], g.Data4[5], g.Data4[6], g.Data4[7])
}

func tsbNormalizeFmtid(text string) string {
	text = strings.TrimSpace(strings.Trim(strings.ToLower(text), "{}"))
	return text
}

func tsbIsVendorFmtid(fmtid string) bool {
	norm := tsbNormalizeFmtid(fmtid)
	for _, item := range tsbVendorPropSets {
		if norm == item {
			return true
		}
	}
	return false
}

func tsbVendorPropertyCount(props []tsbDeviceProp) int {
	count := 0
	for _, item := range props {
		if tsbIsVendorFmtid(item.Fmtid) {
			count++
		}
	}
	return count
}

func tsbCMDeviceID(uid string) string {
	return `ROOT\SMARTCARDREADER\` + tsbInstanceID(uid)
}

func tsbCMLocateDevNode(deviceID string) (uint32, bool) {
	var node uint32
	var idPtr *uint16
	if deviceID != "" {
		idPtr, _ = windows.UTF16PtrFromString(deviceID)
	}
	r, _, _ := tsbProcCMLocateDevNodeW.Call(
		uintptr(unsafe.Pointer(&node)),
		uintptr(unsafe.Pointer(idPtr)),
		0,
	)
	return node, r == 0
}

func tsbCMGetDevNodeStatus(node uint32) (status, problem uint32, ok bool) {
	r, _, _ := tsbProcCMGetDevNodeStatus.Call(
		uintptr(unsafe.Pointer(&status)),
		uintptr(unsafe.Pointer(&problem)),
		uintptr(node),
		0,
	)
	return status, problem, r == 0
}

func tsbDevicePropKey(fmtid string, pid uint32) (tsbDevPropKey, bool) {
	guid, ok := tsbParseGUID(fmtid)
	if !ok {
		return tsbDevPropKey{}, false
	}
	return tsbDevPropKey{Fmtid: guid, PID: pid}, true
}

func tsbDecodeUTF16LELossy(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	n := len(raw) / 2
	units := make([]uint16, n)
	for i := 0; i < n; i++ {
		units[i] = binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
	}
	return string(utf16.Decode(units))
}

func tsbEncodeUTF16LEFull(text string) []byte {
	units := utf16.Encode([]rune(text))
	out := make([]byte, len(units)*2)
	for i, u := range units {
		binary.LittleEndian.PutUint16(out[i*2:], u)
	}
	return out
}

func tsbDeviceStorePathRaw(uid string) string {
	uid = tsbInstanceID(uid)
	if uid == "" {
		return ""
	}
	node, ok := tsbCMLocateDevNode(tsbCMDeviceID(uid))
	if !ok {
		return ""
	}
	prop, ok := tsbDevicePropKey(tsbVSCDevpropSet, tsbVSCDevpropStorePID)
	if !ok {
		return ""
	}
	var propType, size uint32
	r, _, _ := tsbProcCMGetDevNodeProperty.Call(
		uintptr(node),
		uintptr(unsafe.Pointer(&prop)),
		uintptr(unsafe.Pointer(&propType)),
		0,
		uintptr(unsafe.Pointer(&size)),
		0,
	)
	if (r != 0 && r != tsbCRBufferSmall) || size == 0 || size > 1<<20 {
		return ""
	}
	buf := make([]byte, size)
	r, _, _ = tsbProcCMGetDevNodeProperty.Call(
		uintptr(node),
		uintptr(unsafe.Pointer(&prop)),
		uintptr(unsafe.Pointer(&propType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
	)
	if r != 0 || int(size) > len(buf) {
		return ""
	}
	return strings.TrimSpace(strings.TrimRight(tsbDecodeUTF16LELossy(buf[:size]), "\x00"))
}

func tsbSetDeviceStorePathRaw(uid, storePath string) (bool, string) {
	uid = tsbInstanceID(uid)
	if uid == "" || storePath == "" {
		return false, "缺少实例编号或 store 路径，未写回设备属性"
	}
	node, ok := tsbCMLocateDevNode(tsbCMDeviceID(uid))
	if !ok {
		return false, fmt.Sprintf("设备节点 ROOT\\SMARTCARDREADER\\%s 还没有被 PnP 创建出来，现在写不进设备属性", uid)
	}
	if !strings.HasSuffix(storePath, `\`) {
		storePath += `\`
	}
	prop, ok := tsbDevicePropKey(tsbVSCDevpropSet, tsbVSCDevpropStorePID)
	if !ok {
		return false, "设备属性键无效"
	}
	encoded := tsbEncodeUTF16LEFull(storePath)
	buffer := make([]byte, len(encoded)+2) // 含结尾 NUL
	copy(buffer, encoded)
	r, _, _ := tsbProcCMSetDevNodeProperty.Call(
		uintptr(node),
		uintptr(unsafe.Pointer(&prop)),
		uintptr(tsbDevpropTypeString),
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(len(buffer)),
		0,
	)
	if r != 0 {
		return false, fmt.Sprintf("写回设备属性失败: CONFIGRET=%d（0x1F=数据无效、0x33=权限不足）", r)
	}
	back := tsbDeviceStorePathRaw(uid)
	if strings.ToLower(strings.TrimRight(strings.ReplaceAll(back, "/", `\`), `\`)) != strings.ToLower(strings.TrimRight(storePath, `\`)) {
		return false, fmt.Sprintf("设备属性写入后回读不一致（读到 %q），绑定可能未生效", back)
	}
	return true, "属性回读校验通过"
}

func tsbDevnodeStateRaw(uid string) (string, string) {
	uid = tsbInstanceID(uid)
	if uid == "" {
		return "unknown", "没有实例编号，无法查询设备节点"
	}
	node, ok := tsbCMLocateDevNode(tsbCMDeviceID(uid))
	if !ok {
		return "missing", fmt.Sprintf("PnP 设备树里没有 ROOT\\SMARTCARDREADER\\%s （注册表项存在不代表设备已被创建）", uid)
	}
	status, problem, ok := tsbCMGetDevNodeStatus(node)
	if !ok {
		return "present", "设备节点存在，但状态查询失败"
	}
	if status&0x00000008 != 0 {
		return "started", "设备节点已创建且驱动已启动"
	}
	if problem != 0 {
		return "problem", fmt.Sprintf("设备节点存在但报错（问题码 0x%X）", problem)
	}
	return "present", "设备节点存在但驱动未启动"
}

func tsbSetupDiDestroy(info uintptr) {
	if info != 0 {
		tsbProcSetupDiDestroyDeviceInfoList.Call(info)
	}
}

func tsbSetupDiOpenDevice(uid string) (uintptr, tsbSPDevInfoData, bool) {
	uid = tsbInstanceID(uid)
	if uid == "" {
		return 0, tsbSPDevInfoData{}, false
	}
	info, _, _ := tsbProcSetupDiCreateDeviceInfoList.Call(0, 0)
	if info == 0 || info == ^uintptr(0) {
		return 0, tsbSPDevInfoData{}, false
	}
	data := tsbSPDevInfoData{cbSize: uint32(unsafe.Sizeof(tsbSPDevInfoData{}))}
	name, _ := windows.UTF16PtrFromString(tsbCMDeviceID(uid))
	r, _, _ := tsbProcSetupDiOpenDeviceInfoW.Call(
		info,
		uintptr(unsafe.Pointer(name)),
		0,
		0,
		uintptr(unsafe.Pointer(&data)),
	)
	if r == 0 {
		tsbSetupDiDestroy(info)
		return 0, tsbSPDevInfoData{}, false
	}
	return info, data, true
}

func tsbSetupDiPropertyEntries(info uintptr, data *tsbSPDevInfoData) ([]tsbRawDeviceProp, error) {
	var needed uint32
	r, _, lastErr := tsbProcSetupDiGetDevicePropertyKeys.Call(
		info,
		uintptr(unsafe.Pointer(data)),
		0,
		0,
		uintptr(unsafe.Pointer(&needed)),
		0,
	)
	if needed == 0 {
		if r == 0 {
			if code := tsbLastErrorCode(lastErr); code != 0 {
				return nil, fmt.Errorf("SetupDiGetDevicePropertyKeys 查询属性数量失败（错误码 %d）", code)
			}
		}
		return []tsbRawDeviceProp{}, nil
	}
	if needed > 65536 {
		return nil, fmt.Errorf("SetupDiGetDevicePropertyKeys 属性数量异常: %d", needed)
	}
	keys := make([]tsbDevPropKey, needed)
	r, _, lastErr = tsbProcSetupDiGetDevicePropertyKeys.Call(
		info,
		uintptr(unsafe.Pointer(data)),
		uintptr(unsafe.Pointer(&keys[0])),
		uintptr(needed),
		uintptr(unsafe.Pointer(&needed)),
		0,
	)
	if r == 0 {
		return nil, fmt.Errorf("SetupDiGetDevicePropertyKeys 读取属性列表失败（错误码 %d）", tsbLastErrorCode(lastErr))
	}
	results := make([]tsbRawDeviceProp, 0, needed)
	for i := 0; i < int(needed) && i < len(keys); i++ {
		key := keys[i]
		var ptype, required uint32
		tsbProcSetupDiGetDevicePropertyW.Call(
			info,
			uintptr(unsafe.Pointer(data)),
			uintptr(unsafe.Pointer(&key)),
			uintptr(unsafe.Pointer(&ptype)),
			0,
			0,
			uintptr(unsafe.Pointer(&required)),
			0,
		)
		size := required
		if size == 0 || size > 65536 {
			continue
		}
		blob := make([]byte, size)
		r, _, _ := tsbProcSetupDiGetDevicePropertyW.Call(
			info,
			uintptr(unsafe.Pointer(data)),
			uintptr(unsafe.Pointer(&key)),
			uintptr(unsafe.Pointer(&ptype)),
			uintptr(unsafe.Pointer(&blob[0])),
			uintptr(size),
			uintptr(unsafe.Pointer(&required)),
			0,
		)
		if r == 0 {
			continue
		}
		if int(required) > len(blob) {
			continue
		}
		results = append(results, tsbRawDeviceProp{Key: key, Type: ptype, Data: blob[:required]})
	}
	return results, nil
}

func tsbReadDevicePropertiesRaw(uid string) ([]tsbDeviceProp, bool) {
	uid = tsbInstanceID(uid)
	if uid == "" {
		return nil, false
	}
	info, data, ok := tsbSetupDiOpenDevice(uid)
	if !ok {
		return nil, false
	}
	defer tsbSetupDiDestroy(info)
	entries, err := tsbSetupDiPropertyEntries(info, &data)
	if err != nil {
		return nil, false
	}
	records := make([]tsbDeviceProp, 0, len(entries))
	for _, entry := range entries {
		records = append(records, tsbDeviceProp{
			Fmtid: tsbGUIDToString(entry.Key.Fmtid),
			PID:   int64(entry.Key.PID),
			Type:  int64(entry.Type),
			Data:  base64.StdEncoding.EncodeToString(entry.Data),
		})
	}
	return records, true
}

func tsbReplaceFold(text, old, replacement string) string {
	if old == "" {
		return text
	}
	lowerText, lowerOld := strings.ToLower(text), strings.ToLower(old)
	var b strings.Builder
	start := 0
	for {
		idx := strings.Index(lowerText[start:], lowerOld)
		if idx < 0 {
			b.WriteString(text[start:])
			break
		}
		idx += start
		b.WriteString(text[start:idx])
		b.WriteString(replacement)
		start = idx + len(old)
	}
	return b.String()
}

func tsbRewriteSystemRootBlob(blob []byte, ptype uint32, sourceRoot, targetRoot string) []byte {
	if ptype != tsbDevpropTypeString && ptype != tsbDevpropTypeStrList {
		return blob
	}
	source := strings.TrimRight(sourceRoot, `\`)
	if source == "" || strings.EqualFold(source, targetRoot) {
		return blob
	}
	if len(blob)%2 != 0 {
		return blob
	}
	text, ok := tsbDecodeUTF16LESafe(blob)
	if !ok {
		return blob
	}
	if !strings.Contains(strings.ToLower(text), strings.ToLower(source)) {
		return blob
	}
	return tsbEncodeUTF16LEFull(tsbReplaceFold(text, source, targetRoot))
}

func tsbDecodeUTF16LESafe(raw []byte) (string, bool) {
	if len(raw)%2 != 0 {
		return "", false
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
	}
	return string(utf16.Decode(units)), true
}

func tsbWriteDevicePropertiesRaw(uid string, records []tsbDeviceProp, sourceRoot, targetRoot string) []string {
	if len(records) == 0 {
		return []string{"备份里没有设备属性（老版本备份），跳过补充卡片身份属性"}
	}
	info, data, ok := tsbSetupDiOpenDevice(uid)
	if !ok {
		return []string{"设备节点不存在，跳过写回设备属性（卡片身份属性是驱动认出卡片的关键）"}
	}
	defer tsbSetupDiDestroy(info)
	existing := map[tsbDevPropKey][]byte{}
	if entries, err := tsbSetupDiPropertyEntries(info, &data); err == nil {
		for _, entry := range entries {
			existing[entry.Key] = entry.Data
		}
	}
	written, fixed, skipped := 0, 0, 0
	var failed []string
	for _, record := range records {
		fmtid := tsbNormalizeFmtid(record.Fmtid)
		if fmtid == "" {
			continue
		}
		key, ok := tsbDevicePropKey(fmtid, uint32(record.PID))
		if !ok {
			continue
		}
		blob, err := base64.StdEncoding.DecodeString(record.Data)
		if err != nil {
			continue
		}
		ptype := uint32(record.Type)
		if len(blob) == 0 || ptype == 0 {
			continue
		}
		blob = tsbRewriteSystemRootBlob(blob, ptype, sourceRoot, targetRoot)
		have, ok := existing[key]
		if ok {
			if !tsbIsVendorFmtid(fmtid) || bytes.Equal(have, blob) {
				skipped++
				continue
			}
			fixed++
		}
		r, _, _ := tsbProcSetupDiSetDevicePropertyW.Call(
			info,
			uintptr(unsafe.Pointer(&data)),
			uintptr(unsafe.Pointer(&key)),
			uintptr(ptype),
			uintptr(unsafe.Pointer(&blob[0])),
			uintptr(len(blob)),
			0,
		)
		if r != 0 {
			written++
		} else {
			failed = append(failed, fmt.Sprintf("%s,%d", fmtid, record.PID))
			if ok {
				fixed--
			}
		}
	}
	lines := []string{fmt.Sprintf("已写回设备属性: %d 项（其中卡片身份被纠正 %d 项，本机已有且一致 %d 项未改动）", written, fixed, skipped)}
	if len(failed) > 0 {
		if len(failed) > 6 {
			failed = failed[:6]
		}
		lines = append(lines, "以下设备属性写入失败（不影响其它项）: "+strings.Join(failed, ", "))
	}
	return lines
}

func tsbWideMulti(text string) []byte {
	units := windows.StringToUTF16(text)
	if len(units) > 0 && units[len(units)-1] == 0 {
		units = units[:len(units)-1]
	}
	units = append(units, 0, 0)
	out := make([]byte, len(units)*2)
	for i, u := range units {
		binary.LittleEndian.PutUint16(out[i*2:], u)
	}
	return out
}

func tsbRegisterCardDeviceRaw(e *tsbEngine, uid, friendlyName string) (bool, string) {
	uid = tsbInstanceID(uid)
	if uid == "" {
		return false, "缺少实例编号，无法注册设备"
	}
	classGUID, ok := tsbParseGUID(tsbReaderClassGUID)
	if !ok {
		return false, "读卡器类 GUID 无效"
	}
	deviceName := tsbCMDeviceID(uid)
	info, _, lastErr := tsbProcSetupDiCreateDeviceInfoList.Call(uintptr(unsafe.Pointer(&classGUID)), 0)
	if info == 0 || info == ^uintptr(0) {
		return false, fmt.Sprintf("SetupDiCreateDeviceInfoList 失败（错误码 %d）", tsbLastErrorCode(lastErr))
	}
	defer tsbSetupDiDestroy(info)
	data := tsbSPDevInfoData{cbSize: uint32(unsafe.Sizeof(tsbSPDevInfoData{}))}
	namePtr, _ := windows.UTF16PtrFromString(deviceName)
	var friendlyPtr *uint16
	if friendlyName != "" {
		friendlyPtr, _ = windows.UTF16PtrFromString(friendlyName)
	}
	r, _, lastErr := tsbProcSetupDiCreateDeviceInfoW.Call(
		info,
		uintptr(unsafe.Pointer(namePtr)),
		uintptr(unsafe.Pointer(&classGUID)),
		uintptr(unsafe.Pointer(friendlyPtr)),
		0,
		0,
		uintptr(unsafe.Pointer(&data)),
	)
	if r == 0 {
		return false, fmt.Sprintf("SetupDiCreateDeviceInfoW(%s) 失败（错误码 %d）", deviceName, tsbLastErrorCode(lastErr))
	}
	hardware := tsbWideMulti(tsbReaderHardwareID)
	r, _, lastErr = tsbProcSetupDiSetDeviceRegistryProp.Call(
		info,
		uintptr(unsafe.Pointer(&data)),
		uintptr(tsbSPDRPHardwareID),
		uintptr(unsafe.Pointer(&hardware[0])),
		uintptr(len(hardware)),
	)
	if r == 0 {
		return false, fmt.Sprintf("写入 HardwareID 失败（错误码 %d）", tsbLastErrorCode(lastErr))
	}
	if friendlyName != "" {
		label := tsbWideMulti(friendlyName)
		tsbProcSetupDiSetDeviceRegistryProp.Call(
			info,
			uintptr(unsafe.Pointer(&data)),
			uintptr(tsbSPDRPFriendlyName),
			uintptr(unsafe.Pointer(&label[0])),
			uintptr(len(label)),
		)
	}
	r, _, lastErr = tsbProcSetupDiCallClassInstaller.Call(
		uintptr(tsbDIFRegisterDevice),
		info,
		uintptr(unsafe.Pointer(&data)),
	)
	if r == 0 {
		return false, fmt.Sprintf("DIF_REGISTERDEVICE 失败（错误码 %d）", tsbLastErrorCode(lastErr))
	}
	hwidPtr, _ := windows.UTF16PtrFromString(tsbReaderHardwareID)
	infPtr, _ := windows.UTF16PtrFromString(e.paths.readerInf)
	var reboot uint32
	r, _, lastErr = tsbProcUpdateDriverForPnPDevicesW.Call(
		0,
		uintptr(unsafe.Pointer(hwidPtr)),
		uintptr(unsafe.Pointer(infPtr)),
		uintptr(tsbInstallFlagForce),
		uintptr(unsafe.Pointer(&reboot)),
	)
	if r == 0 {
		return false, fmt.Sprintf("UpdateDriverForPlugAndPlayDevices 失败（错误码 %d）", tsbLastErrorCode(lastErr))
	}
	if friendlyName != "" {
		e.run(120*time.Second, "reg", "add", tsbVSCEnumKey+`\`+uid,
			"/v", "FriendlyName", "/t", "REG_SZ", "/d", friendlyName, "/f")
	}
	rebootText := "False"
	if reboot != 0 {
		rebootText = "True"
	}
	return true, fmt.Sprintf("已用 SetupDi 注册设备 %s（需要重启=%s）", deviceName, rebootText)
}

func tsbRestartDeviceRaw(e *tsbEngine, uid string) (bool, string) {
	uid = tsbInstanceID(uid)
	if uid == "" {
		return false, "缺少实例编号，未重启设备"
	}
	text := ""
	if info, data, ok := tsbSetupDiOpenDevice(uid); ok {
		params := tsbSPPropChangeParams{
			Header: tsbSPClassInstallHeader{
				cbSize:          uint32(unsafe.Sizeof(tsbSPPropChangeParams{})),
				InstallFunction: tsbDIFPropertyChange,
			},
			StateChange: tsbDICSPropChange,
			Scope:       tsbDICSFlagGlobal,
			HwProfile:   0,
		}
		r, _, lastErr := tsbProcSetupDiSetClassInstallParamsW.Call(
			info,
			uintptr(unsafe.Pointer(&data)),
			uintptr(unsafe.Pointer(&params.Header)),
			uintptr(unsafe.Sizeof(params)),
		)
		if r == 0 {
			text = fmt.Sprintf("SetupDiSetClassInstallParams 失败（%d）", tsbLastErrorCode(lastErr))
		} else {
			r, _, lastErr = tsbProcSetupDiCallClassInstaller.Call(
				uintptr(tsbDIFPropertyChange),
				info,
				uintptr(unsafe.Pointer(&data)),
			)
			if r != 0 {
				tsbSetupDiDestroy(info)
				return true, "已重启卡片设备（SetupAPI DICS_PROPCHANGE）"
			}
			text = fmt.Sprintf("SetupDiCallClassInstaller 失败（%d）", tsbLastErrorCode(lastErr))
		}
		tsbSetupDiDestroy(info)
	} else {
		text = "打不开设备实例"
	}
	code, output := e.run(120*time.Second, "pnputil", "/restart-device", tsbCMDeviceID(uid))
	if code == 0 {
		return true, "已重启卡片设备（pnputil /restart-device）"
	}
	first := ""
	if output != "" {
		first = strings.TrimSpace(strings.Split(output, "\n")[0])
	}
	if first != "" {
		text += "；" + first
	}
	return false, "重启卡片设备失败: " + text
}

func tsbRescanDevicesRaw(e *tsbEngine, uid string, attempts int) []string {
	uid = tsbInstanceID(uid)
	dnStarted := uint32(0x00000008)
	sync := uint32(0x00000001)
	started := func(node uint32) bool {
		status, _, ok := tsbCMGetDevNodeStatus(node)
		return ok && status&dnStarted != 0
	}
	waitStarted := func(node uint32, seconds float64) bool {
		deadline := time.Now().Add(time.Duration(seconds * float64(time.Second)))
		for {
			if started(node) {
				return true
			}
			if !time.Now().Before(deadline) {
				return false
			}
			e.sleepFor(500 * time.Millisecond)
		}
	}
	root, ok := tsbCMLocateDevNode("")
	if !ok {
		return []string{"定位设备树根节点失败，已跳过设备重新枚举"}
	}
	var log []string
	var node uint32
	found := false
	for attempt := 1; attempt <= attempts; attempt++ {
		r, _, _ := tsbProcCMReenumerateDevNode.Call(uintptr(root), uintptr(sync))
		state := "成功"
		if r != 0 {
			state = fmt.Sprintf("失败(code=%d)", r)
		}
		log = append(log, fmt.Sprintf("第 %d 次重新枚举设备（等效于「扫描检测硬件改动」）: %s", attempt, state))
		if uid == "" {
			return log
		}
		if n, ok := tsbCMLocateDevNode(tsbCMDeviceID(uid)); ok {
			node, found = n, true
			break
		}
		if attempt == 1 {
			code, output := e.run(120*time.Second, "pnputil", "/scan-devices")
			detail := "成功"
			if code != 0 {
				if output != "" {
					detail = strings.Split(output, "\n")[0]
				} else {
					detail = strconv.Itoa(code)
				}
			}
			log = append(log, "pnputil /scan-devices 兜底扫描: "+detail)
		}
		e.sleepFor(time.Second)
	}
	if !found {
		log = append(log, fmt.Sprintf("PnP 仍未创建 ROOT\\SMARTCARDREADER\\%s：设备节点建不出来时，只能等重启系统后由系统重新枚举，重启后再执行一次还原即可完成绑定", uid))
		return log
	}
	tsbProcCMReenumerateDevNode.Call(uintptr(node), uintptr(sync))
	if waitStarted(node, 8) {
		log = append(log, fmt.Sprintf("卡片设备已就绪: ROOT\\SMARTCARDREADER\\%s", uid))
	} else {
		state, text := e.devnodeState(uid)
		log = append(log, fmt.Sprintf("卡片设备状态: %s（%s）", state, text))
	}
	return log
}
