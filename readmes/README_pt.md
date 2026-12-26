<div align="center">

# Gerenciador de Cartões Inteligentes Virtuais TPM

_Uma ferramenta gráfica para criar e gerenciar cartões inteligentes virtuais TPM no Windows_

<img src="../Images/20261016-184916.png" width="760" alt="Gerenciador de Cartões Inteligentes Virtuais TPM">



Cartões inteligentes virtuais baseados em TPM oferecem segurança próxima à dos cartões físicos: a chave privada é protegida pelo TPM e nunca é exportada em texto claro

Permite gerar chaves e CSR localmente ou distribuir certificados com segurança pela nuvem, substituindo as necessidades PIV de cartões físicos como YubiKey e ePass


[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](../LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-requisitos)

🌐 [Documentação online](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [Arquitetura](../docs/architecture.md) · 💾 [Design de backup e restauração](../docs/design-backup-restore.md) · 🛠️ [Solução de problemas](../docs/troubleshooting.md) · 🔐 [Modelo de segurança](../docs/security.md)

[English](README_en.md) | [简体中文](../README.md) | [繁體中文](README_zh-Hant.md) | [日本語](README_ja.md) | [한국어](README_ko.md)<br>[Deutsch](README_de.md) | [Français](README_fr.md) | [Italiano](README_it.md) | Português | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## ✨ Recursos

### Cartões e credenciais

* **Cartões inteligentes virtuais**: criar e excluir cartões; alterar ou redefinir PIN, PUK e chave de administração
* **Certificados e chaves**: importar, excluir e consultar certificados X.509 e objetos de chave no cartão; ver a cadeia de certificação e os usos da chave
* **Geração e distribuição**: gerar chave + CSR localmente e assinar, ou receber certificados com segurança pela nuvem (acordo de chaves X25519 + criptografia AES)

### Backup e restauração

* **Backup completo do cartão**: empacota um cartão em um `.tsb` (dados do cartão + registro do dispositivo + índice de chaves TPM + propriedades do dispositivo + texto claro DPAPI)
* **Restauração no mesmo TPM**: um backup só pode ser restaurado no **mesmo TPM** (reinstalar o Windows nessa máquina: sim; **outra máquina / outro TPM: não**, e **um cartão excluído não pode ser restaurado**)
* Os dados DPAPI são descriptografados no backup e recriptografados com a chave mestra local na restauração (veja o [design de backup e restauração](../docs/design-backup-restore.md))
* **Diagnóstico da restauração**: após restaurar, a ferramenta avalia as três camadas (nó do dispositivo / leitor PC-SC / DPAPI) e apresenta uma conclusão acionável com logs

### Cenários e ferramentas

* **Login SSH2**: agente SSH integrado (pipe nomeado do OpenSSH) que usa a chave privada do cartão para acessar servidores remotos; os pacotes x64 incluem ainda `resources/SSHCardAgent.exe` como opção
* **Ferramentas de ambiente**: instalar / iniciar o OpenSC e o agente SSH, consultar o estado do TPM, exportar certificados e chaves públicas
* **Interface multilíngue**: 11 idiomas (简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español)

---

## 🚀 Início rápido

1. Baixe o `TPMSmartCard-*-setup.exe` (ou o zip portátil) em [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases) e instale;
2. **Execute como administrador** (registrar dispositivos de cartão e ler/gravar pastas do sistema exigem privilégios de administrador);
3. Em «Gerenciamento de cartões» crie um cartão → importe ou gere um certificado → (opcional) em «Configurações do sistema» instale e inicie o agente SSH;
4. Backup: selecione um cartão → Backup para obter um `.tsb`; Restaurar: selecione um `.tsb` → Restaurar.

> [!IMPORTANT]
> **Criar / excluir cartões inteligentes virtuais não pode ser feito em uma sessão de Área de Trabalho Remota (Serviços de Terminal)**; o Windows recusa com `0x800704d3`.
>
> Use o console local ou conecte-se com `mstsc /admin`.

> [!TIP]
> As ferramentas [OpenSC](https://github.com/OpenSC/OpenSC/releases) necessárias para ler cartões **acompanham o aplicativo** (a pasta `resources/OpenSC` ao lado do programa),
> portanto não é preciso instalá-las separadamente; o componente OpenSC para todo o sistema presente no instalador é opcional e beneficia apenas outros softwares (clientes PKCS#11, minidrivers de cartões físicos etc.).

---

## 🧩 Requisitos

| Item | Requisito |
|---|---|
| Sistema | **Windows 10 1703 (Build 15063) ou superior x64** ou **Windows 11 ARM64** (pacote arm64 nativo; **privilégios de administrador necessários para operações no cartão**) |
| Hardware | TPM 1.2 / 2.0 ou superior |
| Componentes do sistema | `tpmvscmgr`, `certutil` (incluídos no Windows) |
| Componentes incluídos | Em `resources/`: ferramentas OpenSC, `Import` (ferramenta .NET de importação de certificados com `TPMImport.exe`) e `Config`; o agente SSH é integrado ao programa principal; os pacotes x64 incluem ainda `resources/SSHCardAgent.exe` e o runtime `resources/Fido/` (`fido-go.exe`, `usbip/`); arquivos de licença em `licenses/` |

> Windows 7 / 8 / 8.1 e x86 (32 bits) não são mais suportados; as builds congeladas de Python e o pacote de compatibilidade `-compat` também foram removidos.

---

## 🏗️ Arquitetura

| Aspecto | Valor |
|---|---|
| Linguagem / runtime | **Go 1.27.5+**, um único aplicativo desktop em Go puro (`CGO_ENABLED=0`); interface com **nsgo v0.7.0** |
| Interface | GUI nativa nsgo (layouts, temas e textos definidos por `resources/Config/*.json` e `resources/Config/locales/*.json`) |
| Operações no cartão | `tpmvscmgr` + OpenSC + implementação nativa em Go de PnP / SetupAPI / DPAPI / criptografia |
| Backup e restauração | empacotamento e restauração `.tsb` (zip) nativos em Go, com criptografia DPAPI e representação de token (`desktop/internal/backend/tsb_*.go`) |
| Empacotamento | ponto de entrada único `desktop/package.go` (saída `build/package/win-x64`, arm64: `build/package/win-arm64`) + instalador Inno Setup 6.5+ |
| Idiomas | `resources/Config/locales/*.json` + `resources/Config/desktop.json`, 11 idiomas |

> Este repositório é uma implementação Go puro de processo único sem dependência de Python: todo o código Python antigo, testes, scripts de build e listas de dependências foram removidos; os pacotes de lançamento não contêm runtime Python nem arquivos `*.py`.

---

## 🛠️ Desenvolvimento e compilação

Requisitos: Go **1.27.5+** no Windows. O empacotador exige que a pasta de saída **ainda não exista** (exclua a antiga antes de recompilar).

```powershell
# 1. Gerar o pacote em Go puro (único ponto de entrada de empacotamento; execute dentro de desktop/)
cd desktop
$env:TPMSMART_VERSION = "2.1"   # opcional: versão de dois segmentos, ex. 2.1 / v2.1; padrão 2.0
go run package.go -out ../build/package/win-x64   # opcional: -arch amd64|arm64
cd ..

# 2. (Opcional) Compilar o instalador Inno Setup (requer Inno Setup 6.5+)
powershell -File Builds\Build-Installer.ps1
```

Conteúdo do pacote: `SmartCardAPP.exe` na raiz; em `resources/`: `Config/`, `OpenSC/`, `Import/` conforme a arquitetura (com `TPMImport.exe`), `Fido/` somente x64 (`fido-go.exe` + `usbip/`, sem `src/`) e `SSHCardAgent.exe`; em `licenses/`: `LICENSE`, `nsgo-LICENSE.txt`, `nsgo-NOTICE.txt`, `lucide-LICENSE.txt`. Pacotes arm64 omitem `SSHCardAgent.exe` e o runtime `Fido/`.

* Guia completo de desenvolvimento (execução, empacotamento, assinatura, CI, depuração em máquina real): [guia de desenvolvimento](../docs/dev-guide.md)
* Estrutura do código e responsabilidades dos módulos: [arquitetura](../docs/architecture.md)

---

## 💾 Backup e restauração

Um cartão inteligente virtual TPM utilizável é composto por **cinco partes**, e o `.tsb` inclui todas elas:

| Parte | Conteúdo | Se faltar |
|---|---|---|
| Pasta de dados do cartão | `Tpm\<store GUID>\` (sistema de arquivos do cartão e mapas de chaves / PIN) | O cartão não tem conteúdo |
| Registro do dispositivo | `ROOT\SMARTCARDREADER\<instância>` e chaves relacionadas | O nó do dispositivo não pode ser criado |
| Índice de chaves TPM | `*.PCPKEY` (3 pastas candidatas) | O driver não encontra as chaves do cartão |
| Propriedades do dispositivo | nome do cartão, GUID do cartão, vínculo do store (protegidas por ACL; a exportação do registro não as lê) | O leitor não é publicado no PC/SC |
| Texto claro DPAPI | texto claro de `keymaps` / `pinmaps` / `pinpolicy` / `blobs\*` (recriptografado na máquina de destino) | Certificados e chave privada não aparecem |

> [!WARNING]
> Como o último item está incluído, um `.tsb` **equivale ao material de chaves do cartão**: guarde-o offline e não o coloque em controle de versão, nuvem ou ferramentas de chat.
>
> Na restauração, a ferramenta recriptografa com o DPAPI da máquina de destino antes de gravar; guarde também o nome do cartão, o PIN, o PUK e a chave de administração.

Outras observações:

* **Pré-requisitos**: é necessário o **mesmo TPM** (reinstalação nessa máquina: sim; outra máquina ou outro TPM: não)
* Excluir um cartão também remove sua chave persistente no TPM: **depois disso nem um backup permite restaurar**;
* Após a restauração, **pode ser necessário reiniciar o dispositivo (driver) ou o sistema** para o cartão aparecer na lista de leitores;

---

## ❓ Perguntas frequentes

> **P: Por que a criação de um cartão falha na Área de Trabalho Remota com `0x800704d3`?**
>
> R: O Windows proíbe criar / excluir cartões inteligentes virtuais em uma sessão de Serviços de Terminal. Use o console local ou `mstsc /admin`.
>
> **P: Um backup pode ser restaurado em outra máquina?**
>
> R: **Não.** Um backup vale apenas para o **mesmo TPM**: funciona após reinstalar o Windows nessa máquina, mas não em outra máquina ou com outro TPM; além disso, um **cartão excluído**
>
> **não pode ser restaurado** (a exclusão remove sua chave persistente no TPM). Se o cartão não aparecer após a restauração, reinicie primeiro o dispositivo ou o sistema.
>
> **P: Após a restauração o cartão não aparece. O que fazer?**
>
> R: **Reinicie primeiro**: o cartão pode aparecer na lista de leitores somente após **reiniciar o dispositivo (driver) ou o sistema**. Se ainda não aparecer,
>
> veja o veredito de três camadas no log (nó do dispositivo / leitor / DPAPI): geralmente é um backup de versão antiga ou a ausência das propriedades de identidade.
>
> **P: Após restaurar, o leitor não aparece ou os certificados não são exibidos. E agora?**
>
> R: Veja o veredito de três camadas no log de restauração (nó do dispositivo / leitor / DPAPI). As causas mais comuns são um backup feito por versão antiga ou a ausência das propriedades de identidade do cartão;
>
> siga o [guia de solução de problemas](../docs/troubleshooting.md) ou anexe o log a uma issue.
>
> **P: Precisa de conexão de rede?**
>
> R: Tudo funciona offline, exceto a «distribuição de certificados pela nuvem».
>
> **P: A cadeia de certificação reporta `CERT_E_CHAINING`.**
>
> R: A CA intermediária emissora não está instalada nesta máquina; importe-a para o repositório de autoridades raiz/intermediárias confiáveis.

---

## 🤝 Suporte

* 🐛 **Bugs ou sugestões de recursos**: abra uma [issue](https://github.com/PIKACHUIM/TPMSmartCard/issues) (anexe os logs em `%APPDATA%\TPMSmartCard\logs\`)
* 💬 **Dúvidas de uso**: também são bem-vindas nas issues

---

## 📄 Licença

Este projeto é distribuído sob a licença **GPL-3.0**. Consulte [LICENSE](../LICENSE).

## 🙏 Projetos referenciados

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) — ferramentas e middleware de código aberto para cartões inteligentes
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. WinCryptSSHAgent — agente SSH baseado na chave privada de um cartão inteligente





