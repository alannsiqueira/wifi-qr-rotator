//go:build windows

package tray

import (
	"fmt"
	"image"
	"image/color"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestWidgetWin32StructSizes(t *testing.T) {
	if got := unsafe.Sizeof(rect{}); got != 16 {
		t.Errorf("sizeof(rect) = %d, esperado 16", got)
	}
	if got := unsafe.Sizeof(paintStruct{}); got != 72 {
		t.Errorf("sizeof(paintStruct) = %d, esperado 72 (Windows x64)", got)
	}
	if got := unsafe.Sizeof(bitmapInfoHeader{}); got != 40 {
		t.Errorf("sizeof(bitmapInfoHeader) = %d, esperado 40", got)
	}
}

func TestRenderWidgetImageAndBGRA(t *testing.T) {
	img, passRect, err := RenderWidgetImage(WidgetRenderOptions{
		Title:        "Wi-Fi Clientes",
		SSID:         "Cia da Saude CLIENTES",
		Password:     "Cia48291",
		AccentHex:    "#A6CE39",
		ShowPassword: true,
	})
	if err != nil {
		t.Fatalf("RenderWidgetImage falhou: %v", err)
	}
	if img.Bounds().Dx() != widgetClientWidth || img.Bounds().Dy() != widgetClientHeight {
		t.Errorf("dimensoes inesperadas: %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	if passRect.Empty() {
		t.Error("passRect nao deveria estar vazio quando ShowPassword=true e Password preenchida")
	}

	// Verifica que existem pixels pretos do QR Code no centro da imagem
	darkPixels := 0
	for y := 90; y < 300; y++ {
		for x := 60; x < 280; x++ {
			c := img.RGBAAt(x, y)
			if c.R < 20 && c.G < 20 && c.B < 20 {
				darkPixels++
			}
		}
	}
	if darkPixels < 2000 {
		t.Errorf("poucos pixels escuros do QR Code detectados: %d", darkPixels)
	}

	// Testa modo CopiedFeedback e ShowPassword=false
	_, passRectHidden, err := RenderWidgetImage(WidgetRenderOptions{
		SSID:         "ciablumenau",
		Password:     "Cia99123",
		ShowPassword: false,
	})
	if err != nil {
		t.Fatalf("RenderWidgetImage(ShowPassword=false) falhou: %v", err)
	}
	if !passRectHidden.Empty() {
		t.Error("passRect deveria estar vazio quando ShowPassword=false")
	}

	// Valida conversao RGBA -> BGRA (troca exata dos canais R e B)
	tiny := image.NewRGBA(image.Rect(0, 0, 1, 1))
	tiny.SetRGBA(0, 0, color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF})
	bgra := rgbaToBGRA(tiny)
	if len(bgra) != 4 || bgra[0] != 0x33 || bgra[1] != 0x22 || bgra[2] != 0x11 || bgra[3] != 0xFF {
		t.Errorf("rgbaToBGRA incorreto: % X", bgra)
	}
}

func TestQRWidgetWindowMinimizeToTrayOnClose(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	procGetWindowLongPtrW := user32.NewProc("GetWindowLongPtrW")
	const gwlExStyle = ^uintptr(19) // -20 (GWL_EXSTYLE)

	hInst, _, _ := procGetModuleHandleW.Call(0)
	hIconSm := loadEmbeddedIcon(16, 16)
	hIconLg := loadEmbeddedIcon(32, 32)
	defer procDestroyIcon.Call(hIconSm)
	defer procDestroyIcon.Call(hIconLg)

	classStr := fmt.Sprintf("WifiQrRotatorWidgetTest_%d", time.Now().UnixNano())
	hwnd, classPtr, winW, winH, err := createQRWidgetWindow(classStr, hInst, hIconLg, hIconSm)
	if err != nil {
		t.Fatalf("createQRWidgetWindow falhou: %v", err)
	}
	defer func() {
		procDestroyWindow.Call(hwnd)
		procUnregisterClassW.Call(uintptr(unsafe.Pointer(classPtr)), hInst)
	}()

	if winW < widgetClientWidth || winH < widgetClientHeight {
		t.Errorf("tamanho da janela menor que area cliente: %dx%d", winW, winH)
	}

	exStyle, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	if exStyle&wsExToolWindow == 0 || exStyle&wsExTopmost == 0 {
		t.Errorf("widget deve ter WS_EX_TOOLWINDOW e WS_EX_TOPMOST (exStyle=0x%x)", exStyle)
	}

	// Garante que WM_CLOSE apenas oculta (minimiza para a bandeja) sem destruir a janela!
	widgetMu.Lock()
	oldHwnd := widgetHwnd
	oldNoAuto := widgetAutoHideOff
	widgetHwnd = hwnd
	widgetAutoHideOff = true
	widgetMu.Unlock()
	defer func() {
		widgetMu.Lock()
		widgetHwnd = oldHwnd
		widgetAutoHideOff = oldNoAuto
		widgetMu.Unlock()
	}()

	procShowWindow.Call(hwnd, swShow)
	widgetWndProc(hwnd, wmClose, 0, 0)

	stillExists, _, _ := procIsWindow.Call(hwnd)
	if stillExists == 0 {
		t.Fatal("WM_CLOSE destruiu a janela do widget em vez de minimizar para a bandeja")
	}
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	if visible != 0 {
		t.Error("janela do widget deveria ficar oculta apos WM_CLOSE")
	}
}
