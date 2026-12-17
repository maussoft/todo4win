package store

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// The smart lists, by ID. Tasks is a real list, TasksID.
const (
	MyDayID     = "myday"
	ImportantID = "important"
	PlannedID   = "planned"
	AllID       = "all"
	CompletedID = "completed"
	// AssignedID is Assigned to me: the tasks of shared lists that are
	// assigned to the signed in account.
	AssignedID = "assigned"
)

// IsSmart tells whether id is a smart list (the Tasks list is not).
func IsSmart(id string) bool {
	switch id {
	case MyDayID, ImportantID, PlannedID, AssignedID, AllID, CompletedID:
		return true
	}
	return false
}

// SmartName returns the name of a smart list.
func SmartName(id string) string {
	return map[string]string{MyDayID: "My Day", ImportantID: "Important", PlannedID: "Planned", AssignedID: "Assigned to me",
		AllID: "All", CompletedID: "Completed"}[id]
}

// Sort is the order a list is sorted in; empty is the manual order.
type Sort string

const (
	ByImportance Sort = "importance"
	ByDueDate    Sort = "due"
	ByMyDay      Sort = "myday" // Added to My Day
	ByTitle      Sort = "title" // Alphabetically
	ByCreated    Sort = "created"
)

// SortName is the text of the sort in the menu and above the tasks.
func SortName(s Sort) string {
	return map[Sort]string{ByImportance: "Importance", ByDueDate: "Due date", ByMyDay: "Added to My Day",
		ByTitle: "Alphabetically", ByCreated: "Creation date"}[s]
}

// ViewOf returns how a list or smart list is shown; never nil.
func (d *Data) ViewOf(id string) *View {
	if l := d.List(id); l != nil {
		return &l.View
	}
	if d.Smart == nil {
		d.Smart = map[string]*View{}
	}
	v := d.Smart[id]
	if v == nil {
		// The smart lists each have their own colour at first.
		v = &View{Theme: map[string]int{MyDayID: 7, ImportantID: 2, PlannedID: 6, AssignedID: 5, AllID: 8, CompletedID: 5}[id]}
		d.Smart[id] = v
	}
	return v
}

// Options are the settings that change what the lists show.
type Options struct {
	Today Date
	// DueTodayInMyDay shows the open tasks that are due today in My Day.
	DueTodayInMyDay bool
	// StarredOnTop puts important tasks first in the manual order.
	StarredOnTop bool
	// Me is the signed in account's address, for Assigned to me; empty
	// without an account.
	Me string
}

// AssignedTo tells whether a task is assigned to me.
func (o Options) AssignedTo(t *Task) bool {
	return o.Me != "" && strings.EqualFold(t.Assignee, o.Me)
}

// Section is a part of a list: the open tasks, a section of Planned, a list
// of All, or the completed tasks.
type Section struct {
	Title string // empty for the open tasks of a list
	Tasks []*Task
	// Completed tells it is the Completed section, which can be folded.
	Completed bool
	// List is set for a section that is one list (in All and Completed).
	List string
}

// Count returns the number of open tasks in a list or smart list, as the
// sidebar shows it.
func (d *Data) Count(id string, o Options) int {
	n := 0
	for _, t := range d.Tasks {
		if !t.Done && d.inSmart(t, id, o) {
			n++
		}
	}
	return n
}

// inSmart tells whether an open task belongs to a list or smart list.
func (d *Data) inSmart(t *Task, id string, o Options) bool {
	switch id {
	case MyDayID:
		return t.InMyDay(o.Today) || (o.DueTodayInMyDay && t.Due == o.Today)
	case ImportantID:
		return t.Important
	case PlannedID:
		return t.Planned()
	case AssignedID:
		return o.AssignedTo(t)
	case AllID:
		return true
	case CompletedID:
		return false
	}
	return t.List == id
}

// Show returns the sections of a list or smart list.
func (d *Data) Show(id string, o Options) []Section {
	v := d.ViewOf(id)
	var open, done []*Task
	for _, t := range d.Tasks {
		switch {
		case !t.Done && d.inSmart(t, id, o):
			open = append(open, t)
		case t.Done && id == MyDayID && (t.InMyDay(o.Today) || (o.DueTodayInMyDay && t.Due == o.Today)):
			done = append(done, t)
		case t.Done && (id == CompletedID || id == AllID || t.List == id || (id == AssignedID && o.AssignedTo(t))):
			done = append(done, t)
		}
	}
	d.sortTasks(open, *v, o)
	slices.SortStableFunc(done, func(a, b *Task) int { return b.DoneAt.Compare(a.DoneAt) })

	var out []Section
	switch id {
	case PlannedID:
		// Sections by date, each in date order; no completed tasks.
		if v.Sort == "" {
			slices.SortStableFunc(open, func(a, b *Task) int { return cmp.Compare(a.PlannedDate(), b.PlannedDate()) })
		}
		for b := Earlier; b <= Later; b++ {
			var ts []*Task
			for _, t := range open {
				if BucketOf(t.PlannedDate(), o.Today) == b {
					ts = append(ts, t)
				}
			}
			if len(ts) > 0 {
				out = append(out, Section{Title: b.String(), Tasks: ts})
			}
		}
		return out
	case AllID:
		out = d.byList(open, false)
		if len(done) > 0 && !v.HideCompleted {
			out = append(out, Section{Title: "Completed", Tasks: done, Completed: true})
		}
		return out
	case CompletedID:
		return d.byList(done, true)
	case ImportantID:
		return []Section{{Tasks: open}}
	}
	out = []Section{{Tasks: open}}
	if len(done) > 0 && !v.HideCompleted {
		out = append(out, Section{Title: "Completed", Tasks: done, Completed: true})
	}
	return out
}

// byList cuts tasks into a section per list, in the order of the sidebar.
func (d *Data) byList(tasks []*Task, completed bool) []Section {
	var out []Section
	lists := append([]*List{d.List(TasksID)}, d.UserLists()...)
	for _, l := range lists {
		var ts []*Task
		for _, t := range tasks {
			if t.List == l.ID {
				ts = append(ts, t)
			}
		}
		if len(ts) > 0 {
			out = append(out, Section{Title: l.Name, Tasks: ts, List: l.ID, Completed: completed})
		}
	}
	return out
}

// sortTasks sorts tasks, which are in the manual order.
func (d *Data) sortTasks(tasks []*Task, v View, o Options) {
	var f func(a, b *Task) int
	switch v.Sort {
	case ByImportance:
		f = func(a, b *Task) int { return boolCmp(b.Important, a.Important) }
	case ByDueDate:
		// Tasks without a due date go last, also in reverse.
		f = func(a, b *Task) int {
			switch {
			case a.Due == b.Due:
				return 0
			case a.Due == "":
				return 1
			case b.Due == "":
				return -1
			}
			return cmp.Compare(a.Due, b.Due)
		}
	case ByMyDay:
		f = func(a, b *Task) int { return b.MyDayAt.Compare(a.MyDayAt) }
	case ByTitle:
		f = func(a, b *Task) int { return cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) }
	case ByCreated:
		f = func(a, b *Task) int { return b.Created.Compare(a.Created) }
	}
	if f != nil {
		g := f
		if v.Reverse {
			g = func(a, b *Task) int {
				if v.Sort == ByDueDate && (a.Due == "") != (b.Due == "") {
					return f(a, b)
				}
				return -f(a, b)
			}
		}
		slices.SortStableFunc(tasks, g)
	}
	if o.StarredOnTop {
		slices.SortStableFunc(tasks, func(a, b *Task) int { return boolCmp(b.Important, a.Important) })
	}
}

func boolCmp(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// Search finds the tasks whose title, note or steps contain all words of
// the query, case ignored. The open ones come first, then a Completed
// section, unless hideCompleted.
func (d *Data) Search(query string, hideCompleted bool) []Section {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil
	}
	var open, done []*Task
	for _, t := range d.Tasks {
		text := strings.ToLower(t.Title + "\n" + t.Note + "\n" + strings.Join(t.Categories, "\n"))
		for _, s := range t.Steps {
			text += "\n" + strings.ToLower(s.Title)
		}
		if l := d.List(t.List); l != nil {
			text += "\n" + strings.ToLower(l.Name)
		}
		ok := true
		for _, w := range words {
			if !strings.Contains(text, w) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		if t.Done {
			done = append(done, t)
		} else {
			open = append(open, t)
		}
	}
	out := []Section{{Tasks: open}}
	if len(done) > 0 && !hideCompleted {
		slices.SortStableFunc(done, func(a, b *Task) int { return b.DoneAt.Compare(a.DoneAt) })
		out = append(out, Section{Title: "Completed", Tasks: done, Completed: true})
	}
	return out
}

// Suggestions are the tasks the light bulb of My Day offers, in sections:
// left over from an earlier My Day, overdue, due soon, and recently added.
// A task is in one section only, and never when it is in My Day already.
func (d *Data) Suggestions(today Date, now time.Time) []Section {
	seen := map[string]bool{}
	pick := func(title string, ok func(t *Task) bool, less func(a, b *Task) int) []Section {
		var ts []*Task
		for _, t := range d.Tasks {
			if !t.Done && !seen[t.ID] && !t.InMyDay(today) && ok(t) {
				ts = append(ts, t)
			}
		}
		if less != nil {
			slices.SortStableFunc(ts, less)
		}
		if len(ts) > 10 && title == "Recently added" {
			ts = ts[:10]
		}
		for _, t := range ts {
			seen[t.ID] = true
		}
		if len(ts) == 0 {
			return nil
		}
		return []Section{{Title: title, Tasks: ts}}
	}
	byDue := func(a, b *Task) int { return cmp.Compare(a.Due, b.Due) }
	var out []Section
	out = append(out, pick("Yesterday", func(t *Task) bool { return t.MyDay == today.AddDays(-1) }, nil)...)
	out = append(out, pick("Earlier", func(t *Task) bool { return t.MyDay != "" && t.MyDay < today.AddDays(-1) }, nil)...)
	out = append(out, pick("Overdue", func(t *Task) bool { return t.Due != "" && t.Due < today }, byDue)...)
	out = append(out, pick("Upcoming", func(t *Task) bool { return t.Due != "" && t.Due >= today && t.Due <= today.AddDays(7) }, byDue)...)
	out = append(out, pick("Recently added", func(t *Task) bool { return now.Sub(t.Created) < 7*24*time.Hour },
		func(a, b *Task) int { return b.Created.Compare(a.Created) })...)
	return out
}

// DueReminders returns the tasks whose reminder is due at now and was not
// shown yet.
func (d *Data) DueReminders(now time.Time) []*Task {
	var out []*Task
	for _, t := range d.Tasks {
		if !t.Done && !t.Remind.IsZero() && !t.Reminded && !t.Remind.After(now) {
			out = append(out, t)
		}
	}
	return out
}

// NextReminder returns the first reminder after now that is still to be
// shown, zero when there is none.
func (d *Data) NextReminder() time.Time {
	var next time.Time
	for _, t := range d.Tasks {
		if !t.Done && !t.Remind.IsZero() && !t.Reminded && (next.IsZero() || t.Remind.Before(next)) {
			next = t.Remind
		}
	}
	return next
}
