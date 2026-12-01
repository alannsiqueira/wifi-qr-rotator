package storage

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestUpdateLocalXLSXCreateAndAppend(t *testing.T) {
	p := filepath.Join(t.TempDir(), "wifi_clientes.xlsx")

	e1 := HistoryEntry{
		DateTime: "01/12/2026 09:00",
		Slot:     "2026-12-01-T1",
		ISOWeek:  "2026-W49",
		SSID:     "ciablumenau",
		Password: "cia11111",
		Status:   "Trocada",
		Reason:   "Rotacao automatica (6h)",
	}
	if err := UpdateLocalSpreadsheet(p, e1, "cia<5 números>"); err != nil {
		t.Fatalf("first UpdateLocalSpreadsheet failed: %v", err)
	}

	e2 := HistoryEntry{
		DateTime: "01/12/2026 15:00",
		Slot:     "2026-12-01-T2",
		ISOWeek:  "2026-W49",
		SSID:     "ciablumenau",
		Password: "cia22222",
		Status:   "Trocada",
		Reason:   "Rotacao automatica (6h)",
	}
	if err := UpdateLocalSpreadsheet(p, e2, "cia<5 números>"); err != nil {
		t.Fatalf("second UpdateLocalSpreadsheet failed: %v", err)
	}

	f, err := excelize.OpenFile(p)
	if err != nil {
		t.Fatalf("open xlsx failed: %v", err)
	}
	defer f.Close()

	pass, err := f.GetCellValue("Senha Atual", "B3")
	if err != nil || pass != "cia22222" {
		t.Fatalf("expected Senha Atual B3=cia22222, got %q (err=%v)", pass, err)
	}
	rows, err := f.GetRows("Historico")
	if err != nil || len(rows) != 3 {
		t.Fatalf("expected 3 rows in Historico (header + 2), got %d (err=%v)", len(rows), err)
	}
}
