//go:build windows

package ui

// Categories and Assign to: the menus that pick them, the dialog of a new
// category, and the colour and the names they are shown with.

import (
	"strings"
	"time"

	"github.com/maussoft/todo4win/internal/store"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// categoryColors are the colours of store.CategoryColors, the same as the
// web client's: blue, green, orange, purple, red and yellow.
var categoryColors = []uint32{
	rgb(0x25, 0x64, 0xCF), rgb(0x49, 0x82, 0x05), rgb(0xCA, 0x50, 0x10),
	rgb(0x87, 0x64, 0xB8), rgb(0xD1, 0x34, 0x38), rgb(0xC1, 0x9C, 0x00),
}

// categoryColor is the colour a category is shown in, lighter in dark mode
// as the colours of the lists are.
func categoryColor(name string) uint32 {
	c := categoryColors[store.CategoryColor(name)]
	if darkMode {
		return mix(c, 0xFFFFFF, 35)
	}
	return c
}

// me is the address of the signed in account; empty without one.
func (a *App) me() string {
	if a.cfg.Account == nil {
		return ""
	}
	return a.cfg.Account.Email
}

// personName is how someone a task is assigned to is shown: "You", the
// owner's name, or the address.
func (a *App) personName(l *store.List, email string) string {
	switch {
	case strings.EqualFold(email, a.me()):
		return "You"
	case l != nil && l.Share != nil && strings.EqualFold(email, l.Share.Owner) && l.Share.OwnerName != "":
		return l.Share.OwnerName
	}
	return email
}

// canAssign tells whether a task is in a shared list, the only lists in
// which a task is assigned to someone.
func (a *App) canAssign(t *store.Task) bool {
	l := a.data.List(t.List)
	return l != nil && l.Shared()
}

// categoryItems adds the categories to a menu, ticked when the task has
// them, then "New category...". It returns the categories in their order.
func (a *App) categoryItems(m *menuBuilder, t *store.Task, first uint16) []string {
	cats := a.data.Categories()
	for i, c := range cats {
		m.check(first+uint16(i), c, t.HasCategory(c))
	}
	m.sep().item(first+uint16(len(cats)), "New category...", true)
	return cats
}

// pickCategory does what a category item of a menu says; it reports
// whether id was one.
func (a *App) pickCategory(t *store.Task, id uint16, cats []string, first uint16) bool {
	switch {
	case id >= first && int(id-first) < len(cats):
		a.toggleCategory(t, cats[id-first])
	case id == first+uint16(len(cats)):
		if name, ok := a.askText("New category", "Name", ""); ok {
			if !t.HasCategory(name) {
				a.toggleCategory(t, name)
			}
		}
	default:
		return false
	}
	return true
}

func (a *App) toggleCategory(t *store.Task, name string) {
	t.ToggleCategory(name)
	t.Modified = time.Now()
	a.changed()
}

// categoryMenu is the menu of "Pick a category" in the detail pane.
func (a *App) categoryMenu(t *store.Task, pt win.POINT) {
	m := newMenu()
	cats := a.categoryItems(m, t, 1)
	a.pickCategory(t, m.show(a.wnd.Hwnd(), pt), cats, 1)
}

// assignItems adds the members of the task's list to a menu, the one it is
// assigned to ticked, and "Remove assignment". It returns the members.
func (a *App) assignItems(m *menuBuilder, t *store.Task, first uint16) []string {
	l := a.data.List(t.List)
	if l == nil || l.Share == nil {
		return nil
	}
	members := l.Share.Members
	for i, e := range members {
		name := a.personName(l, e)
		if name != e {
			name += " (" + e + ")"
		}
		m.check(first+uint16(i), name, strings.EqualFold(e, t.Assignee))
	}
	if t.Assignee != "" {
		m.sep().item(first+uint16(len(members)), "Remove assignment", true)
	}
	return members
}

// pickAssignee does what an item of assignItems says; it reports whether
// id was one.
func (a *App) pickAssignee(t *store.Task, id uint16, members []string, first uint16) bool {
	switch {
	case id >= first && int(id-first) < len(members):
		a.assign(t, strings.ToLower(members[id-first]))
	case id == first+uint16(len(members)) && t.Assignee != "":
		a.assign(t, "")
	default:
		return false
	}
	return true
}

func (a *App) assign(t *store.Task, email string) {
	if t.Assignee == email {
		return
	}
	t.Assignee = email
	t.Modified = time.Now()
	a.changed()
}

// assignMenu is the menu of "Assign to" in the detail pane.
func (a *App) assignMenu(t *store.Task, pt win.POINT) {
	m := newMenu()
	members := a.assignItems(m, t, 1)
	a.pickAssignee(t, m.show(a.wnd.Hwnd(), pt), members, 1)
}

// askText asks for one line of text; ok is false when it is cancelled or
// left empty.
func (a *App) askText(title, label, text string) (string, bool) {
	const w = 360
	wnd := newModal(a.wnd, ui.OptsModal().Title(title).Size(ui.Dpi(w, 110)))
	ui.NewStatic(wnd, ui.OptsStatic().Text(label).Position(ui.Dpi(16, 17)).Size(ui.Dpi(60, 20)))
	edit := ui.NewEdit(wnd, ui.OptsEdit().Text(text).Position(ui.Dpi(80, 14)).Width(ui.DpiX(w-96)).
		CtrlStyle(co.ES_AUTOHSCROLL).WndExStyle(co.WS_EX_CLIENTEDGE))
	var got string
	okCancel(wnd, "OK", w, 62, func() { got = strings.TrimSpace(edit.Text()) })
	wnd.On().WmCreate(func(_ ui.WmCreate) int {
		edit.Hwnd().SetFocus()
		return 1
	})
	wnd.ShowModal()
	return got, got != ""
}
