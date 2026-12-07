//go:build windows

package tray

import (
	"fmt"
	"image"
	"math"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/alannsiqueira/wifi-qr-rotator/internal/config"
	"golang.org/x/sys/windows"
)

var (
	gdi32                           = windows.NewLazySystemDLL("gdi32.dll")
	dwmapi                          = windows.NewLazySystemDLL("dwmapi.dll")
	procStretchDIBits               = gdi32.NewProc("StretchDIBits")
	procDwmSetWindowAttribute       = dwmapi.NewProc("DwmSetWindowAttribute")
	procSetProcessDpiAwarenessCtx   = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware          = user32.NewProc("SetProcessDPIAware")
	procGetDpiForWindow             = user32.NewProc("GetDpiForWindow")
	procGetDpiForSystem             = user32.NewProc("GetDpiForSystem")
	procAdjustWindowRectExForDpi    = user32.NewProc("AdjustWindowRectExForDpi")
	procBeginPaint                  = user32.NewProc("BeginPaint")
	procEndPaint                    = user32.NewProc("EndPaint")
	procInvalidateRect              = user32.NewProc("InvalidateRect")
	procShowWindow                  = user32.NewProc("ShowWindow")
	procIsWindowVisible             = user32.NewProc("IsWindowVisible")
	procIsWindow                    = user32.NewProc("IsWindow")
	procSetWindowPos                = user32.NewProc("SetWindowPos")
	procAdjustWindowRectEx          = user32.NewProc("AdjustWindowRectEx")
	procSystemParametersInfoW       = user32.NewProc("SystemParametersInfoW")
	procLoadCursorW                 = user32.NewProc("LoadCursorW")
	procSetCursor                   = user32.NewProc("SetCursor")
	procSetTimer                    = user32.NewProc("SetTimer")
	procKillTimer                   = user32.NewProc("KillTimer")
	procScreenToClient              = user32.NewProc("ScreenToClient")
	procTrackMouseEvent             = user32.NewProc("TrackMouseEvent")
)

const (
	wmActivate   = 0x0006
	wmPaint      = 0x000F
	wmClose      = 0x0010
	wmEraseBkgnd = 0x0014
	wmSetCursor  = 0x0020
	wmKeyDown    = 0x0100
	wmTimer      = 0x0113
	wmMouseMove  = 0x0200
	wmLButtonUp  = 0x0202
	wmMouseLeave = 0x02A3

	waInactive = 0
	vkEscape   = 0x1B

	wsOverlapped = 0x00000000
	wsCaption    = 0x00C00000
	wsSysMenu    = 0x00080000
	wsExTopmost  = 0x00000008

	swHide = 0
	swShow = 5

	swpNoSize   = 0x0001
	swpNoMove   = 0x0002
	swpShowWnd  = 0x0040
	hwndTopmost = ^uintptr(0) // -1 (HWND_TOPMOST)

	dpiAwarenessPerMonitorV2 = ^uintptr(3) // -4 (DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2)

	dwmwaUseImmersiveDarkMode = 20
	dwmwaWindowCornerPref     = 33
	dwmwaCaptionColor         = 35
	dwmwaTextColor            = 36
	dwmwcpRound               = 2

	spiGetWorkArea = 0x0030
	htClient       = 1
	idcArrow       = 32512
	idcHand        = 32649
	tmeLeave       = 0x00000002

	dibRGBColors = 0
	srcCopy      = 0x00CC0020

	widgetClassName   = "WifiQrRotatorWidgetClass"
	timerCopyFeedback = 2001
)

type rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type paintStruct struct {
	HDC         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type trackMouseEventStruct struct {
	CbSize      uint32
	DwFlags     uint32
	HWndTrack   uintptr
	DwHoverTime uint32
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

var (
	dpiInitOnce       sync.Once
	widgetMu          sync.Mutex
	widgetHwnd        uintptr
	widgetClassPtr    *uint16
	widgetHInst       uintptr
	widgetBGRA        []byte
	widgetW           int
	widgetH           int
	widgetScale       float64 = 1.0
	widgetPassRect    image.Rectangle
	widgetLastPass    string
	widgetCopied      bool
	widgetHovered     bool
	widgetTracking    bool
	widgetShownAt     time.Time
	widgetAutoHideOff bool // usado apenas em testes automatizados headless
)

// enableHighDPI ativa Per-Monitor DPI Awareness V2 para evitar qualquer borrão de escala no Windows 10/11.
func enableHighDPI() {
	dpiInitOnce.Do(func() {
		if procSetProcessDpiAwarenessCtx.Find() == nil {
			ret, _, _ := procSetProcessDpiAwarenessCtx.Call(dpiAwarenessPerMonitorV2)
			if ret != 0 {
				return
			}
		}
		if procSetProcessDPIAware.Find() == nil {
			procSetProcessDPIAware.Call()
		}
	})
}

func getWindowDPIScale(hwnd uintptr) (uint32, float64) {
	var dpi uint32 = 96
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		if r, _, _ := procGetDpiForWindow.Call(hwnd); r >= 96 && r <= 384 {
			dpi = uint32(r)
		}
	} else if procGetDpiForSystem.Find() == nil {
		if r, _, _ := procGetDpiForSystem.Call(); r >= 96 && r <= 384 {
			dpi = uint32(r)
		}
	}
	return dpi, float64(dpi) / 96.0
}

func applyModernDWMStyle(hwnd uintptr) {
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	// Tema escuro na barra + cantos arredondados (Win11) + barra de titulo verde esmeralda combinando com o card
	dark := uint32(1)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))

	round := uint32(dwmwcpRound)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaWindowCornerPref, uintptr(unsafe.Pointer(&round)), unsafe.Sizeof(round))

	// COLORREF = 0x00BBGGRR -> RGB(6, 108, 52) = 0x00346C06
	captionCol := uint32(0x00346C06)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaCaptionColor, uintptr(unsafe.Pointer(&captionCol)), unsafe.Sizeof(captionCol))

	whiteText := uint32(0x00FFFFFF)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaTextColor, uintptr(unsafe.Pointer(&whiteText)), unsafe.Sizeof(whiteText))
}

func refreshWidgetBitmap(copied, hovered bool) {
	cfg, err := config.Load()
	if err != nil {
		cfg = config.DefaultConfig()
	}
	widgetMu.Lock()
	scale := widgetScale
	widgetMu.Unlock()
	if scale <= 0 {
		scale = 1.0
	}

	img, pRect, err := RenderWidgetImage(WidgetRenderOptions{
		Title:          cfg.Wallpaper.CardTitle,
		SSID:           cfg.Router.SSID,
		Password:       cfg.State.LastPassword,
		AccentHex:      cfg.Wallpaper.AccentHex,
		ShowPassword:   cfg.Wallpaper.ShowPassword,
		PassHovered:    hovered,
		CopiedFeedback: copied,
		Scale:          scale,
	})
	if err != nil {
		return
	}
	bgra := rgbaToBGRA(img)
	widgetMu.Lock()
	widgetBGRA = bgra
	widgetW = img.Bounds().Dx()
	widgetH = img.Bounds().Dy()
	widgetPassRect = pRect
	widgetLastPass = cfg.State.LastPassword
	widgetCopied = copied
	widgetHovered = hovered
	widgetMu.Unlock()
}

func positionWidgetBottomRight(hwnd uintptr, winW, winH int32) {
	var wa rect
	ret, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	var x, y int32 = 80, 80
	if ret != 0 && wa.Right > wa.Left && wa.Bottom > wa.Top {
		margin := int32(math.Round(16.0 * widgetScale))
		x = wa.Right - winW - margin
		y = wa.Bottom - winH - margin
		if x < wa.Left {
			x = wa.Left + margin
		}
		if y < wa.Top {
			y = wa.Top + margin
		}
	}
	procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(x), uintptr(y), 0, 0, swpNoSize)
}

func hideQRWidget() {
	widgetMu.Lock()
	hwnd := widgetHwnd
	widgetHovered = false
	widgetTracking = false
	widgetMu.Unlock()
	if hwnd != 0 {
		procKillTimer.Call(hwnd, timerCopyFeedback)
		procShowWindow.Call(hwnd, swHide)
	}
}

func widgetWndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch message {
	case wmEraseBkgnd:
		return 1

	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			widgetMu.Lock()
			buf := widgetBGRA
			w := widgetW
			h := widgetH
			widgetMu.Unlock()
			if len(buf) > 0 && w > 0 && h > 0 {
				var bmi bitmapInfoHeader
				bmi.BiSize = uint32(unsafe.Sizeof(bmi))
				bmi.BiWidth = int32(w)
				bmi.BiHeight = -int32(h) // top-down DIB
				bmi.BiPlanes = 1
				bmi.BiBitCount = 32
				bmi.BiCompression = 0
				procStretchDIBits.Call(
					hdc,
					0, 0, uintptr(w), uintptr(h),
					0, 0, uintptr(w), uintptr(h),
					uintptr(unsafe.Pointer(&buf[0])),
					uintptr(unsafe.Pointer(&bmi)),
					dibRGBColors,
					srcCopy,
				)
			}
			procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0

	case wmMouseMove:
		x := int(int16(lParam & 0xFFFF))
		y := int(int16((lParam >> 16) & 0xFFFF))
		widgetMu.Lock()
		inPass := !widgetPassRect.Empty() && image.Pt(x, y).In(widgetPassRect)
		prevHover := widgetHovered
		copied := widgetCopied
		tracking := widgetTracking
		if !tracking {
			widgetTracking = true
		}
		widgetMu.Unlock()
		if !tracking {
			tme := trackMouseEventStruct{
				CbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
				DwFlags:   tmeLeave,
				HWndTrack: hwnd,
			}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		}
		if inPass != prevHover && !copied {
			refreshWidgetBitmap(false, inPass)
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmMouseLeave:
		widgetMu.Lock()
		prevHover := widgetHovered
		copied := widgetCopied
		widgetTracking = false
		widgetMu.Unlock()
		if prevHover && !copied {
			refreshWidgetBitmap(false, false)
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmSetCursor:
		if (lParam & 0xFFFF) == htClient {
			var pt point
			procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
			widgetMu.Lock()
			inPass := !widgetPassRect.Empty() && image.Pt(int(pt.X), int(pt.Y)).In(widgetPassRect)
			widgetMu.Unlock()
			cursorID := uintptr(idcArrow)
			if inPass {
				cursorID = idcHand
			}
			hCur, _, _ := procLoadCursorW.Call(0, cursorID)
			if hCur != 0 {
				procSetCursor.Call(hCur)
				return 1
			}
		}

	case wmLButtonUp:
		x := int(int16(lParam & 0xFFFF))
		y := int(int16((lParam >> 16) & 0xFFFF))
		widgetMu.Lock()
		inPass := !widgetPassRect.Empty() && image.Pt(x, y).In(widgetPassRect)
		pw := widgetLastPass
		widgetMu.Unlock()
		if inPass && pw != "" {
			if setClipboardText(pw) {
				refreshWidgetBitmap(true, false)
				procInvalidateRect.Call(hwnd, 0, 0)
				procSetTimer.Call(hwnd, timerCopyFeedback, 1600, 0)
			}
		}
		return 0

	case wmTimer:
		if wParam == timerCopyFeedback {
			procKillTimer.Call(hwnd, timerCopyFeedback)
			refreshWidgetBitmap(false, false)
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmKeyDown:
		if wParam == vkEscape {
			hideQRWidget()
			return 0
		}

	case wmActivate:
		// Ao clicar fora (voltar para a tela de vendas do PDV), minimiza automaticamente para a bandeja!
		if (wParam & 0xFFFF) == waInactive {
			widgetMu.Lock()
			elapsed := time.Since(widgetShownAt)
			noAuto := widgetAutoHideOff
			widgetMu.Unlock()
			if !noAuto && elapsed > 300*time.Millisecond {
				hideQRWidget()
			}
		}
		return 0

	case wmClose:
		// Fechar no 'X' apenas minimiza/oculta para a bandeja (nao encerra o app!)
		hideQRWidget()
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return ret
}

func computeWindowRectForDPI(clientW, clientH int32, style, exStyle uintptr, dpi uint32) (int32, int32) {
	rc := rect{Left: 0, Top: 0, Right: clientW, Bottom: clientH}
	if procAdjustWindowRectExForDpi.Find() == nil {
		ret, _, _ := procAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&rc)), style, 0, exStyle, uintptr(dpi))
		if ret != 0 {
			return rc.Right - rc.Left, rc.Bottom - rc.Top
		}
	}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), style, 0, exStyle)
	return rc.Right - rc.Left, rc.Bottom - rc.Top
}

func createQRWidgetWindow(classStr string, hInst, hIconLg, hIconSm uintptr) (uintptr, *uint16, int32, int32, error) {
	enableHighDPI()

	classPtr, err := windows.UTF16PtrFromString(classStr)
	if err != nil {
		return 0, nil, 0, 0, err
	}
	titlePtr, _ := windows.UTF16PtrFromString("Wi-Fi QR Code")
	hArrow, _, _ := procLoadCursorW.Call(0, idcArrow)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(widgetWndProc),
		HInstance:     hInst,
		HIcon:         hIconLg,
		HCursor:       hArrow,
		LpszClassName: classPtr,
		HIconSm:       hIconSm,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	style := uintptr(wsOverlapped | wsCaption | wsSysMenu)
	exStyle := uintptr(wsExTopmost | wsExToolWindow)

	sysDpi, sysScale := getWindowDPIScale(0)
	clientW := int32(math.Round(float64(widgetLogicalWidth) * sysScale))
	clientH := int32(math.Round(float64(widgetLogicalHeight) * sysScale))
	winW, winH := computeWindowRectForDPI(clientW, clientH, style, exStyle, sysDpi)

	hwnd, _, callErr := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(classPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		style,
		0, 0, uintptr(winW), uintptr(winH),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return 0, classPtr, 0, 0, fmt.Errorf("falha ao criar janela do Widget QR: %v", callErr)
	}

	// Reajusta ao DPI exato do monitor onde a janela abriu
	winDpi, winScale := getWindowDPIScale(hwnd)
	widgetMu.Lock()
	widgetScale = winScale
	widgetMu.Unlock()
	if winDpi != sysDpi {
		clientW = int32(math.Round(float64(widgetLogicalWidth) * winScale))
		clientH = int32(math.Round(float64(widgetLogicalHeight) * winScale))
		winW, winH = computeWindowRectForDPI(clientW, clientH, style, exStyle, winDpi)
		procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, uintptr(winW), uintptr(winH), swpNoMove)
	}

	applyModernDWMStyle(hwnd)
	return hwnd, classPtr, winW, winH, nil
}

func ensureQRWidget(hInst, hIconLg, hIconSm uintptr) uintptr {
	widgetMu.Lock()
	hwnd := widgetHwnd
	widgetMu.Unlock()
	if hwnd != 0 {
		return hwnd
	}

	hwnd, classPtr, winW, winH, err := createQRWidgetWindow(widgetClassName, hInst, hIconLg, hIconSm)
	if err != nil {
		return 0
	}
	positionWidgetBottomRight(hwnd, winW, winH)

	widgetMu.Lock()
	widgetHwnd = hwnd
	widgetClassPtr = classPtr
	widgetHInst = hInst
	widgetMu.Unlock()
	return hwnd
}

func toggleQRWidget(hInst, hIconLg, hIconSm uintptr) {
	hwnd := ensureQRWidget(hInst, hIconLg, hIconSm)
	if hwnd == 0 {
		return
	}
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis != 0 {
		hideQRWidget()
		return
	}
	showQRWidget(hInst, hIconLg, hIconSm)
}

func showQRWidget(hInst, hIconLg, hIconSm uintptr) {
	hwnd := ensureQRWidget(hInst, hIconLg, hIconSm)
	if hwnd == 0 {
		return
	}
	_, winScale := getWindowDPIScale(hwnd)
	widgetMu.Lock()
	widgetScale = winScale
	widgetShownAt = time.Now()
	widgetMu.Unlock()

	refreshWidgetBitmap(false, false)
	procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWnd)
	procShowWindow.Call(hwnd, swShow)
	procSetForegroundWnd.Call(hwnd)
	procInvalidateRect.Call(hwnd, 0, 0)
}

func destroyQRWidget() {
	widgetMu.Lock()
	hwnd := widgetHwnd
	classPtr := widgetClassPtr
	hInst := widgetHInst
	widgetHwnd = 0
	widgetClassPtr = nil
	widgetMu.Unlock()
	if hwnd != 0 {
		procKillTimer.Call(hwnd, timerCopyFeedback)
		procDestroyWindow.Call(hwnd)
	}
	if classPtr != nil {
		procUnregisterClassW.Call(uintptr(unsafe.Pointer(classPtr)), hInst)
	}
}
