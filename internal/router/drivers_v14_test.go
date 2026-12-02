package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVivoFibraMockFlow(t *testing.T) {
	var savedPsk string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/padrao", "/login.cgi":
			fmt.Fprint(w, "OK")
		case "/wlsecurity.html":
			fmt.Fprint(w, `<script>var sessionKey='987654';</script><select><option value="wl0">LojaInterna</option><option value="wl0.1">VivoClientes</option></select>`)
		case "/wlsecurity.wl":
			_ = r.ParseForm()
			savedPsk = r.FormValue("wlWpaPsk")
			fmt.Fprint(w, "OK")
		}
	}))
	defer srv.Close()

	drv, err := NewDriver("vivo_fibra", srv.URL, "support", "12345678")
	if err != nil {
		t.Fatalf("NewDriver(vivo_fibra) error: %v", err)
	}
	ssids, err := drv.ListSSIDs()
	if err != nil || len(ssids) != 2 {
		t.Fatalf("expected 2 SSIDs, got %d (err=%v)", len(ssids), err)
	}
	res, err := drv.RotatePassword(RotateOptions{TargetSSID: "VivoClientes", PasswordPrefix: "cia", PasswordDigitCount: 5, IsolateClients: true})
	if err != nil || savedPsk != res.NewPassword {
		t.Fatalf("VivoFibra rotate failed: res=%+v saved=%q err=%v", res, savedPsk, err)
	}
}

func TestNokiaONTMockFlow(t *testing.T) {
	var savedKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/login_web_app.cgi" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"nonce":"abc123"}`)
		case r.URL.Path == "/login_web_app.cgi" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"csrf_token":"tok123"}`)
		case r.URL.Path == "/wlan_config_status_web_app.cgi" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"ssids":[{"id":"1","ssid":"NokiaClientes"}]}`)
		case r.URL.Path == "/wlan_config_status_web_app.cgi" && r.Method == http.MethodPost:
			_ = r.ParseForm()
			savedKey = r.FormValue("wpa_key")
			fmt.Fprint(w, `{"status":"ok"}`)
		}
	}))
	defer srv.Close()

	drv, err := NewDriver("nokia_ont", srv.URL, "admin", "secret")
	if err != nil {
		t.Fatalf("NewDriver(nokia_ont) error: %v", err)
	}
	res, err := drv.RotatePassword(RotateOptions{TargetSSID: "NokiaClientes", PasswordPrefix: "cia", PasswordDigitCount: 5})
	if err != nil || savedKey != res.NewPassword {
		t.Fatalf("Nokia rotate failed: res=%+v saved=%q err=%v", res, savedKey, err)
	}
}

func TestClaroSagemcomMockFlow(t *testing.T) {
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		switch callCount {
		case 1:
			fmt.Fprint(w, `{"reply":{"actions":[{"callbacks":[{"parameters":{"id":42}}]}]}}`)
		case 2:
			fmt.Fprint(w, `{"reply":{"actions":[{"callbacks":[{"parameters":{"value":[{"uid":2,"SSID":"ClaroClientes"}]}}]}]}}`)
		default:
			fmt.Fprint(w, `{"reply":{"actions":[{"callbacks":[{"parameters":{"status":"ok"}}]}]}}`)
		}
	}))
	defer srv.Close()

	drv, err := NewDriver("claro_sagemcom", srv.URL, "admin", "secret")
	if err != nil {
		t.Fatalf("NewDriver(claro_sagemcom) error: %v", err)
	}
	res, err := drv.RotatePassword(RotateOptions{TargetSSID: "ClaroClientes", PasswordPrefix: "cia", PasswordDigitCount: 5})
	if err != nil || res.NewPassword == "" {
		t.Fatalf("Claro Sagemcom rotate failed: res=%+v err=%v", res, err)
	}
}
