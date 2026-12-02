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

	// Validacao amigavel se o usuario colar o link da planilha em vez do App da Web
	lowerU := strings.ToLower(u)
	if strings.Contains(lowerU, "docs.google.com/spreadsheets") {
		return fmt.Errorf("você colou o link da planilha (docs.google.com). Aqui precisa ser o link do App da Web gerado no Apps Script (começa com https://script.google.com/macros/s/.../exec)")
	}
	if !strings.HasPrefix(lowerU, "https://script.google.com/") {
		return fmt.Errorf("link inválido: o endereço do Apps Script deve começar com https://script.google.com/macros/s/.../exec")
	}
	if strings.HasSuffix(lowerU, "/dev") {
		return fmt.Errorf("você colou o link de teste (/dev). Use o link oficial da implantação que termina em /exec")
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
		return fmt.Errorf("falha de conexão com o Google Sheets: %w", err)
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(resp.Body)
	body := strings.TrimSpace(string(bodyBytes))
	upper := strings.ToUpper(body)

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden ||
		strings.Contains(lowerBody(body), "acesso negado") ||
		strings.Contains(lowerBody(body), "accounts.google.com") ||
		strings.Contains(lowerBody(body), "servicelogin") {
		return fmt.Errorf("acesso negado pelo Google (HTTP %d). No Apps Script da planilha, vá em Implantar → Gerenciar implantações → Editar (lápis) e mude 'Quem pode acessar' para 'Qualquer pessoa' (não 'Somente eu' nem 'com conta Google')", resp.StatusCode)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if len(body) > 180 {
			body = body[:180] + "..."
		}
		return fmt.Errorf("Google Apps Script retornou HTTP %d: %s", resp.StatusCode, body)
	}

	if strings.Contains(upper, "UNAUTHORIZED") {
		return fmt.Errorf("chave de segurança recusada (UNAUTHORIZED): clique em 'Copiar Código do Google Sheets', cole novamente no Apps Script, salve e atualize a implantação")
	}
	if strings.HasPrefix(upper, "ERROR") {
		return fmt.Errorf("erro no Apps Script: %s", body)
	}
	if strings.HasPrefix(lowerBody(body), "<!doctype html") || strings.HasPrefix(lowerBody(body), "<html") {
		return fmt.Errorf("o Google devolveu uma página HTML em vez de 'OK'. Verifique se a implantação está publicada como 'App da Web' com acesso para 'Qualquer pessoa'")
	}
	return nil
}

func lowerBody(s string) string {
	if len(s) > 600 {
		s = s[:600]
	}
	return strings.ToLower(s)
}
