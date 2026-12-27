package winmanifest

import "fmt"

// template 是主程序 SmartCardAPP.exe 的 Windows 应用清单模板。
// 主程序需要管理员权限（建卡/删卡、系统目录、DPAPI、开机自启服务管理），
// 正常启动时由 Windows 直接请求提升；以 --service 由 SCM 启动时不受清单影响。
const template = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="TPMSmartCard.Desktop" version="%s" processorArchitecture="*"/>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges>
    <requestedExecutionLevel level="requireAdministrator" uiAccess="false"/>
  </requestedPrivileges></security></trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application>
    <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
  </application></compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
    <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
    <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2,PerMonitor</dpiAwareness>
  </windowsSettings></application>
</assembly>`

// Render 生成写入 RT_MANIFEST 清单资源的 UTF-8 XML。
func Render(version4 string) []byte {
	return []byte(fmt.Sprintf(template, version4))
}
