package router

import (
	"fmt"
	"strings"
)

// ManualDriver permite usar o Wi-Fi QR Rotator em qualquer loja cujo roteador
// tenha acesso bloqueado pela operadora ou ainda nao possua driver automatico.
// Ele nao acessa o roteador: apenas gera (ou usa a senha informada) para atualizar
// o papel de parede com QR Code, a planilha Excel (.xlsx), o Google Sheets e a Placa PDF.
type ManualDriver struct{}

func init() {
	Register(99, DriverMeta{
		ID:          "manual",
		Name:        "Modo Manual / QR Only (sem acesso ao roteador)",
		Category:    "manual",
		Maturity:    "stable",
		DefaultUser: "",
		NeedsLogin:  false,
		Description: "Não acessa o roteador: gera ou usa a senha informada e atualiza papel de parede QR, Excel, Google Sheets e Placa PDF.",
	}, func(ip, username, password string) (RouterDriver, error) {
		return &ManualDriver{}, nil
	})
}

func (m *ManualDriver) Meta() DriverMeta {
	meta, _ := GetDriverMeta("manual")
	return meta
}

func (m *ManualDriver) ListSSIDs() ([]SSIDInfo, error) {
	return []SSIDInfo{}, nil
}

func (m *ManualDriver) RotatePassword(opts RotateOptions) (*RotateResult, error) {
	ssid := strings.TrimSpace(opts.TargetSSID)
	if ssid == "" {
		return nil, fmt.Errorf("informe o nome da rede Wi-Fi (SSID) para gerar o QR Code no Modo Manual")
	}
	newPass := strings.TrimSpace(opts.CustomPassword)
	var err error
	if newPass == "" {
		newPass, err = GenerateEasyPassword(opts.PasswordPrefix, opts.PasswordDigitCount, "")
		if err != nil {
			return nil, err
		}
	}
	return &RotateResult{
		SSID:        ssid,
		InstID:      "MANUAL",
		NewPassword: newPass,
	}, nil
}
