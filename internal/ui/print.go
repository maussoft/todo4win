//go:build windows

package ui

// Print list and Email list, as in To Do. Printing shows the Print dialog
// and prints the list as text, with the steps and notes when the settings
// say so; e-mail opens a new message in the mail program, with the list in
// it.

import (
	"net/url"
	"strings"
	"syscall"
	"unsafe"

	"github.com/maussoft/todo4win/internal/store"
	"github.com/rodrigocfd/windigo/co"
)

// listText is the open list as text.
func (a *App) listText(details bool) string {
	return store.Text(a.viewName(), a.sections, a.today(), details)
}

// emailList opens a new e-mail with the list. A mailto link has a limit on
// its length, so a long list is cut short.
func (a *App) emailList() {
	body := a.listText(false)
	if len(body) > 1800 {
		body = body[:1800] + "\n..."
	}
	link := "mailto:?subject=" + url.PathEscape(a.viewName()) + "&body=" + url.PathEscape(strings.ReplaceAll(body, "\n", "\r\n"))
	shellOpen(a.wnd.Hwnd(), link)
}

// printDlg is PRINTDLGW.
type printDlg struct {
	size                               uint32
	owner                              uintptr
	devMode, devNames                  uintptr
	hdc                                uintptr
	flags                              uint32
	fromPage, toPage, minPage, maxPage uint16
	copies                             uint16
	instance                           uintptr
	custData                           uintptr
	printHook, setupHook               uintptr
	printTemplate, setupTemplate       uintptr
	printTemplateH, setupTemplateH     uintptr
}

// printList prints the open list.
func (a *App) printList() {
	pd := printDlg{owner: uintptr(a.wnd.Hwnd()), copies: 1,
		flags: 0x0100 | 0x0004 | 0x0008 | 0x00040000} // PD_RETURNDC | PD_NOSELECTION | PD_NOPAGENUMS | PD_USEDEVMODECOPIESANDCOLLATE
	pd.size = uint32(unsafe.Sizeof(pd))
	if r, _, _ := procPrintDlgW.Call(uintptr(unsafe.Pointer(&pd))); r == 0 || pd.hdc == 0 {
		return
	}
	defer procDeleteDC.Call(pd.hdc)
	if pd.devMode != 0 {
		defer procGlobalFree.Call(pd.devMode)
	}
	if pd.devNames != 0 {
		defer procGlobalFree.Call(pd.devNames)
	}
	hdc := pd.hdc
	restore := waitCursor()
	defer restore()

	dpiY, _, _ := procGetDeviceCaps.Call(hdc, 90) // LOGPIXELSY
	dpiX, _, _ := procGetDeviceCaps.Call(hdc, 88) // LOGPIXELSX
	pageW, _, _ := procGetDeviceCaps.Call(hdc, 8) // HORZRES
	pageH, _, _ := procGetDeviceCaps.Call(hdc, 10)
	marginX, marginY := int32(dpiX*3/4), int32(dpiY*3/4) // three quarters of an inch
	font := func(pt int, weight int32) uintptr {
		lf := logFont{Height: -int32(int(dpiY) * pt / 72), Weight: weight, CharSet: 1}
		lf.setFace("Segoe UI")
		return createFont(&lf)
	}
	title, body := font(16, 600), font(10, 400)
	defer deleteObject(title)
	defer deleteObject(body)

	doc := struct {
		size     int32
		name     *uint16
		output   *uint16
		datatype *uint16
		flags    uint32
	}{name: utf16Ptr(a.viewName())}
	doc.size = int32(unsafe.Sizeof(doc))
	if r, _, _ := procStartDocW.Call(hdc, uintptr(unsafe.Pointer(&doc))); int32(r) <= 0 {
		a.wnd.Hwnd().MessageBox("Cannot print.", appName, co.MB_ICONEXCLAMATION)
		return
	}
	lines := strings.Split(strings.TrimRight(a.listText(a.cfg.PrintDetails), "\n"), "\n")
	y := marginY
	var tm textMetric
	started := false
	page := func() {
		if started {
			procEndPage.Call(hdc)
		}
		procStartPage.Call(hdc)
		started = true
		y = marginY
	}
	page()
	for i, line := range lines {
		f := body
		if i == 0 {
			f = title
		}
		procSelectObject.Call(hdc, f)
		procGetTextMetricsW.Call(hdc, uintptr(unsafe.Pointer(&tm)))
		h := tm.Height + tm.ExternalLeading
		if y+h > int32(pageH)-marginY {
			page()
		}
		if line != "" {
			u, _ := syscall.UTF16FromString(line)
			rc := rect(marginX, y, int32(pageW)-2*marginX, h)
			procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u[0])), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), dtSingleLine|dtNoPrefix|dtEndEllipse)
		}
		y += h
		if i == 0 {
			y += h / 2
		}
	}
	procEndPage.Call(hdc)
	procEndDoc.Call(hdc)
}
