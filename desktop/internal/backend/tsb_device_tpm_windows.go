package backend

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

type tsbTPMIdentity struct {
	EK   string `json:"ek"`
	Info string `json:"info"`
}

const tsbTPMQuery = "$ErrorActionPreference='SilentlyContinue';" +
	"$ek=Get-TpmEndorsementKeyInfo -HashAlgorithm Sha256;" +
	"if($ek -and $ek.PublicKey -and $ek.PublicKey.RawData -and $ek.PublicKey.RawData.Length -gt 0){" +
	"$sha=[System.Security.Cryptography.SHA256]::Create().ComputeHash([byte[]]$ek.PublicKey.RawData);" +
	"Write-Output ('EK=' + [System.BitConverter]::ToString($sha).Replace('-',''))}" +
	"elseif($ek -and $ek.PublicKeyHash -and $ek.PublicKeyHash.Length -gt 0){" +
	"Write-Output ('EK=' + [System.BitConverter]::ToString([byte[]]$ek.PublicKeyHash).Replace('-',''))};" +
	"if($ek -and $ek.ManufacturerCertificates -and $ek.ManufacturerCertificates.Count -gt 0){" +
	"$c=$ek.ManufacturerCertificates[0];" +
	"Write-Output ('INFO=' + $c.Subject + ' | ' + $c.Thumbprint)}"

func (e *tsbEngine) tpmIdentity() tsbTPMIdentity {
	if e != nil && e.tpmIdentityFn != nil {
		return e.tpmIdentityFn()
	}
	identity := tsbTPMIdentity{}
	_, output := e.run(120*time.Second, "powershell", "-NoProfile", "-NonInteractive", "-Command", tsbTPMQuery)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if strings.HasPrefix(line, "EK=") {
			identity.EK = strings.TrimSpace(line[3:])
		} else if strings.HasPrefix(line, "INFO=") {
			identity.Info = strings.TrimSpace(line[5:])
		}
	}
	return identity
}

func (e *tsbEngine) checkTPM(saved tsbTPMIdentity) (string, string) {
	savedEK := strings.ToLower(strings.TrimSpace(saved.EK))
	if savedEK == "" {
		return "unknown", "备份里没有 TPM 指纹（备份时读取失败，或旧版备份无法校验）"
	}
	now := e.tpmIdentity()
	if now.EK == "" {
		return "unknown", "本机 TPM 指纹读取失败（需要管理员权限）"
	}
	if strings.ToLower(now.EK) != savedEK {
		savedInfo := saved.Info
		if savedInfo == "" {
			savedInfo = "型号未知"
		}
		nowInfo := now.Info
		if nowInfo == "" {
			nowInfo = "型号未知"
		}
		return "mismatch", fmt.Sprintf("备份来自其它 TPM：%s；本机 TPM：%s", savedInfo, nowInfo)
	}
	nowInfo := now.Info
	if nowInfo == "" {
		nowInfo = "型号未知"
	}
	return "match", fmt.Sprintf("TPM 指纹一致（%s）", nowInfo)
}

func tsbClassifyKeyError(hresult, message string) string {
	hr := strings.ToUpper(hresult)
	if strings.Contains(hr, "80090016") || strings.Contains(hr, "8009000D") {
		return "missing"
	}
	text := strings.ToLower(hr + " " + message)
	for _, token := range []string{"keyset", "密钥集", "cannot find the file", "找不到"} {
		if strings.Contains(text, strings.ToLower(token)) {
			return "missing"
		}
	}
	return "unknown"
}

func (e *tsbEngine) cngOpenKey(guid string) (string, string) {
	script := fmt.Sprintf("$ErrorActionPreference='Stop';"+
		"try{"+
		"$p=New-Object System.Security.Cryptography.CngProvider('%s');"+
		"$k=[System.Security.Cryptography.CngKey]::Open('%s',$p,"+
		"[System.Security.Cryptography.CngKeyOpenOptions]::MachineKey);"+
		"$k.Dispose();Write-Output 'KEY=exists'"+
		"}catch{"+
		"$ex=$_.Exception; while($ex.InnerException){$ex=$ex.InnerException};"+
		"$h='{0:X8}' -f ($ex.HResult -band 0xFFFFFFFF);"+
		"Write-Output ('KEY=error hr=0x'+$h+' msg='+$ex.Message)"+
		"}", tsbPCPName, guid)
	code, output := e.run(90*time.Second, "powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	var parts []string
	for _, line := range strings.Split(output, "\n") {
		if t := strings.TrimSpace(strings.TrimSuffix(line, "\r")); t != "" {
			parts = append(parts, t)
		}
	}
	detail := strings.Join(parts, " ")
	if strings.Contains(detail, "KEY=exists") {
		return "exists", "能以该 GUID 为名直接打开 TPM 密钥"
	}
	if strings.Contains(detail, "KEY=error") {
		rest := strings.TrimSpace(detail[strings.Index(detail, "KEY=error")+len("KEY=error"):])
		hr, msg, _ := strings.Cut(rest, "msg=")
		state := tsbClassifyKeyError(hr, msg)
		return state, strings.TrimSpace(hr) + " " + strings.TrimSpace(msg)
	}
	if detail == "" {
		detail = fmt.Sprintf("PowerShell 调用失败(%d)", code)
	}
	return "unknown", detail
}

var tsbGUIDLine = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (e *tsbEngine) tpmKeyNames() ([]string, string) {
	code, output := e.run(120*time.Second, "certutil", "-csp", tsbPCPName, "-key")
	if code != 0 && output == "" {
		return nil, output
	}
	return tsbParseCertutilKeyNames(output), output
}

func (e *tsbEngine) tpmKeyReport(guid string) (string, string) {
	if e != nil && e.tpmKeyReportFn != nil {
		return e.tpmKeyReportFn(guid)
	}
	guid = strings.TrimSpace(guid)
	if guid == "" {
		return "unknown", "备份里没有 store GUID，跳过 TPM 密钥探测"
	}
	state, detail := e.cngOpenKey(guid)
	if state == "exists" {
		return "exists", "已能以该 GUID 为名直接打开 TPM 密钥"
	}
	names, _ := e.tpmKeyNames()
	if len(names) > 0 {
		norm := strings.ToLower(strings.ReplaceAll(guid, "-", ""))
		for _, name := range names {
			if strings.ToLower(strings.ReplaceAll(name, "-", "")) == norm {
				return "exists", "TPM 机器级密钥列表里找到该 GUID"
			}
		}
	}
	return "unknown", fmt.Sprintf("无法由软件判定（TPM 密钥的作用域/命名与 store GUID 不一致）: %s；要确认私钥是否可用，请用 PIN 做一次签名验证", detail)
}

func (e *tsbEngine) tpmKeyState(guid string) string {
	state, _ := e.tpmKeyReport(guid)
	return state
}

func tsbParseCertutilKeyNames(output string) []string {
	var names []string
	for _, line := range strings.Split(output, "\n") {
		text := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if text == "" || strings.HasSuffix(text, ":") {
			continue
		}
		compact := strings.ReplaceAll(text, " ", "")
		if tsbGUIDLine.MatchString(compact) {
			names = append(names, compact)
		}
	}
	return names
}
