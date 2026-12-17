//go:build windows

package ui

// The dialogs: picking a date, a date and a time, a custom repetition, and
// the settings.

import (
	"strconv"
	"time"

	"github.com/maussoft/todo4win/internal/store"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// okCancel adds Save (or OK) and Cancel at the bottom right of a dialog of
// width w, at y; Enter and Esc press them.
func okCancel(wnd *ui.Modal, okText string, w, y int, ok func()) {
	bw := 84
	btnOK := ui.NewButton(wnd, ui.OptsButton().Text(okText).Position(ui.Dpi(w-2*bw-24, y)).Width(ui.DpiX(bw)).
		CtrlId(uint16(co.ID_OK)).CtrlStyle(co.BS_DEFPUSHBUTTON))
	btnCancel := ui.NewButton(wnd, ui.OptsButton().Text("Cancel").Position(ui.Dpi(w-bw-16, y)).Width(ui.DpiX(bw)).
		CtrlId(uint16(co.ID_CANCEL)))
	btnOK.On().BnClicked(func() {
		ok()
		closeModal(wnd)
	})
	btnCancel.On().BnClicked(func() { closeModal(wnd) })
}

// fitCalendar puts the buttons under a calendar and sizes the dialog.
func fitCalendar(wnd *ui.Modal, cal win.HWND, below []win.HWND) {
	rc, _ := cal.GetWindowRect()
	wnd.Hwnd().ScreenToClientRc(&rc)
	w := rc.Right + dpi(16)
	w = max(w, dpi(260))
	if len(below) > 0 {
		w = max(w, dpi(340))
	}
	y := rc.Bottom + dpi(12)
	for _, h := range below {
		r, _ := h.GetWindowRect()
		wnd.Hwnd().ScreenToClientRc(&r)
		h.SetWindowPos(0, win.POINT{X: r.Left, Y: y}, win.SIZE{}, co.SWP_NOSIZE|co.SWP_NOZORDER)
		if r.Bottom-r.Top > dpi(30) { // not a button: the next row
			y += r.Bottom - r.Top + dpi(8)
		}
	}
	// The buttons at the right.
	var btns []win.HWND
	for _, h := range wnd.Hwnd().EnumChildWindows() {
		if cls, _ := h.GetClassName(); cls == "Button" {
			btns = append(btns, h)
		}
	}
	x := w - dpi(16)
	for i := len(btns) - 1; i >= 0; i-- {
		r, _ := btns[i].GetWindowRect()
		bw := r.Right - r.Left
		x -= bw
		btns[i].SetWindowPos(0, win.POINT{X: x, Y: y}, win.SIZE{}, co.SWP_NOSIZE|co.SWP_NOZORDER)
		x -= dpi(8)
	}
	r, _ := btns[0].GetWindowRect()
	h := y + (r.Bottom - r.Top) + dpi(16)
	frame := win.RECT{Right: w, Bottom: h}
	style, _ := wnd.Hwnd().GetWindowLongPtr(co.GWLP_STYLE)
	win.AdjustWindowRectEx(&frame, co.WS(style), false, 0)
	wnd.Hwnd().SetWindowPos(0, win.POINT{}, win.SIZE{Cx: frame.Right - frame.Left, Cy: frame.Bottom - frame.Top}, co.SWP_NOMOVE|co.SWP_NOZORDER)
}

// pickDate asks for a date, starting at cur (or today).
func (a *App) pickDate(title string, cur store.Date) (store.Date, bool) {
	start := cur.Time()
	if cur == "" {
		start = time.Now()
	}
	wnd := newModal(a.wnd, ui.OptsModal().Title(title).Size(ui.Dpi(280, 280)))
	cal := ui.NewMonthCalendar(wnd, ui.OptsMonthCalendar().Position(ui.Dpi(16, 16)).Value(start))
	var result store.Date
	okCancel(wnd, "Save", 280, 230, func() { result = store.DateOf(cal.Date()) })
	wnd.On().WmCreate(func(_ ui.WmCreate) int {
		fitCalendar(wnd, cal.Hwnd(), nil)
		return 0
	})
	wnd.ShowModal()
	return result, result != ""
}

// pickDateTime asks for the date and time of a reminder, starting at cur
// (or tomorrow at 9:00).
func (a *App) pickDateTime(cur time.Time) (time.Time, bool) {
	if cur.IsZero() {
		cur = store.At(a.today().AddDays(1), 9, 0)
	}
	wnd := newModal(a.wnd, ui.OptsModal().Title("Pick a date & time").Size(ui.Dpi(280, 320)))
	cal := ui.NewMonthCalendar(wnd, ui.OptsMonthCalendar().Position(ui.Dpi(16, 16)).Value(cur))
	clock := ui.NewDateTimePicker(wnd, ui.OptsDateTimePicker().Position(ui.Dpi(16, 200)).Size(ui.Dpi(120, 26)).
		CtrlStyle(co.DTS_TIMEFORMAT|co.DTS_UPDOWN).Value(cur))
	var result time.Time
	okCancel(wnd, "Save", 280, 240, func() {
		d, t := cal.Date(), clock.Time()
		result = time.Date(d.Year(), d.Month(), d.Day(), t.Hour(), t.Minute(), 0, 0, time.Local)
	})
	wnd.On().WmCreate(func(_ ui.WmCreate) int {
		fitCalendar(wnd, cal.Hwnd(), []win.HWND{clock.Hwnd()}) // the time left of the buttons
		return 0
	})
	wnd.ShowModal()
	return result, !result.IsZero()
}

// customRepeat asks for a repetition: every n days, weeks (on which days),
// months or years.
func (a *App) customRepeat(cur *store.Repeat) (*store.Repeat, bool) {
	r := store.Repeat{Every: 1, Unit: store.Weeks}
	if cur != nil {
		r = *cur
	}
	units := []store.Unit{store.Days, store.Weeks, store.Months, store.Years}
	unitIndex := 1
	for i, u := range units {
		if u == r.Unit {
			unitIndex = i
		}
	}
	wnd := newModal(a.wnd, ui.OptsModal().Title("Repeat").Size(ui.Dpi(340, 150)))
	ui.NewStatic(wnd, ui.OptsStatic().Text("Repeat every").Position(ui.Dpi(16, 20)).Size(ui.Dpi(90, 20)))
	every := ui.NewEdit(wnd, ui.OptsEdit().Text(strconv.Itoa(max(r.Every, 1))).Position(ui.Dpi(110, 16)).Width(ui.DpiX(50)).
		CtrlStyle(co.ES_NUMBER|co.ES_AUTOHSCROLL).WndExStyle(co.WS_EX_CLIENTEDGE))
	unit := ui.NewComboBox(wnd, ui.OptsComboBox().Position(ui.Dpi(170, 16)).Width(ui.DpiX(150)).
		Texts("days", "weeks", "months", "years").Select(unitIndex).CtrlStyle(co.CBS_DROPDOWNLIST))
	var days []*ui.CheckBox
	for i, n := range []string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"} {
		on := false
		for _, d := range r.Days {
			if int(d) == i {
				on = true
			}
		}
		state := co.BST_UNCHECKED
		if on {
			state = co.BST_CHECKED
		}
		days = append(days, ui.NewCheckBox(wnd, ui.OptsCheckBox().Text(n).Position(ui.Dpi(16+44*i, 56)).Size(ui.Dpi(42, 22)).State(state)))
	}
	showDays := func() {
		for _, c := range days {
			show(c.Hwnd(), unit.SelectedIndex() == 1)
		}
	}
	unit.On().CbnSelChange(showDays)
	var result *store.Repeat
	okCancel(wnd, "Save", 340, 104, func() {
		n, _ := strconv.Atoi(every.Text())
		res := &store.Repeat{Every: max(1, min(n, 999)), Unit: units[max(unit.SelectedIndex(), 0)]}
		if res.Unit == store.Weeks {
			for i, c := range days {
				if c.IsChecked() {
					res.Days = append(res.Days, time.Weekday(i))
				}
			}
		}
		result = res
	})
	wnd.On().WmCreate(func(_ ui.WmCreate) int {
		showDays()
		return 0
	})
	wnd.ShowModal()
	return result, result != nil
}

// showSettings shows the settings and applies them with OK.
func (a *App) showSettings() {
	const w = 440
	wnd := newModal(a.wnd, ui.OptsModal().Title("Settings").Size(ui.Dpi(w, 520)))
	y := 14
	heading := func(s string) {
		ui.NewStatic(wnd, ui.OptsStatic().Text(s).Position(ui.Dpi(16, y)).Size(ui.Dpi(w-32, 20)))
		y += 24
	}
	check := func(s string, on bool) *ui.CheckBox {
		state := co.BST_UNCHECKED
		if on {
			state = co.BST_CHECKED
		}
		c := ui.NewCheckBox(wnd, ui.OptsCheckBox().Text(s).Position(ui.Dpi(28, y)).Size(ui.Dpi(w-44, 22)).State(state))
		y += 24
		return c
	}
	cfg := a.cfg
	heading("General")
	confirm := check("Confirm before deleting", cfg.ConfirmDelete)
	onTop := check("Add new tasks on top", cfg.AddOnTop)
	starred := check("Move starred tasks to top", cfg.StarredOnTop)
	sound := check("Play completion sound", cfg.CompletionSound)
	dueToday := check("Show \u201cdue today\u201d tasks in My Day", cfg.DueTodayInMyDay)
	y += 8
	heading("Notifications")
	reminders := check("Show reminders as notifications", cfg.Reminders)
	background := check("Keep running in the notification area when closed", cfg.Background)
	startup := check("Start in the notification area when I sign in to Windows", startupEnabled())
	y += 8
	heading("Smart lists")
	important := check("Important", cfg.ShowImportant)
	planned := check("Planned", cfg.ShowPlanned)
	assigned := check("Assigned to me", cfg.ShowAssigned)
	all := check("All", cfg.ShowAll)
	completed := check("Completed", cfg.ShowCompleted)
	autoHide := check("Auto-hide empty smart lists", cfg.AutoHideEmpty)
	y += 8
	heading("Theme")
	themes := []string{"light", "dark", ""}
	sel := 2
	for i, t := range themes {
		if t == cfg.Theme {
			sel = i
		}
	}
	radio := ui.NewRadioGroup(wnd,
		ui.OptsRadioButton().Text("Light").Position(ui.Dpi(28, y)).Size(ui.Dpi(90, 22)).Selected(sel == 0),
		ui.OptsRadioButton().Text("Dark").Position(ui.Dpi(124, y)).Size(ui.Dpi(90, 22)).Selected(sel == 1),
		ui.OptsRadioButton().Text("Use my Windows theme").Position(ui.Dpi(220, y)).Size(ui.Dpi(200, 22)).Selected(sel == 2))
	y += 40
	okCancel(wnd, "OK", w, y, func() {
		cfg.ConfirmDelete = confirm.IsChecked()
		cfg.AddOnTop = onTop.IsChecked()
		cfg.StarredOnTop = starred.IsChecked()
		cfg.CompletionSound = sound.IsChecked()
		cfg.DueTodayInMyDay = dueToday.IsChecked()
		cfg.Reminders = reminders.IsChecked()
		cfg.Background = background.IsChecked()
		cfg.ShowImportant = important.IsChecked()
		cfg.ShowPlanned = planned.IsChecked()
		cfg.ShowAssigned = assigned.IsChecked()
		cfg.ShowAll = all.IsChecked()
		cfg.ShowCompleted = completed.IsChecked()
		cfg.AutoHideEmpty = autoHide.IsChecked()
		if s := radio.Selected(); s != nil {
			cfg.Theme = themes[s.Index()]
		}
		if a.demo {
			return
		}
		if err := setStartup(startup.IsChecked()); err != nil {
			a.wnd.Hwnd().MessageBox("Cannot change the start with Windows.\n\n"+err.Error(), appName, co.MB_ICONEXCLAMATION)
		}
	})
	y += 44
	wnd.On().WmCreate(func(_ ui.WmCreate) int {
		frame := win.RECT{Right: dpi(w), Bottom: int32(ui.DpiY(y))}
		style, _ := wnd.Hwnd().GetWindowLongPtr(co.GWLP_STYLE)
		win.AdjustWindowRectEx(&frame, co.WS(style), false, 0)
		wnd.Hwnd().SetWindowPos(0, win.POINT{}, win.SIZE{Cx: frame.Right - frame.Left, Cy: frame.Bottom - frame.Top}, co.SWP_NOMOVE|co.SWP_NOZORDER)
		return 0
	})
	old := cfg.Theme
	wnd.ShowModal()
	if cfg.Theme != old {
		themePref = cfg.Theme
		loadTheme()
		a.applyTheme()
	}
	a.saveSettings()
	a.refresh()
}
