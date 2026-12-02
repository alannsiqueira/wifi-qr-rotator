package router

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// VivoFibra implementa o portal /padrao dos roteadores Vivo Fibra (MitraStar GPT-2741GNAC e Askey RTF8115VW).
type VivoFibra struct {
	BaseURL  string
	Username string
	Password string
	client   *http.Client
}

func init() {
	Register(30, DriverMeta{
		ID:          "vivo_fibra",
		Name:        "Vivo Fibra (MitraStar GPT-2741GNAC / Askey RTF8115VW)",
		Category:    "operadora",
		Maturity:    "beta",
		DefaultUser: "support",
		NeedsLogin:  true,
		Description: "Roteadores Vivo Fibra via painel /padrao (login.cgi + wlsecurity.html).",
	}, func(ip, username, password string) (RouterDriver, error) {
		return NewVivoFibra(ip, username, password)
	})
}

func NewVivoFibra(ip, username, password string) (*VivoFibra, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &VivoFibra{
		BaseURL:  normalizeBaseURL(ip),
		Username: username,
		Password: password,
		client:   &http.Client{Jar: jar, Timeout: 12 * time.Second},
	}, nil
}

func (v *VivoFibra) Meta() DriverMeta {
	m, _ := GetDriverMeta("vivo_fibra")
	return m
}

func (v *VivoFibra) Login() error {
	_, _ = v.client.Get(v.BaseURL + "/padrao")
	form := url.Values{}
	form.Set("loginUsername", v.Username)
	form.Set("loginPassword", v.Password)
	form.Set("AuthInfo", base64.StdEncoding.EncodeToString([]byte(v.Username+":"+v.Password)))

	resp, err := v.client.PostForm(v.BaseURL+"/login.cgi", form)
	if err != nil {
		return fmt.Errorf("Vivo Fibra inacessivel em %s: %w", v.BaseURL, err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode >= 400 || strings.Contains(strings.ToLower(string(b)), "invalid") {
		return fmt.Errorf("login rejeitado no roteador Vivo Fibra (verifique usuario/senha)")
	}
	return nil
}

func parseVivoSSIDs(html string) (ssids []SSIDInfo, sessionKey string) {
	reKey := regexp.MustCompile(`(?i)sessionKey\s*=\s*['"]?(\d+)['"]?`)
	if m := reKey.FindStringSubmatch(html); len(m) >= 2 {
		sessionKey = m[1]
	}
	reOpt := regexp.MustCompile(`(?i)<option[^>]*value=['"]([^'"]+)['"][^>]*>([^<]+)</option>`)
	for _, m := range reOpt.FindAllStringSubmatch(html, -1) {
		val := strings.TrimSpace(m[1])
		lbl := strings.TrimSpace(m[2])
		if strings.HasPrefix(strings.ToLower(val), "wl") && lbl != "" {
			ssids = append(ssids, SSIDInfo{
				InstID: val,
				Alias:  val,
				ESSID:  lbl,
				Enable: "1",
			})
		}
	}
	return ssids, sessionKey
}

func (v *VivoFibra) ListSSIDs() ([]SSIDInfo, error) {
	if err := v.Login(); err != nil {
		return nil, err
	}
	resp, err := v.client.Get(v.BaseURL + "/wlsecurity.html")
	if err != nil {
		return nil, fmt.Errorf("falha ao ler wlsecurity.html na Vivo Fibra: %w", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	ssids, _ := parseVivoSSIDs(string(b))
	if len(ssids) == 0 {
		return nil, fmt.Errorf("nenhuma rede Wi-Fi listada em wlsecurity.html")
	}
	return ssids, nil
}

func (v *VivoFibra) RotatePassword(opts RotateOptions) (*RotateResult, error) {
	if err := v.Login(); err != nil {
		return nil, err
	}
	resp, err := v.client.Get(v.BaseURL + "/wlsecurity.html")
	if err != nil {
		return nil, err
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	ssids, sessKey := parseVivoSSIDs(string(b))

	var target *SSIDInfo
	for i := range ssids {
		if (opts.TargetInstID != "" && ssids[i].InstID == opts.TargetInstID) ||
			(opts.TargetSSID != "" && strings.EqualFold(ssids[i].ESSID, opts.TargetSSID)) {
			target = &ssids[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("rede Wi-Fi %q nao encontrada no roteador Vivo Fibra", opts.TargetSSID)
	}

	newPass := strings.TrimSpace(opts.CustomPassword)
	if newPass == "" {
		newPass, err = GenerateEasyPassword(opts.PasswordPrefix, opts.PasswordDigitCount, target.CurrentPassword)
		if err != nil {
			return nil, err
		}
	}

	form := url.Values{}
	form.Set("wlSsidIdx", target.InstID)
	form.Set("wlSsid", target.ESSID)
	form.Set("wlWpaPsk", newPass)
	if opts.IsolateClients {
		form.Set("wlAPIsolation", "1")
	}
	if sessKey != "" {
		form.Set("sessionKey", sessKey)
	}
	postResp, err := v.client.PostForm(v.BaseURL+"/wlsecurity.wl", form)
	if err != nil {
		return nil, fmt.Errorf("falha ao salvar senha no roteador Vivo Fibra: %w", err)
	}
	postResp.Body.Close()
	if postResp.StatusCode >= 400 {
		return nil, fmt.Errorf("Vivo Fibra rejeitou alteracao (HTTP %d)", postResp.StatusCode)
	}

	return &RotateResult{
		SSID:        target.ESSID,
		InstID:      target.InstID,
		OldPassword: target.CurrentPassword,
		NewPassword: newPass,
	}, nil
}
