//go:build windows

package scheduler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	trayShortcutName       = "Wi-Fi QR Rotator.lnk"
	legacyTrayShortcutName = "Wi-Fi QR Rotator Bandeja.lnk"
)

func trayStartupShortcutPath() string {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return ""
	}
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", trayShortcutName)
}

func legacyTrayStartupShortcutPath() string {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return ""
	}
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", legacyTrayShortcutName)
}

func SyncTrayStartup(exePath string, enabled bool) error {
	if old := legacyTrayStartupShortcutPath(); old != "" {
		_ = os.Remove(old)
	}
	lnkPath := trayStartupShortcutPath()
	if lnkPath == "" {
		return nil
	}
	if !enabled {
		_ = os.Remove(lnkPath)
		return nil
	}
	escExe := strings.ReplaceAll(exePath, "'", "''")
	escLnk := strings.ReplaceAll(lnkPath, "'", "''")
	escDir := strings.ReplaceAll(filepath.Dir(exePath), "'", "''")
	ps := fmt.Sprintf(`
$wsh = New-Object -ComObject WScript.Shell
$sc = $wsh.CreateShortcut('%s')
$sc.TargetPath = '%s'
$sc.Arguments = 'tray'
$sc.WorkingDirectory = '%s'
$sc.Description = 'Wi-Fi QR Rotator'
$sc.Save()
`, escLnk, escExe, escDir)
	_, err := runHiddenPowerShell(ps)
	return err
}

func RemoveTrayStartup() {
	if p := trayStartupShortcutPath(); p != "" {
		_ = os.Remove(p)
	}
	if old := legacyTrayStartupShortcutPath(); old != "" {
		_ = os.Remove(old)
	}
}
