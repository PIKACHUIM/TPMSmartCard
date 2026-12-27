package backend

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"strings"
	"sync"

	"tpmsmartcard/desktop/internal/layout"
	"tpmsmartcard/desktop/internal/startup"
)

type Values map[string]string
type Item struct {
	ID, Card, Name, Kind, Summary, Expiry string
	Fields                                Values
	Registered                            bool
}
type Result struct {
	ID                                                       uint64
	Error, Message, Detail, Copy, Challenge, Locale, Version string
	Prefs, Labels, State                                     Values
	Languages                                                []struct{ Code, Name string }
	Cards, Items                                             []Item
	Options                                                  []string
}
type Client struct {
	root, res, locale string
	labels            Values
	cards, items      []Item
	pending           *tsbPreview
	mu                sync.Mutex
	sshCache          map[string]sshEntry
	fidoSvc           *fidoService
	fidoStarted       bool
}

// Start 创建进程内的纯 Go 后端客户端，不再查找或启动外部后端进程。
func Start(root string) (*Client, error) {
	return &Client{root: root, res: layout.ResourceRoot(root)}, nil
}

// resourceRoot 返回资源根目录；直接构造 Client 的测试未设置 res 时按 root 推导。
func (c *Client) resourceRoot() string {
	if c.res != "" {
		return c.res
	}
	return layout.ResourceRoot(c.root)
}
func (c *Client) Call(method string, p Values) (r Result, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch method {
	case "appearance":
		r, err = appearance(c.resourceRoot(), p)
		if err == nil {
			c.labels, c.locale = r.Labels, r.Locale
		}
	case "ssh.catalog":
		return c.sshCatalog(p)
	case "ssh.set":
		return c.sshSet(p), nil
	case "settings.ssh":
		return c.sshSettings(p), nil
	case "start":
		r = c.startup()
		pr := c.fidoStart()
		if pr.Message != "" {
			if r.Message != "" {
				r.Message += "\n" + pr.Message
			} else {
				r.Message = pr.Message
			}
		}
		if pr.Error != "" && r.Error == "" {
			r.Error = pr.Error
		}
		return r, nil
	case "services":
		return c.services(), nil
	case "settings.fido":
		svc := c.fidoService()
		svc.setLabels(c.labels)
		return svc.settingsAction(p, c.labels), nil
	case "fido.rewrap":
		return c.fidoRewrap(p), nil
	case "fido.invalidate":
		return c.fidoInvalidate(), nil
	case "providers":
		r, err = providers()
	case "exchange":
		return c.cloudExchange(), nil
	case "csr", "import":
		if r, ok := c.cloudCall(method, p); ok {
			return r, nil
		}
		if method == "csr" || p["type"] == "p7b" {
			return c.enroll(method, p), nil
		}
		if method == "import" && p["type"] == "pfx" {
			return c.importPFX(p), nil
		}
		kind := strings.TrimSpace(p["type"])
		if kind == "" {
			return Result{Error: "不支持的导入类型（仅支持 PFX、P7B、代码和交换密钥）"}, nil
		}
		return Result{Error: "不支持的导入类型：" + kind + "（仅支持 PFX、P7B、代码和交换密钥）"}, nil
	case "deleteCard", "create", "pin", "puk", "deleteItem", "clear":
		return c.cardOps(method, p), nil
	case "preview", "restore", "backup":
		r, err = c.archive(method, p)
		if method == "restore" && err == nil && r.Error == "" && c.fidoSvc != nil {
			c.fidoSvc.invalidate(true)
		}
	case "settings.about_update":
		return c.about(p["action"]), nil
	case "settings.tpm":
		return tpmStatus(c.labels), nil
	case "settings.startup":
		return c.startupSettings(p), nil
	case "scan":
		r, err = c.scan()
	case "view", "export":
		err = c.certificateAction(method, p)
	case "public", "sshOn", "sshOff":
		return c.sshSelection(method, p), nil
	default:
		r.Error = "不支持的操作：" + method
	}
	if err != nil {
		r.Error = err.Error()
	}
	return r, nil
}

// 兼容接口仍用容器名；只在本次扫描的同一张卡内将选择键映射回容器名。
func (c *Client) containerArgs(p Values) (Values, bool) {
	containers := Values{}
	for _, it := range c.items {
		if it.Card == p["card"] {
			containers[it.ID] = it.Fields["cert_guid"]
		}
	}
	args := maps.Clone(p)
	name := containers[p["id"]]
	if name == "" || strings.HasPrefix(name, "fido:") {
		return nil, false
	}
	args["id"] = name
	if p["selection"] != "" {
		var ids []string
		if json.Unmarshal([]byte(p["selection"]), &ids) != nil {
			return nil, false
		}
		for i, id := range ids {
			if containers[id] == "" {
				return nil, false
			}
			ids[i] = containers[id]
		}
		data, _ := json.Marshal(ids)
		args["selection"] = string(data)
	}
	return args, true
}
func (c *Client) startupSettings(p Values) Result {
	res := c.resourceRoot()
	appProgram := filepath.Join(c.root, "SmartCardAPP.exe")
	if p["action"] == "" {
		return Result{State: startup.Status(res, appProgram)}
	}
	state, message, ok := startup.Action(res, appProgram, filepath.Join(res, "SSHCardAgent.exe"), p["action"], p["value"])
	if p["action"] == "fido" && ok {
		svc := c.fidoService()
		svc.setLabels(c.labels)
		if fok, text := applyFidoAutostart(svc, p["value"] == "1"); !fok {
			ok = false
			if text != "" {
				message = text
			}
		} else if text != "" {
			message = text
		}
	}
	r := Result{State: state, Message: message}
	if !ok {
		r.Error = c.labels["fail"]
	}
	return r
}

// applyFidoAutostart 同步 FIDO 服务自启配置：开启时持久化并尝试立即启动服务，
// 关闭时清除配置并停止正在运行的 FIDO2 服务。
func applyFidoAutostart(svc *fidoService, on bool) (bool, string) {
	if _, err := svc.updateSettings(map[string]any{"autostart": on}); err != nil {
		return false, err.Error()
	}
	if on {
		if svc.running() {
			return true, ""
		}
		return svc.start(false)
	}
	if svc.running() {
		return svc.stop()
	}
	return true, ""
}

func (c *Client) Close() error {
	sshCleanupOnClose()
	if c.fidoSvc != nil && c.fidoSvc.server != nil {
		c.fidoSvc.stop()
	}
	return nil
}
