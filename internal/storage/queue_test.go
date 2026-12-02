package storage

import (
	"path/filepath"
	"testing"
)

func TestOfflineQueueEnqueueAndFlush(t *testing.T) {
	dir := t.TempDir()
	qPath := filepath.Join(dir, "pending_sync.json")
	xlsxPath := filepath.Join(dir, "wifi_clientes.xlsx")

	entry := HistoryEntry{
		DateTime: "02/12/2026 09:00",
		Slot:     "2026-12-02-T1",
		ISOWeek:  "2026-W49",
		SSID:     "ciablumenau",
		Password: "cia55443",
		Status:   "Trocada",
		Reason:   "Teste fila offline",
	}

	if err := EnqueuePending(qPath, PendingItem{
		Target:     "local",
		FilePath:   xlsxPath,
		FormatHint: "cia<5 números>",
		Entry:      entry,
		LastError:  "arquivo travado pelo Excel",
	}); err != nil {
		t.Fatalf("EnqueuePending failed: %v", err)
	}

	if got := CountPending(qPath); got != 1 {
		t.Fatalf("expected 1 pending item, got %d", got)
	}

	rep, err := FlushPending(qPath, "")
	if err != nil {
		t.Fatalf("FlushPending failed: %v", err)
	}
	if rep.Processed != 1 || rep.Remaining != 0 {
		t.Fatalf("unexpected flush report: %+v", rep)
	}
	if got := CountPending(qPath); got != 0 {
		t.Fatalf("expected 0 pending items after flush, got %d", got)
	}
}
