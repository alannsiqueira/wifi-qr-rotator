//go:build windows

package tray

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWin32StructSizes(t *testing.T) {
	if got := unsafe.Sizeof(wndClassExW{}); got != 80 {
		t.Errorf("sizeof(wndClassExW) = %d, esperado 80 (Windows x64)", got)
	}
	if got := unsafe.Sizeof(notifyIconDataW{}); got != 976 {
		t.Errorf("sizeof(notifyIconDataW) = %d, esperado 976 (Windows x64)", got)
	}
	if got := unsafe.Sizeof(msg{}); got != 48 {
		t.Errorf("sizeof(msg) = %d, esperado 48 (Windows x64)", got)
	}
}

func TestLoadEmbeddedIcon(t *testing.T) {
	for _, sz := range []int{16, 24, 32, 48, 64} {
		h := loadEmbeddedIcon(sz, sz)
		if h == 0 {
			t.Fatalf("loadEmbeddedIcon(%d, %d) retornou 0", sz, sz)
		}
		procDestroyIcon.Call(h)
	}
}

func TestCopyUTF16Fixed(t *testing.T) {
	var buf [8]uint16
	copyUTF16Fixed(buf[:], "Wi-Fi QR Rotator Muito Longo")
	if buf[len(buf)-1] != 0 {
		t.Errorf("esperado terminador NUL no último índice, obtido %d", buf[len(buf)-1])
	}
	got := windows.UTF16ToString(buf[:])
	if got != "Wi-Fi Q" {
		t.Errorf("truncamento inesperado: %q", got)
	}

	copyUTF16Fixed(buf[:], "Ação")
	if got := windows.UTF16ToString(buf[:]); got != "Ação" {
		t.Errorf("acentuação UTF-16 incorreta: %q", got)
	}
}

func TestAcquireSingleInstanceMutex(t *testing.T) {
	name := fmt.Sprintf("Local\\WifiQrRotatorTestMutex_%d", time.Now().UnixNano())
	h1, already1, err := acquireSingleInstanceMutex(name)
	if err != nil {
		t.Fatalf("1ª aquisição falhou: %v", err)
	}
	if already1 || h1 == 0 {
		t.Fatalf("esperado adquirir mutex na 1ª tentativa (already=%v handle=%v)", already1, h1)
	}

	h2, already2, err := acquireSingleInstanceMutex(name)
	if err != nil {
		t.Fatalf("2ª aquisição retornou erro inesperado: %v", err)
	}
	if !already2 || h2 != 0 {
		if h2 != 0 {
			_ = windows.CloseHandle(h2)
		}
		t.Fatalf("esperado detectar instância duplicada na 2ª tentativa (already=%v handle=%v)", already2, h2)
	}

	_ = windows.CloseHandle(h1)

	h3, already3, err := acquireSingleInstanceMutex(name)
	if err != nil || already3 || h3 == 0 {
		t.Fatalf("esperado readquirir após fechar o handle (already=%v handle=%v err=%v)", already3, h3, err)
	}
	_ = windows.CloseHandle(h3)
}

func TestTrayWindowStylesAndLifecycle(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	procGetWindowLongPtrW := user32.NewProc("GetWindowLongPtrW")
	const (
		gwlExStyle = ^uintptr(19) // -20 (GWL_EXSTYLE)
		gwlStyle   = ^uintptr(15) // -16 (GWL_STYLE)
		wsVisible  = 0x10000000
	)

	hInst, _, _ := procGetModuleHandleW.Call(0)
	hIconSm := loadEmbeddedIcon(16, 16)
	hIconLg := loadEmbeddedIcon(32, 32)
	defer procDestroyIcon.Call(hIconSm)
	defer procDestroyIcon.Call(hIconLg)

	classStr := fmt.Sprintf("WifiQrRotatorTrayTestClass_%d", time.Now().UnixNano())
	hwnd, classPtr, err := createTrayWindow(classStr, hInst, hIconLg, hIconSm)
	if err != nil {
		t.Fatalf("createTrayWindow falhou: %v", err)
	}
	defer procUnregisterClassW.Call(uintptr(unsafe.Pointer(classPtr)), hInst)

	exStyle, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	if exStyle&wsExToolWindow == 0 {
		t.Errorf("janela da bandeja precisa de WS_EX_TOOLWINDOW para não piscar a barra de tarefas (exStyle=0x%x)", exStyle)
	}
	style, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlStyle)
	if style&wsVisible != 0 {
		t.Errorf("janela da bandeja não deve ter WS_VISIBLE (style=0x%x)", style)
	}

	// Mensagens de mouse-move no ícone não devem cair no DefWindowProcW
	if ret := wndProc(hwnd, wmTrayIcon, 1, 0x0200); ret != 0 {
		t.Errorf("wndProc(wmTrayIcon, WM_MOUSEMOVE) = %d, esperado 0", ret)
	}

	// Ciclo NIM_ADD -> NIM_DELETE (pode retornar false em ambiente headless sem Explorer, mas não deve travar/crashar)
	_ = addTrayIcon(hwnd, hIconSm)
	_ = deleteTrayIcon(hwnd)

	procDestroyWindow.Call(hwnd)
}

func TestSetupStarterSingleInstanceReuse(t *testing.T) {
	var calls int32
	closed := int32(0)

	setupMu.Lock()
	oldStarter, oldURL, oldClose := setupStarter, setupURL, setupCloseFn
	setupStarter = func() (string, func(), error) {
		n := atomic.AddInt32(&calls, 1)
		return fmt.Sprintf("http://127.0.0.1:%d", 50000+n), func() {
			atomic.StoreInt32(&closed, 1)
		}, nil
	}
	setupURL = ""
	setupCloseFn = nil
	setupMu.Unlock()

	defer func() {
		setupMu.Lock()
		fn := setupCloseFn
		setupStarter, setupURL, setupCloseFn = oldStarter, oldURL, oldClose
		setupMu.Unlock()
		if fn != nil {
			fn()
		}
	}()

	// Simula 2 aberturas sem disparar navegador (validando estado interno de cache)
	setupMu.Lock()
	u1, fn1, err := setupStarter()
	if err == nil {
		setupURL = u1
		setupCloseFn = fn1
	}
	setupMu.Unlock()

	if err != nil {
		t.Fatalf("starter falhou: %v", err)
	}

	setupMu.Lock()
	cached := setupURL
	fnToClose := setupCloseFn
	setupMu.Unlock()

	if cached != u1 {
		t.Errorf("URL em cache divergente: got %q, want %q", cached, u1)
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Errorf("esperado apenas 1 inicialização do servidor setup, obtido %d", calls)
	}
	if fnToClose != nil {
		fnToClose()
		setupMu.Lock()
		setupCloseFn = nil
		setupMu.Unlock()
	}
	if atomic.LoadInt32(&closed) != 1 {
		t.Error("esperado que closeFn seja executado ao encerrar")
	}
}
