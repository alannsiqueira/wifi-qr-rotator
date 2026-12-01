package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type WebhookPayload struct {
	Token    string `json:"token,omitempty"`
	DateTime string `json:"datetime"`
	Slot     string `json:"slot"`
	ISOWeek  string `json:"iso_week"`
	SSID     string `json:"ssid"`
	Password string `json:"password"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
}

func SendToGoogleSheetsWebhook(webhookURL, token string, entry HistoryEntry) error {
	u := strings.TrimSpace(webhookURL)
	if u == "" {
		return nil
	}
	payload := WebhookPayload{
		Token:    token,
		DateTime: entry.DateTime,
		Slot:     entry.Slot,
		ISOWeek:  entry.ISOWeek,
		SSID:     entry.SSID,
		Password: entry.Password,
		Status:   entry.Status,
		Reason:   entry.Reason,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Post(u, "application/json", bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("falha ao enviar para Google Sheets Webhook: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Google Sheets Webhook retornou HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if strings.Contains(strings.ToUpper(string(body)), "ERROR") || strings.Contains(strings.ToUpper(string(body)), "UNAUTHORIZED") {
		return fmt.Errorf("Google Sheets Webhook recusou: %s", strings.TrimSpace(string(body)))
	}
	return nil
}
