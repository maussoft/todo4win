//go:build windows

package ui

// The suggestions of My Day, behind the light bulb: tasks left over from an
// earlier day, overdue, due soon and recently added, each with a plus that
// adds it to My Day.

import (
	"time"

	"github.com/maussoft/todo4win/internal/store"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// Suggest is the pane of suggestions, where the detail pane is.
type Suggest struct {
	a       *App
	ctl     *ui.Control
	scroll  scroller
	items   []rowItem
	hot     int
	closeRc win.RECT
}

const suggestTop = 64

func newSuggest(a *App, parent ui.Parent) *Suggest {
	s := &Suggest{a: a, hot: -1}
	s.ctl = ui.NewControl(parent, ui.OptsControl().
		ClassName("todo4win.suggest").
		ClassBrush(0).
		ExStyle(0).
		Style(co.WS_CHILD|co.WS_VSCROLL))
	s.scroll.onMove = func() { s.hot = -1 }
	on := s.ctl.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		s.scroll.h = s.ctl.Hwnd()
		return 0
	})
	on.WmSize(func(_ ui.WmSize) { s.refresh() })
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(s.paint)
	on.WmVScroll(s.scroll.vscroll)
	on.Wm(wmMouseWheel, func(p ui.Wm) uintptr {
		s.scroll.wheel(uintptr(p.WParam))
		return 0
	})
	on.WmMouseMove(func(p ui.WmMouse) {
		trackLeave(s.ctl.Hwnd())
		if i := s.hit(p.Pos()); i != s.hot {
			s.hot = i
			invalidate(s.ctl.Hwnd())
		}
	})
	on.WmMouseLeave(func() {
		s.hot = -1
		invalidate(s.ctl.Hwnd())
	})
	on.WmLButtonDown(func(p ui.WmMouse) {
		if inRect(s.closeRc, p.Pos()) {
			a.toggleSuggestions()
			return
		}
		if i := s.hit(p.Pos()); i >= 0 && s.items[i].task != nil {
			t := s.items[i].task
			if !t.InMyDay(a.today()) {
				a.toggleMyDay(t)
			}
		}
	})
	return s
}

func (s *Suggest) refresh() {
	if !s.a.suggest {
		return
	}
	s.items = s.items[:0]
	y := dpi(suggestTop)
	for _, sec := range s.a.data.Suggestions(s.a.today(), time.Now()) {
		secCopy := sec
		s.items = append(s.items, rowItem{section: &secCopy, y: y, h: dpi(secH)})
		y += dpi(secH)
		for _, t := range sec.Tasks {
			s.items = append(s.items, rowItem{task: t, y: y, h: dpi(rowH)})
			y += dpi(rowH + cardGap)
		}
	}
	rc, _ := s.ctl.Hwnd().GetClientRect()
	s.scroll.set(y+dpi(16), rc.Bottom)
	invalidate(s.ctl.Hwnd())
}

func (s *Suggest) hit(pt win.POINT) int {
	y := pt.Y + s.scroll.pos
	for i, it := range s.items {
		if it.task != nil && y >= it.y && y < it.y+it.h {
			return i
		}
	}
	return -1
}

func (s *Suggest) paint() {
	c := beginPaint(s.ctl.Hwnd())
	if c == nil {
		return
	}
	defer c.end()
	a := s.a
	c.fill(rect(0, 0, c.w, c.h), colors.pane)
	c.fill(rect(0, 0, dpi(1), c.h), colors.line)
	left, right := dpi(pad), c.w-dpi(pad)
	for i, it := range s.items {
		y := it.y - s.scroll.pos
		if y+it.h < 0 || y > c.h {
			continue
		}
		if it.section != nil {
			c.text(it.section.Title, rect(left, y, right-left, it.h), fonts.bold, colors.text, 0)
			continue
		}
		t := it.task
		bg := colors.card
		if i == s.hot {
			bg = colors.cardHot
		}
		c.round(win.RECT{Left: left, Top: y, Right: right, Bottom: y + it.h}, dpi(4), bg)
		mid := y + it.h/2
		c.text(t.Title, win.RECT{Left: left + dpi(16), Top: mid - fonts.lineH - dpi(1), Right: right - dpi(48), Bottom: mid + dpi(1)}, fonts.normal, colors.text, 0)
		sub := ""
		if l := a.data.List(t.List); l != nil {
			sub = l.Name
		}
		color := colors.textDim
		if t.Due != "" {
			sub += " \u2022 Due " + store.DueText(t.Due, a.today())
			if t.Due < a.today() {
				color = colors.red
			}
		}
		c.text(sub, win.RECT{Left: left + dpi(16), Top: mid + dpi(1), Right: right - dpi(48), Bottom: mid + fonts.smallH + dpi(3)}, fonts.small, color, 0)
		c.icon(icAdd, win.RECT{Left: right - dpi(44), Top: y, Right: right - dpi(8), Bottom: y + it.h}, fonts.icons, a.accent())
	}
	// The heading does not scroll.
	c.fill(rect(dpi(1), 0, c.w, dpi(suggestTop)), colors.pane)
	c.text("Suggestions", rect(left, dpi(16), right-left-dpi(40), dpi(32)), fonts.title, colors.text, 0)
	s.closeRc = rect(right-dpi(36), dpi(16), dpi(36), dpi(36))
	c.icon(icClose, s.closeRc, fonts.icons, colors.text)
	if len(s.items) == 0 {
		c.text("Nothing to suggest right now.", rect(left, dpi(suggestTop+8), right-left, dpi(24)), fonts.normal, colors.textDim, 0)
	}
}
