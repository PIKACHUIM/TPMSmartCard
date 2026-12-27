package backend

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"io"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	settingSSHBuiltin = "ssh_agent_builtin"
	settingSSHGitSSH  = "ssh_agent_git_ssh"
	settingSSHGitPrev = "ssh_agent_git_prev"

	sshPipeName   = `\\.\pipe\openssh-ssh-agent`
	sshPipeSDDL   = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;OW)(A;;GA;;;%s)"
	sshPipeLabel  = "S:(ML;;NW;;;LW)"
	sshMessageMax = 256 * 1024
	sshPipeBuffer = 64 * 1024

	sshAgentFailure         = 5
	sshAgentSuccess         = 6
	sshAgentRequestIDs      = 11
	sshAgentIdentitiesAns   = 12
	sshAgentSignRequest     = 13
	sshAgentSignResponse    = 14
	sshAgentRSAWithSHA2_256 = 2
	sshAgentRSAWithSHA2_512 = 4
)

type sshKeyInfo struct {
	alg      string
	kind     string
	blob     []byte
	half     int
	size     int
	hashName string
}

func sshKeyInfoForDER(der []byte) (sshKeyInfo, error) {
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return sshKeyInfo{}, err
	}
	switch key := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		alg, blob, err := sshPublicKey(der)
		if err != nil {
			return sshKeyInfo{}, err
		}
		return sshKeyInfo{alg: alg, kind: "rsa", blob: blob, size: (key.N.BitLen() + 7) / 8, hashName: "sha1"}, nil
	case *ecdsa.PublicKey:
		alg, blob, err := sshPublicKey(der)
		if err != nil {
			return sshKeyInfo{}, err
		}
		switch key.Curve.Params().Name {
		case "P-256":
			return sshKeyInfo{alg: alg, kind: "ecdsa", blob: blob, half: 32, hashName: "sha256"}, nil
		case "P-384":
			return sshKeyInfo{alg: alg, kind: "ecdsa", blob: blob, half: 48, hashName: "sha384"}, nil
		case "P-521":
			return sshKeyInfo{alg: alg, kind: "ecdsa", blob: blob, half: 66, hashName: "sha512"}, nil
		}
		return sshKeyInfo{}, errors.New("不支持的椭圆曲线")
	default:
		return sshKeyInfo{}, fmt.Errorf("不支持的密钥类型：%T", cert.PublicKey)
	}
}

func sshReadString(data []byte, offset int) ([]byte, int, error) {
	if offset+4 > len(data) {
		return nil, offset, errors.New("报文长度不足")
	}
	size := int(binary.BigEndian.Uint32(data[offset : offset+4]))
	start := offset + 4
	end := start + size
	if end > len(data) {
		return nil, offset, errors.New("报文长度越界")
	}
	return data[start:end], end, nil
}

func sshNewHash(name string) (hash.Hash, error) {
	switch name {
	case "sha1":
		return sha1.New(), nil
	case "sha256":
		return sha256.New(), nil
	case "sha384":
		return sha512.New384(), nil
	case "sha512":
		return sha512.New(), nil
	}
	return nil, errors.New("不支持的摘要算法")
}

// Windows 加密 API ==========================================================
var (
	procNCryptSignHash   = windows.NewLazySystemDLL("ncrypt.dll").NewProc("NCryptSignHash")
	procNCryptFreeObject = windows.NewLazySystemDLL("ncrypt.dll").NewProc("NCryptFreeObject")
	procNCryptSetProp    = windows.NewLazySystemDLL("ncrypt.dll").NewProc("NCryptSetProperty")
)

const (
	cryptAcquireCacheFlag                    = 0x00000001
	cryptAcquireOnlyNCryptFlag               = 0x00040000
	certNCryptKeySpec                        = 0xFFFFFFFF
	bcryptPadPKCS1                           = 0x00000002
	certStoreProvSystemW                     = 10
	certSystemStoreCurrentUser               = 0x00010000
	certStoreReadOnlyFlag                    = 0x00008000
	pipeAccessDuplex                         = 0x00000003
	pipeTypeByte                             = 0x00000000
	pipeReadmodeByte                         = 0x00000000
	pipeWait                                 = 0x00000000
	pipeRejectRemoteClients                  = 0x00000008
	pipeUnlimitedInstances                   = 255
	fileFlagFirstPipeInstance                = 0x00080000
	genericReadWrite                         = windows.GENERIC_READ | windows.GENERIC_WRITE
	errorNoData                syscall.Errno = 232
	errorNoDataDetected        syscall.Errno = 1104
	errorPipeNotFound          syscall.Errno = 2
)

func sshErrorText(code uint32) string {
	switch code {
	case 0x8010006B:
		return "用户取消了 PIN 输入"
	case 0x8010006C:
		return "PIN 输入被取消"
	case 0x80100069:
		return "智能卡已移除"
	case 0x8010006A:
		return "PIN 已被锁定"
	case 0x8010000C:
		return "没有可用的智能卡读卡器"
	case 0x80090010:
		return "密钥对象已存在"
	case 0x8009000B:
		return "密钥状态无效（PIN 未验证或已锁定）"
	case 0x80090027:
		return "密钥句柄无效"
	case 0x80092004:
		return "没有找到对象"
	}
	return fmt.Sprintf("错误码 0x%08X", code)
}

func sshErrnoCode(err error) uint32 {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return uint32(errno)
	}
	return 0
}

func sshAcquireKey(ctx *windows.CertContext) (windows.Handle, bool, error) {
	var handle windows.Handle
	var spec uint32
	freeIt := false
	err := windows.CryptAcquireCertificatePrivateKey(ctx,
		cryptAcquireCacheFlag|cryptAcquireOnlyNCryptFlag,
		nil, &handle, &spec, &freeIt)
	if err != nil {
		return 0, false, errors.New("取不到证书私钥：" + sshErrorText(sshErrnoCode(err)))
	}
	if spec != certNCryptKeySpec {
		if handle != 0 && freeIt {
			procNCryptFreeObject.Call(uintptr(handle))
		}
		return 0, false, errors.New("该私钥不是 CNG 密钥（老式 CSP），本代理无法使用")
	}
	return handle, freeIt, nil
}

func sshReleaseKey(handle windows.Handle, freeIt bool) {
	if handle != 0 && freeIt {
		procNCryptFreeObject.Call(uintptr(handle))
	}
}

func sshClearPin(handle windows.Handle) {
	name, err := windows.UTF16PtrFromString("SmartCardPin")
	if err != nil {
		return
	}
	var empty [1]uint16
	procNCryptSetProp.Call(uintptr(handle), uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(&empty[0])), uintptr(2), 0)
}

type sshPKCS1PaddingInfo struct {
	pszAlgID *uint16
}

func sshNCryptSignHash(handle windows.Handle, info sshKeyInfo, digest []byte, algID string) ([]byte, error) {
	var padding sshPKCS1PaddingInfo
	var padPtr uintptr
	var flags uint32
	var size int
	if info.kind == "rsa" {
		if algID == "" {
			algID = "SHA256"
		}
		alg, err := windows.UTF16PtrFromString(algID)
		if err != nil {
			return nil, err
		}
		padding.pszAlgID = alg
		padPtr = uintptr(unsafe.Pointer(&padding))
		flags = bcryptPadPKCS1
		size = info.size
	} else {
		padPtr = 0
		flags = 0
		size = info.half * 2
	}
	if size <= 0 {
		return nil, errors.New("签名长度异常")
	}
	var digestPtr uintptr
	if len(digest) > 0 {
		digestPtr = uintptr(unsafe.Pointer(&digest[0]))
	}
	buf := make([]byte, size)
	var done uint32
	r1, _, _ := procNCryptSignHash.Call(
		uintptr(handle), padPtr,
		digestPtr, uintptr(len(digest)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
		uintptr(unsafe.Pointer(&done)), uintptr(flags))
	if r1 != 0 {
		return nil, errors.New("签名失败：" + sshErrorText(uint32(r1)))
	}
	if int(done) > len(buf) {
		done = uint32(len(buf))
	}
	return buf[:done], nil
}

func sshBuildSignature(info sshKeyInfo, raw []byte, algName string) ([]byte, error) {
	if info.kind == "rsa" {
		out := sshString([]byte(algName))
		return append(out, sshString(raw)...), nil
	}
	if len(raw) != info.half*2 {
		return nil, fmt.Errorf("ECDSA 签名长度异常：%d", len(raw))
	}
	r := new(big.Int).SetBytes(raw[:info.half])
	s := new(big.Int).SetBytes(raw[info.half:])
	body := append(sshMPInt(r), sshMPInt(s)...)
	out := sshString([]byte(algName))
	return append(out, sshString(body)...), nil
}

var sshSignMu sync.Mutex

func sshSignWithContext(ctx *windows.CertContext, info sshKeyInfo, data []byte, flags uint32) (string, []byte, error) {
	algName, hashName, algID := info.alg, info.hashName, ""
	if info.kind == "rsa" {
		if flags&sshAgentRSAWithSHA2_512 != 0 {
			algName, hashName, algID = "rsa-sha2-512", "sha512", "SHA512"
		} else if flags&sshAgentRSAWithSHA2_256 != 0 {
			algName, hashName, algID = "rsa-sha2-256", "sha256", "SHA256"
		} else {
			algName, hashName, algID = "ssh-rsa", "sha1", "SHA1"
		}
	}
	h, err := sshNewHash(hashName)
	if err != nil {
		return "", nil, err
	}
	h.Write(data)
	digest := h.Sum(nil)
	handle, freeIt, err := sshAcquireKey(ctx)
	if err != nil {
		return "", nil, err
	}
	defer sshReleaseKey(handle, freeIt)
	raw, err := sshNCryptSignHash(handle, info, digest, algID)
	if err != nil {
		return "", nil, err
	}
	sshClearPin(handle)
	sig, err := sshBuildSignature(info, raw, algName)
	if err != nil {
		return "", nil, err
	}
	return algName, sig, nil
}

func sshOpenMyStore() (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString("MY")
	if err != nil {
		return 0, err
	}
	store, err := windows.CertOpenStore(certStoreProvSystemW, 0, 0,
		certSystemStoreCurrentUser|certStoreReadOnlyFlag,
		uintptr(unsafe.Pointer(name)))
	if err != nil {
		return 0, fmt.Errorf("打不开证书存储：%w", err)
	}
	return store, nil
}

func sshAllowedThumbs() map[string]bool {
	items := sshRememberedList()
	allowed := map[string]bool{}
	for _, item := range items {
		thumb := strings.ToUpper(item.Thumb)
		if thumb != "" {
			allowed[thumb] = true
		}
	}
	return allowed
}

type sshAgentIdentity struct {
	Blob    []byte
	Comment string
}

func sshIdentities() []sshAgentIdentity {
	allowed := sshAllowedThumbs()
	if len(allowed) == 0 {
		return nil
	}
	stored, err := sshStoreCertificates()
	if err != nil {
		return nil
	}
	var result []sshAgentIdentity
	for _, row := range stored {
		thumb := strings.ToUpper(row.Thumb)
		if !allowed[thumb] {
			continue
		}
		info, err := sshKeyInfoForDER(row.DER)
		if err != nil {
			continue
		}
		comment := row.Name
		if comment == "" {
			comment = "TPMSmartCard"
		}
		short := thumb
		if len(short) > 8 {
			short = short[:8]
		}
		result = append(result, sshAgentIdentity{Blob: info.blob, Comment: comment + " " + short})
	}
	return result
}

func sshSignRequest(keyBlob, data []byte, flags uint32) (string, []byte, error) {
	allowed := sshAllowedThumbs()
	if len(allowed) == 0 {
		return "", nil, errors.New("该证书尚未启用注册 SSH 服务")
	}
	sshSignMu.Lock()
	defer sshSignMu.Unlock()
	store, err := sshOpenMyStore()
	if err != nil {
		return "", nil, err
	}
	defer windows.CertCloseStore(store, 0)
	var prev *windows.CertContext
	count := 0
	for {
		ctx, err := windows.CertEnumCertificatesInStore(store, prev)
		if err != nil || ctx == nil {
			break
		}
		prev = ctx
		count++
		der := append([]byte(nil), unsafe.Slice(ctx.EncodedCert, ctx.Length)...)
		sum := sha1.Sum(der)
		thumb := strings.ToUpper(hex.EncodeToString(sum[:]))
		if !allowed[thumb] {
			continue
		}
		if _, ok := sshKeyProvider(ctx); !ok {
			continue
		}
		info, err := sshKeyInfoForDER(der)
		if err != nil {
			continue
		}
		if !bytes.Equal(info.blob, keyBlob) {
			continue
		}
		// 当前上下文在下一次枚举前仍然有效，直接用它完成签名。
		return sshSignWithContext(ctx, info, data, flags)
	}
	if count == 0 {
		return "", nil, errors.New("代理里没有匹配的私钥（证书可能不在 Windows 个人证书存储里）")
	}
	return "", nil, errors.New("代理里没有匹配的私钥（证书可能不在 Windows 个人证书存储里）")
}

func sshAgentHandleMessage(payload []byte) []byte {
	failure := []byte{sshAgentFailure}
	if len(payload) == 0 {
		return failure
	}
	switch payload[0] {
	case sshAgentRequestIDs:
		keys := sshIdentities()
		body := sshU32(len(keys))
		for _, key := range keys {
			body = append(body, sshString(key.Blob)...)
			body = append(body, sshString([]byte(key.Comment))...)
		}
		return append([]byte{sshAgentIdentitiesAns}, body...)
	case sshAgentSignRequest:
		keyBlob, offset, err := sshReadString(payload, 1)
		if err != nil {
			return failure
		}
		data, offset, err := sshReadString(payload, offset)
		if err != nil {
			return failure
		}
		var flags uint32
		if offset+4 <= len(payload) {
			flags = binary.BigEndian.Uint32(payload[offset : offset+4])
		}
		allowed := false
		for _, id := range sshIdentities() {
			if bytes.Equal(id.Blob, keyBlob) {
				allowed = true
				break
			}
		}
		if !allowed {
			return failure
		}
		_, signature, err := sshSignRequest(keyBlob, data, flags)
		if err != nil || len(signature) == 0 {
			return failure
		}
		return append([]byte{sshAgentSignResponse}, sshString(signature)...)
	default:
		// 只读代理：ADD_IDENTITY / REMOVE_IDENTITY / LOCK / EXTENSION 一律拒绝。
		return failure
	}
}

// 命名管道服务 ==============================================================
type sshPipeCandidate struct {
	sa  *windows.SecurityAttributes
	sd  *windows.SECURITY_DESCRIPTOR
	tag string
}

func sshCurrentUserSID() string {
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil || user == nil || user.User.Sid == nil {
		return ""
	}
	return user.User.Sid.String()
}

func sshPipeCandidates() []sshPipeCandidate {
	var candidates []sshPipeCandidate
	if sid := sshCurrentUserSID(); sid != "" {
		for _, pair := range []struct{ label, tag string }{
			{sshPipeLabel, "本用户 + 低完整性"},
			{"", "本用户"},
		} {
			sd, err := windows.SecurityDescriptorFromString(fmt.Sprintf(sshPipeSDDL, sid) + pair.label)
			if err != nil || sd == nil {
				continue
			}
			sa := &windows.SecurityAttributes{
				Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
				SecurityDescriptor: sd,
				InheritHandle:      0,
			}
			candidates = append(candidates, sshPipeCandidate{sa: sa, sd: sd, tag: pair.tag})
		}
	}
	candidates = append(candidates, sshPipeCandidate{tag: "系统默认"})
	return candidates
}

func sshPipePresent() bool {
	ptr, err := windows.UTF16PtrFromString(sshPipeName)
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(ptr, genericReadWrite, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err == nil {
		windows.CloseHandle(h)
		return true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case windows.ERROR_FILE_NOT_FOUND, windows.ERROR_PATH_NOT_FOUND:
			return false
		case windows.ERROR_PIPE_BUSY, windows.ERROR_ACCESS_DENIED:
			return true
		}
	}
	return false
}

type sshAgentServer struct {
	mu           sync.Mutex
	running      bool
	stop         chan struct{}
	done         chan struct{}
	handles      map[windows.Handle]struct{}
	listenHandle windows.Handle
	errorText    string
	securityDesc string
}

var sshAgent = &sshAgentServer{handles: map[windows.Handle]struct{}{}}

func (s *sshAgentServer) runningNow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *sshAgentServer) status() (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errorText, s.securityDesc
}

func (s *sshAgentServer) setListenHandle(handle windows.Handle) {
	s.mu.Lock()
	s.listenHandle = handle
	s.mu.Unlock()
}

func (s *sshAgentServer) addHandle(handle windows.Handle) {
	s.mu.Lock()
	s.handles[handle] = struct{}{}
	s.mu.Unlock()
}

func (s *sshAgentServer) takeHandle(handle windows.Handle) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.handles[handle]; ok {
		delete(s.handles, handle)
		return true
	}
	return false
}

func (s *sshAgentServer) takeListenHandle(handle windows.Handle) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listenHandle == handle {
		s.listenHandle = 0
		return true
	}
	return false
}

func (s *sshAgentServer) closeListenHandle(handle windows.Handle) {
	if s.takeListenHandle(handle) {
		windows.CloseHandle(handle)
	}
}

func (s *sshAgentServer) setError(text string) {
	s.mu.Lock()
	s.errorText = text
	s.mu.Unlock()
}

func (s *sshAgentServer) newInstance(first bool, candidates []sshPipeCandidate, state *int) (windows.Handle, error) {
	flags := uint32(pipeAccessDuplex)
	if first {
		flags |= fileFlagFirstPipeInstance
	}
	mode := uint32(pipeTypeByte | pipeReadmodeByte | pipeWait | pipeRejectRemoteClients)
	ptr, err := windows.UTF16PtrFromString(sshPipeName)
	if err != nil {
		return 0, err
	}
	var lastErr error
	for *state < len(candidates) {
		cand := candidates[*state]
		handle, err := windows.CreateNamedPipe(ptr, flags, mode, pipeUnlimitedInstances,
			sshPipeBuffer, sshPipeBuffer, 0, cand.sa)
		if err == nil {
			s.mu.Lock()
			s.securityDesc = cand.tag
			s.mu.Unlock()
			return handle, nil
		}
		lastErr = err
		if first && err == windows.ERROR_ACCESS_DENIED {
			if sshPipePresent() {
				return 0, fmt.Errorf("管道 %s 已被其它进程占用：请先停用系统自带的 ssh-agent 服务或旧的 SSHCardAgent.exe", sshPipeName)
			}
			if *state+1 < len(candidates) {
				*state++
				continue
			}
			return 0, err
		}
		if *state+1 < len(candidates) {
			*state++
			continue
		}
		return 0, fmt.Errorf("创建命名管道失败：%s", err)
	}
	if lastErr != nil {
		return 0, fmt.Errorf("创建命名管道失败：%s", lastErr)
	}
	return 0, errors.New("创建命名管道失败")
}

func (s *sshAgentServer) listen(stop <-chan struct{}, done chan struct{}, ready chan<- string) {
	defer func() {
		s.mu.Lock()
		s.running = false
		s.listenHandle = 0
		s.mu.Unlock()
		close(done)
	}()
	candidates := sshPipeCandidates()
	state := 0
	handle, err := s.newInstance(true, candidates, &state)
	if err != nil {
		s.setError(err.Error())
		ready <- err.Error()
		return
	}
	s.setListenHandle(handle)
	ready <- ""
	for {
		select {
		case <-stop:
			s.closeListenHandle(handle)
			return
		default:
		}
		err := windows.ConnectNamedPipe(handle, nil)
		if err != nil && err != windows.ERROR_PIPE_CONNECTED {
			s.closeListenHandle(handle)
			select {
			case <-stop:
				return
			default:
			}
			handle, err = s.newInstance(false, candidates, &state)
			if err != nil {
				s.setError(err.Error())
				return
			}
			s.setListenHandle(handle)
			continue
		}
		select {
		case <-stop:
			s.closeListenHandle(handle)
			return
		default:
		}
		next, nextErr := s.newInstance(false, candidates, &state)
		s.addHandle(handle)
		go s.serve(handle, stop)
		if nextErr != nil {
			s.setError(nextErr.Error())
			return
		}
		handle = next
		s.setListenHandle(handle)
	}
}

func sshReadExact(handle windows.Handle, size int) ([]byte, error) {
	buf := make([]byte, size)
	offset := 0
	for offset < size {
		var n uint32
		err := windows.ReadFile(handle, buf[offset:], &n, nil)
		if n > 0 {
			offset += int(n)
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, io.EOF
		}
	}
	return buf, nil
}

func sshWriteAll(handle windows.Handle, data []byte) error {
	for len(data) > 0 {
		var n uint32
		if err := windows.WriteFile(handle, data, &n, nil); err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

func (s *sshAgentServer) serve(handle windows.Handle, stop <-chan struct{}) {
	defer func() {
		if s.takeHandle(handle) {
			windows.DisconnectNamedPipe(handle)
			windows.CloseHandle(handle)
		}
	}()
	for {
		select {
		case <-stop:
			return
		default:
		}
		head, err := sshReadExact(handle, 4)
		if err != nil {
			return
		}
		length := int(binary.BigEndian.Uint32(head))
		if length <= 0 || length > sshMessageMax {
			return
		}
		body, err := sshReadExact(handle, length)
		if err != nil {
			return
		}
		reply := sshAgentHandleMessage(body)
		frame := append(sshU32(len(reply)), reply...)
		if err := sshWriteAll(handle, frame); err != nil {
			return
		}
	}
}

func (s *sshAgentServer) start() (bool, string) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return true, "内置 SSH 代理已在运行"
	}
	s.running = true
	s.stop = make(chan struct{})
	s.done = make(chan struct{})
	s.handles = map[windows.Handle]struct{}{}
	s.listenHandle = 0
	s.errorText = ""
	s.securityDesc = ""
	stopCh, doneCh := s.stop, s.done
	s.mu.Unlock()
	ready := make(chan string, 1)
	go s.listen(stopCh, doneCh, ready)
	select {
	case msg := <-ready:
		if msg != "" {
			<-doneCh
			return false, msg
		}
		return true, "内置 SSH 代理已启动（" + sshPipeName + "）"
	case <-time.After(3 * time.Second):
		s.mu.Lock()
		msg := s.errorText
		s.mu.Unlock()
		if msg != "" {
			return false, msg
		}
		return true, "内置 SSH 代理已启动（" + sshPipeName + "）"
	}
}

func (s *sshAgentServer) wakeListener() {
	ptr, err := windows.UTF16PtrFromString(sshPipeName)
	if err != nil {
		return
	}
	for i := 0; i < 4; i++ {
		handle, err := windows.CreateFile(ptr, genericReadWrite, 0, nil, windows.OPEN_EXISTING, 0, 0)
		if err == nil {
			windows.CloseHandle(handle)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (s *sshAgentServer) stopNow() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
	doneCh := s.done
	s.mu.Unlock()
	s.wakeListener()
	s.mu.Lock()
	handles := make([]windows.Handle, 0, len(s.handles))
	for handle := range s.handles {
		handles = append(handles, handle)
		delete(s.handles, handle)
	}
	s.mu.Unlock()
	for _, handle := range handles {
		windows.DisconnectNamedPipe(handle)
		windows.CloseHandle(handle)
	}
	select {
	case <-doneCh:
	case <-time.After(2 * time.Second):
		s.mu.Lock()
		listener := s.listenHandle
		s.listenHandle = 0
		s.mu.Unlock()
		if listener != 0 {
			windows.CloseHandle(listener)
		}
		select {
		case <-doneCh:
		case <-time.After(time.Second):
		}
	}
}

func sshStartAgent() (bool, string) { return sshAgent.start() }
func sshStopAgent()                 { sshAgent.stopNow() }
func sshAgentRunning() bool         { return sshAgent.runningNow() }
func sshAgentStatus() (string, string) {
	return sshAgent.status()
}

// 设置与客户端接入 ==========================================================
func sshSettingMap() map[string]json.RawMessage {
	path, err := sshSettingsPath()
	if err != nil {
		return map[string]json.RawMessage{}
	}
	settings, err := sshReadSettings(path)
	if err != nil {
		return map[string]json.RawMessage{}
	}
	return settings
}

func sshBoolFromSettings(settings map[string]json.RawMessage, key string) bool {
	raw, ok := settings[key]
	if !ok || len(raw) == 0 {
		return false
	}
	var value bool
	if json.Unmarshal(raw, &value) == nil {
		return value
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text != "" && text != "0" && !strings.EqualFold(text, "false")
	}
	return false
}

func sshStringFromSettings(settings map[string]json.RawMessage, key string) string {
	var value string
	if raw, ok := settings[key]; ok {
		_ = json.Unmarshal(raw, &value)
	}
	return value
}

func sshBuiltinEnabled() bool  { return sshBoolFromSettings(sshSettingMap(), settingSSHBuiltin) }
func sshRegisterEnabled() bool { return sshBoolFromSettings(sshSettingMap(), settingSSHReg) }

func sshSaveSettings(patch map[string]any) error {
	path, err := sshSettingsPath()
	if err != nil {
		return err
	}
	settings, err := sshReadSettings(path)
	if err != nil {
		settings = map[string]json.RawMessage{}
	}
	for key, value := range patch {
		if value == nil {
			delete(settings, key)
			continue
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		settings[key] = raw
	}
	return saveSettings(path, settings)
}

func sshSetBoolSetting(key string, on bool) bool {
	return sshSaveSettings(map[string]any{key: on}) == nil
}

func sshRememberedList() []sshRemembered {
	path, err := sshSettingsPath()
	if err != nil {
		return nil
	}
	settings, err := sshReadSettings(path)
	if err != nil {
		return nil
	}
	return sshReadRemembered(settings)
}

func sshSaveRememberedList(items []sshRemembered) error {
	path, err := sshSettingsPath()
	if err != nil {
		return err
	}
	settings, err := sshReadSettings(path)
	if err != nil {
		settings = map[string]json.RawMessage{}
	}
	sshWriteRemembered(settings, items)
	return saveSettings(path, settings)
}

func sshDERFromBytes(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, errors.New("证书内容为空")
	}
	if bytes.Contains(raw, []byte("-----BEGIN CERTIFICATE-----")) {
		block, _ := pem.Decode(raw)
		if block == nil || block.Type != "CERTIFICATE" {
			return nil, errors.New("证书内容无法识别")
		}
		return block.Bytes, nil
	}
	return append([]byte(nil), raw...), nil
}

func sshThumbprintDER(der []byte) string {
	sum := sha1.Sum(der)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

func sshAddRememberedDER(der []byte, name string) error {
	thumb := sshThumbprintDER(der)
	pemText := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	items := sshRememberedList()
	kept := make([]sshRemembered, 0, len(items)+1)
	for _, item := range items {
		if !strings.EqualFold(item.Thumb, thumb) {
			kept = append(kept, item)
		}
	}
	kept = append(kept, sshRemembered{Thumb: thumb, Name: name, Pem: pemText})
	return sshSaveRememberedList(kept)
}

func sshRemoveRemembered(thumbs []string) error {
	drop := map[string]bool{}
	for _, thumb := range thumbs {
		drop[strings.ToUpper(thumb)] = true
	}
	items := sshRememberedList()
	kept := make([]sshRemembered, 0, len(items))
	for _, item := range items {
		if !drop[strings.ToUpper(item.Thumb)] {
			kept = append(kept, item)
		}
	}
	return sshSaveRememberedList(kept)
}

func sshRegisterDER(raw []byte, name string) (bool, string) {
	der, err := sshDERFromBytes(raw)
	if err != nil {
		return false, "证书公钥解析失败：" + err.Error()
	}
	alg, blob, err := sshPublicKey(der)
	if err != nil {
		return false, "证书公钥解析失败：" + err.Error()
	}
	thumb := sshThumbprintDER(der)
	b64 := base64.StdEncoding.EncodeToString(blob)
	line := sshPublicKeyLine(alg, blob, name, thumb)
	lines := readAuthorizedKeys()
	kept := make([]string, 0, len(lines)+1)
	for _, item := range lines {
		if strings.Contains(item, sshMarker) && strings.Contains(item, b64) {
			continue
		}
		kept = append(kept, item)
	}
	kept = append(kept, line)
	path := authorizedKeysPath()
	if err := writeAuthorizedKeys(kept); err != nil {
		return false, fmt.Sprintf("写入 %s 失败：%s", path, err)
	}
	_ = sshAddRememberedDER(der, name)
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
	return true, fmt.Sprintf("%s\n%s %s%s", path, alg, thumb[:min(len(thumb), 16)], note)
}

func sshUnregisterDER(raw []byte) (bool, string) {
	der, err := sshDERFromBytes(raw)
	if err != nil {
		return false, "证书公钥解析失败：" + err.Error()
	}
	_, blob, err := sshPublicKey(der)
	if err != nil {
		return false, "证书公钥解析失败：" + err.Error()
	}
	b64 := base64.StdEncoding.EncodeToString(blob)
	lines := readAuthorizedKeys()
	kept := make([]string, 0, len(lines))
	for _, item := range lines {
		if strings.Contains(item, sshMarker) && strings.Contains(item, b64) {
			continue
		}
		kept = append(kept, item)
	}
	path := authorizedKeysPath()
	if len(kept) == len(lines) {
		return true, "authorized_keys 里没有这张证书的公钥"
	}
	if err := writeAuthorizedKeys(kept); err != nil {
		return false, fmt.Sprintf("写入 %s 失败：%s", path, err)
	}
	return true, "已从 " + path + " 移除该证书的公钥"
}

func sshUnregisterAll() (bool, string) {
	lines := readAuthorizedKeys()
	kept := make([]string, 0, len(lines))
	for _, item := range lines {
		if strings.Contains(item, sshMarker) {
			continue
		}
		kept = append(kept, item)
	}
	path := authorizedKeysPath()
	if len(kept) == len(lines) {
		return true, "authorized_keys 里没有本程序登记的公钥"
	}
	if err := writeAuthorizedKeys(kept); err != nil {
		return false, fmt.Sprintf("写入 %s 失败：%s", path, err)
	}
	return true, "已从 " + path + " 移除本程序登记的公钥"
}

func sshFindCertDER(c *Client, thumb string) []byte {
	thumb = strings.ToUpper(thumb)
	if stored, err := sshStoreCertificates(); err == nil {
		for _, row := range stored {
			if strings.EqualFold(row.Thumb, thumb) {
				return row.DER
			}
		}
	}
	if c != nil {
		for _, it := range c.items {
			if it.Kind != "cert" || it.Fields["full_pem"] == "" {
				continue
			}
			der, err := sshDERFromBytes([]byte(it.Fields["full_pem"]))
			if err != nil {
				continue
			}
			if sshThumbprintDER(der) == thumb {
				return der
			}
		}
	}
	return nil
}

func sshAutoRegister(c *Client) (bool, string) {
	items := sshRememberedList()
	if len(items) == 0 {
		return false, "还没有登记过证书"
	}
	var done, failed []string
	for _, item := range items {
		thumb := strings.ToUpper(item.Thumb)
		label := item.Name
		if label == "" {
			label = thumb[:min(len(thumb), 12)]
		}
		var raw []byte
		if item.Pem != "" {
			raw = []byte(item.Pem)
		} else {
			der := sshFindCertDER(c, thumb)
			if der == nil {
				failed = append(failed, label+"（找不到证书）")
				continue
			}
			raw = der
		}
		ok, text := sshRegisterDER(raw, item.Name)
		if ok {
			done = append(done, label)
		} else {
			failed = append(failed, label+"："+text)
		}
	}
	if len(failed) == 0 {
		return true, fmt.Sprintf("%s：%s", authorizedKeysPath(), strings.Join(done, "、"))
	}
	doneText := strings.Join(done, "、")
	if doneText == "" {
		doneText = "无"
	}
	summary := fmt.Sprintf("已登记 %d 张：%s", len(done), doneText)
	summary += fmt.Sprintf("\n失败 %d 张：%s", len(failed), strings.Join(failed, "；"))
	return len(done) > 0, summary
}

func sshSystemSSH() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	path := filepath.Join(root, "System32", "OpenSSH", "ssh.exe")
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return path
	}
	return ""
}

func sshNormCase(p string) string {
	return strings.ToLower(strings.ReplaceAll(p, "/", "\\"))
}

func sshRunContext(ctx context.Context, env []string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if env != nil {
		cmd.Env = env
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func sshGit(args ...string) (int, string) {
	git, err := exec.LookPath("git")
	if err != nil || git == "" {
		return 127, "找不到 git"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := sshRunContext(ctx, nil, git, args...)
	text := strings.TrimSpace(out)
	if ctx.Err() != nil {
		return 1, ctx.Err().Error()
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), text
		}
		return 1, err.Error()
	}
	return 0, text
}

func sshGitSSHNow() (string, string) {
	if code, out := sshGit("config", "--global", "--get", "core.sshCommand"); code == 0 && out != "" {
		return strings.Trim(out, `"`), "core.sshCommand"
	}
	for _, name := range []string{"GIT_SSH_COMMAND", "GIT_SSH"} {
		if value := os.Getenv(name); value != "" {
			return strings.Trim(value, `"`), name
		}
	}
	if path, err := exec.LookPath("ssh"); err == nil {
		return path, "PATH"
	}
	return "", "PATH"
}

func sshGitLinked() bool {
	sys := sshSystemSSH()
	if sys == "" {
		return false
	}
	current, _ := sshGitSSHNow()
	return sshNormCase(current) == sshNormCase(sys)
}

func sshGitOurs() bool {
	sys := sshSystemSSH()
	if sys == "" {
		return false
	}
	settings := sshSettingMap()
	ours := sshStringFromSettings(settings, settingSSHGitSSH)
	return sshNormCase(ours) == sshNormCase(sys)
}

func sshSetGitLinked(enable bool) (bool, string) {
	sys := sshSystemSSH()
	if enable {
		if sys == "" {
			return false, "找不到系统自带的 OpenSSH：" + sys
		}
		code, out := sshGit("config", "--global", "--get", "core.sshCommand")
		prev := ""
		if code == 0 {
			prev = strings.TrimSpace(out)
		}
		if prev != "" && sshNormCase(strings.Trim(prev, `"`)) != sshNormCase(sys) {
			_ = sshSaveSettings(map[string]any{settingSSHGitPrev: prev})
		}
		quoted := `"` + strings.ReplaceAll(sys, `\`, "/") + `"`
		code, out = sshGit("config", "--global", "core.sshCommand", quoted)
		if code != 0 {
			if out != "" {
				return false, out
			}
			return false, "git config 执行失败"
		}
		_ = sshSaveSettings(map[string]any{settingSSHGitSSH: sys})
		return true, "Git 已切换到系统 OpenSSH（" + sys + "）"
	}
	prev := sshStringFromSettings(sshSettingMap(), settingSSHGitPrev)
	if prev != "" {
		sshGit("config", "--global", "core.sshCommand", prev)
	} else {
		sshGit("config", "--global", "--unset", "core.sshCommand")
	}
	_ = sshSaveSettings(map[string]any{settingSSHGitSSH: "", settingSSHGitPrev: ""})
	return true, "已还原 Git 原来的 ssh 设置"
}

func sshClientEnv(pipe string) []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, "SSH_AUTH_SOCK") {
			continue
		}
		env = append(env, entry)
	}
	if pipe != "" {
		env = append(env, "SSH_AUTH_SOCK="+pipe)
	}
	return env
}

func sshAddList(sshPath, pipe string) (bool, string) {
	folder := ""
	if sshPath != "" {
		folder = filepath.Dir(sshPath)
	}
	candidate := ""
	if folder != "" {
		candidate = filepath.Join(folder, "ssh-add.exe")
	}
	if candidate == "" || !sshIsFile(candidate) {
		if sys := sshSystemSSH(); sys != "" {
			candidate = filepath.Join(filepath.Dir(sys), "ssh-add.exe")
		} else {
			candidate = ""
		}
	}
	if candidate == "" || !sshIsFile(candidate) {
		return false, "找不到 ssh-add.exe"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := sshRunContext(ctx, sshClientEnv(pipe), candidate, "-l")
	text := ""
	if ctx.Err() != nil {
		text = "执行失败：" + ctx.Err().Error()
	} else if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			text = strings.TrimSpace(out)
		} else {
			text = "执行失败：" + err.Error()
		}
	} else {
		text = strings.TrimSpace(out)
	}
	lower := strings.ToLower(text)
	broken := strings.Contains(lower, "connect") || strings.Contains(lower, "failed") ||
		strings.Contains(text, "拒绝") || strings.Contains(text, "失败") || strings.Contains(text, "无法")
	return !broken, text
}

func sshIsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func sshOpenFile(path string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, 1)
}

// settings.ssh / public / sshOn / sshOff / start ============================
func sshFormatLabel(template string, args ...any) string {
	if template == "" || len(args) == 0 {
		return template
	}
	var b strings.Builder
	ai := 0
	for i := 0; i < len(template); i++ {
		if template[i] == '%' && i+1 < len(template) {
			next := template[i+1]
			if next == '%' {
				b.WriteByte('%')
				i++
				continue
			}
			if (next == 's' || next == 'd' || next == 'v') && ai < len(args) {
				b.WriteString(fmt.Sprint(args[ai]))
				ai++
				i++
				continue
			}
		}
		b.WriteByte(template[i])
	}
	return b.String()
}

func sshLabel(labels Values, key string, args ...any) string {
	template := labels[key]
	if template == "" {
		template = key
	}
	return sshFormatLabel(template, args...)
}

func sshPyBool(v bool) string {
	if v {
		return "True"
	}
	return "False"
}

func (c *Client) sshSettings(p Values) Result {
	action, value := p["action"], p["value"]
	on := value == "1"
	ok, text := true, ""
	switch action {
	case "builtin":
		ok = sshSetBoolSetting(settingSSHBuiltin, on)
		if ok && on {
			ok, text = sshStartAgent()
			if ok && sshRegisterEnabled() {
				c.sshAutoRegister()
			}
		} else if ok {
			if sshRegisterEnabled() {
				sshUnregisterAll()
			}
			sshStopAgent()
		}
	case "register":
		ok = sshSetBoolSetting(settingSSHReg, on)
		if ok {
			if on {
				ok, text = c.sshAutoRegister()
			} else {
				ok, text = sshUnregisterAll()
			}
		}
	case "git":
		if !on && !sshGitOurs() {
			text = sshLabel(c.labels, "msg_set_ssh_git_native")
		} else {
			ok, text = sshSetGitLinked(on)
		}
	case "start":
		ok, text = sshStartAgent()
	case "stop":
		sshStopAgent()
	case "open":
		path := authorizedKeysPath()
		if sshIsFile(path) {
			if err := sshOpenFile(path); err != nil {
				ok, text = false, err.Error()
			}
		} else {
			ok, text = false, sshLabel(c.labels, "msg_file_not_found")
		}
	case "check":
		current, _ := sshGitSSHNow()
		_, first := sshAddList(sshSystemSSH(), "")
		_, second := sshAddList(current, "")
		text = first + "\n" + second
	}
	items := sshRememberedList()
	names := make([]string, 0, len(items))
	for _, item := range items {
		thumb := strings.ToUpper(item.Thumb)
		name := item.Name
		if name == "" {
			name = thumb[:min(len(thumb), 12)]
		}
		names = append(names, name)
	}
	certText := strings.Join(names, ", ")
	keys := 0
	if sshAgentRunning() {
		keys = len(sshIdentities())
	}
	agentError, _ := sshAgentStatus()
	current, source := sshGitSSHNow()
	running := sshAgentRunning()
	stateKey := "msg_set_ssh_state_stopped"
	if running {
		stateKey = "msg_set_ssh_state_running"
	}
	certValue := certText
	if certValue == "" {
		certValue = sshLabel(c.labels, "msg_set_ssh_cert_none")
	}
	summary := strings.Join([]string{
		sshLabel(c.labels, stateKey),
		sshLabel(c.labels, "msg_set_ssh_cert", certValue),
		sshLabel(c.labels, "msg_set_ssh_keys", keys),
		sshLabel(c.labels, "msg_set_ssh_check_git", orDefault(current, "-"), source),
		authorizedKeysPath(),
		agentError,
	}, "\n")
	state := Values{
		"summary":         summary,
		"running":         sshPyBool(running),
		"builtin":         sshPyBool(sshBuiltinEnabled()),
		"register":        sshPyBool(sshRegisterEnabled()),
		"git":             sshPyBool(sshGitLinked()),
		"cert":            certText,
		"keys":            strconv.Itoa(keys),
		"ssh_git":         current,
		"ssh_source":      source,
		"authorized_keys": authorizedKeysPath(),
		"agent_error":     agentError,
	}
	r := Result{State: state, Message: text}
	if !ok {
		r.Error = c.labels["fail"]
		if r.Error == "" {
			r.Error = "fail"
		}
	}
	return r
}

func (c *Client) sshAutoRegister() (bool, string) { return sshAutoRegister(c) }

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func (c *Client) startup() Result {
	if !sshBuiltinEnabled() {
		return Result{}
	}
	ok, text := sshStartAgent()
	if !ok {
		return Result{Message: text}
	}
	if sshRegisterEnabled() {
		c.sshAutoRegister()
	}
	return Result{}
}

func (c *Client) sshSelection(method string, p Values) Result {
	findItem := func(id string) (Item, bool) {
		for _, it := range c.items {
			if it.ID == id && it.Kind == "cert" {
				return it, true
			}
		}
		return Item{}, false
	}
	primary, ok := findItem(p["id"])
	if !ok {
		return Result{Error: c.labels["msg_cert_out_ft_none"]}
	}
	if p["card"] != "" && primary.Card != p["card"] {
		return Result{Error: c.labels["msg_cert_out_ft_none"]}
	}
	if primary.Fields["full_pem"] == "" {
		return Result{Error: c.labels["msg_no_cert"]}
	}
	var keys []string
	if err := json.Unmarshal([]byte(p["selection"]), &keys); err != nil || keys == nil {
		return Result{Error: c.labels["msg_error_ut"]}
	}
	foundPrimary := false
	for _, key := range keys {
		if key == p["id"] {
			foundPrimary = true
			break
		}
	}
	if !foundPrimary {
		return Result{Error: c.labels["msg_error_ut"]}
	}
	certs := make([]Item, 0, len(keys))
	for _, key := range keys {
		it, ok := findItem(key)
		if !ok || (p["card"] != "" && it.Card != p["card"]) {
			return Result{Error: c.labels["msg_error_ut"]}
		}
		if it.Fields["full_pem"] == "" {
			return Result{Error: c.labels["msg_no_cert"]}
		}
		certs = append(certs, it)
	}
	if method == "public" {
		lines := make([]string, 0, len(certs))
		for _, it := range certs {
			der, err := sshDERFromBytes([]byte(it.Fields["full_pem"]))
			if err != nil {
				return Result{Error: err.Error()}
			}
			cert, err := x509.ParseCertificate(der)
			if err != nil {
				return Result{Error: err.Error()}
			}
			alg, blob, err := sshPublicKey(der)
			if err != nil {
				return Result{Error: err.Error()}
			}
			comment := sshMarker + "ssh"
			if cert.Subject.CommonName != "" {
				comment = sshMarker + cert.Subject.CommonName
			}
			comment = strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(comment))
			lines = append(lines, strings.TrimSpace(fmt.Sprintf("%s %s %s", alg, base64.StdEncoding.EncodeToString(blob), comment)))
		}
		return Result{Copy: strings.Join(lines, "\n")}
	}
	if method != "sshOn" && method != "sshOff" {
		return Result{Error: c.labels["msg_error_ut"]}
	}
	registered := readRegisteredLines()
	var done, errs []string
	for _, it := range certs {
		der, err := sshDERFromBytes([]byte(it.Fields["full_pem"]))
		if err != nil {
			errs = append(errs, "证书公钥解析失败："+err.Error())
			continue
		}
		_, blob, err := sshPublicKey(der)
		if err != nil {
			errs = append(errs, "证书公钥解析失败："+err.Error())
			continue
		}
		thumb := sshThumbprintDER(der)
		if method == "sshOn" {
			b64 := base64.StdEncoding.EncodeToString(blob)
			if sshIsRegistered(b64, registered) {
				continue
			}
			name := ""
			if cert, err := x509.ParseCertificate(der); err == nil {
				name = cert.Subject.CommonName
			}
			ok, text := sshRegisterDER(der, name)
			if ok {
				done = append(done, thumb)
			} else {
				errs = append(errs, text)
			}
		} else {
			ok, text := sshUnregisterDER(der)
			if ok {
				done = append(done, thumb)
			} else {
				errs = append(errs, text)
			}
		}
	}
	if len(done) > 0 && method == "sshOff" {
		_ = sshRemoveRemembered(done)
		if len(sshRememberedList()) == 0 {
			sshSetBoolSetting(settingSSHReg, false)
		}
	} else if len(done) > 0 {
		sshSetBoolSetting(settingSSHReg, true)
		if sshBuiltinEnabled() && !sshAgentRunning() {
			if ok, text := sshStartAgent(); !ok {
				errs = append(errs, text)
			}
		}
	}
	key := "msg_ssh_reg_done"
	if method == "sshOff" {
		key = "msg_ssh_unreg_done"
	}
	message := sshLabel(c.labels, key, len(done))
	errText := strings.Join(errs, "\n")
	return Result{Error: errText, Message: message}
}

// 退出清理 ==================================================================
func sshCleanupOnClose() {
	if sshRegisterEnabled() {
		sshUnregisterAll()
	}
	if sshAgentRunning() {
		sshStopAgent()
	}
}
