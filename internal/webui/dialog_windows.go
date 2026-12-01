//go:build windows

package webui

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func psSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func runDialogPS(psScript string) (string, error) {
	cmd := exec.Command("powershell.exe", "-STA", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-Command", psScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// BrowseImageFile abre o seletor nativo do Windows na frente do navegador para escolher a imagem de logo/fundo.
func BrowseImageFile(currentPath string) (string, error) {
	initDir := ""
	if strings.TrimSpace(currentPath) != "" {
		initDir = filepath.Dir(currentPath)
	}
	ps := fmt.Sprintf(`
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Windows.Forms
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
$owner.StartPosition = 'CenterScreen'
$owner.Width = 1; $owner.Height = 1; $owner.Opacity = 0
$dlg = New-Object System.Windows.Forms.OpenFileDialog
$dlg.Title = 'Selecionar imagem base de logo / papel de parede'
$dlg.Filter = 'Imagens (*.jpg;*.jpeg;*.png;*.bmp)|*.jpg;*.jpeg;*.png;*.bmp|Todos os arquivos (*.*)|*.*'
$initDir = %s
if ($initDir -and (Test-Path $initDir)) { $dlg.InitialDirectory = $initDir }
$res = $dlg.ShowDialog($owner)
$owner.Dispose()
if ($res -eq [System.Windows.Forms.DialogResult]::OK) { Write-Output $dlg.FileName }
`, psSingleQuote(initDir))
	return runDialogPS(ps)
}

// BrowseSpreadsheetFile abre o seletor nativo "Salvar como" do Windows para escolher onde salvar a planilha (.xlsx ou .csv).
func BrowseSpreadsheetFile(currentPath string) (string, error) {
	initDir := ""
	fileName := "wifi_clientes.xlsx"
	if strings.TrimSpace(currentPath) != "" {
		initDir = filepath.Dir(currentPath)
		fileName = filepath.Base(currentPath)
	}
	ps := fmt.Sprintf(`
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Windows.Forms
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
$owner.StartPosition = 'CenterScreen'
$owner.Width = 1; $owner.Height = 1; $owner.Opacity = 0
$dlg = New-Object System.Windows.Forms.SaveFileDialog
$dlg.Title = 'Escolher onde salvar a planilha de senhas Wi-Fi'
$dlg.Filter = 'Planilha Excel com QR Code (*.xlsx)|*.xlsx|Arquivo CSV simples (*.csv)|*.csv'
$dlg.DefaultExt = 'xlsx'
$dlg.FileName = %s
$initDir = %s
if ($initDir -and (Test-Path $initDir)) { $dlg.InitialDirectory = $initDir }
$res = $dlg.ShowDialog($owner)
$owner.Dispose()
if ($res -eq [System.Windows.Forms.DialogResult]::OK) { Write-Output $dlg.FileName }
`, psSingleQuote(fileName), psSingleQuote(initDir))
	return runDialogPS(ps)
}
