package storage

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type HistoryEntry struct {
	DateTime string `json:"datetime"`
	Slot     string `json:"slot"`
	ISOWeek  string `json:"iso_week"`
	SSID     string `json:"ssid"`
	Password string `json:"password"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
}

// AppendLocalCSV grava em CSV com UTF-8 BOM e separador ';' (abre certinho no Excel PT-BR).
func AppendLocalCSV(csvPath string, entry HistoryEntry) error {
	if strings.TrimSpace(csvPath) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(csvPath), 0o755); err != nil {
		return err
	}

	needHeader := false
	info, err := os.Stat(csvPath)
	if err != nil || info.Size() == 0 {
		needHeader = true
	}

	var buf bytes.Buffer
	if needHeader {
		// UTF-8 BOM para Excel em Portugues reconhecer acentos automaticamente
		buf.Write([]byte{0xEF, 0xBB, 0xBF})
	}
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	if needHeader {
		_ = w.Write([]string{"Data/Hora", "Turno/Slot", "Semana ISO", "Rede (SSID)", "Senha", "Status", "Motivo"})
	}
	_ = w.Write([]string{entry.DateTime, entry.Slot, entry.ISOWeek, entry.SSID, entry.Password, entry.Status, entry.Reason})
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}

	f, err := os.OpenFile(csvPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("erro ao abrir CSV local %q: %w", csvPath, err)
	}
	defer f.Close()
	_, err = f.Write(buf.Bytes())
	return err
}
