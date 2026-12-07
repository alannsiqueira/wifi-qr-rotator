//go:build windows

package webui

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/alannsiqueira/wifi-qr-rotator/internal/config"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/plaque"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/rotator"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/router"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/scheduler"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/storage"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/updater"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/wallpaper"
)

//go:embed index.html
var indexHTML []byte

//go:embed apps_script.gs
var appsScriptTemplate string

func ensureSheetsToken(cfg *config.AppConfig) (string, error) {
	tok, err := cfg.GetGoogleSheetsToken()
	if err == nil && tok != "" {
		return tok, nil
	}
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok = hex.EncodeToString(b)
	if err := cfg.SetGoogleSheetsToken(tok); err != nil {
		return "", err
	}
	_ = config.Save(cfg)
	return tok, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func wallpaperVisualChanged(a, b config.WallpaperConfig) bool {
	return a.Enabled != b.Enabled ||
		a.BaseLogoPath != b.BaseLogoPath ||
		a.TargetMonitorID != b.TargetMonitorID ||
		a.CardTitle != b.CardTitle ||
		a.CardSubtitle != b.CardSubtitle ||
		a.Position != b.Position ||
		a.ShowPassword != b.ShowPassword ||
		a.AccentHex != b.AccentHex
}

func applyWallpaperNow(cfg *config.AppConfig) (string, error) {
	if !cfg.Wallpaper.Enabled {
		return "", fmt.Errorf("o papel de parede dinâmico está desativado na configuração")
	}
	if strings.TrimSpace(cfg.Router.SSID) == "" {
		return "", fmt.Errorf("informe o nome da rede Wi-Fi (SSID) antes de aplicar o papel de parede")
	}
	if strings.TrimSpace(cfg.State.LastPassword) == "" {
		return "", fmt.Errorf("nenhuma senha Wi-Fi foi gerada ainda — clique em 'Trocar Senha Agora' primeiro")
	}
	dataDir, err := config.DataDir()
	if err != nil {
		return "", err
	}
	outFile := filepath.Join(dataDir, fmt.Sprintf("wallpaper_wifi_%s_%s.jpg", cfg.State.LastPassword, time.Now().Format("20060102_150405")))
	mw, mh := wallpaper.ResolutionForMonitor(cfg.Wallpaper.TargetMonitorID)
	if err := wallpaper.RenderToFile(wallpaper.RenderOptions{
		BaseLogoPath: cfg.Wallpaper.BaseLogoPath,
		SSID:         cfg.Router.SSID,
		Password:     cfg.State.LastPassword,
		CardTitle:    cfg.Wallpaper.CardTitle,
		CardSubtitle: cfg.Wallpaper.CardSubtitle,
		Position:     cfg.Wallpaper.Position,
		ShowPassword: cfg.Wallpaper.ShowPassword,
		AccentHex:    cfg.Wallpaper.AccentHex,
		Width:        mw,
		Height:       mh,
	}, outFile); err != nil {
		return "", fmt.Errorf("falha ao renderizar papel de parede: %w", err)
	}
	if err := wallpaper.ApplyWallpaperToMonitor(cfg.Wallpaper.TargetMonitorID, outFile); err != nil {
		return "", fmt.Errorf("falha ao aplicar papel de parede no Windows: %w", err)
	}
	wallpaper.CleanupOldWallpapers(dataDir, outFile)
	cfg.Wallpaper.CurrentFile = outFile
	_ = config.Save(cfg)
	rotator.AppendLog("WALLPAPER OK (painel): Reaplicado '%s' (%dx%d) sem alterar a senha do Wi-Fi.", outFile, mw, mh)
	return outFile, nil
}

func restoreOriginalWallpaper(cfg *config.AppConfig) (bool, error) {
	dataDir, _ := config.DataDir()
	restore := strings.TrimSpace(cfg.Wallpaper.OriginalWallpaper)
	if restore == "" {
		restore = strings.TrimSpace(cfg.Wallpaper.BaseLogoPath)
	}
	restored := false
	if restore != "" {
		if _, err := os.Stat(restore); err == nil {
			if err := wallpaper.ApplyWallpaper(restore); err != nil {
				return false, err
			}
			restored = true
		}
	}
	if dataDir != "" {
		wallpaper.CleanupOldWallpapers(dataDir, "")
	}
	cfg.Wallpaper.CurrentFile = ""
	_ = config.Save(cfg)
	if restored {
		rotator.AppendLog("WALLPAPER RESTAURADO: Papel de parede dinâmico desativado; fundo original restaurado para '%s'.", restore)
	}
	return restored, nil
}

// NewHandler cria o roteador HTTP do painel web (também utilizado nos testes automatizados).
func NewHandler(version string, exePath string, uninstallFn func() error) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		cfg, err := config.Load()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		sw, sh := wallpaper.ResolutionForMonitor(cfg.Wallpaper.TargetMonitorID)
		qPath, _ := config.QueuePath()
		safeCfg := *cfg
		safeCfg.Router.PasswordEncrypted = ""
		safeCfg.Storage.GoogleSheetsToken = ""
		writeJSON(w, 200, map[string]any{
			"version":             version,
			"config":              safeCfg,
			"drivers":             router.ListDrivers(),
			"monitors":            wallpaper.ListMonitors(),
			"pending_count":       storage.CountPending(qPath),
			"has_router_password": cfg.Router.PasswordEncrypted != "",
			"has_sheets_token":    cfg.Storage.GoogleSheetsToken != "",
			"task_status":         scheduler.GetTaskSummary(),
			"screen_res":          fmt.Sprintf("%dx%d", sw, sh),
		})
	})

	mux.HandleFunc("/api/autodetect", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "method not allowed"})
			return
		}
		var req struct {
			IP string `json:"ip"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		res, err := router.AutoDetect(req.IP)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/test-router", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "method not allowed"})
			return
		}
		var req struct {
			Model         string `json:"model"`
			IP            string `json:"ip"`
			Username      string `json:"username"`
			PasswordPlain string `json:"password_plain"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		model := req.Model
		if model == "" {
			model = "zte_f6201b"
		}
		meta, _ := router.GetDriverMeta(model)
		pw := req.PasswordPlain
		if meta.NeedsLogin && pw == "" {
			if cfg, err := config.Load(); err == nil {
				pw, _ = cfg.GetRouterPassword()
			}
		}
		if meta.NeedsLogin && pw == "" {
			writeJSON(w, 400, map[string]string{"error": "Informe a senha do roteador para testar."})
			return
		}
		drv, err := router.NewDriver(model, req.IP, req.Username, pw)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		ssids, err := drv.ListSSIDs()
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		for i := range ssids {
			ssids[i].CurrentPassword = ""
		}
		writeJSON(w, 200, map[string]any{"ssids": ssids, "driver": drv.Meta()})
	})

	mux.HandleFunc("/api/flush-queue", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "method not allowed"})
			return
		}
		qPath, _ := config.QueuePath()
		cfg, _ := config.Load()
		tok, _ := cfg.GetGoogleSheetsToken()
		rep, err := storage.FlushPending(qPath, tok)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, rep)
	})

	mux.HandleFunc("/api/gsheets-script", func(w http.ResponseWriter, r *http.Request) {
		cfg, err := config.Load()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		tok, err := ensureSheetsToken(cfg)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		code := strings.Replace(appsScriptTemplate, "__TOKEN__", tok, 1)
		writeJSON(w, 200, map[string]string{"code": code})
	})

	mux.HandleFunc("/api/test-gsheets", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "method not allowed"})
			return
		}
		var req struct {
			URL  string `json:"url"`
			SSID string `json:"ssid"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if strings.TrimSpace(req.URL) == "" {
			writeJSON(w, 400, map[string]string{"error": "Cole o link do App da Web do Google Sheets primeiro."})
			return
		}
		cfg, err := config.Load()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		tok, _ := cfg.GetGoogleSheetsToken()
		now := time.Now()
		y, wk := now.ISOWeek()
		ssid := strings.TrimSpace(req.SSID)
		if ssid == "" {
			ssid = cfg.Router.SSID
		}
		if ssid == "" {
			ssid = "wifi-clientes"
		}
		pass := cfg.State.LastPassword
		if pass == "" {
			pass = cfg.Router.PasswordPrefix + "12345"
		}
		entry := storage.HistoryEntry{
			DateTime: now.Format("02/01/2006 15:04"),
			Slot:     "TESTE",
			ISOWeek:  fmt.Sprintf("%04d-W%02d", y, wk),
			SSID:     ssid,
			Password: pass,
			Status:   "Teste",
			Reason:   "Teste de conexao pelo painel",
		}
		if err := storage.SendToGoogleSheetsWebhook(req.URL, tok, entry); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"message": "Conectado com sucesso! Confira as abas 'Senha Atual' e 'Historico' na sua planilha."})
	})

	mux.HandleFunc("/api/browse-image", func(w http.ResponseWriter, r *http.Request) {
		p, err := BrowseImageFile(r.URL.Query().Get("current"))
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"path": p})
	})

	mux.HandleFunc("/api/browse-spreadsheet", func(w http.ResponseWriter, r *http.Request) {
		p, err := BrowseSpreadsheetFile(r.URL.Query().Get("current"))
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"path": p})
	})

	mux.HandleFunc("/api/plaque.pdf", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		cfg, _ := config.Load()
		ssid := q.Get("ssid")
		if ssid == "" {
			ssid = cfg.Router.SSID
		}
		pass := q.Get("pass")
		if pass == "" {
			pass = cfg.State.LastPassword
		}
		baseLogo := q.Get("base")
		if baseLogo == "" {
			baseLogo = cfg.Wallpaper.BaseLogoPath
		}
		title := q.Get("title")
		if title == "" {
			title = cfg.Wallpaper.CardTitle
		}
		sub := q.Get("sub")
		if sub == "" {
			sub = cfg.Wallpaper.CardSubtitle
		}
		accent := q.Get("accent")
		if accent == "" {
			accent = cfg.Wallpaper.AccentHex
		}
		showPass := cfg.Wallpaper.ShowPassword
		if q.Has("show") {
			showPass = q.Get("show") != "0"
		}
		pdfBytes, err := plaque.GenerateA4PDFBytes(plaque.Options{
			BaseLogoPath: baseLogo,
			SSID:         ssid,
			Password:     pass,
			CardTitle:    title,
			CardSubtitle: sub,
			ShowPassword: showPass,
			AccentHex:    accent,
		})
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `inline; filename="placa_wifi_clientes.pdf"`)
		_, _ = w.Write(pdfBytes)
	})

	mux.HandleFunc("/api/preview.png", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		pngBytes, err := wallpaper.RenderToPNGBytes(wallpaper.RenderOptions{
			BaseLogoPath: q.Get("base"),
			SSID:         q.Get("ssid"),
			Password:     q.Get("pass"),
			CardTitle:    q.Get("title"),
			CardSubtitle: q.Get("sub"),
			Position:     q.Get("pos"),
			ShowPassword: q.Get("show") != "0",
			AccentHex:    q.Get("accent"),
		})
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(pngBytes)
	})

	mux.HandleFunc("/api/save", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "method not allowed"})
			return
		}
		var req struct {
			AutoUpdate bool              `json:"auto_update"`
			Tray       config.TrayConfig `json:"tray"`
			Router     struct {
				Model              string `json:"model"`
				IP                 string `json:"ip"`
				Username           string `json:"username"`
				PasswordPlain      string `json:"password_plain"`
				SSID               string `json:"ssid"`
				InstID             string `json:"inst_id"`
				IsolateClients     bool   `json:"isolate_clients"`
				MaxUsers           int    `json:"max_users"`
				PasswordPrefix     string `json:"password_prefix"`
				PasswordDigitCount int    `json:"password_digit_count"`
			} `json:"router"`
			Wallpaper config.WallpaperConfig `json:"wallpaper"`
			Storage   struct {
				LocalCSVEnabled        bool   `json:"local_csv_enabled"`
				LocalCSVPath           string `json:"local_csv_path"`
				GoogleSheetsURL        string `json:"google_sheets_url"`
				GoogleSheetsTokenPlain string `json:"google_sheets_token_plain"`
			} `json:"storage"`
			Schedule config.ScheduleConfig `json:"schedule"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}

		cfg, err := config.Load()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}

		prevWp := cfg.Wallpaper
		prevSSID := cfg.Router.SSID

		cfg.AutoUpdate = req.AutoUpdate
		cfg.Tray = req.Tray
		if req.Router.Model != "" {
			cfg.Router.Model = req.Router.Model
		} else if cfg.Router.Model == "" {
			cfg.Router.Model = "zte_f6201b"
		}
		cfg.Router.IP = req.Router.IP
		cfg.Router.Username = req.Router.Username
		cfg.Router.SSID = req.Router.SSID
		cfg.Router.InstID = req.Router.InstID
		cfg.Router.IsolateClients = req.Router.IsolateClients
		cfg.Router.MaxUsers = req.Router.MaxUsers
		cfg.Router.PasswordPrefix = req.Router.PasswordPrefix
		cfg.Router.PasswordDigitCount = req.Router.PasswordDigitCount
		if req.Router.PasswordPlain != "" {
			if err := cfg.SetRouterPassword(req.Router.PasswordPlain); err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
		}

		origWp := cfg.Wallpaper.OriginalWallpaper
		if origWp == "" {
			cur := wallpaper.GetCurrentWallpaper()
			if cur != "" && !strings.Contains(strings.ToLower(cur), "wallpaper_wifi_") {
				origWp = cur
			}
		}
		curFile := cfg.Wallpaper.CurrentFile
		cfg.Wallpaper = req.Wallpaper
		cfg.Wallpaper.OriginalWallpaper = origWp
		cfg.Wallpaper.CurrentFile = curFile

		cfg.Storage.LocalCSVEnabled = req.Storage.LocalCSVEnabled
		cfg.Storage.LocalCSVPath = req.Storage.LocalCSVPath
		cfg.Storage.GoogleSheetsURL = req.Storage.GoogleSheetsURL
		if req.Storage.GoogleSheetsTokenPlain != "" {
			if err := cfg.SetGoogleSheetsToken(req.Storage.GoogleSheetsTokenPlain); err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
		}

		cfg.Schedule = req.Schedule

		if err := config.Save(cfg); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if err := scheduler.SyncTask(exePath, cfg.Schedule); err != nil {
			writeJSON(w, 500, map[string]string{"error": "Config salva, mas erro no agendador: " + err.Error()})
			return
		}
		_ = scheduler.SyncTrayStartup(exePath, cfg.Tray.StartWithWindows)

		// Reaplica papel de parede imediatamente OU restaura o original se mudou para "Só Widget QR"
		wpApplied := false
		wpRestored := false
		wpWarn := ""
		wpChanged := wallpaperVisualChanged(prevWp, cfg.Wallpaper) || prevSSID != cfg.Router.SSID
		if !cfg.Wallpaper.Enabled && (prevWp.Enabled || cfg.Wallpaper.CurrentFile != "") {
			ok, err := restoreOriginalWallpaper(cfg)
			if err != nil {
				wpWarn = err.Error()
			} else {
				wpRestored = ok || cfg.Wallpaper.CurrentFile == ""
			}
		} else if cfg.Wallpaper.Enabled && strings.TrimSpace(cfg.Router.SSID) != "" && strings.TrimSpace(cfg.State.LastPassword) != "" && (wpChanged || cfg.Wallpaper.CurrentFile == "") {
			if _, err := applyWallpaperNow(cfg); err != nil {
				wpWarn = err.Error()
			} else {
				wpApplied = true
			}
		}

		msg := "Configuração salva com DPAPI e tarefa do Windows atualizada! "
		switch {
		case wpRestored:
			msg += "Papel de parede original restaurado na Área de Trabalho — agora o QR Code aparece somente no Widget (2 cliques no ícone verde da bandeja)."
		case wpApplied:
			msg += "O papel de parede já foi reaplicado na tela com a senha atual (nenhum cliente foi desconectado). Para girar a senha no roteador agora, clique em 'Trocar Senha Agora'."
		case wpWarn != "":
			msg += "Aviso ao ajustar papel de parede: " + wpWarn
		case strings.TrimSpace(cfg.State.LastPassword) == "":
			msg += "Clique em 'Trocar Senha Agora' para gerar a primeira senha."
		default:
			msg += "As alterações de roteador/horários entram em vigor na próxima troca agendada — ou clique em 'Trocar Senha Agora' para aplicar imediatamente."
		}
		writeJSON(w, 200, map[string]any{
			"message":            msg,
			"wallpaper_applied":  wpApplied,
			"wallpaper_restored": wpRestored,
		})
	})

	mux.HandleFunc("/api/apply-wallpaper", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "method not allowed"})
			return
		}
		cfg, err := config.Load()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		outFile, err := applyWallpaperNow(cfg)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{
			"message":        "Papel de parede atualizado na tela com a senha atual (sem desconectar clientes)!",
			"wallpaper_file": outFile,
		})
	})

	mux.HandleFunc("/api/run-now", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "method not allowed"})
			return
		}
		var req struct {
			CustomPassword string `json:"custom_password"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res, err := rotator.ExecuteWithPassword(true, "Execucao manual pela interface", req.CustomPassword)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/logs", func(w http.ResponseWriter, r *http.Request) {
		p, _ := config.LogPath()
		b, err := os.ReadFile(p)
		if err != nil {
			_, _ = w.Write([]byte("(sem logs ainda)"))
			return
		}
		lines := strings.Split(string(b), "\n")
		if len(lines) > 80 {
			lines = lines[len(lines)-80:]
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(strings.Join(lines, "\n")))
	})

	mux.HandleFunc("/api/check-update", func(w http.ResponseWriter, r *http.Request) {
		info, err := updater.Check(version)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, info)
	})

	mux.HandleFunc("/api/apply-update", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "method not allowed"})
			return
		}
		info, err := updater.Apply(exePath, version)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if !info.HasUpdate {
			writeJSON(w, 200, map[string]any{
				"updated": false,
				"message": fmt.Sprintf("Você já está na versão mais recente (%s).", version),
			})
			return
		}
		rotator.AppendLog("UPDATE OK: Atualizado de %s para %s via interface web.", version, info.LatestVersion)
		writeJSON(w, 200, map[string]any{
			"updated":        true,
			"latest_version": info.LatestVersion,
			"message":        fmt.Sprintf("Atualizado para %s! Reabrindo o painel na nova versão...", info.LatestVersion),
		})
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		go func() {
			time.Sleep(700 * time.Millisecond)
			_ = exec.Command(exePath, "setup").Start()
			os.Exit(0)
		}()
	})

	mux.HandleFunc("/api/profile/export", func(w http.ResponseWriter, r *http.Request) {
		cfg, err := config.Load()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		raw, err := config.ExportProfile(cfg)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="perfil_franquia_wifi.json"`)
		_, _ = w.Write(raw)
	})

	mux.HandleFunc("/api/profile/import", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "method not allowed"})
			return
		}
		var raw json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			writeJSON(w, 400, map[string]string{"error": "JSON inválido: " + err.Error()})
			return
		}
		cfg, err := config.Load()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if err := config.ImportProfile(cfg, raw); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if err := config.Save(cfg); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		_ = scheduler.SyncTask(exePath, cfg.Schedule)
		_ = scheduler.SyncTrayStartup(exePath, cfg.Tray.StartWithWindows)
		writeJSON(w, 200, map[string]string{"message": "Perfil da franquia importado! Suas senhas locais foram preservadas."})
	})

	mux.HandleFunc("/api/uninstall", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "method not allowed"})
			return
		}
		if err := uninstallFn(); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"message": "Tarefa agendada removida, atalhos limpos e papel de parede original restaurado!"})
	})

	return mux
}

// OpenBrowser abre uma URL local no navegador padrão do Windows.
func OpenBrowser(urlStr string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", urlStr).Start()
}

// StartBackground sobe o servidor web local em segundo plano (reutilizável pela bandeja sem duplicar processos).
func StartBackground(version string, exePath string, uninstallFn func() error) (string, func(), error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	srv := &http.Server{Handler: NewHandler(version, exePath, uninstallFn)}
	go func() {
		_ = srv.Serve(ln)
	}()
	urlStr := fmt.Sprintf("http://%s", ln.Addr().String())
	return urlStr, func() { _ = srv.Close() }, nil
}

func Start(version string, exePath string, uninstallFn func() error) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	urlStr := fmt.Sprintf("http://%s", ln.Addr().String())
	OpenBrowser(urlStr)
	return http.Serve(ln, NewHandler(version, exePath, uninstallFn))
}
