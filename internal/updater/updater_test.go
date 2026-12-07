package updater

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		cur, lat string
		want     bool
	}{
		{"v1.1.0", "v1.2.0", true},
		{"v1.2.0", "v1.2.0", false},
		{"v1.2.0", "v1.1.9", false},
		{"v1.2.0", "v2.0.0", true},
		{"v1.0.0-dev", "v1.0.0", true},
		{"v1.2.1", "v1.2.10", true},
	}
	for _, tc := range cases {
		if got := IsNewerVersion(tc.cur, tc.lat); got != tc.want {
			t.Errorf("IsNewerVersion(%q, %q) = %v, want %v", tc.cur, tc.lat, got, tc.want)
		}
	}
}

// TestSwapExecutableWhenOldIsLocked reproduz o cenario real do Windows onde
// wifi-qr-rotator.exe.old ainda esta bloqueado por uma instancia anterior da bandeja,
// garantindo que o hot-swap usa nome .old unico e nao falha com "Acesso negado".
func TestSwapExecutableWhenOldIsLocked(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Usuário [1]")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll falhou: %v", err)
	}

	exePath := filepath.Join(dir, "wifi-qr-rotator.exe")
	newPath := filepath.Join(dir, "wifi-qr-rotator.exe.new.1")
	lockedOldPath := exePath + ".old"

	if err := os.WriteFile(exePath, []byte("v2.1.1"), 0o644); err != nil {
		t.Fatalf("WriteFile exe falhou: %v", err)
	}
	if err := os.WriteFile(newPath, []byte("v2.1.3"), 0o644); err != nil {
		t.Fatalf("WriteFile new falhou: %v", err)
	}
	if err := os.WriteFile(lockedOldPath, []byte("v2.1.0-locked"), 0o644); err != nil {
		t.Fatalf("WriteFile locked old falhou: %v", err)
	}

	// Mantem handle aberto no .old simulando processo anterior bloqueando o arquivo no Windows
	lockFile, err := os.OpenFile(lockedOldPath, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("OpenFile lock falhou: %v", err)
	}

	if err := swapExecutable(exePath, newPath); err != nil {
		lockFile.Close()
		t.Fatalf("swapExecutable falhou mesmo com .old unico: %v", err)
	}

	got, err := os.ReadFile(exePath)
	if err != nil || string(got) != "v2.1.3" {
		lockFile.Close()
		t.Fatalf("conteudo apos swap = %q (err=%v), esperado v2.1.3", string(got), err)
	}

	// Libera o lock e confirma que CleanupOldBinaries limpa TODOS os .old* (inclusive em pasta com acento/colchete)
	lockFile.Close()
	CleanupOldBinaries(exePath)

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir falhou: %v", err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".old") || strings.Contains(e.Name(), ".new") {
			t.Errorf("sobra nao foi limpa por CleanupOldBinaries: %s", e.Name())
		}
	}
}
