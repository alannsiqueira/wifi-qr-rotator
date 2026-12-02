package router

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

// NokiaONT implementa integracao com ONTs Nokia (G-140W-H / G-1425G-A).
type NokiaONT struct {
	BaseURL  string
	Username string
	Password string
	client   *http.Client
}

func init() {
	Register(35, DriverMeta{
		ID:          "nokia_ont",
		Name:        "Nokia ONT (G-140W-H / G-1425G-A)",
		Category:    "operadora",
		Maturity:    "beta",
		DefaultUser: "admin",
		NeedsLogin:  true,
		Description: "ONTs Nokia usadas em Oi Fibra e provedores regionais (login_web_app.cgi).",
	}, func(ip, username, password string) (RouterDriver, error) {
		return NewNokiaONT(ip, username, password)
	})
}

func NewNokiaONT(ip, username, password string) (*NokiaONT, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &NokiaONT{
		BaseURL:  normalizeBaseURL(ip),
		Username: username,
		Password: password,
		client:   &http.Client{Jar: jar, Timeout: 12 * time.Second},
	}, nil
}

func (n *NokiaONT) Meta() DriverMeta {
	m, _ := GetDriverMeta("nokia_ont")
	return m
}

func (n *NokiaONT) Login() (string, error) {
	resp, err := n.client.Get(n.BaseURL + "/login_web_app.cgi?nonce")
	if err != nil {
		return "", fmt.Errorf("Nokia ONT inacessivel em %s: %w", n.BaseURL, err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	var nonceResp struct {
		Nonce string `json:"nonce"`
	}
	_ = json.Unmarshal(b, &nonceResp)

	sum := sha256.Sum256([]byte(n.Password + nonceResp.Nonce))
	form := url.Values{}
	form.Set("userhash", hex.EncodeToString(sha256Sum(n.Username)))
	form.Set("pswhash", hex.EncodeToString(sum[:]))
	form.Set("nonce", nonceResp.Nonce)

	lResp, err := n.client.PostForm(n.BaseURL+"/login_web_app.cgi", form)
	if err != nil {
		return "", fmt.Errorf("falha no login Nokia ONT: %w", err)
	}
	lb, _ := io.ReadAll(lResp.Body)
	lResp.Body.Close()
	if lResp.StatusCode >= 400 || strings.Contains(strings.ToLower(string(lb)), "fail") {
		return "", fmt.Errorf("login rejeitado na Nokia ONT")
	}
	var out struct {
		CSRFToken string `json:"csrf_token"`
	}
	_ = json.Unmarshal(lb, &out)
	return out.CSRFToken, nil
}

func sha256Sum(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func (n *NokiaONT) ListSSIDs() ([]SSIDInfo, error) {
	if _, err := n.Login(); err != nil {
		return nil, err
	}
	resp, err := n.client.Get(n.BaseURL + "/wlan_config_status_web_app.cgi")
	if err != nil {
		return nil, fmt.Errorf("falha ao consultar SSIDs na Nokia ONT: %w", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	var payload struct {
		SSIDs []struct {
			ID   string `json:"id"`
			Name string `json:"ssid"`
		} `json:"ssids"`
	}
	if err := json.Unmarshal(b, &payload); err != nil {
		return nil, fmt.Errorf("resposta inesperada da Nokia ONT: %w", err)
	}
	var out []SSIDInfo
	for _, s := range payload.SSIDs {
		if s.Name != "" {
			out = append(out, SSIDInfo{InstID: s.ID, Alias: s.ID, ESSID: s.Name, Enable: "1"})
		}
	}
	return out, nil
}

func (n *NokiaONT) RotatePassword(opts RotateOptions) (*RotateResult, error) {
	csrf, err := n.Login()
	if err != nil {
		return nil, err
	}
	ssids, err := n.ListSSIDs()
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
		return nil, fmt.Errorf("rede Wi-Fi %q nao encontrada na Nokia ONT", opts.TargetSSID)
	}
	newPass := strings.TrimSpace(opts.CustomPassword)
	if newPass == "" {
		newPass, err = GenerateEasyPassword(opts.PasswordPrefix, opts.PasswordDigitCount, target.CurrentPassword)
		if err != nil {
			return nil, err
		}
	}
	form := url.Values{}
	form.Set("id", target.InstID)
	form.Set("ssid", target.ESSID)
	form.Set("wpa_key", newPass)
	if opts.IsolateClients {
		form.Set("ap_isolation", "1")
	}
	if csrf != "" {
		form.Set("csrf_token", csrf)
	}
	resp, err := n.client.PostForm(n.BaseURL+"/wlan_config_status_web_app.cgi", form)
	if err != nil {
		return nil, fmt.Errorf("falha ao aplicar senha na Nokia ONT: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Nokia ONT rejeitou atualizacao (HTTP %d)", resp.StatusCode)
	}
	return &RotateResult{
		SSID:        target.ESSID,
		InstID:      target.InstID,
		NewPassword: newPass,
	}, nil
}
