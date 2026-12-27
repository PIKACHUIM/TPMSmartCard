//go:build windows

package main

import (
	"encoding/base64"
	"encoding/json"
)

// CTAP2 命令码
const (
	ctapMakeCredential byte = 0x01
	ctapGetAssertion   byte = 0x02
	ctapGetInfo        byte = 0x04
	ctapClientPin      byte = 0x06
	ctapCancel         byte = 0x11
)

// CTAP 状态码
const (
	ctapOK             byte = 0x00
	ctapInvalidCommand byte = 0x01
	ctapOther          byte = 0x7F
	ctapPINRequired    byte = 0x36
)

// PINStrings 保留命令行参数兼容（后端启动 fido-go 时仍会传这些文案）。
// 设备端已不再弹自定义 PIN 对话框，PIN 统一由 Windows 安全中心收集。
type PINStrings struct {
	Title  string
	Card   string
	PIN    string
	OK     string
	Cancel string
	Wrong  string
}

// CTAPProxy 实现 virtual-fido 的 CTAPHIDClient：把 CTAP2 CBOR 原样转发给
// 后端，并把后端的 CTAP 状态码原样返回（不再做 PKCS#11 错误码映射，
// 这样 NO_CREDENTIALS / CREDENTIAL_EXCLUDED 等错误语义不会丢失）。
type CTAPProxy struct {
	pipe    string
	strings PINStrings
}

func NewCTAPProxy(pipe string, strings PINStrings) *CTAPProxy {
	return &CTAPProxy{pipe: pipe, strings: strings}
}

// HandleMessage 处理一条 CTAP2 消息：data = [1 字节命令码][CBOR 参数]。
func (proxy *CTAPProxy) HandleMessage(data []byte) []byte {
	if len(data) == 0 {
		return []byte{ctapInvalidCommand}
	}
	cmd := data[0]
	body := data[1:]

	if cmd == ctapGetInfo {
		return proxy.getInfo()
	}
	if cmd == ctapCancel {
		// Cancel 没有响应体；后端只做清理
		if _, err := ipcCall(proxy.pipe, cmdCancel, []byte(`{}`)); err != nil {
			appLog.Printf("Cancel 转发失败: %v", err)
		}
		return []byte{}
	}

	var ipcCmd uint32
	switch cmd {
	case ctapMakeCredential:
		ipcCmd = cmdMakeCredential
	case ctapGetAssertion:
		ipcCmd = cmdGetAssertion
	case ctapClientPin:
		// clientPIN：PIN 由平台（Windows 安全对话框）收集，这里只做透传，
		// 弹窗逻辑绝不能介入，否则又会出现「两个框并存 + 触摸超时」
		ipcCmd = cmdClientPin
	default:
		appLog.Printf("不支持的 CTAP2 命令: 0x%02X", cmd)
		return []byte{ctapInvalidCommand}
	}

	reqJSON, _ := json.Marshal(map[string]string{
		"cbor_req": base64.StdEncoding.EncodeToString(body),
	})

	respJSON, err := ipcCall(proxy.pipe, ipcCmd, reqJSON)
	if err != nil {
		appLog.Printf("IPC 调用失败: %v", err)
		return []byte{ctapOther}
	}
	var wrapper ipcResponse
	if err := json.Unmarshal(respJSON, &wrapper); err != nil {
		appLog.Printf("解析后端响应失败: %v", err)
		return []byte{ctapOther}
	}

	// 需要 PIN 时一律把 0x36 交回平台：Windows 会用自己的"安全密钥 PIN"
	// 对话框收集 PIN 并通过 CTAP clientPIN（0x06）送进来。设备端绝不再弹
	// 自定义 PIN 窗口，避免两个 PIN 输入框并存、用户输错或触摸超时。
	if reply := ctapErrorForBackend(wrapper); reply != nil {
		if wrapper.RV == uint32(ctapPINRequired) {
			appLog.Printf("CTAP 命令 0x%02X 需要 PIN（交给平台安全对话框）", cmd)
		} else {
			appLog.Printf("CTAP 命令 0x%02X 返回错误 0x%02X", cmd, reply[0])
		}
		return reply
	}

	var resp struct {
		CBOR []byte `json:"cbor_resp"`
	}
	if len(wrapper.Data) > 0 {
		if err := json.Unmarshal(wrapper.Data, &resp); err != nil {
			appLog.Printf("解析 cbor_resp 失败: %v", err)
			return []byte{ctapOther}
		}
	}
	appLog.Printf("CTAP 命令 0x%02X 成功，响应 %d 字节", cmd, len(resp.CBOR))
	return append([]byte{ctapOK}, resp.CBOR...)
}

// ctapErrorForBackend 把后端返回的 RV 映射成 CTAP 响应帧。
// 无论后端给的是 platform_pin=true 还是旧的 platform_pin=false + cards，
// 需要 PIN 都只回 0x36：设备端不再弹任何自定义 PIN 对话框，统一由
// Windows 安全中心的"安全密钥 PIN"对话框处理。
func ctapErrorForBackend(wrapper ipcResponse) []byte {
	if wrapper.RV == uint32(ctapPINRequired) {
		return []byte{ctapPINRequired}
	}
	if wrapper.RV != 0 {
		return []byte{byte(wrapper.RV)}
	}
	return nil
}

// getInfo 走单独的命令码：后端返回 {"rv":0,"data":{"cbor_info":"..."}}。
func (proxy *CTAPProxy) getInfo() []byte {
	respJSON, err := ipcCall(proxy.pipe, cmdGetInfo, []byte(`{}`))
	if err != nil {
		appLog.Printf("GetInfo IPC 失败: %v", err)
		return []byte{ctapOther}
	}
	var wrapper struct {
		RV   uint32 `json:"rv"`
		Data struct {
			CBOR []byte `json:"cbor_info"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respJSON, &wrapper); err != nil {
		appLog.Printf("解析 GetInfo 响应失败: %v", err)
		return []byte{ctapOther}
	}
	if wrapper.RV != 0 {
		return []byte{byte(wrapper.RV)}
	}
	return append([]byte{ctapOK}, wrapper.Data.CBOR...)
}

// ipcResponse 是后端响应的通用包装。
type ipcResponse struct {
	RV   uint32          `json:"rv"`
	Data json.RawMessage `json:"data"`
}
