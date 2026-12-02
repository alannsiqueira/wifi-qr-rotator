package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type PendingItem struct {
	Target     string       `json:"target"` // "local" | "gsheets"
	FilePath   string       `json:"file_path,omitempty"`
	WebhookURL string       `json:"webhook_url,omitempty"`
	FormatHint string       `json:"format_hint,omitempty"`
	Entry      HistoryEntry `json:"entry"`
	LastError  string       `json:"last_error,omitempty"`
}

func loadQueue(queuePath string) ([]PendingItem, error) {
	b, err := os.ReadFile(queuePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var items []PendingItem
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func saveQueue(queuePath string, items []PendingItem) error {
	if len(items) == 0 {
		err := os.Remove(queuePath)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(queuePath), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(queuePath, b, 0o600)
}

func EnqueuePending(queuePath string, item PendingItem) error {
	items, _ := loadQueue(queuePath)
	items = append(items, item)
	return saveQueue(queuePath, items)
}

func CountPending(queuePath string) int {
	items, err := loadQueue(queuePath)
	if err != nil {
		return 0
	}
	return len(items)
}

type FlushReport struct {
	Processed int      `json:"processed"`
	Remaining int      `json:"remaining"`
	Errors    []string `json:"errors,omitempty"`
}

// FlushPending tenta reenviar todas as gravacoes pendentes (Excel que estava aberto ou Google Sheets sem internet).
func FlushPending(queuePath, sheetsToken string) (*FlushReport, error) {
	items, err := loadQueue(queuePath)
	if err != nil {
		return nil, err
	}
	rep := &FlushReport{}
	if len(items) == 0 {
		return rep, nil
	}

	var keep []PendingItem
	for _, it := range items {
		var opErr error
		switch it.Target {
		case "local":
			if strings.TrimSpace(it.FilePath) != "" {
				opErr = UpdateLocalSpreadsheet(it.FilePath, it.Entry, it.FormatHint)
			}
		case "gsheets":
			if strings.TrimSpace(it.WebhookURL) != "" {
				opErr = SendToGoogleSheetsWebhook(it.WebhookURL, sheetsToken, it.Entry)
			}
		}
		if opErr != nil {
			it.LastError = opErr.Error()
			keep = append(keep, it)
			rep.Errors = append(rep.Errors, it.Target+": "+opErr.Error())
		} else {
			rep.Processed++
		}
	}
	rep.Remaining = len(keep)
	if err := saveQueue(queuePath, keep); err != nil {
		return rep, err
	}
	return rep, nil
}
