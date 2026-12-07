//go:build windows

package scheduler

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/alannsiqueira/wifi-qr-rotator/internal/config"
)

func runHiddenPowerShell(script string) (string, error) {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func buildTriggerTimes(sched config.ScheduleConfig) []string {
	seen := map[string]bool{}
	var result []string
	add := func(t string) {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			return
		}
		seen[t] = true
		result = append(result, t)
	}

	switch sched.Mode {
	case "daily":
		t := "08:45"
		if len(sched.Times) > 0 && sched.Times[0] != "" {
			t = sched.Times[0]
		}
		add(t)
		if sched.AutoRetry {
			if parsed, err := time.Parse("15:04", t); err == nil {
				add(parsed.Add(90 * time.Minute).Format("15:04"))
			}
		}
	case "weekly":
		t := "09:00"
		if len(sched.Times) > 0 && sched.Times[0] != "" {
			t = sched.Times[0]
		}
		add(t)
		if sched.AutoRetry {
			if parsed, err := time.Parse("15:04", t); err == nil {
				add(parsed.Add(2 * time.Hour).Format("15:04"))
			}
		}
	default: // "6h" ou "custom"
		times := sched.Times
		if len(times) == 0 {
			times = []string{"09:00", "15:00"}
		}
		for _, t := range times {
			add(t)
			if sched.AutoRetry {
				if parsed, err := time.Parse("15:04", t); err == nil {
					retry := parsed.Add(90 * time.Minute)
					if retry.Hour() < 22 {
						add(retry.Format("15:04"))
					}
				}
			}
		}
	}
	return result
}

func SyncTask(exePath string, sched config.ScheduleConfig) error {
	if !sched.Enabled {
		return RemoveTask()
	}

	days := sched.Days
	if len(days) == 0 {
		days = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	}
	var quotedDays []string
	for _, d := range days {
		quotedDays = append(quotedDays, fmt.Sprintf("'%s'", strings.ReplaceAll(d, "'", "")))
	}
	daysExpr := "@(" + strings.Join(quotedDays, ",") + ")"

	times := buildTriggerTimes(sched)
	var trigLines []string
	var trigVars []string
	for i, t := range times {
		v := fmt.Sprintf("$t%d", i+1)
		trigVars = append(trigVars, v)
		trigLines = append(trigLines, fmt.Sprintf(`%s = New-ScheduledTaskTrigger -Weekly -DaysOfWeek %s -At '%s'`, v, daysExpr, t))
	}

	escapedExe := strings.ReplaceAll(exePath, "'", "''")
	ps := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$action = New-ScheduledTaskAction -Execute '%s' -Argument 'run'
%s
$settings = New-ScheduledTaskSettingsSet -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -Hidden -ExecutionTimeLimit (New-TimeSpan -Minutes 5) -MultipleInstances IgnoreNew
Register-ScheduledTask -TaskName '%s' -Action $action -Trigger @(%s) -Settings $settings -Description 'Rotacao automatica de senha Wi-Fi + papel de parede QR Code (WifiQrRotator)' -Force | Out-Null
`, escapedExe, strings.Join(trigLines, "\n"), config.TaskName, strings.Join(trigVars, ","))

	out, err := runHiddenPowerShell(ps)
	if err != nil {
		return fmt.Errorf("falha ao registrar tarefa agendada: %v (%s)", err, out)
	}
	return nil
}

func RemoveTask() error {
	ps := fmt.Sprintf(`if (Get-ScheduledTask -TaskName '%s' -ErrorAction SilentlyContinue) { Unregister-ScheduledTask -TaskName '%s' -Confirm:$false -ErrorAction SilentlyContinue }; exit 0`, config.TaskName, config.TaskName)
	_, err := runHiddenPowerShell(ps)
	return err
}

func GetTaskSummary() string {
	ps := fmt.Sprintf(`
$t = Get-ScheduledTask -TaskName '%s' -ErrorAction SilentlyContinue
if (-not $t) { Write-Output 'Nao agendada'; exit 0 }
$info = Get-ScheduledTaskInfo -TaskName '%s' -ErrorAction SilentlyContinue
Write-Output ("$($t.State) | Proxima: $($info.NextRunTime)")
`, config.TaskName, config.TaskName)
	out, err := runHiddenPowerShell(ps)
	if err != nil || out == "" {
		return "Desconhecido"
	}
	return out
}
