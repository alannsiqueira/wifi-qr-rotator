package router

import "testing"

func TestZteCryptoRoundTrip(t *testing.T) {
	enc, err := zteAESEncrypt("cia48704", "1234567890123456", "6543210987654321")
	if err != nil {
		t.Fatalf("zteAESEncrypt error: %v", err)
	}
	dec, err := zteAESDecrypt(enc, "1234567890123456", "6543210987654321")
	if err != nil {
		t.Fatalf("zteAESDecrypt error: %v", err)
	}
	if dec != "cia48704" {
		t.Fatalf("expected cia48704, got %q", dec)
	}

	rsaOut, err := zteRSAEncrypt("1234567890123456+6543210987654321")
	if err != nil || rsaOut == "" {
		t.Fatalf("zteRSAEncrypt failed: %v", err)
	}
}

func TestDecodeHexEscapes(t *testing.T) {
	got := decodeHexEscapes(`\x41\x42\x31`)
	if got != "AB1" {
		t.Fatalf("expected AB1, got %q", got)
	}
}

func TestGenerateEasyPassword(t *testing.T) {
	pw, err := GenerateEasyPassword("cia", 5, "cia12345")
	if err != nil {
		t.Fatalf("GenerateEasyPassword error: %v", err)
	}
	if len(pw) < 8 || pw == "cia12345" {
		t.Fatalf("invalid generated password: %q", pw)
	}
}
