package config

import (
	"strings"
	"testing"
)

func TestExportAndImportProfileSanitizesSecrets(t *testing.T) {
	src := DefaultConfig()
	src.Router.Model = "huawei_ont"
	src.Router.PasswordEncrypted = "SUPER_SECRET_DPAPI_BLOB"
	src.Router.PasswordPrefix = "loja"
	src.Router.PasswordDigitCount = 6
	src.Storage.GoogleSheetsURL = "https://script.google.com/macros/s/SECRET_URL/exec"
	src.Storage.GoogleSheetsToken = "SUPER_SECRET_SHEETS_TOKEN"
	src.Wallpaper.CardTitle = "Wi-Fi Franquia"
	src.Wallpaper.AccentHex = "#123456"

	raw, err := ExportProfile(src)
	if err != nil {
		t.Fatalf("ExportProfile error: %v", err)
	}
	txt := string(raw)
	for _, forbidden := range []string{"SUPER_SECRET_DPAPI_BLOB", "SUPER_SECRET_SHEETS_TOKEN", "SECRET_URL"} {
		if strings.Contains(txt, forbidden) {
			t.Fatalf("exported profile leaked secret %q!", forbidden)
		}
	}

	dst := DefaultConfig()
	dst.Router.PasswordEncrypted = "KEEP_LOCAL_CRED"
	dst.Router.SSID = "loja-filial-02"
	if err := ImportProfile(dst, raw); err != nil {
		t.Fatalf("ImportProfile error: %v", err)
	}
	if dst.Router.Model != "huawei_ont" || dst.Router.PasswordPrefix != "loja" || dst.Wallpaper.CardTitle != "Wi-Fi Franquia" {
		t.Fatalf("profile fields not imported cleanly: %+v", dst)
	}
	if dst.Router.PasswordEncrypted != "KEEP_LOCAL_CRED" || dst.Router.SSID != "loja-filial-02" {
		t.Fatalf("local credentials/SSID should be preserved on import")
	}
}
