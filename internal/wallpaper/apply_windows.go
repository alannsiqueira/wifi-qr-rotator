//go:build windows

package wallpaper

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	ole32                  = windows.NewLazySystemDLL("ole32.dll")
	procGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	procSetProcessDPIAware = user32.NewProc("SetProcessDPIAware")
	procSystemParametersW  = user32.NewProc("SystemParametersInfoW")
	procCoInitializeEx     = ole32.NewProc("CoInitializeEx")
	procCoUninitialize     = ole32.NewProc("CoUninitialize")
	procCoCreateInstance   = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree      = ole32.NewProc("CoTaskMemFree")
)

const (
	smCXScreen           = 0
	smCYScreen           = 1
	spiSetDeskWallpaper  = 20
	spifUpdateINIFile    = 1
	spifSendWinINIChange = 2
	coinitApartment      = 2
	clsctxLocalServer    = 4
)

var (
	clsidDesktopWallpaper = windows.GUID{
		Data1: 0xC2CF3110,
		Data2: 0x460E,
		Data3: 0x4FC1,
		Data4: [8]byte{0xB9, 0xD0, 0x8A, 0x1C, 0x0C, 0x9C, 0xC4, 0xBD},
	}
	iidIDesktopWallpaper = windows.GUID{
		Data1: 0xB92B56A9,
		Data2: 0x8B55,
		Data3: 0x4E14,
		Data4: [8]byte{0x9A, 0x89, 0x01, 0x99, 0xBB, 0xB6, 0xF9, 0x3B},
	}
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type MonitorInfo struct {
	Index  int    `json:"index"`
	ID     string `json:"id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Label  string `json:"label"`
}

func GetScreenResolution() (int, int) {
	_, _, _ = procSetProcessDPIAware.Call()
	w, _, _ := procGetSystemMetrics.Call(uintptr(smCXScreen))
	h, _, _ := procGetSystemMetrics.Call(uintptr(smCYScreen))
	if w < 640 || h < 480 {
		return 1366, 768
	}
	return int(w), int(h)
}

func ListMonitors() []MonitorInfo {
	_, _, _ = procSetProcessDPIAware.Call()
	hr, _, _ := procCoInitializeEx.Call(0, uintptr(coinitApartment))
	if hr == 0 || hr == 1 {
		defer procCoUninitialize.Call()
	}

	var obj uintptr
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidDesktopWallpaper)),
		0,
		uintptr(clsctxLocalServer),
		uintptr(unsafe.Pointer(&iidIDesktopWallpaper)),
		uintptr(unsafe.Pointer(&obj)),
	)
	if hr != 0 || obj == 0 {
		w, h := GetScreenResolution()
		return []MonitorInfo{{Index: 1, ID: "", Width: w, Height: h, Label: fmt.Sprintf("Monitor Principal (%dx%d)", w, h)}}
	}
	vtable := *(*[16]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(obj))))
	defer syscall.SyscallN(vtable[2], obj)

	var count uint32
	// GetMonitorDevicePathCount (index 6)
	hr, _, _ = syscall.SyscallN(vtable[6], obj, uintptr(unsafe.Pointer(&count)))
	if hr != 0 || count == 0 {
		w, h := GetScreenResolution()
		return []MonitorInfo{{Index: 1, ID: "", Width: w, Height: h, Label: fmt.Sprintf("Monitor Principal (%dx%d)", w, h)}}
	}

	var monitors []MonitorInfo
	for i := uint32(0); i < count; i++ {
		var idPtr *uint16
		// GetMonitorDevicePathAt (index 5)
		hr, _, _ = syscall.SyscallN(vtable[5], obj, uintptr(i), uintptr(unsafe.Pointer(&idPtr)))
		if hr != 0 || idPtr == nil {
			continue
		}
		devID := windows.UTF16PtrToString(idPtr)
		procCoTaskMemFree.Call(uintptr(unsafe.Pointer(idPtr)))

		w, h := GetScreenResolution()
		if idUTF16, err := windows.UTF16PtrFromString(devID); err == nil {
			var rect winRect
			// GetMonitorRECT (index 7)
			if rhr, _, _ := syscall.SyscallN(vtable[7], obj, uintptr(unsafe.Pointer(idUTF16)), uintptr(unsafe.Pointer(&rect))); rhr == 0 {
				rw := int(rect.Right - rect.Left)
				rh := int(rect.Bottom - rect.Top)
				if rw >= 640 && rh >= 480 {
					w, h = rw, rh
				}
			}
		}
		idx := len(monitors) + 1
		monitors = append(monitors, MonitorInfo{
			Index:  idx,
			ID:     devID,
			Width:  w,
			Height: h,
			Label:  fmt.Sprintf("Monitor %d (%dx%d)", idx, w, h),
		})
	}
	if len(monitors) == 0 {
		w, h := GetScreenResolution()
		return []MonitorInfo{{Index: 1, ID: "", Width: w, Height: h, Label: fmt.Sprintf("Monitor Principal (%dx%d)", w, h)}}
	}
	return monitors
}

func ResolutionForMonitor(monitorID string) (int, int) {
	if strings.TrimSpace(monitorID) != "" {
		for _, m := range ListMonitors() {
			if m.ID == monitorID {
				return m.Width, m.Height
			}
		}
	}
	return GetScreenResolution()
}

func GetCurrentWallpaper() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Desktop`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	val, _, err := k.GetStringValue("WallPaper")
	if err != nil {
		return ""
	}
	return val
}

func setDesktopStyleFill() {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Desktop`, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	_ = k.SetStringValue("WallpaperStyle", "10")
	_ = k.SetStringValue("TileWallpaper", "0")
}

// setWallpaperViaCOM chama IDesktopWallpaper::SetWallpaper(monitorID, path) via vtable COM.
func setWallpaperViaCOM(monitorID, absPath string) error {
	hr, _, _ := procCoInitializeEx.Call(0, uintptr(coinitApartment))
	if hr == 0 || hr == 1 {
		defer procCoUninitialize.Call()
	}

	var obj uintptr
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidDesktopWallpaper)),
		0,
		uintptr(clsctxLocalServer),
		uintptr(unsafe.Pointer(&iidIDesktopWallpaper)),
		uintptr(unsafe.Pointer(&obj)),
	)
	if hr != 0 || obj == 0 {
		return fmt.Errorf("CoCreateInstance(IDesktopWallpaper) falhou: HRESULT=0x%X", hr)
	}

	vtable := *(*[16]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(obj))))
	defer syscall.SyscallN(vtable[2], obj)

	var monPtr uintptr
	if strings.TrimSpace(monitorID) != "" {
		mUTF16, err := windows.UTF16PtrFromString(monitorID)
		if err != nil {
			return err
		}
		monPtr = uintptr(unsafe.Pointer(mUTF16))
	}

	pathUTF16, err := windows.UTF16PtrFromString(absPath)
	if err != nil {
		return err
	}
	// SetWallpaper (index 3)
	hr, _, _ = syscall.SyscallN(vtable[3], obj, monPtr, uintptr(unsafe.Pointer(pathUTF16)))
	if hr != 0 {
		return fmt.Errorf("IDesktopWallpaper::SetWallpaper falhou: HRESULT=0x%X", hr)
	}
	return nil
}

func ApplyWallpaper(path string) error {
	return ApplyWallpaperToMonitor("", path)
}

func ApplyWallpaperToMonitor(monitorID, path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Stat(abs); err != nil {
		return fmt.Errorf("arquivo de papel de parede nao existe: %w", err)
	}
	setDesktopStyleFill()

	if err := setWallpaperViaCOM(monitorID, abs); err == nil {
		return nil
	}

	pathUTF16, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return err
	}
	r, _, callErr := procSystemParametersW.Call(
		uintptr(spiSetDeskWallpaper),
		0,
		uintptr(unsafe.Pointer(pathUTF16)),
		uintptr(spifUpdateINIFile|spifSendWinINIChange),
	)
	if r == 0 {
		return fmt.Errorf("SystemParametersInfoW falhou: %w", callErr)
	}
	return nil
}

func CleanupOldWallpapers(dir, keepPath string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	keepAbs, _ := filepath.Abs(keepPath)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, "wallpaper_wifi_") && (strings.HasSuffix(name, ".jpg") || strings.HasSuffix(name, ".png")) {
			full := filepath.Join(dir, name)
			fullAbs, _ := filepath.Abs(full)
			if !strings.EqualFold(fullAbs, keepAbs) {
				_ = os.Remove(full)
			}
		}
	}
}
