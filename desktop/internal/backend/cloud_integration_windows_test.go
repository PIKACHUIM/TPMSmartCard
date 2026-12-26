package backend

import (
	"encoding/base64"
	"strings"
	"testing"
)

func cloudIntegrationLabels() Values {
	return Values{
		"fail":               "fail",
		"done":               "done",
		"msg_error_ut":       "invalid",
		"msg_file_not_found": "file-not-found",
		"msg_file_not_exist": "file-not-exist",
		"msg_import_exists":  "exists",
		"msg_code_invalid":   "code-invalid",
		"msg_cloud_data":     "cloud-data",
		"msg_cloud_net":      "net:%s",
	}
}

func cloudIntegrationAssertNoCompat(t *testing.T, method string, r Result) {
	t.Helper()
	for _, bad := range []string{"msg_file_not_found", "DesktopBackend.exe", "file-not-found"} {
		if strings.Contains(r.Error, bad) || strings.Contains(r.Message, bad) {
			t.Fatalf("%s 命中兼容兜底文案 %q: error=%q message=%q", method, bad, r.Error, r.Message)
		}
	}
}

func TestCloudIntegrationCallExchange(t *testing.T) {
	migrationIsolateUserState(t)
	c := migrationNewClient(t, cloudIntegrationLabels())
	t.Cleanup(func() { cloudClearExchange(c) })

	r, err := c.Call("exchange", nil)
	if err != nil {
		t.Fatalf("Call(exchange) 返回 Go 错误: %v", err)
	}
	cloudIntegrationAssertNoCompat(t, "exchange", r)
	if r.Error != "" || r.Message != "" {
		t.Fatalf("Call(exchange) 应成功: error=%q message=%q", r.Error, r.Message)
	}
	raw, err := base64.StdEncoding.DecodeString(r.Copy)
	if err != nil || len(raw) != 32 {
		t.Fatalf("Call(exchange) Copy 应为 32 字节 base64 公钥: %q len=%d err=%v", r.Copy, len(raw), err)
	}
	if cloudGetExchange(c) == nil {
		t.Fatal("Call(exchange) 未保存交换私钥")
	}
}

func TestCloudIntegrationCallImportCloud(t *testing.T) {
	migrationIsolateUserState(t)
	c := migrationNewClient(t, cloudIntegrationLabels())
	t.Cleanup(func() { cloudClearExchange(c) })

	ex, err := c.Call("exchange", nil)
	if err != nil || ex.Error != "" {
		t.Fatalf("Call(exchange) 准备失败: result=%+v err=%v", ex, err)
	}

	// 不可达本地回环地址：非 https 在 Go 云端模块校验阶段即失败，不会发起真实网络请求。
	r, err := c.Call("import", Values{
		"type":   "exchange",
		"url":    "http://127.0.0.1:1",
		"public": ex.Copy,
	})
	if err != nil {
		t.Fatalf("Call(import exchange) 返回 Go 错误: %v", err)
	}
	cloudIntegrationAssertNoCompat(t, "import exchange", r)
	if r.Error != "cloud-data" || r.Message != "" {
		t.Fatalf("Call(import exchange) 应走 Go 云端校验错误，实际 %+v", r)
	}

	r, err = c.Call("import", Values{
		"type":     "code",
		"url":      "http://127.0.0.1:1",
		"password": "abcd-oil",
	})
	if err != nil {
		t.Fatalf("Call(import code) 返回 Go 错误: %v", err)
	}
	cloudIntegrationAssertNoCompat(t, "import code", r)
	if r.Error != "code-invalid" || r.Message != "" {
		t.Fatalf("Call(import code) 应走 Go 云端校验错误，实际 %+v", r)
	}
}

func TestCloudIntegrationCallImportFallback(t *testing.T) {
	migrationIsolateUserState(t)
	c := migrationNewClient(t, cloudIntegrationLabels())

	// 非云端类型不被 cloudCall 拦截：pfx 仍走 importPFX 的参数校验。
	r, err := c.Call("import", Values{"type": "pfx"})
	if err != nil {
		t.Fatalf("Call(import pfx) 返回 Go 错误: %v", err)
	}
	cloudIntegrationAssertNoCompat(t, "import pfx", r)
	if r.Error != "file-not-exist" {
		t.Fatalf("Call(import pfx) 旧行为变化: %+v", r)
	}

	// p7b 仍走 enroll 的路径校验。
	r, err = c.Call("import", Values{"type": "p7b"})
	if err != nil {
		t.Fatalf("Call(import p7b) 返回 Go 错误: %v", err)
	}
	cloudIntegrationAssertNoCompat(t, "import p7b", r)
	if r.Error != "invalid" {
		t.Fatalf("Call(import p7b) 旧行为变化: %+v", r)
	}

	// csr 不走 cloudCall，仍走 enroll。
	r, err = c.Call("csr", Values{"path": "relative.csr"})
	if err != nil {
		t.Fatalf("Call(csr) 返回 Go 错误: %v", err)
	}
	cloudIntegrationAssertNoCompat(t, "csr", r)
	if r.Error != "invalid" {
		t.Fatalf("Call(csr) 旧行为变化: %+v", r)
	}
}
