//go:build windows

package tray

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// class is the hidden window's name: the installer looks for it to ask a
// running MiSalaTV to quit (packaging/windows/misalatv.iss).
const class = "MiSalaTVTray"

const (
	wmDestroy   = 0x0002
	wmClose     = 0x0010
	wmNull      = 0x0000
	wmLButtonUp = 0x0202
	wmRButtonUp = 0x0205
	wmIcon      = 0x8001 // WM_APP+1: something happened on the icon
	wmStop      = 0x8002 // WM_APP+2: MiSalaTV is ending
	wmLook      = 0x8003 // WM_APP+3: the state changed

	nimAdd, nimModify, nimDelete     = 0, 1, 2
	nifMessage, nifIcon, nifTip      = 1, 2, 4
	mfString, mfSeparator            = 0, 0x800
	tpmRightButton, tpmReturnCmd     = 0x0002, 0x0100
	smCxSmIcon                       = 49
	cmdOpen, cmdQuit                 = 1, 2
	perMonitorAwareV2            int = -4
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	getModuleHandle     = kernel32.NewProc("GetModuleHandleW")
	setThreadDpi        = user32.NewProc("SetThreadDpiAwarenessContext")
	registerClassEx     = user32.NewProc("RegisterClassExW")
	createWindowEx      = user32.NewProc("CreateWindowExW")
	defWindowProc       = user32.NewProc("DefWindowProcW")
	destroyWindow       = user32.NewProc("DestroyWindow")
	getMessage          = user32.NewProc("GetMessageW")
	dispatchMessage     = user32.NewProc("DispatchMessageW")
	postMessage         = user32.NewProc("PostMessageW")
	postQuitMessage     = user32.NewProc("PostQuitMessage")
	registerWindowMsg   = user32.NewProc("RegisterWindowMessageW")
	getSystemMetrics    = user32.NewProc("GetSystemMetrics")
	createIcon          = user32.NewProc("CreateIconFromResourceEx")
	createPopupMenu     = user32.NewProc("CreatePopupMenu")
	appendMenu          = user32.NewProc("AppendMenuW")
	setMenuDefaultItem  = user32.NewProc("SetMenuDefaultItem")
	trackPopupMenu      = user32.NewProc("TrackPopupMenu")
	destroyMenu         = user32.NewProc("DestroyMenu")
	getCursorPos        = user32.NewProc("GetCursorPos")
	setForegroundWindow = user32.NewProc("SetForegroundWindow")
	shellNotifyIcon     = shell32.NewProc("Shell_NotifyIconW")
)

type wndClassEx struct {
	size, style                        uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	iconSm                             uintptr
}

type notifyIconData struct {
	size                       uint32
	hwnd                       uintptr
	id, flags, callbackMessage uint32
	icon                       uintptr
	tip                        [128]uint16
	state, stateMask           uint32
	info                       [256]uint16
	version                    uint32
	infoTitle                  [64]uint16
	infoFlags                  uint32
	guid                       windows.GUID
	balloonIcon                uintptr
}

type point struct{ x, y int32 }

type msg struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	pt             point
	private        uint32
}

type tray struct {
	Options
	nid     notifyIconData
	restart uint32 // Explorer started again, with an empty tray
	opened  time.Time
	menu    bool
	icons   map[string]uintptr // each state's, made once
	state   atomic.Value       // the state to show (string)
}

// Start shows the icon; stop takes it away. Without one MiSalaTV works just
// the same, so a failure is only noted.
func Start(o Options) (stop func()) {
	t := &tray{Options: o}
	ready, done := make(chan uintptr, 1), make(chan struct{})
	go func() {
		defer close(done)
		// a window belongs to the thread that made it
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		t.run(ready)
	}()
	hwnd := <-ready
	ended := make(chan struct{})
	if hwnd != 0 && o.State != nil {
		go t.follow(hwnd, ended)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			close(ended)
			if hwnd == 0 {
				return
			}
			postMessage.Call(hwnd, wmStop, 0, 0)
			select {
			case <-done:
			case <-time.After(2 * time.Second):
			}
		})
	}
}

// follow asks for the state and tells the icon's own thread when it changes.
func (t *tray) follow(hwnd uintptr, ended <-chan struct{}) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ended:
			return
		case <-tick.C:
		}
		s := t.State()
		if _, ok := looks[s]; ok && s != t.state.Load() {
			t.state.Store(s)
			postMessage.Call(hwnd, wmLook, 0, 0)
		}
	}
}

// wear puts on the icon and the tip of the state to show.
func (t *tray) wear() {
	s := t.state.Load().(string)
	if h := t.icons[s]; h != 0 {
		t.nid.icon = h
	}
	t.nid.tip = [128]uint16{}
	tip, _ := windows.UTF16FromString(looks[s].tip)
	copy(t.nid.tip[:len(t.nid.tip)-1], tip)
}

func (t *tray) run(ready chan<- uintptr) {
	if setThreadDpi.Find() == nil { // sharp on a scaled screen (Windows 10 1607+)
		aware := perMonitorAwareV2
		setThreadDpi.Call(uintptr(aware))
	}
	name, _ := windows.UTF16PtrFromString(class)
	title, _ := windows.UTF16PtrFromString("misala.tv")
	created, _ := windows.UTF16PtrFromString("TaskbarCreated")
	r, _, _ := registerWindowMsg.Call(uintptr(unsafe.Pointer(created)))
	t.restart = uint32(r)
	inst, _, _ := getModuleHandle.Call(0)
	wc := wndClassEx{wndProc: syscall.NewCallback(t.proc), instance: inst, className: name}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := registerClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		t.Logf("no tray icon", "err", err)
		ready <- 0
		return
	}
	// hidden, but a top-level window: only those hear that Explorer restarted
	hwnd, _, err := createWindowEx.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(title)), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		t.Logf("no tray icon", "err", err)
		ready <- 0
		return
	}
	side, _, _ := getSystemMetrics.Call(smCxSmIcon)
	t.icons = map[string]uintptr{}
	for s, l := range looks {
		if img := pick(l.icon, int(side)); img != nil {
			t.icons[s], _, _ = createIcon.Call(uintptr(unsafe.Pointer(&img[0])), uintptr(len(img)), 1, 0x00030000, side, side, 0)
		}
	}
	t.nid = notifyIconData{hwnd: hwnd, id: 1, flags: nifMessage | nifIcon | nifTip, callbackMessage: wmIcon}
	t.nid.size = uint32(unsafe.Sizeof(t.nid))
	t.state.Store("rest")
	t.wear()
	// at sign-in the taskbar may not be there yet: it says when it is
	t.notify(nimAdd)
	ready <- hwnd
	var m msg
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t *tray) notify(what uintptr) {
	shellNotifyIcon.Call(what, uintptr(unsafe.Pointer(&t.nid)))
}

func (t *tray) proc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch {
	case message == wmIcon:
		switch uint32(lParam) {
		case wmLButtonUp:
			t.open()
		case wmRButtonUp:
			t.showMenu(hwnd)
		}
		return 0
	case message == wmLook:
		t.wear()
		t.notify(nimModify)
		return 0
	case message == wmClose: // the installer asks for it
		t.quit()
		return 0
	case message == wmStop:
		destroyWindow.Call(hwnd)
		return 0
	case message == wmDestroy:
		t.notify(nimDelete)
		postQuitMessage.Call(0)
		return 0
	case t.restart != 0 && message == t.restart:
		t.notify(nimAdd)
		return 0
	}
	r, _, _ := defWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

// open opens the dashboard, once for a double click.
func (t *tray) open() {
	if time.Since(t.opened) < time.Second {
		return
	}
	t.opened = time.Now()
	t.Open()
}

// quit takes the icon away at once: ending everything else takes a moment.
func (t *tray) quit() {
	t.notify(nimDelete)
	t.Quit()
}

func (t *tray) showMenu(hwnd uintptr) {
	if t.menu {
		return
	}
	t.menu = true
	defer func() { t.menu = false }()
	menu, _, _ := createPopupMenu.Call()
	if menu == 0 {
		return
	}
	defer destroyMenu.Call(menu)
	add := func(flags, id uintptr, text string) {
		s, _ := windows.UTF16PtrFromString(text)
		appendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(s)))
	}
	add(mfString, cmdOpen, "Open misala.tv")
	add(mfSeparator, 0, "")
	add(mfString, cmdQuit, "Quit")
	setMenuDefaultItem.Call(menu, cmdOpen, 0)
	var p point
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	// without these two the menu stays open after a click elsewhere
	setForegroundWindow.Call(hwnd)
	cmd, _, _ := trackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd, uintptr(p.x), uintptr(p.y), 0, hwnd, 0)
	postMessage.Call(hwnd, wmNull, 0, 0)
	switch cmd {
	case cmdOpen:
		t.open()
	case cmdQuit:
		t.quit()
	}
}
