package router

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const zteF6201BPubKeyB64 = "MIICIjANBgkqhkiG9w0BAQEFAAOCAg8AMIICCgKCAgEAwlo/vZBnSJ2MyJ0dbNcwDvzPqBN+O/BPvLX93GIJVSZmquJHD9X6Xn6VYeM9mRKzjEbXPlv73Dj/gjjtNj9jTq2QVyW2Sd4ZkY9e3h1ALCCCfkbjnmSqedyrcvXriTeW+J65jhBje6lTJbafmC5qbGiItjt0OeOkT+Vb4S7hYPSWIjeYYBh+7Y/fg25Rt2a+RgC8dahvJ3ttB1LHXADroCm6q7G+lpbRAlpC8jjc0rZdS0c6HcBoYgzW8vxjj2fTuFy3CZZTrpPyTv/C8K6BhjTnjRe6ocgFVyQ0RIYfx2hxSJcuauR57OzfMzlgFQv3RAXguDZtuVUFLO2sAiwLELph3Acfy9Eh58SHcswZvsOSXY0JNb0XeRM9gxpntLRfM6TB7f9hYtYTDw5oKdyNBY+nnEa/IpBUjndGDrSs3Z4BxRbYcJEwkKQZkvw/5TpQYbkD6sTRVSlZPaXSjeCl0hsLCttqwJqRZcjbWXrINBYFw8PYE14Xr9BCyPgqocdQh7FgvasVgG6u5mLR1PBZo4EFF/LdY0yvMG5rl9egBk1XD/UMayhRtmSQEUzYt3eEWLBbqJB6MbVJ2ygcv5ELReDY0SWXw1PIEbHeP51A/MyB6kwSgZwdoQW3JiaPnGHMaE0NqfAYPNiGJLMsmvT/rNUI/8iSCW+WvSzx9tByUxsCAwEAAQ=="

type SSIDInfo struct {
	InstID             string `json:"inst_id"`
	PSKInstID          string `json:"psk_inst_id"`
	Alias              string `json:"alias"`
	WLANViewName       string `json:"wlan_view_name"`
	ESSID              string `json:"essid"`
	Enable             string `json:"enable"`
	ESSIDHideEnable    string `json:"essid_hide_enable"`
	BeaconType         string `json:"beacon_type"`
	AuthMode           string `json:"auth_mode"`
	EncryptType        string `json:"encrypt_type"`
	VapIsolationEnable string `json:"vap_isolation_enable"`
	MaxUserNum         string `json:"max_user_num"`
	CurrentPassword    string `json:"current_password,omitempty"`
}

type ZTEF6201B struct {
	BaseURL  string
	Username string
	Password string
	modelID  string
	pubKey   string
	client   *http.Client
}

func init() {
	Register(10, DriverMeta{
		ID:          "zte_f6201b",
		Name:        "ZTE ZXHN F6201B (Operadoras / Unifique)",
		Category:    "operadora",
		Maturity:    "stable",
		DefaultUser: "user",
		NeedsLogin:  true,
		Description: "Validado em hardware real (SHA-256 + AES-256-CBC + RSA + verificação pós-gravação).",
	}, func(ip, username, password string) (RouterDriver, error) {
		return NewZTEF6201B(ip, username, password)
	})

	Register(15, DriverMeta{
		ID:          "zte_family",
		Name:        "ZTE Família ONT (F670L / F680 / F6600P)",
		Category:    "operadora",
		Maturity:    "beta",
		DefaultUser: "user",
		NeedsLogin:  true,
		Description: "Protocolo web ZTE ZXHN com leitura dinâmica de chave RSA (para outros modelos ZTE de operadoras).",
	}, func(ip, username, password string) (RouterDriver, error) {
		z, err := NewZTEF6201B(ip, username, password)
		if err != nil {
			return nil, err
		}
		z.modelID = "zte_family"
		return z, nil
	})
}

func (z *ZTEF6201B) Meta() DriverMeta {
	id := z.modelID
	if id == "" {
		id = "zte_f6201b"
	}
	if m, ok := GetDriverMeta(id); ok {
		return m
	}
	return DriverMeta{ID: id, Name: "ZTE ZXHN F6201B", Category: "operadora", Maturity: "stable", DefaultUser: "user", NeedsLogin: true}
}

func NewZTEF6201B(ip, username, password string) (*ZTEF6201B, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	base := normalizeBaseURL(ip)
	return &ZTEF6201B{
		BaseURL:  base,
		Username: username,
		Password: password,
		modelID:  "zte_f6201b",
		pubKey:   zteF6201BPubKeyB64,
		client: &http.Client{
			Jar:     jar,
			Timeout: 12 * time.Second,
		},
	}, nil
}

func decodeHexEscapes(s string) string {
	re := regexp.MustCompile(`\\x([0-9a-fA-F]{2})`)
	return re.ReplaceAllStringFunc(s, func(m string) string {
		v, err := strconv.ParseUint(m[2:], 16, 8)
		if err != nil {
			return m
		}
		return string([]byte{byte(v)})
	})
}

func zteEncodeComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func reverseString(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

func zteAESEncrypt(plain, keyStr, ivStr string) (string, error) {
	key := sha256.Sum256([]byte(keyStr))
	ivFull := sha256.Sum256([]byte(ivStr))
	iv := ivFull[:16]

	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	pt := []byte(plain)
	rem := len(pt) % aes.BlockSize
	if rem != 0 {
		pt = append(pt, make([]byte, aes.BlockSize-rem)...)
	} else if len(pt) == 0 {
		pt = make([]byte, aes.BlockSize)
	}
	ct := make([]byte, len(pt))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, pt)
	return base64.StdEncoding.EncodeToString(ct), nil
}

func zteAESDecrypt(b64, keyStr, ivStr string) (string, error) {
	ct, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return "", err
	}
	if len(ct) == 0 || len(ct)%aes.BlockSize != 0 {
		return "", fmt.Errorf("tamanho invalido do ciphertext AES (%d)", len(ct))
	}
	key := sha256.Sum256([]byte(keyStr))
	ivFull := sha256.Sum256([]byte(ivStr))
	iv := ivFull[:16]

	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	pt := make([]byte, len(ct))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(pt, ct)
	return string(bytes.TrimRight(pt, "\x00")), nil
}

func zteRSAEncrypt(plain string) (string, error) {
	der, err := base64.StdEncoding.DecodeString(zteF6201BPubKeyB64)
	if err != nil {
		return "", err
	}
	pubAny, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return "", fmt.Errorf("falha ao carregar chave publica RSA do ZTE: %w", err)
	}
	pubKey, ok := pubAny.(*rsa.PublicKey)
	if !ok {
		return "", fmt.Errorf("chave publica RSA inesperada")
	}
	ct, err := rsa.EncryptPKCS1v15(rand.Reader, pubKey, []byte(plain))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(ct), nil
}

func RandomDigits(n int) (string, error) {
	if n <= 0 {
		return "", nil
	}
	var sb strings.Builder
	ten := big.NewInt(10)
	for i := 0; i < n; i++ {
		num, err := rand.Int(rand.Reader, ten)
		if err != nil {
			return "", err
		}
		sb.WriteByte(byte('0' + num.Int64()))
	}
	return sb.String(), nil
}

func normalizeStrongPrefix(prefix string) string {
	p := strings.TrimSpace(prefix)
	if p == "" {
		return "Cia"
	}
	var hasUpper, hasLower bool
	for _, r := range p {
		if r >= 'A' && r <= 'Z' {
			hasUpper = true
		} else if r >= 'a' && r <= 'z' {
			hasLower = true
		}
	}
	switch {
	case hasUpper && hasLower:
		return p
	case !hasUpper && hasLower:
		// Capitaliza a primeira letra minuscula ASCII (ex: "cia" -> "Cia")
		b := []byte(p)
		for i, ch := range b {
			if ch >= 'a' && ch <= 'z' {
				b[i] = ch - ('a' - 'A')
				break
			}
		}
		return string(b)
	case hasUpper && !hasLower:
		// Mantem a primeira maiuscula e converte as demais para minuscula (ex: "CIA" -> "Cia")
		b := []byte(p)
		firstUpper := true
		convertedLower := false
		for i, ch := range b {
			if ch >= 'A' && ch <= 'Z' {
				if firstUpper {
					firstUpper = false
					continue
				}
				b[i] = ch + ('a' - 'A')
				convertedLower = true
			}
		}
		if !convertedLower {
			return string(b) + "a"
		}
		return string(b)
	default:
		// Sem letras (ex: so numeros/simbolos): prefixa com "Wifi"
		return "Wifi" + p
	}
}

func isStrongWifiPassword(pw string) bool {
	if len(pw) < 8 {
		return false
	}
	var hasUpper, hasLower, hasDigit bool
	for _, r := range pw {
		switch {
		case r >= 'A' && r <= 'Z':
			hasUpper = true
		case r >= 'a' && r <= 'z':
			hasLower = true
		case r >= '0' && r <= '9':
			hasDigit = true
		}
	}
	return hasUpper && hasLower && hasDigit
}

func GenerateEasyPassword(prefix string, digits int, oldPass string) (string, error) {
	if digits < 4 {
		digits = 4
	}
	safePrefix := normalizeStrongPrefix(prefix)
	banned := map[string]bool{
		"00000": true, "11111": true, "22222": true, "33333": true, "44444": true,
		"55555": true, "66666": true, "77777": true, "88888": true, "99999": true,
		"12345": true, "54321": true, "01234": true, "98765": true,
	}
	for i := 0; i < 60; i++ {
		d, err := RandomDigits(digits)
		if err != nil {
			return "", err
		}
		if strings.HasPrefix(d, "0") || banned[d] {
			continue
		}
		cand := safePrefix + d
		if len(cand) < 8 {
			// WPA2 exige no minimo 8 caracteres
			extra, err := RandomDigits(8 - len(cand))
			if err != nil {
				return "", err
			}
			cand += extra
		}
		if cand != oldPass && isStrongWifiPassword(cand) {
			return cand, nil
		}
	}
	d, err := RandomDigits(digits)
	if err != nil {
		return "", err
	}
	cand := safePrefix + d
	if len(cand) < 8 {
		extra, err := RandomDigits(8 - len(cand))
		if err != nil {
			return "", err
		}
		cand += extra
	}
	return cand, nil
}

func (z *ZTEF6201B) getString(path string) (string, error) {
	resp, err := z.client.Get(z.BaseURL + path)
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

func (z *ZTEF6201B) Login() error {
	if _, err := z.getString("/"); err != nil {
		return fmt.Errorf("roteador ZTE inacessivel em %s: %w", z.BaseURL, err)
	}
	entryRaw, err := z.getString("/?_type=loginData&_tag=login_entry")
	if err != nil {
		return fmt.Errorf("falha ao obter login_entry: %w", err)
	}
	var entryPre struct {
		SessToken string `json:"sess_token"`
	}
	if err := json.Unmarshal([]byte(entryRaw), &entryPre); err != nil {
		return fmt.Errorf("resposta inesperada de login_entry (modelo diferente de ZTE F6201B?): %w", err)
	}

	tokResp, err := z.getString("/?_type=loginData&_tag=login_token")
	if err != nil {
		return fmt.Errorf("falha ao obter login_token: %w", err)
	}
	reTok := regexp.MustCompile(`<ajax_response_xml_root>([^<]+)</ajax_response_xml_root>`)
	m := reTok.FindStringSubmatch(tokResp)
	if len(m) < 2 {
		return fmt.Errorf("login_token nao encontrado na resposta do ZTE")
	}
	loginTok := m[1]

	sum := sha256.Sum256([]byte(z.Password + loginTok))
	hashHex := strings.ToLower(hex.EncodeToString(sum[:]))

	form := url.Values{}
	form.Set("action", "login")
	form.Set("Username", z.Username)
	form.Set("Password", hashHex)
	form.Set("_sessionTOKEN", entryPre.SessToken)

	resp, err := z.client.PostForm(z.BaseURL+"/?_type=loginData&_tag=login_entry", form)
	if err != nil {
		return fmt.Errorf("falha no POST de login: %w", err)
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(resp.Body)

	var loginResp struct {
		LoginNeedRefresh bool   `json:"login_need_refresh"`
		LoginErrMsg      string `json:"loginErrMsg"`
	}
	if err := json.Unmarshal(bodyBytes, &loginResp); err != nil {
		return fmt.Errorf("erro ao interpretar resposta de login: %w", err)
	}
	if !loginResp.LoginNeedRefresh {
		return fmt.Errorf("login rejeitado pelo ZTE (usuario/senha incorretos ou sessao bloqueada): %s", string(bodyBytes))
	}

	// ZTE requer reload da raiz apos login_need_refresh
	_, _ = z.getString("/")
	return nil
}

func (z *ZTEF6201B) Logout() {
	form := url.Values{}
	form.Set("IF_LogOff", "1")
	resp, err := z.client.PostForm(z.BaseURL+"/?_type=loginData&_tag=logout_entry", form)
	if err == nil && resp != nil {
		resp.Body.Close()
	}
}

func (z *ZTEF6201B) fetchWlanState() (sessTmpToken string, xmlBody string, err error) {
	view, err := z.getString("/?_type=menuView&_tag=wlanBasic&Menu3Location=0")
	if err != nil {
		return "", "", fmt.Errorf("falha ao abrir pagina wlanBasic: %w", err)
	}
	reTmp := regexp.MustCompile(`_sessionTmpToken\s*=\s*"((?:\\x[0-9a-fA-F]{2})+)"`)
	matches := reTmp.FindAllStringSubmatch(view, -1)
	if len(matches) == 0 {
		return "", "", fmt.Errorf("_sessionTmpToken nao encontrado em wlanBasic")
	}
	sessTmpToken = decodeHexEscapes(matches[len(matches)-1][1])

	xmlBody, err = z.getString("/?_type=menuData&_tag=wlan_wlansssidconf_lua.lua")
	if err != nil {
		return "", "", fmt.Errorf("falha ao ler configuracao Wi-Fi do ZTE: %w", err)
	}
	return sessTmpToken, xmlBody, nil
}

func parseZteSSIDs(xmlBody, sessTmpToken string) []SSIDInfo {
	revToken := reverseString(sessTmpToken)

	// Captura blocos <Instance>...</Instance>
	reInst := regexp.MustCompile(`(?s)<Instance>(.*?)</Instance>`)
	rePair := regexp.MustCompile(`<ParaName>([^<]+)</ParaName><ParaValue>([^<]*)</ParaValue>`)

	apMap := map[string]*SSIDInfo{}
	pskMap := map[string]string{} // "DEV.WIFI.AP2" -> decrypted password
	pskIDMap := map[string]string{}
	order := []string{}

	for _, im := range reInst.FindAllStringSubmatch(xmlBody, -1) {
		block := im[1]
		params := map[string]string{}
		for _, pm := range rePair.FindAllStringSubmatch(block, -1) {
			params[pm[1]] = html.UnescapeString(pm[2])
		}
		instID := params["_InstID"]
		if instID == "" {
			continue
		}
		if strings.Contains(instID, ".PSK") {
			parent := strings.Split(instID, ".PSK")[0]
			pskIDMap[parent] = instID
			if enc := params["KeyPassphrase"]; enc != "" {
				if dec, err := zteAESDecrypt(enc, sessTmpToken, revToken); err == nil {
					pskMap[parent] = dec
				}
			}
			continue
		}
		if strings.HasPrefix(instID, "DEV.WIFI.AP") && params["ESSID"] != "" {
			info := &SSIDInfo{
				InstID:             instID,
				PSKInstID:          instID + ".PSK1",
				Alias:              params["Alias"],
				WLANViewName:       params["WLANViewName"],
				ESSID:              params["ESSID"],
				Enable:             params["Enable"],
				ESSIDHideEnable:    params["ESSIDHideEnable"],
				BeaconType:         params["BeaconType"],
				AuthMode:           params["11iAuthMode"],
				EncryptType:        params["11iEncryptType"],
				VapIsolationEnable: params["VapIsolationEnable"],
				MaxUserNum:         params["MaxUserNum"],
			}
			apMap[instID] = info
			order = append(order, instID)
		}
	}

	var result []SSIDInfo
	for _, id := range order {
		info := apMap[id]
		if pid, ok := pskIDMap[id]; ok {
			info.PSKInstID = pid
		}
		if pw, ok := pskMap[id]; ok {
			info.CurrentPassword = pw
		}
		result = append(result, *info)
	}
	return result
}

// ListSSIDs faz login, lista todas as redes Wi-Fi configuradas no ZTE F6201B e faz logout.
func (z *ZTEF6201B) ListSSIDs() ([]SSIDInfo, error) {
	if err := z.Login(); err != nil {
		return nil, err
	}
	defer z.Logout()

	tok, xmlBody, err := z.fetchWlanState()
	if err != nil {
		return nil, err
	}
	ssids := parseZteSSIDs(xmlBody, tok)
	if len(ssids) == 0 {
		return nil, fmt.Errorf("nenhuma rede Wi-Fi encontrada na resposta do ZTE")
	}
	return ssids, nil
}

type RotateOptions struct {
	TargetSSID         string
	TargetInstID       string // opcional; se vazio, busca pelo TargetSSID
	CustomPassword     string // opcional (usado no Modo Manual ou quando especificado)
	PasswordPrefix     string
	PasswordDigitCount int
	IsolateClients     bool
	MaxUsers           int
}

type RotateResult struct {
	SSID        string
	InstID      string
	OldPassword string
	NewPassword string
}

func isOpenZteBeacon(beacon string) bool {
	b := strings.TrimSpace(beacon)
	return b == "" || strings.EqualFold(b, "None") || strings.EqualFold(b, "Basic") || strings.EqualFold(b, "Open")
}

func normalizeZteSecurity(beaconType, authMode, encType string) (string, string, string) {
	b := strings.TrimSpace(beaconType)
	if isOpenZteBeacon(b) {
		b = "11i"
	}
	a := strings.TrimSpace(authMode)
	if a == "" || strings.EqualFold(a, "None") || (!strings.Contains(strings.ToUpper(a), "PSK") && !strings.Contains(strings.ToUpper(a), "SAE")) {
		a = "PSKAuthentication"
	}
	e := strings.TrimSpace(encType)
	if !strings.EqualFold(e, "AESEncryption") && !strings.EqualFold(e, "TKIPandAESEncryption") {
		e = "AESEncryption"
	}
	return b, a, e
}

func (z *ZTEF6201B) RotatePassword(opts RotateOptions) (*RotateResult, error) {
	if err := z.Login(); err != nil {
		return nil, err
	}
	defer z.Logout()

	sessTmpToken, xmlBefore, err := z.fetchWlanState()
	if err != nil {
		return nil, err
	}
	ssids := parseZteSSIDs(xmlBefore, sessTmpToken)

	targetSSID := strings.TrimSpace(html.UnescapeString(opts.TargetSSID))
	var target *SSIDInfo
	for i := range ssids {
		s := &ssids[i]
		if opts.TargetInstID != "" && s.InstID == opts.TargetInstID {
			if targetSSID == "" || strings.EqualFold(s.ESSID, targetSSID) {
				target = s
				break
			}
		}
	}
	if target == nil && targetSSID != "" {
		for i := range ssids {
			if strings.EqualFold(ssids[i].ESSID, targetSSID) {
				target = &ssids[i]
				break
			}
		}
	}
	if target == nil {
		return nil, fmt.Errorf("rede Wi-Fi '%s' (%s) nao encontrada no ZTE", targetSSID, opts.TargetInstID)
	}

	newPass, err := GenerateEasyPassword(opts.PasswordPrefix, opts.PasswordDigitCount, target.CurrentPassword)
	if err != nil {
		return nil, err
	}

	cryptoKey, err := RandomDigits(16)
	if err != nil {
		return nil, err
	}
	cryptoIv, err := RandomDigits(16)
	if err != nil {
		return nil, err
	}
	encNewPass, err := zteAESEncrypt(newPass, cryptoKey, cryptoIv)
	if err != nil {
		return nil, err
	}
	encKeyIv, err := zteRSAEncrypt(cryptoKey + "+" + cryptoIv)
	if err != nil {
		return nil, err
	}

	vapIso := "0"
	if opts.IsolateClients {
		vapIso = "1"
	}
	maxUsers := opts.MaxUsers
	if maxUsers <= 0 {
		maxUsers = 32
	}
	alias := target.Alias
	if alias == "" {
		alias = "SSID2"
	}
	viewName := target.WLANViewName
	if viewName == "" {
		viewName = "DEV.WIFI.RD1"
	}
	hideEnable := target.ESSIDHideEnable
	if hideEnable == "" {
		hideEnable = "0"
	}
	beaconType, authMode, encType := normalizeZteSecurity(target.BeaconType, target.AuthMode, target.EncryptType)

	parts := []string{
		"IF_ACTION=Apply",
		"_InstID=" + target.InstID,
		"_InstID_PSK=" + target.PSKInstID,
		"_PSKCONIG=Y",
		"Enable=1",
		"Alias=" + alias,
		"WLANViewName=" + viewName,
		"ESSID=" + zteEncodeComponent(target.ESSID),
		"ESSIDHideEnable=" + hideEnable,
		"BeaconType=" + beaconType,
		"11iAuthMode=" + authMode,
		"11iEncryptType=" + encType,
		"VapIsolationEnable=" + vapIso,
		"MaxUserNum=" + strconv.Itoa(maxUsers),
		"KeyPassphrase=" + zteEncodeComponent(encNewPass),
		"encode=" + zteEncodeComponent(encKeyIv),
		"_sessionTOKEN=" + zteEncodeComponent(sessTmpToken),
	}
	postBody := strings.Join(parts, "&")

	digest := sha256.Sum256([]byte(postBody))
	digestHex := strings.ToLower(hex.EncodeToString(digest[:]))
	checkHeader, err := zteRSAEncrypt(digestHex)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, z.BaseURL+"/?_type=menuData&_tag=wlan_wlansssidconf_lua.lua", strings.NewReader(postBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("Check", checkHeader)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	resp, err := z.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("falha ao aplicar senha no ZTE: %w", err)
	}
	applyRespBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	applyResp := string(applyRespBytes)
	if !strings.Contains(applyResp, "<IF_ERRORSTR>SUCC</IF_ERRORSTR>") || strings.Contains(applyResp, "<IF_ERRORSTR>FAIL</IF_ERRORSTR>") {
		return nil, fmt.Errorf("ZTE rejeitou atualizacao da rede %s: %s", target.ESSID, applyResp)
	}

	// Re-leitura obrigatoria para provar gravacao no roteador (senha E criptografia WPA2 ativa)
	time.Sleep(2 * time.Second)
	tok2, xmlAfter, err := z.fetchWlanState()
	if err != nil {
		return nil, fmt.Errorf("falha na verificacao pos-gravacao: %w", err)
	}
	afterList := parseZteSSIDs(xmlAfter, tok2)
	var afterTarget *SSIDInfo
	for i := range afterList {
		if afterList[i].InstID == target.InstID {
			afterTarget = &afterList[i]
			break
		}
	}
	if afterTarget == nil {
		return nil, fmt.Errorf("verificacao pos-gravacao falhou: instancia %s nao encontrada na re-leitura", target.InstID)
	}
	if isOpenZteBeacon(afterTarget.BeaconType) {
		return nil, fmt.Errorf("verificacao pos-gravacao falhou: a rede '%s' continuou SEM SENHA (BeaconType=%q) no roteador ZTE — ative WPA2-PSK ou verifique os requisitos de senha do roteador", target.ESSID, afterTarget.BeaconType)
	}
	if afterTarget.CurrentPassword == "" || afterTarget.CurrentPassword != newPass {
		return nil, fmt.Errorf("verificacao pos-gravacao falhou: esperado=%q, lido=%q", newPass, afterTarget.CurrentPassword)
	}

	return &RotateResult{
		SSID:        target.ESSID,
		InstID:      target.InstID,
		OldPassword: target.CurrentPassword,
		NewPassword: newPass,
	}, nil
}
