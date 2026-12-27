//go:build windows

package main

import (
	"encoding/json"
	"testing"
)

func TestCTAPErrorForBackendUsesPlatformPINOnly(t *testing.T) {
	cases := []json.RawMessage{
		json.RawMessage(`{"platform_pin":true}`),
		json.RawMessage(`{"platform_pin":false,"cards":[{"card_uuid":"SER-NEW","card_name":"Card"}]}`),
		json.RawMessage(`{}`),
	}
	for _, data := range cases {
		reply := ctapErrorForBackend(ipcResponse{RV: uint32(ctapPINRequired), Data: data})
		if len(reply) != 1 || reply[0] != ctapPINRequired {
			t.Fatalf("需要 PIN 时只能返回 0x36（不弹自定义 PIN 框），实际 %x", reply)
		}
	}
	if reply := ctapErrorForBackend(ipcResponse{RV: 0x31}); len(reply) != 1 || reply[0] != 0x31 {
		t.Fatalf("后端状态码应原样透传: %x", reply)
	}
	if reply := ctapErrorForBackend(ipcResponse{RV: 0x33}); len(reply) != 1 || reply[0] != 0x33 {
		t.Fatalf("PIN_AUTH_INVALID 应立即透传 0x33: %x", reply)
	}
	if reply := ctapErrorForBackend(ipcResponse{RV: 0}); reply != nil {
		t.Fatalf("成功响应不应生成错误帧: %x", reply)
	}
}
