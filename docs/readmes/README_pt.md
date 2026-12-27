<div align="center">

# Gerenciador de Cartões Inteligentes Virtuais TPM

_Uma ferramenta gráfica para Windows para gerenciar cartões inteligentes virtuais TPM, certificados, chaves de acesso FIDO2 e autenticação SSH2_

<img src="../public/images/screenshots/cards.png" width="760" alt="Gerenciador de Cartões Inteligentes Virtuais TPM - Cartões">

Cartões inteligentes virtuais baseados em TPM oferecem segurança próxima à dos cartões físicos: a chave privada é protegida pelo TPM e nunca é exportada em texto claro

Permite gerar chaves e CSR localmente ou distribuir certificados com segurança pela nuvem, substituindo as necessidades PIV de cartões físicos como YubiKey e ePass

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-requisitos)

🌐 [Documentação online](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [Arquitetura](../architecture.md) · 💾 [Design de backup e restauração](../design-backup-restore.md) · 🛠️ [Solução de problemas](../troubleshooting.md) · 🔐 [Modelo de segurança](../security.md)

[English](README_en.md) | [简体中文](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/README.md) | [繁體中文](README_zh-Hant.md) | [日本語](README_ja.md) | [한국어](README_ko.md)<br>[Deutsch](README_de.md) | [Français](README_fr.md) | [Italiano](README_it.md) | Português | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## 🖼️ Capturas de tela

| Cartões (vista em lista) | Certificados |
|---|---|
| <img src="../public/images/screenshots/cards.png" width="420" alt="Cartões"> | <img src="../public/images/screenshots/certificates.png" width="420" alt="Certificados"> |
| **Detalhes do certificado** | **Chaves de acesso FIDO2** |
| <img src="../public/images/screenshots/certificates-detail.png" width="420" alt="Detalhes do certificado"> | <img src="../public/images/screenshots/fido.png" width="420" alt="Chaves de acesso FIDO2"> |
| **Gerenciamento SSH2** | **Configurações** |
| <img src="../public/images/screenshots/ssh2.png" width="420" alt="Gerenciamento SSH2"> | <img src="../public/images/screenshots/settings.png" width="420" alt="Configurações"> |
| **Configurações de inicialização** | **Sobre o software** |
| <img src="../public/images/screenshots/settings-startup.png" width="420" alt="Configurações de inicialização"> | <img src="../public/images/screenshots/about.png" width="420" alt="Sobre o software"> |
| **Configurações de login SSH** | **Configurações do ambiente FIDO** |
| <img src="../public/images/screenshots/settings-ssh.png" width="420" alt="Configurações de login SSH"> | <img src="../public/images/screenshots/settings-fido.png" width="420" alt="Configurações do ambiente FIDO"> |

Exemplo de tema escuro:

<img src="../public/images/screenshots/dark.png" width="760" alt="Tema escuro">

---

## ✨ Recursos

### Cartões e certificados

* **Gerenciamento de cartões inteligentes virtuais / físicos**: criar e excluir cartões, alterar / redefinir PIN (PUK e chave de administração), detalhes do cartão com cópia de todos os campos, indicadores de estado e política de PIN; a vista em lista é padrão e a vista de cartões é alternável com preferência memorizada; os itens e a vista de cartões exibem os selos **«Certificados N»** e **«Credenciais N»** (quantidade de credenciais FIDO), e os detalhes do cartão exibem a quantidade de credenciais FIDO e um botão **«Limpar credenciais deste cartão»** (desativado em 0; os detalhes das credenciais FIDO mantêm apenas a exclusão individual); backup e restauração completos `.tsb` com botão de restauração na barra de ferramentas de Cartões
* **Gerenciamento de certificados**: lista e detalhes dos certificados, selos de expiração vermelho/laranja/verde, exibição de algoritmos de chave / resumo / assinatura, análise de usos do certificado, cópia de todos os campos, criar CSR (CSR / autoassinado), exportar certificados, abrir o visualizador de certificados do Windows, importar certificados PFX / P7B
* **Distribuição segura pela nuvem**: gerar chave + CSR localmente e assinar, ou receber com segurança a chave privada / certificado da nuvem (código de retirada com derivação PBKDF2-HMAC-SHA256 + AES-256-CBC, ou troca de chaves X25519 + AES-256-CBC)

### FIDO2 e SSH2

* **Chaves de acesso FIDO2**: usa diretamente o diálogo PIN nativo do Segurança do Windows (sem campo PIN personalizado); gerenciamento / exclusão individual de credenciais (a limpeza total fica nos detalhes do cartão), janela de seleção de cartão + cadastro PIN, atualização automática da página de credenciais FIDO; estado e gerenciamento do ambiente FIDO, detecção do estado do driver
* **Gerenciamento SSH2**: lista de certificados registráveis, filtro por cartão inteligente, chave para ativar o serviço SSH registrado, copiar chave pública, mostrar certificados do sistema, configurações SSH / recarregar; a página de configurações de login SSH usa selo de estado + cartões de métricas (certificado / chaves disponíveis) + linhas copiáveis de Git ssh e authorized_keys + botões de ação agrupados + cartões de alternância com descrição curta; o programa principal traz um agente SSH integrado (pipe nomeado OpenSSH) e os pacotes x64 incluem ainda `resources/SSHCardAgent.exe` opcional para cenários compatíveis com Pageant

### Configurações e experiência

* **Idioma e aparência**: 11 idiomas (简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español), modos claro / escuro / transparente, fontes padrão do sistema / Sarasa Gothic SC / Maple Mono CN (padrão segue o sistema)
* **Configurações de inicialização**: iniciar automaticamente o aplicativo no logon via serviço do Windows (sem UAC); iniciar automaticamente o agente WinSSH; novo interruptor **«Início automático do serviço FIDO»** (desligado por padrão; ao ligar, a tarefa agendada de logon com privilégios máximos `TPMSmartCardFido` inicia o runtime FIDO integrado e registra o dispositivo virtual USB/IP sem UAC; ao desligar, remove a tarefa e para o serviço); instalação e localização do OpenSC
* **Páginas de configurações**: login SSH, estado do TPM, ambiente FIDO (selo de estado + 4 cartões de métricas para serviço / driver / lado do dispositivo / início automático + grupo de botões de ação + cópia do log + cartões de opções + solução de problemas recolhível), Sobre o software (logo à esquerda / versão / autor / funções principais / página inicial / visualizador de licenças de código aberto com títulos de licença centralizados e sem o cabeçalho `===== TPMSmartCard =====`)
* **Experiência de UI**: alternância entre vista de lista e de cartões com preferência memorizada nas quatro páginas (Cartões / Certificados / FIDO / SSH2; a lista é padrão); estado de carregamento em página inteira na inicialização; instância única estrita; execução como administrador; janela padrão 1600×960; temas claro / escuro / transparente; barra lateral recolhível / expansível sem detalhes ao passar o mouse nos itens de navegação; mensagens exibidas como bolhas toast flutuantes copiáveis no canto inferior direito (mensagens curtas desaparecem após 5 segundos e pausam ao passar o mouse; avisos / erros / mensagens longas permanecem até fechar; cada uma com copiar e fechar); diálogos de aviso / confirmação com ícone de aviso + título + lista de tópicos + caixa de confirmação (textos reescritos para excluir cartão, limpar credenciais, restaurar TSB, PIN e SSH); atualização automática da página de credenciais FIDO

### Backup e restauração

* **Backup completo do cartão**: empacota um cartão em um `.tsb` (dados do cartão + registro do dispositivo + índice de chaves TPM + propriedades do dispositivo + texto claro DPAPI)
* **Restauração no mesmo TPM**: um backup só pode ser restaurado no **mesmo TPM** (reinstalar o Windows nessa máquina: sim; **outra máquina: não**, e **um cartão excluído não pode ser restaurado**)
* **Diagnóstico da restauração**: após restaurar, a ferramenta avalia as três camadas (nó do dispositivo / leitor PC/SC / DPAPI) e apresenta uma conclusão acionável com logs

---

## 🚀 Início rápido

1. Baixe o pacote correspondente em [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases):
   * instalador x64: `TPMSmartCard-v<versão>-winnt-x64-setup.exe` (pré-lançamento contínuo: `TPMSmartCard-beta-winnt-x64-setup.exe`)
   * zip portátil x64: `TPMSmartCard-v<versão>-winnt-x64-green.zip` (ou `TPMSmartCard-beta-winnt-x64-green.zip`)
   * pacotes arm64: `TPMSmartCard-v<versão>-winnt-arm64-setup.exe` / `TPMSmartCard-v<versão>-winnt-arm64-green.zip`
2. Para o instalador, siga o assistente (OpenSC, agente SSH, componentes FIDO2 e inicialização automática por serviço são opcionais; podem ser ativados depois em Configurações → Configurações de inicialização); para o zip portátil, extraia em uma pasta com permissão de escrita e execute `SmartCardAPP.exe`, **permitindo o aviso do UAC para iniciar como administrador**;
3. O aplicativo é executado como administrador com **instância única estrita**: crie um cartão na página Cartões → importe ou gere um certificado na página Certificados → (opcional) gerencie chaves de acesso e login SSH nas páginas FIDO / SSH2;
4. Backup: selecione um cartão na página Cartões e faça backup em `.tsb`; Restauração: selecione um `.tsb` e restaure;
5. Idioma, tema, inicialização automática (aplicativo / agente WinSSH / serviço FIDO), OpenSC, SSH, ambiente TPM / FIDO e sobre o software estão em Configurações.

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
| Layout do pacote | `SmartCardAPP.exe` na raiz + `resources/` (OpenSC, Config, Import, Fido e SSHCardAgent.exe para x64) + `licenses/`; o aplicativo inclui agente SSH e gerenciamento do ambiente FIDO, e o instalador pode configurar a inicialização por serviço (`SmartCardAPP.exe --service`) |

> Windows 7 / 8 / 8.1 e x86 (32 bits) não são mais suportados; as builds congeladas de Python e o pacote de compatibilidade `-compat` também foram removidos.

---

## 🏗️ Arquitetura

| Aspecto | Valor |
|---|---|
| Linguagem / runtime | **Go 1.27.5+**, um único aplicativo desktop em Go puro (`CGO_ENABLED=0`); interface com **nsgo v0.7.0** |
| Interface | GUI nativa nsgo (layouts, temas e textos definidos por `resources/Config/*.json` e `resources/Config/locales/*.json`) |
| Operações no cartão | `tpmvscmgr` + OpenSC + implementação nativa em Go de PnP / SetupAPI / DPAPI / criptografia |
| Backup e restauração | empacotamento e restauração `.tsb` (zip) nativos em Go, com criptografia DPAPI e representação de token (`desktop/internal/backend/tsb_*.go`) |
| Empacotamento | ponto de entrada único `desktop/package.go` (saída `artifacts/package/win-x64`, arm64: `artifacts/package/win-arm64`) + instalador Inno Setup 6.5+ |
| Idiomas | `resources/Config/locales/*.json` + `resources/Config/desktop.json`, 11 idiomas |

> Este repositório é uma implementação Go puro de processo único sem dependência de Python: todo o código Python antigo, testes, scripts de build e listas de dependências foram removidos; os pacotes de lançamento não contêm runtime Python nem arquivos `*.py`.

---

## 🛠️ Desenvolvimento e compilação

Requisitos: Go **1.27.5+** no Windows. O empacotador exige que a pasta de saída **ainda não exista** (exclua a antiga antes de recompilar).

```powershell
# 1. Gerar o pacote em Go puro (único ponto de entrada de empacotamento; execute dentro de desktop/)
cd desktop
$env:TPMSMART_VERSION = "2.1"   # opcional: versão de dois segmentos, ex. 2.1 / v2.1; padrão 2.0
go run package.go -out ../artifacts/package/win-x64   # opcional: -arch amd64|arm64 (arm64 usa ../artifacts/package/win-arm64)
cd ..

# 2. (Opcional) Compilar o instalador Inno Setup (requer Inno Setup 6.5+)
powershell -File scripts\Build-Installer.ps1
```

A versão é sempre um número de dois segmentos `X.Y` e as tags do Git levam `v` (ex. `v2.1`); `desktop/package.go` rejeita versões de três segmentos.

Conteúdo do pacote: `SmartCardAPP.exe` na raiz; em `resources/`: `Config/`, `OpenSC/`, `Import/` conforme a arquitetura (com `TPMImport.exe`), `resources/Fido/` somente x64 (`fido-go.exe` + `usbip/`, sem `src/`) e `SSHCardAgent.exe`; em `licenses/`: `LICENSE`, `nsgo-LICENSE.txt`, `nsgo-NOTICE.txt`, `lucide-LICENSE.txt`. Pacotes arm64 omitem `SSHCardAgent.exe` e o runtime `resources/Fido/`.

A saída padrão do instalador é `TPMSmartCard-v<versão>-winnt-x64-setup.exe`, o pré-lançamento contínuo é `TPMSmartCard-beta-winnt-x64-setup.exe`, e o arm64 usa `winnt-arm64`. O manifesto do programa principal exige privilégios de administrador (`requireAdministrator`), e `--service` é usado para inicialização automática por serviço.

* Guia completo de desenvolvimento (execução, empacotamento, assinatura, CI, depuração em máquina real): [guia de desenvolvimento](../dev-guide.md)
* Estrutura do código e responsabilidades dos módulos: [arquitetura](../architecture.md)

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
> R: **Não.** Um backup vale apenas para o **mesmo TPM**: funciona após reinstalar o Windows nessa máquina, mas não em outra máquina ou com outro TPM; além disso, um **cartão excluído não pode ser restaurado** (a exclusão remove sua chave persistente no TPM). Se o cartão não aparecer após a restauração, reinicie primeiro o dispositivo ou o sistema.
>
> **P: Após a restauração o cartão não aparece. O que fazer?**
>
> R: **Reinicie primeiro**: o cartão pode aparecer na lista de leitores somente após **reiniciar o dispositivo (driver) ou o sistema**. Se ainda não aparecer, veja o veredito de três camadas no log (nó do dispositivo / leitor / DPAPI): geralmente é um backup de versão antiga ou a ausência das propriedades de identidade.
>
> **P: Após restaurar, o leitor não aparece ou os certificados não são exibidos. E agora?**
>
> R: Veja o veredito de três camadas no log de restauração (nó do dispositivo / leitor / DPAPI); siga o [guia de solução de problemas](../troubleshooting.md) ou anexe o log a uma issue.
>
> **P: Precisa de conexão de rede?**
>
> R: Tudo funciona offline, exceto a «distribuição de certificados pela nuvem» e «verificar atualizações».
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

Este projeto é distribuído sob a licença **GPL-3.0**. Consulte [LICENSE](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE).

## 🙏 Projetos referenciados

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) — ferramentas e middleware de código aberto para cartões inteligentes
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. [buptczq/WinCryptSSHAgent](https://github.com/buptczq/WinCryptSSHAgent) — referência para o agente SSH integrado (Go)
