//go:build windows

package ui

// The popup menus: of a task, of a list (the "..." button), of sorting, of
// a group, of the settings button, and the menus of the due date, the
// reminder and the repetition in the detail pane.

import (
	"time"

	"github.com/maussoft/todo4win/internal/store"
	"github.com/rodrigocfd/windigo/win"
)

// taskMenu is the right-click menu of a task.
func (a *App) taskMenu(t *store.Task, pt win.POINT) {
	const (
		mMyDay = iota + 1
		mImportant
		mDone
		mDueToday
		mDueTomorrow
		mDuePick
		mDueRemove
		mNewList
		mDelete
		mMoveFirst     = 1000
		mCategoryFirst = 2000
		mAssignFirst   = 3000
	)
	today := a.today()
	myDay := "Add to My Day"
	if t.InMyDay(today) {
		myDay = "Remove from My Day"
	}
	important := "Mark as important"
	if t.Important {
		important = "Remove importance"
	}
	done := "Mark as completed"
	if t.Done {
		done = "Mark as not completed"
	}
	lists := append([]*store.List{a.data.List(store.TasksID)}, a.data.UserLists()...)
	move := newMenu()
	for i, l := range lists {
		move.item(uint16(mMoveFirst+i), l.Name, l.ID != t.List)
	}
	m := newMenu().
		item(mMyDay, myDay, true).
		item(mImportant, important, true).
		item(mDone, done, true).
		sep().
		item(mDueToday, "Due today", t.Due != today).
		item(mDueTomorrow, "Due tomorrow", t.Due != today.AddDays(1)).
		item(mDuePick, "Pick a date...", true)
	if t.Due != "" {
		m.item(mDueRemove, "Remove due date", true)
	}
	cats := newMenu()
	catNames := a.categoryItems(cats, t, mCategoryFirst)
	m.sep().sub("Categories", cats, true)
	var members []string
	if a.canAssign(t) {
		assign := newMenu()
		members = a.assignItems(assign, t, mAssignFirst)
		m.sub("Assign to", assign, true)
	}
	m.sep().
		item(mNewList, "Create new list from this task", true).
		sub("Move task to", move, len(lists) > 1).
		sep().
		item(mDelete, "Delete task", true)
	id := m.show(a.wnd.Hwnd(), pt)
	if a.pickCategory(t, id, catNames, mCategoryFirst) || a.pickAssignee(t, id, members, mAssignFirst) {
		return
	}
	switch {
	case id == mMyDay:
		a.toggleMyDay(t)
	case id == mImportant:
		a.toggleImportant(t)
	case id == mDone:
		a.toggleDone(t)
	case id == mDueToday:
		a.setDue(t, today)
	case id == mDueTomorrow:
		a.setDue(t, today.AddDays(1))
	case id == mDuePick:
		if d, ok := a.pickDate("Pick a date", t.Due); ok {
			a.setDue(t, d)
		}
	case id == mDueRemove:
		a.setDue(t, "")
	case id == mNewList:
		l := a.data.AddList(t.Title)
		a.data.MoveTaskTo(t, l.ID)
		t.Modified = time.Now()
		a.changed()
		a.selectList(l.ID)
	case id == mDelete:
		a.deleteTask(t)
	case id >= mMoveFirst && int(id-mMoveFirst) < len(lists):
		a.data.MoveTaskTo(t, lists[id-mMoveFirst].ID)
		t.Modified = time.Now()
		a.changed()
	}
}

// sortItems fills a menu with the ways to sort; My Day has "Added to My
// Day" too.
func (a *App) sortItems(m *menuBuilder, first uint16) []store.Sort {
	sorts := []store.Sort{store.ByImportance, store.ByDueDate}
	if a.sel == store.MyDayID {
		sorts = append(sorts, store.ByMyDay)
	}
	sorts = append(sorts, store.ByTitle, store.ByCreated)
	cur := a.view().Sort
	for i, s := range sorts {
		m.check(first+uint16(i), store.SortName(s), s == cur)
	}
	return sorts
}

// sortMenu is the menu of the Sort button.
func (a *App) sortMenu(pt win.POINT) {
	m := newMenu()
	sorts := a.sortItems(m, 1)
	v := a.view()
	if v.Sort != "" {
		m.sep().
			item(100, "Reverse sort order", true).
			item(101, "Remove sort", true)
	}
	a.applySort(m.show(a.wnd.Hwnd(), pt), sorts, 1)
}

func (a *App) applySort(id uint16, sorts []store.Sort, first uint16) {
	v := a.view()
	switch {
	case id == 100:
		v.Reverse = !v.Reverse
	case id == 101:
		v.Sort, v.Reverse = "", false
	case id >= first && int(id-first) < len(sorts):
		v.Sort, v.Reverse = sorts[id-first], false
	default:
		return
	}
	a.changed()
}

// listMenu is the menu of the "..." button of a list, and of a list in
// the sidebar.
func (a *App) listMenu(pt win.POINT) {
	if a.search != "" {
		hide := "Hide completed tasks"
		if a.searchView.HideCompleted {
			hide = "Show completed tasks"
		}
		if newMenu().item(1, hide, true).show(a.wnd.Hwnd(), pt) == 1 {
			a.searchView.HideCompleted = !a.searchView.HideCompleted
			a.refresh()
		}
		return
	}
	const (
		mRename = iota + 200
		mPrint
		mEmail
		mHide
		mDuplicate
		mDelete
		mThemeFirst = 300
		mGroupFirst = 400
		mUngroup    = 499
		mSortFirst  = 1
	)
	const (
		mShare = 210
		mIcon  = 211
	)
	l := a.data.List(a.sel)
	user := l != nil && a.sel != store.TasksID
	mine := l == nil || l.Mine()
	v := a.view()
	sortMenu := newMenu()
	sorts := a.sortItems(sortMenu, mSortFirst)
	if v.Sort != "" {
		sortMenu.sep().item(100, "Reverse sort order", true).item(101, "Remove sort", true)
	}
	themes := newMenu()
	for i, t := range listThemes {
		themes.check(uint16(mThemeFirst+i), t.name, i == v.Theme)
	}
	m := newMenu()
	if user && mine {
		m.item(mRename, "Rename list", true).
			item(mIcon, "Change icon...", true)
	}
	if user && a.signedIn() {
		share := "Share list..."
		if l.Shared() {
			share = "Sharing..."
		}
		m.item(mShare, share, true)
	}
	m.sub("Sort by", sortMenu, a.sel != store.CompletedID).
		sub("Change theme", themes, true)
	var groups []*store.Group
	if user {
		moveTo := newMenu()
		cur := a.data.GroupOf(a.sel)
		for i, g := range a.data.Groups {
			moveTo.check(uint16(mGroupFirst+i), g.Name, g == cur)
			groups = append(groups, g)
		}
		if cur != nil {
			moveTo.sep().item(mUngroup, "Remove from group", true)
		}
		m.sub("Move list to...", moveTo, len(groups) > 0)
	}
	m.sep().
		item(mPrint, "Print list", true).
		item(mEmail, "Email list", true)
	switch a.sel {
	case store.PlannedID, store.ImportantID, store.CompletedID:
	default:
		hide := "Hide completed tasks"
		if v.HideCompleted {
			hide = "Show completed tasks"
		}
		m.item(mHide, hide, true)
	}
	if user {
		del := "Delete list"
		if !mine {
			del = "Leave list"
		}
		m.sep().
			item(mDuplicate, "Duplicate list", true).
			item(mDelete, del, true)
	}
	id := m.show(a.wnd.Hwnd(), pt)
	switch {
	case id == mRename:
		a.tasks.startRename()
	case id == mIcon:
		a.changeIcon(a.sel)
	case id == mShare:
		a.shareList(a.sel)
	case id == mPrint:
		a.printList()
	case id == mEmail:
		a.emailList()
	case id == mHide:
		v.HideCompleted = !v.HideCompleted
		a.changed()
	case id == mDuplicate:
		c := a.data.DuplicateList(a.sel)
		a.changed()
		a.selectList(c.ID)
	case id == mDelete:
		a.deleteList(a.sel)
	case id >= mThemeFirst && int(id-mThemeFirst) < len(listThemes):
		v.Theme = int(id - mThemeFirst)
		a.changed()
	case id == mUngroup:
		a.data.MoveList(a.sel, "", len(a.data.Order))
		a.changed()
	case id >= mGroupFirst && int(id-mGroupFirst) < len(groups):
		g := groups[id-mGroupFirst]
		a.data.MoveList(a.sel, g.ID, len(g.Lists))
		g.Collapsed = false
		a.changed()
	default:
		a.applySort(id, sorts, mSortFirst)
	}
}

// groupMenu is the right-click menu of a group.
func (a *App) groupMenu(id string, pt win.POINT) {
	switch newMenu().
		item(1, "Rename group", true).
		item(2, "Ungroup lists", true).
		show(a.wnd.Hwnd(), pt) {
	case 1:
		a.side.list.startRename(id)
	case 2:
		a.data.Ungroup(id)
		a.changed()
	}
}

// settingsMenu is the menu of the settings button.
func (a *App) settingsMenu(pt win.POINT) {
	const (
		mSettings = iota + 1
		mFolder
		mReload
		mHelp
		mUpdate
		mAbout
		mQuit
		mSignIn
		mSignOut
		mSync
		mStatus
	)
	m := newMenu().item(mSettings, "Settings...", true)
	if a.signedIn() {
		m.sep().
			item(mStatus, a.cfg.Account.Email, false).
			item(mStatus, a.syncStatus(), false).
			item(mSync, "Sync now\tCtrl+R", true).
			item(mSignOut, "Sign out", true).
			sep().
			item(mReload, "Reload lists", true)
	} else {
		m.item(mSignIn, "Sign in to sync...", true).
			sep().
			item(mReload, "Reload lists\tCtrl+R", true)
	}
	switch m.
		item(mFolder, "Open data folder", true).
		sep().
		item(mHelp, "Help\tF1", true).
		item(mUpdate, "Check for updates...", true).
		item(mAbout, "About "+appName, true).
		sep().
		item(mQuit, "Exit\tCtrl+Q", true).
		show(a.wnd.Hwnd(), pt) {
	case mSettings:
		a.showSettings()
	case mFolder:
		a.openDataFolder()
	case mReload:
		a.reload()
	case mSignIn:
		a.signIn()
	case mSignOut:
		a.signOut(true)
	case mSync:
		a.syncNow()
	case mHelp:
		shellOpen(a.wnd.Hwnd(), repoURL+"#readme")
	case mUpdate:
		a.checkForUpdates()
	case mAbout:
		showAbout(a)
	case mQuit:
		a.quit()
	}
}

// dueMenu is the menu of "Add due date".
func (a *App) dueMenu(t *store.Task, pt win.POINT) {
	today := a.today()
	next := store.NextWeek(today)
	m := newMenu().
		item(1, "Today ("+today.Time().Format("Mon")+")", true).
		item(2, "Tomorrow ("+today.AddDays(1).Time().Format("Mon")+")", true).
		item(3, "Next week ("+next.Time().Format("Mon")+")", true).
		sep().
		item(4, "Pick a date...", true)
	if t.Due != "" {
		m.sep().item(5, "Remove due date", true)
	}
	switch m.show(a.wnd.Hwnd(), pt) {
	case 1:
		a.setDue(t, today)
	case 2:
		a.setDue(t, today.AddDays(1))
	case 3:
		a.setDue(t, next)
	case 4:
		if d, ok := a.pickDate("Pick a date", t.Due); ok {
			a.setDue(t, d)
		}
	case 5:
		a.setDue(t, "")
	}
}

// remindMenu is the menu of "Remind me".
func (a *App) remindMenu(t *store.Task, pt win.POINT) {
	now := time.Now()
	today := a.today()
	later := store.LaterToday(now)
	tomorrow := store.At(today.AddDays(1), 9, 0)
	next := store.At(store.NextWeek(today), 9, 0)
	m := newMenu()
	if store.DateOf(later) == today {
		m.item(1, "Later today ("+later.Format("3:04 PM")+")", true)
	}
	m.item(2, "Tomorrow ("+tomorrow.Format("Mon, 3:04 PM")+")", true).
		item(3, "Next week ("+next.Format("Mon, 3:04 PM")+")", true).
		sep().
		item(4, "Pick a date & time...", true)
	if !t.Remind.IsZero() {
		m.sep().item(5, "Remove reminder", true)
	}
	switch m.show(a.wnd.Hwnd(), pt) {
	case 1:
		a.setRemind(t, later)
	case 2:
		a.setRemind(t, tomorrow)
	case 3:
		a.setRemind(t, next)
	case 4:
		if at, ok := a.pickDateTime(t.Remind); ok {
			a.setRemind(t, at)
		}
	case 5:
		a.setRemind(t, time.Time{})
	}
}

// repeatMenu is the menu of "Repeat".
func (a *App) repeatMenu(t *store.Task, pt win.POINT) {
	presets := []*store.Repeat{store.Daily(), store.Weekdays(), store.Weekly(), store.Monthly(), store.Yearly()}
	cur := t.Repeat.String()
	m := newMenu()
	for i, r := range presets {
		m.check(uint16(i+1), r.String(), r.String() == cur)
	}
	m.sep().item(10, "Custom...", true)
	if t.Repeat != nil {
		m.sep().item(11, "Never repeat", true)
	}
	switch id := m.show(a.wnd.Hwnd(), pt); {
	case id >= 1 && int(id) <= len(presets):
		a.setRepeat(t, presets[id-1])
	case id == 10:
		if r, ok := a.customRepeat(t.Repeat); ok {
			a.setRepeat(t, r)
		}
	case id == 11:
		a.setRepeat(t, nil)
	}
}
