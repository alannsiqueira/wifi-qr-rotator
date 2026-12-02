package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// FranchiseProfile representa um modelo sanitizado de configuracao para replicar
// em outras lojas/filiais sem nunca exportar senhas, tokens ou historico local.
type FranchiseProfile struct {
	SchemaVersion int               `json:"schema_version"`
	AutoUpdate    bool              `json:"auto_update"`
	Tray          TrayConfig        `json:"tray"`
	Router        RouterProfile     `json:"router"`
	Wallpaper     WallpaperProfile  `json:"wallpaper"`
	Schedule      ScheduleConfig    `json:"schedule"`
}

type RouterProfile struct {
	Model              string `json:"model"`
	IP                 string `json:"ip"`
	Username           string `json:"username"`
	IsolateClients     bool   `json:"isolate_clients"`
	MaxUsers           int    `json:"max_users"`
	PasswordPrefix     string `json:"password_prefix"`
	PasswordDigitCount int    `json:"password_digit_count"`
}

type WallpaperProfile struct {
	Enabled      bool   `json:"enabled"`
	BaseLogoPath string `json:"base_logo_path"`
	CardTitle    string `json:"card_title"`
	CardSubtitle string `json:"card_subtitle"`
	Position     string `json:"position"`
	ShowPassword bool   `json:"show_password"`
	AccentHex    string `json:"accent_hex"`
}

func ExportProfile(cfg *AppConfig) ([]byte, error) {
	if cfg == nil {
		return nil, fmt.Errorf("configuracao vazia")
	}
	prof := FranchiseProfile{
		SchemaVersion: 1,
		AutoUpdate:    cfg.AutoUpdate,
		Tray:          cfg.Tray,
		Router: RouterProfile{
			Model:              cfg.Router.Model,
			IP:                 cfg.Router.IP,
			Username:           cfg.Router.Username,
			IsolateClients:     cfg.Router.IsolateClients,
			MaxUsers:           cfg.Router.MaxUsers,
			PasswordPrefix:     cfg.Router.PasswordPrefix,
			PasswordDigitCount: cfg.Router.PasswordDigitCount,
		},
		Wallpaper: WallpaperProfile{
			Enabled:      cfg.Wallpaper.Enabled,
			BaseLogoPath: cfg.Wallpaper.BaseLogoPath,
			CardTitle:    cfg.Wallpaper.CardTitle,
			CardSubtitle: cfg.Wallpaper.CardSubtitle,
			Position:     cfg.Wallpaper.Position,
			ShowPassword: cfg.Wallpaper.ShowPassword,
			AccentHex:    cfg.Wallpaper.AccentHex,
		},
		Schedule: cfg.Schedule,
	}
	return json.MarshalIndent(prof, "", "  ")
}

// ImportProfile aplica um perfil de franquia sobre a configuracao atual preservando
// credenciais locais (DPAPI), SSID/planilha da filial e estado de rotacao.
func ImportProfile(cfg *AppConfig, rawJSON []byte) error {
	rawJSON = bytes.TrimPrefix(rawJSON, []byte{0xEF, 0xBB, 0xBF})
	var prof FranchiseProfile
	if err := json.Unmarshal(rawJSON, &prof); err != nil {
		return fmt.Errorf("arquivo de perfil JSON invalido: %w", err)
	}
	if prof.SchemaVersion <= 0 {
		return fmt.Errorf("arquivo nao parece ser um perfil valido do Wi-Fi QR Rotator")
	}

	cfg.AutoUpdate = prof.AutoUpdate
	cfg.Tray = prof.Tray

	if strings.TrimSpace(prof.Router.Model) != "" {
		cfg.Router.Model = prof.Router.Model
	}
	if strings.TrimSpace(prof.Router.IP) != "" {
		cfg.Router.IP = prof.Router.IP
	}
	if strings.TrimSpace(prof.Router.Username) != "" {
		cfg.Router.Username = prof.Router.Username
	}
	cfg.Router.IsolateClients = prof.Router.IsolateClients
	if prof.Router.MaxUsers > 0 {
		cfg.Router.MaxUsers = prof.Router.MaxUsers
	}
	if strings.TrimSpace(prof.Router.PasswordPrefix) != "" {
		cfg.Router.PasswordPrefix = prof.Router.PasswordPrefix
	}
	if prof.Router.PasswordDigitCount >= 4 {
		cfg.Router.PasswordDigitCount = prof.Router.PasswordDigitCount
	}

	cfg.Wallpaper.Enabled = prof.Wallpaper.Enabled
	if strings.TrimSpace(prof.Wallpaper.BaseLogoPath) != "" {
		cfg.Wallpaper.BaseLogoPath = prof.Wallpaper.BaseLogoPath
	}
	if strings.TrimSpace(prof.Wallpaper.CardTitle) != "" {
		cfg.Wallpaper.CardTitle = prof.Wallpaper.CardTitle
	}
	if strings.TrimSpace(prof.Wallpaper.CardSubtitle) != "" {
		cfg.Wallpaper.CardSubtitle = prof.Wallpaper.CardSubtitle
	}
	if strings.TrimSpace(prof.Wallpaper.Position) != "" {
		cfg.Wallpaper.Position = prof.Wallpaper.Position
	}
	cfg.Wallpaper.ShowPassword = prof.Wallpaper.ShowPassword
	if strings.TrimSpace(prof.Wallpaper.AccentHex) != "" {
		cfg.Wallpaper.AccentHex = prof.Wallpaper.AccentHex
	}

	cfg.Schedule = prof.Schedule
	return nil
}
