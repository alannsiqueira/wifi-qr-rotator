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
	PendingCount  int    `json:"pending_count"`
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
	return ExecuteWithPassword(force, reason, "")
}

func ExecuteWithPassword(force bool, reason, customPassword string) (*RunSummary, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("erro ao carregar configuracao: %w", err)
	}
	if cfg.Router.Model == "" {
		cfg.Router.Model = "zte_f6201b"
	}
	meta, _ := router.GetDriverMeta(cfg.Router.Model)
	if cfg.Router.SSID == "" || (meta.NeedsLogin && cfg.Router.IP == "") {
		return nil, fmt.Errorf("roteador ou SSID ainda nao configurado; abra o assistente de configuracao primeiro")
	}

	qPath, _ := config.QueuePath()
	sheetsTok, _ := cfg.GetGoogleSheetsToken()
	// Tenta descarregar pendencias antigas antes da nova execucao
	if qPath != "" && storage.CountPending(qPath) > 0 {
		if rep, qErr := storage.FlushPending(qPath, sheetsTok); qErr == nil && rep.Processed > 0 {
			AppendLog("FILA OFFLINE: %d pendencia(s) sincronizada(s), %d restante(s).", rep.Processed, rep.Remaining)
		}
	}

	now := time.Now()
	slot := ComputeSlot(now, cfg.Schedule)
	isoWeek := isoWeekString(now)
	nowStr := now.Format("02/01/2006 15:04")

	if !force && cfg.State.LastSlot == slot {
		msg := fmt.Sprintf("SKIP: Turno %s ja rotacionado anteriormente.", slot)
		AppendLog("%s", msg)
		return &RunSummary{
			Skipped:      true,
			Slot:         slot,
			SSID:         cfg.Router.SSID,
			NewPassword:  cfg.State.LastPassword,
			PendingCount: storage.CountPending(qPath),
			Message:      msg,
		}, nil
	}

	if reason == "" {
		reason = fmt.Sprintf("Rotacao automatica (%s)", cfg.Schedule.Mode)
	}

	AppendLog("INICIO: Rotacao Wi-Fi '%s' via driver '%s' (Slot=%s, Force=%v)", cfg.Router.SSID, cfg.Router.Model, slot, force)

	var routerPass string
	if meta.NeedsLogin {
		routerPass, err = cfg.GetRouterPassword()
		if err != nil {
			AppendLog("ERRO DPAPI: %v", err)
			return nil, fmt.Errorf("falha ao descriptografar senha do roteador: %w", err)
		}
		if routerPass == "" {
			return nil, fmt.Errorf("senha do roteador nao definida na configuracao")
		}
	}

	drv, err := router.NewDriver(cfg.Router.Model, cfg.Router.IP, cfg.Router.Username, routerPass)
	if err != nil {
		return nil, err
	}

	res, err := drv.RotatePassword(router.RotateOptions{
		TargetSSID:         cfg.Router.SSID,
		TargetInstID:       cfg.Router.InstID,
		CustomPassword:     customPassword,
		PasswordPrefix:     cfg.Router.PasswordPrefix,
		PasswordDigitCount: cfg.Router.PasswordDigitCount,
		IsolateClients:     cfg.Router.IsolateClients,
		MaxUsers:           cfg.Router.MaxUsers,
	})
	if err != nil {
		AppendLog("ERRO ROTEADOR (%s): %v", cfg.Router.Model, err)
		return nil, err
	}
	AppendLog("ROTEADOR OK (%s): Nova senha '%s' confirmada na rede '%s' (%s).", cfg.Router.Model, res.NewPassword, res.SSID, res.InstID)

	summary := &RunSummary{
		Slot:        slot,
		SSID:        res.SSID,
		NewPassword: res.NewPassword,
	}

	// 2. Papel de parede dinamico (QR Code 100% offline, multi-monitor, sem tocar no logo base)
	if cfg.Wallpaper.Enabled {
		dataDir, _ := config.DataDir()
		outFile := filepath.Join(dataDir, fmt.Sprintf("wallpaper_wifi_%s_%s.jpg", res.NewPassword, now.Format("20060102_150405")))
		mw, mh := wallpaper.ResolutionForMonitor(cfg.Wallpaper.TargetMonitorID)
		err := wallpaper.RenderToFile(wallpaper.RenderOptions{
			BaseLogoPath: cfg.Wallpaper.BaseLogoPath,
			SSID:         res.SSID,
			Password:     res.NewPassword,
			CardTitle:    cfg.Wallpaper.CardTitle,
			CardSubtitle: cfg.Wallpaper.CardSubtitle,
			Position:     cfg.Wallpaper.Position,
			ShowPassword: cfg.Wallpaper.ShowPassword,
			AccentHex:    cfg.Wallpaper.AccentHex,
			Width:        mw,
			Height:       mh,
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
			if err := wallpaper.ApplyWallpaperToMonitor(cfg.Wallpaper.TargetMonitorID, outFile); err != nil {
				AppendLog("WALLPAPER AVISO: erro ao aplicar: %v", err)
			} else {
				wallpaper.CleanupOldWallpapers(dataDir, outFile)
				cfg.Wallpaper.CurrentFile = outFile
				summary.WallpaperFile = outFile
				AppendLog("WALLPAPER OK: Aplicado '%s' (%dx%d).", outFile, mw, mh)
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

	// 3. Planilha Local (.xlsx formatado com QR Code embutido ou .csv) + fila offline se Excel estiver aberto
	formatHint := fmt.Sprintf("%s<%d números>", cfg.Router.PasswordPrefix, cfg.Router.PasswordDigitCount)
	if cfg.Storage.LocalCSVEnabled && cfg.Storage.LocalCSVPath != "" {
		if err := storage.UpdateLocalSpreadsheet(cfg.Storage.LocalCSVPath, entry, formatHint); err != nil {
			summary.CSVStatus = "NA FILA (Excel aberto/bloqueado): " + err.Error()
			AppendLog("PLANILHA LOCAL AVISO (enfileirado para retry): %v", err)
			if qPath != "" {
				_ = storage.EnqueuePending(qPath, storage.PendingItem{
					Target:     "local",
					FilePath:   cfg.Storage.LocalCSVPath,
					FormatHint: formatHint,
					Entry:      entry,
					LastError:  err.Error(),
				})
			}
		} else {
			summary.CSVStatus = "OK"
			AppendLog("PLANILHA LOCAL OK: Gravado em %s", cfg.Storage.LocalCSVPath)
		}
	}

	// 4. Google Sheets Webhook (opcional) + fila offline se internet cair
	if strings.TrimSpace(cfg.Storage.GoogleSheetsURL) != "" {
		if err := storage.SendToGoogleSheetsWebhook(cfg.Storage.GoogleSheetsURL, sheetsTok, entry); err != nil {
			summary.SheetsStatus = "NA FILA (sem conexao/erro): " + err.Error()
			AppendLog("SHEETS AVISO (enfileirado para retry): %v", err)
			if qPath != "" {
				_ = storage.EnqueuePending(qPath, storage.PendingItem{
					Target:     "gsheets",
					WebhookURL: cfg.Storage.GoogleSheetsURL,
					Entry:      entry,
					LastError:  err.Error(),
				})
			}
		} else {
			summary.SheetsStatus = "OK"
			AppendLog("SHEETS OK: Enviado ao Google Sheets Webhook.")
		}
	}

	// 5. Atualiza estado e salva config (normaliza SSID caso tenha vindo com entidades XML)
	if res.SSID != "" {
		cfg.Router.SSID = res.SSID
	}
	cfg.Router.InstID = res.InstID
	cfg.State.LastPassword = res.NewPassword
	cfg.State.LastSlot = slot
	cfg.State.LastRotated = nowStr
	if err := config.Save(cfg); err != nil {
		AppendLog("CONFIG AVISO: falha ao salvar estado: %v", err)
	}

	summary.PendingCount = storage.CountPending(qPath)
	summary.Message = fmt.Sprintf("Senha '%s' aplicada na rede '%s' com sucesso!", res.NewPassword, res.SSID)
	AppendLog("SUCESSO TOTAL: %s", summary.Message)
	return summary, nil
}
