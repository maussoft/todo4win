//go:build windows

package ui

// Drawing: the fonts, the icons and a canvas that paints a control through
// a bitmap, so that nothing flickers. The icons are glyphs of the icon font
// of Windows (Segoe Fluent Icons on Windows 11, Segoe MDL2 Assets on
// Windows 10), which are the icons To Do has. Where neither exists (Wine)
// a plain character stands in.

import (
	"syscall"
	"unsafe"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// Icon glyphs of Segoe MDL2 Assets, which Segoe Fluent Icons has too.
const (
	icMenu       = '\uE700'
	icCheck      = '\uE73E'
	icStar       = '\uE734'
	icStarFill   = '\uE735'
	icSun        = '\uE706'
	icCalendar   = '\uE787'
	icHome       = '\uE80F'
	icList       = '\uEA37'
	icAdd        = '\uE710'
	icMore       = '\uE712'
	icSort       = '\uE8CB'
	icBulb       = '\uEA80'
	icSearch     = '\uE721'
	icSettings   = '\uE713'
	icDelete     = '\uE74D'
	icBell       = '\uEA8F'
	icRepeat     = '\uE8EE'
	icNote       = '\uE70B'
	icClose      = '\uE711'
	icRight      = '\uE76C'
	icDown       = '\uE70D'
	icUp         = '\uE70E'
	icRing       = '\uEA3A'
	icDone       = '\uEC61' // a filled circle with a check
	icRingCheck  = '\uE930' // a circle with a check
	icAll        = '\uE8A9' // the "View all" icon, for the All list
	icCompleted  = '\uE930'
	icGroup      = '\uF168' // a folder with lists (GroupList)
	icNewGroup   = '\uE8F4'
	icClosePane  = '\uE89F'
	icArrowUp    = '\uE74A'
	icArrowDown  = '\uE74B'
	icPlanned    = '\uE787'
	icPrint      = '\uE749'
	icMail       = '\uE715'
	icClock      = '\uE823'
	icDismiss    = '\uE894'
	icChevronL   = '\uE76B'
	icPeople     = '\uE716'
	icAttach     = '\uE723'
	icCircleFill = '\uEA3B'
	icTag        = '\uE8EC'
	icPerson     = '\uE77B'
)

// fallback is a character for a glyph where the icon font is missing.
var fallback = map[rune]string{
	icMenu: "≡", icCheck: "✓", icStar: "☆", icStarFill: "★", icSun: "☼", icCalendar: "▦",
	icHome: "⌂", icList: "≡", icAdd: "+", icMore: "…", icSort: "⇅", icBulb: "?", icSearch: "⌕",
	icSettings: "⚙", icDelete: "×", icBell: "♪", icRepeat: "↻", icNote: "¶", icClose: "×",
	icRight: "›", icDown: "⌄", icUp: "˄", icRing: "○", icDone: "●", icRingCheck: "◎", icAll: "∞",
	icGroup: "▤", icNewGroup: "▤", icClosePane: "»", icArrowUp: "↑", icArrowDown: "↓",
	icPrint: "⎙", icMail: "✉", icClock: "◷", icDismiss: "×", icChevronL: "‹", icPeople: "☺",
	icAttach: "⌀", icCircleFill: "●", icTag: "◈", icPerson: "☺",
}

// fonts are the fonts of the window, made for the current DPI.
type fontSet struct {
	normal, bold, small, title, titleSmall uintptr
	strike, smallBold                      uintptr
	detailTitle, detailStrike              uintptr
	detailH                                int32
	icons, iconsSmall, iconsBig            uintptr
	emoji                                  uintptr
	haveIcons                              bool
	lineH, smallH                          int32
}

var fonts fontSet

func makeFonts() {
	msg, _, _ := systemFonts()
	face := func(lf logFont, px int, weight int32, name string) uintptr {
		lf.Height = -int32(ui.DpiY(px))
		lf.Width = 0
		lf.Weight = weight
		lf.Italic = 0
		lf.Quality = 5 // CLEARTYPE_QUALITY
		if name != "" {
			lf.setFace(name)
			lf.CharSet = 1 // DEFAULT_CHARSET
		}
		return createFont(&lf)
	}
	for _, f := range []uintptr{fonts.normal, fonts.bold, fonts.small, fonts.title, fonts.titleSmall, fonts.icons, fonts.iconsSmall, fonts.iconsBig, fonts.strike, fonts.smallBold, fonts.detailTitle, fonts.detailStrike, fonts.emoji} {
		deleteObject(f)
	}
	text := "Segoe UI"
	if isWine() {
		text = "" // the message font of Wine
	}
	fonts.normal = face(msg, 14, 400, text)
	fonts.bold = face(msg, 14, 600, text)
	fonts.small = face(msg, 12, 400, text)
	fonts.title = face(msg, 24, 600, text)
	fonts.smallBold = face(msg, 12, 600, text)
	st := msg
	st.StrikeOut = 1
	fonts.strike = face(st, 14, 400, text)
	fonts.detailTitle = face(msg, 18, 600, text)
	fonts.detailStrike = face(st, 18, 600, text)
	fonts.titleSmall = face(msg, 14, 400, text)
	fonts.emoji = face(msg, 20, 400, text) // the face of the sidebar, so an emoji looks as it will there
	iconFace := ""
	for _, name := range []string{"Segoe Fluent Icons", "Segoe MDL2 Assets"} {
		if fontExists(name) {
			iconFace = name
			break
		}
	}
	fonts.haveIcons = iconFace != ""
	if !fonts.haveIcons {
		iconFace = "Segoe UI Symbol"
		if isWine() {
			iconFace = "DejaVu Sans" // the fonts of Linux, when they are there
		}
	}
	fonts.icons = face(msg, 16, 400, iconFace)
	fonts.iconsSmall = face(msg, 12, 400, iconFace)
	fonts.iconsBig = face(msg, 20, 400, iconFace)

	hdc, _, _ := procCreateCompatibleDC.Call(0)
	defer procDeleteDC.Call(hdc)
	var tm textMetric
	procSelectObject.Call(hdc, fonts.normal)
	procGetTextMetricsW.Call(hdc, uintptr(unsafe.Pointer(&tm)))
	fonts.lineH = tm.Height
	procSelectObject.Call(hdc, fonts.small)
	procGetTextMetricsW.Call(hdc, uintptr(unsafe.Pointer(&tm)))
	fonts.smallH = tm.Height
	procSelectObject.Call(hdc, fonts.detailTitle)
	procGetTextMetricsW.Call(hdc, uintptr(unsafe.Pointer(&tm)))
	fonts.detailH = tm.Height
}

// fontExists tells whether Windows has a font, by asking which face it
// picked for one by that name.
func fontExists(name string) bool {
	lf := logFont{Height: -16, CharSet: 1}
	lf.setFace(name)
	f := createFont(&lf)
	defer deleteObject(f)
	hdc, _, _ := procCreateCompatibleDC.Call(0)
	defer procDeleteDC.Call(hdc)
	procSelectObject.Call(hdc, f)
	var buf [64]uint16
	procGetTextFaceW.Call(hdc, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	return syscall.UTF16ToString(buf[:]) == name
}

// canvas draws on a bitmap of the size of a control, which end copies to
// the screen.
type canvas struct {
	hdc    uintptr
	screen uintptr
	bmp    uintptr
	old    uintptr
	w, h   int32
	ps     win.PAINTSTRUCT
	hwnd   win.HWND
}

// beginPaint starts painting a control from its WM_PAINT; nil when there
// is nothing to paint.
func beginPaint(h win.HWND) *canvas {
	c := &canvas{hwnd: h}
	hdc, err := h.BeginPaint(&c.ps)
	if err != nil {
		return nil
	}
	c.screen = uintptr(hdc)
	rc, _ := h.GetClientRect()
	c.w, c.h = max(rc.Right, 1), max(rc.Bottom, 1)
	c.hdc, _, _ = procCreateCompatibleDC.Call(c.screen)
	c.bmp, _, _ = procCreateCompatibleBitmap.Call(c.screen, uintptr(c.w), uintptr(c.h))
	c.old, _, _ = procSelectObject.Call(c.hdc, c.bmp)
	procSetBkMode.Call(c.hdc, 1) // TRANSPARENT
	return c
}

func (c *canvas) end() {
	procBitBlt.Call(c.screen, 0, 0, uintptr(c.w), uintptr(c.h), c.hdc, 0, 0, srcCopy)
	procSelectObject.Call(c.hdc, c.old)
	procDeleteObject.Call(c.bmp)
	procDeleteDC.Call(c.hdc)
	c.hwnd.EndPaint(&c.ps)
}

func rect(x, y, w, h int32) win.RECT { return win.RECT{Left: x, Top: y, Right: x + w, Bottom: y + h} }

func (c *canvas) fill(rc win.RECT, color uint32) { fillRect(c.hdc, &rc, color) }

// round fills a rectangle with round corners.
func (c *canvas) round(rc win.RECT, radius int32, color uint32) {
	pen, _, _ := procCreatePen.Call(0, 1, uintptr(color))
	oldPen, _, _ := procSelectObject.Call(c.hdc, pen)
	oldBrush, _, _ := procSelectObject.Call(c.hdc, solidBrush(color))
	procRoundRect.Call(c.hdc, uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right), uintptr(rc.Bottom), uintptr(2*radius), uintptr(2*radius))
	procSelectObject.Call(c.hdc, oldBrush)
	procSelectObject.Call(c.hdc, oldPen)
	procDeleteObject.Call(pen)
}

// hline draws a line of one pixel.
func (c *canvas) hline(x1, x2, y int32, color uint32) {
	c.fill(win.RECT{Left: x1, Right: x2, Top: y, Bottom: y + 1}, color)
}

// Text flags of DrawText.
const (
	dtLeft       = 0x0000
	dtCenter     = 0x0001
	dtRight      = 0x0002
	dtVCenter    = 0x0004
	dtWordBreak  = 0x0010
	dtSingleLine = 0x0020
	dtNoPrefix   = 0x0800
	dtEndEllipse = 0x8000
	dtCalcRect   = 0x0400
)

// text draws a line of text in a rectangle, vertically centred and cut off
// with an ellipsis.
func (c *canvas) text(s string, rc win.RECT, font uintptr, color uint32, flags uintptr) {
	if s == "" {
		return
	}
	old, _, _ := procSelectObject.Call(c.hdc, font)
	procSetTextColor.Call(c.hdc, uintptr(color))
	u, _ := syscall.UTF16FromString(s)
	procDrawTextW.Call(c.hdc, uintptr(unsafe.Pointer(&u[0])), ^uintptr(0), uintptr(unsafe.Pointer(&rc)),
		flags|dtSingleLine|dtVCenter|dtNoPrefix|dtEndEllipse)
	procSelectObject.Call(c.hdc, old)
}

// width returns the width of a text.
func (c *canvas) width(s string, font uintptr) int32 {
	old, _, _ := procSelectObject.Call(c.hdc, font)
	w := textWidth(c.hdc, s)
	procSelectObject.Call(c.hdc, old)
	return w
}

// icon draws a glyph centred in a rectangle.
func (c *canvas) icon(g rune, rc win.RECT, font uintptr, color uint32) {
	s := string(g)
	if !fonts.haveIcons {
		s = fallback[g]
	}
	old, _, _ := procSelectObject.Call(c.hdc, font)
	procSetTextColor.Call(c.hdc, uintptr(color))
	u, _ := syscall.UTF16FromString(s)
	procDrawTextW.Call(c.hdc, uintptr(unsafe.Pointer(&u[0])), ^uintptr(0), uintptr(unsafe.Pointer(&rc)),
		dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
	procSelectObject.Call(c.hdc, old)
}

// checkCircle draws the round check box of a task or a step: a ring, with
// a check in it under the mouse, or filled with a check when done.
func (c *canvas) checkCircle(rc win.RECT, done, hot bool, color uint32, font uintptr) {
	switch {
	case done:
		c.icon(icDone, rc, font, color)
	case hot:
		c.icon(icRingCheck, rc, font, color)
	default:
		c.icon(icRing, rc, font, color)
	}
}

// ---- mouse tracking ----

// trackLeave asks for WM_MOUSELEAVE.
func trackLeave(h win.HWND) {
	tme := struct {
		size, flags uint32
		hwnd        uintptr
		hover       uint32
	}{flags: 0x00000002, hwnd: uintptr(h)} // TME_LEAVE
	tme.size = uint32(unsafe.Sizeof(tme))
	procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
}

// ---- edit boxes ----

// editHook is called for the messages of an edit box before the box; it
// returns true when it handled one.
type editHook func(msg co.WM, wp, lp uintptr) (uintptr, bool)

var (
	editHooks     = map[win.HWND]editHook{}
	editSubclassF = syscall.NewCallback(editSubclassProc)
)

func editSubclassProc(hwnd, msg, wParam, lParam, id, ref uintptr) uintptr {
	if h := editHooks[win.HWND(hwnd)]; h != nil {
		if r, ok := h(co.WM(msg), wParam, lParam); ok {
			return r
		}
	}
	if co.WM(msg) == co.WM_NCDESTROY {
		delete(editHooks, win.HWND(hwnd))
	}
	r, _, _ := procDefSubclassProc.Call(hwnd, msg, wParam, lParam)
	return r
}

// hookEdit sends the messages of an edit box to h first.
func hookEdit(e win.HWND, h editHook) {
	editHooks[e] = h
	procSetWindowSubclass.Call(uintptr(e), editSubclassF, 0x7464, 0)
}

// keyHook is an editHook for Enter and Esc, and Tab and Shift+Tab, which
// an edit box otherwise ignores or beeps at.
func keyHook(enter, esc func(), tab func(back bool)) editHook {
	return func(msg co.WM, wp, lp uintptr) (uintptr, bool) {
		switch msg {
		case co.WM_GETDLGCODE:
			return 0x0004 | 0x0001 | 0x0080 | 0x0002, true // DLGC_WANTALLKEYS|DLGC_WANTARROWS|DLGC_WANTCHARS|DLGC_WANTTAB
		case co.WM_KEYDOWN:
			switch co.VK(wp) {
			case co.VK_RETURN:
				if enter != nil && !keyDown(co.VK_SHIFT) {
					enter()
					return 0, true
				}
			case co.VK_ESCAPE:
				if esc != nil {
					esc()
					return 0, true
				}
			case co.VK_TAB:
				if tab != nil {
					tab(keyDown(co.VK_SHIFT))
					return 0, true
				}
			}
		case co.WM_CHAR:
			switch wp {
			case '\r':
				if enter != nil && !keyDown(co.VK_SHIFT) {
					return 0, true // no beep
				}
			case 0x1B, '\t':
				return 0, true
			case 0x7F: // Ctrl+Backspace would type a box
				return 0, true
			}
		}
		return 0, false
	}
}

// setCue sets the grey text an empty edit box shows.
func setCue(e win.HWND, s string) {
	e.SendMessage(0x1501, 1, win.LPARAM(unsafe.Pointer(utf16Ptr(s)))) // EM_SETCUEBANNER, also when focused
}

// newEdit makes a borderless edit box in a control.
func newEdit(parent ui.Parent, style co.ES) *ui.Edit {
	if style&co.ES_MULTILINE == 0 {
		style |= co.ES_AUTOHSCROLL
	}
	return ui.NewEdit(parent, ui.OptsEdit().
		Position(0, 0).Width(ui.DpiX(100)).Height(ui.DpiY(24)).
		CtrlStyle(style).
		WndStyle(co.WS_CHILD|co.WS_TABSTOP).
		WndExStyle(0))
}

// setFont sets the font of a control.
func setFont(h win.HWND, font uintptr) { h.SendMessage(co.WM_SETFONT, win.WPARAM(font), 1) }

// setMargins sets the left and right margins of an edit box.
func setMargins(e win.HWND, left, right int) {
	e.SendMessage(0x00D3, 0x0001|0x0002, win.LPARAM(uint32(left)|uint32(right)<<16)) // EM_SETMARGINS, EC_LEFTMARGIN|EC_RIGHTMARGIN
}

func move(h win.HWND, rc win.RECT) {
	h.SetWindowPos(0, win.POINT{X: rc.Left, Y: rc.Top}, win.SIZE{Cx: rc.Right - rc.Left, Cy: rc.Bottom - rc.Top},
		co.SWP_NOZORDER|co.SWP_NOACTIVATE)
}

func show(h win.HWND, visible bool) {
	if visible {
		h.ShowWindow(co.SW_SHOWNA)
	} else {
		h.ShowWindow(co.SW_HIDE)
	}
}

func visible(h win.HWND) bool {
	r, _, _ := procIsWindowVisible.Call(uintptr(h))
	return r != 0
}

func focused() win.HWND {
	r, _, _ := procGetFocus.Call()
	return win.HWND(r)
}

func invalidate(h win.HWND) { procInvalidateRect.Call(uintptr(h), 0, 0) }

// lineCount returns the number of lines of a multi-line edit box.
func lineCount(e win.HWND) int {
	n, _ := e.SendMessage(0x00BA, 0, 0) // EM_GETLINECOUNT
	return max(int(n), 1)
}

// inRect tells whether a point is in a rectangle.
func inRect(rc win.RECT, pt win.POINT) bool {
	return pt.X >= rc.Left && pt.X < rc.Right && pt.Y >= rc.Top && pt.Y < rc.Bottom
}

// popup shows a menu at a screen position and returns the chosen command,
// 0 for none.
func popup(m win.HMENU, owner win.HWND, pt win.POINT) uint16 {
	r, _, _ := procTrackPopupMenu.Call(uintptr(m), 0x0100|0x0002, uintptr(pt.X), uintptr(pt.Y), 0, uintptr(owner), 0) // TPM_RETURNCMD|TPM_RIGHTBUTTON
	return uint16(r)
}

// menuBuilder fills a popup menu.
type menuBuilder struct{ h win.HMENU }

func newMenu() *menuBuilder {
	m, _ := win.CreatePopupMenu()
	return &menuBuilder{m}
}

func (m *menuBuilder) item(id uint16, text string, enabled bool) *menuBuilder {
	flags := uintptr(mfString)
	if !enabled {
		flags |= mfGrayed
	}
	appendMenu(m.h, flags, uintptr(id), text)
	return m
}

func (m *menuBuilder) check(id uint16, text string, checked bool) *menuBuilder {
	flags := uintptr(mfString)
	if checked {
		flags |= mfChecked
	}
	appendMenu(m.h, flags, uintptr(id), text)
	return m
}

func (m *menuBuilder) sep() *menuBuilder {
	appendMenu(m.h, mfSeparator, 0, "")
	return m
}

func (m *menuBuilder) sub(text string, s *menuBuilder, enabled bool) *menuBuilder {
	flags := uintptr(mfPopup)
	if !enabled {
		flags |= mfGrayed
	}
	appendMenu(m.h, flags, uintptr(s.h), text)
	return m
}

// show shows the menu below or at a point and returns the command.
func (m *menuBuilder) show(owner win.HWND, pt win.POINT) uint16 {
	defer m.h.DestroyMenu()
	return popup(m.h, owner, pt)
}

// screenPt returns a point of a window on the screen.
func screenPt(h win.HWND, x, y int32) win.POINT {
	pt := win.POINT{X: x, Y: y}
	h.ClientToScreenPt(&pt)
	return pt
}

// cursorPos returns the mouse position on the screen.
func cursorPos() win.POINT {
	pt, _ := win.GetCursorPos()
	return pt
}

// dpi scales a length in pixels at 96 DPI.
func dpi(n int) int32 { return int32(ui.DpiX(n)) }

// ---- scrolling ----

var (
	procSetScrollInfo = user32.NewProc("SetScrollInfo")
	procGetScrollInfo = user32.NewProc("GetScrollInfo")
)

type scrollInfo struct {
	size, mask          uint32
	min, max, page, pos int32
	trackPos            int32
}

// scroller is the vertical scroll position of a control with WS_VSCROLL,
// in pixels.
type scroller struct {
	h       win.HWND
	pos     int32
	content int32 // height of everything
	page    int32 // height of the window
	onMove  func()
}

// set sets the content height and the page, and keeps the position in range.
func (s *scroller) set(content, page int32) {
	s.content, s.page = content, page
	s.pos = max(0, min(s.pos, content-page))
	si := scrollInfo{mask: 0x1 | 0x2 | 0x4, min: 0, max: max(content-1, 0), page: max(page, 0), pos: s.pos} // SIF_RANGE|SIF_PAGE|SIF_POS
	si.size = uint32(unsafe.Sizeof(si))
	procSetScrollInfo.Call(uintptr(s.h), 1, uintptr(unsafe.Pointer(&si)), 1) // SB_VERT
}

func (s *scroller) scrollTo(pos int32) {
	pos = max(0, min(pos, s.content-s.page))
	if pos == s.pos {
		return
	}
	s.pos = pos
	s.set(s.content, s.page)
	if s.onMove != nil {
		s.onMove()
	}
	invalidate(s.h)
}

// reveal scrolls so that y to y+h shows.
func (s *scroller) reveal(y, h int32) {
	switch {
	case y < s.pos:
		s.scrollTo(y)
	case y+h > s.pos+s.page:
		s.scrollTo(y + h - s.page)
	}
}

// vscroll handles WM_VSCROLL.
func (s *scroller) vscroll(p ui.WmScroll) {
	line := dpi(40)
	switch p.Request() {
	case co.SB_REQ_LINEUP:
		s.scrollTo(s.pos - line)
	case co.SB_REQ_LINEDOWN:
		s.scrollTo(s.pos + line)
	case co.SB_REQ_PAGEUP:
		s.scrollTo(s.pos - s.page)
	case co.SB_REQ_PAGEDOWN:
		s.scrollTo(s.pos + s.page)
	case co.SB_REQ_THUMBTRACK, co.SB_REQ_THUMBPOSITION:
		si := scrollInfo{mask: 0x10} // SIF_TRACKPOS
		si.size = uint32(unsafe.Sizeof(si))
		procGetScrollInfo.Call(uintptr(s.h), 1, uintptr(unsafe.Pointer(&si)))
		s.scrollTo(si.trackPos)
	case co.SB_REQ_TOP:
		s.scrollTo(0)
	case co.SB_REQ_BOTTOM:
		s.scrollTo(s.content)
	}
}

// wheel handles WM_MOUSEWHEEL.
func (s *scroller) wheel(wp uintptr) {
	delta := int32(int16(wp >> 16))
	s.scrollTo(s.pos - delta*dpi(48)/120)
}
