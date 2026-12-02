package plaque

import (
	"bytes"
	"testing"
)

func TestGenerateA4PDFBytes(t *testing.T) {
	b, err := GenerateA4PDFBytes(Options{
		SSID:         "ciablumenau",
		Password:     "cia48291",
		CardTitle:    "Wi-Fi Clientes",
		CardSubtitle: "Aponte a câmera para conectar",
		ShowPassword: true,
		AccentHex:    "#A6CE39",
	})
	if err != nil {
		t.Fatalf("GenerateA4PDFBytes failed: %v", err)
	}
	if len(b) < 1000 || !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatalf("invalid PDF output (len=%d)", len(b))
	}
}
