# Wi-Fi QR Rotator (Windows + ZTE ZXHN F6201B)

Utilitário leve em **Go** (1 único `.exe`, zero dependências) que:
- Rotaciona automaticamente a senha do Wi-Fi de clientes no roteador **ZTE ZXHN F6201B** (com verificação pós-gravação).
- Gera **100% offline** um papel de parede dinâmico com **QR Code Wi-Fi** sobre o arquivo de logo da loja (mantendo o arquivo original intacto) e aplica ao vivo no Windows via `IDesktopWallpaper` COM.
- Grava o histórico em **planilha local (`.csv` compatível com Excel PT-BR)** e/ou **Google Sheets** (via Apps Script Webhook, sem precisar de OAuth).
- Protege a senha do roteador com criptografia nativa **Windows DPAPI** e cria a **Tarefa Agendada** invisível no Windows.

---

## Instalação em 1 linha (qualquer Windows 10/11)

Abra o **PowerShell** e execute:

```powershell
irm https://raw.githubusercontent.com/alannsiqueira/wifi-qr-rotator/main/install.ps1 | iex
```

O instalador baixa a última versão compilada do GitHub Releases, verifica o `SHA-256`, instala em `%LocalAppData%\WifiQrRotator`, cria os atalhos no Menu Iniciar e abre o **assistente visual no navegador local**.

### Desinstalação limpa (restaura o papel de parede original)

```powershell
irm https://raw.githubusercontent.com/alannsiqueira/wifi-qr-rotator/main/uninstall.ps1 | iex
```

---

## Como publicar a primeira versão (v1.0.0) no GitHub

No diretório do projeto:

```powershell
git init
git branch -M main
git add .
git commit -m "feat: versao inicial v1.0.0 do Wi-Fi QR Rotator"
git remote add origin https://github.com/alannsiqueira/wifi-qr-rotator.git
git push -u origin main

# Dispara o build automatico do .exe no GitHub Actions e cria o Release v1.0.0:
git tag v1.0.0
git push origin v1.0.0
```

Em ~1 minuto o **GitHub Actions** compila `wifi-qr-rotator.exe` + `SHA256SUMS.txt` e publica em **Releases** — a partir daí o comando `irm ... | iex` já funciona em qualquer PC!

---

## Integração opcional com Google Sheets (sem login/OAuth na loja)

1. Abra sua planilha no Google Sheets → **Extensões → Apps Script**.
2. Cole o conteúdo de [`extras/google_apps_script.gs`](extras/google_apps_script.gs).
3. Clique em **Implantar → Nova implantação → App da Web** (*Executar como: Eu* / *Acesso: Qualquer pessoa*).
4. Copie a URL `https://script.google.com/macros/s/.../exec` e cole no painel de configuração do **Wi-Fi QR Rotator**.
