# Desinstalador completo - Wi-Fi QR Rotator
# Uso: irm https://raw.githubusercontent.com/alannsiqueira/wifi-qr-rotator/main/uninstall.ps1 | iex

$ErrorActionPreference = "Continue"

$InstallDir = Join-Path $env:LOCALAPPDATA "WifiQrRotator"
$ExePath    = Join-Path $InstallDir "wifi-qr-rotator.exe"
$StartDir   = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Wi-Fi QR Rotator"
$StartupDir = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Startup"

Write-Host "=== Desinstalando Wi-Fi QR Rotator ===" -ForegroundColor Yellow

if (-not $env:WIFI_QR_NO_LAUNCH) {
    Get-Process -Name "wifi-qr-rotator" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 300
}

if ((-not $env:WIFI_QR_NO_LAUNCH) -and [System.IO.File]::Exists($ExePath)) {
    & $ExePath uninstall
    Start-Sleep -Seconds 1
} else {
    if (-not $env:WIFI_QR_NO_LAUNCH) {
        Unregister-ScheduledTask -TaskName "WifiQrRotatorAuto" -Confirm:$false -ErrorAction SilentlyContinue
    }
    if ([System.IO.Directory]::Exists($StartDir)) {
        [System.IO.Directory]::Delete($StartDir, $true)
    }
    foreach ($n in @("Wi-Fi QR Rotator.lnk", "Wi-Fi QR Rotator Bandeja.lnk")) {
        $p = Join-Path $StartupDir $n
        if ([System.IO.File]::Exists($p)) { [System.IO.File]::Delete($p) }
    }
}

if ([System.IO.Directory]::Exists($InstallDir)) {
    [System.IO.Directory]::Delete($InstallDir, $true)
}

Write-Host "Wi-Fi QR Rotator removido com sucesso e papel de parede original restaurado!" -ForegroundColor Green