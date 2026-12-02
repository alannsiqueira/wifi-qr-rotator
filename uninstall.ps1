# Desinstalador completo — Wi-Fi QR Rotator
# Uso: irm https://raw.githubusercontent.com/alannsiqueira/wifi-qr-rotator/main/uninstall.ps1 | iex

$ErrorActionPreference = "Continue"

$InstallDir = Join-Path $env:LOCALAPPDATA "WifiQrRotator"
$ExePath    = Join-Path $InstallDir "wifi-qr-rotator.exe"
$StartDir   = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Wi-Fi QR Rotator"

Write-Host "=== Desinstalando Wi-Fi QR Rotator ===" -ForegroundColor Yellow

Get-Process -Name "wifi-qr-rotator" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Milliseconds 300

if (Test-Path $ExePath) {
    & $ExePath uninstall
    Start-Sleep -Seconds 1
} else {
    Unregister-ScheduledTask -TaskName "WifiQrRotatorAuto" -Confirm:$false -ErrorAction SilentlyContinue
    Remove-Item -Path $StartDir -Recurse -Force -ErrorAction SilentlyContinue
    Remove-Item -Path (Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Startup\Wi-Fi QR Rotator.lnk") -Force -ErrorAction SilentlyContinue
    Remove-Item -Path (Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Startup\Wi-Fi QR Rotator Bandeja.lnk") -Force -ErrorAction SilentlyContinue
}

if (Test-Path $InstallDir) {
    Remove-Item -Path $InstallDir -Recurse -Force -ErrorAction SilentlyContinue
}

Write-Host "Wi-Fi QR Rotator removido com sucesso e papel de parede original restaurado!" -ForegroundColor Green
