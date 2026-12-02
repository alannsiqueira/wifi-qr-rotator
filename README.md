# Wi-Fi QR Rotator

[![Release](https://img.shields.io/github/v/release/alannsiqueira/wifi-qr-rotator?color=006B4F&style=flat-square)](https://github.com/alannsiqueira/wifi-qr-rotator/releases/latest)
[![Build](https://img.shields.io/github/actions/workflow/status/alannsiqueira/wifi-qr-rotator/release.yml?style=flat-square&label=Windows%20Build)](https://github.com/alannsiqueira/wifi-qr-rotator/actions)
[![Platform](https://img.shields.io/badge/Windows-10%20%2F%2011%20(x64)-0078D6?style=flat-square)](https://github.com/alannsiqueira/wifi-qr-rotator/releases/latest)
[![Go](https://img.shields.io/badge/Go-1.23%20(Zero%20Deps)-00ADD8?style=flat-square)](https://go.dev)

Utilitário leve para **Windows 10/11** (um único `.exe` sem dependências e sem janela de console) que **rotaciona automaticamente a senha do Wi-Fi de clientes**, gera um **papel de parede dinâmico com QR Code 100% offline** sobre o logo da loja e registra o histórico em **Excel (`.xlsx`) formatado** e/ou **Google Sheets**.

---

## Principais Recursos

- **Instalação em 1 linha no PowerShell** — sem precisar instalar Go, Python, .NET ou qualquer runtime.
- **Roteador ZTE ZXHN F6201B (inicialmente suportado):**
  - Login autenticado (SHA-256 + AES-256-CBC + RSA PKCS#1 v1.5) e descoberta automática das redes Wi-Fi (`SSIDs`).
  - Mantém o **isolamento de clientes** (`VapIsolationEnable`) para proteger PDV e câmeras.
  - Faz **re-leitura pós-gravação** no roteador para confirmar 100% que a senha nova foi aplicada.
  - Credenciais salvas com criptografia nativa **Windows DPAPI**.
- **Papel de Parede Dinâmico (QR Code 100% offline):**
  - Sobrepõe um card limpo com QR Code padrão Wi-Fi (`WIFI:T:WPA;S:...;P:...;;`) sobre o arquivo de logo escolhido — **o arquivo original nunca é alterado**.
  - Detecta automaticamente a resolução real do monitor e aplica ao vivo via **Windows COM (`IDesktopWallpaper`)**.
- **Planilha Excel `.xlsx` formatada (criada automaticamente!) e/ou Google Sheets:**
  - **Local (`.xlsx`):** cria sozinho as abas **`Senha Atual`** (com banner verde, senha destacada e **QR Code PNG embutido 100% offline**) e **`Historico`** (zebrada). Também suporta `.csv`.
  - **Google Sheets (opcional):** código Apps Script embutido direto no painel com botão **Copiar Código**, chave secreta automática e botão **Testar** — sem precisar de OAuth na loja.
- **Agendamento + Auto-Update integrados:**
  - Registra a Tarefa Agendada oculta no Windows (`6h`, `diária`, `semanal` ou `horários personalizados`, com retry automático).
  - Avisa no painel quando existe versão nova no GitHub Releases, atualiza com **1 clique** (verificando `SHA-256`) e suporta atualização silenciosa em segundo plano.

---

## Capturas de Tela

### Painel Web Local de Configuração (`v1.2.2`)
![Painel de Configuração do Wi-Fi QR Rotator](docs/screenshots/painel-configuracao.png)

### Papel de Parede Dinâmico com QR Code (gerado 100% offline)
![Papel de Parede Dinâmico com QR Code](docs/screenshots/papel-de-parede-qr.png)

### Planilha Excel (`.xlsx`) gerada automaticamente (2 abas)
![Planilha Excel com abas Senha Atual e Historico](docs/screenshots/planilha-excel-qr.png)

---

## Instalação Rápida (Windows 10/11)

Abra o **PowerShell** e cole:

```powershell
irm https://raw.githubusercontent.com/alannsiqueira/wifi-qr-rotator/main/install.ps1 | iex
```

O instalador automaticamente:
1. Baixa o executável mais recente do **GitHub Releases** e valida o hash **`SHA-256`**.
2. Instala em `%LocalAppData%\WifiQrRotator`.
3. Cria os atalhos no Menu Iniciar (**Configurar**, **Trocar Senha Agora** e **Desinstalar**).
4. Abre o painel de configuração no navegador local (`127.0.0.1`).

> **Dica:** a partir da `v1.2.0`, você não precisa rodar o PowerShell novamente para atualizar — basta clicar em **`Verificar Atualizações` → `Atualizar Agora`** no próprio painel (ou deixar o auto-update em segundo plano ativado).

---

## Desinstalação Limpa

Remove a tarefa agendada, apaga o aplicativo e **restaura automaticamente o papel de parede original**:

```powershell
irm https://raw.githubusercontent.com/alannsiqueira/wifi-qr-rotator/main/uninstall.ps1 | iex
```

---

## Como Configurar o Google Sheets (Opcional)

Não é necessário criar projeto OAuth nem fazer login Google no PC da loja:

1. No painel do **Wi-Fi QR Rotator**, marque **`Enviar também para Google Sheets (nuvem)`**.
2. Abra uma planilha no Google Sheets *(pode ser uma planilha já existente ou uma nova vazia — o script cria as abas automaticamente)* e clique em **Extensões → Apps Script**.
3. Clique em **`Copiar Código do Google Sheets`** no painel do app, cole no Apps Script (**Ctrl+V**) e salve.
4. Clique em **Implantar → Nova implantação → App da Web**:
   - **Executar como:** `Eu`
   - **Quem pode acessar:** **`Qualquer pessoa`** *(a segurança é garantida pela chave `SECRET_TOKEN` exclusiva gerada automaticamente no código)*
5. Copie o link **`https://script.google.com/macros/s/.../exec`**, cole no painel e clique em **`Testar`**.

---

## Comandos CLI Disponíveis

```powershell
wifi-qr-rotator.exe setup              # Abre o painel web local de configuração
wifi-qr-rotator.exe run                # Executa a rotação respeitando a trava do turno
wifi-qr-rotator.exe run --force        # Força troca imediata (ignora trava do turno)
wifi-qr-rotator.exe update             # Verifica e aplica atualização via GitHub Releases
wifi-qr-rotator.exe uninstall          # Remove tarefa agendada e restaura papel de parede original
wifi-qr-rotator.exe version            # Exibe a versão instalada
```

---

## Arquitetura & Build (Desenvolvimento)

```text
cmd/wifi-qr-rotator/     # Entrypoint CLI/GUI (-H=windowsgui, sem janela preta)
internal/
  config/                # Configuração JSON + criptografia nativa Windows DPAPI
  router/                # Driver ZTE ZXHN F6201B (SHA-256 + AES-256-CBC + RSA)
  wallpaper/             # Renderização offline (QR Code + Go Fonts) + COM IDesktopWallpaper
  storage/               # Excel .xlsx formatado (excelize), CSV PT-BR e Google Sheets Webhook
  scheduler/             # Integração com Agendador de Tarefas do Windows
  updater/               # Auto-update via GitHub Releases com verificação SHA-256 e hot-swap
  webui/                 # Painel web embarcado (go:embed) + seletor nativo de arquivos Windows
.github/workflows/       # Build automático windows/amd64 + publicação de Release com SHA256SUMS
```

Para publicar uma nova versão, basta criar e enviar uma tag semver:

```powershell
git tag v1.3.0
git push origin v1.3.0
```
