//go:build windows

package tray

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/alannsiqueira/wifi-qr-rotator/internal/assets"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/config"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/plaque"
	"github.com/alannsiqueira/wifi-qr-rotator/internal/rotator"
	"golang.org/x/sys/windows"
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	shell32                      = windows.NewLazySystemDLL("shell32.dll")
	kernel32                     = windows.NewLazySystemDLL("kernel32.dll")
	procRegisterClassExW         = user32.NewProc("RegisterClassExW")
	procUnregisterClassW         = user32.NewProc("UnregisterClassW")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procPostQuitMessage          = user32.NewProc("PostQuitMessage")
	procRegisterWindowMessageW   = user32.NewProc("RegisterWindowMessageW")
	procLoadIconW                = user32.NewProc("LoadIconW")
	procCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon              = user32.NewProc("DestroyIcon")
	procGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	procCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	procAppendMenuW              = user32.NewProc("AppendMenuW")
	procTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	procDestroyMenu              = user32.NewProc("DestroyMenu")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procSetForegroundWnd         = user32.NewProc("SetForegroundWindow")
	procOpenClipboard            = user32.NewProc("OpenClipboard")
	procEmptyClipboard           = user32.NewProc("EmptyClipboard")
	procSetClipboardData         = user32.NewProc("SetClipboardData")
	procCloseClipboard           = user32.NewProc("CloseClipboard")
	procShellNotifyIconW         = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
	procGlobalAlloc              = kernel32.NewProc("GlobalAlloc")
	procGlobalLock               = kernel32.NewProc("GlobalLock")
	procGlobalUnlock             = kernel32.NewProc("GlobalUnlock")
)

const (
	wmNull         = 0x0000
	wmDestroy      = 0x0002
	wmCommand      = 0x0111
	wmUser         = 0x0400
	wmTrayIcon     = wmUser + 1
	wmLButtonDbl   = 0x0203
	wmRButtonUp    = 0x0205
	wsExToolWindow = 0x00000080
	wsPopup        = 0x80000000
	nimAdd         = 0x00000000
	nimModify      = 0x00000001
	nimDelete      = 0x00000002
	nifMessage     = 0x00000001
	nifIcon        = 0x00000002
	nifTip         = 0x00000004
	nifInfo        = 0x00000010
	niifInfo       = 0x00000001
	mfString       = 0x00000000
	mfSeparator    = 0x00000800
	tpmLeftAlign   = 0x0000
	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	idiApp         = 32512
	smCxIcon       = 11
	smCyIcon       = 12
	smCxSmIcon     = 49
	smCySmIcon     = 50
	lrDefaultColor = 0x00000000
	cfUnicodeText  = 13
	gmemMoveable   = 0x0002

	trayMutexName = "Local\\WifiQrRotatorTrayMutex"
	trayClassName = "WifiQrRotatorTrayClass"

	cmdShowWidget = 1000
	cmdCopyPass   = 1001
	cmdRotate     = 1002
	cmdPlaque     = 1003
	cmdSetup      = 1004
	cmdExit       = 1005
)

// OpenSetupFunc sobe (sob demanda) o servidor do painel web e devolve (url, closeFn, err).
type OpenSetupFunc func() (string, func(), error)

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type point struct {
	X int32
	Y int32
}

type msg struct {
	HWnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       point
	LPrivate uint32
}

type notifyIconDataW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     uintptr
}

var (
	trayMu           sync.Mutex
	trayExePath      string
	trayHwnd         uintptr
	trayIcon         uintptr
	trayIconLg       uintptr
	trayHInst        uintptr
	wmTaskbarCreated uintptr

	setupMu      sync.Mutex
	setupStarter OpenSetupFunc
	setupURL     string
	setupCloseFn func()
)

func copyUTF16Fixed(dst []uint16, src string) {
	if len(dst) == 0 {
		return
	}
	for i := range dst {
		dst[i] = 0
	}
	u, err := windows.UTF16FromString(src)
	if err != nil {
		return
	}
	n := len(u)
	if n > len(dst) {
		n = len(dst)
		u[n-1] = 0
	}
	copy(dst[:n], u[:n])
}

func setClipboardText(text string) bool {
	u, err := windows.UTF16FromString(text)
	if err != nil {
		return false
	}
	bytesLen := uintptr(len(u) * 2)
	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, bytesLen)
	if hMem == 0 {
		return false
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return false
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(u))
	copy(dst, u)
	procGlobalUnlock.Call(hMem)

	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		return false
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	res, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem)
	return res != 0
}

func addTrayIcon(hwnd, hIcon uintptr) bool {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTrayIcon
	nid.HIcon = hIcon
	copyUTF16Fixed(nid.SzTip[:], "Wi-Fi QR Rotator — 2 cliques: QR Code | Direito: menu")
	ret, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	return ret != 0
}

func deleteTrayIcon(hwnd uintptr) bool {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	ret, _, _ := procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	return ret != 0
}

func showBalloon(title, body string) {
	trayMu.Lock()
	hwnd := trayHwnd
	trayMu.Unlock()
	if hwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	// Usa apenas NIF_INFO para não redesenhar/piscar o ícone da bandeja durante notificações.
	nid.UFlags = nifInfo
	nid.DwInfoFlags = niifInfo
	copyUTF16Fixed(nid.SzInfoTitle[:], title)
	copyUTF16Fixed(nid.SzInfo[:], body)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func showContextMenu(hwnd uintptr) {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	passLabel := "Copiar senha atual"
	widgetEnabled := true
	if cfg, err := config.Load(); err == nil {
		if cfg.State.LastPassword != "" {
			passLabel = fmt.Sprintf("Copiar senha atual (%s)", cfg.State.LastPassword)
		}
		widgetEnabled = cfg.Tray.QRWidgetEnabled
	}

	appendItem := func(flags uint32, id uintptr, text string) {
		if text == "" {
			procAppendMenuW.Call(hMenu, uintptr(flags), id, 0)
			return
		}
		p, _ := windows.UTF16PtrFromString(text)
		procAppendMenuW.Call(hMenu, uintptr(flags), id, uintptr(unsafe.Pointer(p)))
	}

	if widgetEnabled {
		appendItem(mfString, cmdShowWidget, "Mostrar QR Code (Widget)")
		appendItem(mfSeparator, 0, "")
	}
	appendItem(mfString, cmdCopyPass, passLabel)
	appendItem(mfString, cmdRotate, "Trocar senha agora")
	appendItem(mfString, cmdPlaque, "Gerar Placa A4 (PDF)")
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, cmdSetup, "Abrir painel de configuração")
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, cmdExit, "Sair")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWnd.Call(hwnd)
	procTrackPopupMenu.Call(hMenu, tpmLeftAlign|tpmBottomAlign|tpmRightButton, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	// Correção Microsoft KB135788: evita travamento/piscada de foco na barra de tarefas ao fechar o menu.
	procPostMessageW.Call(hwnd, wmNull, 0, 0)
}

func openSetupPanel() {
	setupMu.Lock()
	if setupURL != "" {
		u := setupURL
		setupMu.Unlock()
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
		return
	}
	starter := setupStarter
	exe := trayExePath
	setupMu.Unlock()

	if starter != nil {
		u, closeFn, err := starter()
		if err != nil {
			showBalloon("Erro ao abrir painel", err.Error())
			return
		}
		setupMu.Lock()
		if setupURL == "" {
			setupURL = u
			setupCloseFn = closeFn
		} else {
			if closeFn != nil {
				closeFn()
			}
			u = setupURL
		}
		setupMu.Unlock()
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
		return
	}

	if exe != "" {
		_ = exec.Command(exe, "setup").Start()
	}
}

func handleCommand(cmdID uintptr) {
	switch cmdID {
	case cmdShowWidget:
		trayMu.Lock()
		hInst, icLg, icSm := trayHInst, trayIconLg, trayIcon
		trayMu.Unlock()
		showQRWidget(hInst, icLg, icSm)
	case cmdCopyPass:
		cfg, err := config.Load()
		if err != nil || cfg.State.LastPassword == "" {
			showBalloon("Wi-Fi QR Rotator", "Nenhuma senha gerada ainda. Abra o painel para configurar.")
			return
		}
		if setClipboardText(cfg.State.LastPassword) {
			showBalloon("Senha copiada!", fmt.Sprintf("Rede: %s | Senha: %s (Ctrl+V pronto)", cfg.Router.SSID, cfg.State.LastPassword))
		}
	case cmdRotate:
		showBalloon("Wi-Fi QR Rotator", "Rotacionando senha Wi-Fi e atualizando papel de parede...")
		go func() {
			res, err := rotator.Execute(true, "Troca rapida pela bandeja")
			if err != nil {
				showBalloon("Erro na rotação", err.Error())
				return
			}
			_ = setClipboardText(res.NewPassword)
			showBalloon("Wi-Fi atualizado!", fmt.Sprintf("Nova senha: %s (copiada para o Ctrl+V)", res.NewPassword))
		}()
	case cmdPlaque:
		go func() {
			cfg, err := config.Load()
			if err != nil {
				showBalloon("Erro ao gerar PDF", err.Error())
				return
			}
			dataDir, _ := config.DataDir()
			pdfPath := filepath.Join(dataDir, "placa_wifi_clientes.pdf")
			err = plaque.GenerateA4PDFFile(plaque.Options{
				BaseLogoPath: cfg.Wallpaper.BaseLogoPath,
				SSID:         cfg.Router.SSID,
				Password:     cfg.State.LastPassword,
				CardTitle:    cfg.Wallpaper.CardTitle,
				CardSubtitle: cfg.Wallpaper.CardSubtitle,
				ShowPassword: cfg.Wallpaper.ShowPassword,
				AccentHex:    cfg.Wallpaper.AccentHex,
			}, pdfPath)
			if err != nil {
				showBalloon("Erro ao gerar Placa PDF", err.Error())
				return
			}
			_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", pdfPath).Start()
		}()
	case cmdSetup:
		go openSetupPanel()
	case cmdExit:
		trayMu.Lock()
		hwnd := trayHwnd
		trayMu.Unlock()
		if hwnd != 0 {
			procDestroyWindow.Call(hwnd)
		}
	}
}

// wndProc utiliza assinatura estritamente uintptr conforme exigido por syscall.NewCallback.
func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	if wmTaskbarCreated != 0 && message == wmTaskbarCreated {
		trayMu.Lock()
		ic := trayIcon
		trayMu.Unlock()
		addTrayIcon(hwnd, ic)
		return 0
	}

	switch message {
	case wmTrayIcon:
		switch lParam {
		case wmRButtonUp:
			showContextMenu(hwnd)
		case wmLButtonDbl:
			if cfg, err := config.Load(); err != nil || cfg.Tray.QRWidgetEnabled {
				trayMu.Lock()
				hInst, icLg, icSm := trayHInst, trayIconLg, trayIcon
				trayMu.Unlock()
				toggleQRWidget(hInst, icLg, icSm)
			} else {
				handleCommand(cmdSetup)
			}
		}
		return 0
	case wmCommand:
		handleCommand(wParam & 0xFFFF)
		return 0
	case wmDestroy:
		destroyQRWidget()
		deleteTrayIcon(hwnd)
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return ret
}

func loadEmbeddedIcon(desiredW, desiredH int) uintptr {
	if desiredW <= 0 {
		desiredW = 16
	}
	if desiredH <= 0 {
		desiredH = 16
	}
	frame, _, err := assets.SelectICOFrame(assets.AppIconICO, desiredW)
	if err != nil || len(frame) == 0 {
		return 0
	}
	h, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&frame[0])),
		uintptr(len(frame)),
		1,
		0x00030000,
		uintptr(desiredW),
		uintptr(desiredH),
		lrDefaultColor,
	)
	runtime.KeepAlive(frame)
	return h
}

func acquireSingleInstanceMutex(name string) (windows.Handle, bool, error) {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, false, err
	}
	h, err := windows.CreateMutex(nil, false, namePtr)
	if err == windows.ERROR_ALREADY_EXISTS {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		return 0, true, nil
	}
	if err != nil {
		return 0, false, err
	}
	return h, false, nil
}

func createTrayWindow(classNameStr string, hInst, hIconLg, hIconSm uintptr) (uintptr, *uint16, error) {
	className, err := windows.UTF16PtrFromString(classNameStr)
	if err != nil {
		return 0, nil, err
	}
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     hInst,
		HIcon:         hIconLg,
		LpszClassName: className,
		HIconSm:       hIconSm,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	// WS_EX_TOOLWINDOW + WS_POPUP (sem WS_VISIBLE) impede o Windows de exibir/piscar botão na barra de tarefas.
	hwnd, _, callErr := procCreateWindowExW.Call(
		wsExToolWindow,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		wsPopup,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return 0, className, fmt.Errorf("falha ao criar janela da bandeja: %v", callErr)
	}
	return hwnd, className, nil
}

// Run inicia o ícone discreto na bandeja do Windows (instância única, bloqueante até clicar em Sair).
func Run(exePath string, openSetupFn OpenSetupFunc) error {
	mutexHandle, alreadyRunning, err := acquireSingleInstanceMutex(trayMutexName)
	if err != nil {
		return fmt.Errorf("falha ao verificar instância única da bandeja: %w", err)
	}
	if alreadyRunning {
		return nil
	}
	defer func() { _ = windows.CloseHandle(mutexHandle) }()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	enableHighDPI()

	setupMu.Lock()
	setupStarter = openSetupFn
	setupURL = ""
	setupCloseFn = nil
	setupMu.Unlock()
	defer func() {
		setupMu.Lock()
		fn := setupCloseFn
		setupCloseFn = nil
		setupURL = ""
		setupMu.Unlock()
		if fn != nil {
			fn()
		}
	}()

	trayMu.Lock()
	trayExePath = exePath
	trayMu.Unlock()

	tbName, _ := windows.UTF16PtrFromString("TaskbarCreated")
	wmTaskbarCreated, _, _ = procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(tbName)))

	hInst, _, _ := procGetModuleHandleW.Call(0)
	smW, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
	smH, _, _ := procGetSystemMetrics.Call(smCySmIcon)
	lgW, _, _ := procGetSystemMetrics.Call(smCxIcon)
	lgH, _, _ := procGetSystemMetrics.Call(smCyIcon)

	hIconSm := loadEmbeddedIcon(int(smW), int(smH))
	hIconLg := loadEmbeddedIcon(int(lgW), int(lgH))
	if hIconSm != 0 {
		defer procDestroyIcon.Call(hIconSm)
	}
	if hIconLg != 0 {
		defer procDestroyIcon.Call(hIconLg)
	}
	if hIconSm == 0 {
		hIconSm, _, _ = procLoadIconW.Call(0, idiApp)
	}
	if hIconLg == 0 {
		hIconLg = hIconSm
	}

	trayMu.Lock()
	trayHInst = hInst
	trayIcon = hIconSm
	trayIconLg = hIconLg
	trayMu.Unlock()
	defer destroyQRWidget()

	hwnd, className, err := createTrayWindow(trayClassName, hInst, hIconLg, hIconSm)
	if err != nil {
		return err
	}
	defer procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), hInst)

	trayMu.Lock()
	trayHwnd = hwnd
	trayMu.Unlock()
	defer func() {
		trayMu.Lock()
		trayHwnd = 0
		trayMu.Unlock()
	}()

	if !addTrayIcon(hwnd, hIconSm) {
		rotator.AppendLog("AVISO TRAY: Shell_NotifyIconW(NIM_ADD) retornou falso (Explorer indisponível?)")
	}

	var m msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}
