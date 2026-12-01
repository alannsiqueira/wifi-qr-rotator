//go:build windows

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/alannsiqueira/wifi-qr-rotator/internal/config"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/rotator"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/scheduler"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/wallpaper"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/webui"
)

var Version = "v1.0.0-dev"

func performUninstall() error {
	_ = scheduler.RemoveTask()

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

func main() {
	exePath, _ := os.Executable()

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

	case "run":
		fs := flag.NewFlagSet("run", flag.ExitOnError)
		force := fs.Bool("force", false, "Forcar troca ignorando trava do turno")
		reason := fs.String("reason", "", "Motivo registrado no historico")
		_ = fs.Parse(os.Args[2:])

		if _, err := rotator.Execute(*force, *reason); err != nil {
			rotator.AppendLog("ERRO RUN: %v", err)
			os.Exit(1)
		}

	case "uninstall":
		if err := performUninstall(); err != nil {
			rotator.AppendLog("ERRO UNINSTALL: %v", err)
			os.Exit(1)
		}

	case "version", "--version", "-v":
		fmt.Printf("wifi-qr-rotator %s\n", Version)

	default:
		fmt.Printf("Uso: wifi-qr-rotator [setup | run [--force] | uninstall | version]\n")
		os.Exit(2)
	}
}
