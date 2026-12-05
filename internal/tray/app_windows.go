//go:build windows

package tray

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
)

// Windows systray implementation using LazyDLL (no CGO).
// Provides: Shell_NotifyIconW, window class + message pump, TaskbarCreated recovery,
// WM_DPICHANGED, WM_SETTINGCHANGE. Left-click opens WebHost /chat; right-click shows context menu.

var (
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modShell32  = windows.NewLazySystemDLL("shell32.dll")
	modComctl32 = windows.NewLazySystemDLL("comctl32.dll")
	modShlwapi  = windows.NewLazySystemDLL("shlwapi.dll")

	procRegisterClassExW          = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW           = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW            = modUser32.NewProc("DefWindowProcW")
	procGetMessageW               = modUser32.NewProc("GetMessageW")
	procDispatchMessageW          = modUser32.NewProc("DispatchMessageW")
	procPostMessageW              = modUser32.NewProc("PostMessageW")
	procDestroyWindow             = modUser32.NewProc("DestroyWindow")
	procUnregisterClassW          = modUser32.NewProc("UnregisterClassW")
	procLoadIconW                 = modUser32.NewProc("LoadIconW")
	procLoadCursorW               = modUser32.NewProc("LoadCursorW")
	procGetModuleHandleW          = modUser32.NewProc("GetModuleHandleW")
	procSetWindowLongPtrW         = modUser32.NewProc("SetWindowLongPtrW")
	procGetWindowLongPtrW         = modUser32.NewProc("GetWindowLongPtrW")
	procShell_NotifyIconW         = modShell32.NewProc("Shell_NotifyIconW")
	procRegisterWindowMessageW    = modUser32.NewProc("RegisterWindowMessageW")
	procGetDpiForWindow           = modUser32.NewProc("GetDpiForWindow")
	procSetProcessDPIAware        = modUser32.NewProc("SetProcessDPIAware")
	procEnableNonClientDpiScaling = modUser32.NewProc("EnableNonClientDpiScaling")
	procTrackPopupMenu            = modUser32.NewProc("TrackPopupMenu")
	procCreatePopupMenu           = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW               = modUser32.NewProc("AppendMenuW")
	procDestroyMenu               = modUser32.NewProc("DestroyMenu")
	procGetCursorPos              = modUser32.NewProc("GetCursorPos")
	procSetForegroundWindow       = modUser32.NewProc("SetForegroundWindow")
	procPostQuitMessage           = modUser32.NewProc("PostQuitMessage")
)

const (
	// Window messages
	WM_USER          = 0x0400
	WM_TRAYICON      = WM_USER + 1
	WM_DPICHANGED    = 0x02E0
	WM_SETTINGCHANGE = 0x001A
	WM_DESTROY       = 0x0002
	WM_COMMAND       = 0x0111
	WM_LBUTTONUP     = 0x0202
	WM_RBUTTONUP     = 0x0205
	WM_CONTEXTMENU   = 0x007B

	// Window styles
	WS_OVERLAPPED   = 0x00000000
	WS_POPUP        = 0x80000000
	WS_CHILD        = 0x40000000
	WS_MINIMIZE     = 0x20000000
	WS_VISIBLE      = 0x10000000
	WS_DISABLED     = 0x08000000
	WS_CLIPSIBLINGS = 0x04000000
	WS_CLIPCHILDREN = 0x02000000
	WS_MAXIMIZE     = 0x01000000
	WS_CAPTION      = 0x00C00000
	WS_BORDER       = 0x00800000
	WS_DLGFRAME     = 0x00400000
	WS_VSCROLL      = 0x00200000
	WS_HSCROLL      = 0x00100000
	WS_SYSMENU      = 0x00080000
	WS_THICKFRAME   = 0x00040000
	WS_GROUP        = 0x00020000
	WS_TABSTOP      = 0x00010000

	WS_EX_TOOLWINDOW = 0x00000080
	WS_EX_NOACTIVATE = 0x08000000

	// Class styles
	CS_HREDRAW = 0x0002
	CS_VREDRAW = 0x0001
	CS_DBLCLKS = 0x0008

	// Shell_NotifyIcon
	NIM_ADD        = 0x00000000
	NIM_MODIFY     = 0x00000001
	NIM_DELETE     = 0x00000002
	NIM_SETFOCUS   = 0x00000003
	NIM_SETVERSION = 0x00000004

	NIF_MESSAGE  = 0x00000001
	NIF_ICON     = 0x00000002
	NIF_TIP      = 0x00000004
	NIF_STATE    = 0x00000008
	NIF_INFO     = 0x00000010
	NIF_GUID     = 0x00000020
	NIF_REALTIME = 0x00000040
	NIF_SHOWTIP  = 0x00000080

	NOTIFYICON_VERSION_4 = 4

	// Icon/Menu
	TPM_LEFTALIGN   = 0x0000
	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100

	MF_STRING    = 0x00000000
	MF_SEPARATOR = 0x00000800

	// LoadIcon/LoadCursor
	IDI_APPLICATION = 32512
	IDC_ARROW       = 32512

	// Colors
	COLOR_WINDOW = 5

	// Window Long
	GWLP_USERDATA = ^uintptr(20) // -21 as unsigned index
	GWLP_WNDPROC  = ^uintptr(3)  // -4 as unsigned index

	// HWND
	HWND_MESSAGE = ^uintptr(2) // -3
)

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     windows.Handle
	HIcon         windows.Handle
	HCursor       windows.Handle
	HbrBackground windows.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       windows.Handle
}

type POINT struct {
	X int32
	Y int32
}

type MSG struct {
	Hwnd    windows.Handle
	Message uint32
	_       uint32 // padding: aligns WParam on x64
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	_       uint32 // padding: aligns Pt on x64
	Pt      POINT
}

type NOTIFYICONDATAW struct {
	CbSize           uint32
	Hwnd             windows.Handle
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            windows.Handle
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UTimeout         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     windows.Handle
}

type App struct {
	webAddr string
	radar   *discovery.Radar

	hwnd              windows.Handle
	classAtom         uint16
	hInstance         windows.Handle
	trayUID           uint32
	trayAdded         bool
	menu              *Menu
	badge             Badge
	badgeMu           sync.Mutex
	clickCh           chan struct{}
	quitCh            chan struct{}
	taskbarCreated    uint32
	taskbarCreatedMsg uint32
	wg                sync.WaitGroup
	errOnce           sync.Once
	initErr           error
}

func New(webAddr string, radar *discovery.Radar) *App {
	return &App{
		webAddr: webAddr,
		radar:   radar,
		menu:    NewMenu(),
		badge:   Healthy(),
		clickCh: make(chan struct{}, 1),
		quitCh:  make(chan struct{}),
		trayUID: 1,
	}
}

func (a *App) Menu() *Menu { return a.menu }

func (a *App) Badge() Badge {
	a.badgeMu.Lock()
	defer a.badgeMu.Unlock()
	return a.badge
}

func (a *App) SetBadge(b Badge) {
	a.badgeMu.Lock()
	a.badge = b
	a.badgeMu.Unlock()
	a.updateTrayIcon()
}

// SetAction assigns a callback for a menu action.
func (a *App) SetAction(action string, fn ActionFunc) {
	a.menu.SetAction(action, fn)
}

func (a *App) Run(ctx context.Context) error {
	if a.radar != nil {
		a.radar.ScanOnce()
	}

	// Initialize the tray
	if err := a.initTray(); err != nil {
		// Fallback: print URL and wait
		fmt.Println("AGY Host UI:", a.webAddr+"/chat")
		<-ctx.Done()
		return err
	}

	// Run the message pump on the same OS thread that created the hidden window.
	// GetMessageW only delivers thread-queued messages to the creating thread.
	defer a.shutdown()
	a.messagePump(ctx)
	return nil
}

func (a *App) initTray() error {
	runtime.LockOSThread()

	// DPI awareness
	procSetProcessDPIAware.Call()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	a.hInstance = windows.Handle(hInst)

	// Register window class
	className, _ := windows.UTF16PtrFromString("AGYHostTrayClass")
	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		Style:         CS_HREDRAW | CS_VREDRAW,
		LpfnWndProc:   windows.NewCallback(a.wndProc),
		HInstance:     a.hInstance,
		HIcon:         0,
		HCursor:       windows.Handle(LoadCursor(0, IDC_ARROW)),
		HbrBackground: windows.Handle(COLOR_WINDOW + 1),
		LpszClassName: className,
	}
	atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return errors.New("RegisterClassExW failed")
	}
	a.classAtom = uint16(atom)

	// Create message-only window
	hwnd, _, _ := procCreateWindowExW.Call(
		WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE,
		uintptr(unsafe.Pointer(className)),
		0,
		WS_POPUP,
		0, 0, 0, 0,
		HWND_MESSAGE,
		0,
		uintptr(a.hInstance),
		0,
	)
	if hwnd == 0 {
		return errors.New("CreateWindowExW failed")
	}
	a.hwnd = windows.Handle(hwnd)

	// Store self pointer
	procSetWindowLongPtrW.Call(uintptr(a.hwnd), GWLP_USERDATA, uintptr(unsafe.Pointer(a)))

	// Register TaskbarCreated message
	taskbarMsg, _ := windows.UTF16PtrFromString("TaskbarCreated")
	ret, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(taskbarMsg)))
	a.taskbarCreatedMsg = uint32(ret)

	// Initialize tray icon
	if err := a.addTrayIcon(); err != nil {
		return err
	}

	// Build context menu
	a.buildMenu()

	return nil
}

func (a *App) addTrayIcon() error {
	nid := NOTIFYICONDATAW{
		CbSize:           uint32(unsafe.Sizeof(NOTIFYICONDATAW{})),
		Hwnd:             a.hwnd,
		UID:              a.trayUID,
		UFlags:           NIF_MESSAGE | NIF_ICON | NIF_TIP | NIF_SHOWTIP,
		UCallbackMessage: WM_TRAYICON,
		HIcon:            LoadIcon(0, IDI_APPLICATION),
	}
	copy(nid.SzTip[:], utf16FromString("AGY Host"))
	nid.DwState = 0
	nid.DwStateMask = 0

	ret, _, _ := procShell_NotifyIconW.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid)))
	if ret == 0 {
		return errors.New("Shell_NotifyIconW NIM_ADD failed")
	}
	a.trayAdded = true

	// Set version
	nid.UFlags = 0
	nid.UTimeout = NOTIFYICON_VERSION_4
	if ret, _, _ = procShell_NotifyIconW.Call(NIM_SETVERSION, uintptr(unsafe.Pointer(&nid))); ret == 0 {
		return errors.New("Shell_NotifyIconW NIM_SETVERSION failed")
	}
	return nil
}

func (a *App) updateTrayIcon() {
	if !a.trayAdded {
		return
	}
	a.badgeMu.Lock()
	badge := a.badge
	a.badgeMu.Unlock()

	nid := NOTIFYICONDATAW{
		CbSize:           uint32(unsafe.Sizeof(NOTIFYICONDATAW{})),
		Hwnd:             a.hwnd,
		UID:              a.trayUID,
		UFlags:           NIF_ICON | NIF_TIP | NIF_STATE,
		UCallbackMessage: WM_TRAYICON,
		HIcon:            a.badgeIcon(badge),
		DwState:          a.badgeState(badge),
		DwStateMask:      0xFFFFFFFF,
	}
	copy(nid.SzTip[:], utf16FromString(a.badgeTooltip(badge)))

	procShell_NotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))
}

func (a *App) badgeIcon(b Badge) windows.Handle {
	// Use system icon for now; could load custom icons per state
	return LoadIcon(0, IDI_APPLICATION)
}

func (a *App) badgeState(b Badge) uint32 {
	switch b.Status {
	case StatusApprovalPending:
		return 1 // NIS_SHAREDICON (not standard, but placeholder)
	case StatusDegraded, StatusKillSwitch:
		return 2
	case StatusBusy:
		return 4
	}
	return 0
}

func (a *App) badgeTooltip(b Badge) string {
	switch b.Status {
	case StatusHealthy:
		return "AGY Host - Healthy"
	case StatusApprovalPending:
		return fmt.Sprintf("AGY Host - %d approval(s) pending", b.Count)
	case StatusDegraded:
		return "AGY Host - Degraded"
	case StatusKillSwitch:
		return "AGY Host - Kill Switch Engaged"
	case StatusBusy:
		return "AGY Host - Busy"
	}
	return "AGY Host"
}

func (a *App) buildMenu() {
	// Menu is rebuilt on demand in showContextMenu
}

func (a *App) showContextMenu() {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	items := a.menu.Menu()
	for i, item := range items {
		label, _ := windows.UTF16PtrFromString(item.Label)
		id := uintptr(i + 1)
		procAppendMenuW.Call(hMenu, MF_STRING, id, uintptr(unsafe.Pointer(label)))
		if i < len(items)-1 && item.Action != ActionQuit {
			procAppendMenuW.Call(hMenu, MF_SEPARATOR, 0, 0)
		}
	}

	var pt POINT
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	procSetForegroundWindow.Call(uintptr(a.hwnd))
	cmd, _, _ := procTrackPopupMenu.Call(
		hMenu,
		TPM_LEFTALIGN|TPM_RIGHTBUTTON|TPM_RETURNCMD,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		uintptr(a.hwnd),
		0,
	)

	if cmd > 0 && int(cmd)-1 < len(items) {
		item := items[int(cmd)-1]
		if item.ActionFunc != nil {
			item.ActionFunc()
		}
	}
}

func (a *App) openChatURL() {
	// Left-click: open WebHost /chat URL
	// Use ShellExecuteW via shlwapi or user32
	url, _ := windows.UTF16PtrFromString(a.webAddr + "/chat")
	open, _ := windows.UTF16PtrFromString("open")
	modShell32.NewProc("ShellExecuteW").Call(
		0,
		uintptr(unsafe.Pointer(open)),
		uintptr(unsafe.Pointer(url)),
		0,
		0,
		1, // SW_SHOWNORMAL
	)
}

func (a *App) messagePump(ctx context.Context) {
	runtime.LockOSThread()

	var msg MSG
	for {
		select {
		case <-ctx.Done():
			procPostMessageW.Call(uintptr(a.hwnd), WM_DESTROY, 0, 0)
			return
		default:
		}

		ret, _, _ := procGetMessageW.Call(
			uintptr(unsafe.Pointer(&msg)),
			0,
			0,
			0,
		)
		if ret == 0 { // WM_QUIT
			return
		}
		if ret == ^uintptr(0) { // -1 error
			continue
		}

		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (a *App) wndProc(hwnd windows.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_TRAYICON:
		return a.onTrayIcon(wParam, lParam)
	case WM_DPICHANGED:
		// DPI changed; could reload icons at new scale
		return 0
	case WM_SETTINGCHANGE:
		// System settings changed; could refresh theme
		return 0
	case a.taskbarCreatedMsg:
		// Taskbar recreated; re-add tray icon
		a.addTrayIcon()
		return 0
	case WM_DESTROY:
		a.removeTrayIcon()
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

func (a *App) onTrayIcon(wParam, lParam uintptr) uintptr {
	switch lParam {
	case WM_LBUTTONUP:
		a.openChatURL()
	case WM_RBUTTONUP, WM_CONTEXTMENU:
		a.showContextMenu()
	}
	return 0
}

func (a *App) removeTrayIcon() {
	if a.trayAdded {
		nid := NOTIFYICONDATAW{
			CbSize: uint32(unsafe.Sizeof(NOTIFYICONDATAW{})),
			Hwnd:   a.hwnd,
			UID:    a.trayUID,
		}
		procShell_NotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
		a.trayAdded = false
	}
	if a.hwnd != 0 {
		procDestroyWindow.Call(uintptr(a.hwnd))
		a.hwnd = 0
	}
	if a.classAtom != 0 {
		className, _ := windows.UTF16PtrFromString("AGYHostTrayClass")
		procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), uintptr(a.hInstance))
		a.classAtom = 0
	}
	close(a.quitCh)
}

func (a *App) shutdown() {
	a.removeTrayIcon()
	a.wg.Wait()
}

// Helper functions using LazyProc
func LoadIcon(hInst windows.Handle, name uintptr) windows.Handle {
	ret, _, _ := procLoadIconW.Call(uintptr(hInst), name)
	return windows.Handle(ret)
}

func LoadCursor(hInst windows.Handle, name uintptr) windows.Handle {
	ret, _, _ := procLoadCursorW.Call(uintptr(hInst), name)
	return windows.Handle(ret)
}

func utf16FromString(s string) []uint16 {
	u, _ := windows.UTF16FromString(s)
	return u
}
