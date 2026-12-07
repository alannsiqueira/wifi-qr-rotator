//go:build windows

package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alannsiqueira/wifi-qr-rotator/internal/config"
)

func TestWebUIGetIndexHasCustomFavicon(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	h := NewHandler("v2.0.3-test", "", func() error { return nil })

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status=%d, esperado 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `rel="icon"`) || !strings.Contains(body, "data:image/svg+xml") {
		t.Error("HTML do painel não contém o favicon SVG embutido")
	}
	for _, marker := range []string{`id="initialLoader"`, `id="actionOverlay"`, `id="toastStack"`, `id="previewLoader"`, `id="rPassSavedBadge"`, `id="dirtyBadge"`, `id="displayModePills"`, `setDisplayMode`, `applyWallpaperOnly`, `openActionOverlay`, `setBtnLoading`} {
		if !strings.Contains(body, marker) {
			t.Errorf("HTML do painel não contém elemento/função de loading esperado: %s", marker)
		}
	}
}

func TestWebUIGetConfigSanitizesSecrets(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	cfg := config.DefaultConfig()
	cfg.Router.IP = "192.168.1.1"
	cfg.Router.SSID = "loja_teste"
	if err := cfg.SetRouterPassword("SuperSecreta123!"); err != nil {
		t.Fatalf("SetRouterPassword falhou: %v", err)
	}
	if err := cfg.SetGoogleSheetsToken("tok_secreto_999"); err != nil {
		t.Fatalf("SetGoogleSheetsToken falhou: %v", err)
	}
	if err := config.Save(cfg); err != nil {
		t.Fatalf("Save config falhou: %v", err)
	}

	h := NewHandler("v2.0.3-test", "", func() error { return nil })
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/config status=%d body=%s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Version           string           `json:"version"`
		Config            config.AppConfig `json:"config"`
		HasRouterPassword bool             `json:"has_router_password"`
		HasSheetsToken    bool             `json:"has_sheets_token"`
		Drivers           []any            `json:"drivers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if resp.Version != "v2.0.3-test" {
		t.Errorf("version=%q, esperado v2.0.3-test", resp.Version)
	}
	if !resp.HasRouterPassword || !resp.HasSheetsToken {
		t.Errorf("esperado flags has_router_password e has_sheets_token verdadeiras")
	}
	if resp.Config.Router.PasswordEncrypted != "" {
		t.Error("VAZAMENTO: PasswordEncrypted não foi sanitizado em /api/config")
	}
	if resp.Config.Storage.GoogleSheetsToken != "" {
		t.Error("VAZAMENTO: GoogleSheetsToken não foi sanitizado em /api/config")
	}
	if len(resp.Drivers) == 0 {
		t.Error("lista de drivers vazia em /api/config")
	}
}

func TestWebUIProfileExportAndImportPreservesCredentials(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	cfg := config.DefaultConfig()
	cfg.Router.IP = "192.168.10.1"
	cfg.Router.SSID = "filial_blumenau"
	cfg.Storage.GoogleSheetsURL = "https://script.google.com/macros/s/segredo/exec"
	cfg.Wallpaper.CardTitle = "Wi-Fi Franquia"
	if err := cfg.SetRouterPassword("SenhaLocalLoja!"); err != nil {
		t.Fatalf("SetRouterPassword falhou: %v", err)
	}
	if err := cfg.SetGoogleSheetsToken("tok_filial_777"); err != nil {
		t.Fatalf("SetGoogleSheetsToken falhou: %v", err)
	}
	if err := config.Save(cfg); err != nil {
		t.Fatalf("Save falhou: %v", err)
	}

	h := NewHandler("v2.0.3-test", "", func() error { return nil })

	// 1. Exportar perfil (deve remover credenciais, tokens, SSID da filial e planilha)
	expReq := httptest.NewRequest(http.MethodGet, "/api/profile/export", nil)
	expRec := httptest.NewRecorder()
	h.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("GET /api/profile/export status=%d", expRec.Code)
	}
	exported := expRec.Body.Bytes()
	expText := string(exported)
	for _, forbidden := range []string{"SenhaLocalLoja", cfg.Router.PasswordEncrypted, "tok_filial_777", cfg.Storage.GoogleSheetsToken, "filial_blumenau", "script.google.com"} {
		if forbidden != "" && strings.Contains(expText, forbidden) {
			t.Errorf("perfil exportado vazou dado local sensível: %q", forbidden)
		}
	}

	// 2. Importar perfil com novo título e confirmar que credenciais, SSID e planilha locais foram preservados
	mod := bytes.ReplaceAll(exported, []byte("Wi-Fi Franquia"), []byte("Wi-Fi Loja Nova"))
	impReq := httptest.NewRequest(http.MethodPost, "/api/profile/import", bytes.NewReader(mod))
	impRec := httptest.NewRecorder()
	h.ServeHTTP(impRec, impReq)
	if impRec.Code != http.StatusOK {
		t.Fatalf("POST /api/profile/import status=%d body=%s", impRec.Code, impRec.Body.String())
	}

	reloaded, err := config.Load()
	if err != nil {
		t.Fatalf("Load pós-import falhou: %v", err)
	}
	if reloaded.Wallpaper.CardTitle != "Wi-Fi Loja Nova" {
		t.Errorf("CardTitle=%q, esperado Wi-Fi Loja Nova", reloaded.Wallpaper.CardTitle)
	}
	gotPass, err := reloaded.GetRouterPassword()
	if err != nil || gotPass != "SenhaLocalLoja!" {
		t.Errorf("senha local não foi preservada após import: got=%q err=%v", gotPass, err)
	}
	if reloaded.Router.SSID != "filial_blumenau" {
		t.Errorf("SSID da filial alterado indevidamente: %q", reloaded.Router.SSID)
	}
	if reloaded.Storage.GoogleSheetsURL != "https://script.google.com/macros/s/segredo/exec" {
		t.Errorf("GoogleSheetsURL alterado indevidamente: %q", reloaded.Storage.GoogleSheetsURL)
	}
}

func TestWebUIMethodEnforcementAndBadJSON(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	h := NewHandler("v2.0.3-test", "", func() error { return nil })

	cases := []struct {
		method string
		path   string
		body   string
		want   int
	}{
		{http.MethodGet, "/api/profile/import", "", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/profile/import", "{invalido", http.StatusBadRequest},
		{http.MethodGet, "/api/uninstall", "", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/autodetect", "", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/apply-wallpaper", "", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/apply-wallpaper", "", http.StatusBadRequest},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s %s status=%d, esperado %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

func TestWebUIStartBackgroundLifecycle(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	urlStr, closeFn, err := StartBackground("v2.0.3-test", "", func() error { return nil })
	if err != nil {
		t.Fatalf("StartBackground falhou: %v", err)
	}
	defer closeFn()

	resp, err := http.Get(urlStr + "/api/config")
	if err != nil {
		t.Fatalf("GET %s/api/config falhou: %v", urlStr, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status=%d, esperado 200", resp.StatusCode)
	}
}

func TestWebUISavePreservesDPAPIPasswordWhenBlank(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	cfg := config.DefaultConfig()
	cfg.Router.IP = "192.168.1.1"
	cfg.Router.SSID = "LojaTeste"
	if err := cfg.SetRouterPassword("SenhaIntacta!99"); err != nil {
		t.Fatalf("SetRouterPassword falhou: %v", err)
	}
	if err := config.Save(cfg); err != nil {
		t.Fatalf("Save inicial falhou: %v", err)
	}

	h := NewHandler("v2.1.4-test", "", func() error { return nil })
	payload := `{"auto_update":true,"tray":{"start_with_windows":false},"router":{"model":"zte_f6201b","ip":"192.168.1.1","username":"user","password_plain":"","ssid":"LojaTeste","password_prefix":"cia","password_digit_count":5,"max_users":32,"isolate_clients":true},"wallpaper":{"enabled":true,"card_title":"Novo Titulo","card_subtitle":"Sub","position":"bottom-right","show_password":true,"accent_hex":"#A6CE39"},"storage":{"local_csv_enabled":false},"schedule":{"enabled":false}}`
	req := httptest.NewRequest(http.MethodPost, "/api/save", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/save status=%d body=%s", rec.Code, rec.Body.String())
	}

	reloaded, err := config.Load()
	if err != nil {
		t.Fatalf("Load pos-save falhou: %v", err)
	}
	if reloaded.Wallpaper.CardTitle != "Novo Titulo" {
		t.Errorf("CardTitle=%q, esperado Novo Titulo", reloaded.Wallpaper.CardTitle)
	}
	gotPass, err := reloaded.GetRouterPassword()
	if err != nil || gotPass != "SenhaIntacta!99" {
		t.Errorf("senha DPAPI nao foi preservada ao salvar com campo em branco: got=%q err=%v", gotPass, err)
	}
}

func TestWebUISaveRestoresWallpaperOnWidgetOnlyMode(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	cfg := config.DefaultConfig()
	cfg.Router.SSID = "LojaTeste"
	cfg.Wallpaper.Enabled = true
	cfg.Wallpaper.CurrentFile = `C:\temp\wallpaper_wifi_old.jpg`
	cfg.Wallpaper.OriginalWallpaper = ""
	cfg.Wallpaper.BaseLogoPath = ""
	if err := config.Save(cfg); err != nil {
		t.Fatalf("Save inicial falhou: %v", err)
	}

	h := NewHandler("v2.2.2-test", "", func() error { return nil })
	payload := `{"auto_update":true,"tray":{"start_with_windows":false,"qr_widget_enabled":true},"router":{"model":"zte_f6201b","ip":"192.168.1.1","username":"user","password_plain":"","ssid":"LojaTeste","password_prefix":"cia","password_digit_count":5,"max_users":32,"isolate_clients":true},"wallpaper":{"enabled":false,"card_title":"Wi-Fi Clientes","card_subtitle":"Sub","position":"bottom-right","show_password":true,"accent_hex":"#A6CE39"},"storage":{"local_csv_enabled":false},"schedule":{"enabled":false}}`
	req := httptest.NewRequest(http.MethodPost, "/api/save", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/save status=%d body=%s", rec.Code, rec.Body.String())
	}

	var resp struct {
		WallpaperRestored bool   `json:"wallpaper_restored"`
		Message           string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON invalido: %v", err)
	}
	if !resp.WallpaperRestored {
		t.Errorf("esperado wallpaper_restored=true ao trocar para So Widget QR (resp=%+v)", resp)
	}
	reloaded, err := config.Load()
	if err != nil {
		t.Fatalf("Load pos-save falhou: %v", err)
	}
	if reloaded.Wallpaper.Enabled || !reloaded.Tray.QRWidgetEnabled || reloaded.Wallpaper.CurrentFile != "" {
		t.Errorf("estado inesperado pos-widget-only: wpEnabled=%v qrWidget=%v curFile=%q", reloaded.Wallpaper.Enabled, reloaded.Tray.QRWidgetEnabled, reloaded.Wallpaper.CurrentFile)
	}
}
