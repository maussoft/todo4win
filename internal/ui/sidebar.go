//go:build windows

package ui

// The sidebar: the menu and settings buttons, the search box, the smart
// lists and the lists and groups of the user, which scroll, and "New list"
// with the button for a new group at the bottom.

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/maussoft/todo4win/internal/store"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

const (
	sideTop    = 48 // the row with the menu and settings buttons
	searchH    = 36
	sideBottom = 52 // "New list"
	itemH      = 36
)

// Sidebar is the frame of the sidebar; list is what scrolls in it.
type Sidebar struct {
	a      *App
	ctl    *ui.Control
	search *ui.Edit
	list   *SideList

	menuRc, gearRc, searchRc, newRc, groupRc win.RECT
	hot                                      int // 0 none, 1 menu, 2 gear, 3 new list, 4 new group
}

func newSidebar(a *App, parent ui.Parent) *Sidebar {
	s := &Sidebar{a: a}
	s.ctl = ui.NewControl(parent, ui.OptsControl().
		ClassName("todo4win.sidebar").
		ClassBrush(0).
		ExStyle(0).
		Style(co.WS_CHILD|co.WS_VISIBLE|co.WS_CLIPCHILDREN|co.WS_CLIPSIBLINGS))
	s.search = newEdit(s.ctl, 0)
	s.list = newSideList(a, s.ctl)
	s.events()
	return s
}

func (s *Sidebar) events() {
	on := s.ctl.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		e := s.search.Hwnd()
		setFont(e, fonts.normal)
		setMargins(e, 0, 0)
		setCue(e, "Search")
		show(e, true)
		hookEdit(e, keyHook(nil, func() {
			s.search.SetText("")
			s.a.tasks.rows.ctl.Hwnd().SetFocus()
		}, nil))
		return 0
	})
	s.search.On().EnChange(func() { s.a.setSearch(strings.TrimSpace(s.search.Text())) })
	s.search.On().EnSetFocus(func() { invalidate(s.ctl.Hwnd()) })
	s.search.On().EnKillFocus(func() { invalidate(s.ctl.Hwnd()) })
	on.WmSize(func(_ ui.WmSize) { s.layout() })
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(s.paint)
	on.WmCtlColorEdit(func(p ui.WmCtlColor) win.HBRUSH {
		procSetTextColor.Call(uintptr(p.Hdc()), uintptr(colors.text))
		procSetBkColor.Call(uintptr(p.Hdc()), uintptr(colors.card))
		return win.HBRUSH(solidBrush(colors.card))
	})
	on.WmMouseMove(func(p ui.WmMouse) {
		trackLeave(s.ctl.Hwnd())
		hot := 0
		for i, rc := range []win.RECT{s.menuRc, s.gearRc, s.newRc, s.groupRc} {
			if inRect(rc, p.Pos()) {
				hot = i + 1
			}
		}
		if hot != s.hot {
			s.hot = hot
			invalidate(s.ctl.Hwnd())
		}
	})
	on.WmMouseLeave(func() {
		s.hot = 0
		invalidate(s.ctl.Hwnd())
	})
	on.WmLButtonDown(func(p ui.WmMouse) {
		pt := p.Pos()
		switch {
		case inRect(s.menuRc, pt):
			s.a.toggleSidebar()
		case inRect(s.gearRc, pt):
			s.a.settingsMenu(screenPt(s.ctl.Hwnd(), s.gearRc.Left, s.gearRc.Bottom))
		case inRect(s.searchRc, pt):
			s.search.Hwnd().SetFocus()
		case inRect(s.groupRc, pt):
			s.a.newGroup()
		case inRect(s.newRc, pt):
			s.a.newList()
		}
	})
}

func (s *Sidebar) layout() {
	rc, _ := s.ctl.Hwnd().GetClientRect()
	s.menuRc = rect(dpi(8), dpi(8), dpi(36), dpi(36))
	s.gearRc = rect(rc.Right-dpi(44), dpi(8), dpi(36), dpi(36))
	s.searchRc = win.RECT{Left: dpi(12), Top: dpi(sideTop), Right: rc.Right - dpi(12), Bottom: dpi(sideTop + searchH)}
	move(s.search.Hwnd(), win.RECT{Left: s.searchRc.Left + dpi(36), Top: s.searchRc.Top + (dpi(searchH)-fonts.lineH-dpi(2))/2,
		Right: s.searchRc.Right - dpi(8), Bottom: s.searchRc.Top + (dpi(searchH)+fonts.lineH+dpi(2))/2})
	bottom := rc.Bottom - dpi(sideBottom)
	s.newRc = win.RECT{Left: 0, Top: bottom, Right: rc.Right - dpi(52), Bottom: rc.Bottom}
	s.groupRc = win.RECT{Left: rc.Right - dpi(52), Top: bottom, Right: rc.Right, Bottom: rc.Bottom}
	top := s.searchRc.Bottom + dpi(8)
	move(s.list.ctl.Hwnd(), win.RECT{Left: 0, Top: top, Right: rc.Right, Bottom: max(bottom, top)})
	invalidate(s.ctl.Hwnd())
}

func (s *Sidebar) paint() {
	c := beginPaint(s.ctl.Hwnd())
	if c == nil {
		return
	}
	defer c.end()
	c.fill(rect(0, 0, c.w, c.h), colors.sidebar)
	hot := func(i int, rc win.RECT) {
		if s.hot == i {
			c.round(rc, dpi(4), colors.sidebarHot)
		}
	}
	hot(1, s.menuRc)
	c.icon(icMenu, s.menuRc, fonts.icons, colors.text)
	hot(2, s.gearRc)
	c.icon(icSettings, s.gearRc, fonts.icons, colors.text)

	c.round(s.searchRc, dpi(4), colors.card)
	if focused() == s.search.Hwnd() {
		c.fill(win.RECT{Left: s.searchRc.Left + dpi(2), Right: s.searchRc.Right - dpi(2), Top: s.searchRc.Bottom - dpi(2), Bottom: s.searchRc.Bottom}, colors.accent)
	}
	c.icon(icSearch, rect(s.searchRc.Left+dpi(4), s.searchRc.Top, dpi(32), dpi(searchH)), fonts.iconsSmall, colors.textDim)

	c.hline(dpi(12), c.w-dpi(12), s.newRc.Top, colors.line)
	hot(3, s.newRc)
	hot(4, s.groupRc)
	c.icon(icAdd, rect(dpi(12), s.newRc.Top, dpi(32), dpi(sideBottom)), fonts.icons, colors.accent)
	c.text("New list", win.RECT{Left: dpi(52), Top: s.newRc.Top, Right: s.newRc.Right, Bottom: s.newRc.Bottom}, fonts.normal, colors.accent, 0)
	c.icon(icNewGroup, s.groupRc, fonts.icons, colors.text)
}

// refresh shows the lists again.
func (s *Sidebar) refresh() { s.list.refresh() }

// dropTargetAt marks the list under a screen point as where a dragged task
// would go; it tells whether there is one.
func (s *Sidebar) dropTargetAt(screen win.POINT, task bool) bool {
	i := s.list.taskDropAt(screen)
	s.setDropHot(i)
	return i >= 0
}

// dropTarget returns the ID of the list under a screen point that takes a
// dragged task, empty for none.
func (s *Sidebar) dropTarget(screen win.POINT) string {
	i := s.list.taskDropAt(screen)
	s.setDropHot(-1)
	if i < 0 {
		return ""
	}
	return s.list.items[i].id
}

func (s *Sidebar) setDropHot(i int) {
	if s.list.dropHot != i {
		s.list.dropHot = i
		invalidate(s.list.ctl.Hwnd())
	}
}

// ---- the lists ----

type itemKind int

const (
	kSmart itemKind = iota
	kList
	kGroup
	kSep
)

type sideItem struct {
	kind   itemKind
	id     string
	group  string // the group a list is in
	name   string
	glyph  rune
	emoji  string
	count  int
	indent bool
	y, h   int32
}

// SideList is the scrolling part of the sidebar.
type SideList struct {
	a       *App
	ctl     *ui.Control
	edit    *ui.Edit // renames a list or a group
	editing string   // ID of what is renamed
	scroll  scroller
	items   []sideItem

	hot     int
	dropHot int // list a dragged task is over
	pressed int
	press   win.POINT
	drag    bool
	// Where a dragged list or group goes: into group (empty for the top
	// level), before item ID (empty for last).
	dropGroup, dropBefore string
	dropLine              int32 // y of the line that shows it, -1 for none
	dropInto              int   // group item the list goes into, -1 for none
}

func newSideList(a *App, parent ui.Parent) *SideList {
	l := &SideList{a: a, hot: -1, dropHot: -1, pressed: -1, dropInto: -1, dropLine: -1}
	l.ctl = ui.NewControl(parent, ui.OptsControl().
		ClassName("todo4win.lists").
		ClassBrush(0).
		ExStyle(0).
		Style(co.WS_CHILD|co.WS_VISIBLE|co.WS_VSCROLL|co.WS_CLIPCHILDREN|co.WS_TABSTOP))
	l.edit = newEdit(l.ctl, 0)
	l.scroll.onMove = func() { l.hot = -1; l.endRename(true) }
	l.events()
	return l
}

func (l *SideList) events() {
	on := l.ctl.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		l.scroll.h = l.ctl.Hwnd()
		setFont(l.edit.Hwnd(), fonts.normal)
		hookEdit(l.edit.Hwnd(), keyHook(func() { l.endRename(true) }, func() { l.endRename(false) }, nil))
		return 0
	})
	l.edit.On().EnKillFocus(func() { l.endRename(true) })
	on.WmSize(func(_ ui.WmSize) { l.refresh() })
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(l.paint)
	on.WmVScroll(l.scroll.vscroll)
	on.Wm(wmMouseWheel, func(p ui.Wm) uintptr {
		l.scroll.wheel(uintptr(p.WParam))
		return 0
	})
	on.WmCtlColorEdit(func(p ui.WmCtlColor) win.HBRUSH {
		procSetTextColor.Call(uintptr(p.Hdc()), uintptr(colors.text))
		procSetBkColor.Call(uintptr(p.Hdc()), uintptr(colors.card))
		return win.HBRUSH(solidBrush(colors.card))
	})
	on.WmMouseMove(func(p ui.WmMouse) {
		trackLeave(l.ctl.Hwnd())
		pt := p.Pos()
		if l.pressed >= 0 && p.IsLeftBtn() {
			it := l.items[l.pressed]
			if !l.drag && (it.kind == kList || it.kind == kGroup) && (abs(pt.X-l.press.X) > dpi(5) || abs(pt.Y-l.press.Y) > dpi(5)) {
				l.drag = true
				procSetCapture.Call(uintptr(l.ctl.Hwnd()))
			}
			if l.drag {
				l.dragMove(pt)
				return
			}
		}
		if i := l.hit(pt); i != l.hot {
			l.hot = i
			invalidate(l.ctl.Hwnd())
		}
	})
	on.WmMouseLeave(func() {
		if l.hot != -1 {
			l.hot = -1
			invalidate(l.ctl.Hwnd())
		}
	})
	on.WmLButtonDown(func(p ui.WmMouse) {
		l.endRename(true)
		i := l.hit(p.Pos())
		l.pressed, l.press = i, p.Pos()
		if i < 0 {
			return
		}
		it := l.items[i]
		switch it.kind {
		case kGroup:
			if g := l.a.data.Group(it.id); g != nil {
				g.Collapsed = !g.Collapsed
				l.a.changed()
			}
		case kSmart, kList:
			l.a.selectList(it.id)
		}
	})
	on.WmLButtonUp(func(p ui.WmMouse) {
		if l.drag {
			l.drop()
		}
		l.pressed = -1
	})
	on.WmCaptureChanged(func(_ ui.WmCaptureChanged) {
		if l.drag {
			l.drag = false
			l.dropLine, l.dropInto = -1, -1
			invalidate(l.ctl.Hwnd())
		}
	})
	on.WmLButtonDblClk(func(p ui.WmMouse) {
		if i := l.hit(p.Pos()); i >= 0 && (l.items[i].kind == kList || l.items[i].kind == kGroup) {
			l.startRename(l.items[i].id)
		}
	})
	on.WmContextMenu(func(p ui.WmContextMenu) {
		pt := p.CursorPos()
		cp := pt
		l.ctl.Hwnd().ScreenToClientPt(&cp)
		i := l.hit(cp)
		if i < 0 {
			return
		}
		it := l.items[i]
		switch it.kind {
		case kList, kSmart:
			l.a.selectList(it.id)
			l.a.listMenu(pt)
		case kGroup:
			l.a.groupMenu(it.id, pt)
		}
	})
}

// refresh builds the items again.
func (l *SideList) refresh() {
	a := l.a
	d := a.data
	o := a.opts()
	cfg := a.cfg
	l.items = l.items[:0]
	y := int32(0)
	addItem := func(it sideItem) {
		it.y = y
		it.h = dpi(itemH)
		if it.kind == kSep {
			it.h = dpi(13)
		}
		y += it.h
		l.items = append(l.items, it)
	}
	smart := []struct {
		id    string
		glyph rune
		show  bool
	}{
		{store.MyDayID, icSun, true},
		{store.ImportantID, icStar, cfg.ShowImportant},
		{store.PlannedID, icPlanned, cfg.ShowPlanned},
		{store.AssignedID, icPerson, cfg.ShowAssigned && l.a.me() != ""},
		{store.AllID, icAll, cfg.ShowAll},
		{store.CompletedID, icCompleted, cfg.ShowCompleted},
	}
	for _, s := range smart {
		n := d.Count(s.id, o)
		if s.id == store.CompletedID {
			n = 0
			for _, t := range d.Tasks {
				if t.Done {
					n++
				}
			}
		}
		if !s.show || (cfg.AutoHideEmpty && n == 0 && s.id != store.MyDayID && s.id != a.sel) {
			continue
		}
		if s.id == store.CompletedID {
			n = 0 // no count next to Completed
		}
		addItem(sideItem{kind: kSmart, id: s.id, name: store.SmartName(s.id), glyph: s.glyph, count: n})
	}
	addItem(sideItem{kind: kList, id: store.TasksID, name: "Tasks", glyph: icHome, count: d.Count(store.TasksID, o)})
	if len(d.Order) > 0 {
		addItem(sideItem{kind: kSep})
	}
	list := func(lst *store.List, group string) {
		emoji, name := splitEmoji(lst.Name)
		glyph := icList
		if lst.Shared() {
			glyph = icPeople // as To Do shows a shared list
		}
		addItem(sideItem{kind: kList, id: lst.ID, group: group, name: name, emoji: emoji, glyph: glyph,
			count: d.Count(lst.ID, o), indent: group != ""})
	}
	for _, id := range d.Order {
		if lst := d.List(id); lst != nil {
			list(lst, "")
		} else if g := d.Group(id); g != nil {
			addItem(sideItem{kind: kGroup, id: g.ID, name: g.Name, glyph: icGroup})
			if !g.Collapsed {
				for _, lid := range g.Lists {
					if lst := d.List(lid); lst != nil {
						list(lst, g.ID)
					}
				}
			}
		}
	}
	rc, _ := l.ctl.Hwnd().GetClientRect()
	l.scroll.set(y+dpi(8), rc.Bottom)
	if l.hot >= len(l.items) {
		l.hot = -1
	}
	invalidate(l.ctl.Hwnd())
}

// splitEmoji takes an emoji at the start of a list name, which To Do shows
// as the icon of the list.
func splitEmoji(name string) (string, string) {
	i := 0
	for i < len(name) {
		r, n := utf8.DecodeRuneInString(name[i:])
		emojiPart := r >= 0x2190 && !unicode.IsLetter(r) && !unicode.IsDigit(r) || r == 0x200D || r == 0xFE0F || (r >= 0x1F3FB && r <= 0x1F3FF)
		if !emojiPart {
			break
		}
		i += n
	}
	if i == 0 {
		return "", name
	}
	rest := strings.TrimSpace(name[i:])
	if rest == "" {
		return name[:i], name
	}
	return name[:i], rest
}

func (l *SideList) hit(pt win.POINT) int {
	y := pt.Y + l.scroll.pos
	for i, it := range l.items {
		if it.kind != kSep && y >= it.y && y < it.y+it.h {
			return i
		}
	}
	return -1
}

func (l *SideList) paint() {
	c := beginPaint(l.ctl.Hwnd())
	if c == nil {
		return
	}
	defer c.end()
	a := l.a
	c.fill(rect(0, 0, c.w, c.h), colors.sidebar)
	for i, it := range l.items {
		y := it.y - l.scroll.pos
		if y+it.h < 0 || y > c.h {
			continue
		}
		if it.kind == kSep {
			c.hline(dpi(16), c.w-dpi(16), y+it.h/2, colors.line)
			continue
		}
		rc := win.RECT{Left: dpi(4), Top: y, Right: c.w - dpi(4), Bottom: y + it.h}
		selected := it.id == a.sel && a.search == "" && it.kind != kGroup
		switch {
		case i == l.dropHot || i == l.dropInto:
			c.round(rc, dpi(4), mix(colors.sidebarSel, colors.accent, 25))
		case selected:
			c.round(rc, dpi(4), colors.sidebarSel)
		case i == l.hot && !l.drag:
			c.round(rc, dpi(4), colors.sidebarHot)
		}
		if selected {
			c.fill(rect(rc.Left, y+dpi(10), dpi(3), it.h-dpi(20)), colors.accent)
		}
		x := dpi(12)
		if it.indent {
			x += dpi(20)
		}
		iconColor := colors.text
		switch it.id {
		case store.MyDayID, store.ImportantID, store.PlannedID, store.AssignedID, store.AllID, store.CompletedID, store.TasksID:
			iconColor = l.a.accentOf(l.a.data.ViewOf(it.id).Theme)
		default:
			if it.kind == kList {
				iconColor = l.a.accentOf(l.a.data.ViewOf(it.id).Theme)
			}
		}
		if it.kind == kGroup {
			g := l.a.data.Group(it.id)
			ch := icDown
			if g != nil && g.Collapsed {
				ch = icRight
			}
			c.icon(it.glyph, rect(x, y, dpi(28), it.h), fonts.icons, colors.text)
			c.icon(ch, rect(c.w-dpi(36), y, dpi(24), it.h), fonts.iconsSmall, colors.textDim)
		} else if it.emoji != "" {
			c.text(it.emoji, rect(x, y, dpi(28), it.h), fonts.normal, colors.text, dtCenter)
		} else {
			c.icon(it.glyph, rect(x, y, dpi(28), it.h), fonts.icons, iconColor)
		}
		right := c.w - dpi(12)
		if it.count > 0 {
			s := strconv.Itoa(it.count)
			w := c.width(s, fonts.small)
			c.text(s, rect(right-w, y, w, it.h), fonts.small, colors.textDim, 0)
			right -= w + dpi(8)
		}
		if it.kind == kGroup {
			right = c.w - dpi(40)
		}
		font := fonts.normal
		if selected || it.kind == kGroup {
			font = fonts.bold
		}
		if l.editing != it.id {
			c.text(it.name, win.RECT{Left: x + dpi(36), Top: y, Right: right, Bottom: y + it.h}, font, colors.text, 0)
		}
	}
	if l.drag && l.dropLine >= 0 {
		c.fill(rect(dpi(12), l.dropLine-l.scroll.pos-dpi(1), c.w-dpi(24), dpi(2)), colors.accent)
	}
}

// ---- renaming ----

// startRename puts the edit box on a list or a group.
func (l *SideList) startRename(id string) {
	for _, it := range l.items {
		if it.id != id || (it.kind != kList && it.kind != kGroup) || id == store.TasksID {
			continue
		}
		if lst := l.a.data.List(id); lst != nil && !lst.Mine() {
			return // only its owner renames a shared list
		}
		l.scroll.reveal(it.y, it.h)
		x := dpi(48)
		if it.indent {
			x += dpi(20)
		}
		y := it.y - l.scroll.pos
		rc, _ := l.ctl.Hwnd().GetClientRect()
		move(l.edit.Hwnd(), win.RECT{Left: x, Top: y + (it.h-fonts.lineH-dpi(4))/2, Right: rc.Right - dpi(12), Bottom: y + (it.h+fonts.lineH+dpi(4))/2})
		name := it.name
		if lst := l.a.data.List(id); lst != nil {
			name = lst.Name // with the emoji
		}
		l.editing = id
		l.edit.SetText(name)
		l.edit.SetSelection(0, -1)
		show(l.edit.Hwnd(), true)
		l.edit.Hwnd().SetFocus()
		invalidate(l.ctl.Hwnd())
		return
	}
}

func (l *SideList) endRename(keep bool) {
	if l.editing == "" {
		return
	}
	id := l.editing
	l.editing = ""
	show(l.edit.Hwnd(), false)
	if keep {
		if l.a.data.List(id) != nil {
			l.a.data.RenameList(id, l.edit.Text())
		} else {
			l.a.data.RenameGroup(id, l.edit.Text())
		}
		l.a.changed()
	}
	invalidate(l.ctl.Hwnd())
}

// ---- dragging ----

// taskDropAt returns the item under a screen point that takes a dragged
// task: a list, My Day, Important or Planned; -1 for none.
func (l *SideList) taskDropAt(screen win.POINT) int {
	h := l.ctl.Hwnd()
	pt := screen
	h.ScreenToClientPt(&pt)
	rc, _ := h.GetClientRect()
	if !inRect(rc, pt) || !visible(h) {
		return -1
	}
	i := l.hit(pt)
	if i < 0 {
		return -1
	}
	it := l.items[i]
	switch {
	case it.kind == kList:
		return i
	case it.kind == kSmart && it.id != store.AllID && it.id != store.CompletedID && it.id != store.AssignedID:
		return i
	}
	return -1
}

// dragMove finds where a dragged list or group would go.
func (l *SideList) dragMove(pt win.POINT) {
	src := l.items[l.pressed]
	l.dropGroup, l.dropBefore, l.dropLine, l.dropInto = "", "", -1, -1
	y := pt.Y + l.scroll.pos
	// The first list or group after the separator.
	first := slices.IndexFunc(l.items, func(it sideItem) bool { return it.kind == kSep })
	if first < 0 {
		invalidate(l.ctl.Hwnd())
		return
	}
	i := -1
	for k := first + 1; k < len(l.items); k++ {
		if y < l.items[k].y+l.items[k].h {
			i = k
			break
		}
	}
	upper := true
	switch {
	case i < 0: // below the last item
		i, upper = len(l.items)-1, false
	case y < l.items[first+1].y: // above the first
		i = first + 1
	default:
		upper = y < l.items[i].y+l.items[i].h/2
	}
	if i <= first {
		invalidate(l.ctl.Hwnd())
		return
	}
	it := l.items[i]
	switch {
	case it.kind == kGroup && src.kind == kList && !(upper && y < it.y+it.h/3):
		// Into the group, first.
		l.dropGroup = it.id
		if g := l.a.data.Group(it.id); g != nil && len(g.Lists) > 0 {
			l.dropBefore = g.Lists[0]
		}
		l.dropInto = i
	case it.group != "" && src.kind == kList:
		l.dropGroup = it.group
		if upper {
			l.dropBefore, l.dropLine = it.id, it.y
		} else {
			l.dropBefore, l.dropLine = l.nextInGroup(i), it.y+it.h
		}
	case upper && it.group == "":
		// The top level, before this item.
		l.dropBefore, l.dropLine = it.id, it.y
	default:
		// The top level, after this item or its group.
		l.dropBefore, l.dropLine = l.nextTop(i), it.y+it.h
	}
	invalidate(l.ctl.Hwnd())
}

// nextInGroup returns the list after item i in its group, empty for none.
func (l *SideList) nextInGroup(i int) string {
	if i+1 < len(l.items) && l.items[i+1].group == l.items[i].group && l.items[i+1].kind == kList {
		return l.items[i+1].id
	}
	return ""
}

// nextTop returns the top level item after item i (or after its group).
func (l *SideList) nextTop(i int) string {
	for j := i + 1; j < len(l.items); j++ {
		if l.items[j].group == "" {
			return l.items[j].id
		}
	}
	return ""
}

func (l *SideList) drop() {
	src := l.items[l.pressed]
	group, before := l.dropGroup, l.dropBefore
	moved := l.dropLine >= 0 || l.dropInto >= 0
	procReleaseCapture.Call()
	if !moved || before == src.id {
		return
	}
	d := l.a.data
	index := func(ids []string) int {
		ids = slices.DeleteFunc(slices.Clone(ids), func(s string) bool { return s == src.id })
		if i := slices.Index(ids, before); i >= 0 {
			return i
		}
		return len(ids)
	}
	if src.kind == kGroup {
		d.MoveGroup(src.id, index(d.Order))
	} else if g := d.Group(group); g != nil {
		d.MoveList(src.id, group, index(g.Lists))
	} else {
		d.MoveList(src.id, "", index(d.Order))
	}
	l.a.changed()
}
