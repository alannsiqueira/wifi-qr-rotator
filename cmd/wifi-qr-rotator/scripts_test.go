package main

import (
	"bytes"
	"os"
	"path/filepath"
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
