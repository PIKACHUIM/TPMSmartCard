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

const deleteCertLongMessage = "Pikachu Kernel Code Sign SHA256 V-01169\nCertUtil: -delkey 命令成功完成。\n\n注意：证书删除后，系统不会立即刷新证书状态\n您需要重启系统来刷新状态(密钥已经立即删除)"

func TestToastDeleteCertificateLongMessageCopyAndClose(t *testing.T) {
	a := fixture(t, "light")
	original := a.Call
	a.Call = func(m string, p V) (b.Result, error) {
		if m == "deleteItem" {
			return b.Result{Message: deleteCertLongMessage}, nil
		}
		return original(m, p)
	}
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:certs-0001", 3*time.Second)
	app.Press("id:certs-0001")
	app.WaitFor("id:item-0", 3*time.Second)
	app.Press("id:item-0")
	app.WaitFor("id:deleteItem", 3*time.Second)
	app.Press("id:deleteItem")
	app.WaitFor("id:confirmed", 3*time.Second)
	app.Press("id:confirmed")
	app.Press("id:remove")

	app.WaitFor("id:toast-1", 3*time.Second)
	body := app.Find("id:toast-1-body")
	if body.Text != deleteCertLongMessage {
		t.Fatalf("气泡正文不完整:\n%q", body.Text)
	}
	if len(a.toasts) != 1 || a.toasts[0].Kind != toastSuccess || a.toasts[0].Duration > 0 {
		t.Fatalf("长消息气泡应为成功且需手动关闭: %+v", a.toasts)
	}
	if len(a.toasts[0].CopyText()) < len(deleteCertLongMessage) {
		t.Fatalf("复制文本缺少正文: %q", a.toasts[0].CopyText())
	}

	box := app.Find("id:toast-1").Bounds()
	if box.Origin.X < 0 || box.Origin.Y < 0 || box.Origin.X+box.Size.Width > 1131 || box.Origin.Y+box.Size.Height > 721 {
		t.Fatalf("气泡超出窗口: %v", box)
	}

	app.Press("id:toast-1-copy")
	want := a.t("done") + "\n" + deleteCertLongMessage
	if app.Clipboard != want {
		t.Fatalf("复制内容异常:\n%q\n期望:\n%q", app.Clipboard, want)
	}
	if !a.toasts[0].Copied {
		t.Fatal("复制按钮未记录成功反馈")
	}
	// 长消息不自动关闭，等待后仍可复制和手动关闭。
	app.Advance(8 * time.Second)
	app.Find("id:toast-1")
	app.Press("id:toast-1-close")
	app.WaitForGone("id:toast-1", 3*time.Second)
	if len(a.toasts) != 0 {
		t.Fatalf("关闭后仍有气泡: %d", len(a.toasts))
	}
}

func TestToastShortAutoDismissAndHoverPause(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.Press("id:card-copy-0001-card_uuid")
	app.WaitFor("id:toast-1", 3*time.Second)
	if a.toasts[0].Duration != toastShortDuration {
		t.Fatalf("短消息时长异常: %v", a.toasts[0].Duration)
	}
	app.Advance(3 * time.Second)
	app.Find("id:toast-1")

	// 悬停暂停计时，移开后按剩余时间关闭。
	app.Hover("id:toast-1")
	if !a.toasts[0].Hover {
		t.Fatal("悬停未暂停气泡计时")
	}
	app.Advance(6 * time.Second)
	app.Find("id:toast-1")
	app.HoverOut()
	if a.toasts[0].Hover {
		t.Fatal("移出后未恢复气泡计时")
	}
	app.Advance(2500 * time.Millisecond)
	app.WaitForGone("id:toast-1", 3*time.Second)
}

func TestToastStackLimitNoOverlapDetailAndCopy(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	a.cx.Post(func() {
		a.notify(toastInfo, "标题一", "正文一", "")
		a.notify(toastInfo, "标题二", "正文二", "")
		a.notify(toastInfo, "标题三", "正文三", "细节行")
		a.notify(toastInfo, "标题四", "正文四", "")
	})
	app.WaitFor("id:toast-layer", 3*time.Second)
	if len(a.toasts) != toastLimit {
		t.Fatalf("气泡数量未限制: %d", len(a.toasts))
	}
	if a.toasts[0].Title != "标题二" || a.toasts[1].Title != "标题三" || a.toasts[2].Title != "标题四" {
		t.Fatalf("超出上限未替换最旧消息: %+v", a.toasts)
	}
	toolbar := app.Find("id:page-toolbar").Bounds()
	boxes := make([]c.Bounds, 0, len(a.toasts))
	for _, item := range a.toasts {
		id := fmt.Sprintf("id:toast-%d", item.ID)
		box := app.Find(id).Bounds()
		if box.Size.Width < 320 || box.Size.Width > 420 {
			t.Fatalf("气泡宽度不在合理范围: %v", box)
		}
		if box.Origin.X < 0 || box.Origin.Y < 0 || box.Origin.X+box.Size.Width > 1131 || box.Origin.Y+box.Size.Height > 721 {
			t.Fatalf("气泡超出窗口: %v", box)
		}
		if boundsOverlap(box, toolbar) {
			t.Fatalf("气泡遮挡工具栏: %v toolbar=%v", box, toolbar)
		}
		boxes = append(boxes, box)
	}
	for i := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			if boundsOverlap(boxes[i], boxes[j]) {
				t.Fatalf("气泡互相重叠: %v %v", boxes[i], boxes[j])
			}
		}
		if i > 0 && boxes[i].Origin.Y <= boxes[i-1].Origin.Y {
			t.Fatalf("气泡未纵向堆叠: %v", boxes)
		}
	}
	if boxes[0].Origin.X != boxes[1].Origin.X || boxes[1].Origin.X != boxes[2].Origin.X {
		t.Fatalf("气泡未右对齐: %v", boxes)
	}

	second := a.toasts[0]
	app.Press(fmt.Sprintf("id:toast-%d-copy", second.ID))
	if app.Clipboard != "标题二\n正文二" {
		t.Fatalf("复制气泡内容异常: %q", app.Clipboard)
	}
	detail := a.toasts[1]
	app.Press(fmt.Sprintf("id:toast-%d-detail", detail.ID))
	app.WaitFor(fmt.Sprintf("id:toast-%d-detail-text", detail.ID), 3*time.Second)
	app.Press(fmt.Sprintf("id:toast-%d-copy", detail.ID))
	if app.Clipboard != "标题三\n正文三\n细节行" {
		t.Fatalf("复制含详情气泡异常: %q", app.Clipboard)
	}
	app.Press(fmt.Sprintf("id:toast-%d-close", second.ID))
	app.WaitForGone(fmt.Sprintf("id:toast-%d", second.ID), 3*time.Second)
	if len(a.toasts) != 2 {
		t.Fatalf("关闭单条后数量异常: %d", len(a.toasts))
	}
}

func TestToastWarningStickyAndSSHResult(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.Press("id:b_add")
	app.WaitFor("id:name", 3*time.Second)
	app.Type("id:pin", "12345678")
	app.Type("id:confirm", "12345679")
	app.Press("id:msg_create")
	app.WaitFor("id:toast-1", 3*time.Second)
	if a.toasts[0].Kind != toastWarning || a.toasts[0].Duration > 0 {
		t.Fatalf("校验警告气泡异常: %+v", a.toasts[0])
	}
	app.Find("text:" + a.t("msg_pass_not_same_"))
	app.Advance(12 * time.Second)
	app.Find("id:toast-1")
	app.Press("id:toast-1-close")
	app.WaitForGone("id:toast-1", 3*time.Second)
	app.Press("id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)

	app.Press("id:nav-ssh")
	app.WaitFor("id:ssh-cert-0", 3*time.Second)
	app.Press("id:ssh-cert-0")
	app.WaitFor("text:SSH registration updated", 3*time.Second)
	found := false
	for _, item := range a.toasts {
		if item.Kind == toastSuccess && item.Body == "SSH registration updated" {
			found = true
		}
	}
	if !found {
		t.Fatalf("SSH 操作结果未进入气泡: %+v", a.toasts)
	}
}

func TestToastThemesWidthsAndPageSwitch(t *testing.T) {
	for _, tc := range []struct {
		name        string
		theme       string
		width       int
		height      int
		rail        string
		transparent bool
	}{
		{"light-wide", "light", 1600, 960, "folded", false},
		{"dark-expanded", "dark", 1130, 720, "expanded", false},
		{"transparent-narrow", "light", 650, 560, "folded", true},
		{"dark-narrow-expanded", "dark", 650, 560, "expanded", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := fixture(t, tc.theme)
			a.config.Prefs["sidebar"] = tc.rail
			if tc.transparent {
				a.config.Prefs["transparent"] = "on"
			}
			app := nsgotest.Start(t, a.Render, nsgotest.Size(c.Points(tc.width), c.Points(tc.height)))
			app.WaitFor("id:manage-0001", 3*time.Second)
			before := app.Find("id:page-toolbar").Bounds()
			a.cx.Post(func() {
				a.notify(toastSuccess, "操作完成", "这是一条用于检查窄窗口与主题换行的多行提示消息，内容需要自动换行并保持清晰可读。", "")
			})
			app.WaitFor("id:toast-1", 3*time.Second)
			box := app.Find("id:toast-1").Bounds()
			if box.Size.Width < 300 || box.Size.Width > 420 {
				t.Fatalf("气泡宽度异常: %v", box)
			}
			if box.Origin.X < 0 || box.Origin.Y < 0 || box.Origin.X+box.Size.Width > c.Points(tc.width)+1 || box.Origin.Y+box.Size.Height > c.Points(tc.height)+1 {
				t.Fatalf("气泡溢出窗口 %dx%d: %v", tc.width, tc.height, box)
			}
			after := app.Find("id:page-toolbar").Bounds()
			if before != after {
				t.Fatalf("气泡推挤了页面布局: %v -> %v", before, after)
			}
			if boundsOverlap(box, after) {
				t.Fatalf("气泡遮挡工具栏: %v %v", box, after)
			}
			app.Press("id:certs-0001")
			app.WaitFor("id:item-0", 3*time.Second)
			app.Find("id:toast-1")
		})
	}
}

func TestToastDuringStartupLoadingPage(t *testing.T) {
	a := fixture(t, "light")
	release := blockStart(a)
	defer release()
	app := nsgotest.Start(t, a.Render, nsgotest.Size(650, 560))
	app.Find("id:app-loading")
	if app.Exists("id:app-busy") {
		t.Fatal("载入页不应显示处理中浮标")
	}
	a.cx.Post(func() { a.notify(toastWarning, "警告", "加载中提示", "") })
	app.WaitFor("id:toast-1", 3*time.Second)
	app.Find("id:app-loading")
	box := app.Find("id:toast-1").Bounds()
	if box.Origin.X < 0 || box.Origin.Y < 0 || box.Origin.X+box.Size.Width > 651 || box.Origin.Y+box.Size.Height > 561 {
		t.Fatalf("载入页气泡超出窗口: %v", box)
	}
	release()
	app.WaitForGone("id:app-loading", 3*time.Second)
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.Find("id:toast-1")
}

func TestToastLocaleLabelsComplete(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "resources", "Config", "desktop.json"))
	if err != nil {
		t.Fatal(err)
	}
	var desktop map[string]V
	if err = json.Unmarshal(data, &desktop); err != nil {
		t.Fatal(err)
	}
	codes := []string{"zh-Hans", "zh-Hant", "en", "ja", "ko", "de", "fr", "es", "it", "pt", "ru"}
	if len(desktop) != len(codes) {
		t.Fatalf("desktop.json 语言数量异常: %d", len(desktop))
	}
	baseKeys := desktop["zh-Hans"]
	desktopRequired := []string{"copy", "copied", "details"}
	localeRequired := []string{"msg_set_close", "done", "fail", "warn", "msg_info"}
	for _, code := range codes {
		table, ok := desktop[code]
		if !ok {
			t.Fatalf("desktop.json 缺少语言 %s", code)
		}
		if len(table) != len(baseKeys) {
			t.Fatalf("desktop.json %s 文案数量不一致: %d != %d", code, len(table), len(baseKeys))
		}
		for key := range baseKeys {
			if strings.TrimSpace(table[key]) == "" {
				t.Fatalf("desktop.json %s 缺少文案 %s", code, key)
			}
		}
		raw, err := os.ReadFile(filepath.Join(root, "resources", "Config", "locales", code+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var locale V
		if err = json.Unmarshal(raw, &locale); err != nil {
			t.Fatal(err)
		}
		for _, key := range desktopRequired {
			if strings.TrimSpace(table[key]) == "" {
				t.Fatalf("desktop.json %s 缺少气泡文案 %s", code, key)
			}
		}
		for _, key := range localeRequired {
			if strings.TrimSpace(locale[key]) == "" {
				t.Fatalf("%s 缺少气泡文案 %s", code, key)
			}
		}
	}
}
