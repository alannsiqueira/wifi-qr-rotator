package router

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestZteCryptoRoundTrip(t *testing.T) {
	enc, err := zteAESEncrypt("cia48704", "1234567890123456", "6543210987654321")
	if err != nil {
		t.Fatalf("zteAESEncrypt error: %v", err)
	}
	dec, err := zteAESDecrypt(enc, "1234567890123456", "6543210987654321")
	if err != nil {
		t.Fatalf("zteAESDecrypt error: %v", err)
	}
	if dec != "cia48704" {
		t.Fatalf("expected cia48704, got %q", dec)
	}

	rsaOut, err := zteRSAEncrypt("1234567890123456+6543210987654321")
	if err != nil || rsaOut == "" {
		t.Fatalf("zteRSAEncrypt failed: %v", err)
	}
}

func TestDecodeHexEscapes(t *testing.T) {
	got := decodeHexEscapes(`\x41\x42\x31`)
	if got != "AB1" {
		t.Fatalf("expected AB1, got %q", got)
	}
}

func TestGenerateEasyPassword(t *testing.T) {
	pw, err := GenerateEasyPassword("cia", 5, "cia12345")
	if err != nil {
		t.Fatalf("GenerateEasyPassword error: %v", err)
	}
	if len(pw) < 8 || pw == "cia12345" {
		t.Fatalf("invalid generated password: %q", pw)
	}
}

func TestZteEncodeComponentSpacesAndPlus(t *testing.T) {
	if got := zteEncodeComponent("Cia da Saude CLIENTES"); got != "Cia%20da%20Saude%20CLIENTES" {
		t.Errorf("zteEncodeComponent espaco = %q, esperado Cia%%20da%%20Saude%%20CLIENTES", got)
	}
	if got := zteEncodeComponent("A+B & C"); got != "A%2BB%20%26%20C" {
		t.Errorf("zteEncodeComponent +/& = %q, esperado A%%2BB%%20%%26%%20C", got)
	}
}

func TestParseZteSSIDsUnescapesXMLEntities(t *testing.T) {
	tok := "1234567890123456"
	rev := reverseString(tok)
	encPw, err := zteAESEncrypt("cia55123", tok, rev)
	if err != nil {
		t.Fatalf("zteAESEncrypt falhou: %v", err)
	}

	xmlBody := fmt.Sprintf(`<ajax_response_xml_root>
	<Instance>
		<ParaName>_InstID</ParaName><ParaValue>DEV.WIFI.AP2</ParaValue>
		<ParaName>Alias</ParaName><ParaValue>SSID2</ParaValue>
		<ParaName>ESSID</ParaName><ParaValue>Cia&#32;da&#32;Saude&#32;CLIENTES</ParaValue>
		<ParaName>Enable</ParaName><ParaValue>1</ParaValue>
	</Instance>
	<Instance>
		<ParaName>_InstID</ParaName><ParaValue>DEV.WIFI.AP2.PSK1</ParaValue>
		<ParaName>KeyPassphrase</ParaName><ParaValue>%s</ParaValue>
	</Instance>
	<Instance>
		<ParaName>_InstID</ParaName><ParaValue>DEV.WIFI.AP3</ParaValue>
		<ParaName>Alias</ParaName><ParaValue>SSID3</ParaValue>
		<ParaName>ESSID</ParaName><ParaValue>Loja&#32;&amp;&#32;Cafe</ParaValue>
	</Instance>
</ajax_response_xml_root>`, encPw)

	ssids := parseZteSSIDs(xmlBody, tok)
	if len(ssids) != 2 {
		t.Fatalf("esperado 2 SSIDs, obtido %d", len(ssids))
	}
	if ssids[0].ESSID != "Cia da Saude CLIENTES" {
		t.Errorf("ESSID[0] = %q, esperado %q", ssids[0].ESSID, "Cia da Saude CLIENTES")
	}
	if ssids[0].CurrentPassword != "cia55123" {
		t.Errorf("CurrentPassword = %q, esperado cia55123", ssids[0].CurrentPassword)
	}
	if ssids[1].ESSID != "Loja & Cafe" {
		t.Errorf("ESSID[1] = %q, esperado %q", ssids[1].ESSID, "Loja & Cafe")
	}
}

func TestZteF6201BMockRotateSSIDWithSpacesAndEntities(t *testing.T) {
	tok := "ABC1234567890XYZ"
	rev := reverseString(tok)
	var appliedBody string
	currentPw := "cia11223"

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		typ := r.URL.Query().Get("_type")
		tag := r.URL.Query().Get("_tag")
		switch {
		case typ == "" && tag == "":
			_, _ = w.Write([]byte("<html>ZTE F6201B</html>"))
		case typ == "loginData" && tag == "login_entry" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"sess_token":"SESS01"}`))
		case typ == "loginData" && tag == "login_token":
			_, _ = w.Write([]byte(`<ajax_response_xml_root>TOK99</ajax_response_xml_root>`))
		case typ == "loginData" && tag == "login_entry" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"login_need_refresh":true}`))
		case typ == "loginData" && tag == "logout_entry":
			_, _ = w.Write([]byte(`ok`))
		case typ == "menuView" && tag == "wlanBasic":
			// _sessionTmpToken em hex escapes (\x41\x42...)
			var hexEsc strings.Builder
			for i := 0; i < len(tok); i++ {
				fmt.Fprintf(&hexEsc, `\x%02x`, tok[i])
			}
			fmt.Fprintf(w, `<script>var _sessionTmpToken = "%s";</script>`, hexEsc.String())
		case typ == "menuData" && tag == "wlan_wlansssidconf_lua.lua" && r.Method == http.MethodGet:
			encPw, _ := zteAESEncrypt(currentPw, tok, rev)
			fmt.Fprintf(w, `<ajax_response_xml_root>
				<Instance>
					<ParaName>_InstID</ParaName><ParaValue>DEV.WIFI.AP2</ParaValue>
					<ParaName>Alias</ParaName><ParaValue>SSID2</ParaValue>
					<ParaName>WLANViewName</ParaName><ParaValue>DEV.WIFI.RD1</ParaValue>
					<ParaName>ESSID</ParaName><ParaValue>Cia&#32;da&#32;Saude&#32;CLIENTES</ParaValue>
					<ParaName>Enable</ParaName><ParaValue>1</ParaValue>
				</Instance>
				<Instance>
					<ParaName>_InstID</ParaName><ParaValue>DEV.WIFI.AP2.PSK1</ParaValue>
					<ParaName>KeyPassphrase</ParaName><ParaValue>%s</ParaValue>
				</Instance>
			</ajax_response_xml_root>`, encPw)
		case typ == "menuData" && tag == "wlan_wlansssidconf_lua.lua" && r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			appliedBody = string(b)
			if !strings.Contains(appliedBody, "ESSID=Cia%20da%20Saude%20CLIENTES&") {
				_, _ = w.Write([]byte(`<ajax_response_xml_root><IF_ERRORID>197</IF_ERRORID><IF_ERRORSTR>FAIL</IF_ERRORSTR><IF_ERRORPARAM>ESSID</IF_ERRORPARAM></ajax_response_xml_root>`))
				return
			}
			// Simula que o roteador gravou uma nova senha (nao conseguimos decriptar RSA sem chave privada, mas o teste valida o envio do ESSID)
			_, _ = w.Write([]byte(`<ajax_response_xml_root><IF_ERRORSTR>SUCC</IF_ERRORSTR></ajax_response_xml_root>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	z, err := NewZTEF6201B(srv.URL, "user", "pass")
	if err != nil {
		t.Fatalf("NewZTEF6201B falhou: %v", err)
	}
	// Passa propositalmente o SSID com entidade &#32; (como estava salvo em config.json antigo)
	_, err = z.RotatePassword(RotateOptions{
		TargetSSID:         "Cia&#32;da&#32;Saude&#32;CLIENTES",
		TargetInstID:       "DEV.WIFI.AP2",
		PasswordPrefix:     "cia",
		PasswordDigitCount: 5,
		IsolateClients:     true,
		MaxUsers:           32,
	})
	// O mock nao possui a chave privada RSA do ZTE para atualizar currentPw na re-leitura pos-gravacao,
	// entao valida que o POST Apply passou com ESSID=%20 e so falhou na verificacao pos-gravacao do mock.
	if err == nil || !strings.Contains(err.Error(), "verificacao pos-gravacao") {
		t.Fatalf("erro inesperado (esperava passar Apply e parar apenas na re-leitura RSA do mock): %v\nappliedBody=%s", err, appliedBody)
	}
	if !strings.Contains(appliedBody, "ESSID=Cia%20da%20Saude%20CLIENTES&") {
		t.Fatalf("POST Apply nao enviou ESSID com %%20 limpo: %s", appliedBody)
	}
}
