package store

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func titles(ts []*Task) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.Title)
	}
	return out
}

func TestRepeatNext(t *testing.T) {
	tests := []struct {
		r    *Repeat
		from Date
		want Date
	}{
		{Daily(), "2026-12-31", "2027-01-01"},
		{&Repeat{Every: 3, Unit: Days}, "2026-12-17", "2026-12-20"},
		{Weekly(), "2026-12-17", "2026-12-24"},
		{Weekdays(), "2026-12-18", "2026-12-21"}, // Friday to Monday
		{Weekdays(), "2026-12-15", "2026-12-16"},
		{Weekdays(), "2026-12-19", "2026-12-21"}, // Saturday to Monday
		{&Repeat{Every: 2, Unit: Weeks, Days: []time.Weekday{time.Monday, time.Thursday}}, "2026-12-14", "2026-12-17"},
		{&Repeat{Every: 2, Unit: Weeks, Days: []time.Weekday{time.Monday, time.Thursday}}, "2026-12-17", "2026-12-28"},
		{Monthly(), "2027-01-31", "2027-02-28"},
		{Monthly(), "2026-12-17", "2027-01-17"},
		{Yearly(), "2028-02-29", "2029-02-28"},
	}
	for _, tt := range tests {
		if got := tt.r.Next(tt.from); got != tt.want {
			t.Errorf("%s from %s: got %s, want %s", tt.r, tt.from, got, tt.want)
		}
	}
}

func TestRepeatString(t *testing.T) {
	for r, want := range map[*Repeat]string{
		Daily():    "Daily",
		Weekdays(): "Weekdays",
		Weekly():   "Weekly",
		&Repeat{Every: 2, Unit: Weeks, Days: []time.Weekday{time.Thursday, time.Monday}}: "Every 2 weeks on Mon, Thu",
		&Repeat{Every: 3, Unit: Months}: "Every 3 months",
	} {
		if got := r.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestBuckets(t *testing.T) {
	today := Date("2026-12-17") // a Thursday
	for d, want := range map[Date]Bucket{
		"2026-12-01": Earlier,
		"2026-12-17": Today,
		"2026-12-18": Tomorrow,
		"2026-12-19": ThisWeek,
		"2026-12-20": Later,
	} {
		if got := BucketOf(d, today); got != want {
			t.Errorf("%s: got %s, want %s", d, got, want)
		}
	}
	if got := NextWeek("2026-12-17"); got != "2026-12-21" {
		t.Errorf("next week from Thursday: %s", got)
	}
	if got := NextWeek("2026-12-21"); got != "2026-12-28" {
		t.Errorf("next week from Monday: %s", got)
	}
	now := time.Date(2026, 12, 17, 13, 20, 0, 0, time.Local)
	if got := LaterToday(now); got.Hour() != 17 || got.Minute() != 0 {
		t.Errorf("later today: %v", got)
	}
	if got := DueText("2026-12-18", today); got != "Tomorrow" {
		t.Errorf("due text: %s", got)
	}
	if got := DueText("2027-01-05", today); got != "Tue, Jan 5, 2027" {
		t.Errorf("due text: %s", got)
	}
}

func TestListsAndGroups(t *testing.T) {
	d := New()
	a := d.AddList("Groceries")
	b := d.AddList("Groceries")
	if b.Name != "Groceries (1)" {
		t.Errorf("second name: %s", b.Name)
	}
	g := d.AddGroup("")
	if g.Name != "Untitled group" {
		t.Errorf("group name: %s", g.Name)
	}
	d.MoveList(a.ID, g.ID, 0)
	d.MoveList(b.ID, g.ID, 5)
	if !slices.Equal(g.Lists, []string{a.ID, b.ID}) || !slices.Equal(d.Order, []string{g.ID}) {
		t.Fatalf("after grouping: order %v, group %v", d.Order, g.Lists)
	}
	d.Ungroup(g.ID)
	if !slices.Equal(d.Order, []string{a.ID, b.ID}) || len(d.Groups) != 0 {
		t.Fatalf("after ungroup: %v", d.Order)
	}
	d.AddTask(a.ID, "milk", false)
	d.AddTask(a.ID, "eggs", true)
	c := d.DuplicateList(a.ID)
	if !slices.Equal(d.Order, []string{a.ID, c.ID, b.ID}) {
		t.Errorf("duplicate goes after the original: %v", d.Order)
	}
	if got := titles(d.Show(c.ID, Options{})[0].Tasks); !slices.Equal(got, []string{"eggs", "milk"}) {
		t.Errorf("duplicated tasks: %v", got)
	}
	d.DeleteList(a.ID)
	if d.List(a.ID) != nil || len(d.Tasks) != 2 {
		t.Errorf("delete list leaves %d tasks", len(d.Tasks))
	}
	d.DeleteList(TasksID)
	if d.List(TasksID) == nil {
		t.Error("the Tasks list cannot be deleted")
	}
}

func TestSmartLists(t *testing.T) {
	today := Date("2026-12-17")
	o := Options{Today: today}
	d := New()
	l := d.AddList("Work")
	a := d.AddTask(l.ID, "a", false)
	a.MyDay = today
	b := d.AddTask(TasksID, "b", false)
	b.Important = true
	b.Due = today.AddDays(-2)
	c := d.AddTask(TasksID, "c", false)
	c.Due = today
	e := d.AddTask(l.ID, "e", false)
	e.MyDay = today.AddDays(-1)
	d.SetDone(d.AddTask(l.ID, "done", false), true, time.Now())

	if got := titles(d.Show(MyDayID, o)[0].Tasks); !slices.Equal(got, []string{"a"}) {
		t.Errorf("my day: %v", got)
	}
	o.DueTodayInMyDay = true
	if got := titles(d.Show(MyDayID, o)[0].Tasks); !slices.Equal(got, []string{"a", "c"}) {
		t.Errorf("my day with due today: %v", got)
	}
	if got := d.Count(ImportantID, o); got != 1 {
		t.Errorf("important count %d", got)
	}
	p := d.Show(PlannedID, o)
	if len(p) != 2 || p[0].Title != "Earlier" || p[1].Title != "Today" {
		t.Errorf("planned: %+v", p)
	}
	s := d.Show(l.ID, o)
	if len(s) != 2 || !s[1].Completed || titles(s[1].Tasks)[0] != "done" {
		t.Errorf("list with completed: %+v", s)
	}
	d.ViewOf(l.ID).HideCompleted = true
	if len(d.Show(l.ID, o)) != 1 {
		t.Error("hide completed")
	}
	all := d.Show(AllID, o)
	if len(all) != 3 || all[0].List != TasksID || all[1].List != l.ID {
		t.Errorf("all: %+v", all)
	}
	sug := d.Suggestions(today, time.Now())
	if len(sug) == 0 || sug[0].Title != "Yesterday" || sug[0].Tasks[0] != e {
		t.Errorf("suggestions: %+v", sug)
	}
	if r := d.Search("work E", false); len(r[0].Tasks) != 1 || r[0].Tasks[0] != e {
		t.Errorf("search: %+v", r)
	}
}

func TestSort(t *testing.T) {
	d := New()
	for i, s := range []string{"b", "C", "a"} {
		x := d.AddTask(TasksID, s, false)
		x.Created = time.Date(2026, 1, i+1, 0, 0, 0, 0, time.Local)
	}
	d.Tasks[1].Due = "2026-12-20"
	d.Tasks[2].Due = "2026-12-18"
	d.Tasks[2].Important = true
	check := func(v View, o Options, want ...string) {
		t.Helper()
		*d.ViewOf(TasksID) = v
		if got := titles(d.Show(TasksID, o)[0].Tasks); !slices.Equal(got, want) {
			t.Errorf("%+v: got %v, want %v", v, got, want)
		}
	}
	check(View{}, Options{}, "b", "C", "a")
	check(View{}, Options{StarredOnTop: true}, "a", "b", "C")
	check(View{Sort: ByTitle}, Options{}, "a", "b", "C")
	check(View{Sort: ByTitle, Reverse: true}, Options{}, "C", "b", "a")
	check(View{Sort: ByDueDate}, Options{}, "a", "C", "b")
	check(View{Sort: ByDueDate, Reverse: true}, Options{}, "C", "a", "b")
	check(View{Sort: ByCreated}, Options{}, "a", "C", "b")
	check(View{Sort: ByImportance}, Options{}, "a", "b", "C")
}

func TestRepeatingDone(t *testing.T) {
	d := New()
	x := d.AddTask(TasksID, "water plants", false)
	x.Due = "2026-12-17"
	x.Repeat = Weekly()
	x.Remind = time.Date(2026, 12, 17, 9, 0, 0, 0, time.Local)
	x.Reminded = true
	x.AddStep("kitchen").Done = true
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.Local)
	next := d.SetDone(x, true, now)
	if next == nil || next.Due != "2026-12-24" || next.Remind.Day() != 24 || next.Reminded || next.Steps[0].Done {
		t.Fatalf("next: %+v", next)
	}
	if x.Repeat != nil || !x.Done || d.Tasks[0] != next {
		t.Error("the done one stops repeating, the next one takes its place")
	}
	// Overdue: the next date is after today.
	y := d.AddTask(TasksID, "pay", false)
	y.Due = "2026-12-01"
	y.Repeat = Daily()
	if n := d.SetDone(y, true, now); n.Due != "2026-12-18" {
		t.Errorf("overdue next: %s", n.Due)
	}
}

func TestSteps(t *testing.T) {
	d := New()
	x := d.AddTask(TasksID, "trip", false)
	x.AddStep("passport")
	s := x.AddStep("tickets")
	x.AddStep("  ")
	if len(x.Steps) != 2 {
		t.Fatalf("steps: %d", len(x.Steps))
	}
	n := d.PromoteStep(x, s.ID)
	if len(x.Steps) != 1 || n.Title != "tickets" || d.Tasks[1] != n {
		t.Errorf("promote: %v", titles(d.Tasks))
	}
	d.MoveTaskBefore(n.ID, x.ID)
	if d.Tasks[0] != n {
		t.Error("move before")
	}
}

func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	d := New()
	l := d.AddList("Home")
	x := d.AddTask(l.ID, "paint", false)
	x.Repeat = Weekdays()
	x.MyDay = "2026-12-17"
	if err := d.Save(dir); err != nil {
		t.Fatal(err)
	}
	if err := d.Save(dir); err != nil { // makes the backup
		t.Fatal(err)
	}
	e, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	y := e.Task(x.ID)
	if y == nil || !y.Repeat.IsWeekdays() || y.MyDay != x.MyDay || e.List(l.ID).Name != "Home" {
		t.Fatalf("loaded: %+v", y)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "backups")); len(entries) != 1 {
		t.Errorf("backups: %d", len(entries))
	}
	os.WriteFile(filepath.Join(dir, FileName), []byte("{"), 0o600)
	if _, err := Load(dir); err == nil {
		t.Error("a damaged file is an error")
	}
	// A file without the Tasks list and with a task of a gone list.
	os.WriteFile(filepath.Join(dir, FileName), []byte(`{"tasks":[{"id":"1","list":"gone","title":"x"}]}`), 0o600)
	f, err := Load(dir)
	if err != nil || f.List(TasksID) == nil || f.Tasks[0].List != TasksID {
		t.Errorf("repair: %v", err)
	}
}

// TestDemo checks that the demo fills every smart list and keeps its
// lists in the sidebar.
func TestDemo(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.Local)
	d := Demo(now)
	opts := Options{Today: DateOf(now), DueTodayInMyDay: true, StarredOnTop: true}
	for _, id := range []string{MyDayID, ImportantID, PlannedID, AllID, CompletedID} {
		n := 0
		for _, s := range d.Show(id, opts) {
			n += len(s.Tasks)
		}
		if n == 0 {
			t.Errorf("%s is empty", SmartName(id))
		}
	}
	if len(d.Groups) != 1 || len(d.Groups[0].Lists) != 2 {
		t.Errorf("groups = %+v, want one with two lists", d.Groups)
	}
	shared := 0
	for _, l := range d.Lists {
		if l.Shared() {
			shared++
		}
	}
	if shared != 1 {
		t.Errorf("%d shared lists, want 1", shared)
	}
}

// A category's colour follows from its name alone, the same in every
// client: a colour word first, or else the FNV-1a hash of the name.
func TestCategoryColor(t *testing.T) {
	for name, want := range map[string]string{
		"Blue category": "Blue", "yellow stuff": "Yellow", "RED": "Red",
		"Work": "Blue", "work": "Blue", "Bluebird": "Orange",
	} {
		if got := CategoryColors[CategoryColor(name)]; got != want {
			t.Errorf("CategoryColor(%q) = %s, want %s", name, got, want)
		}
	}
}

func TestCategoriesAndAssignee(t *testing.T) {
	d := New()
	shared := d.AddList("Family")
	shared.Share = &Share{Owner: "anna@example.com", IsOwner: true, Members: []string{"anna@example.com", "tom@example.com"}}
	mine := d.AddList("Mine")
	task := d.AddTask(shared.ID, "Cake", false)
	task.ToggleCategory(" Party ")
	task.ToggleCategory("Red category")
	task.ToggleCategory("party")
	if !slices.Equal(task.Categories, []string{"Red category"}) {
		t.Errorf("categories = %v, want only Red category after toggling Party twice", task.Categories)
	}
	task.ToggleCategory("Errands")
	if got := d.Categories(); len(got) != 7 || got[6] != "Errands" {
		t.Errorf("Categories() = %v, want the defaults and Errands", got)
	}
	if s := d.Search("errands", false); len(s) == 0 || len(s[0].Tasks) != 1 {
		t.Errorf("searching a category found %v", s)
	}

	task.Assignee = "Tom@example.com"
	o := Options{Today: "2026-12-17", Me: "tom@example.com"}
	if n := d.Count(AssignedID, o); n != 1 {
		t.Errorf("Assigned to me counts %d, want 1", n)
	}
	if n := d.Count(AssignedID, Options{Today: "2026-12-17"}); n != 0 {
		t.Errorf("Assigned to me without an account counts %d", n)
	}
	d.SetDone(task, true, time.Now())
	if s := d.Show(AssignedID, o); len(s) != 2 || !s[1].Completed {
		t.Errorf("a completed task assigned to me shows as %+v", s)
	}
	c := task.Copy()
	c.Categories[0] = "changed"
	if task.Categories[0] != "Red category" {
		t.Error("a copy shares its categories with the task")
	}
	d.MoveTaskTo(task, mine.ID)
	if task.List != mine.ID || task.Assignee != "" {
		t.Errorf("moved to an unshared list: list %s, assignee %q", task.List, task.Assignee)
	}
}
