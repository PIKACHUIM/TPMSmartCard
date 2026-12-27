package winmanifest

import (
	"strings"
	"testing"
)

func TestRenderRequiresAdministrator(t *testing.T) {
	data := string(Render("2.0.0.0"))
	if !strings.Contains(data, `level="requireAdministrator"`) {
		t.Fatalf("清单应请求管理员权限：\n%s", data)
	}
	if strings.Contains(data, `level="asInvoker"`) {
		t.Fatalf("清单不应再使用 asInvoker：\n%s", data)
	}
	if !strings.Contains(data, `version="2.0.0.0"`) {
		t.Fatalf("清单缺少版本号：\n%s", data)
	}
	if !strings.Contains(data, `PerMonitorV2`) {
		t.Fatalf("清单缺少 DPI 设置：\n%s", data)
	}
}
