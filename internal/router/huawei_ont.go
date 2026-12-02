package router

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// HuaweiONT implementa o protocolo web comum das ONTs Huawei de operadoras no Brasil
// (EG8145V5, HG8145V5, HG8245H, HG8245Q2).
type HuaweiONT struct {
	BaseURL  string
	Username string
	Password string
	client   *http.Client
}

func init() {
	Register(20, DriverMeta{
		ID:          "huawei_ont",
		Name:        "Huawei ONT (EG8145V5 / HG8145V5 / HG8245H)",
		Category:    "operadora",
		Maturity:    "beta",
		DefaultUser: "telecomadmin",
		NeedsLogin:  true,
		Description: "ONTs Huawei usadas em operadoras/provedores de fibra (login GetRandCount.asp + wlan.asp).",
	}, func(ip, username, password string) (RouterDriver, error) {
		return NewHuaweiONT(ip, username, password)
	})
}

func NewHuaweiONT(ip, username, password string) (*HuaweiONT, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &HuaweiONT{
		BaseURL:  normalizeBaseURL(ip),
		Username: username,
		Password: password,
		client: &http.Client{
			Jar:     jar,
			Timeout: 12 * time.Second,
		},
	}, nil
}

func (h *HuaweiONT) Meta() DriverMeta {
	m, _ := GetDriverMeta("huawei_ont")
	return m
}

func (h *HuaweiONT) getString(path string) (string, error) {
	resp, err := h.client.Get(h.BaseURL + path)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func huaweiEncodePassword(pass string) string {
	// Firmwares Huawei mais antigos usam Base64 direto; mais novos aceitam SHA256/Base64.
	return base64.StdEncoding.EncodeToString([]byte(pass))
}

func (h *HuaweiONT) Login() (string, error) {
	randCnt, err := h.getString("/asp/GetRandCount.asp")
	if err != nil {
		return "", fmt.Errorf("Huawei ONT inacessivel em %s: %w", h.BaseURL, err)
	}
	token := strings.TrimSpace(strings.TrimPrefix(randCnt, "\xef\xbb\xbf"))
	if token == "" || strings.Contains(strings.ToLower(token), "<html") {
		return "", fmt.Errorf("token Huawei /asp/GetRandCount.asp invalido (modelo/firmware diferente?)")
	}

	form := url.Values{}
	form.Set("UserName", h.Username)
	form.Set("PassWord", huaweiEncodePassword(h.Password))
	form.Set("Language", "portuguese")
	form.Set("x.X_HW_Token", token)

	resp, err := h.client.PostForm(h.BaseURL+"/login.cgi", form)
	if err != nil {
		return "", fmt.Errorf("falha no login Huawei: %w", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	low := strings.ToLower(string(b))
	if resp.StatusCode >= 400 || strings.Contains(low, "login_err") || strings.Contains(low, "invalid username") {
		// Tenta variante com SHA256(pass + token) usada em firmwares V5 mais novos
		sum := sha256.Sum256([]byte(h.Password + token))
		form.Set("PassWord", hex.EncodeToString(sum[:]))
		resp2, err2 := h.client.PostForm(h.BaseURL+"/login.cgi", form)
		if err2 != nil {
			return "", fmt.Errorf("login Huawei recusado: %w", err2)
		}
		b2, _ := io.ReadAll(resp2.Body)
		resp2.Body.Close()
		if resp2.StatusCode >= 400 || strings.Contains(strings.ToLower(string(b2)), "login_err") {
			return "", fmt.Errorf("login rejeitado pela Huawei ONT (verifique usuario/senha)")
		}
	}
	return token, nil
}

func (h *HuaweiONT) Logout() {
	_, _ = h.getString("/logout.cgi")
}

// parseHuaweiWlanPage extrai redes de blocos JS stWlan(...) presentes nas paginas wlan.asp da Huawei.
func parseHuaweiWlanPage(body string) (ssids []SSIDInfo, hwToken string) {
	reTok := regexp.MustCompile(`(?i)(?:name="onttoken"|id="hwonttoken"|x\.X_HW_Token)[^>]*value="([^"]+)"`)
	if m := reTok.FindStringSubmatch(body); len(m) >= 2 {
		hwToken = m[1]
	}

	// Padrao tipico Huawei: new stWlan("InternetGatewayDevice.LANDevice.1.WLANConfiguration.1","SSIDName","1",...)
	reWlan := regexp.MustCompile(`new\s+stWlan\s*\(\s*"([^"]*WLANConfiguration\.(\d+))"\s*,\s*"([^"]+)"`)
	for _, m := range reWlan.FindAllStringSubmatch(body, -1) {
		inst := m[1]
		idx := m[2]
		essid := m[3]
		ssids = append(ssids, SSIDInfo{
			InstID:    inst,
			PSKInstID: inst + ".PreSharedKey.1",
			Alias:     "SSID" + idx,
			ESSID:     essid,
			Enable:    "1",
		})
	}
	return ssids, hwToken
}

func (h *HuaweiONT) ListSSIDs() ([]SSIDInfo, error) {
	if _, err := h.Login(); err != nil {
		return nil, err
	}
	defer h.Logout()

	paths := []string{"/html/bbsp/wlan/wlan.asp", "/html/amp/wlanbasic/WlanBasic.asp"}
	for _, p := range paths {
		body, err := h.getString(p)
		if err != nil {
			continue
		}
		ssids, _ := parseHuaweiWlanPage(body)
		if len(ssids) > 0 {
			return ssids, nil
		}
	}
	return nil, fmt.Errorf("nenhuma rede Wi-Fi encontrada nas paginas wlan.asp / WlanBasic.asp da Huawei ONT")
}

func (h *HuaweiONT) RotatePassword(opts RotateOptions) (*RotateResult, error) {
	loginTok, err := h.Login()
	if err != nil {
		return nil, err
	}
	defer h.Logout()

	var ssids []SSIDInfo
	var hwTok string
	for _, p := range []string{"/html/bbsp/wlan/wlan.asp", "/html/amp/wlanbasic/WlanBasic.asp"} {
		if body, gErr := h.getString(p); gErr == nil {
			s, t := parseHuaweiWlanPage(body)
			if len(s) > 0 {
				ssids = s
				hwTok = t
				break
			}
		}
	}
	if len(ssids) == 0 {
		return nil, fmt.Errorf("nao foi possivel ler lista de SSIDs da Huawei ONT")
	}
	if hwTok == "" {
		hwTok = loginTok
	}

	var target *SSIDInfo
	for i := range ssids {
		if opts.TargetInstID != "" && ssids[i].InstID == opts.TargetInstID {
			target = &ssids[i]
			break
		}
		if opts.TargetSSID != "" && strings.EqualFold(ssids[i].ESSID, opts.TargetSSID) {
			target = &ssids[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("rede Wi-Fi %q nao encontrada na Huawei ONT", opts.TargetSSID)
	}

	newPass := strings.TrimSpace(opts.CustomPassword)
	if newPass == "" {
		newPass, err = GenerateEasyPassword(opts.PasswordPrefix, opts.PasswordDigitCount, target.CurrentPassword)
		if err != nil {
			return nil, err
		}
	}

	form := url.Values{}
	form.Set("y.SSID", target.ESSID)
	form.Set("y.Enable", "1")
	if opts.IsolateClients {
		form.Set("y.IsolationEnable", "1")
	} else {
		form.Set("y.IsolationEnable", "0")
	}
	if opts.MaxUsers > 0 {
		form.Set("y.X_HW_AssociateNum", strconv.Itoa(opts.MaxUsers))
	}
	form.Set("k.PreSharedKey", newPass)
	form.Set("x.X_HW_Token", hwTok)

	setURL := fmt.Sprintf("%s/html/amp/wlanbasic/set.cgi?y=%s&k=%s&RequestFile=html/amp/wlanbasic/WlanBasic.asp",
		h.BaseURL, url.QueryEscape(target.InstID), url.QueryEscape(target.PSKInstID))
	resp, err := h.client.PostForm(setURL, form)
	if err != nil {
		return nil, fmt.Errorf("falha ao aplicar senha na Huawei ONT: %w", err)
	}
	respBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode >= 400 || strings.Contains(strings.ToLower(string(respBody)), "error") {
		return nil, fmt.Errorf("Huawei ONT rejeitou atualizacao (HTTP %d)", resp.StatusCode)
	}

	return &RotateResult{
		SSID:        target.ESSID,
		InstID:      target.InstID,
		OldPassword: target.CurrentPassword,
		NewPassword: newPass,
	}, nil
}
