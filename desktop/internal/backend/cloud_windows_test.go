package backend

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func cloudTestLabels() Values {
	return Values{
		"msg_error_ut":      "invalid",
		"fail":              "fail",
		"done":              "done",
		"msg_import_exists": "exists",
		"msg_code_invalid":  "bad-code",
		"msg_cloud_data":    "bad-data",
		"msg_cloud_net":     "net:%s",
	}
}

type cloudApplyCapture struct {
	calls    int
	path     string
	password string
	raw      []byte
	readErr  error
	result   string
	ok       bool
}

func (c *cloudApplyCapture) apply(_ *Client, path, password string) (string, bool) {
	c.calls++
	c.path, c.password = path, password
	c.raw, c.readErr = os.ReadFile(path)
	return c.result, c.ok
}

func cloudReplaceGlobals(t *testing.T, client *http.Client, apply func(*Client, string, string) (string, bool), tempRoot string) {
	t.Helper()
	oldClient, oldApply, oldTemp := cloudHTTPClient, cloudApplyPFX, cloudTempDir
	t.Cleanup(func() {
		cloudHTTPClient, cloudApplyPFX, cloudTempDir = oldClient, oldApply, oldTemp
	})
	if client != nil {
		cloudHTTPClient = client
	}
	if apply != nil {
		cloudApplyPFX = apply
	}
	if tempRoot != "" {
		cloudTempDir = func() string { return tempRoot }
	}
}

func cloudTestHTTPClient(srv *httptest.Server, timeout time.Duration) *http.Client {
	return &http.Client{Transport: srv.Client().Transport, Timeout: timeout}
}

func cloudHex(t *testing.T, text string) []byte {
	t.Helper()
	raw, err := hex.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestCloudCryptoVectors(t *testing.T) {
	for in, want := range map[string]string{
		" abcd-oil ": "ABCD011",
		"o0i1l":      "00111",
		"a-b c":      "ABC",
		"":           "",
	} {
		if got := cloudNormalizeCode(in); got != want {
			t.Fatalf("normalize %q = %q, want %q", in, got, want)
		}
	}

	key, err := cloudCodeKey("abcd-oil", []byte("salt1234"), 1000)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(key); got != "63a1b3aa31bee318608bdb2ff4ef650ef2250b9b9d40aaf1ee1a8360b951019d" {
		t.Fatalf("code key = %s", got)
	}
	if _, err := cloudCodeKey("x", []byte("salt"), 0); err == nil {
		t.Fatal("iterations=0 accepted")
	}

	if got, err := cloudBase64("Y W$Jj"); err != nil || string(got) != "abc" {
		t.Fatalf("lenient base64 = %q, %v", got, err)
	}
	if _, err := cloudBase64("YQ"); err == nil {
		t.Fatal("missing base64 padding accepted")
	}

	aesKey := cloudHex(t, "603deb1015ca71be2b73aef0857d77811f352c073b6108d72d9810a30914dff4")
	for plain, want := range map[string]string{
		"":                 "4c45dfb3b3b484ec35b0512dc8c1c4d6",
		"hello cloud pfx":  "e4de5363014caeca0bbd27f49ccc41f4",
		"0123456789abcdef": "c6d9b457ebcf3f0b5aef67d2930858043317896555f5dccb94fd9a5b9353c682",
	} {
		ciphertext, err := cloudAESEncrypt(aesKey, []byte(plain))
		if err != nil {
			t.Fatal(err)
		}
		if got := hex.EncodeToString(ciphertext); got != want {
			t.Fatalf("AES encrypt %q = %s, want %s", plain, got, want)
		}
		decrypted, err := cloudAESDecrypt(aesKey, ciphertext)
		if err != nil || string(decrypted) != plain {
			t.Fatalf("AES decrypt %q = %q, %v", plain, decrypted, err)
		}
	}
	if _, err := cloudAESDecrypt(aesKey, []byte{1, 2, 3}); err == nil {
		t.Fatal("invalid ciphertext accepted")
	}
	if _, err := cloudAESDecrypt([]byte("short"), make([]byte, 16)); err == nil {
		t.Fatal("invalid AES key accepted")
	}

	// RFC 7748 X25519 测试向量。
	alicePriv := cloudHex(t, "77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a")
	alicePub := cloudHex(t, "8520f0098930a754748b7ddcb43ef75a0dbf3a0d26381af4eba4a98eaa9b4e6a")
	bobPriv := cloudHex(t, "5dab087e624a8a4b79e17f8b83800ee66f3bb1292618b6fd1c2f8b27ff88e0eb")
	bobPub := cloudHex(t, "de9edb7d7b7dc1b4d35b61c2ece435373f8343c85b78674dadfc7e146f882b4f")
	sharedWant := cloudHex(t, "4a5d9d5ba4ce2de1728e3bf480350f25e07e21c947d19e3376f09b3c1e161742")
	aliceKey, err := ecdh.X25519().NewPrivateKey(alicePriv)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(aliceKey.PublicKey().Bytes(), alicePub) {
		t.Fatalf("alice public = %x", aliceKey.PublicKey().Bytes())
	}
	bobKey, err := ecdh.X25519().NewPrivateKey(bobPriv)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bobKey.PublicKey().Bytes(), bobPub) {
		t.Fatalf("bob public = %x", bobKey.PublicKey().Bytes())
	}
	shared, err := aliceKey.ECDH(bobKey.PublicKey())
	if err != nil || !bytes.Equal(shared, sharedWant) {
		t.Fatalf("RFC 7748 shared = %x, %v", shared, err)
	}

	// 生成 → 编码 → 交换 → 加解密闭环。
	genA, err := cloudGenerateExchange()
	if err != nil {
		t.Fatal(err)
	}
	genB, err := cloudGenerateExchange()
	if err != nil {
		t.Fatal(err)
	}
	sharedA, err := cloudExchangeShared(genA, base64.StdEncoding.EncodeToString(genB.PublicKey().Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	sharedB, err := cloudExchangeShared(genB, base64.StdEncoding.EncodeToString(genA.PublicKey().Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sharedA, sharedB) || len(sharedA) != 32 {
		t.Fatalf("generated shared mismatch: %x / %x", sharedA, sharedB)
	}
	plain := []byte("generated exchange roundtrip")
	ciphertext, err := cloudAESEncrypt(sharedA, plain)
	if err != nil {
		t.Fatal(err)
	}
	decrypted, err := cloudAESDecrypt(sharedB, ciphertext)
	if err != nil || !bytes.Equal(decrypted, plain) {
		t.Fatalf("generated roundtrip = %q, %v", decrypted, err)
	}
}

func TestCloudCodeImportSuccess(t *testing.T) {
	pfxRaw := []byte("test-pkcs12-private-material")
	code := " abcd-oil "
	salt := []byte("salt1234")
	iterations := 1000
	pfxPass := "pfx-secret"
	key, err := cloudCodeKey(code, salt, iterations)
	if err != nil {
		t.Fatal(err)
	}
	content, err := json.Marshal(map[string]string{
		"pfx":    base64.StdEncoding.EncodeToString(pfxRaw),
		"pfxkey": pfxPass,
	})
	if err != nil {
		t.Fatal(err)
	}
	vaults, err := cloudAESEncrypt(key, content)
	if err != nil {
		t.Fatal(err)
	}

	type requestInfo struct {
		method      string
		contentType string
		code        string
		formValues  url.Values
	}
	requests := make(chan requestInfo, 1)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		requests <- requestInfo{method: r.Method, contentType: r.Header.Get("Content-Type"), code: form.Get("code"), formValues: form}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"flag": true,
			"data": map[string]any{
				"salt":       base64.StdEncoding.EncodeToString(salt),
				"iterations": iterations,
				"vaults":     base64.StdEncoding.EncodeToString(vaults),
			},
		})
	}))
	defer srv.Close()

	tempRoot := t.TempDir()
	capture := &cloudApplyCapture{result: "certutil ok", ok: true}
	cloudReplaceGlobals(t, cloudTestHTTPClient(srv, 2*time.Second), capture.apply, tempRoot)

	c := &Client{labels: cloudTestLabels()}
	if r := c.cloudExchange(); r.Error != "" || r.Copy == "" {
		t.Fatalf("pre-generate exchange failed: %+v", r)
	}
	r := c.cloudImport(Values{"type": "code", "url": srv.URL, "password": code})
	if r.Error != "" || r.Message != "done" || r.Detail != "certutil ok" {
		t.Fatalf("result = %+v", r)
	}
	if cloudGetExchange(c) != nil {
		t.Fatal("successful import did not clear exchange key")
	}
	info := <-requests
	if info.method != http.MethodGet || info.contentType != "application/x-www-form-urlencoded" || info.code != "abcd-oil" || len(info.formValues) != 1 {
		t.Fatalf("request = %+v", info)
	}
	if capture.calls != 1 || capture.password != pfxPass || capture.readErr != nil || !bytes.Equal(capture.raw, pfxRaw) {
		t.Fatalf("capture = %+v raw=%q err=%v", capture, capture.raw, capture.readErr)
	}
	if filepath.Base(capture.path) != "import.pfx" {
		t.Fatalf("temp path = %s", capture.path)
	}
	if _, err := os.Stat(capture.path); !os.IsNotExist(err) {
		t.Fatalf("temp file not removed: %v", err)
	}
	entries, err := os.ReadDir(tempRoot)
	if err != nil || len(entries) != 0 {
		t.Fatalf("temp root not clean: %v %v", entries, err)
	}
}

func TestCloudCodeImportExistingAndImportFailure(t *testing.T) {
	pfxRaw := []byte("existing-pfx")
	content, _ := json.Marshal(map[string]string{"pfx": base64.StdEncoding.EncodeToString(pfxRaw)})
	key, err := cloudCodeKey("CODE1", []byte("salt"), 10)
	if err != nil {
		t.Fatal(err)
	}
	vaults, err := cloudAESEncrypt(key, content)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"flag": true,
			"data": map[string]any{
				"salt":       base64.StdEncoding.EncodeToString([]byte("salt")),
				"iterations": 10,
				"vaults":     base64.StdEncoding.EncodeToString(vaults),
			},
		})
	}))
	defer srv.Close()

	t.Run("exists", func(t *testing.T) {
		capture := &cloudApplyCapture{result: "already " + cloudExistsMarker, ok: true}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), capture.apply, t.TempDir())
		c := &Client{labels: cloudTestLabels()}
		r := c.cloudImport(Values{"type": "code", "url": srv.URL, "password": "CODE1"})
		if r.Error != "" || r.Message != "exists" || r.Detail != capture.result {
			t.Fatalf("result = %+v", r)
		}
		if capture.calls != 1 || capture.password != "" || !bytes.Equal(capture.raw, pfxRaw) {
			t.Fatalf("capture = %+v", capture)
		}
	})

	t.Run("apply-failure", func(t *testing.T) {
		capture := &cloudApplyCapture{result: "certutil failed", ok: false}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), capture.apply, t.TempDir())
		c := &Client{labels: cloudTestLabels()}
		_ = c.cloudExchange()
		r := c.cloudImport(Values{"type": "code", "url": srv.URL, "password": "CODE1"})
		if r.Error != "fail" || r.Detail != "certutil failed" || r.Message != "" {
			t.Fatalf("result = %+v", r)
		}
		if cloudGetExchange(c) == nil {
			t.Fatal("failed import cleared exchange key")
		}
	})
}

func TestCloudCodeImportErrors(t *testing.T) {
	t.Run("flag-false", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"flag":false,"text":"bad"}`))
		}))
		defer srv.Close()
		capture := &cloudApplyCapture{ok: true}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), capture.apply, t.TempDir())
		r := (&Client{labels: cloudTestLabels()}).cloudImport(Values{"type": "code", "url": srv.URL, "password": "x"})
		if r.Error != "bad-code" || capture.calls != 0 {
			t.Fatalf("result = %+v calls=%d", r, capture.calls)
		}
	})

	t.Run("http-status", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "boom", http.StatusInternalServerError)
		}))
		defer srv.Close()
		capture := &cloudApplyCapture{ok: true}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), capture.apply, t.TempDir())
		r := (&Client{labels: cloudTestLabels()}).cloudImport(Values{"type": "code", "url": srv.URL, "password": "x"})
		if r.Error != "bad-code" || capture.calls != 0 {
			t.Fatalf("result = %+v calls=%d", r, capture.calls)
		}
	})

	t.Run("redirect-not-followed", func(t *testing.T) {
		target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("redirect target was requested")
		}))
		defer target.Close()
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL, http.StatusFound)
		}))
		defer srv.Close()
		capture := &cloudApplyCapture{ok: true}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), capture.apply, t.TempDir())
		r := (&Client{labels: cloudTestLabels()}).cloudImport(Values{"type": "code", "url": srv.URL, "password": "x"})
		if r.Error != "bad-code" || capture.calls != 0 {
			t.Fatalf("result = %+v calls=%d", r, capture.calls)
		}
	})

	t.Run("invalid-json", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("not-json"))
		}))
		defer srv.Close()
		capture := &cloudApplyCapture{ok: true}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), capture.apply, t.TempDir())
		r := (&Client{labels: cloudTestLabels()}).cloudImport(Values{"type": "code", "url": srv.URL, "password": "x"})
		if r.Error != "net:JSONDecodeError" || capture.calls != 0 {
			t.Fatalf("result = %+v calls=%d", r, capture.calls)
		}
	})

	t.Run("non-object-json", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`[1,2,3]`))
		}))
		defer srv.Close()
		capture := &cloudApplyCapture{ok: true}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), capture.apply, t.TempDir())
		r := (&Client{labels: cloudTestLabels()}).cloudImport(Values{"type": "code", "url": srv.URL, "password": "x"})
		if r.Error != "bad-code" || capture.calls != 0 {
			t.Fatalf("result = %+v calls=%d", r, capture.calls)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(200 * time.Millisecond):
			}
		}))
		defer srv.Close()
		capture := &cloudApplyCapture{ok: true}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, 40*time.Millisecond), capture.apply, t.TempDir())
		r := (&Client{labels: cloudTestLabels()}).cloudImport(Values{"type": "code", "url": srv.URL, "password": "x"})
		if r.Error != "net:Timeout" || capture.calls != 0 {
			t.Fatalf("result = %+v calls=%d", r, capture.calls)
		}
	})

	t.Run("insecure-scheme", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
		}))
		defer srv.Close()
		capture := &cloudApplyCapture{ok: true}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), capture.apply, t.TempDir())
		insecure := strings.Replace(srv.URL, "https://", "http://", 1)
		r := (&Client{labels: cloudTestLabels()}).cloudImport(Values{"type": "code", "url": insecure, "password": "x"})
		if r.Error != "bad-code" || capture.calls != 0 || hits.Load() != 0 {
			t.Fatalf("result = %+v calls=%d hits=%d", r, capture.calls, hits.Load())
		}
	})

	t.Run("missing-password", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
		}))
		defer srv.Close()
		capture := &cloudApplyCapture{ok: true}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), capture.apply, t.TempDir())
		r := (&Client{labels: cloudTestLabels()}).cloudImport(Values{"type": "code", "url": srv.URL})
		if r.Error != "bad-code" || capture.calls != 0 || hits.Load() != 0 {
			t.Fatalf("result = %+v calls=%d hits=%d", r, capture.calls, hits.Load())
		}
	})

	t.Run("bad-vaults", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"flag": true,
				"data": map[string]any{
					"salt":       base64.StdEncoding.EncodeToString([]byte("salt")),
					"iterations": 10,
					"vaults":     "not-base64!",
				},
			})
		}))
		defer srv.Close()
		capture := &cloudApplyCapture{ok: true}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), capture.apply, t.TempDir())
		r := (&Client{labels: cloudTestLabels()}).cloudImport(Values{"type": "code", "url": srv.URL, "password": "x"})
		if r.Error != "bad-code" || capture.calls != 0 {
			t.Fatalf("result = %+v calls=%d", r, capture.calls)
		}
	})
}

func TestCloudExchangeRoundtripAndState(t *testing.T) {
	t.Run("missing-exchange", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
		}))
		defer srv.Close()
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), nil, t.TempDir())
		c := &Client{labels: cloudTestLabels()}
		r := c.cloudImport(Values{"type": "exchange", "url": srv.URL, "public": "abc"})
		if r.Error != "bad-data" || hits.Load() != 0 {
			t.Fatalf("result = %+v hits=%d", r, hits.Load())
		}
	})

	t.Run("roundtrip-retain-on-failure", func(t *testing.T) {
		pfxRaw := []byte("exchange-pfx-material")
		pfxPass := "exchange-secret"
		serverKey, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		var hits atomic.Int32
		var gotPubkey atomic.Value
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hit := hits.Add(1)
			body, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(body))
			pub := form.Get("pubkey")
			gotPubkey.Store(pub)
			if len(form) != 1 {
				t.Errorf("form = %v", form)
			}
			if hit == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"flag": true,
					"data": map[string]any{
						"pubkey": base64.StdEncoding.EncodeToString(serverKey.PublicKey().Bytes()),
						"vaults": "bad",
						"pfxkey": pfxPass,
					},
				})
				return
			}
			rawPub, err := base64.StdEncoding.DecodeString(pub)
			if err != nil {
				t.Errorf("pubkey base64: %v", err)
				http.Error(w, "bad", http.StatusBadRequest)
				return
			}
			clientPub, err := ecdh.X25519().NewPublicKey(rawPub)
			if err != nil {
				t.Errorf("client pubkey: %v", err)
				http.Error(w, "bad", http.StatusBadRequest)
				return
			}
			shared, err := serverKey.ECDH(clientPub)
			if err != nil {
				t.Errorf("ecdh: %v", err)
				http.Error(w, "bad", http.StatusBadRequest)
				return
			}
			vaults, err := cloudAESEncrypt(shared, pfxRaw)
			if err != nil {
				t.Errorf("encrypt: %v", err)
				http.Error(w, "bad", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"flag": true,
				"data": map[string]any{
					"pubkey": base64.StdEncoding.EncodeToString(serverKey.PublicKey().Bytes()),
					"vaults": base64.StdEncoding.EncodeToString(vaults),
					"pfxkey": pfxPass,
				},
			})
		}))
		defer srv.Close()

		capture := &cloudApplyCapture{result: "ok-text", ok: true}
		cloudReplaceGlobals(t, cloudTestHTTPClient(srv, time.Second), capture.apply, t.TempDir())
		c := &Client{labels: cloudTestLabels()}
		ex := c.cloudExchange()
		if ex.Error != "" || ex.Message != "" || ex.Detail != "" {
			t.Fatalf("exchange result = %+v", ex)
		}
		publicRaw, err := base64.StdEncoding.DecodeString(ex.Copy)
		if err != nil || len(publicRaw) != 32 {
			t.Fatalf("exchange copy = %q, %v", ex.Copy, err)
		}
		params := Values{"type": "exchange", "url": srv.URL, "public": ex.Copy}

		first := c.cloudImport(params)
		if first.Error != "bad-data" || capture.calls != 0 {
			t.Fatalf("first result = %+v calls=%d", first, capture.calls)
		}
		if cloudGetExchange(c) == nil {
			t.Fatal("failed exchange import dropped key")
		}
		if gotPubkey.Load() != ex.Copy {
			t.Fatalf("server got pubkey %v, want %q", gotPubkey.Load(), ex.Copy)
		}

		second := c.cloudImport(params)
		if second.Error != "" || second.Message != "done" || second.Detail != "ok-text" {
			t.Fatalf("second result = %+v", second)
		}
		if capture.calls != 1 || capture.password != pfxPass || capture.readErr != nil || !bytes.Equal(capture.raw, pfxRaw) {
			t.Fatalf("capture = %+v raw=%q err=%v", capture, capture.raw, capture.readErr)
		}
		if cloudGetExchange(c) != nil {
			t.Fatal("successful exchange import did not clear key")
		}
		third := c.cloudImport(params)
		if third.Error != "bad-data" || hits.Load() != 2 {
			t.Fatalf("third result = %+v hits=%d", third, hits.Load())
		}
	})
}

func TestCloudResultMappingAndCall(t *testing.T) {
	c := &Client{labels: cloudTestLabels()}
	r, ok := c.cloudCall("exchange", nil)
	if !ok || r.Error != "" || r.Copy == "" {
		t.Fatalf("cloudCall exchange = %+v, %v", r, ok)
	}
	if raw, err := base64.StdEncoding.DecodeString(r.Copy); err != nil || len(raw) != 32 {
		t.Fatalf("exchange Copy = %q, %v", r.Copy, err)
	}
	if r, ok = c.cloudCall("import", Values{"type": "code"}); !ok || r.Error != "bad-code" {
		t.Fatalf("cloudCall import code = %+v, %v", r, ok)
	}
	if r, ok = c.cloudCall("import", Values{"type": "exchange"}); !ok || r.Error != "bad-data" {
		t.Fatalf("cloudCall import exchange = %+v, %v", r, ok)
	}
	if _, ok = c.cloudCall("import", Values{"type": "pfx"}); ok {
		t.Fatal("cloudCall routed pfx")
	}
	if _, ok = c.cloudCall("csr", nil); ok {
		t.Fatal("cloudCall routed csr")
	}
	if r = c.cloudImport(Values{"type": "p7b"}); r.Error != "invalid" {
		t.Fatalf("invalid type result = %+v", r)
	}
}
