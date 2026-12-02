package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"
)

// TPLink implementa integracao com roteadores TP-Link (linha Archer / EX / Omada JSON API).
type TPLink struct {
	BaseURL  string
	Username string
	Password string
	stok     string
	client   *http.Client
}

func init() {
	Register(55, DriverMeta{
		ID:          "tplink",
		Name:        "TP-Link (Archer C50 / AX12 / AX50 / EX220 / Omada)",
		Category:    "varejo",
		Maturity:    "beta",
		DefaultUser: "admin",
		NeedsLogin:  true,
		Description: "Roteadores TP-Link via API JSON stok (/cgi-bin/luci/;stok=.../admin/wireless).",
	}, func(ip, username, password string) (RouterDriver, error) {
		return NewTPLink(ip, username, password)
	})
}

func NewTPLink(ip, username, password string) (*TPLink, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &TPLink{
		BaseURL:  normalizeBaseURL(ip),
		Username: username,
		Password: password,
		client:   &http.Client{Jar: jar, Timeout: 12 * time.Second},
	}, nil
}

func (tp *TPLink) Meta() DriverMeta {
	m, _ := GetDriverMeta("tplink")
	return m
}

func (tp *TPLink) Login() error {
	payload, _ := json.Marshal(map[string]any{
		"method": "login",
		"params": map[string]any{
			"username": tp.Username,
			"password": tp.Password,
		},
	})
	resp, err := tp.client.Post(tp.BaseURL+"/cgi-bin/luci/;stok=/login?form=login", "application/json", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("TP-Link inacessivel em %s: %w", tp.BaseURL, err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("login TP-Link falhou (HTTP %d)", resp.StatusCode)
	}
	var out struct {
		Success bool `json:"success"`
		Data    struct {
			Stok string `json:"stok"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &out); err != nil || (!out.Success && out.Data.Stok == "") {
		return fmt.Errorf("login rejeitado no TP-Link: %s", strings.TrimSpace(string(b)))
	}
	tp.stok = out.Data.Stok
	return nil
}

func (tp *TPLink) ListSSIDs() ([]SSIDInfo, error) {
	if err := tp.Login(); err != nil {
		return nil, err
	}
	urlStr := fmt.Sprintf("%s/cgi-bin/luci/;stok=%s/admin/wireless?form=guest_2g", tp.BaseURL, tp.stok)
	resp, err := tp.client.Get(urlStr)
	if err != nil {
		return nil, fmt.Errorf("falha ao consultar wireless no TP-Link: %w", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	var out struct {
		Data struct {
			SSID  string `json:"ssid"`
			SSIDs []struct {
				ID   string `json:"id"`
				SSID string `json:"ssid"`
			} `json:"ssids"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("resposta inesperada do TP-Link: %w", err)
	}
	var res []SSIDInfo
	if out.Data.SSID != "" {
		res = append(res, SSIDInfo{InstID: "guest_2g", Alias: "Guest 2.4G", ESSID: out.Data.SSID, Enable: "1"})
	}
	for _, s := range out.Data.SSIDs {
		if s.SSID != "" {
			res = append(res, SSIDInfo{InstID: s.ID, Alias: s.ID, ESSID: s.SSID, Enable: "1"})
		}
	}
	if len(res) == 0 {
		return nil, fmt.Errorf("nenhuma rede Wi-Fi retornada pelo TP-Link")
	}
	return res, nil
}

func (tp *TPLink) RotatePassword(opts RotateOptions) (*RotateResult, error) {
	ssids, err := tp.ListSSIDs()
	if err != nil {
		return nil, err
	}
	var target *SSIDInfo
	for i := range ssids {
		if (opts.TargetInstID != "" && ssids[i].InstID == opts.TargetInstID) ||
			(opts.TargetSSID != "" && strings.EqualFold(ssids[i].ESSID, opts.TargetSSID)) {
			target = &ssids[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("rede Wi-Fi %q nao encontrada no TP-Link", opts.TargetSSID)
	}
	newPass := strings.TrimSpace(opts.CustomPassword)
	if newPass == "" {
		newPass, err = GenerateEasyPassword(opts.PasswordPrefix, opts.PasswordDigitCount, target.CurrentPassword)
		if err != nil {
			return nil, err
		}
	}
	body, _ := json.Marshal(map[string]any{
		"operation": "write",
		"ssid":      target.ESSID,
		"psk_key":   newPass,
		"isolate":   opts.IsolateClients,
	})
	urlStr := fmt.Sprintf("%s/cgi-bin/luci/;stok=%s/admin/wireless?form=%s", tp.BaseURL, tp.stok, target.InstID)
	resp, err := tp.client.Post(urlStr, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("falha ao aplicar senha no TP-Link: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("TP-Link rejeitou atualizacao (HTTP %d)", resp.StatusCode)
	}
	return &RotateResult{
		SSID:        target.ESSID,
		InstID:      target.InstID,
		NewPassword: newPass,
	}, nil
}
