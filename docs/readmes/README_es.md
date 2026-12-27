<div align="center">

# Administrador de Tarjetas Inteligentes Virtuales TPM

_Una herramienta gráfica para Windows para administrar tarjetas inteligentes virtuales TPM, certificados, claves de acceso FIDO2 y autenticación SSH2_

<img src="../public/images/screenshots/cards.png" width="760" alt="Administrador de Tarjetas Inteligentes Virtuales TPM - Tarjetas">

Las tarjetas inteligentes virtuales basadas en TPM ofrecen una seguridad cercana a las tarjetas físicas: la clave privada está protegida por el TPM y nunca se exporta en claro

Permite generar claves y CSR localmente o distribuir certificados de forma segura desde la nube, sustituyendo las necesidades PIV de tarjetas físicas como YubiKey o ePass

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-requisitos)

🌐 [Documentación en línea](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [Arquitectura](../architecture.md) · 💾 [Diseño de copia y restauración](../design-backup-restore.md) · 🛠️ [Solución de problemas](../troubleshooting.md) · 🔐 [Modelo de seguridad](../security.md)

[English](README_en.md) | [简体中文](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/README.md) | [繁體中文](README_zh-Hant.md) | [日本語](README_ja.md) | [한국어](README_ko.md)<br>[Deutsch](README_de.md) | [Français](README_fr.md) | [Italiano](README_it.md) | [Português](README_pt.md) | [Русский](README_ru.md) | Español
</div>

---

## 🖼️ Capturas de pantalla

| Tarjetas (vista de lista) | Certificados |
|---|---|
| <img src="../public/images/screenshots/cards.png" width="420" alt="Tarjetas"> | <img src="../public/images/screenshots/certificates.png" width="420" alt="Certificados"> |
| **Detalles del certificado** | **Claves de acceso FIDO2** |
| <img src="../public/images/screenshots/certificates-detail.png" width="420" alt="Detalles del certificado"> | <img src="../public/images/screenshots/fido.png" width="420" alt="Claves de acceso FIDO2"> |
| **Administración SSH2** | **Configuración** |
| <img src="../public/images/screenshots/ssh2.png" width="420" alt="Administración SSH2"> | <img src="../public/images/screenshots/settings.png" width="420" alt="Configuración"> |
| **Configuración de inicio** | **Acerca del software** |
| <img src="../public/images/screenshots/settings-startup.png" width="420" alt="Configuración de inicio"> | <img src="../public/images/screenshots/about.png" width="420" alt="Acerca del software"> |
| **Configuración de inicio de sesión SSH** | **Configuración del entorno FIDO** |
| <img src="../public/images/screenshots/settings-ssh.png" width="420" alt="Configuración de inicio de sesión SSH"> | <img src="../public/images/screenshots/settings-fido.png" width="420" alt="Configuración del entorno FIDO"> |

Ejemplo de tema oscuro:

<img src="../public/images/screenshots/dark.png" width="760" alt="Tema oscuro">

---

## ✨ Funciones

### Tarjetas y certificados

* **Administración de tarjetas inteligentes virtuales / físicas**: crear y eliminar tarjetas, cambiar / restablecer PIN (PUK y clave de administración), detalles de la tarjeta con copia de todos los campos, etiquetas de estado y política de PIN; la vista de lista es predeterminada y la vista de tarjetas se puede cambiar con preferencia recordada; las entradas y la vista de tarjetas muestran las insignias **«Certificados N»** y **«Credenciales N»** (cantidad de credenciales FIDO), y los detalles de la tarjeta muestran la cantidad de credenciales FIDO y un botón **«Borrar credenciales de esta tarjeta»** (desactivado con 0; los detalles de credenciales FIDO conservan solo la eliminación individual); copia de seguridad y restauración completas `.tsb` con botón de restauración en la barra de herramientas de Tarjetas
* **Administración de certificados**: lista y detalles de certificados, insignias de caducidad rojo/naranja/verde, visualización de algoritmos de clave / resumen / firma, análisis de usos del certificado, copia de todos los campos, crear CSR (CSR / autofirmado), exportar certificados, abrir el visor de certificados de Windows, importar certificados PFX / P7B
* **Distribución segura desde la nube**: generar clave + CSR localmente y firmarlo, o recibir de forma segura la clave privada / certificado desde la nube (código de retiro con derivación PBKDF2-HMAC-SHA256 + AES-256-CBC, o intercambio de claves X25519 + AES-256-CBC)

### FIDO2 y SSH2

* **Claves de acceso FIDO2**: usa directamente el diálogo PIN nativo de Seguridad de Windows (sin campo PIN personalizado); administración / eliminación individual de credenciales (el borrado total está en los detalles de la tarjeta), ventana de selección de tarjeta + registro PIN, actualización automática de la página de credenciales FIDO; estado y administración del entorno FIDO, detección del estado del controlador
* **Administración SSH2**: lista de certificados registrables, filtro por tarjeta inteligente, interruptor para activar el servicio SSH registrado, copiar clave pública, mostrar certificados del sistema, configuración SSH / recargar; la página de configuración de inicio de sesión SSH usa insignia de estado + tarjetas de métricas (certificado / claves disponibles) + filas copiables de Git ssh y authorized_keys + botones de acción agrupados + tarjetas de interruptor con breve descripción; el programa principal incluye un agente SSH integrado (tubería con nombre de OpenSSH) y los paquetes x64 incluyen además `resources/SSHCardAgent.exe` opcional para escenarios compatibles con Pageant

### Configuración y experiencia

* **Idioma y apariencia**: 11 idiomas (简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español), modos claro / oscuro / transparente, fuentes predeterminada del sistema / Sarasa Gothic SC / Maple Mono CN (por defecto sigue al sistema)
* **Configuración de inicio**: inicio automático de la aplicación al iniciar sesión mediante un servicio de Windows (sin UAC); inicio automático del agente WinSSH; nuevo interruptor **«Inicio automático del servicio FIDO»** (desactivado por defecto; al activarlo, la tarea programada de inicio de sesión con privilegios máximos `TPMSmartCardFido` inicia el runtime FIDO integrado y registra el dispositivo virtual USB/IP sin UAC; al desactivarlo se elimina la tarea y se detiene el servicio); instalación y localización de OpenSC
* **Páginas de configuración**: inicio de sesión SSH, estado del TPM, entorno FIDO (insignia de estado + 4 tarjetas de métricas para servicio / controlador / lado del dispositivo / inicio automático + grupo de botones de acción + copia de registro + tarjetas de opciones + solución de problemas plegable), Acerca del software (logo a la izquierda / versión / autor / funciones principales / página principal / visor de licencias de código abierto con títulos de licencia centrados y sin el encabezado `===== TPMSmartCard =====`)
* **Experiencia de UI**: cambio entre vista de lista y de tarjetas con preferencia recordada en las cuatro páginas (Tarjetas / Certificados / FIDO / SSH2; la lista es la predeterminada); estado de carga a página completa al iniciar; instancia única estricta; ejecución como administrador; ventana predeterminada 1600×960; temas claro / oscuro / transparente; barra lateral plegable / desplegable sin detalles emergentes en los elementos de navegación; mensajes mostrados como burbujas toast flotantes copiables en la esquina inferior derecha (los mensajes cortos desaparecen a los 5 segundos y se pausan al pasar el ratón; advertencias / errores / mensajes largos permanecen hasta cerrarlos; cada uno con copiar y cerrar); diálogos de advertencia / confirmación con icono de advertencia + título + lista de puntos + casilla de confirmación (textos reescritos para eliminar tarjeta, borrar credenciales, restaurar TSB, PIN y SSH); actualización automática de la página de credenciales FIDO

### Copia de seguridad y restauración

* **Copia completa de la tarjeta**: empaqueta una tarjeta en un `.tsb` (datos de la tarjeta + registro del dispositivo + índice de claves TPM + propiedades del dispositivo + texto en claro DPAPI)
* **Restauración en el mismo TPM**: una copia solo se puede restaurar en el **mismo TPM** (reinstalar Windows en ese equipo: sí; **otro equipo: no**, y **una tarjeta eliminada no se puede restaurar**)
* **Diagnóstico de restauración**: tras restaurar, la herramienta evalúa las tres capas (nodo de dispositivo / lector PC/SC / DPAPI) y ofrece una conclusión accionable con registros

---

## 🚀 Inicio rápido

1. Descarga el paquete correspondiente desde [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases):
   * instalador x64: `TPMSmartCard-v<versión>-winnt-x64-setup.exe` (prelanzamiento continuo: `TPMSmartCard-beta-winnt-x64-setup.exe`)
   * zip portátil x64: `TPMSmartCard-v<versión>-winnt-x64-green.zip` (o `TPMSmartCard-beta-winnt-x64-green.zip`)
   * paquetes arm64: `TPMSmartCard-v<versión>-winnt-arm64-setup.exe` / `TPMSmartCard-v<versión>-winnt-arm64-green.zip`
2. Para el instalador, sigue el asistente (OpenSC, agente SSH, componentes FIDO2 e inicio automático por servicio son opcionales; puedes activarlos después en Configuración → Configuración de inicio); para el zip portátil, extráelo en una carpeta con permisos de escritura y ejecuta `SmartCardAPP.exe`, **permitiendo el aviso de UAC para iniciar como administrador**;
3. La aplicación se ejecuta como administrador con **instancia única estricta**: crea una tarjeta en la página Tarjetas → importa o genera un certificado en la página Certificados → (opcional) administra claves de acceso e inicio de sesión SSH en las páginas FIDO / SSH2;
4. Copia: selecciona una tarjeta en la página Tarjetas y guárdala en `.tsb`; Restauración: selecciona un `.tsb` y restaura;
5. Idioma, tema, inicio automático (aplicación / agente WinSSH / servicio FIDO), OpenSC, SSH, entorno TPM / FIDO y acerca del software están en Configuración.

> [!IMPORTANT]
> **Crear / eliminar tarjetas inteligentes virtuales no se puede hacer dentro de una sesión de Escritorio remoto (Servicios de Terminal Server)**; Windows lo rechaza con `0x800704d3`.
>
> Usa la consola local o conéctate con `mstsc /admin`.

> [!TIP]
> Las herramientas [OpenSC](https://github.com/OpenSC/OpenSC/releases) necesarias para leer tarjetas **vienen incluidas con la aplicación** (la carpeta `resources/OpenSC` junto al programa),
> por lo que no hace falta instalarlas aparte; el componente OpenSC para todo el sistema del instalador es opcional y solo beneficia a otro software (clientes PKCS#11, minidrivers de tarjetas físicas, etc.).

---

## 🧩 Requisitos

| Elemento | Requisito |
|---|---|
| Sistema | **Windows 10 1703 (Build 15063) o superior x64** o **Windows 11 ARM64** (paquete arm64 nativo; **se requieren permisos de administrador para las operaciones con tarjetas**) |
| Hardware | TPM 1.2 / 2.0 o superior |
| Componentes del sistema | `tpmvscmgr`, `certutil` (incluidos en Windows) |
| Estructura del paquete | `SmartCardAPP.exe` en la raíz + `resources/` (OpenSC, Config, Import, Fido y SSHCardAgent.exe para x64) + `licenses/`; la aplicación incluye agente SSH y administración del entorno FIDO, y el instalador puede configurar el inicio automático por servicio (`SmartCardAPP.exe --service`) |

> Windows 7 / 8 / 8.1 y x86 (32 bits) ya no son compatibles; tampoco se ofrecen las compilaciones congeladas de Python ni el paquete de compatibilidad `-compat`.

---

## 🏗️ Arquitectura

| Aspecto | Valor |
|---|---|
| Lenguaje / runtime | **Go 1.27.5+**, una sola aplicación de escritorio en Go puro (`CGO_ENABLED=0`); interfaz con **nsgo v0.7.0** |
| Interfaz | GUI nativa de nsgo (diseños, temas y textos definidos por `resources/Config/*.json` y `resources/Config/locales/*.json`) |
| Operaciones sobre la tarjeta | `tpmvscmgr` + OpenSC + implementación nativa en Go de PnP / SetupAPI / DPAPI / criptografía |
| Copia y restauración | empaquetado y restauración `.tsb` (zip) nativos en Go, con cifrado DPAPI y suplantación de token (`desktop/internal/backend/tsb_*.go`) |
| Empaquetado | único punto de entrada `desktop/package.go` (salida `artifacts/package/win-x64`, arm64: `artifacts/package/win-arm64`) + instalador Inno Setup 6.5+ |
| Idiomas | `resources/Config/locales/*.json` + `resources/Config/desktop.json`, 11 idiomas |

> Este repositorio es una implementación pura en Go de un solo proceso sin dependencia de Python: se han eliminado todo el código Python antiguo, las pruebas, los scripts de compilación y las listas de dependencias; los paquetes publicados no contienen runtime de Python ni archivos `*.py`.

---

## 🛠️ Desarrollo y compilación

Requisitos: Go **1.27.5+** en Windows. El empaquetador exige que la carpeta de salida **todavía no exista** (elimina la anterior antes de recompilar).

```powershell
# 1. Generar el paquete en Go puro (único punto de entrada de empaquetado; ejecutar dentro de desktop/)
cd desktop
$env:TPMSMART_VERSION = "2.1"   # opcional: versión de dos segmentos, p. ej. 2.1 / v2.1; por defecto 2.0
go run package.go -out ../artifacts/package/win-x64   # opcional: -arch amd64|arm64 (arm64 usa ../artifacts/package/win-arm64)
cd ..

# 2. (Opcional) Compilar el instalador de Inno Setup (requiere Inno Setup 6.5+)
powershell -File scripts\Build-Installer.ps1
```

La versión es siempre un número de dos segmentos `X.Y` y las etiquetas de Git llevan una `v` (p. ej. `v2.1`); `desktop/package.go` rechaza las versiones de tres segmentos.

Contenido del paquete: `SmartCardAPP.exe` en la raíz; en `resources/`: `Config/`, `OpenSC/`, `Import/` según la arquitectura (con `TPMImport.exe`), `resources/Fido/` solo en x64 (`fido-go.exe` + `usbip/`, sin `src/`) y `SSHCardAgent.exe`; en `licenses/`: `LICENSE`, `nsgo-LICENSE.txt`, `nsgo-NOTICE.txt`, `lucide-LICENSE.txt`. Los paquetes arm64 omiten `SSHCardAgent.exe` y el runtime `resources/Fido/`.

La salida predeterminada del instalador es `TPMSmartCard-v<versión>-winnt-x64-setup.exe`, el prelanzamiento continuo es `TPMSmartCard-beta-winnt-x64-setup.exe`, y arm64 usa `winnt-arm64`. El manifiesto del programa principal exige permisos de administrador (`requireAdministrator`) y `--service` se usa para el inicio automático por servicio.

* Guía completa de desarrollo (ejecución, empaquetado, firma, CI, depuración en equipo real): [guía de desarrollo](../dev-guide.md)
* Estructura del código y responsabilidades de los módulos: [arquitectura](../architecture.md)

---

## 💾 Copia de seguridad y restauración

Una tarjeta inteligente virtual TPM utilizable consta de **cinco partes**, y el `.tsb` las incluye todas:

| Parte | Contenido | Si falta |
|---|---|---|
| Carpeta de datos de la tarjeta | `Tpm\<store GUID>\` (sistema de archivos de la tarjeta y mapas de claves / PIN) | La tarjeta no tiene contenido |
| Registro del dispositivo | `ROOT\SMARTCARDREADER\<instancia>` y claves relacionadas | No se puede crear el nodo del dispositivo |
| Índice de claves TPM | `*.PCPKEY` (3 carpetas candidatas) | El controlador no encuentra las claves de la tarjeta |
| Propiedades del dispositivo | nombre de la tarjeta, GUID de la tarjeta, enlace del store (protegidas por ACL; la exportación del registro no las lee) | El lector no se publica en PC/SC |
| Texto en claro DPAPI | texto en claro de `keymaps` / `pinmaps` / `pinpolicy` / `blobs\*` (se vuelve a cifrar en el equipo de destino) | Los certificados y la clave privada no aparecen |

> [!WARNING]
> Como se incluye el último elemento, un `.tsb` **equivale al material de claves de la tarjeta**: guárdalo sin conexión y no lo pongas en control de versiones, nubes ni herramientas de chat.
>
> Al restaurar, la herramienta lo vuelve a cifrar con el DPAPI del equipo de destino antes de escribirlo; guarda también el nombre de la tarjeta, el PIN, el PUK y la clave de administración.

Otras notas:

* **Requisitos**: se necesita el **mismo TPM** (reinstalar en ese equipo: sí; otro equipo u otro TPM: no)
* Eliminar una tarjeta borra también su clave persistente en el TPM: **después, ni una copia permite restaurarla**;
* Tras restaurar, **puede ser necesario reiniciar el dispositivo (controlador) o el sistema** para que la tarjeta aparezca en la lista de lectores;

---

## ❓ Preguntas frecuentes

> **P: ¿Por qué falla la creación de una tarjeta en Escritorio remoto con `0x800704d3`?**
>
> R: Windows prohíbe crear / eliminar tarjetas inteligentes virtuales en una sesión de Servicios de Terminal Server. Usa la consola local o conéctate con `mstsc /admin`.
>
> **P: ¿Se puede restaurar una copia en otro equipo?**
>
> R: **No.** Una copia solo sirve para el **mismo TPM**: funciona tras reinstalar Windows en ese equipo, pero no en otro equipo ni con otro TPM; además, una **tarjeta eliminada no se puede restaurar** (al eliminarla se borra su clave persistente en el TPM). Si la tarjeta no aparece tras restaurar, reinicia primero el dispositivo o el sistema.
>
> **P: Tras restaurar la tarjeta no aparece. ¿Qué hago?**
>
> R: **Reinicia primero**: la tarjeta puede aparecer en la lista de lectores solo tras **reiniciar el dispositivo (controlador) o el sistema**. Si sigue sin aparecer, consulta el veredicto de tres capas del registro (nodo de dispositivo / lector / DPAPI): suele deberse a una copia de una versión anterior o a la falta de las propiedades de identidad.
>
> **P: Tras restaurar no aparece el lector o no se ven los certificados, ¿qué hago?**
>
> R: Consulta el veredicto de tres capas del registro de restauración (nodo de dispositivo / lector / DPAPI); sigue la [guía de solución de problemas](../troubleshooting.md) paso a paso o adjunta el registro a una incidencia.
>
> **P: ¿Necesita conexión de red?**
>
> R: Todo funciona sin conexión excepto la «distribución de certificados desde la nube» y «buscar actualizaciones».
>
> **P: La cadena de certificación indica `CERT_E_CHAINING`.**
>
> R: La CA intermedia emisora no está instalada en este equipo; impórtala en el almacén de entidades de certificación raíz/intermedias de confianza.

---

## 🤝 Soporte

* 🐛 **Errores o solicitudes de funciones**: abre una [incidencia](https://github.com/PIKACHUIM/TPMSmartCard/issues) (adjunta los registros de `%APPDATA%\TPMSmartCard\logs\`)
* 💬 **Dudas de uso**: también son bienvenidas en las incidencias

---

## 📄 Licencia

Este proyecto se publica bajo la licencia **GPL-3.0**. Consulta [LICENSE](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE).

## 🙏 Proyectos referenciados

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) — herramientas y middleware de código abierto para tarjetas inteligentes
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. [buptczq/WinCryptSSHAgent](https://github.com/buptczq/WinCryptSSHAgent) — referencia para el agente SSH integrado (Go)
