package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenWrt implementa integracao via ubus JSON-RPC (/ubus: session.login, uci.get, uci.set, uci.commit).
type OpenWrt struct {
	BaseURL  string
	Username string
	Password string
	ubusSID  string
	client   *http.Client
}

func init() {
	Register(65, DriverMeta{
		ID:          "openwrt",
		Name:        "OpenWrt / LuCI (ubus JSON-RPC)",
		Category:    "varejo",
		Maturity:    "beta",
		DefaultUser: "root",
		NeedsLogin:  true,
		Description: "Qualquer roteador rodando OpenWrt via /ubus (session.login + uci wireless).",
	}, func(ip, username, password string) (RouterDriver, error) {
		return NewOpenWrt(ip, username, password)
	})
}

func NewOpenWrt(ip, username, password string) (*OpenWrt, error) {
	return &OpenWrt{
		BaseURL:  normalizeBaseURL(ip),
		Username: username,
		Password: password,
		client:   &http.Client{Timeout: 12 * time.Second},
	}, nil
}

func (o *OpenWrt) Meta() DriverMeta {
	m, _ := GetDriverMeta("openwrt")
	return m
}

func (o *OpenWrt) ubusCall(sid, object, method string, params map[string]any) (json.RawMessage, error) {
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "call",
		"params":  []any{sid, object, method, params},
	})
	resp, err := o.client.Post(o.BaseURL+"/ubus", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("OpenWrt ubus inacessivel em %s: %w", o.BaseURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("OpenWrt ubus retornou HTTP %d", resp.StatusCode)
	}
	var rpc struct {
		Result []json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &rpc); err != nil {
		return nil, err
	}
	if rpc.Error != nil {
		return nil, fmt.Errorf("ubus erro %d: %s", rpc.Error.Code, rpc.Error.Message)
	}
	if len(rpc.Result) < 1 {
		return nil, fmt.Errorf("resposta ubus vazia")
	}
	var statusCode int
	_ = json.Unmarshal(rpc.Result[0], &statusCode)
	if statusCode != 0 {
		return nil, fmt.Errorf("ubus %s.%s falhou (codigo %d)", object, method, statusCode)
	}
	if len(rpc.Result) >= 2 {
		return rpc.Result[1], nil
	}
	return nil, nil
}

func (o *OpenWrt) Login() error {
	res, err := o.ubusCall("00000000000000000000000000000000", "session", "login", map[string]any{
		"username": o.Username,
		"password": o.Password,
	})
	if err != nil {
		return fmt.Errorf("login OpenWrt ubus falhou: %w", err)
	}
	var data struct {
		SID string `json:"ubus_rpc_session"`
	}
	if err := json.Unmarshal(res, &data); err != nil || data.SID == "" {
		return fmt.Errorf("ubus nao retornou ubus_rpc_session")
	}
	o.ubusSID = data.SID
	return nil
}

func (o *OpenWrt) ListSSIDs() ([]SSIDInfo, error) {
	if err := o.Login(); err != nil {
		return nil, err
	}
	res, err := o.ubusCall(o.ubusSID, "uci", "get", map[string]any{"config": "wireless"})
	if err != nil {
		return nil, err
	}
	var data struct {
		Values map[string]map[string]any `json:"values"`
	}
	if err := json.Unmarshal(res, &data); err != nil {
		return nil, err
	}
	var out []SSIDInfo
	for secName, vals := range data.Values {
		if typ, _ := vals[".type"].(string); typ == "wifi-iface" {
			if ssid, _ := vals["ssid"].(string); ssid != "" {
				key, _ := vals["key"].(string)
				out = append(out, SSIDInfo{
					InstID:          secName,
					Alias:           secName,
					ESSID:           ssid,
					CurrentPassword: key,
					Enable:          "1",
				})
			}
		}
	}
	return out, nil
}

func (o *OpenWrt) RotatePassword(opts RotateOptions) (*RotateResult, error) {
	ssids, err := o.ListSSIDs()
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
		return nil, fmt.Errorf("rede Wi-Fi %q nao encontrada no OpenWrt", opts.TargetSSID)
	}
	newPass := strings.TrimSpace(opts.CustomPassword)
	if newPass == "" {
		newPass, err = GenerateEasyPassword(opts.PasswordPrefix, opts.PasswordDigitCount, target.CurrentPassword)
		if err != nil {
			return nil, err
		}
	}
	values := map[string]any{"key": newPass}
	if opts.IsolateClients {
		values["isolate"] = "1"
	}
	if _, err := o.ubusCall(o.ubusSID, "uci", "set", map[string]any{
		"config":  "wireless",
		"section": target.InstID,
		"values":  values,
	}); err != nil {
		return nil, err
	}
	if _, err := o.ubusCall(o.ubusSID, "uci", "commit", map[string]any{"config": "wireless"}); err != nil {
		return nil, err
	}
	_, _ = o.ubusCall(o.ubusSID, "network", "reload", map[string]any{})
	return &RotateResult{
		SSID:        target.ESSID,
		InstID:      target.InstID,
		OldPassword: target.CurrentPassword,
		NewPassword: newPass,
	}, nil
}
