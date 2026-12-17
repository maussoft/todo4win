//go:build windows

package ui

import (
	"fmt"
	"os"
	"time"

	"github.com/maussoft/todo4win/internal/config"
	"github.com/maussoft/todo4win/internal/store"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

const (
	appName   = "todo4win"
	repoURL   = "https://github.com/maussoft/todo4win"
	author    = "Maussoft B.V."
	iconId    = 1 // RT_GROUP_ICON "#1" in winres/winres.json
	mainClass = "todo4win.main"

	timerSave = 1
	timerTick = 2

	sidebarW = 290
	paneW    = 360
)

// Commands of the keyboard.
const (
	cmdNewTask uint16 = 0x9000 + iota
	cmdNewList
	cmdMyDay
	cmdComplete
	cmdSearch
	cmdReload
	cmdSidebar
	cmdPrint
	cmdQuit
	cmdHelp
	cmdImportant
)

// App is the main window with the lists and tasks.
type App struct {
	wnd     *ui.Main
	cfg     *config.Settings
	cfgDir  string
	version string
	data    *store.Data

	sel      string // the open list or smart list
	search   string // the search, empty for none
	task     string // the selected task, empty for none
	suggest  bool   // the suggestions of My Day are open
	sections []store.Section
	day      store.Date // the day the lists were last shown for
	dirty    bool
	saveErr  bool

	side   *Sidebar
	tasks  *TaskView
	detail *Detail
	sugg   *Suggest

	searchView store.View
	tray       trayState
	sync       syncer
	hidden     bool // closed to the notification area
	quitting   bool
	demo       bool // made up lists, nothing is read or written
}

// Options are the command line arguments.
type Options struct {
	Background bool // start in the notification area, without a window
	// Demo shows made up lists and tasks, for screenshots: the settings
	// are the defaults, and nothing is read or written.
	Demo bool
}

// Run shows the main window and returns the exit code.
func Run(version string, opts Options) int {
	a := &App{version: version, demo: opts.Demo}
	if a.demo {
		a.cfg = config.Default()
		a.data = store.Demo(time.Now())
	} else {
		if signalRunning() {
			return 0
		}
		a.cfgDir, _ = config.Dir()
		a.cfg = config.Load(a.cfgDir)
		data, err := store.Load(a.cfgDir)
		if err != nil {
			ui.MsgError(nil, appName, "Cannot read your lists", fmt.Sprintf("%v\n\nThe file is left as it is. Backups are in the backups folder next to it:\n%s", err, a.cfgDir))
			return 1
		}
		a.data = data
	}
	initTheme(a.cfg.Theme)
	a.sel = a.cfg.Selected
	if a.sel == "" || (!store.IsSmart(a.sel) && a.data.List(a.sel) == nil) {
		a.sel = store.MyDayID
	}
	a.day = a.today()
	makeFonts()

	show := a.showCommand()
	if opts.Background {
		show = co.SW_HIDE
		a.hidden = true
	}
	class := mainClass
	if a.demo {
		class += ".demo" // not the window another todo4win brings back
	}
	a.wnd = ui.NewMain(ui.OptsMain().
		ClassName(class).
		Title(appName).
		ClassIconId(iconId).
		ClassBrush(win.HBRUSH(0)).
		AccelTable(accelerators()).
		Size(ui.Dpi(1100, 700)).
		Center(true).
		CmdShow(show).
		Style(co.WS_OVERLAPPEDWINDOW | co.WS_CLIPCHILDREN))
	a.side = newSidebar(a, a.wnd)
	a.tasks = newTaskView(a, a.wnd)
	a.detail = newDetail(a, a.wnd)
	a.sugg = newSuggest(a, a.wnd)
	a.events()
	return a.wnd.RunAsMain()
}

func accelerators() win.HACCEL {
	const ctrl = co.ACCELF_VIRTKEY | co.ACCELF_CONTROL
	h, _ := win.CreateAcceleratorTable(
		win.ACCEL{FVirt: ctrl, Key: co.VK('N'), Cmd: cmdNewTask},
		win.ACCEL{FVirt: ctrl, Key: co.VK('L'), Cmd: cmdNewList},
		win.ACCEL{FVirt: ctrl, Key: co.VK('T'), Cmd: cmdMyDay},
		win.ACCEL{FVirt: ctrl, Key: co.VK('D'), Cmd: cmdComplete},
		win.ACCEL{FVirt: ctrl, Key: co.VK('F'), Cmd: cmdSearch},
		win.ACCEL{FVirt: ctrl, Key: co.VK('R'), Cmd: cmdReload},
		win.ACCEL{FVirt: ctrl, Key: co.VK('1'), Cmd: cmdSidebar},
		win.ACCEL{FVirt: ctrl, Key: co.VK('P'), Cmd: cmdPrint},
		win.ACCEL{FVirt: ctrl, Key: co.VK('Q'), Cmd: cmdQuit},
		win.ACCEL{FVirt: ctrl, Key: co.VK('I'), Cmd: cmdImportant},
		win.ACCEL{FVirt: co.ACCELF_VIRTKEY, Key: co.VK_F1, Cmd: cmdHelp},
	)
	return h
}

func (a *App) events() {
	on := a.wnd.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		a.restoreWindow()
		a.applyTheme()
		a.refresh()
		a.layout()
		a.wnd.Hwnd().SetTimer(timerTick, 15000)
		a.checkReminders()
		if a.hidden {
			a.tray.add(a)
		}
		a.startSync()
		return 0
	})
	on.WmSize(func(p ui.WmSize) {
		if p.Request() != co.SIZE_REQ_MINIMIZED {
			a.layout()
		}
	})
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 })
	on.WmPaint(func() {
		var ps win.PAINTSTRUCT
		if _, err := a.wnd.Hwnd().BeginPaint(&ps); err == nil {
			a.wnd.Hwnd().EndPaint(&ps)
		}
	})
	on.WmSetFocus(func(_ ui.WmSetFocus) { a.tasks.rows.ctl.Hwnd().SetFocus() })
	on.WmGetMinMaxInfo(func(p ui.WmGetMinMaxInfo) {
		p.Info().PtMinTrackSize = win.POINT{X: int32(ui.DpiX(520)), Y: int32(ui.DpiY(400))}
	})
	on.WmClose(func() {
		a.detail.commit()
		a.saveSettings()
		a.save()
		if a.cfg.Background && !a.quitting && !a.demo {
			// Reminders keep coming from the notification area.
			a.hidden = true
			a.wnd.Hwnd().ShowWindow(co.SW_HIDE)
			a.tray.add(a)
			return
		}
		a.tray.remove()
		a.wnd.Hwnd().DestroyWindow()
	})
	on.Wm(co.WM_QUERYENDSESSION, func(_ ui.Wm) uintptr {
		a.detail.commit()
		a.saveSettings()
		a.save()
		return 1
	})
	on.WmTimer(timerSave, func() {
		a.wnd.Hwnd().KillTimer(timerSave)
		a.save()
	})
	on.WmTimer(timerTick, func() {
		if d := a.today(); d != a.day {
			a.day = d // a new day: My Day starts empty
			a.refresh()
		}
		a.checkReminders()
	})
	on.WmActivate(func(p ui.WmActivate) {
		if p.Event() != co.WA_INACTIVE && a.today() != a.day {
			a.day = a.today()
			a.refresh()
		}
		if p.Event() != co.WA_INACTIVE {
			a.syncSoon()
		}
	})
	for _, msg := range []co.WM{wmSettingChange, co.WM_SYSCOLORCHANGE, co.WM_THEMECHANGED} {
		on.Wm(msg, func(p ui.Wm) uintptr {
			if loadTheme() || p.Msg != wmSettingChange {
				a.applyTheme()
			}
			return a.wnd.Hwnd().DefWindowProc(p.Msg, p.WParam, p.LParam)
		})
	}
	a.trayEvents()
	a.syncEvents()

	commands := map[uint16]func(){
		cmdNewTask: func() {
			if a.search != "" || a.sel == store.CompletedID || a.sel == store.AssignedID {
				a.selectList(store.TasksID)
			}
			a.tasks.add.Hwnd().SetFocus()
		},
		cmdNewList: a.newList,
		cmdMyDay: func() {
			if t := a.selected(); t != nil {
				a.toggleMyDay(t)
			}
		},
		cmdComplete: func() {
			if t := a.selected(); t != nil {
				a.toggleDone(t)
			}
		},
		cmdImportant: func() {
			if t := a.selected(); t != nil {
				a.toggleImportant(t)
			}
		},
		cmdSearch: func() {
			if a.cfg.SidebarHidden {
				a.toggleSidebar()
			}
			a.side.search.Hwnd().SetFocus()
			a.side.search.SetSelection(0, -1)
		},
		cmdReload: func() {
			// Ctrl+R syncs, as in To Do; without an account it reads the
			// file again.
			if a.signedIn() {
				a.syncNow()
			} else {
				a.reload()
			}
		},
		cmdSidebar: a.toggleSidebar,
		cmdPrint:   a.printList,
		cmdQuit:    a.quit,
		cmdHelp:    func() { shellOpen(a.wnd.Hwnd(), repoURL+"#readme") },
	}
	for id, fn := range commands {
		on.WmCommandAccelMenu(id, fn)
	}
}

// ---- the window ----

func (a *App) layout() {
	rc, _ := a.wnd.Hwnd().GetClientRect()
	w, h := rc.Right, rc.Bottom
	side := dpi(sidebarW)
	if a.cfg.SidebarHidden {
		side = 0
	}
	pane := int32(0)
	paneOpen := a.selected() != nil || a.suggest
	if paneOpen {
		pane = min(dpi(paneW), max(w-side-dpi(320), dpi(280)))
	}
	if side+pane > w-dpi(240) { // too narrow: the sidebar goes first
		side = 0
	}
	center := max(w-side-pane, 0)
	move(a.side.ctl.Hwnd(), rect(0, 0, side, h))
	show(a.side.ctl.Hwnd(), side > 0)
	move(a.tasks.ctl.Hwnd(), rect(side, 0, center, h))
	move(a.detail.ctl.Hwnd(), rect(side+center, 0, pane, h))
	move(a.sugg.ctl.Hwnd(), rect(side+center, 0, pane, h))
	show(a.detail.ctl.Hwnd(), a.selected() != nil && !a.suggest)
	show(a.sugg.ctl.Hwnd(), a.suggest)
	invalidate(a.tasks.ctl.Hwnd())
}

func (a *App) applyTheme() {
	themeFrame(a.wnd.Hwnd())
	for _, h := range []win.HWND{a.side.list.ctl.Hwnd(), a.tasks.rows.ctl.Hwnd(), a.detail.body.ctl.Hwnd(), a.sugg.ctl.Hwnd()} {
		allowDark(h)
		if darkMode {
			setTheme(h, "DarkMode_Explorer")
		} else {
			setTheme(h, "Explorer")
		}
	}
	redraw(a.wnd.Hwnd())
}

// restoreWindow puts the window, which is still hidden, where it was.
func (a *App) restoreWindow() {
	h := a.wnd.Hwnd()
	wp, err := h.GetWindowPlacement()
	if err == nil && a.cfg.Width >= 300 && a.cfg.Height >= 200 {
		wp.RcNormalPosition = win.RECT{Left: int32(a.cfg.X), Top: int32(a.cfg.Y), Right: int32(a.cfg.X + a.cfg.Width), Bottom: int32(a.cfg.Y + a.cfg.Height)}
		wp.ShowCmd = co.SW_HIDE
		wp.SetLength()
		h.SetWindowPlacement(&wp) // moves it back on screen when needed
	}
}

func (a *App) showCommand() co.SW {
	if a.cfg.Maximized {
		return co.SW_SHOWMAXIMIZED
	}
	return co.SW_SHOWNORMAL
}

func (a *App) saveSettings() {
	h := a.wnd.Hwnd()
	if wp, err := h.GetWindowPlacement(); err == nil && !a.hidden {
		rc := wp.RcNormalPosition
		a.cfg.X, a.cfg.Y = int(rc.Left), int(rc.Top)
		a.cfg.Width, a.cfg.Height = int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
		a.cfg.Maximized = h.IsZoomed()
	}
	a.cfg.Selected = a.sel
	if !a.demo {
		a.cfg.Save(a.cfgDir)
	}
}

// showWindow brings the window back from the notification area, or to the
// front.
func (a *App) showWindow() {
	h := a.wnd.Hwnd()
	if a.hidden {
		a.hidden = false
		a.tray.remove()
		if a.cfg.Maximized {
			h.ShowWindow(co.SW_SHOWMAXIMIZED)
		} else {
			h.ShowWindow(co.SW_SHOWNORMAL)
		}
	} else if h.IsIconic() {
		h.ShowWindow(co.SW_RESTORE)
	}
	procSetForegroundWindow.Call(uintptr(h))
	a.refresh()
}

// quit closes todo4win, also when it would stay in the notification area.
func (a *App) quit() {
	a.quitting = true
	a.wnd.Hwnd().PostMessage(co.WM_CLOSE, 0, 0)
}

// ---- state ----

func (a *App) today() store.Date { return store.DateOf(time.Now()) }

func (a *App) opts() store.Options {
	return store.Options{Today: a.today(), DueTodayInMyDay: a.cfg.DueTodayInMyDay, StarredOnTop: a.cfg.StarredOnTop,
		Me: a.me()}
}

// selected returns the selected task, nil for none.
func (a *App) selected() *store.Task {
	if a.task == "" {
		return nil
	}
	return a.data.Task(a.task)
}

// view returns how the open list is shown.
func (a *App) view() *store.View {
	if a.search != "" {
		return &a.searchView
	}
	return a.data.ViewOf(a.sel)
}

func (a *App) viewName() string {
	switch {
	case a.search != "":
		return "Searching for \u201c" + a.search + "\u201d"
	case store.IsSmart(a.sel):
		return store.SmartName(a.sel)
	}
	if l := a.data.List(a.sel); l != nil {
		return l.Name
	}
	return ""
}

func (a *App) viewIcon() rune { return 0 }

// theme returns the background colour of the open list.
func (a *App) theme() uint32 {
	if a.search != "" {
		return themeColor(len(listThemes) - 1)
	}
	return themeColor(a.view().Theme)
}

// accent returns the colour of the stars and circles of the open list.
func (a *App) accent() uint32 {
	if a.search != "" {
		return colors.accent
	}
	return a.accentOf(a.view().Theme)
}

func (a *App) accentOf(theme int) uint32 {
	c := listThemes[max(0, min(theme, len(listThemes)-1))].color
	if darkMode {
		return mix(c, 0xFFFFFF, 35)
	}
	return c
}

// refresh shows everything again after a change.
func (a *App) refresh() {
	if a.search != "" {
		a.sections = a.data.Search(a.search, a.searchView.HideCompleted)
	} else {
		a.sections = a.data.Show(a.sel, a.opts())
	}
	if a.task != "" && a.data.Task(a.task) == nil {
		a.task = ""
	}
	title := appName
	if n := a.viewName(); n != "" {
		title = n + " - " + appName
	}
	a.wnd.Hwnd().SetWindowText(title)
	a.layout()
	a.side.refresh()
	a.tasks.refresh()
	a.detail.refresh()
	a.sugg.refresh()
	invalidate(a.side.ctl.Hwnd())
}

// changed is called after every change of the data: it is saved soon, and
// shown now.
func (a *App) changed() {
	a.markDirty()
	a.refresh()
}

// changedQuiet is changed for typing in the detail pane: the edit boxes
// there are left alone.
func (a *App) changedQuiet() {
	a.markDirty()
	if a.search != "" {
		a.sections = a.data.Search(a.search, a.searchView.HideCompleted)
	} else {
		a.sections = a.data.Show(a.sel, a.opts())
	}
	a.side.refresh()
	a.tasks.rows.refresh()
}

func (a *App) markDirty() {
	a.dirty = true
	a.wnd.Hwnd().SetTimer(timerSave, 500)
}

// save writes the data when it changed.
func (a *App) save() {
	if a.demo {
		a.dirty = false
	}
	if !a.dirty {
		return
	}
	if err := a.data.Save(a.cfgDir); err != nil {
		if !a.saveErr { // once, not for every change
			a.saveErr = true
			a.wnd.Hwnd().MessageBox("Cannot save your lists.\n\n"+err.Error(), appName, co.MB_ICONERROR)
		}
		return
	}
	a.dirty, a.saveErr = false, false
}

// reload reads the file again (Ctrl+R), for changes made by hand.
func (a *App) reload() {
	if a.demo {
		return
	}
	a.detail.commit()
	a.save()
	d, err := store.Load(a.cfgDir)
	if err != nil {
		a.wnd.Hwnd().MessageBox("Cannot read your lists.\n\n"+err.Error(), appName, co.MB_ICONERROR)
		return
	}
	a.data = d
	if !store.IsSmart(a.sel) && d.List(a.sel) == nil {
		a.sel = store.MyDayID
	}
	a.detail.body.shown = ""
	a.refresh()
}

// ---- navigation ----

func (a *App) selectList(id string) {
	a.detail.commit()
	if a.search != "" {
		a.search = ""
		a.side.search.SetText("")
	}
	if id != a.sel {
		a.task = ""
		a.tasks.rows.scroll.pos = 0
	}
	if id != store.MyDayID {
		a.suggest = false
	}
	a.sel = id
	a.tasks.rename.Hwnd().ShowWindow(co.SW_HIDE)
	a.refresh()
}

func (a *App) setSearch(q string) {
	if q == a.search {
		return
	}
	a.search = q
	a.suggest = false
	a.tasks.rows.scroll.pos = 0
	a.refresh()
}

func (a *App) selectTask(id string) {
	if id == a.task && !a.suggest {
		return
	}
	a.detail.commit()
	a.task = id
	if id != "" {
		a.suggest = false
	}
	a.layout()
	a.detail.refresh()
	invalidate(a.tasks.rows.ctl.Hwnd())
}

func (a *App) toggleSidebar() {
	a.cfg.SidebarHidden = !a.cfg.SidebarHidden
	a.layout()
	if !a.cfg.SidebarHidden {
		a.side.layout()
	}
}

func (a *App) toggleSuggestions() {
	a.suggest = !a.suggest
	if a.suggest {
		a.detail.commit()
		a.task = ""
	}
	a.layout()
	a.sugg.refresh()
}

// ---- changes ----

func (a *App) addTask(title string) {
	list := a.sel
	if a.data.List(list) == nil {
		list = store.TasksID
	}
	t := a.data.AddTask(list, title, a.cfg.AddOnTop)
	now := time.Now()
	switch a.sel {
	case store.MyDayID:
		t.MyDay, t.MyDayAt = a.today(), now
	case store.ImportantID:
		t.Important = true
	case store.PlannedID:
		t.Due = a.today()
	}
	a.changed()
	a.tasks.rows.reveal(t)
}

func (a *App) toggleDone(t *store.Task) {
	done := !t.Done
	a.data.SetDone(t, done, time.Now())
	if done && a.cfg.CompletionSound {
		playChime()
	}
	a.changed()
}

func (a *App) toggleImportant(t *store.Task) {
	t.Important = !t.Important
	t.Modified = time.Now()
	a.changed()
}

func (a *App) toggleMyDay(t *store.Task) {
	if t.InMyDay(a.today()) {
		t.MyDay, t.MyDayAt = "", time.Time{}
	} else {
		t.MyDay, t.MyDayAt = a.today(), time.Now()
	}
	t.Modified = time.Now()
	a.changed()
}

func (a *App) setDue(t *store.Task, d store.Date) {
	t.Due = d
	t.Modified = time.Now()
	a.changed()
}

func (a *App) setRemind(t *store.Task, at time.Time) {
	t.Remind, t.Reminded = at, false
	t.Modified = time.Now()
	a.changed()
}

// setRepeat sets the repetition; a task that repeats and has no due date
// is due today, as in To Do.
func (a *App) setRepeat(t *store.Task, r *store.Repeat) {
	t.Repeat = r
	if r != nil && t.Due == "" {
		t.Due = a.today()
		if r.Unit == store.Weeks && len(r.Days) > 0 {
			// The first day of the repetition from today on.
			if !containsDay(r.Days, a.today().Weekday()) {
				t.Due = r.Next(a.today())
			}
		}
	}
	t.Modified = time.Now()
	a.changed()
}

func containsDay(days []time.Weekday, d time.Weekday) bool {
	for _, x := range days {
		if x == d {
			return true
		}
	}
	return false
}

// confirmDelete asks before deleting, when the settings say so.
func (a *App) confirmDelete(what, name string) bool {
	if !a.cfg.ConfirmDelete {
		return true
	}
	id, _ := a.wnd.Hwnd().MessageBox(fmt.Sprintf("\u201c%s\u201d will be permanently deleted.\n\nYou won't be able to undo this action.", name),
		"Delete "+what, co.MB_OKCANCEL|co.MB_ICONWARNING|co.MB_DEFBUTTON2)
	return id == co.ID_OK
}

func (a *App) deleteTask(t *store.Task) {
	if !a.confirmDelete("task", t.Title) {
		return
	}
	// The selection goes to the next task of the list.
	next := ""
	if a.task == t.ID {
		var tasks []*store.Task
		for _, s := range a.sections {
			tasks = append(tasks, s.Tasks...)
		}
		for i, x := range tasks {
			if x == t {
				if i+1 < len(tasks) {
					next = tasks[i+1].ID
				} else if i > 0 {
					next = tasks[i-1].ID
				}
			}
		}
		a.task = ""
	}
	a.data.DeleteTask(t.ID)
	a.changed()
	if next != "" {
		a.selectTask(next)
	}
	a.tasks.rows.ctl.Hwnd().SetFocus()
}

// dropTask handles a task dropped on the sidebar: on a list it moves there,
// on My Day, Important or Planned it gets that.
func (a *App) dropTask(t *store.Task, id string) {
	switch id {
	case store.MyDayID:
		if !t.InMyDay(a.today()) {
			a.toggleMyDay(t)
		}
		return
	case store.ImportantID:
		t.Important = true
	case store.PlannedID:
		if !t.Planned() {
			t.Due = a.today()
		}
	default:
		if a.data.List(id) == nil {
			return
		}
		a.data.MoveTaskTo(t, id)
	}
	t.Modified = time.Now()
	a.changed()
}

func (a *App) newList() {
	l := a.data.AddList("")
	a.changed()
	a.selectList(l.ID)
	if a.cfg.SidebarHidden {
		a.toggleSidebar()
	}
	a.side.list.startRename(l.ID)
}

func (a *App) newGroup() {
	g := a.data.AddGroup("")
	a.changed()
	a.side.list.startRename(g.ID)
}

func (a *App) deleteList(id string) {
	l := a.data.List(id)
	if l == nil || id == store.TasksID {
		return
	}
	if !l.Mine() {
		if !confirm(a.wnd.Hwnd(), "Leave \u201c"+l.Name+"\u201d? It is removed from your lists, and "+
			l.Share.Owner+" has to share it again to give it back.", co.MB_ICONQUESTION) {
			return
		}
	} else if l.Shared() {
		if !confirm(a.wnd.Hwnd(), "\u201c"+l.Name+"\u201d is shared. Deleting it deletes it for everyone "+
			"it is shared with.", co.MB_ICONWARNING) {
			return
		}
	} else if !a.confirmDelete("list", l.Name) {
		return
	}
	a.data.DeleteList(id)
	if a.sel == id {
		a.sel = store.TasksID
		a.task = ""
	}
	a.changed()
}

// openDataFolder shows the folder of todo.json in Explorer.
func (a *App) openDataFolder() {
	if a.demo {
		a.wnd.Hwnd().MessageBox("The demo has no data folder: its lists are made up and not saved.", appName, co.MB_ICONINFORMATION)
		return
	}
	os.MkdirAll(a.cfgDir, 0o700)
	shellOpen(a.wnd.Hwnd(), a.cfgDir)
}
