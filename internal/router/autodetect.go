package router

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type DetectResult struct {
	DetectedModel string `json:"detected_model"`
	ModelName     string `json:"model_name"`
	Maturity      string `json:"maturity"`
	Evidence      string `json:"evidence"`
	Title         string `json:"title"`
	ServerHeader  string `json:"server_header"`
}

func normalizeBaseURL(ip string) string {
	base := strings.TrimRight(strings.TrimSpace(ip), "/")
	if base == "" {
		base = "192.168.1.1"
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	return base
}

func extractHTMLTitle(html string) string {
	re := regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	m := re.FindStringSubmatch(html)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(m[1], " "))
}

// AutoDetect consulta a pagina inicial e endpoints leves no gateway para sugerir o driver compativel.
func AutoDetect(ip string) (*DetectResult, error) {
	base := normalizeBaseURL(ip)
	client := &http.Client{Timeout: 5 * time.Second}

	resp, err := client.Get(base + "/")
	if err != nil {
		return nil, fmt.Errorf("roteador inacessivel em %s: %w", base, err)
	}
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	resp.Body.Close()

	body := string(bodyBytes)
	lower := strings.ToLower(body)
	serverHdr := resp.Header.Get("Server")
	lowerSrv := strings.ToLower(serverHdr)
	title := extractHTMLTitle(body)

	res := &DetectResult{
		Title:        title,
		ServerHeader: serverHdr,
	}

	pick := func(id, evidence string) (*DetectResult, error) {
		res.DetectedModel = id
		res.Evidence = evidence
		if meta, ok := GetDriverMeta(id); ok {
			res.ModelName = meta.Name
			res.Maturity = meta.Maturity
		} else {
			res.ModelName = id
			res.Maturity = "beta"
		}
		return res, nil
	}

	// 1. ZTE ZXHN F6201B / Familia ZTE (login_entry JSON)
	if r2, err := client.Get(base + "/?_type=loginData&_tag=login_entry"); err == nil {
		b2, _ := io.ReadAll(io.LimitReader(r2.Body, 8192))
		r2.Body.Close()
		s2 := strings.ToLower(string(b2))
		if strings.Contains(s2, "sess_token") || strings.Contains(s2, "login_need_refresh") {
			if strings.Contains(lower, "f6201b") || strings.Contains(strings.ToLower(title), "f6201b") {
				return pick("zte_f6201b", "Endpoint ZTE login_entry + assinatura F6201B")
			}
			if strings.Contains(lower, "f670") || strings.Contains(lower, "f680") || strings.Contains(lower, "f6600") {
				return pick("zte_family", "Endpoint ZTE login_entry ("+title+")")
			}
			return pick("zte_f6201b", "Endpoint ZTE login_entry detectado")
		}
	}
	if strings.Contains(lower, "zxhn") || strings.Contains(lower, "zte") {
		if strings.Contains(lower, "f6201b") {
			return pick("zte_f6201b", "Assinatura HTML ZTE F6201B")
		}
		return pick("zte_family", "Assinatura HTML ZTE ("+title+")")
	}

	// 2. Huawei ONT (EG8145V5 / HG8145V5 / HG8245H)
	if r2, err := client.Get(base + "/asp/GetRandCount.asp"); err == nil {
		b2, _ := io.ReadAll(io.LimitReader(r2.Body, 1024))
		r2.Body.Close()
		if r2.StatusCode == 200 && len(strings.TrimSpace(string(b2))) >= 16 && !strings.Contains(strings.ToLower(string(b2)), "<html") {
			return pick("huawei_ont", "Endpoint Huawei /asp/GetRandCount.asp ativo")
		}
	}
	if strings.Contains(lower, "huawei") || strings.Contains(lower, "eg8145") || strings.Contains(lower, "hg8145") || strings.Contains(lower, "hg8245") {
		return pick("huawei_ont", "Assinatura HTML Huawei ONT ("+title+")")
	}

	// 3. Vivo Fibra (MitraStar / Askey)
	if strings.Contains(lower, "mitrastar") || strings.Contains(lower, "askey") || strings.Contains(lower, "vivo fibra") || strings.Contains(lower, "gpt-2741") || strings.Contains(lower, "rtf8115") {
		return pick("vivo_fibra", "Assinatura Vivo Fibra / MitraStar / Askey ("+title+")")
	}

	// 4. Nokia ONT
	if strings.Contains(lower, "nokia") || strings.Contains(lower, "g-140w") || strings.Contains(lower, "g-1425") || strings.Contains(lower, "alcatel-lucent") {
		return pick("nokia_ont", "Assinatura Nokia ONT ("+title+")")
	}

	// 5. Claro / NET Sagemcom
	if strings.Contains(lower, "sagemcom") || strings.Contains(lower, "f@st") || strings.Contains(lower, "claro") {
		return pick("claro_sagemcom", "Assinatura Sagemcom / Claro ("+title+")")
	}

	// 6. Intelbras
	if strings.Contains(lower, "intelbras") || strings.Contains(lower, "twibi") || strings.Contains(lower, "w5-1200") || strings.Contains(lower, "rx 1500") || strings.Contains(lower, "rx 3000") {
		return pick("intelbras", "Assinatura Intelbras ("+title+")")
	}

	// 7. TP-Link
	if strings.Contains(lower, "tp-link") || strings.Contains(lower, "archer") || strings.Contains(lower, "omada") || strings.Contains(lowerSrv, "tp-link") {
		return pick("tplink", "Assinatura TP-Link ("+title+")")
	}

	// 8. MikroTik
	if strings.Contains(lower, "mikrotik") || strings.Contains(lower, "routeros") || strings.Contains(lowerSrv, "mikrotik") {
		return pick("mikrotik", "Assinatura MikroTik RouterOS ("+title+")")
	}

	// 9. OpenWrt / LuCI
	if strings.Contains(lower, "openwrt") || strings.Contains(lower, "luci") || strings.Contains(lowerSrv, "uhttpd") {
		return pick("openwrt", "Assinatura OpenWrt / LuCI ("+title+")")
	}

	// Fallback: Modo Manual (QR Only)
	return pick("manual", fmt.Sprintf("Modelo não reconhecido automaticamente (Title=%q, Server=%q) — use o Modo Manual ou selecione o driver na lista.", title, serverHdr))
}
