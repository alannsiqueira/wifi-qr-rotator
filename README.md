# Wi-Fi QR Rotator

[![Release](https://img.shields.io/github/v/release/alannsiqueira/wifi-qr-rotator?color=006B4F&style=flat-square)](https://github.com/alannsiqueira/wifi-qr-rotator/releases/latest)
[![Build](https://img.shields.io/github/actions/workflow/status/alannsiqueira/wifi-qr-rotator/release.yml?style=flat-square&label=Windows%20Build)](https://github.com/alannsiqueira/wifi-qr-rotator/actions)
[![Platform](https://img.shields.io/badge/Windows-10%20%2F%2011%20(x64)-0078D6?style=flat-square)](https://github.com/alannsiqueira/wifi-qr-rotator/releases/latest)
[![Go](https://img.shields.io/badge/Go-1.23%20(Zero%20Deps)-00ADD8?style=flat-square)](https://go.dev)

Utilitário leve em **Go** para **Windows 10/11** (1 único `.exe` sem dependências e sem janela preta de console) feito para **lojas e franquias**: rotaciona automaticamente a senha do Wi-Fi de clientes, atualiza o **papel de parede dinâmico com QR Code 100% offline** (inclusive multi-monitor), gera **Placa A4 PDF para o balcão**, registra tudo em **Excel (`.xlsx`) formatado** e/ou **Google Sheets** com **fila offline resiliente**, e fica acessível por um **ícone discreto na bandeja do Windows**.

---

## Instalação Rápida (Windows 10/11)

Abra o **PowerShell** e cole:

```powershell
irm https://raw.githubusercontent.com/alannsiqueira/wifi-qr-rotator/main/install.ps1 | iex
```

O instalador baixa a última versão do **GitHub Releases**, valida o **`SHA-256`**, instala em `%LocalAppData%\WifiQrRotator`, registra o **ícone da bandeja na inicialização do Windows**, cria os atalhos no Menu Iniciar e abre o painel web local.

> **Auto-Update embutido:** a partir da `v1.2.0`, novas versões aparecem em um banner no topo do painel com botão **`Atualizar Agora`** (verificado com `SHA-256`), além de atualização silenciosa opcional em segundo plano.

### Desinstalação Limpa (restaura o papel de parede original)

```powershell
irm https://raw.githubusercontent.com/alannsiqueira/wifi-qr-rotator/main/uninstall.ps1 | iex
```

---

## Roteadores Suportados (com Auto-Detecção)

| Categoria | Modelo / Família | Driver ID | Status |
| :--- | :--- | :--- | :--- |
| **Operadora** | **ZTE ZXHN F6201B** (Unifique / provedores) | `zte_f6201b` | **Validado em hardware** |
| **Operadora** | **ZTE Família ONT** (`F670L` / `F680` / `F6600P`) | `zte_family` | Beta (simulado) |
| **Operadora** | **Huawei ONT** (`EG8145V5` / `HG8145V5` / `HG8245H`) | `huawei_ont` | Beta (simulado) |
| **Operadora** | **Vivo Fibra** (`MitraStar GPT-2741GNAC` / `Askey RTF8115VW`) | `vivo_fibra` | Beta (simulado) |
| **Operadora** | **Nokia ONT** (`G-140W-H` / `G-1425G-A`) | `nokia_ont` | Beta (simulado) |
| **Operadora** | **Claro / NET Sagemcom** (`F@st 3895` / `3896`) | `claro_sagemcom` | Beta (simulado) |
| **Varejo / TI** | **Intelbras** (`W5-1200F` / `RX 1500` / `RX 3000` / `Twibi`) | `intelbras` | Beta (simulado) |
| **Varejo / TI** | **TP-Link** (`Archer` / `EX220` / `Omada`) | `tplink` | Beta (simulado) |
| **Varejo / TI** | **MikroTik** (`RouterOS v7 REST API`) | `mikrotik` | Beta (simulado) |
| **Varejo / TI** | **OpenWrt / LuCI** (`ubus JSON-RPC`) | `openwrt` | Beta (simulado) |
| **Universal** | **Modo Manual / QR Only** *(sem acessar roteador)* | `manual` | **Validado** |

> **Como funciona o Modo Manual (`QR Only`)?** Para lojas onde a operadora bloqueou o painel do roteador, você informa a senha configurada na operadora (ou deixa o app gerar e copiar uma nova) e o **Wi-Fi QR Rotator** atualiza sozinho o papel de parede QR, a planilha Excel `.xlsx`, o Google Sheets e a Placa A4 PDF.

---

## Principais Recursos (`v2.0.0`)

- **Auto-detecção de roteador + DPAPI:** detecta o roteador em `192.168.1.1`, lista os SSIDs automaticamente e guarda senhas criptografadas com **Windows DPAPI**.
- **Papel de Parede Multi-Monitor (100% offline):** escolhe todos os monitores ou apenas o **monitor voltado para o cliente**, sem nunca modificar o arquivo base de logo.
- **Ícone na Bandeja do Windows (System Tray):** inicia silenciosamente ao ligar o Windows — clique direito para **Copiar senha atual (1 clique)**, **Trocar senha agora**, **Gerar Placa A4 (PDF)** ou **Abrir painel**.
- **Gerador de Placa A4 (PDF) para Balcão:** gera PDF pronto para impressão em display de acrílico com logo da loja, QR Code gigante e rede/senha.
- **Excel `.xlsx` Formatado + Google Sheets + Fila Offline:**
  - Cria o `.xlsx` automaticamente (aba **`Senha Atual`** com QR Code PNG embutido + aba **`Historico`**).
  - Se o Excel estiver aberto/travado ou a internet cair na hora do Google Sheets, os registros vão para a **fila offline (`pending_sync.json`)** e sincronizam automaticamente depois sem perder histórico.
- **Perfis de Franquia (Exportar / Importar sem senhas):** exporte o padrão visual, prefixo e agenda de uma loja em `.json` sanitizado e importe em outras filiais em segundos — **nenhuma senha ou token é exportado**.
- **Manifestos `winget`:** gerados automaticamente com `SHA-256` em todo release (`winget-manifests.zip`), prontos para submissão em `microsoft/winget-pkgs`.

---

## Capturas de Tela

### Painel Web Local de Configuração (`v2.0.0`)
![Painel de Configuração do Wi-Fi QR Rotator](docs/screenshots/painel-configuracao.png)

### Papel de Parede Dinâmico com QR Code (gerado 100% offline)
![Papel de Parede Dinâmico com QR Code](docs/screenshots/papel-de-parede-qr.png)

### Planilha Excel (`.xlsx`) gerada automaticamente (2 abas)
![Planilha Excel com abas Senha Atual e Historico](docs/screenshots/planilha-excel-qr.png)

---

## Comandos CLI Disponíveis

```powershell
wifi-qr-rotator.exe setup              # Abre o painel web local de configuração
wifi-qr-rotator.exe tray               # Inicia o ícone discreto na bandeja do Windows
wifi-qr-rotator.exe run                # Executa a rotação respeitando a trava do turno
wifi-qr-rotator.exe run --force        # Força troca imediata (ignora trava do turno)
wifi-qr-rotator.exe plaque [saida.pdf] # Gera a Placa A4 PDF com a senha atual
wifi-qr-rotator.exe update             # Verifica e aplica atualização via GitHub Releases
wifi-qr-rotator.exe uninstall          # Remove tarefa, bandeja e restaura papel de parede original
wifi-qr-rotator.exe version            # Exibe a versão instalada
```

---

## Roadmap Concluído

- [x] **`v1.0` – `v1.2.2`**: ZTE F6201B, Wallpaper QR offline via COM, Excel `.xlsx` formatado, Google Sheets guiado com `Copiar Código` e `Testar`, Auto-Update com SHA-256.
- [x] **`v1.3.0`**: Interface `RouterDriver`, Auto-detecção, Família ZTE, Huawei ONT, Modo Manual, Fila Offline e Multi-Monitor.
- [x] **`v1.4.0`**: Drivers Vivo Fibra, Nokia ONT e Claro Sagemcom, Ícone na Bandeja do Windows (System Tray) e Gerador de Placa A4 PDF.
- [x] **`v2.0.0`**: Drivers Intelbras, TP-Link, MikroTik e OpenWrt, Exportar/Importar Perfil de Franquia (sanitizado) e manifestos `winget` no Release.
