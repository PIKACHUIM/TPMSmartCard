package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"golang.org/x/sys/windows"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func runTool(ctx context.Context, exe string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return strings.ReplaceAll(string(out), "\r\n", "\n"), err
}
func tpmStatus(labels Values) Result {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return Result{Error: err.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := runTool(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", "Get-Tpm -ErrorAction Stop | Select-Object TpmPresent,TpmReady,TpmEnabled,TpmActivated,TpmOwned,ManufacturerIdTxt,ManufacturerVersion | ConvertTo-Json -Compress")
	var fields map[string]any
	if err != nil || json.Unmarshal([]byte(out), &fields) != nil || fields == nil {
		return Result{Error: labels["msg_set_tpm_fail"]}
	}
	state := Values{}
	for k, name := range map[string]string{"ready": "TpmReady", "present": "TpmPresent", "enabled": "TpmEnabled", "activated": "TpmActivated", "owned": "TpmOwned", "manufacturer": "ManufacturerIdTxt", "version": "ManufacturerVersion"} {
		switch v := fields[name].(type) {
		case bool:
			state[k] = labels["msg_set_startup_off"]
			if v {
				state[k] = labels["msg_set_startup_on"]
			}
		case string:
			state[k] = strings.TrimSpace(v)
		}
		if state[k] == "" {
			state[k] = labels["msg_na"]
		}
	}
	return Result{State: state}
}

var readerLine = regexp.MustCompile(`(?m)^\s*([0-9]+)[ \t]+(\S+)[ \t]+([^\r\n]+)$`)
var virtualName = regexp.MustCompile(`Microsoft Virtual Smart Card ([0-9]+)$`)
var serialLine = regexp.MustCompile(`(?mi)^[ \t]*((?:[0-9a-f]{2}(?:[ \t]+|$))+)`)
var privateKey = regexp.MustCompile(`(?m)^[ \t]*Private\s+(\S+)[^\n\[]*\[([^\]\n]+)\]`)

func attributes(text string) Values {
	fields := Values{}
	for _, line := range strings.Split(text, "\n") {
		k, v, ok := strings.Cut(line, ": ")
		if ok {
			fields[strings.Join(strings.Fields(k), "")] = strings.TrimSpace(v)
		}
	}
	return fields
}
func scanReaders(run func(string, ...string) (string, error)) (Result, error) {
	r := Result{Cards: []Item{}, Items: []Item{}}
	readers, err := run("opensc-tool", "--list-readers")
	if err != nil {
		return r, err
	}
	for _, m := range readerLine.FindAllStringSubmatch(readers, -1) {
		if strings.EqualFold(m[2], "no") {
			continue
		}
		index, name := m[1], strings.TrimSpace(m[3])
		if id := virtualName.FindStringSubmatch(name); id != nil {
			// 读卡器位置与虚拟卡实例号在删除卡片后可能不同。
			number, e := strconv.ParseUint(id[1], 10, 32)
			if e != nil {
				continue
			}
			serial, _ := run("opensc-tool", "--reader", index, "--serial")
			uuid := ""
			if row := serialLine.FindStringSubmatch(serial); row != nil {
				uuid = strings.ToLower(strings.Join(strings.Fields(row[1]), ""))
				uuid = uuid[:min(len(uuid), 32)]
			}
			pins, _ := run("pkcs15-tool", "--reader", index, "--list-pins")
			_, user, _ := strings.Cut(pins, "PIN [UserPIN]")
			user, _, _ = strings.Cut(user, "\nPIN [")
			info := attributes(user)
			numberText := fmt.Sprintf("%04d", number)
			r.Cards = append(r.Cards, Item{ID: name, Name: name, Summary: numberText, Fields: Values{"card_list": numberText, "card_path": `ROOT\SMARTCARDREADER\` + numberText, "card_uuid": uuid, "sc_status": info["Flags"], "sc_length": info["Length"], "reader_index": index}})
		}
		keys, err := run("pkcs15-tool", "--reader", index, "--list-keys")
		if err != nil {
			r.Message = err.Error()
			continue
		}
		matches := privateKey.FindAllStringSubmatchIndex(keys, -1)
		for i, idx := range matches {
			end := len(keys)
			if i+1 < len(matches) {
				end = matches[i+1][0]
			}
			meta := attributes(keys[idx[1]:end])
			id := keys[idx[4]:idx[5]]
			alg := strings.TrimSpace(keys[idx[2]:idx[3]] + " " + meta["ModLength"])
			// 同一容器标签可出现在不同读卡器上，显示层的选择键必须包含所属卡片。
			it := Item{ID: "slot:" + name + "\x1f" + id, Card: name, Kind: "key", Name: id, Summary: strings.TrimSpace(alg + "  " + meta["Usage"]), Fields: Values{"cert_guid": id, "cert_sign": alg, "key_usages": meta["Usage"], "key_usage_raw": meta["Usage"]}}
			certID := meta["ID"]
			if certID == "" {
				certID = strconv.Itoa(i)
			}
			if raw, e := run("pkcs15-tool", "--reader", index, "--read-certificate", certID); e == nil && strings.Contains(raw, "-----BEGIN CERTIFICATE-----") {
				if err := certificateFields(&it, []byte(raw)); err != nil {
					r.Message = err.Error()
				}
			}
			r.Items = append(r.Items, it)
		}
	}
	return r, nil
}
func (c *Client) scan() (Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	r, err := scanReaders(func(tool string, args ...string) (string, error) {
		return runTool(ctx, filepath.Join(c.resourceRoot(), "OpenSC", tool+".exe"), args...)
	})
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	if err != nil {
		r.Message = fmt.Sprintf("OpenSC: %v", err)
	}
	c.cards, c.items = r.Cards, r.Items
	extra := c.services()
	for i := range r.Items {
		r.Items[i].Registered = extra.State["reg:"+r.Items[i].ID] == "1"
	}
	if extra.Message != "" {
		r.Message = strings.TrimSpace(r.Message + "\n" + extra.Message)
	}
	r.State = extra.State
	r.Items = append(r.Items, extra.Items...)
	c.markSSHRegistered(r.Items)
	c.items = r.Items
	return r, nil
}
