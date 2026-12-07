//go:build windows

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/alannsiqueira/wifi-qr-rotator/internal/config"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/plaque"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/rotator"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/scheduler"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/tray"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/updater"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/wallpaper"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/webui"
)

var Version = "v1.0.0-dev"

func performUninstall() error {
	_ = scheduler.RemoveTask()
	scheduler.RemoveTrayStartup()

	if cfg, err := config.Load(); err == nil {
		restore := cfg.Wallpaper.OriginalWallpaper
		if restore == "" {
			restore = cfg.Wallpaper.BaseLogoPath
		}
		if restore != "" {
			_ = wallpaper.ApplyWallpaper(restore)
		}
	}

	// Remove pasta de atalhos do Menu Iniciar
	appData := os.Getenv("APPDATA")
	if appData != "" {
		startMenuDir := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Wi-Fi QR Rotator")
		_ = os.RemoveAll(startMenuDir)
	}
	rotator.AppendLog("UNINSTALL: Tarefa removida, atalhos limpos e papel de parede original restaurado.")
	return nil
}

func tryBackgroundAutoUpdate(exePath string) {
	cfg, err := config.Load()
	if err != nil || !cfg.AutoUpdate {
		return
	}
	today := time.Now().Format("2006-01-02")
	if cfg.State.LastUpdateCheck == today {
		return
	}
	cfg.State.LastUpdateCheck = today
	_ = config.Save(cfg)

	info, err := updater.Apply(exePath, Version)
	if err != nil {
		rotator.AppendLog("AUTO-UPDATE AVISO: %v", err)
		return
	}
	if info.HasUpdate {
		rotator.AppendLog("AUTO-UPDATE OK: Atualizado silenciosamente de %s para %s (entra em vigor na proxima execucao).", Version, info.LatestVersion)
	}
}

func main() {
	exePath, _ := os.Executable()
	// Limpa binarios .old* e .new* de atualizacoes anteriores (se houver)
	if exePath != "" {
		updater.CleanupOldBinaries(exePath)
	}

	if len(os.Args) < 2 {
		if err := webui.Start(Version, exePath, performUninstall); err != nil {
			rotator.AppendLog("ERRO WebUI: %v", err)
			os.Exit(1)
		}
		return
	}

	switch os.Args[1] {
	case "setup", "ui", "config":
		if err := webui.Start(Version, exePath, performUninstall); err != nil {
			rotator.AppendLog("ERRO WebUI: %v", err)
			os.Exit(1)
		}

	case "tray":
		openSetup := func() (string, func(), error) {
			return webui.StartBackground(Version, exePath, performUninstall)
		}
		if err := tray.Run(exePath, openSetup); err != nil {
			rotator.AppendLog("ERRO TRAY: %v", err)
			os.Exit(1)
		}

	case "plaque":
		cfg, err := config.Load()
		if err != nil {
			rotator.AppendLog("ERRO PLAQUE CONFIG: %v", err)
			os.Exit(1)
		}
		dataDir, _ := config.DataDir()
		outPath := filepath.Join(dataDir, "placa_wifi_clientes.pdf")
		if len(os.Args) >= 3 && os.Args[2] != "" {
			outPath = os.Args[2]
		}
		if err := plaque.GenerateA4PDFFile(plaque.Options{
			BaseLogoPath: cfg.Wallpaper.BaseLogoPath,
			SSID:         cfg.Router.SSID,
			Password:     cfg.State.LastPassword,
			CardTitle:    cfg.Wallpaper.CardTitle,
			CardSubtitle: cfg.Wallpaper.CardSubtitle,
			ShowPassword: cfg.Wallpaper.ShowPassword,
			AccentHex:    cfg.Wallpaper.AccentHex,
		}, outPath); err != nil {
			rotator.AppendLog("ERRO PLAQUE PDF: %v", err)
			os.Exit(1)
		}

	case "run":
		fs := flag.NewFlagSet("run", flag.ExitOnError)
		force := fs.Bool("force", false, "Forcar troca ignorando trava do turno")
		reason := fs.String("reason", "", "Motivo registrado no historico")
		_ = fs.Parse(os.Args[2:])

		if _, err := rotator.Execute(*force, *reason); err != nil {
			rotator.AppendLog("ERRO RUN: %v", err)
			tryBackgroundAutoUpdate(exePath)
			os.Exit(1)
		}
		tryBackgroundAutoUpdate(exePath)

	case "update":
		info, err := updater.Apply(exePath, Version)
		if err != nil {
			rotator.AppendLog("ERRO UPDATE: %v", err)
			fmt.Fprintf(os.Stderr, "Erro ao atualizar: %v\n", err)
			os.Exit(1)
		}
		if info.HasUpdate {
			rotator.AppendLog("UPDATE CLI OK: Atualizado de %s para %s.", Version, info.LatestVersion)
			fmt.Printf("Atualizado com sucesso para %s!\n", info.LatestVersion)
		} else {
			fmt.Printf("Ja esta na versao mais recente (%s).\n", Version)
		}

	case "uninstall":
		if err := performUninstall(); err != nil {
			rotator.AppendLog("ERRO UNINSTALL: %v", err)
			os.Exit(1)
		}

	case "version", "--version", "-v":
		fmt.Printf("wifi-qr-rotator %s\n", Version)

	default:
		fmt.Printf("Uso: wifi-qr-rotator [setup | run [--force] | update | uninstall | version]\n")
		os.Exit(2)
	}
}
