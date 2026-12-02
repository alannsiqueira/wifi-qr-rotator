package plaque

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateA4PDFBytesAndFile(t *testing.T) {
	pdfBytes, err := GenerateA4PDFBytes(Options{
		SSID:         "ciablumenau",
		Password:     "cia98765",
		CardTitle:    "Wi-Fi Clientes",
		CardSubtitle: "Aponte a câmera do celular para conectar",
		ShowPassword: true,
		AccentHex:    "#A6CE39",
	})
	if err != nil {
		t.Fatalf("GenerateA4PDFBytes falhou: %v", err)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Error("saída não começa com cabeçalho %PDF-")
	}
	if len(pdfBytes) < 4096 {
		t.Errorf("PDF muito pequeno (%d bytes), possível falha de renderização", len(pdfBytes))
	}

	out := filepath.Join(t.TempDir(), "placa_teste.pdf")
	if err := GenerateA4PDFFile(Options{
		SSID:         "ciablumenau",
		Password:     "cia98765",
		ShowPassword: false,
	}, out); err != nil {
		t.Fatalf("GenerateA4PDFFile falhou: %v", err)
	}
	info, err := os.Stat(out)
	if err != nil || info.Size() < 4096 {
		t.Fatalf("arquivo PDF inválido: err=%v size=%v", err, info)
	}
}
