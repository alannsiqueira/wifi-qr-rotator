package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIntelbrasMockFlow(t *testing.T) {
	var savedPwd string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/goform/login":
			fmt.Fprint(w, `{"ok":true}`)
		case "/goform/getWifi":
			fmt.Fprint(w, `{"wifiSSID":"LojaInterna","guestSSID":"IntelbrasClientes"}`)
		case "/goform/setWifi":
			_ = r.ParseForm()
			savedPwd = r.FormValue("guestPwd")
			fmt.Fprint(w, `{"ok":true}`)
		}
	}))
	defer srv.Close()

	drv, err := NewDriver("intelbras", srv.URL, "admin", "admin123")
	if err != nil {
		t.Fatalf("NewDriver(intelbras) error: %v", err)
	}
	res, err := drv.RotatePassword(RotateOptions{TargetSSID: "IntelbrasClientes", PasswordPrefix: "cia", PasswordDigitCount: 5})
	if err != nil || savedPwd != res.NewPassword {
		t.Fatalf("Intelbras rotate failed: res=%+v saved=%q err=%v", res, savedPwd, err)
	}
}

func TestTPLinkMockFlow(t *testing.T) {
	var savedKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/cgi-bin/luci/;stok=/login":
			fmt.Fprint(w, `{"success":true,"data":{"stok":"abc999"}}`)
		case r.Method == http.MethodGet:
			fmt.Fprint(w, `{"success":true,"data":{"ssid":"ArcherClientes"}}`)
		case r.Method == http.MethodPost:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			savedKey, _ = body["psk_key"].(string)
			fmt.Fprint(w, `{"success":true}`)
		}
	}))
	defer srv.Close()

	drv, err := NewDriver("tplink", srv.URL, "admin", "admin123")
	if err != nil {
		t.Fatalf("NewDriver(tplink) error: %v", err)
	}
	res, err := drv.RotatePassword(RotateOptions{TargetSSID: "ArcherClientes", PasswordPrefix: "cia", PasswordDigitCount: 5})
	if err != nil || savedKey != res.NewPassword {
		t.Fatalf("TPLink rotate failed: res=%+v saved=%q err=%v", res, savedKey, err)
	}
}

func TestMikroTikMockFlow(t *testing.T) {
	var patchedKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/rest/interface/wireless":
			fmt.Fprint(w, `[{".id":"*1","name":"wlan2","ssid":"MikroTikClientes","security-profile":"guest-prof"}]`)
		case r.URL.Path == "/rest/interface/wireless/security-profiles":
			fmt.Fprint(w, `[{".id":"*2","name":"guest-prof"}]`)
		case r.Method == http.MethodPatch:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			patchedKey, _ = body["wpa2-pre-shared-key"].(string)
			fmt.Fprint(w, `{}`)
		}
	}))
	defer srv.Close()

	drv, err := NewDriver("mikrotik", srv.URL, "admin", "pass")
	if err != nil {
		t.Fatalf("NewDriver(mikrotik) error: %v", err)
	}
	res, err := drv.RotatePassword(RotateOptions{TargetSSID: "MikroTikClientes", PasswordPrefix: "cia", PasswordDigitCount: 5})
	if err != nil || patchedKey != res.NewPassword {
		t.Fatalf("MikroTik rotate failed: res=%+v patched=%q err=%v", res, patchedKey, err)
	}
}

func TestOpenWrtMockFlow(t *testing.T) {
	var setKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rpc struct {
			Params []json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&rpc)
		var obj, method string
		_ = json.Unmarshal(rpc.Params[1], &obj)
		_ = json.Unmarshal(rpc.Params[2], &method)
		switch obj + "." + method {
		case "session.login":
			fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":[0,{"ubus_rpc_session":"sid777"}]}`)
		case "uci.get":
			fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":[0,{"values":{"guest_iface":{".type":"wifi-iface","ssid":"OpenWrtClientes","key":"cia00001"}}}]}`)
		case "uci.set":
			var p struct {
				Values map[string]string `json:"values"`
			}
			_ = json.Unmarshal(rpc.Params[3], &p)
			setKey = p.Values["key"]
			fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":[0]}`)
		default:
			fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":[0]}`)
		}
	}))
	defer srv.Close()

	drv, err := NewDriver("openwrt", srv.URL, "root", "rootpass")
	if err != nil {
		t.Fatalf("NewDriver(openwrt) error: %v", err)
	}
	res, err := drv.RotatePassword(RotateOptions{TargetSSID: "OpenWrtClientes", PasswordPrefix: "cia", PasswordDigitCount: 5})
	if err != nil || setKey != res.NewPassword {
		t.Fatalf("OpenWrt rotate failed: res=%+v setKey=%q err=%v", res, setKey, err)
	}
}
