//go:build windows

package ui

// The middle of the window: the open list. At the top the name of the list
// with its buttons (Suggestions, Sort, the list menu), under it the box to
// add a task, and under that the tasks, in a control of their own that
// scrolls. The background has the colour of the list; the tasks are cards
// on it.

import (
	"strconv"
	"strings"
	"time"

	"github.com/maussoft/todo4win/internal/store"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// TaskView is the header with the add box; rows is the list of tasks.
type TaskView struct {
	a      *App
	ctl    *ui.Control
	add    *ui.Edit
	rename *ui.Edit
	rows   *TaskRows

	hot     int // header button under the mouse, -1 for none
	buttons []headButton
	sorted  win.RECT // the "Sorted by" line
	sortRev win.RECT
	sortX   win.RECT
	titleRc win.RECT
	addRc   win.RECT
	menuBtn win.RECT // the button that shows the sidebar, when it is hidden
}

type headButton struct {
	rc    win.RECT
	glyph rune
	text  string
	do    func(pt win.POINT)
}

// Sizes, at 96 DPI.
const (
	margin   = 24
	titleTop = 16
	rowH     = 52
	secH     = 40
	addH     = 52
	cardGap  = 2
)

func newTaskView(a *App, parent ui.Parent) *TaskView {
	v := &TaskView{a: a, hot: -1}
	v.ctl = ui.NewControl(parent, ui.OptsControl().
		ClassName("todo4win.tasks").
		ClassBrush(0).
		ExStyle(0).
		Style(co.WS_CHILD|co.WS_VISIBLE|co.WS_CLIPCHILDREN|co.WS_CLIPSIBLINGS))
	v.add = newEdit(v.ctl, 0)
	v.rename = newEdit(v.ctl, 0)
	v.rows = newTaskRows(a, v.ctl)
	v.events()
	return v
}

func (v *TaskView) events() {
	on := v.ctl.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		for _, e := range []*ui.Edit{v.add, v.rename} {
			setMargins(e.Hwnd(), 0, 0)
		}
		setFont(v.add.Hwnd(), fonts.normal)
		setFont(v.rename.Hwnd(), fonts.title)
		setCue(v.add.Hwnd(), "Add a task")
		v.add.Hwnd().ShowWindow(co.SW_SHOW)
		hookEdit(v.add.Hwnd(), keyHook(v.addTask, func() {
			v.add.SetText("")
			v.rows.ctl.Hwnd().SetFocus()
		}, nil))
		hookEdit(v.rename.Hwnd(), keyHook(func() { v.endRename(true) }, func() { v.endRename(false) }, nil))
		return 0
	})
	v.rename.On().EnKillFocus(func() { v.endRename(true) })
	v.add.On().EnSetFocus(func() { invalidate(v.ctl.Hwnd()) })
	v.add.On().EnKillFocus(func() { invalidate(v.ctl.Hwnd()) })
	on.WmSize(func(_ ui.WmSize) { v.layout() })
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(v.paint)
	on.WmCtlColorEdit(func(p ui.WmCtlColor) win.HBRUSH {
		bg := colors.card
		fg := colors.text
		if p.HwndControl() == v.rename.Hwnd() {
			bg, fg = v.a.theme(), 0xFFFFFF
		}
		procSetTextColor.Call(uintptr(p.Hdc()), uintptr(fg))
		procSetBkColor.Call(uintptr(p.Hdc()), uintptr(bg))
		return win.HBRUSH(solidBrush(bg))
	})
	on.WmMouseMove(func(p ui.WmMouse) {
		trackLeave(v.ctl.Hwnd())
		hot := -1
		for i, b := range v.buttons {
			if inRect(b.rc, p.Pos()) {
				hot = i
			}
		}
		if hot != v.hot {
			v.hot = hot
			invalidate(v.ctl.Hwnd())
		}
	})
	on.WmMouseLeave(func() {
		if v.hot != -1 {
			v.hot = -1
			invalidate(v.ctl.Hwnd())
		}
	})
	on.WmLButtonDown(func(p ui.WmMouse) {
		pt := p.Pos()
		for _, b := range v.buttons {
			if inRect(b.rc, pt) {
				b.do(screenPt(v.ctl.Hwnd(), b.rc.Left, b.rc.Bottom))
				return
			}
		}
		switch {
		case inRect(v.menuBtn, pt) && v.a.cfg.SidebarHidden:
			v.a.toggleSidebar()
		case inRect(v.sortRev, pt):
			vw := v.a.view()
			vw.Reverse = !vw.Reverse
			v.a.changed()
		case inRect(v.sortX, pt):
			vw := v.a.view()
			vw.Sort, vw.Reverse = "", false
			v.a.changed()
		case inRect(v.titleRc, pt) && v.a.data.List(v.a.sel) != nil && v.a.sel != store.TasksID && v.a.search == "":
			v.startRename()
		case inRect(v.addRc, pt):
			v.add.Hwnd().SetFocus()
		default:
			v.rows.ctl.Hwnd().SetFocus()
		}
	})
	on.WmRButtonUp(func(p ui.WmMouse) {
		if inRect(v.titleRc, p.Pos()) {
			v.a.listMenu(screenPt(v.ctl.Hwnd(), p.Pos().X, p.Pos().Y))
		}
	})
}

// headerHeight is the height of the title and the "Sorted by" line.
func (v *TaskView) headerHeight() int32 {
	h := dpi(titleTop + 40)
	if v.a.sel == store.MyDayID && v.a.search == "" {
		h += dpi(22)
	}
	if v.a.view().Sort != "" && v.a.search == "" {
		h += dpi(28)
	}
	return h + dpi(8)
}

// canAdd tells whether the open list has the box to add a task.
func (v *TaskView) canAdd() bool {
	return v.a.search == "" && v.a.sel != store.CompletedID && v.a.sel != store.AssignedID
}

func (v *TaskView) layout() {
	rc, _ := v.ctl.Hwnd().GetClientRect()
	top := v.headerHeight()
	v.addRc = win.RECT{}
	if v.canAdd() {
		v.addRc = win.RECT{Left: dpi(margin), Top: top, Right: rc.Right - dpi(margin), Bottom: top + dpi(addH)}
		move(v.add.Hwnd(), win.RECT{Left: v.addRc.Left + dpi(52), Top: v.addRc.Top + (dpi(addH)-fonts.lineH-dpi(4))/2,
			Right: v.addRc.Right - dpi(16), Bottom: v.addRc.Top + (dpi(addH)+fonts.lineH+dpi(4))/2})
		top = v.addRc.Bottom + dpi(8)
	}
	show(v.add.Hwnd(), v.canAdd())
	move(v.rows.ctl.Hwnd(), win.RECT{Left: 0, Top: top, Right: rc.Right, Bottom: max(rc.Bottom, top)})
	invalidate(v.ctl.Hwnd())
}

// refresh shows the open list again, after a change.
func (v *TaskView) refresh() {
	v.layout()
	v.rows.refresh()
}

func (v *TaskView) paint() {
	c := beginPaint(v.ctl.Hwnd())
	if c == nil {
		return
	}
	defer c.end()
	a := v.a
	bg := a.theme()
	c.fill(rect(0, 0, c.w, c.h), bg)
	white := uint32(0xFFFFFF)
	dim := mix(white, bg, 25)

	x := dpi(margin)
	v.menuBtn = win.RECT{}
	if a.cfg.SidebarHidden {
		v.menuBtn = rect(dpi(8), dpi(titleTop+4), dpi(32), dpi(32))
		c.icon(icMenu, v.menuBtn, fonts.icons, white)
		x = dpi(48)
	}

	// The buttons at the right, then the title in what is left.
	v.buttons = v.buttons[:0]
	right := c.w - dpi(margin) + dpi(8)
	addButton := func(g rune, text string, do func(pt win.POINT)) {
		w := dpi(36)
		if text != "" && c.w > dpi(560) {
			w += c.width(text, fonts.normal) + dpi(4)
		} else {
			text = ""
		}
		right -= w
		v.buttons = append(v.buttons, headButton{rc: rect(right, dpi(titleTop+2), w, dpi(36)), glyph: g, text: text, do: do})
	}
	if a.search == "" {
		addButton(icMore, "", a.listMenu)
		addButton(icSort, "Sort", a.sortMenu)
		if a.sel == store.MyDayID {
			addButton(icBulb, "Suggestions", func(win.POINT) { a.toggleSuggestions() })
		}
	}
	for i, b := range v.buttons {
		if i == v.hot {
			c.round(b.rc, dpi(4), mix(bg, white, 18))
		}
		ic := rect(b.rc.Left, b.rc.Top, dpi(36), b.rc.Bottom-b.rc.Top)
		c.icon(b.glyph, ic, fonts.icons, white)
		if b.text != "" {
			c.text(b.text, win.RECT{Left: ic.Right - dpi(4), Top: b.rc.Top, Right: b.rc.Right, Bottom: b.rc.Bottom}, fonts.normal, white, 0)
		}
	}

	title := a.viewName()
	icon := a.viewIcon()
	tx := x
	if icon != 0 {
		c.icon(icon, rect(x-dpi(4), dpi(titleTop), dpi(36), dpi(40)), fonts.iconsBig, white)
		tx += dpi(36)
	}
	tw := min(c.width(title, fonts.title)+dpi(4), right-tx-dpi(8))
	v.titleRc = rect(tx, dpi(titleTop), max(tw, 0), dpi(40))
	if !visible(v.rename.Hwnd()) {
		c.text(title, v.titleRc, fonts.title, white, 0)
	}
	y := dpi(titleTop + 40)
	if a.sel == store.MyDayID && a.search == "" {
		c.text(time.Now().Format("Monday, January 2"), rect(x, y, c.w-x, dpi(20)), fonts.titleSmall, dim, 0)
		y += dpi(22)
	}

	// "Sorted by Due date", with the arrow that reverses it and the cross
	// that removes it.
	v.sorted, v.sortRev, v.sortX = win.RECT{}, win.RECT{}, win.RECT{}
	if vw := a.view(); vw.Sort != "" && a.search == "" {
		s := "Sorted by " + strings.ToLower(store.SortName(vw.Sort))
		w := c.width(s, fonts.small)
		right := c.w - dpi(margin)
		v.sortX = rect(right-dpi(24), y, dpi(24), dpi(24))
		c.icon(icClose, v.sortX, fonts.iconsSmall, white)
		v.sorted = rect(v.sortX.Left-w-dpi(4), y, w, dpi(24))
		c.text(s, v.sorted, fonts.small, white, 0)
		arrow := icArrowDown
		if vw.Reverse != (vw.Sort == store.ByCreated || vw.Sort == store.ByImportance || vw.Sort == store.ByMyDay) {
			arrow = icArrowUp
		}
		v.sortRev = rect(v.sorted.Left-dpi(24), y, dpi(24), dpi(24))
		c.icon(arrow, v.sortRev, fonts.iconsSmall, white)
	}

	if v.canAdd() {
		rc := v.addRc
		c.round(rc, dpi(4), colors.card)
		glyph, color := icAdd, a.accent()
		if focused() == v.add.Hwnd() {
			glyph, color = icRing, colors.textDim
		}
		c.icon(glyph, rect(rc.Left+dpi(12), rc.Top, dpi(28), rc.Bottom-rc.Top), fonts.icons, color)
	}
}

func (v *TaskView) addTask() {
	title := strings.TrimSpace(v.add.Text())
	if title == "" {
		return
	}
	v.add.SetText("")
	v.a.addTask(title)
}

func (v *TaskView) startRename() {
	l := v.a.data.List(v.a.sel)
	if l == nil || !l.Mine() {
		return
	}
	rc := v.titleRc
	rc.Right = max(rc.Right, rc.Left+dpi(300))
	rc.Top += (rc.Bottom - rc.Top - fonts.lineH*2) / 2
	move(v.rename.Hwnd(), rc)
	v.rename.SetText(l.Name)
	v.rename.SetSelection(0, -1)
	show(v.rename.Hwnd(), true)
	v.rename.Hwnd().SetFocus()
	invalidate(v.ctl.Hwnd())
}

func (v *TaskView) endRename(keep bool) {
	if !visible(v.rename.Hwnd()) {
		return
	}
	show(v.rename.Hwnd(), false)
	if keep {
		v.a.data.RenameList(v.a.sel, v.rename.Text())
		v.a.changed()
	}
	invalidate(v.ctl.Hwnd())
	v.rows.ctl.Hwnd().SetFocus()
}

// ---- the tasks ----

// TaskRows is the scrolling list of tasks and section headings.
type TaskRows struct {
	a      *App
	ctl    *ui.Control
	scroll scroller
	items  []rowItem
	// collapsed are the folded sections, by list and title.
	collapsed map[string]bool

	hot     int // item under the mouse
	hotPart part
	pressed int // item the left button went down on
	press   win.POINT
	drag    bool
	dropAt  int // item the dragged task goes before; len(items) for last
}

type part int

const (
	partNone part = iota
	partBody
	partCircle
	partStar
)

type rowItem struct {
	task    *store.Task
	section *store.Section // for a heading
	key     string         // of a heading, for collapsed
	y, h    int32
}

func newTaskRows(a *App, parent ui.Parent) *TaskRows {
	r := &TaskRows{a: a, collapsed: map[string]bool{}, hot: -1, pressed: -1}
	r.ctl = ui.NewControl(parent, ui.OptsControl().
		ClassName("todo4win.rows").
		ClassBrush(0).
		ExStyle(0).
		Style(co.WS_CHILD|co.WS_VISIBLE|co.WS_VSCROLL|co.WS_TABSTOP|co.WS_CLIPSIBLINGS))
	r.scroll.onMove = func() { r.hot = -1 }
	r.events()
	return r
}

func (r *TaskRows) events() {
	on := r.ctl.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		r.scroll.h = r.ctl.Hwnd()
		return 0
	})
	on.WmSize(func(_ ui.WmSize) { r.refresh() })
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(r.paint)
	on.WmVScroll(r.scroll.vscroll)
	on.Wm(wmMouseWheel, func(p ui.Wm) uintptr {
		r.scroll.wheel(uintptr(p.WParam))
		return 0
	})
	on.WmMouseMove(func(p ui.WmMouse) {
		trackLeave(r.ctl.Hwnd())
		pt := p.Pos()
		if r.pressed >= 0 && p.IsLeftBtn() {
			if !r.drag && (abs(pt.X-r.press.X) > dpi(5) || abs(pt.Y-r.press.Y) > dpi(5)) && r.items[r.pressed].task != nil {
				r.drag = true
				procSetCapture.Call(uintptr(r.ctl.Hwnd()))
			}
			if r.drag {
				r.dragMove(pt)
				return
			}
		}
		i, pa := r.hit(pt)
		if i != r.hot || pa != r.hotPart {
			r.hot, r.hotPart = i, pa
			invalidate(r.ctl.Hwnd())
		}
	})
	on.WmMouseLeave(func() {
		if !r.drag && r.hot != -1 {
			r.hot = -1
			invalidate(r.ctl.Hwnd())
		}
	})
	on.WmLButtonDown(func(p ui.WmMouse) {
		r.ctl.Hwnd().SetFocus()
		i, pa := r.hit(p.Pos())
		r.pressed, r.press = -1, p.Pos()
		if i < 0 {
			r.a.selectTask("")
			return
		}
		it := r.items[i]
		if it.section != nil {
			r.collapsed[it.key] = !r.collapsed[it.key]
			r.refresh()
			return
		}
		switch pa {
		case partCircle:
			r.a.toggleDone(it.task)
		case partStar:
			r.a.toggleImportant(it.task)
		default:
			r.pressed = i
			r.a.selectTask(it.task.ID)
		}
	})
	on.WmLButtonDblClk(func(p ui.WmMouse) {
		if i, pa := r.hit(p.Pos()); i >= 0 && r.items[i].task != nil && pa == partBody {
			r.a.detail.focusTitle()
		}
	})
	on.WmLButtonUp(func(p ui.WmMouse) {
		if r.drag {
			r.drop(p.Pos())
		}
		r.pressed = -1
	})
	on.WmCaptureChanged(func(_ ui.WmCaptureChanged) {
		if r.drag {
			r.drag = false
			r.dropAt = -1
			r.a.side.setDropHot(-1)
			invalidate(r.ctl.Hwnd())
		}
	})
	on.WmContextMenu(func(p ui.WmContextMenu) {
		pt := p.CursorPos()
		var t *store.Task
		if pt.X == -1 && pt.Y == -1 { // the menu key
			t = r.a.selected()
			if t == nil {
				return
			}
			for _, it := range r.items {
				if it.task == t {
					pt = screenPt(r.ctl.Hwnd(), dpi(margin+48), it.y-r.scroll.pos+it.h)
				}
			}
		} else {
			cp := pt
			r.ctl.Hwnd().ScreenToClientPt(&cp)
			i, _ := r.hit(cp)
			if i < 0 || r.items[i].task == nil {
				r.a.listMenu(pt)
				return
			}
			t = r.items[i].task
			r.a.selectTask(t.ID)
		}
		r.a.taskMenu(t, pt)
	})
	on.WmGetDlgCode(func(_ ui.WmGetDlgCode) co.DLGC { return co.DLGC_WANTARROWS })
	on.WmKeyDown(func(p ui.WmKey) {
		switch p.VirtualKeyCode() {
		case co.VK_UP:
			r.step(-1)
		case co.VK_DOWN:
			r.step(1)
		case co.VK_HOME:
			r.step(-len(r.items))
		case co.VK_END:
			r.step(len(r.items))
		case co.VK_DELETE:
			if t := r.a.selected(); t != nil {
				r.a.deleteTask(t)
			}
		case co.VK_RETURN, co.VK_F2:
			if r.a.selected() != nil {
				r.a.detail.focusTitle()
			}
		case co.VK_SPACE:
			if t := r.a.selected(); t != nil {
				r.a.toggleDone(t)
			}
		case co.VK_ESCAPE:
			r.a.selectTask("")
		}
	})
	on.WmSetFocus(func(_ ui.WmSetFocus) { invalidate(r.ctl.Hwnd()) })
	on.WmKillFocus(func(_ ui.WmKillFocus) { invalidate(r.ctl.Hwnd()) })
}

func abs(x int32) int32 {
	if x < 0 {
		return -x
	}
	return x
}

// step moves the selection n tasks up or down.
func (r *TaskRows) step(n int) {
	var tasks []*store.Task
	cur := -1
	sel := r.a.selected()
	for _, it := range r.items {
		if it.task != nil {
			if it.task == sel {
				cur = len(tasks)
			}
			tasks = append(tasks, it.task)
		}
	}
	if len(tasks) == 0 {
		return
	}
	i := cur + n
	if cur < 0 {
		i = 0
		if n < 0 {
			i = len(tasks) - 1
		}
	}
	i = max(0, min(i, len(tasks)-1))
	r.a.selectTask(tasks[i].ID)
	r.reveal(tasks[i])
}

func (r *TaskRows) reveal(t *store.Task) {
	for _, it := range r.items {
		if it.task == t {
			r.scroll.reveal(it.y-dpi(4), it.h+dpi(8))
		}
	}
}

// refresh lays out the tasks of the open list again.
func (r *TaskRows) refresh() {
	a := r.a
	r.items = r.items[:0]
	y := int32(0)
	for i := range a.sections {
		s := &a.sections[i]
		if s.Title != "" {
			key := a.sel + "/" + s.Title
			r.items = append(r.items, rowItem{section: s, key: key, y: y, h: dpi(secH)})
			y += dpi(secH)
			if r.collapsed[key] {
				continue
			}
		}
		for _, t := range s.Tasks {
			r.items = append(r.items, rowItem{task: t, y: y, h: dpi(rowH)})
			y += dpi(rowH + cardGap)
		}
	}
	rc, _ := r.ctl.Hwnd().GetClientRect()
	r.scroll.set(y+dpi(24), rc.Bottom)
	if r.hot >= len(r.items) {
		r.hot = -1
	}
	invalidate(r.ctl.Hwnd())
}

// hit returns the item and its part at a point; -1 for none.
func (r *TaskRows) hit(pt win.POINT) (int, part) {
	rc, _ := r.ctl.Hwnd().GetClientRect()
	y := pt.Y + r.scroll.pos
	for i, it := range r.items {
		if y < it.y || y >= it.y+it.h {
			continue
		}
		if pt.X < dpi(margin) || pt.X >= rc.Right-dpi(margin) {
			return -1, partNone
		}
		if it.task == nil {
			return i, partBody
		}
		switch {
		case pt.X < dpi(margin+48):
			return i, partCircle
		case pt.X >= rc.Right-dpi(margin+48):
			return i, partStar
		}
		return i, partBody
	}
	return -1, partNone
}

func (r *TaskRows) paint() {
	c := beginPaint(r.ctl.Hwnd())
	if c == nil {
		return
	}
	defer c.end()
	a := r.a
	bg := a.theme()
	c.fill(rect(0, 0, c.w, c.h), bg)
	sel := a.selected()
	left, right := dpi(margin), c.w-dpi(margin)
	accent := a.accent()

	if len(r.items) == 0 || (len(r.items) == 1 && r.items[0].section != nil && r.items[0].section.Completed && a.sel == store.MyDayID) {
		r.paintEmpty(c)
	}
	for i, it := range r.items {
		y := it.y - r.scroll.pos
		if y+it.h < 0 || y > c.h {
			continue
		}
		if s := it.section; s != nil {
			glyph := icDown
			if r.collapsed[it.key] {
				glyph = icRight
			}
			fg := uint32(0xFFFFFF)
			c.icon(glyph, rect(left, y, dpi(24), it.h), fonts.iconsSmall, fg)
			title := s.Title
			c.text(title, rect(left+dpi(28), y, right-left-dpi(28), it.h), fonts.bold, fg, 0)
			w := c.width(title, fonts.bold)
			c.text(strconv.Itoa(len(s.Tasks)), rect(left+dpi(36)+w, y, dpi(60), it.h), fonts.normal, mix(fg, bg, 25), 0)
			continue
		}
		t := it.task
		card := colors.card
		switch {
		case t == sel:
			card = colors.cardSel
		case i == r.hot:
			card = colors.cardHot
		}
		rc := win.RECT{Left: left, Top: y, Right: right, Bottom: y + it.h}
		c.round(rc, dpi(4), card)
		if r.drag && i == r.pressed {
			c.round(rc, dpi(4), mix(card, bg, 50))
		}
		c.checkCircle(rect(left+dpi(10), y, dpi(32), it.h), t.Done, i == r.hot && r.hotPart == partCircle, accent, fonts.iconsBig)

		star, starColor := icStar, colors.textDim
		if t.Important {
			star, starColor = icStarFill, accent
		} else if i == r.hot && r.hotPart == partStar {
			starColor = accent
		}
		c.icon(star, rect(right-dpi(44), y, dpi(36), it.h), fonts.icons, starColor)

		tx, tr := left+dpi(52), right-dpi(52)
		parts := r.details(t)
		font, fg := fonts.normal, colors.text
		if t.Done {
			font, fg = fonts.strike, colors.textDim
		}
		if len(parts) == 0 {
			c.text(t.Title, win.RECT{Left: tx, Top: y, Right: tr, Bottom: y + it.h}, font, fg, 0)
		} else {
			mid := y + it.h/2
			c.text(t.Title, win.RECT{Left: tx, Top: mid - fonts.lineH - dpi(1), Right: tr, Bottom: mid + dpi(1)}, font, fg, 0)
			r.paintDetails(c, parts, win.RECT{Left: tx, Top: mid + dpi(1), Right: tr, Bottom: mid + fonts.smallH + dpi(3)})
		}
	}
	// Where a dragged task goes.
	if r.drag && r.dropAt >= 0 {
		y := int32(0)
		if r.dropAt < len(r.items) {
			y = r.items[r.dropAt].y - dpi(cardGap)
		} else if n := len(r.items); n > 0 {
			y = r.items[n-1].y + r.items[n-1].h
		}
		y -= r.scroll.pos
		c.fill(rect(left, y-dpi(1), right-left, dpi(2)), 0xFFFFFF)
	}
}

// paintEmpty shows what an empty list says.
func (r *TaskRows) paintEmpty(c *canvas) {
	a := r.a
	var head, text string
	switch {
	case a.search != "":
		head, text = "", "No results. Try other words."
	case a.sel == store.MyDayID:
		head, text = "Focus on your day", "Get things done with My Day, a list that refreshes every day."
	case a.sel == store.ImportantID:
		text = "Try starring some tasks to see them here."
	case a.sel == store.PlannedID:
		text = "Tasks with due dates or reminders show up here."
	case a.sel == store.CompletedID:
		text = "Completed tasks show up here."
	case a.sel == store.AssignedID:
		text = "Tasks assigned to you in shared lists show up here."
	default:
		return
	}
	white := uint32(0xFFFFFF)
	y := dpi(40) + int32(len(r.items))*dpi(secH)
	if head != "" {
		c.text(head, rect(0, y, c.w, dpi(28)), fonts.bold, white, dtCenter)
		y += dpi(28)
	}
	c.text(text, rect(dpi(margin), y, c.w-dpi(2*margin), dpi(24)), fonts.normal, mix(white, a.theme(), 20), dtCenter)
}

// detail is a piece of the second line of a task.
type detail struct {
	glyph rune
	text  string
	color uint32
}

// details returns the second line of a task: its list (in a smart list),
// My Day, the steps, the due date, the reminder, the repetition, the note,
// who it is assigned to and its categories.
func (r *TaskRows) details(t *store.Task) []detail {
	a := r.a
	today := a.today()
	var out []detail
	dim := colors.textDim
	if a.search != "" || store.IsSmart(a.sel) {
		if l := a.data.List(t.List); l != nil {
			out = append(out, detail{0, l.Name, dim})
		}
	}
	if t.InMyDay(today) && a.sel != store.MyDayID {
		out = append(out, detail{icSun, "My Day", dim})
	}
	if n := len(t.Steps); n > 0 {
		out = append(out, detail{0, strconv.Itoa(t.StepsDone()) + " of " + strconv.Itoa(n), dim})
	}
	if t.Due != "" {
		color := dim
		text := store.DueText(t.Due, today)
		switch {
		case t.Done:
		case t.Due < today:
			color = colors.red
			text = "Overdue, " + text
		case t.Due == today:
			color = a.accent()
		}
		g := icCalendar
		if t.Repeat != nil {
			g = icRepeat
		}
		out = append(out, detail{g, text, color})
	} else if t.Repeat != nil {
		out = append(out, detail{icRepeat, "", dim})
	}
	if !t.Remind.IsZero() && !t.Done {
		out = append(out, detail{icBell, "", dim})
	}
	if strings.TrimSpace(t.Note) != "" {
		out = append(out, detail{icNote, "Note", dim})
	}
	if t.Assignee != "" && a.sel != store.AssignedID {
		out = append(out, detail{icPerson, a.personName(a.data.List(t.List), t.Assignee), dim})
	}
	for _, c := range t.Categories {
		out = append(out, detail{icCircleFill, c, categoryColor(c)})
	}
	return out
}

func (r *TaskRows) paintDetails(c *canvas, parts []detail, rc win.RECT) {
	x := rc.Left
	for i, p := range parts {
		if x >= rc.Right {
			break
		}
		if i > 0 {
			w := c.width(" • ", fonts.small)
			c.text(" • ", win.RECT{Left: x, Top: rc.Top, Right: x + w, Bottom: rc.Bottom}, fonts.small, colors.textDim, 0)
			x += w
		}
		if p.glyph != 0 {
			c.icon(p.glyph, win.RECT{Left: x, Top: rc.Top, Right: x + dpi(14), Bottom: rc.Bottom}, fonts.iconsSmall, p.color)
			x += dpi(14)
			if p.text != "" {
				x += dpi(4)
			}
		}
		if p.text != "" {
			w := min(c.width(p.text, fonts.small), rc.Right-x)
			c.text(p.text, win.RECT{Left: x, Top: rc.Top, Right: x + w, Bottom: rc.Bottom}, fonts.small, p.color, 0)
			x += w
		}
	}
}

// ---- dragging a task ----

// canReorder tells whether tasks can be dragged to another place in the
// list: only in the manual order of a list or My Day.
func (r *TaskRows) canReorder() bool {
	return r.a.search == "" && r.a.view().Sort == "" && (r.a.data.List(r.a.sel) != nil || r.a.sel == store.MyDayID) && !r.a.cfg.StarredOnTop
}

func (r *TaskRows) dragMove(pt win.POINT) {
	// Over the sidebar: a list to move the task to.
	screen := screenPt(r.ctl.Hwnd(), pt.X, pt.Y)
	if r.a.side.dropTargetAt(screen, true) {
		r.dropAt = -1
		invalidate(r.ctl.Hwnd())
		return
	}
	r.a.side.setDropHot(-1)
	r.dropAt = -1
	if r.canReorder() && !r.items[r.pressed].task.Done {
		y := pt.Y + r.scroll.pos
		r.dropAt = len(r.items)
		for i, it := range r.items {
			if it.section != nil {
				r.dropAt = i // not into the Completed section
				break
			}
			if y < it.y+it.h/2 {
				r.dropAt = i
				break
			}
		}
	}
	invalidate(r.ctl.Hwnd())
}

func (r *TaskRows) drop(pt win.POINT) {
	t := r.items[r.pressed].task
	at := r.dropAt
	procReleaseCapture.Call()
	screen := screenPt(r.ctl.Hwnd(), pt.X, pt.Y)
	if id := r.a.side.dropTarget(screen); id != "" {
		r.a.dropTask(t, id)
		return
	}
	if at < 0 || at == r.pressed || at == r.pressed+1 {
		return
	}
	before := ""
	if at < len(r.items) && r.items[at].task != nil {
		before = r.items[at].task.ID
	} else {
		// After the last open task: before the task that follows it in
		// the manual order of all tasks.
		last := r.items[at-1].task
		for i, x := range r.a.data.Tasks {
			if x == last && i+1 < len(r.a.data.Tasks) {
				before = r.a.data.Tasks[i+1].ID
			}
		}
	}
	r.a.data.MoveTaskBefore(t.ID, before)
	r.a.changed()
}
