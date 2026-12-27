package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"
	b "tpmsmartcard/desktop/internal/backend"
)

func TestCardListAndDetailFriendlyInfo(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.Find("text:已初始化 >> nth=0")
	app.Find("text:本地 >> nth=0")
	if app.Exists("text:[0x12], local, initialized") || app.Exists("text:0x12") {
		t.Fatal("卡片列表仍显示原始状态码")
	}
	app.Find("text:最小长度 4 · 最大长度 15 · 已存长度 0")
	for _, label := range []string{"卡片编号", "实例路径", "密码规则", "证书 2"} {
		app.Find("text:" + label + " >> nth=0")
	}
	for _, raw := range []string{"card_uuid", "card_path", "sc_length", "min_len", "max_len", "stored_len", "card_certs"} {
		if app.Exists("text:" + raw) {
			t.Fatalf("卡片列表仍显示原始 key: %s", raw)
		}
	}
	app.Press("id:manage-0001")
	app.WaitFor("id:right-card_info", 3*time.Second)
	app.Find("id:right-card_info >> text:已初始化")
	app.Find("id:right-card_info >> text:本地")
	app.Find("id:right-card_info >> text:#0001 >> nth=0")
	for _, key := range []string{"name", "card_list", "card_uuid", "card_path", "sc_status", "sc_length"} {
		app.Find("id:copy-" + key)
	}
	app.Press("id:copy-card_uuid")
	if app.Clipboard != "9338fb1ce9ff0d43aa736d7ddaea2654" || a.message != a.t("copied") {
		t.Fatalf("复制卡片编号失败: %q / %q", app.Clipboard, a.message)
	}
	app.Press("id:copy-sc_status")
	if app.Clipboard != "本地 · 已初始化" {
		t.Fatalf("状态复制值异常: %q", app.Clipboard)
	}
	app.Press("id:copy-all-card")
	if !strings.Contains(app.Clipboard, "9338fb1ce9ff0d43aa736d7ddaea2654") || !strings.Contains(app.Clipboard, "已初始化") {
		t.Fatalf("复制全部卡片信息异常: %q", app.Clipboard)
	}
}

func TestCertificateDetailCopyAndExpiry(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:certs-0001", 3*time.Second)
	app.Press("id:certs-0001")
	app.WaitFor("id:item-0", 3*time.Second)
	app.Find("id:item-expiry-one")
	app.Find("text:还有 >> nth=0")
	app.Press("id:item-0")
	app.WaitFor("id:right-cert_info", 3*time.Second)
	app.Find("id:cert-detail-expiry")
	app.Find("id:right-cert_info >> text:还有")
	for _, key := range []string{"user_name", "last_name", "cert_open", "cert_stop", "cert_uuid", "cert_sign", "fingerprint_sha256", "public_key", "extensions", "full_pem"} {
		app.Find("id:copy-" + key)
	}
	app.Press("id:copy-user_name")
	if app.Clipboard != "Demo" || a.message != a.t("copied") {
		t.Fatalf("复制通用名称失败: %q / %q", app.Clipboard, a.message)
	}
	app.Press("id:copy-all-cert")
	if !strings.Contains(app.Clipboard, "Demo") || !strings.Contains(app.Clipboard, "Example CA") || !strings.Contains(app.Clipboard, "AA:BB:CC:DD:EE:FF") {
		t.Fatalf("复制全部证书信息异常: %q", app.Clipboard)
	}
	app.Find("id:expand-extensions")
	app.Press("id:expand-extensions")
	app.Find("id:copy-extensions")
}

func TestCertificateExpiryBadgeLevels(t *testing.T) {
	a := fixture(t, "light")
	now := time.Now().Truncate(time.Minute)
	cases := []struct {
		name  string
		stop  time.Time
		level int
		sub   string
	}{
		{"expired-days", now.AddDate(0, 0, -5), 0, "已过期 5 天"},
		{"expired-1-day", now.AddDate(0, 0, -1), 0, "已过期 1 天"},
		{"expired-0-days", now.Add(-12 * time.Hour), 0, "已过期"},
		{"expired-now", now, 0, "已过期"},
		{"soon", now.AddDate(0, 0, 10), 1, "10 天后过期"},
		{"boundary-30-days", now.AddDate(0, 0, 30), 1, "30 天后过期"},
		{"boundary-31-days", now.AddDate(0, 0, 31), 2, "还有 31 天"},
		{"valid", now.AddDate(0, 0, 60), 2, "还有 60 天"},
	}
	for _, tc := range cases {
		it := b.Item{ID: tc.name, Kind: "cert", Fields: V{"cert_stop": tc.stop.Format("2006-01-02 15:04")}}
		info, ok := a.certExpiry(it)
		if !ok || info.level != tc.level || info.label != tc.sub {
			t.Fatalf("%s: got %+v ok=%v want level=%d label=%q", tc.name, info, ok, tc.level, tc.sub)
		}
		if badge := a.expiryBadge(it, "badge-"+tc.name); badge == nil {
			t.Fatalf("%s: badge is nil", tc.name)
		}
	}
	noExpiry := b.Item{ID: "no-expiry", Kind: "cert"}
	if info, ok := a.certExpiry(noExpiry); ok || info.label != "" || info.level != 0 {
		t.Fatalf("no-expiry: got %+v ok=%v", info, ok)
	}
	if a.certExpiryText(noExpiry) != "" {
		t.Fatalf("no-expiry: text should be empty, got %q", a.certExpiryText(noExpiry))
	}
	if badge := a.expiryBadge(noExpiry, "badge-none"); badge != nil {
		t.Fatalf("no-expiry: badge should be nil")
	}
}
