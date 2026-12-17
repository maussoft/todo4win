//go:build windows

package ui

// Reminders. To Do shows a notification when a reminder is due, from its
// cloud, also when the app is closed. todo4win has no cloud: it shows the
// notifications itself, so it has to run. When its window is closed it stays
// in the notification area (unless the settings say otherwise), and it can
// start there when Windows starts. Only one todo4win runs at a time: a
// second one brings the window of the first to the front.

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unsafe"

	"github.com/maussoft/todo4win/internal/store"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	wmShowApp       = co.WM(registerMessage("todo4win.show"))
	wmTaskbarCreate = co.WM(registerMessage("TaskbarCreated"))
)

const wmTray = co.WM(0x8000 + 1) // WM_APP+1

func registerMessage(name string) uint32 {
	r, _, _ := procRegisterWindowMessage.Call(uintptr(unsafe.Pointer(utf16Ptr(name))))
	return uint32(r)
}

// signalRunning tells whether todo4win runs already; it then asks it to
// show its window.
func signalRunning() bool {
	name := utf16Ptr(`Local\todo4win.running`)
	h, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 || err != windows.ERROR_ALREADY_EXISTS {
		return false // the mutex stays open while this one runs
	}
	if !background() {
		hw, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr(mainClass))), 0)
		if hw != 0 {
			procAllowSetForeground.Call(0xFFFFFFFF) // ASFW_ANY
			win.HWND(hw).PostMessage(wmShowApp, 0, 0)
		}
	}
	return true
}

func background() bool {
	for _, a := range os.Args[1:] {
		if strings.EqualFold(a, "/background") || a == "--background" {
			return true
		}
	}
	return false
}

// notifyIconData is NOTIFYICONDATAW.
type notifyIconData struct {
	size        uint32
	hwnd        uintptr
	id          uint32
	flags       uint32
	callback    uint32
	icon        uintptr
	tip         [128]uint16
	state       uint32
	stateMask   uint32
	info        [256]uint16
	version     uint32
	infoTitle   [64]uint16
	infoFlags   uint32
	guid        [16]byte
	balloonIcon uintptr
}

const (
	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nimSetVersion = 4

	nifMessage  = 0x01
	nifIcon     = 0x02
	nifTip      = 0x04
	nifInfo     = 0x10
	nifShowTip  = 0x80
	niifUser    = 0x04
	niifLarge   = 0x20
	ninSelect   = 0x0400
	ninKeySel   = 0x0401
	ninBalHide  = 0x0403
	ninBalTime  = 0x0404
	ninBalClick = 0x0405
)

// trayState is the icon in the notification area.
type trayState struct {
	a      *App
	shown  bool
	temp   bool   // shown only for a notification
	taskID string // the task of the last notification
	icon   uintptr
}

func (t *trayState) data() *notifyIconData {
	n := &notifyIconData{hwnd: uintptr(t.a.wnd.Hwnd()), id: 1}
	n.size = uint32(unsafe.Sizeof(*n))
	return n
}

// add shows the icon; it stays until remove.
func (t *trayState) add(a *App) {
	t.a = a
	t.temp = false
	t.ensure()
}

func (t *trayState) ensure() {
	if t.shown {
		return
	}
	if t.icon == 0 {
		hInst, _ := t.a.wnd.Hwnd().HInstance()
		t.icon = loadIconScaledDown(uintptr(hInst), iconId, int(win.GetSystemMetrics(co.SM_CXSMICON)))
	}
	n := t.data()
	n.flags = nifMessage | nifIcon | nifTip | nifShowTip
	n.callback = uint32(wmTray)
	n.icon = t.icon
	copy(n.tip[:127], windows.StringToUTF16(appName))
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(n)))
	n.version = 4 // NOTIFYICON_VERSION_4
	procShellNotifyIconW.Call(nimSetVersion, uintptr(unsafe.Pointer(n)))
	t.shown = true
}

func (t *trayState) remove() {
	if !t.shown {
		return
	}
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(t.data())))
	t.shown, t.temp = false, false
}

// notify shows a notification; a click on it opens the task.
func (t *trayState) notify(a *App, title, text, taskID string) {
	t.a = a
	if !t.shown {
		t.ensure()
		t.temp = !a.hidden
	}
	t.taskID = taskID
	n := t.data()
	n.flags = nifInfo
	copy(n.infoTitle[:63], windows.StringToUTF16(truncate(title, 60)))
	copy(n.info[:255], windows.StringToUTF16(truncate(text, 250)))
	n.infoFlags = niifUser | niifLarge
	n.balloonIcon = t.icon
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(n)))
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "\u2026"
}

func (a *App) trayEvents() {
	a.tray.a = a
	on := a.wnd.On()
	on.Wm(wmShowApp, func(_ ui.Wm) uintptr {
		a.showWindow()
		return 0
	})
	on.Wm(wmTaskbarCreate, func(_ ui.Wm) uintptr {
		if a.tray.shown { // Explorer started again
			a.tray.shown = false
			a.tray.ensure()
		}
		return 0
	})
	on.Wm(wmTray, func(p ui.Wm) uintptr {
		switch uint32(p.LParam) & 0xFFFF {
		case ninSelect, ninKeySel, uint32(co.WM_LBUTTONUP):
			a.showWindow()
		case uint32(co.WM_CONTEXTMENU), uint32(co.WM_RBUTTONUP):
			procSetForegroundWindow.Call(uintptr(a.wnd.Hwnd()))
			pt := cursorPos()
			switch newMenu().item(1, "Open "+appName, true).sep().item(2, "Exit", true).show(a.wnd.Hwnd(), pt) {
			case 1:
				a.showWindow()
			case 2:
				a.quit()
			}
		case ninBalClick:
			a.showWindow()
			a.openTask(a.tray.taskID)
			if a.tray.temp {
				a.tray.remove()
			}
		case ninBalHide, ninBalTime:
			if a.tray.temp {
				a.tray.remove()
			}
		}
		return 0
	})
}

// openTask opens the list of a task and selects it.
func (a *App) openTask(id string) {
	t := a.data.Task(id)
	if t == nil {
		return
	}
	a.selectList(t.List)
	a.selectTask(t.ID)
	a.tasks.rows.reveal(t)
}

// checkReminders shows the reminders that are due.
func (a *App) checkReminders() {
	if !a.cfg.Reminders {
		return
	}
	due := a.data.DueReminders(time.Now())
	if len(due) == 0 {
		return
	}
	for _, t := range due {
		t.Reminded = true
	}
	if len(due) == 1 {
		t := due[0]
		text := t.Title
		if t.Due != "" {
			text += "\nDue " + store.DueText(t.Due, a.today())
		}
		a.tray.notify(a, "Reminder", text, t.ID)
	} else {
		var titles []string
		for _, t := range due {
			titles = append(titles, t.Title)
		}
		a.tray.notify(a, fmt.Sprintf("%d reminders", len(due)), strings.Join(titles, "\n"), due[0].ID)
	}
	a.changed()
}

// ---- start with Windows ----

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func startupEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(appName)
	return err == nil
}

// setStartup starts todo4win in the notification area when the user signs
// in, or no longer.
func setStartup(on bool) error {
	if on == startupEnabled() {
		return nil
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		return k.DeleteValue(appName)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(appName, `"`+exe+`" /background`)
}
