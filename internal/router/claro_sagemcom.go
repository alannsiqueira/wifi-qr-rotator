package router

import (
	"crypto/sha512"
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

// ClaroSagemcom implementa o protocolo JSON-RPC (/cgi/json-req) dos modems Claro / NET Sagemcom (F@st 3895 / 3896).
type ClaroSagemcom struct {
	BaseURL   string
	Username  string
	Password  string
	sessionID int
	client    *http.Client
}

func init() {
	Register(40, DriverMeta{
		ID:          "claro_sagemcom",
		Name:        "Claro / NET Sagemcom (F@st 3895 / 3896)",
		Category:    "operadora",
		Maturity:    "beta",
		DefaultUser: "admin",
		NeedsLogin:  true,
		Description: "Modems Claro/NET Sagemcom via API JSON-RPC (/cgi/json-req).",
	}, func(ip, username, password string) (RouterDriver, error) {
		return NewClaroSagemcom(ip, username, password)
	})
}

func NewClaroSagemcom(ip, username, password string) (*ClaroSagemcom, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &ClaroSagemcom{
		BaseURL:  normalizeBaseURL(ip),
		Username: username,
		Password: password,
		client:   &http.Client{Jar: jar, Timeout: 12 * time.Second},
	}, nil
}

func (c *ClaroSagemcom) Meta() DriverMeta {
	m, _ := GetDriverMeta("claro_sagemcom")
	return m
}

func (c *ClaroSagemcom) callJSONReq(reqObj map[string]any) ([]byte, error) {
	b, err := json.Marshal(reqObj)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	form.Set("req", string(b))
	resp, err := c.client.PostForm(c.BaseURL+"/cgi/json-req", form)
	if err != nil {
		return nil, fmt.Errorf("Sagemcom inacessivel em %s: %w", c.BaseURL, err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Sagemcom retornou HTTP %d", resp.StatusCode)
	}
	return out, nil
}

func (c *ClaroSagemcom) Login() error {
	h := sha512.Sum512([]byte(c.Password))
	reqObj := map[string]any{
		"request": map[string]any{
			"id":         0,
			"session-id": "0",
			"actions": []map[string]any{
				{
					"id":     0,
					"method": "logIn",
					"parameters": map[string]any{
						"user":       c.Username,
						"persistent": "true",
						"pass":       hex.EncodeToString(h[:]),
					},
				},
			},
		},
	}
	raw, err := c.callJSONReq(reqObj)
	if err != nil {
		return err
	}
	var resp struct {
		Reply struct {
			Actions []struct {
				Callbacks []struct {
					Parameters struct {
						ID int `json:"id"`
					} `json:"parameters"`
				} `json:"callbacks"`
			} `json:"actions"`
		} `json:"reply"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return fmt.Errorf("resposta invalida do Sagemcom: %w", err)
	}
	if len(resp.Reply.Actions) == 0 || len(resp.Reply.Actions[0].Callbacks) == 0 || resp.Reply.Actions[0].Callbacks[0].Parameters.ID == 0 {
		return fmt.Errorf("login rejeitado no modem Claro/Sagemcom")
	}
	c.sessionID = resp.Reply.Actions[0].Callbacks[0].Parameters.ID
	return nil
}

func (c *ClaroSagemcom) ListSSIDs() ([]SSIDInfo, error) {
	if err := c.Login(); err != nil {
		return nil, err
	}
	reqObj := map[string]any{
		"request": map[string]any{
			"id":         1,
			"session-id": c.sessionID,
			"actions": []map[string]any{
				{"id": 0, "method": "getValue", "xpath": "Device/WiFi/SSIDs"},
			},
		},
	}
	raw, err := c.callJSONReq(reqObj)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Reply struct {
			Actions []struct {
				Callbacks []struct {
					Parameters struct {
						Value []struct {
							UID  int    `json:"uid"`
							SSID string `json:"SSID"`
						} `json:"value"`
					} `json:"parameters"`
				} `json:"callbacks"`
			} `json:"actions"`
		} `json:"reply"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	var out []SSIDInfo
	if len(resp.Reply.Actions) > 0 && len(resp.Reply.Actions[0].Callbacks) > 0 {
		for _, s := range resp.Reply.Actions[0].Callbacks[0].Parameters.Value {
			if s.SSID != "" {
				uid := fmt.Sprintf("%d", s.UID)
				out = append(out, SSIDInfo{
					InstID:    uid,
					PSKInstID: fmt.Sprintf("Device/WiFi/AccessPoints/AccessPoint[@uid='%s']/Security/KeyPassphrase", uid),
					Alias:     "SSID" + uid,
					ESSID:     s.SSID,
					Enable:    "1",
				})
			}
		}
	}
	return out, nil
}

func (c *ClaroSagemcom) RotatePassword(opts RotateOptions) (*RotateResult, error) {
	ssids, err := c.ListSSIDs()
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
		return nil, fmt.Errorf("rede Wi-Fi %q nao encontrada no Claro/Sagemcom", opts.TargetSSID)
	}
	newPass := strings.TrimSpace(opts.CustomPassword)
	if newPass == "" {
		newPass, err = GenerateEasyPassword(opts.PasswordPrefix, opts.PasswordDigitCount, target.CurrentPassword)
		if err != nil {
			return nil, err
		}
	}
	reqObj := map[string]any{
		"request": map[string]any{
			"id":         2,
			"session-id": c.sessionID,
			"actions": []map[string]any{
				{
					"id":     0,
					"method": "setValue",
					"xpath":  target.PSKInstID,
					"parameters": map[string]any{
						"value": newPass,
					},
				},
			},
		},
	}
	if _, err := c.callJSONReq(reqObj); err != nil {
		return nil, fmt.Errorf("falha ao aplicar senha no Claro/Sagemcom: %w", err)
	}
	return &RotateResult{
		SSID:        target.ESSID,
		InstID:      target.InstID,
		NewPassword: newPass,
	}, nil
}
