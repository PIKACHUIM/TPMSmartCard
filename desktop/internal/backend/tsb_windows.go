package backend

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

const manifestName = "tpmvsc-backup.json"
const maxManifest = 16 << 20
const maxArchive = 4 << 30

// 仅解析预检所需的字段。保留原始归档，不将未知字段或附加文件重新序列化。
type tsbEntry struct {
	Path, File, SHA256 string
	Size               *uint64
}
type tsbManifest struct {
	Format json.Number
	Card   struct {
		Name     string
		Instance json.RawMessage
	}
	CreatedAt              string `json:"created_at"`
	TPM                    tsbTPMIdentity
	Store                  struct{ GUID string }
	Files, Registry, DPAPI []tsbEntry
	Fido                   *tsbEntry
}
type tsbPreview struct {
	path   string
	digest [sha256.Size]byte
	second bool
}

func archivePath(name string) bool {
	return filepath.IsAbs(name) && strings.EqualFold(filepath.Ext(name), ".tsb") && !strings.Contains(filepath.Base(name), ":")
}
func entryPath(raw string) (string, error) {
	name := strings.ReplaceAll(raw, `\`, "/")
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, ":\x00") || !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", fs.ErrInvalid
	}
	for _, s := range strings.Split(name, "/") {
		if strings.TrimRight(s, ". ") != s {
			return "", fs.ErrInvalid
		}
	}
	return name, nil
}
func (m tsbManifest) instance() string {
	var s string
	if json.Unmarshal(m.Card.Instance, &s) != nil {
		s = string(m.Card.Instance)
	}
	s = filepath.Base(strings.TrimSpace(s))
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%04d", n)
}
func verifyManifest(z *zip.Reader) (tsbManifest, error) {
	var m tsbManifest
	files := map[string]*zip.File{}
	seen := map[string]bool{}
	var total uint64
	for _, f := range z.File {
		name, err := entryPath(strings.TrimSuffix(f.Name, "/"))
		if err != nil || seen[strings.ToLower(name)] || f.Flags&1 != 0 {
			return m, fs.ErrInvalid
		}
		seen[strings.ToLower(name)] = true
		if f.FileInfo().IsDir() {
			continue
		}
		if !f.Mode().IsRegular() || f.UncompressedSize64 > maxArchive-total {
			return m, fs.ErrInvalid
		}
		total += f.UncompressedSize64
		files[name] = f
	}
	manifest := files[manifestName]
	if manifest == nil || manifest.UncompressedSize64 > maxManifest {
		return m, fs.ErrInvalid
	}
	src, err := manifest.Open()
	if err != nil {
		return m, err
	}
	data, err := io.ReadAll(io.LimitReader(src, maxManifest+1))
	src.Close()
	if err != nil || len(data) > maxManifest || json.Unmarshal(data, &m) != nil {
		return m, fs.ErrInvalid
	}
	if m.Format != "" && m.Format != "0" && m.Format != "1" {
		return m, fs.ErrInvalid
	}
	if m.instance() == "" || strings.ContainsAny(m.Card.Name, "\r\n\x00") {
		return m, fs.ErrInvalid
	}
	refs := map[string]tsbEntry{}
	for _, e := range m.Files {
		name, err := entryPath(e.Path)
		if err != nil || files[name] == nil {
			return m, fs.ErrInvalid
		}
		if _, ok := refs[name]; ok {
			return m, fs.ErrInvalid
		}
		refs[name] = e
	}
	for _, group := range [][]tsbEntry{m.Registry, m.DPAPI} {
		for _, e := range group {
			name, err := entryPath(e.File)
			if err != nil || files[name] == nil {
				return m, fs.ErrInvalid
			}
		}
	}
	if m.Fido != nil && m.Fido.File != "" {
		name, err := entryPath(m.Fido.File)
		if err != nil || files[name] == nil {
			return m, fs.ErrInvalid
		}
	}
	if len(m.Registry) == 0 && len(m.Files) == 0 {
		return m, fs.ErrInvalid
	}
	// 流式校验 ZIP CRC 和旧清单声明的摘要，不解压到磁盘。
	for name, f := range files {
		if name == manifestName {
			continue
		}
		entry := refs[name]
		if entry.Size != nil && *entry.Size != f.UncompressedSize64 {
			return m, fs.ErrInvalid
		}
		reader, err := f.Open()
		if err != nil {
			return m, err
		}
		hash := sha256.New()
		n, err := io.Copy(hash, io.LimitReader(reader, int64(f.UncompressedSize64)+1))
		reader.Close()
		if err != nil || uint64(n) != f.UncompressedSize64 {
			return m, zip.ErrChecksum
		}
		if entry.SHA256 != "" && !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), entry.SHA256) {
			return m, zip.ErrChecksum
		}
	}
	return m, nil
}
func lockTSB(path string) (*os.File, error) {
	if !archivePath(path) {
		return nil, fs.ErrInvalid
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxArchive {
		f.Close()
		return nil, fs.ErrInvalid
	}
	return f, nil
}
func inspectTSB(f *os.File) (tsbManifest, [sha256.Size]byte, error) {
	var digest [sha256.Size]byte
	st, err := f.Stat()
	if err != nil {
		return tsbManifest{}, digest, err
	}
	z, err := zip.NewReader(f, st.Size())
	if err != nil {
		return tsbManifest{}, digest, err
	}
	m, err := verifyManifest(z)
	if err != nil {
		return m, digest, err
	}
	hash := sha256.New()
	if _, err = io.Copy(hash, io.NewSectionReader(f, 0, st.Size())); err == nil {
		copy(digest[:], hash.Sum(nil))
	}
	return m, digest, err
}

var tsbRestoreBackup = func(e *tsbEngine, path string, force bool) (tsbRestoreReport, error) {
	return e.restoreBackup(path, force)
}

func (c *Client) archive(method string, p Values) (Result, error) {
	path := p["path"]
	invalid := Result{Error: c.labels["msg_rec_bad"]}
	pending := c.pending
	c.pending = nil
	if !archivePath(path) {
		return invalid, nil
	}
	eng := tsbNewEngine(c.resourceRoot())
	if method == "backup" {
		if !eng.isAdmin() {
			return Result{Error: c.labels["msg_bak_admin"]}, nil
		}
		return c.saveBackup(p, eng)
	}
	f, err := lockTSB(path)
	if err != nil {
		return invalid, nil
	}
	defer f.Close()
	manifest, digest, err := inspectTSB(f)
	if err != nil {
		return invalid, nil
	}
	if method == "restore" {
		if pending == nil || pending.path != path || pending.digest != digest || p["confirmed"] != "1" || (pending.second && p["second"] != "1") {
			return invalid, nil
		}
		if !eng.isAdmin() {
			return Result{Error: c.labels["msg_bak_admin"]}, nil
		}
		// 设备引擎保留原来的权限、TPM 和确认检查；文件在整个调用期间禁止写入与替换。
		report, err := tsbRestoreBackup(eng, path, pending.second)
		if err != nil {
			label := c.labels["msg_rec_fail"]
			if label == "" {
				label = c.labels["msg_bak_fail"]
			}
			if label == "" {
				return Result{Error: err.Error()}, nil
			}
			return Result{Error: fmt.Sprintf(label, err.Error())}, nil
		}
		text := fmt.Sprintf(c.labels["msg_rec_ok"], strconv.Itoa(report.FileCount), strconv.Itoa(report.RegCount))
		if len(report.Stale) > 0 {
			text += "\n" + fmt.Sprintf(c.labels["msg_rec_stale"], strconv.Itoa(len(report.Stale)))
		}
		text += "\n"
		return Result{Message: text, Detail: strings.Join(report.Log, "\n")}, nil
	}
	text, challenge := c.tsbPreviewResult(manifest, eng)
	if text != "" {
		c.pending = &tsbPreview{path: path, digest: digest, second: challenge != ""}
	}
	return Result{Message: text, Challenge: challenge}, nil
}

func (c *Client) tsbPreviewResult(manifest tsbManifest, eng *tsbEngine) (string, string) {
	instance := manifest.instance()
	created := manifest.CreatedAt
	if created == "" {
		created = "-"
	}
	text := ""
	if label := c.labels["msg_rec_confirm"]; label != "" {
		text = fmt.Sprintf(label, manifest.Card.Name, instance, created)
	} else {
		text = fmt.Sprintf("%s · %s\n%s: %s\n%s: %s\n%s", c.labels["details"], "TSB", c.labels["card_name"], manifest.Card.Name, c.labels["card_list"], instance, manifest.CreatedAt)
	}
	if label := c.labels["msg_rec_exist"]; label != "" && eng.findCard("", instance) != nil {
		text = fmt.Sprintf(label, instance) + "\n" + text
	}
	state, detail := eng.checkTPM(manifest.TPM)
	challenge := ""
	if state == "mismatch" {
		if label := c.labels["msg_rec_tpm_diff"]; label != "" {
			challenge = fmt.Sprintf(label, detail)
		} else {
			challenge = detail
		}
	}
	return text, challenge
}

func (c *Client) saveBackup(p Values, eng *tsbEngine) (Result, error) {
	target := p["path"]
	failed := func(err error) Result {
		label := c.labels["msg_bak_fail"]
		if label == "" {
			return Result{Error: err.Error()}
		}
		return Result{Error: fmt.Sprintf(label, err.Error())}
	}
	card := c.cardFor(p)
	if card.ID == "" {
		return Result{Error: c.labels["msg_reader_not_found"]}, nil
	}
	uid := tsbInstanceID(card.Fields["card_path"])
	if uid == "" {
		uid = tsbInstanceID(card.Fields["card_list"])
	}
	if uid == "" {
		uid = tsbInstanceID(card.Summary)
	}
	if uid == "" {
		return Result{Error: c.labels["msg_reader_not_found"]}, nil
	}
	if st, err := os.Lstat(target); err == nil && !st.Mode().IsRegular() {
		return failed(fs.ErrInvalid), nil
	}
	// 在目标卷暂存，完整验证后一次替换，失败保留用户上一份备份。
	dir, err := os.MkdirTemp(filepath.Dir(target), ".tsb-*")
	if err != nil {
		return failed(err), nil
	}
	defer os.Remove(dir)
	path := filepath.Join(dir, "card.tsb")
	defer os.Remove(path)
	report, err := eng.createBackup(path, card.Name, uid)
	if err != nil {
		return failed(err), nil
	}
	if err := publishBackup(path, target); err != nil {
		return failed(err), nil
	}
	message := report.File
	if label := c.labels["msg_bak_ok"]; label != "" {
		message = fmt.Sprintf(label, report.File, strconv.Itoa(report.FileCount), tsbHumanSize(report.Size), strconv.Itoa(report.RegCount))
	}
	message += "\n" + report.Warning
	message = strings.ReplaceAll(message, path, target)
	detail := strings.Join(report.Log, "\n")
	detail = strings.ReplaceAll(detail, path, target)
	return Result{Message: message, Detail: detail}, nil
}
func publishBackup(path, target string) error {
	f, err := lockTSB(path)
	if err != nil {
		return err
	}
	_, _, err = inspectTSB(f)
	f.Close()
	if err != nil {
		return err
	}
	return os.Rename(path, target)
}
