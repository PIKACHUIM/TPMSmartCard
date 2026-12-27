package ui

import (
	"maps"
	"sync"
	"testing"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	b "tpmsmartcard/desktop/internal/backend"
)

func fidoTestItem(id, card, rp, user string) b.Item {
	return b.Item{
		ID: "fido:" + id, Kind: "fido", Card: card, Name: rp, Summary: user,
		Fields: V{"msg_fido_cred_rp": rp, "msg_fido_cred_user": user, "msg_fido_cred_card": card, "msg_fido_cred_uuid": id, "msg_fido_cred_counter": "0"},
	}
}

func TestCardFidoCountBadgeDetailAndClearFlow(t *testing.T) {
	a := fixture(t, "light")
	original := a.Call
	var mu sync.Mutex
	cleared := false
	var lastClear V
	a.Call = func(m string, p V) (b.Result, error) {
		mu.Lock()
		defer mu.Unlock()
		if m == "clear" {
			lastClear = maps.Clone(p)
			cleared = true
			return b.Result{Message: "已清空 1 条 FIDO2 凭据"}, nil
		}
		if m == "services" && cleared {
			return b.Result{Items: []b.Item{}}, nil
		}
		r, err := original(m, p)
		if cleared && m == "scan" {
			kept := make([]b.Item, 0, len(r.Items))
			for _, it := range r.Items {
				if it.Kind != "fido" {
					kept = append(kept, it)
				}
			}
			r.Items = kept
		}
		if cleared && m == "settings.fido" {
			r.Items = nil
		}
		return r, err
	}
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)

	// 卡片列表同时显示证书和凭据数量（按卡统计）。
	app.WaitFor("text:凭据 1", 3*time.Second)
	app.Find("text:凭据 0")
	app.Find("text:证书 2")

	app.Press("id:manage-0001")
	app.WaitFor("id:right-card_info", 3*time.Second)
	if got := app.Find("id:card-fido-count").Text; got != "FIDO 凭据 1 条" {
		t.Fatalf("卡片详情凭据数量异常: %q", got)
	}
	app.Press("id:clearCard")
	app.WaitFor("id:form-panel", 3*time.Second)
	app.Find("text:清空该卡的全部 FIDO 凭据？")
	app.Find("text:将删除该卡上的 1 条 FIDO 凭据。")
	app.WaitFor("id:confirmed", 3*time.Second)
	app.Press("id:confirmed")
	app.Press("id:remove")
	app.WaitForGone("id:form-panel", 3*time.Second)
	app.WaitUntil(3*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return cleared && !a.busy && a.page == "manage"
	})
	mu.Lock()
	got := maps.Clone(lastClear)
	mu.Unlock()
	if got["scope"] != "card" || got["card"] != "lab" || got["card_name"] != "开发用智能卡" ||
		got["id"] != "" || got["uuid"] != "9338fb1ce9ff0d43aa736d7ddaea2654" || got["confirmed"] != "1" {
		t.Fatalf("清空卡片凭据参数异常: %v", got)
	}
	app.WaitFor("text:已清空 1 条 FIDO2 凭据", 3*time.Second)
	app.WaitUntil(3*time.Second, func() bool {
		return app.Exists("id:card-fido-count") && app.Find("id:card-fido-count").Text == "该卡暂无 FIDO 凭据"
	})
	// 0 条时按钮禁用并说明，不应能打开确认表单。
	if opacity := app.Find("id:clearCard").Style.Opacity; opacity > 0.95 {
		t.Fatalf("0 条凭据时清空按钮应禁用: opacity=%v", opacity)
	}
	app.Advance(100 * time.Millisecond)
	if app.Exists("id:form-panel") {
		t.Fatal("0 条凭据时不应出现清空确认表单")
	}

	// FIDO 凭据页列表随清空刷新，且不再提供清空按钮。
	app.Press("id:fido")
	app.WaitFor("text:"+a.t("msg_fido_none"), 3*time.Second)
	if app.Exists("id:clear") {
		t.Fatal("FIDO 凭据页不应再出现清空该卡凭据按钮")
	}
	app.Press("id:nav-cards")
	app.WaitFor("id:manage-0002", 3*time.Second)
	app.Press("id:manage-0002")
	app.WaitFor("id:right-card_info", 3*time.Second)
	app.WaitFor("text:该卡暂无 FIDO 凭据", 3*time.Second)
}

func TestCardFidoCountRefreshesOnActivationAndNavigation(t *testing.T) {
	a := fixture(t, "light")
	original := a.Call
	var mu sync.Mutex
	creds := []b.Item{fidoTestItem("demo", "lab", "example.org", "Test")}
	cloneCreds := func() []b.Item {
		out := make([]b.Item, len(creds))
		for i := range creds {
			out[i] = creds[i]
			out[i].Fields = maps.Clone(creds[i].Fields)
		}
		return out
	}
	a.Call = func(m string, p V) (b.Result, error) {
		mu.Lock()
		defer mu.Unlock()
		if m == "services" {
			return b.Result{Items: cloneCreds()}, nil
		}
		r, err := original(m, p)
		if m == "scan" {
			kept := make([]b.Item, 0, len(r.Items)+len(creds))
			for _, it := range r.Items {
				if it.Kind != "fido" {
					kept = append(kept, it)
				}
			}
			r.Items = append(kept, cloneCreds()...)
		}
		return r, err
	}
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.WaitFor("id:card-item-0001 >> text:凭据 1", 3*time.Second)
	app.Find("id:card-item-0002 >> text:凭据 0")

	// 窗口重新激活时刷新卡片凭据数量。
	mu.Lock()
	creds = append(creds, fidoTestItem("other", "test", "other.example", "Other"))
	mu.Unlock()
	app.SetEnvironment(c.Environment{Lifecycle: c.LifecycleInactive})
	app.SetEnvironment(c.Environment{Lifecycle: c.LifecycleActive})
	app.WaitUntil(3*time.Second, func() bool { return app.Exists("id:card-item-0002 >> text:凭据 1") })
	app.Find("id:card-item-0001 >> text:凭据 1")

	// 从 FIDO 页切回卡片管理页时也会刷新。
	mu.Lock()
	creds = append(creds, fidoTestItem("new", "lab", "new.example", "New"))
	mu.Unlock()
	app.Press("id:fido")
	app.WaitFor("id:item-0", 3*time.Second)
	app.Press("id:nav-cards")
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.WaitUntil(3*time.Second, func() bool { return app.Exists("id:card-item-0001 >> text:凭据 2") })
}

func TestFidoCountMatchesBySerialAndIgnoresOtherItems(t *testing.T) {
	a := fixture(t, "light")
	a.data = b.Result{
		Cards: []b.Item{
			{ID: "Microsoft Virtual Smart Card 0", Name: "Microsoft Virtual Smart Card 0", Fields: V{"card_uuid": "aabbccdd"}},
			{ID: "Microsoft Virtual Smart Card 1", Name: "Microsoft Virtual Smart Card 1", Fields: V{"card_uuid": "11223344"}},
		},
		Items: []b.Item{
			{ID: "fido:1", Kind: "fido", Card: "旧名称", Fields: V{"fido_card_serial": "AABBCCDD"}},
			{ID: "fido:2", Kind: "fido", Card: "Microsoft Virtual Smart Card 1"},
			{ID: "fido:3", Kind: "fido", Card: "Microsoft Virtual Smart Card 0"},
			{ID: "cert:1", Kind: "cert", Card: "Microsoft Virtual Smart Card 1"},
		},
	}
	if got := a.fidoCountForCard(a.data.Cards[0]); got != 2 {
		t.Fatalf("第 0 张卡凭据数异常: %d", got)
	}
	if got := a.fidoCountForCard(a.data.Cards[1]); got != 1 {
		t.Fatalf("第 1 张卡凭据数异常: %d", got)
	}
}
