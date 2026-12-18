//go:build windows

package ui

// Change icon: the dialog that picks the emoji at the start of a list name,
// drawn with the font of the sidebar so it looks as it will there.

import (
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// listEmojis are the emojis the dialog offers.
var listEmojis = []string{
	"📋", "📝", "✅", "⭐", "❤️", "🏠", "💼", "🛒",
	"🎯", "📚", "🎓", "💡", "🔧", "💰", "💳", "📅",
	"⏰", "🚗", "✈️", "🏖️", "🍔", "🍎", "☕", "🎁",
	"🎉", "🎵", "🎮", "📷", "🎨", "⚽", "🏃", "💪",
	"🐶", "🐱", "🌱", "🌳", "☀️", "🌙", "🔥", "💧",
	"⚡", "📦", "📞", "✉️", "🔒", "📁", "👶", "👥",
}

// withEmoji returns a list name with another emoji at its start; an empty
// emoji takes it away.
func withEmoji(name, emoji string) string {
	cur, rest := splitEmoji(name)
	if cur != "" && rest == name { // only an emoji
		rest = ""
	}
	switch {
	case emoji == "":
		return rest
	case rest == "":
		return emoji
	}
	return emoji + " " + rest
}

// changeIcon asks for the emoji of a list and puts it in its name.
func (a *App) changeIcon(id string) {
	l := a.data.List(id)
	if l == nil || !l.Mine() {
		return
	}
	cur, rest := splitEmoji(l.Name)
	const cols, size, gap, margin = 8, 40, 4, 16
	rows := (len(listEmojis) + cols - 1) / cols
	w := 2*margin + cols*size + (cols-1)*gap
	gridH := rows*size + (rows-1)*gap
	wnd := newModal(a.wnd, ui.OptsModal().Title("Change icon").Size(ui.Dpi(w, gridH+100)))
	picked, ok := "", false
	var btns []*ui.Button
	var focus *ui.Button
	for i, e := range listEmojis {
		x := margin + (i%cols)*(size+gap)
		y := margin + (i/cols)*(size+gap)
		b := ui.NewButton(wnd, ui.OptsButton().Text(e).Position(ui.Dpi(x, y)).
			Width(ui.DpiX(size)).Height(ui.DpiY(size)))
		b.On().BnClicked(func() {
			picked, ok = e, true
			closeModal(wnd)
		})
		btns = append(btns, b)
		if e == cur {
			focus = b
		}
	}
	y := margin + gridH + 16
	bw := 84
	none := ui.NewButton(wnd, ui.OptsButton().Text("No icon").Position(ui.Dpi(margin, y)).Width(ui.DpiX(bw)))
	none.On().BnClicked(func() {
		picked, ok = "", true
		closeModal(wnd)
	})
	cancel := ui.NewButton(wnd, ui.OptsButton().Text("Cancel").Position(ui.Dpi(w-bw-margin, y)).Width(ui.DpiX(bw)).
		CtrlId(uint16(co.ID_CANCEL)))
	cancel.On().BnClicked(func() { closeModal(wnd) })
	h := y + 44
	wnd.On().WmCreate(func(_ ui.WmCreate) int {
		for _, b := range btns {
			setFont(b.Hwnd(), fonts.emoji)
		}
		if cur == "" || rest == l.Name { // nothing to take away
			none.Hwnd().EnableWindow(false)
		}
		frame := win.RECT{Right: dpi(w), Bottom: int32(ui.DpiY(h))}
		style, _ := wnd.Hwnd().GetWindowLongPtr(co.GWLP_STYLE)
		win.AdjustWindowRectEx(&frame, co.WS(style), false, 0)
		wnd.Hwnd().SetWindowPos(0, win.POINT{}, win.SIZE{Cx: frame.Right - frame.Left, Cy: frame.Bottom - frame.Top}, co.SWP_NOMOVE|co.SWP_NOZORDER)
		if focus != nil {
			focus.Hwnd().SetFocus()
			return 0
		}
		return 1
	})
	wnd.ShowModal()
	if !ok {
		return
	}
	if name := withEmoji(l.Name, picked); name != l.Name {
		a.data.RenameList(id, name)
		a.changed()
	}
}
