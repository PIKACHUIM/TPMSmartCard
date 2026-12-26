package backend

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func testArchive(t *testing.T, path, format, ref, body string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	payload := "synthetic test data"
	digest := sha256.Sum256([]byte(payload))
	m := fmt.Sprintf(`{%s"card":{"name":"演示卡","instance":"0003"},"files":[{"path":%q,"size":%d,"sha256":"%x"}],"registry":[{"file":"registry/demo.reg"}],"fido":{"file":"fido/sample.json"},"custom":{"keep":true}}`, format, ref, len(payload), digest)
	for name, data := range map[string]string{manifestName: m, "files/demo": body, "registry/demo.reg": "synthetic", "fido/sample.json": "{}", "future/meta": "extra"} {
		member, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(member, data); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}
func TestTSBFormatsAndPublication(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "in.tsb")
	target := filepath.Join(dir, "旧备份.TSB")
	for _, format := range []string{"", `"format":0,`, `"format":"1",`, `"format":1,`} {
		testArchive(t, path, format, `files\demo`, "synthetic test data")
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = publishBackup(path, target); err != nil {
			t.Fatal(err)
		}
		after, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("原始归档被重写")
		}
		c := Client{labels: Values{"msg_rec_bad": "bad"}}
		r, err := c.Call("preview", Values{"path": target})
		if err != nil || r.Error != "" || !strings.Contains(r.Message, "0003") {
			t.Fatal(err, r.Error, r.Message)
		}
	}
	original, _ := os.ReadFile(target)
	for _, bad := range []struct{ format, ref, data string }{{`"format":2,`, "files/demo", "synthetic test data"}, {"", "../files/demo", "synthetic test data"}, {"", "files/missing", "synthetic test data"}, {"", "files/demo", "synthetic test datA"}, {"", "files/demo", "short"}} {
		testArchive(t, path, bad.format, bad.ref, bad.data)
		if err := publishBackup(path, target); err == nil {
			t.Fatalf("错误接受 %v", bad)
		}
		after, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(original, after) {
			t.Fatal("校验失败时不应替换原备份")
		}
	}
}

func TestTSBConfirmBoundToContents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.tsb")
	payload := "synthetic test data"
	manifest := map[string]any{
		"format":   1,
		"card":     map[string]any{"name": "演示卡", "instance": "0003"},
		"tpm":      map[string]any{"ek": "saved-ek", "info": "源机 TPM"},
		"files":    []any{map[string]any{"path": "files/demo", "size": len(payload), "sha256": tsbSHA(payload)}},
		"registry": []any{map[string]any{"file": "registry/demo.reg"}},
	}
	tsbWriteZipItems(t, path, []tsbZipItem{
		{manifestName, tsbTestManifestBytes(t, manifest)},
		{"files/demo", payload},
		{"registry/demo.reg", "synthetic"},
	})
	// 仅模拟设备接口；测试不调用任何实际卡片写入或注册表操作。
	oldEngine := tsbNewEngine
	defer func() { tsbNewEngine = oldEngine }()
	engine := tsbNewTSBEngine("")
	engine.isAdminFn = func() bool { return true }
	engine.tpmIdentityFn = func() tsbTPMIdentity { return tsbTPMIdentity{EK: "local-ek", Info: "本机 TPM"} }
	tsbNewEngine = func(string) *tsbEngine { return engine }
	origRestore := tsbRestoreBackup
	defer func() { tsbRestoreBackup = origRestore }()
	restores := 0
	forced := false
	tsbRestoreBackup = func(e *tsbEngine, archive string, force bool) (tsbRestoreReport, error) {
		restores++
		forced = force
		if archive != path {
			t.Fatalf("restore path=%q", archive)
		}
		return tsbRestoreReport{FileCount: 1, RegCount: 1, Log: []string{"device restore"}}, nil
	}

	c := Client{labels: Values{
		"msg_rec_bad":      "bad",
		"msg_rec_confirm":  "confirm %s %s %s",
		"msg_rec_tpm_diff": "mismatch %s",
		"msg_rec_ok":       "ok %s %s",
		"msg_bak_admin":    "admin",
	}}
	args := Values{"path": path, "confirmed": "1"}
	call := func(method string, ok bool) {
		t.Helper()
		r, err := c.Call(method, args)
		if err != nil || (r.Error == "") != ok {
			t.Fatalf("%s %v %s", method, err, r.Error)
		}
		if method == "preview" && (r.Error != "" || !strings.Contains(r.Message, "0003") || r.Challenge == "") {
			t.Fatalf("preview 结果异常: %+v", r)
		}
	}
	call("restore", false)
	call("preview", true)
	call("restore", false)
	args["second"] = "1"
	call("preview", true)
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// ZIP 本地文件头时间字段改变，长度与文件修改时间不变，仍必须重新预览。
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[10] ^= 1
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(path, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	call("restore", false)
	call("preview", true)
	call("restore", true)
	call("restore", false)
	if restores != 1 || !forced {
		t.Fatalf("错误的还原调用次数 %d force=%v", restores, forced)
	}
}
func TestTSBLegacyInterop(t *testing.T) {
	python := os.Getenv("TPMSC_INTEROP_PYTHON")
	if python == "" {
		t.Skip("未指定旧版测试解释器")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "legacy.tsb")
	target := filepath.Join(dir, "go.tsb")
	run := func(script, path string) {
		t.Helper()
		cmd := exec.Command(python, "-c", script, path)
		cmd.Dir = rootForTest(t)
		cmd.Env = append(os.Environ(), "APPDATA="+dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	run(`import sys,json,zipfile,hashlib
from Module import TPMBackup as b
p=b'synthetic'
m={'format':b.BACKUP_FORMAT,'card':{'instance':'0007','name':'test'},'files':[{'path':'files/sample','sha256':hashlib.sha256(p).hexdigest(),'size':len(p)}],'registry':[{'file':'registry/sample.reg'}],'fido':None,'device_properties':[]}
with zipfile.ZipFile(sys.argv[1],'w',zipfile.ZIP_DEFLATED) as a:
 a.writestr(b.MANIFEST_NAME,json.dumps(m));a.writestr('files/sample',p);a.writestr('registry/sample.reg','fixture')`, src)
	if err := publishBackup(src, target); err != nil {
		t.Fatal(err)
	}
	run(`import sys
from Module import TPMBackup as b
m=b.read_manifest(sys.argv[1]);assert m['card']['instance']=='0007'
with b._PackageReader(sys.argv[1]) as a: assert a.read('files/sample')==b'synthetic'`, target)
	goFile := filepath.Join(dir, "go-writer.tsb")
	testArchive(t, goFile, `"format":1,`, "files/demo", "synthetic test data")
	run(`import sys
from Module import TPMBackup as b
m=b.read_manifest(sys.argv[1]);assert m['card']['instance']=='0003' and m['custom']['keep']
with b._PackageReader(sys.argv[1]) as a: assert a.read(m['fido']['file'])==b'{}'`, goFile)
}
