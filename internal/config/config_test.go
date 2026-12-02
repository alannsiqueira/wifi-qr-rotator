package config

import (
	"os"
	"testing"
)

func TestLoadStripsUTF8BOM(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	cfgPath, err := ConfigPath()
	if err != nil {
		t.Fatalf("ConfigPath falhou: %v", err)
	}
	bom := []byte{0xEF, 0xBB, 0xBF}
	payload := append(bom, []byte(`{"router":{"model":"zte_f6201b","ssid":"loja_bom"},"wallpaper":{"card_title":"Wi-Fi BOM"}}`)...)
	if err := os.WriteFile(cfgPath, payload, 0o600); err != nil {
		t.Fatalf("WriteFile falhou: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load falhou com UTF-8 BOM: %v", err)
	}
	if cfg.Router.SSID != "loja_bom" || cfg.Wallpaper.CardTitle != "Wi-Fi BOM" {
		t.Errorf("campos inesperados após Load com BOM: ssid=%q title=%q", cfg.Router.SSID, cfg.Wallpaper.CardTitle)
	}
}

func TestSaveLoadDPAPIRoundTrip(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	cfg := DefaultConfig()
	cfg.Router.SSID = "ciablumenau"
	if err := cfg.SetRouterPassword("S3nh@Fort3!"); err != nil {
		t.Fatalf("SetRouterPassword falhou: %v", err)
	}
	if err := cfg.SetGoogleSheetsToken("token_abc_123"); err != nil {
		t.Fatalf("SetGoogleSheetsToken falhou: %v", err)
	}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save falhou: %v", err)
	}

	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load falhou: %v", err)
	}
	gotPass, err := loaded.GetRouterPassword()
	if err != nil || gotPass != "S3nh@Fort3!" {
		t.Errorf("GetRouterPassword = %q (err=%v), esperado S3nh@Fort3!", gotPass, err)
	}
	gotTok, err := loaded.GetGoogleSheetsToken()
	if err != nil || gotTok != "token_abc_123" {
		t.Errorf("GetGoogleSheetsToken = %q (err=%v), esperado token_abc_123", gotTok, err)
	}
}
