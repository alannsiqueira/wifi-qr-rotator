package router

import (
	"crypto/md5"
	"encoding/base64"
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

// Intelbras implementa roteadores Intelbras comerciais/residenciais (W5-1200F, RX 1500, RX 3000, Twibi).
type Intelbras struct {
	BaseURL  string
	Username string
	Password string
	client   *http.Client
}

func init() {
	Register(50, DriverMeta{
		ID:          "intelbras",
		Name:        "Intelbras (W5-1200F / RX 1500 / RX 3000 / Twibi)",
		Category:    "varejo",
		Maturity:    "beta",
		DefaultUser: "admin",
		NeedsLogin:  true,
		Description: "Linha Intelbras de varejo via endpoints goform (/goform/login, /goform/getWifi, /goform/setWifi).",
	}, func(ip, username, password string) (RouterDriver, error) {
		return NewIntelbras(ip, username, password)
	})
}

func NewIntelbras(ip, username, password string) (*Intelbras, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &Intelbras{
		BaseURL:  normalizeBaseURL(ip),
		Username: username,
		Password: password,
		client:   &http.Client{Jar: jar, Timeout: 12 * time.Second},
	}, nil
}

func (in *Intelbras) Meta() DriverMeta {
	m, _ := GetDriverMeta("intelbras")
	return m
}

func (in *Intelbras) Login() error {
	h := md5.Sum([]byte(in.Password))
	form := url.Values{}
	form.Set("username", in.Username)
	form.Set("password", base64.StdEncoding.EncodeToString([]byte(in.Password)))
	form.Set("password_md5", hex.EncodeToString(h[:]))

	resp, err := in.client.PostForm(in.BaseURL+"/goform/login", form)
	if err != nil {
		return fmt.Errorf("Intelbras inacessivel em %s: %w", in.BaseURL, err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode >= 400 || strings.Contains(strings.ToLower(string(b)), "err") {
		return fmt.Errorf("login rejeitado no roteador Intelbras")
	}
	return nil
}

func (in *Intelbras) ListSSIDs() ([]SSIDInfo, error) {
	if err := in.Login(); err != nil {
		return nil, err
	}
	resp, err := in.client.Get(in.BaseURL + "/goform/getWifi")
	if err != nil {
		return nil, fmt.Errorf("falha ao consultar Wi-Fi no Intelbras: %w", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	var data map[string]any
	if err := json.Unmarshal(b, &data); err != nil {
		return nil, fmt.Errorf("resposta inesperada de /goform/getWifi: %w", err)
	}
	var out []SSIDInfo
	if s, ok := data["wifiSSID"].(string); ok && s != "" {
		out = append(out, SSIDInfo{InstID: "main", Alias: "Principal", ESSID: s, Enable: "1"})
	}
	if g, ok := data["guestSSID"].(string); ok && g != "" {
		out = append(out, SSIDInfo{InstID: "guest", Alias: "Visitantes", ESSID: g, Enable: "1"})
	}
	if list, ok := data["ssids"].([]any); ok {
		for i, raw := range list {
			if m, ok := raw.(map[string]any); ok {
				name, _ := m["ssid"].(string)
				id, _ := m["id"].(string)
				if id == "" {
					id = fmt.Sprintf("ssid%d", i+1)
				}
				if name != "" {
					out = append(out, SSIDInfo{InstID: id, Alias: id, ESSID: name, Enable: "1"})
				}
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("nenhuma rede Wi-Fi encontrada no Intelbras")
	}
	return out, nil
}

func (in *Intelbras) RotatePassword(opts RotateOptions) (*RotateResult, error) {
	ssids, err := in.ListSSIDs()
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
		return nil, fmt.Errorf("rede Wi-Fi %q nao encontrada no Intelbras", opts.TargetSSID)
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
	if target.InstID == "guest" {
		form.Set("guestSSID", target.ESSID)
		form.Set("guestPwd", newPass)
	} else {
		form.Set("wifiSSID", target.ESSID)
		form.Set("wifiPwd", newPass)
	}
	if opts.IsolateClients {
		form.Set("apIsolate", "1")
	}
	resp, err := in.client.PostForm(in.BaseURL+"/goform/setWifi", form)
	if err != nil {
		return nil, fmt.Errorf("falha ao aplicar senha no Intelbras: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Intelbras rejeitou atualizacao (HTTP %d)", resp.StatusCode)
	}
	return &RotateResult{
		SSID:        target.ESSID,
		InstID:      target.InstID,
		NewPassword: newPass,
	}, nil
}
