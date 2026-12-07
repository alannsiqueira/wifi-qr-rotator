# Instalador em 1 linha - Wi-Fi QR Rotator
# Uso: irm https://raw.githubusercontent.com/alannsiqueira/wifi-qr-rotator/main/install.ps1 | iex

$ErrorActionPreference = "Stop"
try { [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12 } catch {}

$Repo       = "alannsiqueira/wifi-qr-rotator"
$InstallDir = Join-Path $env:LOCALAPPDATA "WifiQrRotator"
$ExePath    = Join-Path $InstallDir "wifi-qr-rotator.exe"
$StartDir   = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Wi-Fi QR Rotator"

Write-Host ""
Write-Host "=== Instalando Wi-Fi QR Rotator ($Repo) ===" -ForegroundColor Green

[System.IO.Directory]::CreateDirectory($InstallDir) | Out-Null

# 1. Consultar ultimo release no GitHub
$headers = @{ "User-Agent" = "WifiQrRotator-Installer" }
$releaseUrl = if ($env:WIFI_QR_RELEASE_URL) { $env:WIFI_QR_RELEASE_URL } else { "https://api.github.com/repos/$Repo/releases/latest" }
Write-Host "Buscando ultima versao no GitHub Releases..."
$rel = Invoke-RestMethod -Uri $releaseUrl -Headers $headers -TimeoutSec 20

$exeAsset = $rel.assets | Where-Object { $_.name -eq "wifi-qr-rotator.exe" } | Select-Object -First 1
if (-not $exeAsset) {
    throw "Asset 'wifi-qr-rotator.exe' nao encontrado no release $($rel.tag_name)."
}
$sumAsset = $rel.assets | Where-Object { $_.name -eq "SHA256SUMS.txt" } | Select-Object -First 1

# 2. Encerrar instancia anterior (se houver) para permitir atualizacao limpa
if (-not $env:WIFI_QR_NO_LAUNCH) {
    Get-Process -Name "wifi-qr-rotator" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 400
}

# 3. Baixar executavel via .NET direto na pasta final (imune a TEMP 8.3, acentos e colchetes no nome do usuario)
$tmpExe = Join-Path $InstallDir "wifi-qr-rotator.download.tmp"
if ([System.IO.File]::Exists($tmpExe)) { [System.IO.File]::Delete($tmpExe) }
Write-Host "Baixando $($rel.tag_name)..."
$wc = New-Object System.Net.WebClient
$wc.Headers.Add("User-Agent", "WifiQrRotator-Installer")
try {
    $wc.DownloadFile($exeAsset.browser_download_url, $tmpExe)
} finally {
    $wc.Dispose()
}

if ($sumAsset) {
    $sumsRaw = Invoke-RestMethod -Uri $sumAsset.browser_download_url -Headers $headers -TimeoutSec 15
    $sumsText = if ($sumsRaw -is [byte[]]) { [System.Text.Encoding]::ASCII.GetString($sumsRaw) } else { [string]$sumsRaw }
    if ($sumsText -match '([a-fA-F0-9]{64})\s+wifi-qr-rotator\.exe') {
        $expected = $Matches[1].ToLower()
        $sha = [System.Security.Cryptography.SHA256]::Create()
        $fs = [System.IO.File]::OpenRead($tmpExe)
        try {
            $actual = ([BitConverter]::ToString($sha.ComputeHash($fs)) -replace '-', '').ToLower()
        } finally {
            $fs.Dispose()
            $sha.Dispose()
        }
        if ($actual -ne $expected) {
            if ([System.IO.File]::Exists($tmpExe)) { [System.IO.File]::Delete($tmpExe) }
            throw "Verificacao SHA-256 falhou! Esperado=$expected, Obtido=$actual"
        }
        Write-Host "SHA-256 verificado com sucesso ($actual)." -ForegroundColor Cyan
    }
}

[System.IO.File]::Copy($tmpExe, $ExePath, $true)
if ([System.IO.File]::Exists($tmpExe)) { [System.IO.File]::Delete($tmpExe) }

# 4. Criar atalhos no Menu Iniciar
[System.IO.Directory]::CreateDirectory($StartDir) | Out-Null
$wsh = New-Object -ComObject WScript.Shell

$shortcuts = @(
    @{ Name = "Wi-Fi QR Rotator.lnk";            Args = "tray";      Desc = "Iniciar Wi-Fi QR Rotator" },
    @{ Name = "Configurar Wi-Fi QR Rotator.lnk"; Args = "setup";     Desc = "Abrir painel de configuracao do Wi-Fi QR Rotator" },
    @{ Name = "Trocar Senha Wi-Fi Agora.lnk";    Args = "run --force --reason `"Troca manual`""; Desc = "Rotacionar senha Wi-Fi e atualizar papel de parede agora" },
    @{ Name = "Desinstalar Wi-Fi QR Rotator.lnk"; Args = "uninstall"; Desc = "Remover agendamento e restaurar papel de parede original" }
)

$oldStartLnk = Join-Path $StartDir "Wi-Fi QR Rotator (Bandeja).lnk"
if ([System.IO.File]::Exists($oldStartLnk)) { [System.IO.File]::Delete($oldStartLnk) }

foreach ($s in $shortcuts) {
    $lnk = $wsh.CreateShortcut((Join-Path $StartDir $s.Name))
    $lnk.TargetPath = $ExePath
    $lnk.Arguments = $s.Args
    $lnk.WorkingDirectory = $InstallDir
    $lnk.Description = $s.Desc
    $lnk.Save()
}

# 5. Criar atalho na pasta Inicializar do Windows (inicia silenciosamente ao ligar)
$StartupDir = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Startup"
[System.IO.Directory]::CreateDirectory($StartupDir) | Out-Null
$oldStartupLnk = Join-Path $StartupDir "Wi-Fi QR Rotator Bandeja.lnk"
if ([System.IO.File]::Exists($oldStartupLnk)) { [System.IO.File]::Delete($oldStartupLnk) }
$trayLnk = $wsh.CreateShortcut((Join-Path $StartupDir "Wi-Fi QR Rotator.lnk"))
$trayLnk.TargetPath = $ExePath
$trayLnk.Arguments = "tray"
$trayLnk.WorkingDirectory = $InstallDir
$trayLnk.Description = "Wi-Fi QR Rotator"
$trayLnk.Save()

Write-Host ""
Write-Host "Instalacao concluida em: $InstallDir" -ForegroundColor Green

if (-not $env:WIFI_QR_NO_LAUNCH) {
    Write-Host "Iniciando Wi-Fi QR Rotator e assistente de configuracao no navegador..." -ForegroundColor Yellow
    Start-Process -FilePath $ExePath -ArgumentList "tray"
    Start-Process -FilePath $ExePath -ArgumentList "setup"
}