package appservice

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// ServiceName 是开机自启服务的注册名；install.iss 中必须与此保持一致。
	ServiceName = "TPMSmartCardAutoStart"
	// ServiceDisplayName 是服务管理器里显示的名称。
	ServiceDisplayName = "TPM VSC管理 开机自启"
	// ServiceDescription 是服务说明（写入注册表展示信息）。
	ServiceDescription = "在用户登录会话中以管理员身份启动 TPM VSC 管理程序，避免登录时弹出 UAC。"
	// ServiceArg 是服务模式命令行参数。
	ServiceArg = "--service"
	// GUIMinimizedArg 是服务拉起托盘界面时传入的参数。
	GUIMinimizedArg = "--minimized"
)

// ServiceBinaryPath 生成 SCM 使用带引号的可执行路径与 --service 参数。
func ServiceBinaryPath(exePath string) string {
	return `"` + filepath.Clean(exePath) + `" ` + ServiceArg
}

func serviceNamePtr() *uint16 {
	p, _ := windows.UTF16PtrFromString(ServiceName)
	return p
}

func displayNamePtr() *uint16 {
	p, _ := windows.UTF16PtrFromString(ServiceDisplayName)
	return p
}

func describeServiceError(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return "需要管理员权限（拒绝访问）"
	case errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE):
		return "服务正在被系统删除，请稍后重试"
	default:
		return err.Error()
	}
}

func serviceError(op string, err error) error {
	return fmt.Errorf("%s：%s", op, describeServiceError(err))
}

// Ensure 创建或更新开机自启服务（LocalSystem、自动启动、binPath 带 --service），
// 并立即启动它。程序以管理员权限运行时调用。
func Ensure(exePath string) error {
	exePath = strings.TrimSpace(exePath)
	if exePath == "" {
		return errors.New("程序路径为空")
	}
	abs, err := filepath.Abs(exePath)
	if err == nil {
		exePath = abs
	}
	mgr, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_CREATE_SERVICE)
	if err != nil {
		return serviceError("打开服务管理器失败", err)
	}
	defer windows.CloseServiceHandle(mgr)

	namePtr := serviceNamePtr()
	binPtr, err := windows.UTF16PtrFromString(ServiceBinaryPath(exePath))
	if err != nil {
		return err
	}
	var svc windows.Handle
	deadline := time.Now().Add(2 * time.Second)
	for {
		svc, err = windows.OpenService(mgr, namePtr, windows.SERVICE_ALL_ACCESS)
		if err == nil {
			break
		}
		if errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) && time.Now().Before(deadline) {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		if !errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return serviceError("打开开机自启服务失败", err)
		}
		svc, err = windows.CreateService(mgr, namePtr, displayNamePtr(),
			windows.SERVICE_ALL_ACCESS, windows.SERVICE_WIN32_OWN_PROCESS,
			windows.SERVICE_AUTO_START, windows.SERVICE_ERROR_NORMAL,
			binPtr, nil, nil, nil, nil, nil)
		if err == nil {
			break
		}
		if (errors.Is(err, windows.ERROR_SERVICE_EXISTS) || errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE)) &&
			time.Now().Before(deadline) {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		return serviceError("创建开机自启服务失败", err)
	}
	defer windows.CloseServiceHandle(svc)

	if err := stopHandle(svc); err != nil {
		return serviceError("停止开机自启服务失败", err)
	}
	if err := windows.ChangeServiceConfig(svc, windows.SERVICE_WIN32_OWN_PROCESS,
		windows.SERVICE_AUTO_START, windows.SERVICE_ERROR_NORMAL,
		binPtr, nil, nil, nil, nil, nil, displayNamePtr()); err != nil {
		return serviceError("更新开机自启服务配置失败", err)
	}
	setDescription(svc)
	if err := windows.StartService(svc, 0, nil); err != nil &&
		!errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return serviceError("启动开机自启服务失败", err)
	}
	return nil
}

func setDescription(svc windows.Handle) {
	desc, err := windows.UTF16PtrFromString(ServiceDescription)
	if err != nil {
		return
	}
	info := windows.SERVICE_DESCRIPTION{Description: desc}
	_ = windows.ChangeServiceConfig2(svc, windows.SERVICE_CONFIG_DESCRIPTION, (*byte)(unsafe.Pointer(&info)))
}

// Remove 停止并删除开机自启服务；服务不存在时视为成功。
func Remove() error {
	mgr, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return serviceError("打开服务管理器失败", err)
	}
	defer windows.CloseServiceHandle(mgr)

	svc, err := windows.OpenService(mgr, serviceNamePtr(), windows.SERVICE_ALL_ACCESS)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}
		return serviceError("打开开机自启服务失败", err)
	}
	defer windows.CloseServiceHandle(svc)

	if err := stopHandle(svc); err != nil {
		return serviceError("停止开机自启服务失败", err)
	}
	if err := windows.DeleteService(svc); err != nil &&
		!errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return serviceError("删除开机自启服务失败", err)
	}
	return nil
}

func stopHandle(svc windows.Handle) error {
	var status windows.SERVICE_STATUS
	deadline := time.Now().Add(5 * time.Second)
	for {
		if err := windows.QueryServiceStatus(svc, &status); err != nil {
			return err
		}
		if status.CurrentState == windows.SERVICE_STOPPED {
			return nil
		}
		if status.CurrentState != windows.SERVICE_STOP_PENDING {
			_ = windows.ControlService(svc, windows.SERVICE_CONTROL_STOP, &status)
		}
		if time.Now().After(deadline) {
			return errors.New("等待服务停止超时")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Enabled 返回服务是否存在且启动类型为自动启动。
func Enabled() bool {
	startType, ok := serviceConfig()
	return ok && startType == windows.SERVICE_AUTO_START
}

// Running 返回服务当前是否处于运行（或启动中）状态。
func Running() bool {
	mgr, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(mgr)
	svc, err := windows.OpenService(mgr, serviceNamePtr(), windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(svc)
	var status windows.SERVICE_STATUS
	if windows.QueryServiceStatus(svc, &status) != nil {
		return false
	}
	return status.CurrentState == windows.SERVICE_RUNNING || status.CurrentState == windows.SERVICE_START_PENDING
}

func serviceConfig() (uint32, bool) {
	mgr, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return 0, false
	}
	defer windows.CloseServiceHandle(mgr)
	svc, err := windows.OpenService(mgr, serviceNamePtr(), windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return 0, false
	}
	defer windows.CloseServiceHandle(svc)
	size := uint32(4096)
	for range 3 {
		buf := make([]byte, size)
		cfg := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buf[0]))
		var needed uint32
		err := windows.QueryServiceConfig(svc, cfg, size, &needed)
		if err == nil {
			return cfg.StartType, true
		}
		if !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) || needed <= size {
			return 0, false
		}
		size = needed
	}
	return 0, false
}
