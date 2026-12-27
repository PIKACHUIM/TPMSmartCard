package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	b "tpmsmartcard/desktop/internal/backend"
)

func TestCardListCompactCopyChips(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	pane := app.Find("id:card-list-pane").Bounds()
	for _, id := range []string{"card-copy-0001-card_uuid", "card-copy-0001-card_path", "card-copy-0001-sc_length"} {
		chip := app.Find("id:" + id).Bounds()
		if chip.Origin.X < pane.Origin.X-1 || chip.Origin.X+chip.Size.Width > pane.Origin.X+pane.Size.Width+1 || chip.Size.Width > pane.Size.Width {
			t.Fatalf("卡片信息标签超出列表范围: %v pane=%v", chip, pane)
		}
	}
	for _, label := range []string{"卡片编号", "实例路径", "密码规则", "最小长度 4 · 最大长度 15 · 已存长度 0", "本地", "已初始化"} {
		app.Find("text:" + label + " >> nth=0")
	}
	for _, raw := range []string{"min_len:4", "card_uuid", "card_path", "sc_length"} {
		if app.Exists("text:" + raw) {
			t.Fatalf("卡片列表仍显示原始文本: %s", raw)
		}
	}
	app.Press("id:card-copy-0001-card_uuid")
	if app.Clipboard != "9338fb1ce9ff0d43aa736d7ddaea2654" || a.message != a.t("copied") {
		t.Fatalf("复制卡片编号失败: %q / %q", app.Clipboard, a.message)
	}
	app.Press("id:card-copy-0001-card_path")
	if app.Clipboard != `ROOT\SMARTCARDREADER\0001` {
		t.Fatalf("复制实例路径失败: %q", app.Clipboard)
	}
	app.Press("id:card-copy-0001-sc_length")
	if app.Clipboard != "最小长度 4 · 最大长度 15 · 已存长度 0" {
		t.Fatalf("复制密码规则失败: %q", app.Clipboard)
	}
}

func TestCertificatePageTopActionsAndLabels(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:certs-0001", 3*time.Second)
	app.Press("id:certs-0001")
	app.WaitFor("id:item-0", 3*time.Second)
	if app.Exists("id:certificates") {
		t.Fatal("证书页不应保留选择证书下拉框")
	}
	app.Find("id:cards")
	csr := app.Find("id:b_csr").Bounds()
	imp := app.Find("id:msg_import").Bounds()
	item := app.Find("id:item-0").Bounds()
	filter := app.Find("id:cards").Bounds()
	if boundsOverlap(csr, imp) {
		t.Fatalf("右上角按钮重叠: %v %v", csr, imp)
	}
	for _, box := range []c.Bounds{csr, imp} {
		if box.Origin.Y+box.Size.Height > item.Origin.Y {
			t.Fatalf("操作按钮未位于列表上方: %v item=%v", box, item)
		}
		if box.Origin.X < filter.Origin.X+filter.Size.Width {
			t.Fatalf("操作按钮未靠右放置: %v filter=%v", box, filter)
		}
	}
	for _, label := range []string{"SHA256withRSA", "SHA-256", "数字签名", "密钥加密", "服务器认证", "客户端认证"} {
		app.Find("text:" + label + " >> nth=0")
	}
	if app.Exists("text:RSA 2048  [0x06], decrypt, sign") || app.Exists("text:[0x06], decrypt, sign") {
		t.Fatal("证书列表仍显示原始用途标志")
	}
	app.Press("id:cert-list-0-chip-sig")
	if app.Clipboard != "SHA256withRSA" || a.message != a.t("copied") {
		t.Fatalf("复制签名算法失败: %q / %q", app.Clipboard, a.message)
	}
	app.Press("id:cert-list-0-chip-digest")
	if app.Clipboard != "SHA-256" {
		t.Fatalf("复制摘要算法失败: %q", app.Clipboard)
	}
	app.Press("id:cert-list-0-chip-key")
	if app.Clipboard != "RSA 2048" {
		t.Fatalf("复制密钥信息失败: %q", app.Clipboard)
	}

	app.Press("id:item-0")
	app.WaitFor("id:right-cert_info", 3*time.Second)
	for _, key := range []string{"cert_sig_alg", "cert_digest_alg", "cert_pub_alg", "cert_pub_bits", "key_usages", "sub_usages"} {
		app.Find("id:copy-" + key)
	}
	app.Press("id:copy-cert_sig_alg")
	if app.Clipboard != "SHA256withRSA" {
		t.Fatalf("详情复制签名算法失败: %q", app.Clipboard)
	}
	app.Press("id:copy-cert_digest_alg")
	if app.Clipboard != "SHA-256" {
		t.Fatalf("详情复制摘要算法失败: %q", app.Clipboard)
	}
	app.Press("id:copy-cert_pub_bits")
	if app.Clipboard != "2048" {
		t.Fatalf("详情复制密钥长度失败: %q", app.Clipboard)
	}
	app.Press("id:copy-key_usages")
	if app.Clipboard != "数字签名 · 密钥加密" {
		t.Fatalf("详情复选用途失败: %q", app.Clipboard)
	}
	app.Press("id:detail-key-usage-0")
	if app.Clipboard != "数字签名" {
		t.Fatalf("用途标签复制失败: %q", app.Clipboard)
	}
	app.Press("id:detail-sub-usage-0")
	if app.Clipboard != "服务器认证" {
		t.Fatalf("扩展用途标签复制失败: %q", app.Clipboard)
	}
	app.Press("id:copy-all-cert")
	if !strings.Contains(app.Clipboard, "SHA256withRSA") || !strings.Contains(app.Clipboard, "数字签名") || !strings.Contains(app.Clipboard, "服务器认证") {
		t.Fatalf("复制全部证书信息缺少算法或用途: %q", app.Clipboard)
	}
}

func TestRawKeyUsageLabels(t *testing.T) {
	a := fixture(t, "light")
	labels := a.keyUsageLabels(b.Item{Kind: "cert", Fields: V{"key_usage_raw": "[0x06], decrypt, sign"}})
	if strings.Join(labels, "|") != "解密|签名" {
		t.Fatalf("OpenSC 用途解析异常: %v", labels)
	}
	unknown := a.keyUsageLabels(b.Item{Kind: "cert", Fields: V{"key_usage_raw": "[0x100], unknown"}})
	if len(unknown) != 1 || unknown[0] != a.t("key_usage_other") {
		t.Fatalf("未知用途位兜底异常: %v", unknown)
	}
	ext := a.extUsageLabels(b.Item{Kind: "cert", Fields: V{"sub_usages": "Server Authentication, 1.2.3.4, 99"}})
	if strings.Join(ext, "|") != "服务器认证|1.2.3.4|"+a.t("key_usage_other") {
		t.Fatalf("扩展用途解析异常: %v", ext)
	}

	raw := fixture(t, "light")
	call := raw.Call
	raw.Call = func(m string, p V) (b.Result, error) {
		r, err := call(m, p)
		if m == "scan" {
			r.Items = append(r.Items, b.Item{ID: "raw", Name: "Raw Usage", Kind: "cert", Card: "lab", Summary: "RSA 2048  [0x06], decrypt, sign", Expiry: "2028-06-01",
				Fields: V{"cert_stop": "2028-06-01", "cert_sign": "RSA 2048", "key_usage_raw": "[0x06], decrypt, sign"}})
		}
		return r, err
	}
	app := nsgotest.Start(t, raw.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:certs-0001", 3*time.Second)
	app.Press("id:certs-0001")
	app.WaitFor("id:item-2", 3*time.Second)
	if app.Exists("text:RSA 2048  [0x06], decrypt, sign") || app.Exists("text:[0x06], decrypt, sign") {
		t.Fatal("列表仍显示裸用途标志")
	}
	app.Find("text:解密 >> nth=0")
	app.Find("text:签名 >> nth=0")
	app.Press("id:item-2")
	app.WaitFor("id:right-cert_info", 3*time.Second)
	app.Find("id:cert-detail-chip-usage-0")
	app.Find("id:cert-detail-chip-usage-1")
}

func TestCardAndCertLayoutAcrossWidths(t *testing.T) {
	for _, width := range []int{650, 1130, 1300} {
		t.Run(fmt.Sprintf("%d", width), func(t *testing.T) {
			a := fixture(t, "light")
			app := nsgotest.Start(t, a.Render, nsgotest.Size(c.Points(width), 720))
			app.WaitFor("id:manage-0001", 3*time.Second)
			pane := app.Find("id:card-list-pane").Bounds()
			chips := []c.Bounds{}
			for _, id := range []string{"card-copy-0001-card_uuid", "card-copy-0001-card_path", "card-copy-0001-sc_length"} {
				box := app.Find("id:" + id).Bounds()
				if box.Origin.X < pane.Origin.X-1 || box.Origin.X+box.Size.Width > pane.Origin.X+pane.Size.Width+1 || box.Size.Width > pane.Size.Width {
					t.Fatalf("卡片标签超出列表: %v pane=%v", box, pane)
				}
				chips = append(chips, box)
			}
			for i := range chips {
				for j := i + 1; j < len(chips); j++ {
					if boundsOverlap(chips[i], chips[j]) {
						t.Fatalf("卡片标签重叠: %v %v", chips[i], chips[j])
					}
				}
			}
			app.Press("id:certs-0001")
			app.WaitFor("id:item-0", 3*time.Second)
			csr := app.Find("id:b_csr").Bounds()
			imp := app.Find("id:msg_import").Bounds()
			for _, box := range []c.Bounds{csr, imp} {
				if box.Origin.X < 0 || box.Origin.X+box.Size.Width > c.Points(width)+1 || box.Origin.Y < 0 || box.Origin.Y+box.Size.Height > 721 {
					t.Fatalf("证书页按钮超出窗口: %v", box)
				}
			}
			if boundsOverlap(csr, imp) {
				t.Fatalf("证书页按钮重叠: %v %v", csr, imp)
			}
		})
	}
}

func TestDesktopLocaleKeysConsistent(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "resources", "Config", "desktop.json"))
	if err != nil {
		t.Fatal(err)
	}
	var locales map[string]V
	if err = json.Unmarshal(data, &locales); err != nil {
		t.Fatal(err)
	}
	codes := []string{"zh-Hans", "zh-Hant", "en", "ja", "ko", "de", "fr", "es", "it", "pt", "ru"}
	base := locales["zh-Hans"]
	if len(base) == 0 {
		t.Fatal("缺少 zh-Hans 文案")
	}
	required := []string{"cert_sig_alg", "cert_digest_alg", "cert_pub_alg", "cert_pub_bits",
		"key_usage_digital_signature", "key_usage_key_encipherment", "key_usage_key_agreement", "key_usage_cert_sign",
		"key_usage_decrypt", "key_usage_sign", "key_usage_other",
		"ext_usage_server_auth", "ext_usage_client_auth", "ext_usage_code_signing"}
	for _, code := range codes {
		table, ok := locales[code]
		if !ok {
			t.Fatalf("缺少语言 %s", code)
		}
		if len(table) != len(base) {
			t.Fatalf("%s 文案数量不一致: %d != %d", code, len(table), len(base))
		}
		for key := range base {
			if strings.TrimSpace(table[key]) == "" {
				t.Fatalf("%s 缺少文案 %s", code, key)
			}
		}
		for _, key := range required {
			if strings.TrimSpace(table[key]) == "" {
				t.Fatalf("%s 缺少新增文案 %s", code, key)
			}
		}
	}
	if len(locales) != len(codes) {
		t.Fatalf("desktop.json 语言数量异常: %d", len(locales))
	}
}
