package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegistryAndManualDriver(t *testing.T) {
	drivers := ListDrivers()
	if len(drivers) < 3 {
		t.Fatalf("expected at least 3 drivers registered, got %d", len(drivers))
	}

	drv, err := NewDriver("manual", "", "", "")
	if err != nil {
		t.Fatalf("NewDriver(manual) error: %v", err)
	}
	res, err := drv.RotatePassword(RotateOptions{
		TargetSSID:     "LojaTeste",
		CustomPassword: "cia99887",
	})
	if err != nil {
		t.Fatalf("Manual RotatePassword error: %v", err)
	}
	if res.SSID != "LojaTeste" || res.NewPassword != "cia99887" {
		t.Fatalf("unexpected manual result: %+v", res)
	}

	resAuto, err := drv.RotatePassword(RotateOptions{
		TargetSSID:         "LojaTeste",
		PasswordPrefix:     "cia",
		PasswordDigitCount: 5,
	})
	if err != nil || !strings.HasPrefix(resAuto.NewPassword, "Cia") || !isStrongWifiPassword(resAuto.NewPassword) {
		t.Fatalf("unexpected manual auto-generated result: %+v err=%v", resAuto, err)
	}
}

func TestAutoDetectZTEAndHuawei(t *testing.T) {
	zteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery == "_type=loginData&_tag=login_entry" {
			fmt.Fprint(w, `{"sess_token":"abc123","login_need_refresh":false}`)
			return
		}
		fmt.Fprint(w, `<html><head><title>ZXHN F6201B</title></head><body>ZTE</body></html>`)
	}))
	defer zteSrv.Close()

	det, err := AutoDetect(zteSrv.URL)
	if err != nil {
		t.Fatalf("AutoDetect ZTE failed: %v", err)
	}
	if det.DetectedModel != "zte_f6201b" {
		t.Fatalf("expected zte_f6201b, got %q (%s)", det.DetectedModel, det.Evidence)
	}

	hwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/asp/GetRandCount.asp" {
			fmt.Fprint(w, "a1b2c3d4e5f60718293a4b5c")
			return
		}
		fmt.Fprint(w, `<html><head><title>Huawei EG8145V5</title></head></html>`)
	}))
	defer hwSrv.Close()

	detHw, err := AutoDetect(hwSrv.URL)
	if err != nil {
		t.Fatalf("AutoDetect Huawei failed: %v", err)
	}
	if detHw.DetectedModel != "huawei_ont" {
		t.Fatalf("expected huawei_ont, got %q (%s)", detHw.DetectedModel, detHw.Evidence)
	}
}

func TestHuaweiONTMockFlow(t *testing.T) {
	var appliedPass string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/asp/GetRandCount.asp":
			fmt.Fprint(w, "deadbeef1234567890abcdef")
		case "/login.cgi":
			fmt.Fprint(w, "OK")
		case "/html/bbsp/wlan/wlan.asp":
			fmt.Fprint(w, `<input name="onttoken" value="tok999">
			<script>
			var Wlan = new Array(
			  new stWlan("InternetGatewayDevice.LANDevice.1.WLANConfiguration.1","LojaInterna","1"),
			  new stWlan("InternetGatewayDevice.LANDevice.1.WLANConfiguration.2","ciaclientes","1")
			);
			</script>`)
		case "/html/amp/wlanbasic/set.cgi":
			_ = r.ParseForm()
			appliedPass = r.FormValue("k.PreSharedKey")
			fmt.Fprint(w, "OK")
		default:
			fmt.Fprint(w, "OK")
		}
	}))
	defer srv.Close()

	drv, err := NewDriver("huawei_ont", srv.URL, "telecomadmin", "admintelecom")
	if err != nil {
		t.Fatalf("NewDriver(huawei_ont) error: %v", err)
	}
	ssids, err := drv.ListSSIDs()
	if err != nil || len(ssids) != 2 {
		t.Fatalf("expected 2 SSIDs, got %d (err=%v)", len(ssids), err)
	}
	res, err := drv.RotatePassword(RotateOptions{
		TargetSSID:         "ciaclientes",
		PasswordPrefix:     "cia",
		PasswordDigitCount: 5,
		IsolateClients:     true,
		MaxUsers:           20,
	})
	if err != nil {
		t.Fatalf("Huawei RotatePassword error: %v", err)
	}
	if appliedPass == "" || appliedPass != res.NewPassword {
		t.Fatalf("expected appliedPass=%q, got %q", res.NewPassword, appliedPass)
	}
}
