//go:build windows

package ui

// Light and dark mode. The window follows the "app mode" of Windows
// (Settings > Personalization > Colors), also when it changes while the app
// runs, unless the settings of todo4win choose one. Popup menus and
// scrollbars only turn dark through undocumented uxtheme functions, which
// exist on Windows 10 1809 and later.
//
// TODO4WIN_THEME=dark (or light) overrides both, which helps to try the
// dark look under Wine.

import (
	"os"
	"syscall"
	"unsafe"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// palette holds the colours of one mode (COLORREF, 0x00BBGGRR).
type palette struct {
	sidebar      uint32 // the sidebar
	sidebarHot   uint32 // a list under the mouse
	sidebarSel   uint32 // the open list
	text         uint32
	textDim      uint32 // second lines, counts
	card         uint32 // a task row, and the cards of the detail pane
	cardHot      uint32
	cardSel      uint32 // the selected task
	pane         uint32 // behind the cards of the detail pane
	line         uint32 // separators
	accent       uint32 // links, stars, "Add a task"
	red          uint32 // overdue
	dialog       uint32 // dialog background
	field        uint32 // edit boxes in dialogs
	selection    uint32
	selectedText uint32
}

var (
	lightPalette = palette{
		sidebar:    rgb(0xFA, 0xF9, 0xF8),
		sidebarHot: rgb(0xED, 0xEB, 0xE9),
		sidebarSel: rgb(0xE1, 0xDF, 0xDD),
		text:       rgb(0x32, 0x31, 0x30),
		textDim:    rgb(0x60, 0x5E, 0x5C),
		card:       rgb(0xFF, 0xFF, 0xFF),
		cardHot:    rgb(0xF5, 0xF4, 0xF3),
		cardSel:    rgb(0xEF, 0xF6, 0xFC),
		pane:       rgb(0xFA, 0xF9, 0xF8),
		line:       rgb(0xED, 0xEB, 0xE9),
		accent:     rgb(0x25, 0x64, 0xCF),
		red:        rgb(0xA4, 0x26, 0x2C),
	}
	darkPalette = palette{
		sidebar:      rgb(0x1F, 0x1F, 0x1F),
		sidebarHot:   rgb(0x2D, 0x2D, 0x2D),
		sidebarSel:   rgb(0x38, 0x38, 0x38),
		text:         rgb(0xFF, 0xFF, 0xFF),
		textDim:      rgb(0xA6, 0xA6, 0xA6),
		card:         rgb(0x2B, 0x2B, 0x2B),
		cardHot:      rgb(0x33, 0x33, 0x33),
		cardSel:      rgb(0x2A, 0x36, 0x45),
		pane:         rgb(0x1F, 0x1F, 0x1F),
		line:         rgb(0x3B, 0x3B, 0x3B),
		accent:       rgb(0x6C, 0xB8, 0xF6),
		red:          rgb(0xF1, 0x70, 0x7B),
		dialog:       rgb(0x20, 0x20, 0x20),
		field:        rgb(0x2D, 0x2D, 0x2D),
		selection:    rgb(0x00, 0x78, 0xD7),
		selectedText: rgb(0xFF, 0xFF, 0xFF),
	}
	darkMode bool
	colors   palette
	// themePref is the theme of the settings: "light", "dark" or "" for
	// the one of Windows.
	themePref string
)

func rgb(r, g, b uint32) uint32 { return r | g<<8 | b<<16 }

// listTheme is a colour for the background of a list.
type listTheme struct {
	name  string
	color uint32
}

// listThemes are the colours a list can have; the first is the default of
// a new list.
var listThemes = []listTheme{
	{"Blue", rgb(0x25, 0x64, 0xCF)},
	{"Purple", rgb(0x87, 0x64, 0xB8)},
	{"Pink", rgb(0xC2, 0x39, 0xB3)},
	{"Red", rgb(0xD1, 0x34, 0x38)},
	{"Orange", rgb(0xCA, 0x50, 0x10)},
	{"Green", rgb(0x49, 0x82, 0x05)},
	{"Teal", rgb(0x03, 0x83, 0x87)},
	{"Slate", rgb(0x4A, 0x5F, 0x7A)},
	{"Gray", rgb(0x69, 0x79, 0x7E)},
}

// themeColor returns the background of a list with theme index i, darker
// in dark mode.
func themeColor(i int) uint32 {
	c := listThemes[max(0, min(i, len(listThemes)-1))].color
	if darkMode {
		return mix(c, 0x000000, 45)
	}
	return c
}

// mix returns a, mixed with pct percent of b.
func mix(a, b uint32, pct uint32) uint32 {
	ch := func(shift uint32) uint32 {
		x, y := (a>>shift)&0xFF, (b>>shift)&0xFF
		return ((x*(100-pct) + y*pct) / 100) << shift
	}
	return ch(0) | ch(8) | ch(16)
}

// Undocumented uxtheme exports, by ordinal (0 when missing).
var (
	uxAllowDarkModeForWindow uintptr // 133
	uxSetPreferredAppMode    uintptr // 135 (AllowDarkModeForApp on 1809)
	uxFlushMenuThemes        uintptr // 136
	uxRefreshImmersivePolicy uintptr // 104
)

func initTheme(pref string) {
	themePref = pref
	if !isWine() { // Wine has no such exports, and might have others there
		if _, _, build := windows.RtlGetNtVersionNumbers(); build&0xffff >= 17763 {
			if h, err := windows.LoadLibraryEx("uxtheme.dll", 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32); err == nil {
				get := func(ord uintptr) uintptr {
					p, _ := windows.GetProcAddressByOrdinal(h, ord)
					return p
				}
				uxAllowDarkModeForWindow = get(133)
				uxSetPreferredAppMode = get(135)
				uxFlushMenuThemes = get(136)
				uxRefreshImmersivePolicy = get(104)
			}
		}
	}
	darkMode = !wantDark() // so that loadTheme sees a change
	loadTheme()
}

// wantDark reports whether the window should be dark. With a High
// Contrast theme it stays light, which uses the system colours.
func wantDark() bool {
	switch os.Getenv("TODO4WIN_THEME") {
	case "dark":
		return true
	case "light":
		return false
	}
	if highContrast() {
		return false
	}
	switch themePref {
	case "dark":
		return true
	case "light":
		return false
	}
	k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

func highContrast() bool {
	type highContrast struct {
		size, flags uint32
		scheme      uintptr
	}
	hc := highContrast{size: uint32(unsafe.Sizeof(highContrast{}))}
	r, _, _ := procSystemParametersInfoW.Call(spiGetHighContrast, uintptr(hc.size), uintptr(unsafe.Pointer(&hc)), 0)
	return r != 0 && hc.flags&1 != 0
}

// loadTheme reads the mode into darkMode and colors; it reports whether
// the mode changed.
func loadTheme() bool {
	if uxRefreshImmersivePolicy != 0 {
		syscall.SyscallN(uxRefreshImmersivePolicy)
	}
	dark := wantDark()
	changed := dark != darkMode
	darkMode = dark
	if uxSetPreferredAppMode != 0 {
		mode := uintptr(3) // ForceLight
		if dark {
			mode = 2 // ForceDark
		}
		syscall.SyscallN(uxSetPreferredAppMode, mode)
	}
	if dark {
		colors = darkPalette
	} else {
		colors = lightPalette
		colors.dialog = sysColor(co.COLOR_BTNFACE)
		colors.field = sysColor(co.COLOR_WINDOW)
		colors.selection = sysColor(co.COLOR_HIGHLIGHT)
		colors.selectedText = sysColor(co.COLOR_HIGHLIGHTTEXT)
		if highContrast() {
			colors.sidebar = sysColor(co.COLOR_WINDOW)
			colors.card = sysColor(co.COLOR_WINDOW)
			colors.pane = sysColor(co.COLOR_WINDOW)
			colors.text = sysColor(co.COLOR_WINDOWTEXT)
			colors.textDim = sysColor(co.COLOR_WINDOWTEXT)
			colors.sidebarSel = sysColor(co.COLOR_HIGHLIGHT)
			colors.cardSel = sysColor(co.COLOR_HIGHLIGHT)
		}
	}
	if changed && uxFlushMenuThemes != 0 {
		syscall.SyscallN(uxFlushMenuThemes)
	}
	return changed
}

func setTheme(h win.HWND, name string) {
	var p *uint16
	if name != "" {
		p = utf16Ptr(name)
	}
	procSetWindowTheme.Call(uintptr(h), uintptr(unsafe.Pointer(p)), 0)
}

// allowDark lets a window use the dark variants of its theme (and of its
// menus and scrollbars), where Windows has the export for it.
func allowDark(h win.HWND) {
	if uxAllowDarkModeForWindow != 0 {
		syscall.SyscallN(uxAllowDarkModeForWindow, uintptr(h), boolArg(darkMode))
	}
}

func boolArg(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// themeFrame makes a window's title bar dark or light.
func themeFrame(h win.HWND) {
	v := uint32(boolArg(darkMode))
	allowDark(h)
	if r, _, _ := procDwmSetWindowAttr.Call(uintptr(h), 20, uintptr(unsafe.Pointer(&v)), 4); r != 0 { // DWMWA_USE_IMMERSIVE_DARK_MODE
		procDwmSetWindowAttr.Call(uintptr(h), 19, uintptr(unsafe.Pointer(&v)), 4) // before Windows 10 20H1
	}
}

// themeControl gives a control the look of the current mode.
func themeControl(h win.HWND) {
	cls, _ := h.GetClassName()
	name := ""
	switch cls {
	case "Button", "ScrollBar", "SysMonthCal32", "SysDateTimePick32":
		name = "DarkMode_Explorer"
	case "Edit", "ComboBox":
		name = "DarkMode_CFD"
	default:
		return
	}
	if !darkMode {
		name = "Explorer"
	}
	allowDark(h)
	setTheme(h, name)
	h.SendMessage(co.WM_THEMECHANGED, 0, 0)
}

// themeDialog themes a window and its controls.
func themeDialog(h win.HWND) {
	themeFrame(h)
	if darkMode || uxAllowDarkModeForWindow != 0 {
		for _, c := range h.EnumChildWindows() {
			themeControl(c)
		}
	}
	redraw(h)
}

func redraw(h win.HWND) {
	procRedrawWindow.Call(uintptr(h), 0, 0, 0x0001|0x0004|0x0080|0x0400) // RDW_INVALIDATE|RDW_ERASE|RDW_ALLCHILDREN|RDW_FRAME
}

// newModal is ui.NewModal in the current mode: dialog background, label
// and edit colours, and the dark control themes.
func newModal(parent ui.Parent, opts *ui.VarOptsModal) *ui.Modal {
	pal := colors
	opts.ClassBrush(win.HBRUSH(solidBrush(pal.dialog)))
	wnd := ui.NewModal(parent, opts)
	on := wnd.On()
	on.WmCtlColorStatic(func(p ui.WmCtlColor) win.HBRUSH {
		procSetTextColor.Call(uintptr(p.Hdc()), uintptr(pal.text))
		procSetBkColor.Call(uintptr(p.Hdc()), uintptr(pal.dialog))
		return win.HBRUSH(solidBrush(pal.dialog))
	})
	if darkMode {
		on.WmCtlColorEdit(func(p ui.WmCtlColor) win.HBRUSH {
			procSetTextColor.Call(uintptr(p.Hdc()), uintptr(pal.text))
			procSetBkColor.Call(uintptr(p.Hdc()), uintptr(pal.field))
			return win.HBRUSH(solidBrush(pal.field))
		})
		on.WmCtlColorListBox(func(p ui.WmCtlColor) win.HBRUSH {
			procSetTextColor.Call(uintptr(p.Hdc()), uintptr(pal.text))
			procSetBkColor.Call(uintptr(p.Hdc()), uintptr(pal.field))
			return win.HBRUSH(solidBrush(pal.field))
		})
		on.WmCtlColorBtn(func(p ui.WmCtlColor) win.HBRUSH {
			procSetBkColor.Call(uintptr(p.Hdc()), uintptr(pal.dialog))
			return win.HBRUSH(solidBrush(pal.dialog))
		})
	}
	on.Wm(co.WM_SHOWWINDOW, func(p ui.Wm) uintptr {
		if p.WParam != 0 {
			themeDialog(wnd.Hwnd())
		}
		return wnd.Hwnd().DefWindowProc(p.Msg, p.WParam, p.LParam)
	})
	return wnd
}

// closeModal closes a modal window.
func closeModal(wnd *ui.Modal) { wnd.Hwnd().SendMessage(co.WM_CLOSE, 0, 0) }
