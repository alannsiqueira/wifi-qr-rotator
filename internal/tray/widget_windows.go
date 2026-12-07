//go:build windows

package tray

import (
	"fmt"
	"image"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/alannsiqueira/wifi-qr-rotator/internal/config"
	"golang.org/x/sys/windows"
)

var (
	gdi32                        = windows.NewLazySystemDLL("gdi32.dll")
	procStretchDIBits            = gdi32.NewProc("StretchDIBits")
	procBeginPaint               = user32.NewProc("BeginPaint")
	procEndPaint                 = user32.NewProc("EndPaint")
	procInvalidateRect           = user32.NewProc("InvalidateRect")
	procShowWindow               = user32.NewProc("ShowWindow")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procIsWindow                 = user32.NewProc("IsWindow")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procAdjustWindowRectEx       = user32.NewProc("AdjustWindowRectEx")
	procSystemParametersInfoW    = user32.NewProc("SystemParametersInfoW")
	procLoadCursorW              = user32.NewProc("LoadCursorW")
	procSetCursor                = user32.NewProc("SetCursor")
	procSetTimer                 = user32.NewProc("SetTimer")
	procKillTimer                = user32.NewProc("KillTimer")
	procScreenToClient           = user32.NewProc("ScreenToClient")
)

const (
	wmActivate   = 0x0006
	wmPaint      = 0x000F
	wmClose      = 0x0010
	wmEraseBkgnd = 0x0014
	wmSetCursor  = 0x0020
	wmKeyDown    = 0x0100
	wmTimer      = 0x0113
	wmLButtonUp  = 0x0202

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

	spiGetWorkArea = 0x0030
	htClient       = 1
	idcArrow       = 32512
	idcHand        = 32649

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
	widgetMu          sync.Mutex
	widgetHwnd        uintptr
	widgetClassPtr    *uint16
	widgetHInst       uintptr
	widgetBGRA        []byte
	widgetW           int
	widgetH           int
	widgetPassRect    image.Rectangle
	widgetLastPass    string
	widgetCopied      bool
	widgetShownAt     time.Time
	widgetPositioned  bool
	widgetAutoHideOff bool // usado apenas em testes automatizados headless
)

func refreshWidgetBitmap(copied bool) {
	cfg, err := config.Load()
	if err != nil {
		cfg = config.DefaultConfig()
	}
	img, pRect, err := RenderWidgetImage(WidgetRenderOptions{
		Title:          cfg.Wallpaper.CardTitle,
		SSID:           cfg.Router.SSID,
		Password:       cfg.State.LastPassword,
		AccentHex:      cfg.Wallpaper.AccentHex,
		ShowPassword:   cfg.Wallpaper.ShowPassword,
		CopiedFeedback: copied,
		Width:          widgetClientWidth,
		Height:         widgetClientHeight,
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
	widgetMu.Unlock()
}

func positionWidgetBottomRight(hwnd uintptr, winW, winH int32) {
	var wa rect
	ret, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	var x, y int32 = 80, 80
	if ret != 0 && wa.Right > wa.Left && wa.Bottom > wa.Top {
		x = wa.Right - winW - 16
		y = wa.Bottom - winH - 16
		if x < wa.Left {
			x = wa.Left + 16
		}
		if y < wa.Top {
			y = wa.Top + 16
		}
	}
	procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(x), uintptr(y), 0, 0, swpNoSize)
}

func hideQRWidget() {
	widgetMu.Lock()
	hwnd := widgetHwnd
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
				refreshWidgetBitmap(true)
				procInvalidateRect.Call(hwnd, 0, 0)
				procSetTimer.Call(hwnd, timerCopyFeedback, 1600, 0)
			}
		}
		return 0

	case wmTimer:
		if wParam == timerCopyFeedback {
			procKillTimer.Call(hwnd, timerCopyFeedback)
			refreshWidgetBitmap(false)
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

func createQRWidgetWindow(classStr string, hInst, hIconLg, hIconSm uintptr) (uintptr, *uint16, int32, int32, error) {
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

	rc := rect{Left: 0, Top: 0, Right: widgetClientWidth, Bottom: widgetClientHeight}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), style, 0, exStyle)
	winW := rc.Right - rc.Left
	winH := rc.Bottom - rc.Top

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
	widgetPositioned = true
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
	refreshWidgetBitmap(false)
	widgetMu.Lock()
	widgetShownAt = time.Now()
	widgetMu.Unlock()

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
	widgetPositioned = false
	widgetMu.Unlock()
	if hwnd != 0 {
		procKillTimer.Call(hwnd, timerCopyFeedback)
		procDestroyWindow.Call(hwnd)
	}
	if classPtr != nil {
		procUnregisterClassW.Call(uintptr(unsafe.Pointer(classPtr)), hInst)
	}
}
