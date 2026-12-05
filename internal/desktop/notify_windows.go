//go:build windows

package desktop

import (
	"log/slog"
	"sync"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

// Desktop notifications are shown as a balloon of the tray icon (Windows 10
// and later turn it into a toast). The tray icon belongs to fyne.io/systray,
// which has no API for this, so its window is found by class and subclassed
// to learn when a notification is clicked.

const (
	trayClass    = "SystrayClass" // fyne.io/systray's window class
	trayIconID   = 100            // and the ID of its icon
	trayCallback = 0x0400 + 1     // WM_USER+1, its icon's callback message

	nimModify              = 0x1
	nifInfo                = 0x10
	niifUser               = 0x4
	niifRespectQuietTime   = 0x80
	ninBalloonUserClick    = 0x0405
	balloonIconSizeDefault = 32
)

// notifyIconData is NOTIFYICONDATAW.
type notifyIconData struct {
	Size                       uint32
	Wnd                        windows.Handle
	ID, Flags, CallbackMessage uint32
	Icon                       windows.Handle
	Tip                        [128]uint16
	State, StateMask           uint32
	Info                       [256]uint16
	Timeout, Version           uint32
	InfoTitle                  [64]uint16
	InfoFlags                  uint32
	GuidItem                   windows.GUID
	BalloonIcon                windows.Handle
}

var (
	shell32                   = windows.NewLazySystemDLL("shell32.dll")
	pShellNotifyIconW         = shell32.NewProc("Shell_NotifyIconW")
	pFindWindowExW            = user32.NewProc("FindWindowExW")
	pGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")

	notifyMu     sync.Mutex
	trayWnd      uintptr
	trayOrigProc uintptr
	trayProcCB   uintptr
	balloonIcon  uintptr
	lastRoute    string // route of the notification shown last (a balloon shows one at a time)

	wvMu  sync.Mutex
	wvCur webview2.WebView // the window's WebView, nil until it exists
)

// Notify shows a desktop notification; clicking it opens route (a hash
// route of the page, e.g. #/chat/<cid>) in the window.
func Notify(title, body, route string) {
	notifyMu.Lock()
	defer notifyMu.Unlock()
	if !hookTray() {
		slog.Warn("notification: tray icon not found")
		return
	}
	nid := notifyIconData{Wnd: windows.Handle(trayWnd), ID: trayIconID, Flags: nifInfo,
		InfoFlags: niifRespectQuietTime}
	nid.Size = uint32(unsafe.Sizeof(nid))
	if balloonIcon == 0 {
		balloonIcon = iconFromICO(iconICO, balloonIconSizeDefault)
	}
	if balloonIcon != 0 {
		nid.InfoFlags |= niifUser
		nid.BalloonIcon = windows.Handle(balloonIcon)
	}
	copyUTF16(nid.InfoTitle[:], title)
	copyUTF16(nid.Info[:], body)
	lastRoute = route
	if r, _, err := pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid))); r == 0 {
		slog.Warn("notification", "err", err)
	}
}

// hookTray finds the tray icon's window and subclasses it once. Call with
// notifyMu held.
func hookTray() bool {
	if trayWnd != 0 {
		return true
	}
	cls, _ := windows.UTF16PtrFromString(trayClass)
	pid := windows.GetCurrentProcessId()
	var h uintptr
	for {
		h, _, _ = pFindWindowExW.Call(0, h, uintptr(unsafe.Pointer(cls)), 0)
		if h == 0 {
			return false
		}
		var owner uint32
		pGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&owner)))
		if owner == pid {
			break
		}
	}
	if trayProcCB == 0 {
		trayProcCB = windows.NewCallback(trayProc)
	}
	trayWnd = h
	trayOrigProc, _, _ = pSetWindowLongPtrW.Call(h, gwlpWndProc, trayProcCB)
	return true
}

// trayProc catches clicks on a notification and passes everything to the
// tray's own window procedure.
func trayProc(h, msg, wp, lp uintptr) uintptr {
	if msg == trayCallback && lp&0xFFFF == ninBalloonUserClick {
		notifyMu.Lock()
		route := lastRoute
		notifyMu.Unlock()
		go openRoute(route)
	}
	r, _, _ := pCallWindowProcW.Call(trayOrigProc, h, msg, wp, lp)
	return r
}

// openRoute shows the window on route (or opens it in the browser when
// WebView2 is missing).
func openRoute(route string) {
	wvMu.Lock()
	wv := wvCur
	wvMu.Unlock()
	if wv == nil {
		if noWebView.Load() {
			OpenBrowser(opts.URL + route)
		}
		return
	}
	Show()
	js := openRouteJS(route)
	wv.Dispatch(func() { wv.Eval(js) })
}

func setWebView(wv webview2.WebView) {
	wvMu.Lock()
	wvCur = wv
	wvMu.Unlock()
}

// copyUTF16 copies s into dst, truncated and NUL-terminated.
func copyUTF16(dst []uint16, s string) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return
	}
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}
