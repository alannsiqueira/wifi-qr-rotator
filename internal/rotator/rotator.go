package rotator

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alannsiqueira/wifi-qr-rotator/internal/config"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/router"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/storage"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/wallpaper"
)

type RunSummary struct {
	Skipped       bool   `json:"skipped"`
	Slot          string `json:"slot"`
	SSID          string `json:"ssid"`
	NewPassword   string `json:"new_password"`
	WallpaperFile string `json:"wallpaper_file"`
	CSVStatus     string `json:"csv_status"`
	SheetsStatus  string `json:"sheets_status"`
	Message       string `json:"message"`
}

func AppendLog(format string, args ...any) {
	line := fmt.Sprintf("[%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
	p, err := config.LogPath()
	if err != nil {
		return
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

func isoWeekString(t time.Time) string {
	y, w := t.ISOWeek()
	return fmt.Sprintf("%04d-W%02d", y, w)
}

func ComputeSlot(now time.Time, sched config.ScheduleConfig) string {
	switch sched.Mode {
	case "weekly":
		return isoWeekString(now)
	case "daily":
		return now.Format("2006-01-02")
	default: // "6h" ou "custom"
		times := append([]string{}, sched.Times...)
		if len(times) == 0 {
			times = []string{"09:00", "15:00"}
		}
		sort.Strings(times)
		nowMin := now.Hour()*60 + now.Minute()
		bucket := 1
		for i, ts := range times {
			if parsed, err := time.Parse("15:04", strings.TrimSpace(ts)); err == nil {
				// Considera que o turno comeca 30min antes do horario nominal (para StartWhenAvailable)
				startMin := parsed.Hour()*60 + parsed.Minute() - 30
				if nowMin >= startMin {
					bucket = i + 1
				}
			}
		}
		return fmt.Sprintf("%s-T%d", now.Format("2006-01-02"), bucket)
	}
}

func Execute(force bool, reason string) (*RunSummary, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("erro ao carregar configuracao: %w", err)
	}
	if cfg.Router.IP == "" || cfg.Router.SSID == "" {
		return nil, fmt.Errorf("roteador ou SSID ainda nao configurado; abra o assistente de configuracao primeiro")
	}

	now := time.Now()
	slot := ComputeSlot(now, cfg.Schedule)
	isoWeek := isoWeekString(now)
	nowStr := now.Format("02/01/2006 15:04")

	if !force && cfg.State.LastSlot == slot {
		msg := fmt.Sprintf("SKIP: Turno %s ja rotacionado anteriormente.", slot)
		AppendLog("%s", msg)
		return &RunSummary{
			Skipped:     true,
			Slot:        slot,
			SSID:        cfg.Router.SSID,
			NewPassword: cfg.State.LastPassword,
			Message:     msg,
		}, nil
	}

	if reason == "" {
		reason = fmt.Sprintf("Rotacao automatica (%s)", cfg.Schedule.Mode)
	}

	AppendLog("INICIO: Rotacao Wi-Fi '%s' (Slot=%s, Force=%v)", cfg.Router.SSID, slot, force)

	routerPass, err := cfg.GetRouterPassword()
	if err != nil {
		AppendLog("ERRO DPAPI: %v", err)
		return nil, fmt.Errorf("falha ao descriptografar senha do roteador: %w", err)
	}
	if routerPass == "" {
		return nil, fmt.Errorf("senha do roteador nao definida na configuracao")
	}

	zte, err := router.NewZTEF6201B(cfg.Router.IP, cfg.Router.Username, routerPass)
	if err != nil {
		return nil, err
	}

	res, err := zte.RotatePassword(router.RotateOptions{
		TargetSSID:         cfg.Router.SSID,
		TargetInstID:       cfg.Router.InstID,
		PasswordPrefix:     cfg.Router.PasswordPrefix,
		PasswordDigitCount: cfg.Router.PasswordDigitCount,
		IsolateClients:     cfg.Router.IsolateClients,
		MaxUsers:           cfg.Router.MaxUsers,
	})
	if err != nil {
		AppendLog("ERRO ZTE: %v", err)
		return nil, err
	}
	AppendLog("ZTE OK: Nova senha '%s' confirmada na rede '%s' (%s).", res.NewPassword, res.SSID, res.InstID)

	summary := &RunSummary{
		Slot:        slot,
		SSID:        res.SSID,
		NewPassword: res.NewPassword,
	}

	// 2. Papel de parede dinamico (QR Code 100% offline, sem tocar no logo base)
	if cfg.Wallpaper.Enabled {
		dataDir, _ := config.DataDir()
		outFile := filepath.Join(dataDir, fmt.Sprintf("wallpaper_wifi_%s_%s.jpg", res.NewPassword, now.Format("20060102_150405")))
		err := wallpaper.RenderToFile(wallpaper.RenderOptions{
			BaseLogoPath: cfg.Wallpaper.BaseLogoPath,
			SSID:         res.SSID,
			Password:     res.NewPassword,
			CardTitle:    cfg.Wallpaper.CardTitle,
			CardSubtitle: cfg.Wallpaper.CardSubtitle,
			Position:     cfg.Wallpaper.Position,
			ShowPassword: cfg.Wallpaper.ShowPassword,
			AccentHex:    cfg.Wallpaper.AccentHex,
		}, outFile)
		if err != nil {
			AppendLog("WALLPAPER AVISO: erro ao renderizar: %v", err)
		} else {
			if cfg.Wallpaper.OriginalWallpaper == "" {
				cur := wallpaper.GetCurrentWallpaper()
				if cur != "" && !strings.Contains(strings.ToLower(cur), "wallpaper_wifi_") {
					cfg.Wallpaper.OriginalWallpaper = cur
				}
			}
			if err := wallpaper.ApplyWallpaper(outFile); err != nil {
				AppendLog("WALLPAPER AVISO: erro ao aplicar: %v", err)
			} else {
				wallpaper.CleanupOldWallpapers(dataDir, outFile)
				cfg.Wallpaper.CurrentFile = outFile
				summary.WallpaperFile = outFile
				AppendLog("WALLPAPER OK: Aplicado '%s'.", outFile)
			}
		}
	}

	entry := storage.HistoryEntry{
		DateTime: nowStr,
		Slot:     slot,
		ISOWeek:  isoWeek,
		SSID:     res.SSID,
		Password: res.NewPassword,
		Status:   "Trocada",
		Reason:   reason,
	}

	// 3. Planilha Local (.xlsx formatado com QR Code embutido ou .csv)
	if cfg.Storage.LocalCSVEnabled && cfg.Storage.LocalCSVPath != "" {
		formatHint := fmt.Sprintf("%s<%d números>", cfg.Router.PasswordPrefix, cfg.Router.PasswordDigitCount)
		if err := storage.UpdateLocalSpreadsheet(cfg.Storage.LocalCSVPath, entry, formatHint); err != nil {
			summary.CSVStatus = "ERRO: " + err.Error()
			AppendLog("PLANILHA LOCAL AVISO: %v", err)
		} else {
			summary.CSVStatus = "OK"
			AppendLog("PLANILHA LOCAL OK: Gravado em %s", cfg.Storage.LocalCSVPath)
		}
	}

	// 4. Google Sheets Webhook (opcional)
	if strings.TrimSpace(cfg.Storage.GoogleSheetsURL) != "" {
		tok, _ := cfg.GetGoogleSheetsToken()
		if err := storage.SendToGoogleSheetsWebhook(cfg.Storage.GoogleSheetsURL, tok, entry); err != nil {
			summary.SheetsStatus = "ERRO: " + err.Error()
			AppendLog("SHEETS AVISO: %v", err)
		} else {
			summary.SheetsStatus = "OK"
			AppendLog("SHEETS OK: Enviado ao Google Sheets Webhook.")
		}
	}

	// 5. Atualiza estado e salva config
	cfg.Router.InstID = res.InstID
	cfg.State.LastPassword = res.NewPassword
	cfg.State.LastSlot = slot
	cfg.State.LastRotated = nowStr
	if err := config.Save(cfg); err != nil {
		AppendLog("CONFIG AVISO: falha ao salvar estado: %v", err)
	}

	summary.Message = fmt.Sprintf("Senha '%s' aplicada na rede '%s' com sucesso!", res.NewPassword, res.SSID)
	AppendLog("SUCESSO TOTAL: %s", summary.Message)
	return summary, nil
}
