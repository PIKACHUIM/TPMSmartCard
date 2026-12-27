package backend

// Client.Call / scan 使用的 FIDO2 API 适配层。
// 对应历史 Python 实现中的 passkey / services / start / settings.fido /
// fido.rewrap / fido.invalidate / deleteItem / clear 的 FIDO 分支。

import (
	"fmt"
	"strconv"
	"strings"
)

// fidoAnyInt 把 JSON/CBOR 解码得到的数值转成 int。
func fidoAnyInt(value any) (int, bool) {
	return fidoAsInt(value)
}

// fidoPasskey 实现 passkey：把凭据行转成 UI 统一的 Item。
func fidoPasskey(row fidoCredentialRow) Item {
	fields := Values{
		"msg_fido_cred_rp":      row.RPID,
		"msg_fido_cred_rp_name": row.RPName,
		"msg_fido_cred_user":    row.UserName,
		"msg_fido_cred_display": row.UserDisplayName,
		"msg_fido_cred_created": row.CreatedAt,
		"msg_fido_cred_used":    row.LastUsedAt,
		"msg_fido_cred_counter": strconv.Itoa(row.Counter),
		"msg_fido_cred_id":      row.CredentialID,
		"msg_fido_cred_uuid":    row.UUID,
		"msg_fido_cred_card":    row.Card,
		"fido_card_key":         row.CardKey,
		"fido_card_guid":        row.CardGUID,
		"fido_card_serial":      row.CardSerial,
	}
	name := row.RPID
	if name == "" {
		name = row.RPName
	}
	if name == "" {
		name = "FIDO2"
	}
	summary := row.UserName
	if summary == "" {
		summary = row.UserDisplayName
	}
	return Item{
		ID:      "fido:" + row.UUID,
		Kind:    "fido",
		Card:    row.Card,
		Name:    name,
		Summary: summary,
		Fields:  fields,
	}
}

func (c *Client) fidoService() *fidoService {
	if c.fidoSvc == nil {
		c.fidoSvc = newFidoService(c.resourceRoot())
	}
	return c.fidoSvc
}

func fidoAutoStartEnabled(settings fidoStoreSettings) bool {
	return settings.Enabled || settings.Autostart
}

// fidoStart 实现 start 的 FIDO 分支：只在首次启动时尝试拉起服务。
func (c *Client) fidoStart() Result {
	if c.fidoStarted {
		return Result{}
	}
	c.fidoStarted = true
	svc := c.fidoService()
	svc.setLabels(c.labels)
	warnings := []string{}
	if fidoAutoStartEnabled(svc.settings()) {
		ok, text := svc.start(false)
		if !ok {
			warnings = append(warnings, text)
		}
	}
	return Result{Message: strings.Join(warnings, "\n")}
}

// services 实现 services：返回管理员/远程状态与 FIDO 凭据列表。
func (c *Client) services() Result {
	state := Values{
		"admin":  fidoBoolText(isAdmin()),
		"remote": fidoBoolText(isRemoteSession()),
	}
	items := []Item{}
	for _, row := range fidoListCredentials() {
		items = append(items, fidoPasskey(row))
	}
	return Result{State: state, Items: items}
}

// fidoRewrap 实现 fido.rewrap：改 PIN / PUK 解锁后重新封装凭据。
func (c *Client) fidoRewrap(p Values) Result {
	svc := c.fidoService()
	svc.setLabels(c.labels)
	var ok bool
	var text string
	if p["mode"] == "puk" {
		ok, text = svc.rewrapAfterUnblock(p["card"], p["new"])
	} else {
		ok, text = svc.rewrapAfterPinChange(p["card"], p["old"], p["new"])
	}
	r := Result{Message: text}
	if !ok {
		r.Error = c.labels["warn"]
	}
	return r
}

// fidoInvalidate 实现 fido.invalidate：清空运行会话与卡片缓存。
func (c *Client) fidoInvalidate() Result {
	if c.fidoSvc != nil {
		c.fidoSvc.invalidate(true)
	}
	return Result{}
}

func fidoClearResultMessage(labels Values, count int) string {
	if label := strings.TrimSpace(labels["msg_fido_clear_ok"]); label != "" && strings.Contains(label, "%") {
		return fmt.Sprintf(label, count)
	}
	return fmt.Sprintf("FIDO2: %d", count)
}

func (c *Client) fidoCardClearTarget(p Values) (name, serial string) {
	name = strings.TrimSpace(p["card_name"])
	serial = strings.TrimSpace(p["uuid"])
	if card := c.cardFor(p); card.ID != "" {
		if name == "" {
			name = card.Name
		}
		if serial == "" {
			serial = card.Fields["card_uuid"]
		}
	}
	if name == "" {
		name = strings.TrimSpace(p["card"])
	}
	return name, serial
}

// fidoDeleteOrClear 处理 FIDO 凭据的 deleteItem / clear（不再回退 Python）。
// clear 同时支持：
//   - 旧式按选中的 fido 凭据 ID 清空所属卡片；
//   - scope=card：按当前卡片的名称 / 序列号 / GUID 找到凭据库后清空（卡片管理入口）。
func (c *Client) fidoDeleteOrClear(method string, p Values) Result {
	if p["confirmed"] != "1" {
		return Result{Error: c.labels["msg_error_ut"]}
	}
	svc := c.fidoService()
	svc.setLabels(c.labels)
	if method == "clear" && p["scope"] == "card" {
		name, serial := c.fidoCardClearTarget(p)
		cardKey := fidoFindCardKey(name, serial, p["guid"])
		if cardKey == "" {
			return Result{Message: fidoClearResultMessage(c.labels, 0)}
		}
		count, err := svc.clearCredentials(cardKey)
		if err != nil {
			return Result{Error: err.Error()}
		}
		return Result{Message: fidoClearResultMessage(c.labels, count)}
	}
	if !strings.HasPrefix(p["id"], "fido:") {
		return Result{Error: c.labels["msg_fido_need_select"]}
	}
	entryUUID := strings.TrimPrefix(p["id"], "fido:")
	var row fidoCredentialRow
	found := false
	for _, candidate := range fidoListCredentials() {
		if candidate.UUID == entryUUID && candidate.Card == p["card"] {
			row = candidate
			found = true
			break
		}
	}
	if !found {
		return Result{Error: c.labels["msg_fido_need_select"]}
	}
	if method == "clear" {
		count, err := svc.clearCredentials(row.CardKey)
		if err != nil {
			return Result{Error: err.Error()}
		}
		return Result{Message: fidoClearResultMessage(c.labels, count)}
	}
	ok, err := svc.deleteCredential(row.CardKey, row.UUID)
	if err != nil {
		return Result{Error: err.Error()}
	}
	if !ok {
		return Result{Error: c.labels["msg_fido_delete_fail"]}
	}
	return Result{Message: c.labels["msg_fido_delete_ok"]}
}
