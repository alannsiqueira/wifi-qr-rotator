package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const (
	AppDirName  = "WifiQrRotator"
	TaskName    = "WifiQrRotatorAuto"
	DefaultSSID = "ciablumenau"
)

type RouterConfig struct {
	Model              string `json:"model"` // "zte_f6201b"
	IP                 string `json:"ip"`
	Username           string `json:"username"`
	PasswordEncrypted  string `json:"password_encrypted"` // Base64 DPAPI
	SSID               string `json:"ssid"`
	InstID             string `json:"inst_id"`              // ex: DEV.WIFI.AP2 (auto-detectado)
	IsolateClients     bool   `json:"isolate_clients"`      // VapIsolationEnable
	MaxUsers           int    `json:"max_users"`            // MaxUserNum
	PasswordPrefix     string `json:"password_prefix"`      // ex: "cia"
	PasswordDigitCount int    `json:"password_digit_count"` // ex: 5
}

type WallpaperConfig struct {
	Enabled           bool   `json:"enabled"`
	BaseLogoPath      string `json:"base_logo_path"`             // ex: C:\logo.jpg (intacto!)
	OriginalWallpaper string `json:"original_wallpaper"`         // salvo para restaurar no uninstall
	TargetMonitorID   string `json:"target_monitor_id,omitempty"` // "" = todos os monitores
	CardTitle         string `json:"card_title"`                 // ex: "Wi-Fi Clientes"
	CardSubtitle      string `json:"card_subtitle"`              // ex: "Aponte a câmera para conectar"
	Position          string `json:"position"`                   // bottom-right | bottom-left | top-right | top-left
	ShowPassword      bool   `json:"show_password"`              // mostrar senha escrita abaixo do QR
	AccentHex         string `json:"accent_hex"`                 // ex: "#A6CE39"
	CurrentFile       string `json:"current_file"`               // caminho do wallpaper gerado ativo
}

type StorageConfig struct {
	LocalCSVEnabled   bool   `json:"local_csv_enabled"`
	LocalCSVPath      string `json:"local_csv_path"`
	GoogleSheetsURL   string `json:"google_sheets_url"` // Google Apps Script Web App URL
	GoogleSheetsToken string `json:"google_sheets_token_encrypted"`
}

type ScheduleConfig struct {
	Enabled   bool     `json:"enabled"`
	Mode      string   `json:"mode"`  // "6h" | "daily" | "weekly" | "custom"
	Days      []string `json:"days"`  // Monday..Sunday
	Times     []string `json:"times"` // ex: ["09:00", "15:00"]
	AutoRetry bool     `json:"auto_retry"`
}

type State struct {
	LastPassword    string `json:"last_password"`
	LastSlot        string `json:"last_slot"`
	LastRotated     string `json:"last_rotated"`
	LastUpdateCheck string `json:"last_update_check"`
}

type TrayConfig struct {
	StartWithWindows bool `json:"start_with_windows"`
	QRWidgetEnabled  bool `json:"qr_widget_enabled"`
}

type AppConfig struct {
	AutoUpdate bool            `json:"auto_update"`
	Tray       TrayConfig      `json:"tray"`
	Router     RouterConfig    `json:"router"`
	Wallpaper  WallpaperConfig `json:"wallpaper"`
	Storage    StorageConfig   `json:"storage"`
	Schedule   ScheduleConfig  `json:"schedule"`
	State      State           `json:"state"`
}

func DataDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "AppData", "Local")
	}
	dir := filepath.Join(base, AppDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func ConfigPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func LogPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "rotator.log"), nil
}

func QueuePath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "pending_sync.json"), nil
}

func DefaultConfig() *AppConfig {
	dir, _ := DataDir()
	return &AppConfig{
		AutoUpdate: true,
		Tray: TrayConfig{
			StartWithWindows: true,
			QRWidgetEnabled:  true,
		},
		Router: RouterConfig{
			Model:              "zte_f6201b",
			IP:                 "192.168.1.1",
			Username:           "user",
			SSID:               "",
			IsolateClients:     true,
			MaxUsers:           32,
			PasswordPrefix:     "cia",
			PasswordDigitCount: 5,
		},
		Wallpaper: WallpaperConfig{
			Enabled:      true,
			BaseLogoPath: `C:\logo.jpg`,
			CardTitle:    "Wi-Fi Clientes",
			CardSubtitle: "Aponte a câmera para conectar",
			Position:     "bottom-right",
			ShowPassword: true,
			AccentHex:    "#A6CE39",
		},
		Storage: StorageConfig{
			LocalCSVEnabled: true,
			LocalCSVPath:    filepath.Join(dir, "wifi_clientes.xlsx"),
			GoogleSheetsURL: "",
		},
		Schedule: ScheduleConfig{
			Enabled:   true,
			Mode:      "6h",
			Days:      []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
			Times:     []string{"09:00", "15:00"},
			AutoRetry: true,
		},
	}
}

func Load() (*AppConfig, error) {
	p, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultConfig(), nil
		}
		return nil, err
	}
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	cfg := DefaultConfig()
	if err := json.Unmarshal(b, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func Save(cfg *AppConfig) error {
	p, err := ConfigPath()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

func (c *AppConfig) SetRouterPassword(plain string) error {
	if plain == "" {
		return nil
	}
	enc, err := ProtectString(plain)
	if err != nil {
		return err
	}
	c.Router.PasswordEncrypted = enc
	return nil
}

func (c *AppConfig) GetRouterPassword() (string, error) {
	if c.Router.PasswordEncrypted == "" {
		return "", nil
	}
	return UnprotectString(c.Router.PasswordEncrypted)
}

func (c *AppConfig) SetGoogleSheetsToken(plain string) error {
	if plain == "" {
		c.Storage.GoogleSheetsToken = ""
		return nil
	}
	enc, err := ProtectString(plain)
	if err != nil {
		return err
	}
	c.Storage.GoogleSheetsToken = enc
	return nil
}

func (c *AppConfig) GetGoogleSheetsToken() (string, error) {
	if c.Storage.GoogleSheetsToken == "" {
		return "", nil
	}
	return UnprotectString(c.Storage.GoogleSheetsToken)
}
