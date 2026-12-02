package router

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// MikroTik implementa integracao via RouterOS v7 REST API (/rest/interface/wireless/security-profiles).
type MikroTik struct {
	BaseURL  string
	Username string
	Password string
	client   *http.Client
}

func init() {
	Register(60, DriverMeta{
		ID:          "mikrotik",
		Name:        "MikroTik (RouterOS v7 REST API)",
		Category:    "varejo",
		Maturity:    "beta",
		DefaultUser: "admin",
		NeedsLogin:  true,
		Description: "MikroTik RouterOS v7 via REST API (/rest/interface/wireless/security-profiles).",
	}, func(ip, username, password string) (RouterDriver, error) {
		return NewMikroTik(ip, username, password)
	})
}

func NewMikroTik(ip, username, password string) (*MikroTik, error) {
	return &MikroTik{
		BaseURL:  normalizeBaseURL(ip),
		Username: username,
		Password: password,
		client: &http.Client{
			Timeout: 12 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
	}, nil
}

func (m *MikroTik) Meta() DriverMeta {
	meta, _ := GetDriverMeta("mikrotik")
	return meta
}

func (m *MikroTik) doReq(method, path string, body any) ([]byte, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, m.BaseURL+path, r)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(m.Username, m.Password)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("MikroTik inacessivel em %s: %w", m.BaseURL, err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("login recusado no MikroTik (401 Unauthorized)")
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("MikroTik REST retornou HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func (m *MikroTik) ListSSIDs() ([]SSIDInfo, error) {
	// Lista interfaces wireless para correlacionar SSID -> security-profile
	rawIf, err := m.doReq(http.MethodGet, "/rest/interface/wireless", nil)
	if err != nil {
		return nil, err
	}
	var ifaces []struct {
		ID              string `json:".id"`
		Name            string `json:"name"`
		SSID            string `json:"ssid"`
		SecurityProfile string `json:"security-profile"`
	}
	if err := json.Unmarshal(rawIf, &ifaces); err != nil {
		return nil, fmt.Errorf("falha ao interpretar /rest/interface/wireless: %w", err)
	}
	var out []SSIDInfo
	for _, ifc := range ifaces {
		if ifc.SSID != "" {
			prof := ifc.SecurityProfile
			if prof == "" {
				prof = "default"
			}
			out = append(out, SSIDInfo{
				InstID:    prof,
				PSKInstID: prof,
				Alias:     ifc.Name,
				ESSID:     ifc.SSID,
				Enable:    "1",
			})
		}
	}
	return out, nil
}

func (m *MikroTik) RotatePassword(opts RotateOptions) (*RotateResult, error) {
	ssids, err := m.ListSSIDs()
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
		return nil, fmt.Errorf("rede Wi-Fi %q nao encontrada no MikroTik", opts.TargetSSID)
	}
	newPass := strings.TrimSpace(opts.CustomPassword)
	if newPass == "" {
		newPass, err = GenerateEasyPassword(opts.PasswordPrefix, opts.PasswordDigitCount, target.CurrentPassword)
		if err != nil {
			return nil, err
		}
	}

	// Localiza .id do security-profile pelo nome
	rawProf, err := m.doReq(http.MethodGet, "/rest/interface/wireless/security-profiles", nil)
	if err != nil {
		return nil, err
	}
	var profs []struct {
		ID   string `json:".id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(rawProf, &profs); err != nil {
		return nil, err
	}
	profID := target.InstID
	for _, p := range profs {
		if strings.EqualFold(p.Name, target.InstID) {
			profID = p.ID
			break
		}
	}

	_, err = m.doReq(http.MethodPatch, "/rest/interface/wireless/security-profiles/"+profID, map[string]any{
		"wpa2-pre-shared-key": newPass,
	})
	if err != nil {
		return nil, fmt.Errorf("falha ao atualizar security-profile no MikroTik: %w", err)
	}
	return &RotateResult{
		SSID:        target.ESSID,
		InstID:      target.InstID,
		NewPassword: newPass,
	}, nil
}
