//go:build windows

package ui

// The detail pane at the right: the task with its title, star and steps,
// "Add to My Day", the reminder, the due date and the repetition, and the
// note, on cards that scroll. At the bottom a bar that does not scroll,
// with the button that closes the pane, when the task was made and the
// button that deletes it.

import (
	"strings"
	"time"

	"github.com/maussoft/todo4win/internal/store"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

const footerH = 48

// Detail is the pane; body scrolls in it.
type Detail struct {
	a    *App
	ctl  *ui.Control
	body *DetailBody

	closeRc, trashRc win.RECT
	hot              int // 1 close, 2 trash
}

func newDetail(a *App, parent ui.Parent) *Detail {
	d := &Detail{a: a}
	d.ctl = ui.NewControl(parent, ui.OptsControl().
		ClassName("todo4win.detail").
		ClassBrush(0).
		ExStyle(0).
		Style(co.WS_CHILD|co.WS_CLIPCHILDREN|co.WS_CLIPSIBLINGS))
	d.body = newDetailBody(a, d.ctl)
	on := d.ctl.On()
	on.WmSize(func(_ ui.WmSize) {
		rc, _ := d.ctl.Hwnd().GetClientRect()
		move(d.body.ctl.Hwnd(), win.RECT{Left: dpi(1), Top: 0, Right: rc.Right, Bottom: max(rc.Bottom-dpi(footerH), 0)})
		d.closeRc = rect(dpi(8), rc.Bottom-dpi(footerH)+dpi(6), dpi(36), dpi(36))
		d.trashRc = rect(rc.Right-dpi(44), rc.Bottom-dpi(footerH)+dpi(6), dpi(36), dpi(36))
		invalidate(d.ctl.Hwnd())
	})
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(d.paint)
	on.WmMouseMove(func(p ui.WmMouse) {
		trackLeave(d.ctl.Hwnd())
		hot := 0
		if inRect(d.closeRc, p.Pos()) {
			hot = 1
		} else if inRect(d.trashRc, p.Pos()) {
			hot = 2
		}
		if hot != d.hot {
			d.hot = hot
			invalidate(d.ctl.Hwnd())
		}
	})
	on.WmMouseLeave(func() {
		d.hot = 0
		invalidate(d.ctl.Hwnd())
	})
	on.WmLButtonDown(func(p ui.WmMouse) {
		switch {
		case inRect(d.closeRc, p.Pos()):
			a.selectTask("")
		case inRect(d.trashRc, p.Pos()):
			if t := a.selected(); t != nil {
				a.deleteTask(t)
			}
		}
	})
	return d
}

func (d *Detail) paint() {
	c := beginPaint(d.ctl.Hwnd())
	if c == nil {
		return
	}
	defer c.end()
	c.fill(rect(0, 0, c.w, c.h), colors.pane)
	c.fill(rect(0, 0, dpi(1), c.h), colors.line)
	top := c.h - dpi(footerH)
	c.hline(0, c.w, top, colors.line)
	if d.hot == 1 {
		c.round(d.closeRc, dpi(4), colors.sidebarHot)
	}
	if d.hot == 2 {
		c.round(d.trashRc, dpi(4), colors.sidebarHot)
	}
	c.icon(icClosePane, d.closeRc, fonts.icons, colors.text)
	c.icon(icDelete, d.trashRc, fonts.icons, colors.text)
	t := d.a.selected()
	if t == nil {
		return
	}
	today := d.a.today()
	var s string
	if t.Done && !t.DoneAt.IsZero() {
		s = "Completed " + dayText(store.DateOf(t.DoneAt), today)
	} else {
		s = "Created " + dayText(store.DateOf(t.Created), today)
	}
	// In a shared list, who changed it last, when that was someone else.
	if l := d.a.data.List(t.List); l != nil && l.Shared() && t.ChangedBy != "" &&
		(d.a.cfg.Account == nil || !strings.EqualFold(t.ChangedBy, d.a.cfg.Account.Email)) {
		s = "Changed by " + t.ChangedBy + " " + dayText(store.DateOf(t.Modified), today)
	}
	c.text(s, rect(dpi(52), top, c.w-dpi(104), dpi(footerH)), fonts.small, colors.textDim, dtCenter)
}

// dayText is "today", "yesterday" or "on Fri, December 18".
func dayText(d, today store.Date) string {
	switch d {
	case today:
		return "today"
	case today.AddDays(-1):
		return "yesterday"
	}
	if d.Time().Year() != today.Time().Year() {
		return "on " + d.Time().Format("Mon, January 2, 2006")
	}
	return "on " + d.Time().Format("Mon, January 2")
}

// editing tells whether the title or the note of the task has the
// keyboard, so that a sync does not put text under the user's cursor.
func (d *Detail) editing() bool {
	f := focused()
	return f != 0 && (f == d.body.title.Hwnd() || f == d.body.note.Hwnd() || f == d.body.stepEdit.Hwnd())
}

// refresh shows the selected task, after a change.
func (d *Detail) refresh() {
	d.body.refresh()
	invalidate(d.ctl.Hwnd())
}

// focusTitle puts the caret in the title of the task.
func (d *Detail) focusTitle() {
	e := d.body.title.Hwnd()
	e.SetFocus()
	d.body.title.SetSelection(0, -1)
}

// commit takes what is typed in the pane into the task, before the task
// changes or the window closes.
func (d *Detail) commit() {
	d.body.endStepEdit(true)
}

// ---- the cards ----

// DetailBody is the scrolling part of the pane.
type DetailBody struct {
	a      *App
	ctl    *ui.Control
	scroll scroller

	title    *ui.Edit
	addStep  *ui.Edit
	stepEdit *ui.Edit
	note     *ui.Edit
	shown    string // ID of the task in the edit boxes
	editing  string // ID of the step being renamed

	zones []zone
	hot   int
	hotX  bool // the mouse is on the cross of the hot zone
}

// zone is a part of the cards that does something when clicked.
type zone struct {
	rc    win.RECT // in content coordinates
	kind  zoneKind
	step  *store.Step
	cross win.RECT // the cross that removes, if any
}

type zoneKind int

const (
	zCircle zoneKind = iota
	zStar
	zStepCircle
	zStepText
	zMyDay
	zRemind
	zDue
	zRepeat
	zCategory
	zAssign
	zAddStep
	zNote
)

func newDetailBody(a *App, parent ui.Parent) *DetailBody {
	b := &DetailBody{a: a, hot: -1}
	b.ctl = ui.NewControl(parent, ui.OptsControl().
		ClassName("todo4win.detailbody").
		ClassBrush(0).
		ExStyle(0).
		Style(co.WS_CHILD|co.WS_VISIBLE|co.WS_VSCROLL|co.WS_CLIPCHILDREN))
	b.title = newEdit(b.ctl, co.ES_MULTILINE|co.ES_AUTOVSCROLL)
	b.addStep = newEdit(b.ctl, 0)
	b.stepEdit = newEdit(b.ctl, 0)
	b.note = newEdit(b.ctl, co.ES_MULTILINE|co.ES_AUTOVSCROLL|co.ES_WANTRETURN)
	b.scroll.onMove = func() { b.layout() }
	b.events()
	return b
}

func (b *DetailBody) events() {
	on := b.ctl.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		b.scroll.h = b.ctl.Hwnd()
		setFont(b.title.Hwnd(), fonts.detailTitle)
		for _, e := range []*ui.Edit{b.addStep, b.stepEdit, b.note} {
			setFont(e.Hwnd(), fonts.normal)
		}
		for _, e := range []*ui.Edit{b.title, b.addStep, b.stepEdit, b.note} {
			setMargins(e.Hwnd(), 0, 0)
		}
		setCue(b.note.Hwnd(), "Add note")
		hookEdit(b.title.Hwnd(), keyHook(func() { b.a.tasks.rows.ctl.Hwnd().SetFocus() }, func() { b.a.tasks.rows.ctl.Hwnd().SetFocus() }, nil))
		hookEdit(b.addStep.Hwnd(), keyHook(b.newStep, func() {
			b.addStep.SetText("")
			b.a.tasks.rows.ctl.Hwnd().SetFocus()
		}, nil))
		hookEdit(b.stepEdit.Hwnd(), keyHook(func() { b.endStepEdit(true) }, func() { b.endStepEdit(false) }, nil))
		hookEdit(b.note.Hwnd(), keyHook(nil, func() { b.a.tasks.rows.ctl.Hwnd().SetFocus() }, nil))
		return 0
	})
	b.title.On().EnChange(func() {
		t := b.a.selected()
		if t == nil || b.shown != t.ID {
			return
		}
		title := strings.ReplaceAll(strings.ReplaceAll(b.title.Text(), "\r", ""), "\n", " ")
		if title != t.Title && strings.TrimSpace(title) != "" {
			t.Title = title
			t.Modified = time.Now()
			b.a.changedQuiet()
		}
		b.layout()
	})
	b.title.On().EnKillFocus(func() {
		// An empty title is not kept.
		if t := b.a.selected(); t != nil && strings.TrimSpace(b.title.Text()) == "" {
			b.title.SetText(t.Title)
		}
	})
	b.note.On().EnChange(func() {
		t := b.a.selected()
		if t == nil || b.shown != t.ID {
			return
		}
		if note := strings.ReplaceAll(b.note.Text(), "\r\n", "\n"); note != t.Note {
			t.Note = note
			t.Modified = time.Now()
			b.a.changedQuiet()
		}
		b.layout()
	})
	b.stepEdit.On().EnKillFocus(func() { b.endStepEdit(true) })
	for _, e := range []*ui.Edit{b.addStep, b.note} {
		e.On().EnSetFocus(func() { invalidate(b.ctl.Hwnd()) })
		e.On().EnKillFocus(func() { invalidate(b.ctl.Hwnd()) })
	}
	on.WmSize(func(_ ui.WmSize) { b.layout() })
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(b.paint)
	on.WmVScroll(b.scroll.vscroll)
	on.Wm(wmMouseWheel, func(p ui.Wm) uintptr {
		b.scroll.wheel(uintptr(p.WParam))
		return 0
	})
	on.WmCtlColorEdit(func(p ui.WmCtlColor) win.HBRUSH {
		procSetTextColor.Call(uintptr(p.Hdc()), uintptr(colors.text))
		procSetBkColor.Call(uintptr(p.Hdc()), uintptr(colors.card))
		return win.HBRUSH(solidBrush(colors.card))
	})
	on.WmMouseMove(func(p ui.WmMouse) {
		trackLeave(b.ctl.Hwnd())
		i, x := b.hit(p.Pos())
		if i != b.hot || x != b.hotX {
			b.hot, b.hotX = i, x
			invalidate(b.ctl.Hwnd())
		}
	})
	on.WmMouseLeave(func() {
		b.hot = -1
		invalidate(b.ctl.Hwnd())
	})
	on.WmLButtonDown(func(p ui.WmMouse) { b.click(p.Pos(), false) })
	on.WmContextMenu(func(p ui.WmContextMenu) {
		pt := p.CursorPos()
		cp := pt
		b.ctl.Hwnd().ScreenToClientPt(&cp)
		if i, _ := b.hit(cp); i >= 0 && b.zones[i].step != nil {
			b.stepMenu(b.zones[i].step, pt)
		}
	})
}

// refresh loads the selected task into the edit boxes when it is another
// one, and lays out the cards.
func (b *DetailBody) refresh() {
	t := b.a.selected()
	if t == nil {
		b.shown = ""
		return
	}
	if b.shown != t.ID {
		b.endStepEdit(true)
		b.shown = t.ID
		b.title.SetText(t.Title)
		b.note.SetText(strings.ReplaceAll(t.Note, "\n", "\r\n"))
		b.addStep.SetText("")
		b.scroll.pos = 0
	} else {
		if focused() != b.title.Hwnd() && b.title.Text() != t.Title {
			b.title.SetText(t.Title)
		}
		if focused() != b.note.Hwnd() && strings.ReplaceAll(b.note.Text(), "\r\n", "\n") != t.Note {
			b.note.SetText(strings.ReplaceAll(t.Note, "\n", "\r\n"))
		}
	}
	font := fonts.detailTitle
	if t.Done {
		font = fonts.detailStrike
	}
	setFont(b.title.Hwnd(), font)
	cue := "Add step"
	if len(t.Steps) > 0 {
		cue = "Next step"
	}
	setCue(b.addStep.Hwnd(), cue)
	b.layout()
}

const (
	pad      = 16
	detRowH  = 52
	stepRowH = 40
	noteMinH = 120
)

// layout places the zones and the edit boxes.
func (b *DetailBody) layout() {
	t := b.a.selected()
	rc, _ := b.ctl.Hwnd().GetClientRect()
	b.zones = b.zones[:0]
	if t == nil {
		for _, e := range []*ui.Edit{b.title, b.addStep, b.stepEdit, b.note} {
			show(e.Hwnd(), false)
		}
		return
	}
	left, right := dpi(pad), rc.Right-dpi(pad)
	y := dpi(pad)
	off := b.scroll.pos
	place := func(e *ui.Edit, r win.RECT) {
		r.Top -= off
		r.Bottom -= off
		move(e.Hwnd(), r)
		show(e.Hwnd(), true)
	}

	// The title: as high as its lines.
	titleH := int32(lineCount(b.title.Hwnd())) * fonts.detailH
	rowH := max(dpi(detRowH), titleH+dpi(24))
	place(b.title, win.RECT{Left: left + dpi(48), Top: y + (rowH-titleH)/2, Right: right - dpi(48), Bottom: y + (rowH+titleH)/2})
	b.zones = append(b.zones,
		zone{rc: win.RECT{Left: left, Top: y, Right: left + dpi(48), Bottom: y + rowH}, kind: zCircle},
		zone{rc: win.RECT{Left: right - dpi(48), Top: y, Right: right, Bottom: y + rowH}, kind: zStar})
	y += rowH
	for _, s := range t.Steps {
		r := win.RECT{Left: left, Top: y, Right: right, Bottom: y + dpi(stepRowH)}
		b.zones = append(b.zones,
			zone{rc: win.RECT{Left: left, Top: y, Right: left + dpi(48), Bottom: r.Bottom}, kind: zStepCircle, step: s},
			zone{rc: win.RECT{Left: left + dpi(48), Top: y, Right: right, Bottom: r.Bottom}, kind: zStepText, step: s,
				cross: win.RECT{Left: right - dpi(40), Top: y, Right: right - dpi(8), Bottom: r.Bottom}})
		if b.editing == s.ID {
			place(b.stepEdit, win.RECT{Left: left + dpi(48), Top: y + (dpi(stepRowH)-fonts.lineH-dpi(2))/2, Right: right - dpi(48), Bottom: y + (dpi(stepRowH)+fonts.lineH+dpi(2))/2})
		}
		y += dpi(stepRowH)
	}
	if b.editing == "" {
		show(b.stepEdit.Hwnd(), false)
	}
	b.zones = append(b.zones, zone{rc: win.RECT{Left: left, Top: y, Right: right, Bottom: y + dpi(stepRowH)}, kind: zAddStep})
	place(b.addStep, win.RECT{Left: left + dpi(48), Top: y + (dpi(stepRowH)-fonts.lineH-dpi(2))/2, Right: right - dpi(16), Bottom: y + (dpi(stepRowH)+fonts.lineH+dpi(2))/2})
	y += dpi(stepRowH) + dpi(8)

	b.zones = append(b.zones, zone{rc: win.RECT{Left: left, Top: y, Right: right, Bottom: y + dpi(detRowH)}, kind: zMyDay,
		cross: win.RECT{Left: right - dpi(44), Top: y, Right: right - dpi(8), Bottom: y + dpi(detRowH)}})
	y += dpi(detRowH) + dpi(8)
	for _, k := range []zoneKind{zRemind, zDue, zRepeat} {
		b.zones = append(b.zones, zone{rc: win.RECT{Left: left, Top: y, Right: right, Bottom: y + dpi(detRowH)}, kind: k,
			cross: win.RECT{Left: right - dpi(44), Top: y, Right: right - dpi(8), Bottom: y + dpi(detRowH)}})
		y += dpi(detRowH)
	}
	y += dpi(8)
	b.zones = append(b.zones, zone{rc: win.RECT{Left: left, Top: y, Right: right, Bottom: y + dpi(detRowH)}, kind: zCategory,
		cross: win.RECT{Left: right - dpi(44), Top: y, Right: right - dpi(8), Bottom: y + dpi(detRowH)}})
	y += dpi(detRowH)
	if b.a.canAssign(t) {
		b.zones = append(b.zones, zone{rc: win.RECT{Left: left, Top: y, Right: right, Bottom: y + dpi(detRowH)}, kind: zAssign,
			cross: win.RECT{Left: right - dpi(44), Top: y, Right: right - dpi(8), Bottom: y + dpi(detRowH)}})
		y += dpi(detRowH)
	}
	y += dpi(8)

	noteH := max(dpi(noteMinH), int32(lineCount(b.note.Hwnd()))*fonts.lineH+dpi(28))
	b.zones = append(b.zones, zone{rc: win.RECT{Left: left, Top: y, Right: right, Bottom: y + noteH}, kind: zNote})
	place(b.note, win.RECT{Left: left + dpi(14), Top: y + dpi(12), Right: right - dpi(14), Bottom: y + noteH - dpi(12)})
	y += noteH + dpi(pad)

	b.scroll.set(y, rc.Bottom)
	if b.scroll.pos != off { // the end moved up
		b.layout()
		return
	}
	invalidate(b.ctl.Hwnd())
}

func (b *DetailBody) hit(pt win.POINT) (int, bool) {
	pt.Y += b.scroll.pos
	for i, z := range b.zones {
		if inRect(z.rc, pt) {
			return i, inRect(z.cross, pt)
		}
	}
	return -1, false
}

func (b *DetailBody) paint() {
	c := beginPaint(b.ctl.Hwnd())
	if c == nil {
		return
	}
	defer c.end()
	c.fill(rect(0, 0, c.w, c.h), colors.pane)
	t := b.a.selected()
	if t == nil || len(b.zones) == 0 {
		return
	}
	off := b.scroll.pos
	shift := func(r win.RECT) win.RECT {
		r.Top -= off
		r.Bottom -= off
		return r
	}
	accent := b.a.accent()
	today := b.a.today()

	// Cards behind the zones: the task with its steps, My Day, the dates,
	// the note.
	card := func(from, to zoneKind) {
		var r win.RECT
		first := true
		for _, z := range b.zones {
			if z.kind >= from && z.kind <= to {
				if first {
					r, first = z.rc, false
				}
				r.Top, r.Bottom = min(r.Top, z.rc.Top), max(r.Bottom, z.rc.Bottom)
			}
		}
		if !first {
			r.Left, r.Right = dpi(pad), c.w-dpi(pad)
			c.round(shift(r), dpi(4), colors.card)
		}
	}
	card(zCircle, zStepText)
	card(zAddStep, zAddStep)
	// The step card and the title card are one.
	for _, z := range b.zones {
		if z.kind == zAddStep {
			r := shift(z.rc)
			r.Top -= dpi(8)
			c.fill(win.RECT{Left: r.Left, Top: r.Top - dpi(4), Right: r.Right, Bottom: r.Top + dpi(8)}, colors.card)
		}
	}
	card(zMyDay, zMyDay)
	card(zRemind, zRepeat)
	card(zCategory, zAssign)
	card(zNote, zNote)

	for i, z := range b.zones {
		r := shift(z.rc)
		hot := i == b.hot
		if hot && z.kind >= zMyDay && z.kind <= zAssign {
			c.round(win.RECT{Left: r.Left, Top: r.Top, Right: r.Right, Bottom: r.Bottom}, dpi(4), colors.cardHot)
		}
		iconRc := rect(r.Left+dpi(8), r.Top, dpi(32), r.Bottom-r.Top)
		textRc := win.RECT{Left: r.Left + dpi(48), Top: r.Top, Right: r.Right - dpi(48), Bottom: r.Bottom}
		label := func(set bool, glyph rune, text, sub string) {
			color := colors.textDim
			if set {
				color = accent
			}
			c.icon(glyph, iconRc, fonts.icons, color)
			if sub == "" {
				c.text(text, textRc, fonts.normal, color, 0)
			} else {
				mid := r.Top + (r.Bottom-r.Top)/2
				c.text(text, win.RECT{Left: textRc.Left, Top: mid - fonts.lineH, Right: textRc.Right, Bottom: mid}, fonts.normal, color, 0)
				c.text(sub, win.RECT{Left: textRc.Left, Top: mid, Right: textRc.Right, Bottom: mid + fonts.smallH + dpi(2)}, fonts.small, colors.textDim, 0)
			}
			if set {
				c.icon(icClose, z.cross, fonts.iconsSmall, colors.textDim)
			}
		}
		switch z.kind {
		case zCircle:
			c.checkCircle(rect(r.Left+dpi(8), r.Top, dpi(32), r.Bottom-r.Top), t.Done, hot, accent, fonts.iconsBig)
		case zStar:
			g, color := icStar, colors.textDim
			if t.Important {
				g, color = icStarFill, accent
			} else if hot {
				color = accent
			}
			c.icon(g, rect(r.Left+dpi(8), r.Top, dpi(32), r.Bottom-r.Top), fonts.icons, color)
		case zStepCircle:
			c.checkCircle(rect(r.Left+dpi(12), r.Top, dpi(24), r.Bottom-r.Top), z.step.Done, hot, accent, fonts.icons)
		case zStepText:
			if b.editing != z.step.ID {
				font, color := fonts.normal, colors.text
				if z.step.Done {
					font, color = fonts.strike, colors.textDim
				}
				c.text(z.step.Title, win.RECT{Left: r.Left, Top: r.Top, Right: r.Right - dpi(44), Bottom: r.Bottom}, font, color, 0)
			}
			if hot {
				c.icon(icClose, z.cross, fonts.iconsSmall, colors.textDim)
			}
			c.hline(r.Left, r.Right-dpi(8), r.Bottom-1, colors.line)
		case zAddStep:
			if focused() != b.addStep.Hwnd() {
				c.icon(icAdd, rect(r.Left+dpi(12), r.Top, dpi(24), r.Bottom-r.Top), fonts.icons, accent)
			} else {
				c.icon(icRing, rect(r.Left+dpi(12), r.Top, dpi(24), r.Bottom-r.Top), fonts.icons, colors.textDim)
			}
		case zMyDay:
			if t.InMyDay(today) {
				label(true, icSun, "Added to My Day", "")
			} else {
				label(false, icSun, "Add to My Day", "")
			}
		case zRemind:
			if !t.Remind.IsZero() {
				text, sub := store.RemindText(t.Remind, today)
				label(true, icBell, text, sub)
			} else {
				label(false, icBell, "Remind me", "")
			}
			c.hline(r.Left+dpi(48), r.Right, r.Bottom-1, colors.line)
		case zDue:
			if t.Due != "" {
				text := "Due " + store.DueText(t.Due, today)
				if t.Due < today && !t.Done {
					c.icon(icCalendar, iconRc, fonts.icons, colors.red)
					c.text(text, textRc, fonts.normal, colors.red, 0)
					c.icon(icClose, z.cross, fonts.iconsSmall, colors.textDim)
				} else {
					label(true, icCalendar, text, "")
				}
			} else {
				label(false, icCalendar, "Add due date", "")
			}
			c.hline(r.Left+dpi(48), r.Right, r.Bottom-1, colors.line)
		case zRepeat:
			if t.Repeat != nil {
				label(true, icRepeat, t.Repeat.String(), "")
			} else {
				label(false, icRepeat, "Repeat", "")
			}
		case zCategory:
			if len(t.Categories) == 0 {
				label(false, icTag, "Pick a category", "")
				break
			}
			c.icon(icTag, iconRc, fonts.icons, accent)
			x := textRc.Left
			for _, name := range t.Categories {
				if x >= textRc.Right {
					break
				}
				w := min(c.width(name, fonts.small)+dpi(16), textRc.Right-x)
				pill := win.RECT{Left: x, Top: r.Top + (r.Bottom-r.Top-dpi(22))/2, Right: x + w, Bottom: r.Top + (r.Bottom-r.Top+dpi(22))/2}
				c.round(pill, dpi(4), categoryColor(name))
				c.text(name, pill, fonts.small, 0xFFFFFF, dtCenter)
				x += w + dpi(6)
			}
			c.icon(icClose, z.cross, fonts.iconsSmall, colors.textDim)
			if b.a.canAssign(t) {
				c.hline(r.Left+dpi(48), r.Right, r.Bottom-1, colors.line)
			}
		case zAssign:
			if t.Assignee != "" {
				label(true, icPerson, "Assigned to "+b.a.personName(b.a.data.List(t.List), t.Assignee), "")
			} else {
				label(false, icPerson, "Assign to", "")
			}
		}
	}
}

func (b *DetailBody) click(pt win.POINT, _ bool) {
	t := b.a.selected()
	i, cross := b.hit(pt)
	if t == nil || i < 0 {
		return
	}
	z := b.zones[i]
	a := b.a
	below := screenPt(b.ctl.Hwnd(), z.rc.Left+dpi(48), z.rc.Bottom-b.scroll.pos)
	switch z.kind {
	case zCircle:
		a.toggleDone(t)
	case zStar:
		a.toggleImportant(t)
	case zStepCircle:
		z.step.Done = !z.step.Done
		t.Modified = time.Now()
		a.changed()
	case zStepText:
		if cross {
			t.DeleteStep(z.step.ID)
			a.changed()
		} else {
			b.startStepEdit(z.step)
		}
	case zAddStep:
		b.addStep.Hwnd().SetFocus()
	case zMyDay:
		if cross && t.InMyDay(a.today()) || !t.InMyDay(a.today()) {
			a.toggleMyDay(t)
		}
	case zRemind:
		if cross && !t.Remind.IsZero() {
			a.setRemind(t, time.Time{})
		} else {
			a.remindMenu(t, below)
		}
	case zDue:
		if cross && t.Due != "" {
			a.setDue(t, "")
		} else {
			a.dueMenu(t, below)
		}
	case zRepeat:
		if cross && t.Repeat != nil {
			a.setRepeat(t, nil)
		} else {
			a.repeatMenu(t, below)
		}
	case zCategory:
		if cross && len(t.Categories) > 0 {
			t.Categories = nil
			t.Modified = time.Now()
			a.changed()
		} else {
			a.categoryMenu(t, below)
		}
	case zAssign:
		if cross && t.Assignee != "" {
			a.assign(t, "")
		} else {
			a.assignMenu(t, below)
		}
	case zNote:
		b.note.Hwnd().SetFocus()
	}
}

func (b *DetailBody) newStep() {
	t := b.a.selected()
	if t == nil {
		return
	}
	if t.AddStep(b.addStep.Text()) != nil {
		t.Modified = time.Now()
		b.addStep.SetText("")
		b.a.changed()
		b.scroll.reveal(b.scroll.content, 0)
	}
}

func (b *DetailBody) startStepEdit(s *store.Step) {
	b.endStepEdit(true)
	b.editing = s.ID
	b.stepEdit.SetText(s.Title)
	b.layout()
	b.stepEdit.Hwnd().SetFocus()
	b.stepEdit.SetSelection(0, -1)
}

func (b *DetailBody) endStepEdit(keep bool) {
	if b.editing == "" {
		return
	}
	id := b.editing
	b.editing = ""
	show(b.stepEdit.Hwnd(), false)
	t := b.a.data.Task(b.shown)
	if keep && t != nil {
		for _, s := range t.Steps {
			if s.ID == id {
				if title := strings.TrimSpace(b.stepEdit.Text()); title != "" && title != s.Title {
					s.Title = title
					t.Modified = time.Now()
					b.a.changed()
				}
			}
		}
	}
	b.layout()
}

// stepMenu is the right-click menu of a step.
func (b *DetailBody) stepMenu(s *store.Step, pt win.POINT) {
	t := b.a.selected()
	if t == nil {
		return
	}
	const (
		cmdStepDone = iota + 1
		cmdStepPromote
		cmdStepDelete
	)
	done := "Mark as completed"
	if s.Done {
		done = "Mark as not completed"
	}
	switch newMenu().
		item(cmdStepDone, done, true).
		item(cmdStepPromote, "Promote to task", true).
		sep().
		item(cmdStepDelete, "Delete step", true).
		show(b.ctl.Hwnd(), pt) {
	case cmdStepDone:
		s.Done = !s.Done
	case cmdStepPromote:
		b.a.data.PromoteStep(t, s.ID)
	case cmdStepDelete:
		t.DeleteStep(s.ID)
	default:
		return
	}
	t.Modified = time.Now()
	b.a.changed()
}
