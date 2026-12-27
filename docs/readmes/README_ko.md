<div align="center">

# TPM 가상 스마트카드 관리자

_Windows에서 TPM 가상 스마트카드, 인증서, FIDO2 패스키, SSH2 인증을 관리하는 GUI 도구_

<img src="../public/images/screenshots/cards.png" width="760" alt="TPM 가상 스마트카드 관리자 - 카드 관리">

TPM 기반 가상 스마트카드는 물리 카드에 가까운 강도를 제공합니다. 개인 키는 TPM으로 보호되며 평문으로 내보내지지 않습니다

로컬에서 키와 CSR을 생성하거나 클라우드에서 인증서를 안전하게 배포할 수 있어, YubiKey·ePass 같은 물리 카드의 PIV 용도를 대체할 수 있습니다

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-시스템-요구-사항)

🌐 [온라인 문서](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [아키텍처](../architecture.md) · 💾 [백업/복원 설계](../design-backup-restore.md) · 🛠️ [문제 해결](../troubleshooting.md) · 🔐 [보안 모델](../security.md)

[English](README_en.md) | [简体中文](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/README.md) | [繁體中文](README_zh-Hant.md) | [日本語](README_ja.md) | 한국어<br>[Deutsch](README_de.md) | [Français](README_fr.md) | [Italiano](README_it.md) | [Português](README_pt.md) | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## 🖼️ 스크린샷

| 카드 관리(목록 보기) | 인증서 관리 |
|---|---|
| <img src="../public/images/screenshots/cards.png" width="420" alt="카드 관리"> | <img src="../public/images/screenshots/certificates.png" width="420" alt="인증서 관리"> |
| **인증서 상세** | **FIDO2 패스키** |
| <img src="../public/images/screenshots/certificates-detail.png" width="420" alt="인증서 상세"> | <img src="../public/images/screenshots/fido.png" width="420" alt="FIDO2 패스키"> |
| **SSH2 관리** | **시스템 설정** |
| <img src="../public/images/screenshots/ssh2.png" width="420" alt="SSH2 관리"> | <img src="../public/images/screenshots/settings.png" width="420" alt="시스템 설정"> |
| **시작 설정** | **소프트웨어 정보** |
| <img src="../public/images/screenshots/settings-startup.png" width="420" alt="시작 설정"> | <img src="../public/images/screenshots/about.png" width="420" alt="소프트웨어 정보"> |
| **SSH 로그인 설정** | **FIDO 환경 설정** |
| <img src="../public/images/screenshots/settings-ssh.png" width="420" alt="SSH 로그인 설정"> | <img src="../public/images/screenshots/settings-fido.png" width="420" alt="FIDO 환경 설정"> |

다크 테마 예시:

<img src="../public/images/screenshots/dark.png" width="760" alt="다크 테마">

---

## ✨ 기능

### 카드와 인증서

* **가상 / 물리 스마트카드 관리**: 카드 생성·삭제, PIN 변경·재설정(PUK와 관리 키), 카드 상세와 전체 필드 복사, 상태 및 PIN 정책 칩; 기본은 목록 보기이며 카드 보기로 전환 가능(설정 기억), 카드 항목과 카드 보기에 **"인증서 N"** 및 **"자격 증명 N"**(FIDO 자격 증명 수) 배지 표시, 카드 상세에 FIDO 자격 증명 수와 **"이 카드의 자격 증명 지우기"** 버튼(0개일 때 비활성, FIDO 자격 증명 상세에는 단건 삭제만 유지); TSB 전체 카드 백업과 복원(복원 버튼은 카드 도구 모음)
* **인증서 관리**: 인증서 목록과 상세, 만료 빨강·주황·초록 배지, 키 / 다이제스트 / 서명 알고리즘 표시, 인증서 용도 해석, 전체 필드 복사, CSR 생성(CSR / 자가 서명), 인증서 내보내기, Windows 인증서 뷰어 열기, PFX / P7B 인증서 가져오기
* **안전한 클라우드 배포**: 로컬에서 키 + CSR을 생성해 서명하거나, 클라우드에서 개인 키 / 인증서를 안전하게 배포(수령 코드 PBKDF2-HMAC-SHA256 파생 + AES-256-CBC, 또는 X25519 키 교환 + AES-256-CBC)

### FIDO2와 SSH2

* **FIDO2 패스키**: Windows 보안의 기본 PIN 인증을 직접 사용(사용자 지정 PIN 입력란 없음), 자격 증명 관리 / 단건 삭제(전체 지우기 입구는 카드 상세), 카드 선택 + PIN 등록 창, FIDO 자격 증명 페이지 자동 새로 고침, FIDO 환경 상태와 관리, 드라이버 상태 감지
* **SSH2 관리**: 등록 가능한 인증서 목록, 스마트카드별 필터, 등록된 SSH 서비스 활성화 스위치, 공개 키 복사, 시스템 인증서 표시, SSH 설정 / 다시 불러오기; SSH 로그인 설정 페이지는 상태 배지 + 지표 카드(인증서 / 사용 가능한 키) + 복사 가능한 Git ssh 및 authorized_keys 정보 행 + 그룹 작업 버튼 + 짧은 설명이 있는 스위치 카드로 구성; 기본 프로그램에 SSH 에이전트(OpenSSH 명명된 파이프) 내장, x64 패키지에는 Pageant 호환 등을 위한 선택적 `resources/SSHCardAgent.exe`도 포함

### 설정과 사용성

* **언어와 외관**: 11개 언어(简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español), 라이트 / 다크 / 투명 모드, 시스템 기본 / Sarasa Gothic SC / Maple Mono CN 글꼴(기본값은 시스템 따르기)
* **시작 설정**: Windows 서비스 방식 자동 시작(로그온 세션에서 시작, UAC 없음), WinSSH 에이전트 자동 시작, **"FIDO 서비스 자동 시작"** 스위치 추가(기본 꺼짐, 켜면 최고 권한 로그온 예약 작업 `TPMSmartCardFido`가 내장 FIDO 런타임을 시작하고 USB/IP 가상 장치를 등록하며 UAC 불필요; 끄면 작업을 정리하고 서비스를 중지), OpenSC 설치와 현지화
* **시스템 설정**: SSH 로그인, TPM 상태, FIDO 환경(상태 배지 + 서비스 / 드라이버 / 장치 측 / 자동 시작 4개 지표 카드 + 작업 버튼 그룹 + 로그 복사 + 옵션 카드 + 접을 수 있는 문제 해결), 소프트웨어 정보(왼쪽 정렬 로고 / 버전 / 작성자 / 핵심 기능 / 홈페이지 / 오픈 소스 라이선스 뷰어: 라이선스 제목 가운데 정렬, `===== TPMSmartCard =====` 제목 제거)
* **UI 경험**: 카드 / 인증서 / FIDO / SSH2 네 페이지 모두 목록·카드 보기 전환과 설정 기억(기본 목록); 시작 시 전체 페이지 로딩 상태; 엄격한 단일 인스턴스; 관리자 권한 실행; 기본 창 1600×960; 라이트 / 다크 / 투명 테마; 사이드바 접기 / 펼치기 정상 동작 및 내비게이션 항목 호버 상세 표시 제거; 메시지는 오른쪽 아래의 복사 가능한 플로팅 토스트 알림으로 표시(짧은 메시지는 5초 후 자동 사라지고 호버 시 일시 정지, 경고 / 오류 / 긴 메시지는 유지되며 각 알림에 복사와 닫기 버튼); 카드 삭제 / 자격 증명 지우기 / TSB 복원 / PIN / SSH 등의 경고·확인 대화 상자는 "경고 아이콘 + 제목 + 요점 목록 + 확인 체크박스" 구조로 통일; FIDO 자격 증명 페이지 자동 새로 고침

### 백업과 복원

* **카드 전체 백업**: 카드를 `.tsb` 하나로 패키징(카드 데이터 + 장치 레지스트리 + TPM 키 인덱스 + 장치 속성 + DPAPI 평문)
* **동일 TPM 복원**: 백업은 **같은 TPM**에서만 복원할 수 있습니다(해당 PC에서 OS를 재설치한 경우 가능, **다른 PC는 불가**, **카드를 삭제한 뒤에도 복원 불가**)
* **복원 진단**: 복원 후 장치 노드 / PC/SC 리더 / DPAPI 3계층 상태를 판정하고 실행 가능한 결론과 로그를 제공합니다

---

## 🚀 빠른 시작

1. [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases)에서 해당 패키지를 내려받습니다:
   * x64 설치 관리자: `TPMSmartCard-v<버전>-winnt-x64-setup.exe`(롤링 프리릴리스: `TPMSmartCard-beta-winnt-x64-setup.exe`)
   * x64 포터블 zip: `TPMSmartCard-v<버전>-winnt-x64-green.zip`(또는 `TPMSmartCard-beta-winnt-x64-green.zip`)
   * arm64 패키지: `TPMSmartCard-v<버전>-winnt-arm64-setup.exe` / `TPMSmartCard-v<버전>-winnt-arm64-green.zip`
2. 설치 관리자는 마법사를 따라 설치합니다(OpenSC, SSH 에이전트, FIDO2 구성 요소, 서비스 방식 자동 시작을 선택할 수 있으며 나중에 「설정 → 시작 설정」에서 켤 수 있음). 포터블 zip은 쓰기 가능한 폴더에 압축을 풀고 `SmartCardAPP.exe`를 실행하며, **관리자 권한으로 시작하기 위해 UAC를 허용**해야 합니다.
3. 프로그램은 관리자 권한과 **엄격한 단일 인스턴스**로 실행됩니다. 「카드」 페이지에서 카드 생성 → 「인증서」 페이지에서 인증서 가져오기 또는 생성 → (선택) 「FIDO」「SSH2」 페이지에서 패스키와 SSH 로그인 관리;
4. 백업: 카드 페이지에서 카드를 선택해 백업하면 `.tsb` 생성; 복원: `.tsb`를 선택해 복원;
5. 언어, 테마, 자동 시작(프로그램 / WinSSH 에이전트 / FIDO 서비스), OpenSC, SSH, TPM / FIDO 환경, 소프트웨어 정보는 모두 「설정」 페이지에 있습니다.

> [!IMPORTANT]
> **가상 스마트카드 생성 / 삭제는 원격 데스크톱(터미널 서비스) 세션에서 할 수 없습니다**. Windows가 `0x800704d3`으로 거부합니다.
>
> 로컬 콘솔에서 작업하거나 `mstsc /admin`으로 콘솔 세션에 연결하세요.

> [!TIP]
> 카드 읽기에 필요한 [OpenSC](https://github.com/OpenSC/OpenSC/releases) 도구는 **앱에 포함되어 있습니다**(프로그램 폴더의 `resources/OpenSC`).
> 별도 설치가 필요하지 않습니다. 설치 관리자의 시스템 전역 OpenSC 구성 요소는 선택 사항이며 다른 소프트웨어(PKCS#11 클라이언트, 물리 카드 미니드라이버 등) 전용입니다.

---

## 🧩 시스템 요구 사항

| 항목 | 요구 사항 |
|---|---|
| 운영 체제 | **Windows 10 1703(Build 15063) 이상 x64** 또는 **Windows 11 ARM64**(네이티브 arm64 패키지, **카드 생성 등에는 관리자 권한 필요**) |
| 하드웨어 | TPM 1.2 / 2.0 이상 |
| 시스템 구성 요소 | `tpmvscmgr`, `certutil`(Windows 기본 포함) |
| 패키지 구성 | 루트의 `SmartCardAPP.exe` + `resources/`(OpenSC, Config, Import, x64용 Fido와 SSHCardAgent.exe) + `licenses/`; 기본 프로그램에 SSH 에이전트와 FIDO 환경 관리 내장, 설치 관리자에서 서비스 방식 자동 시작(`SmartCardAPP.exe --service`) 설정 가능 |

> Windows 7 / 8 / 8.1 및 x86(32비트)은 더 이상 지원하지 않으며, Python 동결 빌드와 `-compat` 호환 패키지도 제거되었습니다.

---

## 🏗️ 기술 구성

| 항목 | 내용 |
|---|---|
| 언어 / 런타임 | **Go 1.27.5+**, 단일 순수 Go 데스크톱 앱(`CGO_ENABLED=0`); UI는 **nsgo v0.7.0** |
| UI | nsgo 네이티브 GUI(레이아웃·테마·문구는 `resources/Config/*.json`과 `resources/Config/locales/*.json`으로 구동) |
| 카드 조작 | `tpmvscmgr` + OpenSC + Go 네이티브 PnP / SetupAPI / DPAPI / 암호 구현 |
| 백업과 복원 | Go 네이티브 `.tsb`(zip) 패키징·복원과 DPAPI 암복호화 / 토큰 가장(`desktop/internal/backend/tsb_*.go`) |
| 패키징 | 단일 진입점 `desktop/package.go`(`artifacts/package/win-x64` 출력, arm64는 `artifacts/package/win-arm64`) + Inno Setup 6.5+ 설치 관리자 |
| 다국어 | `resources/Config/locales/*.json` + `resources/Config/desktop.json`, 11개 언어 |

> 이 저장소는 Python에 의존하지 않는 순수 Go 단일 프로세스 구현입니다. 구 Python 코드, 테스트, 빌드 스크립트, 의존성 목록은 모두 제거되었으며 릴리스 산출물에는 Python 런타임이나 `*.py` 파일이 포함되지 않습니다.

---

## 🛠️ 개발과 빌드

요구 사항: Windows의 Go **1.27.5+**. 패키저는 출력 디렉터리가 **아직 존재하지 않아야** 합니다(재빌드 전에 이전 디렉터리를 삭제).

```powershell
# 1. 순수 Go 패키지 생성(유일한 패키징 진입점; desktop 디렉터리에서 실행)
cd desktop
$env:TPMSMART_VERSION = "2.1"   # 선택: 두 단계 버전(2.1 / v2.1 등). 생략 시 2.0
go run package.go -out ../artifacts/package/win-x64   # 선택: -arch amd64|arm64(arm64는 ../artifacts/package/win-arm64)
cd ..

# 2. (선택) Inno Setup 설치 관리자 빌드(Inno Setup 6.5+ 필요)
powershell -File scripts\Build-Installer.ps1
```

버전은 항상 두 단계 숫자 `X.Y`이며 Git 태그에는 `v`가 붙습니다(예: `v2.1`). `desktop/package.go`는 세 단계 버전을 거부합니다.

산출물 내용: 루트의 `SmartCardAPP.exe`, `resources/`의 `Config/`, `OpenSC/`, 아키텍처별 `Import/`(`TPMImport.exe` 포함), x64 전용 `resources/Fido/`(`fido-go.exe` + `usbip/`, `src/` 제외)와 `SSHCardAgent.exe`, `licenses/`의 `LICENSE`, `nsgo-LICENSE.txt`, `nsgo-NOTICE.txt`, `lucide-LICENSE.txt`. arm64 패키지는 `SSHCardAgent.exe`와 `resources/Fido/` 런타임을 생략합니다.

설치 관리자 기본 산출물은 `TPMSmartCard-v<버전>-winnt-x64-setup.exe`, 롤링 프리릴리스는 `TPMSmartCard-beta-winnt-x64-setup.exe`이며 arm64는 `winnt-arm64`입니다. 기본 실행 파일 매니페스트는 관리자 권한(`requireAdministrator`)을 요구하고 `--service`는 서비스 방식 자동 시작에 사용됩니다.

* 개발 상세(실행 방법, 패키징, 서명, CI, 실기 디버깅): [개발 가이드](../dev-guide.md)
* 코드 구조와 모듈 역할: [아키텍처](../architecture.md)

---

## 💾 백업과 복원

사용 가능한 TPM 가상 스마트카드는 **다섯 부분**으로 구성되며, `.tsb`는 이 모두를 담습니다:

| 구성 요소 | 내용 | 누락 시 결과 |
|---|---|---|
| 카드 데이터 폴더 | `Tpm\<store GUID>\`(카드 파일 시스템과 키 / PIN 매핑) | 카드에 내용이 없음 |
| 장치 레지스트리 | `ROOT\SMARTCARDREADER\<인스턴스>` 등 | 장치 노드를 만들 수 없음 |
| TPM 키 인덱스 | `*.PCPKEY`(후보 폴더 3개) | 드라이버가 카드 키를 찾지 못함 |
| 장치 속성 | 카드 이름, 카드 GUID, store 바인딩(ACL 보호, 레지스트리 내보내기로는 읽을 수 없음) | 리더가 PC/SC에 게시되지 않음 |
| DPAPI 평문 | `keymaps` / `pinmaps` / `pinpolicy` / `blobs\*`의 평문(복원 시 대상 PC에서 다시 암호화) | 인증서와 개인 키가 표시되지 않음 |

> [!WARNING]
> 위 표의 마지막 항목을 포함하므로 **`.tsb`는 카드 키 자료와 동일합니다**: 오프라인으로 안전하게 보관하고 버전 관리, 클라우드 드라이브, 채팅 도구에 넣지 마세요.
>
> 복원 시 도구가 대상 PC의 DPAPI로 다시 암호화해 기록합니다. 카드 이름, PIN, PUK, 관리 키도 함께 보관하세요.

그 밖의 안내:

* **전제 조건**: **같은 TPM**이어야 하며(해당 PC에서 OS 재설치 시 가능, 다른 PC나 다른 TPM은 불가)
* 카드를 삭제하면 TPM 내 영구 키도 지워지므로 **백업이 있어도 복원할 수 없습니다**;
* 복원 후 카드가 리더 목록에 나타나려면 **장치(드라이버) 재시작 또는 시스템 재부팅이 필요할 수 있습니다**;

---

## ❓ 자주 묻는 질문

> **Q: 원격 데스크톱에서 카드 생성이 실패하고 `0x800704d3`이 반환되는 이유는?**
>
> A: Windows는 터미널 서비스 세션에서 가상 스마트카드 생성 / 삭제를 금지합니다. 로컬 콘솔에서 작업하거나 `mstsc /admin`으로 연결하세요.
>
> **Q: 다른 PC에서 복원할 수 있나요?**
>
> A: **불가능합니다.** 백업은 **같은 TPM**에만 적용됩니다(해당 PC에서 OS 재설치 시 가능, 다른 PC나 다른 TPM은 불가). 또한 **삭제된 카드는 복원할 수 없습니다**(삭제 시 TPM 내 영구 키도 지워집니다). 복원 후 카드가 나타나지 않으면 장치 또는 시스템을 재시작한 뒤 확인하세요.
>
> **Q: 복원 후 카드가 나타나지 않으면 어떻게 하나요?**
>
> A: **먼저 재시작하세요**: 복원한 카드는 **장치(드라이버) 또는 시스템을 다시 시작**해야 리더 목록에 나타날 수 있습니다. 그래도 나타나지 않으면 복원 로그의 3계층 판정(장치 노드 / 리더 / DPAPI)을 확인하세요. 대개 「구버전으로 만든 백업」 또는 카드 식별 속성 누락이 원인입니다.
>
> **Q: 복원 후 리더가 나타나지 않거나 인증서가 보이지 않습니다.**
>
> A: 먼저 복원 로그의 3계층 판정(장치 노드 / 리더 / DPAPI)을 확인하세요. 대개 「구버전으로 만든 백업」 또는 카드 식별 속성 누락이 원인입니다. [문제 해결 안내](../troubleshooting.md)를 따라 확인하거나 로그를 이슈에 첨부해 주세요.
>
> **Q: 네트워크 연결이 필요한가요?**
>
> A: 「클라우드 인증서 배포」와 「업데이트 확인」 외에는 모두 오프라인으로 사용할 수 있습니다.
>
> **Q: 인증서 체인에서 `CERT_E_CHAINING`이 보고됩니다.**
>
> A: 발급한 중간 CA가 이 PC에 설치되어 있지 않습니다. 「신뢰할 수 있는 루트 / 중간 인증서」로 가져오세요.

---

## 🤝 지원

* 🐛 **버그 / 기능 요청**: [Issues](https://github.com/PIKACHUIM/TPMSmartCard/issues)에 등록해 주세요(`%APPDATA%\TPMSmartCard\logs\`의 로그를 첨부하면 좋습니다)
* 💬 **사용 문의**: Issues에서도 환영합니다

---

## 📄 라이선스

이 프로젝트는 **GPL-3.0** 라이선스로 공개되어 있습니다. 자세한 내용은 [LICENSE](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE)를 참고하세요.

## 🙏 참고한 프로젝트

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) — 오픈 소스 스마트카드 도구와 미들웨어
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. [buptczq/WinCryptSSHAgent](https://github.com/buptczq/WinCryptSSHAgent) — 내장 SSH 에이전트(Go 구현)의 참고
