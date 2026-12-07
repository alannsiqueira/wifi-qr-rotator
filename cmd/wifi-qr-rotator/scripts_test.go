//go:build windows

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPowerShellScriptsNoBOMAndPureASCII garante que `irm ... | iex` funcione
// no Windows PowerShell 5.1 sem erro de BOM (\uFEFF#) nem mojibake Latin-1.
func TestPowerShellScriptsNoBOMAndPureASCII(t *testing.T) {
	bom := []byte{0xEF, 0xBB, 0xBF}
	for _, name := range []string{"install.ps1", "uninstall.ps1"} {
		p := filepath.Join("..", "..", name)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("falha ao ler %s: %v", name, err)
		}
		if bytes.HasPrefix(data, bom) {
			t.Errorf("%s contem UTF-8 BOM (quebra irm | iex no PowerShell 5.1)", name)
		}
		for i, b := range data {
			if b > 127 {
				t.Errorf("%s contem byte nao-ASCII 0x%02X no offset %d (causa mojibake no PowerShell 5.1)", name, b, i)
				break
			}
		}
	}
}

// TestInstallAndUninstallScriptsEndToEndPS51 executa `irm ... | iex` de verdade
// no Windows PowerShell 5.1 simulando um perfil brasileiro com acento, espaco
// e colchetes ("Usuário Loja [1]") e TEMP curto/separado, validando download,
// SHA-256, copia do .exe, criacao/limpeza de atalhos e desinstalacao completa.
func TestInstallAndUninstallScriptsEndToEndPS51(t *testing.T) {
	psExe, err := exec.LookPath("powershell.exe")
	if err != nil {
		t.Skip("powershell.exe nao disponivel")
	}

	installBytes, err := os.ReadFile(filepath.Join("..", "..", "install.ps1"))
	if err != nil {
		t.Fatalf("ler install.ps1 falhou: %v", err)
	}
	uninstallBytes, err := os.ReadFile(filepath.Join("..", "..", "uninstall.ps1"))
	if err != nil {
		t.Fatalf("ler uninstall.ps1 falhou: %v", err)
	}

	fakeExe := []byte("MZ-FAKE-WIFI-QR-ROTATOR-BINARY-FOR-E2E-TEST")
	sumArr := sha256.Sum256(fakeExe)
	sumHex := hex.EncodeToString(sumArr[:])

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/install.ps1":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write(installBytes)
		case "/uninstall.ps1":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write(uninstallBytes)
		case "/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v2.1.0-test",
				"assets": []map[string]string{
					{"name": "wifi-qr-rotator.exe", "browser_download_url": srv.URL + "/download/wifi-qr-rotator.exe"},
					{"name": "SHA256SUMS.txt", "browser_download_url": srv.URL + "/download/SHA256SUMS.txt"},
				},
			})
		case "/download/wifi-qr-rotator.exe":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(fakeExe)
		case "/download/SHA256SUMS.txt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = fmt.Fprintf(w, "%s  wifi-qr-rotator.exe\n", sumHex)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Simula pasta de perfil brasileira com acento, espaco e colchetes + TEMP curto estilo 8.3 ("USURIO~2")
	root := t.TempDir()
	userProfile := filepath.Join(root, "Usuário Loja [1]")
	localAppData := filepath.Join(userProfile, "AppData", "Local")
	appData := filepath.Join(userProfile, "AppData", "Roaming")
	shortTemp := filepath.Join(root, "USURIO~2", "Temp")
	for _, d := range []string{localAppData, appData, shortTemp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("MkdirAll %s falhou: %v", d, err)
		}
	}

	// Planta atalhos legados com "Bandeja" para confirmar que o instalador remove ambos
	startDir := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Wi-Fi QR Rotator")
	startupDir := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup")
	_ = os.MkdirAll(startDir, 0o755)
	_ = os.MkdirAll(startupDir, 0o755)
	oldStart := filepath.Join(startDir, "Wi-Fi QR Rotator (Bandeja).lnk")
	oldStartup := filepath.Join(startupDir, "Wi-Fi QR Rotator Bandeja.lnk")
	_ = os.WriteFile(oldStart, []byte("legacy"), 0o644)
	_ = os.WriteFile(oldStartup, []byte("legacy"), 0o644)

	runPS := func(command string) (string, error) {
		cmd := exec.Command(psExe, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", command)
		env := append([]string{}, os.Environ()...)
		env = append(env,
			"LOCALAPPDATA="+localAppData,
			"APPDATA="+appData,
			"TEMP="+shortTemp,
			"TMP="+shortTemp,
			"WIFI_QR_RELEASE_URL="+srv.URL+"/releases/latest",
			"WIFI_QR_NO_LAUNCH=1",
		)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// 1. Executa EXATAMENTE `irm <url>/install.ps1 | iex` no PowerShell 5.1
	out, err := runPS(fmt.Sprintf("irm '%s/install.ps1' | iex", srv.URL))
	if err != nil {
		t.Fatalf("irm install.ps1 | iex falhou: %v\nSaida:\n%s", err, out)
	}
	if !strings.Contains(out, "SHA-256 verificado com sucesso") {
		t.Errorf("saida do instalador nao confirmou SHA-256:\n%s", out)
	}

	installedExe := filepath.Join(localAppData, "WifiQrRotator", "wifi-qr-rotator.exe")
	gotBytes, err := os.ReadFile(installedExe)
	if err != nil {
		t.Fatalf("executavel nao foi instalado em %s: %v", installedExe, err)
	}
	if !bytes.Equal(gotBytes, fakeExe) {
		t.Fatalf("conteudo do executavel instalado diverge do baixado")
	}

	// Verifica remocao dos atalhos legados e criacao dos novos atalhos limpos
	if _, err := os.Stat(oldStart); !os.IsNotExist(err) {
		t.Errorf("atalho legado do Menu Iniciar nao foi removido: %s", oldStart)
	}
	if _, err := os.Stat(oldStartup); !os.IsNotExist(err) {
		t.Errorf("atalho legado do Startup nao foi removido: %s", oldStartup)
	}
	for _, wantLnk := range []string{
		filepath.Join(startDir, "Wi-Fi QR Rotator.lnk"),
		filepath.Join(startDir, "Configurar Wi-Fi QR Rotator.lnk"),
		filepath.Join(startDir, "Trocar Senha Wi-Fi Agora.lnk"),
		filepath.Join(startDir, "Desinstalar Wi-Fi QR Rotator.lnk"),
		filepath.Join(startupDir, "Wi-Fi QR Rotator.lnk"),
	} {
		if info, err := os.Stat(wantLnk); err != nil || info.Size() == 0 {
			t.Errorf("atalho esperado ausente ou vazio: %s (err=%v)", wantLnk, err)
		}
	}

	// 2. Executa EXATAMENTE `irm <url>/uninstall.ps1 | iex` no PowerShell 5.1
	outUn, err := runPS(fmt.Sprintf("irm '%s/uninstall.ps1' | iex", srv.URL))
	if err != nil {
		t.Fatalf("irm uninstall.ps1 | iex falhou: %v\nSaida:\n%s", err, outUn)
	}
	if _, err := os.Stat(filepath.Join(localAppData, "WifiQrRotator")); !os.IsNotExist(err) {
		t.Errorf("pasta de instalacao nao foi removida pelo uninstall.ps1")
	}
	if _, err := os.Stat(filepath.Join(startupDir, "Wi-Fi QR Rotator.lnk")); !os.IsNotExist(err) {
		t.Errorf("atalho do Startup nao foi removido pelo uninstall.ps1")
	}
}
