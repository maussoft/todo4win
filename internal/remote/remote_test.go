package remote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maussoft/todo4win/internal/store"
)

// fake is a task server as task.yaml describes it, for one customer with
// one mailbox, in memory.
type fake struct {
	mu     sync.Mutex
	lists  map[int64]*WireList
	groups map[int64]*WireGroup
	tasks  map[int64]*WireTask
	log    []string // "list:1", "task:3", ...; the cursor is its length
	next   int64
	ahead  time.Duration // how far the server's clock runs ahead of the test's
}

func newFake() *fake {
	return &fake{lists: map[int64]*WireList{}, groups: map[int64]*WireGroup{}, tasks: map[int64]*WireTask{}}
}

func (f *fake) id() int64 { f.next++; return f.next }

func (f *fake) changed(kind string, id int64) {
	f.log = append(f.log, kind+":"+strconv.FormatInt(id, 10))
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer secret" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/task/"), "/")
	entity, n := parts[0], int64(0)
	if len(parts) > 1 {
		n, _ = strconv.ParseInt(parts[1], 10, 64)
	}
	var body map[string]json.RawMessage
	if r.Body != nil {
		json.NewDecoder(r.Body).Decode(&body)
	}
	str := func(k string) (string, bool) {
		v, ok := body[k]
		var s string
		json.Unmarshal(v, &s)
		return s, ok
	}
	out := func(v any) { json.NewEncoder(w).Encode(v) }
	clock := time.Now().Add(f.ahead).UTC()
	now := clock.Format(time.RFC3339)
	// changedAt moves onto the server's clock by sentAt, capped at now, as
	// the real server does.
	if at, ok := str("changedAt"); ok && at != "" {
		c, _ := time.Parse(time.RFC3339, at)
		if sent, ok := str("sentAt"); ok {
			s, _ := time.Parse(time.RFC3339Nano, sent)
			c = c.Add(clock.Sub(s))
		}
		if c.After(clock) {
			c = clock
		}
		body["changedAt"], _ = json.Marshal(c.UTC().Format(time.RFC3339))
	}

	switch entity + " " + r.Method {
	case "change GET":
		since, _ := strconv.Atoi(r.URL.Query().Get("since"))
		ch := Changes{Cursor: int64(len(f.log))}
		seen := map[string]bool{}
		for _, e := range f.log[min(since, len(f.log)):] {
			if seen[e] {
				continue
			}
			seen[e] = true
			kind, num, _ := strings.Cut(e, ":")
			id, _ := strconv.ParseInt(num, 10, 64)
			switch kind {
			case "list":
				ch.Lists = append(ch.Lists, *f.lists[id])
			case "group":
				ch.Groups = append(ch.Groups, *f.groups[id])
			case "task":
				ch.Tasks = append(ch.Tasks, *f.tasks[id])
			}
		}
		out(ch)
	case "list POST":
		fed, _ := str("federationId")
		for _, l := range f.lists {
			if l.FederationID == fed {
				out(l)
				return
			}
		}
		l := &WireList{ListID: f.id(), MailboxID: n, FederationID: fed, OwnerEmail: "me@103mail.test", IsOwner: true,
			Members: []WireMember{{Email: "me@103mail.test"}}, CreatedAt: now}
		f.lists[l.ListID] = l
		f.editList(l, body)
		out(l)
	case "list PUT":
		l := f.lists[n]
		if l == nil || l.Deleted {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.editList(l, body)
		out(l)
	case "list DELETE":
		l := f.lists[n]
		if l == nil || l.Deleted {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		l.Deleted = true
		f.changed("list", n)
		for _, t := range f.tasks {
			if t.ListID == n && !t.Deleted {
				t.Deleted = true
				f.changed("task", t.TaskID)
			}
		}
		out(true)
	case "group POST", "group PUT":
		g := f.groups[n]
		if r.Method == http.MethodPost {
			g = &WireGroup{GroupID: f.id()}
			f.groups[g.GroupID] = g
		} else if g == nil || g.Deleted {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		json.Unmarshal(body["name"], &g.Name)
		json.Unmarshal(body["position"], &g.Position)
		json.Unmarshal(body["collapsed"], &g.Collapsed)
		f.changed("group", g.GroupID)
		out(g)
	case "group DELETE":
		g := f.groups[n]
		g.Deleted = true
		f.changed("group", n)
		for _, l := range f.lists {
			if l.GroupID == n {
				l.GroupID = 0
				f.changed("list", l.ListID)
			}
		}
		out(true)
	case "task POST":
		fed, _ := str("federationId")
		for _, t := range f.tasks {
			if t.FederationID == fed {
				out(t)
				return
			}
		}
		t := &WireTask{TaskID: f.id(), ListID: n, FederationID: fed, CreatedAt: now, CreatedBy: "me@103mail.test"}
		f.tasks[t.TaskID] = t
		f.editTask(t, body, now)
		out(t)
	case "task PUT":
		t := f.tasks[n]
		if t == nil || t.Deleted {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		at, _ := str("changedAt")
		if at != "" && at < t.ChangedAt {
			out(t) // an older change loses
			return
		}
		var list int64
		json.Unmarshal(body["listId"], &list)
		if list != 0 && list != t.ListID {
			t.Deleted = true
			f.changed("task", t.TaskID)
			c := *t
			c.TaskID, c.ListID, c.Deleted, c.FederationID = f.id(), list, false, store.NewUUID()
			t = &c
			f.tasks[t.TaskID] = t
		}
		f.editTask(t, body, now)
		out(t)
	case "task DELETE":
		t := f.tasks[n]
		if t == nil || t.Deleted {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		t.Deleted = true
		f.changed("task", n)
		out(true)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fake) editList(l *WireList, body map[string]json.RawMessage) {
	if v, ok := body["name"]; ok {
		json.Unmarshal(v, &l.Name)
	}
	json.Unmarshal(body["groupId"], &l.GroupID)
	json.Unmarshal(body["position"], &l.Position)
	json.Unmarshal(body["theme"], &l.Theme)
	json.Unmarshal(body["sortBy"], &l.SortBy)
	json.Unmarshal(body["sortReverse"], &l.SortReverse)
	json.Unmarshal(body["hideCompleted"], &l.HideCompleted)
	f.changed("list", l.ListID)
}

func (f *fake) editTask(t *WireTask, body map[string]json.RawMessage, now string) {
	var in TaskInput
	b, _ := json.Marshal(body)
	json.Unmarshal(b, &in)
	t.Title, t.Note, t.IsImportant, t.IsDone = in.Title, in.Note, in.IsImportant, in.IsDone
	t.DueDate, t.Repeat, t.Steps, t.Position = in.DueDate, in.Repeat, in.Steps, in.Position
	if in.Categories != nil {
		t.Categories = *in.Categories
	}
	if in.Assignee != nil {
		t.Assignee = nil
		if *in.Assignee != "" {
			a := *in.Assignee
			t.Assignee = &a
		}
	}
	t.MyDay, t.RemindAt = in.MyDay, in.RemindAt
	if in.IsDone && t.DoneAt == nil {
		t.DoneAt = &now
	} else if !in.IsDone {
		t.DoneAt = nil
	}
	t.ChangedAt = in.ChangedAt
	if t.ChangedAt == "" {
		t.ChangedAt = now
	}
	t.ChangedBy = "me@103mail.test"
	f.changed("task", t.TaskID)
}

// syncAll runs rounds until one sends nothing.
func syncAll(t *testing.T, d *store.Data, c *Client) {
	t.Helper()
	for range 5 {
		r := Plan(d, 1, 2)
		res := c.Run(context.Background(), r)
		if res.Err != nil {
			t.Fatalf("sync: %v", res.Err)
		}
		Apply(d, r, res)
		if len(r.Ops) == 0 && !r.First {
			return
		}
	}
	t.Fatal("sync does not settle")
}

func titles(d *store.Data, list string) []string {
	var out []string
	for _, t := range d.Tasks {
		if t.List == list {
			out = append(out, t.Title)
		}
	}
	return out
}

func listByName(d *store.Data, name string) *store.List {
	for _, l := range d.Lists {
		if l.Name == name {
			return l
		}
	}
	return nil
}

func TestTwoComputersConverge(t *testing.T) {
	srv := httptest.NewServer(newFake())
	defer srv.Close()
	c := New(srv.URL, "secret")

	// Computer A has lists before it signs in.
	a := store.New()
	groc := a.AddList("Groceries")
	a.AddTask(groc.ID, "Milk", false)
	a.AddTask(groc.ID, "Bread", false)
	a.AddTask(store.TasksID, "Call mom", false)
	g := a.AddGroup("Home")
	a.MoveList(groc.ID, g.ID, 0)
	syncAll(t, a, c)

	// Computer B has a Groceries list with Milk as well: it is matched,
	// not doubled.
	b := store.New()
	bg := b.AddList("Groceries")
	b.AddTask(bg.ID, "Milk", false)
	b.AddTask(bg.ID, "Eggs", false)
	syncAll(t, b, c)
	syncAll(t, a, c)

	for name, d := range map[string]*store.Data{"A": a, "B": b} {
		l := listByName(d, "Groceries")
		if l == nil {
			t.Fatalf("%s: no Groceries", name)
		}
		got := titles(d, l.ID)
		slices.Sort(got)
		if !slices.Equal(got, []string{"Bread", "Eggs", "Milk"}) {
			t.Errorf("%s: Groceries has %v", name, got)
		}
		if got := titles(d, store.TasksID); !slices.Equal(got, []string{"Call mom"}) {
			t.Errorf("%s: Tasks has %v", name, got)
		}
		if gr := d.GroupOf(l.ID); gr == nil || gr.Name != "Home" {
			t.Errorf("%s: Groceries is not in Home", name)
		}
		if n := len(d.Lists); n != 2 {
			t.Errorf("%s: %d lists", name, n)
		}
	}
}

func TestChangesTravelBothWays(t *testing.T) {
	srv := httptest.NewServer(newFake())
	defer srv.Close()
	c := New(srv.URL, "secret")
	a, b := store.New(), store.New()
	l := a.AddList("Work")
	t1 := a.AddTask(l.ID, "Report", false)
	a.AddTask(l.ID, "Mail", false)
	a.AddTask(l.ID, "Plan", false)
	syncAll(t, a, c)
	syncAll(t, b, c)

	// A edits and reorders; B sees both.
	t1.Important, t1.Due, t1.Note = true, "2026-12-20", "Q4"
	t1.Steps = []*store.Step{{ID: store.NewUUID(), Title: "Numbers"}}
	t1.Repeat = store.Weekdays()
	t1.Categories = []string{"Red category", "Q4"}
	t1.Assignee = "anna@example.com"
	t1.Modified = time.Now()
	a.MoveTaskBefore(t1.ID, "")
	syncAll(t, a, c)
	syncAll(t, b, c)
	bl := listByName(b, "Work")
	if got := titles(b, bl.ID); !slices.Equal(got, []string{"Mail", "Plan", "Report"}) {
		t.Fatalf("B order %v", got)
	}
	var bt *store.Task
	for _, x := range b.Tasks {
		if x.Title == "Report" {
			bt = x
		}
	}
	if !bt.Important || bt.Due != "2026-12-20" || bt.Note != "Q4" || len(bt.Steps) != 1 || !bt.Repeat.IsWeekdays() ||
		!slices.Equal(bt.Categories, []string{"Red category", "Q4"}) || bt.Assignee != "anna@example.com" {
		t.Fatalf("B has %+v", bt)
	}

	// B completes the repeating task, which makes the next one, and deletes
	// another; A sees it all.
	next := b.SetDone(bt, true, time.Now())
	for _, x := range b.Tasks {
		if x.Title == "Mail" {
			b.DeleteTask(x.ID)
			break
		}
	}
	syncAll(t, b, c)
	syncAll(t, a, c)
	got := titles(a, l.ID)
	slices.Sort(got)
	if !slices.Equal(got, []string{"Plan", "Report", "Report"}) {
		t.Fatalf("A has %v", got)
	}
	var open, done int
	for _, x := range a.Tasks {
		if x.Title == "Report" {
			if x.Done {
				done++
			} else if x.Due == next.Due && x.Repeat != nil {
				open++
			}
		}
	}
	if open != 1 || done != 1 {
		t.Fatalf("A has %d open and %d done Reports", open, done)
	}

	// A deletes the list; B loses it.
	a.DeleteList(l.ID)
	syncAll(t, a, c)
	syncAll(t, b, c)
	if listByName(b, "Work") != nil || len(titles(b, bl.ID)) != 0 {
		t.Fatal("B still has Work")
	}
}

func TestLaterChangeWins(t *testing.T) {
	srv := httptest.NewServer(newFake())
	defer srv.Close()
	c := New(srv.URL, "secret")
	a, b := store.New(), store.New()
	ta := a.AddTask(store.TasksID, "Draft", false)
	syncAll(t, a, c)
	syncAll(t, b, c)
	tb := b.Tasks[0]

	// Both change it offline; B's change is the later one.
	ta.Title, ta.Modified = "Draft by A", time.Now().Add(-time.Minute)
	tb.Title, tb.Modified = "Draft by B", time.Now()
	syncAll(t, b, c)
	syncAll(t, a, c)
	syncAll(t, b, c)
	if ta.Title != "Draft by B" || tb.Title != "Draft by B" {
		t.Fatalf("A has %q, B has %q", ta.Title, tb.Title)
	}
}

// A computer whose clock runs behind the server's still gets its edits in,
// also to a task someone else changed on the server's clock.
func TestClockBehind(t *testing.T) {
	f := newFake()
	f.ahead = time.Hour
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := New(srv.URL, "secret")
	a := store.New()
	ta := a.AddTask(store.TasksID, "Milk", false)
	syncAll(t, a, c)
	// Someone else changes it, stamped by the server.
	f.mu.Lock()
	for _, w := range f.tasks {
		w.Title, w.ChangedAt = "Oat milk", time.Now().Add(f.ahead).UTC().Format(time.RFC3339)
		f.changed("task", w.TaskID)
	}
	f.mu.Unlock()
	syncAll(t, a, c)
	if ta.Title != "Oat milk" {
		t.Fatalf("the server's change did not arrive: %q", ta.Title)
	}
	ta.Title, ta.Modified = "Soy milk", time.Now()
	syncAll(t, a, c)
	for _, w := range f.tasks {
		if w.Title != "Soy milk" {
			t.Fatalf("the server has %q; the edit from a computer whose clock is behind was lost", w.Title)
		}
	}
}

func TestNothingIsSentTwice(t *testing.T) {
	srv := httptest.NewServer(newFake())
	defer srv.Close()
	c := New(srv.URL, "secret")
	a := store.New()
	l := a.AddList("Errands")
	for _, s := range []string{"Post", "Bank", "Shop"} {
		a.AddTask(l.ID, s, true)
	}
	syncAll(t, a, c)
	if r := Plan(a, 1, 2); len(r.Ops) != 0 {
		t.Fatalf("after a sync there is still %+v to send", r.Ops)
	}
	// A task without categories or an assignee hashes as before they were
	// synced, so an update does not send every task again.
	plain := a.Tasks[0]
	if got := taskHash(plain, 1); got != digest(struct {
		List string
		In   TaskInput
		Done *string
	}{plain.List, TaskInput{Title: plain.Title, Steps: []WireStep{}, Position: 1}, nil}) {
		t.Errorf("a plain task hashes as %s, not as it did", got)
	}
	// Moving one task sends one task.
	a.MoveTaskBefore(a.Tasks[2].ID, a.Tasks[0].ID)
	if r := Plan(a, 1, 2); len(r.Ops) != 1 {
		t.Fatalf("a move sends %d changes", len(r.Ops))
	}
}

func TestRepeatTravels(t *testing.T) {
	r := &store.Repeat{Every: 2, Unit: store.Weeks, Days: []time.Weekday{time.Thursday, time.Monday}}
	w := repeatOut(r)
	if !slices.Equal(w.Weekdays, []string{"mo", "th"}) || w.Every != 2 || w.Unit != "week" {
		t.Fatalf("out %+v", w)
	}
	back := repeatIn(w)
	if back.String() != "Every 2 weeks on Mon, Thu" {
		t.Fatalf("back %q", back.String())
	}
}

func TestUUID(t *testing.T) {
	a, b := store.NewUUID(), store.NewUUID()
	if !store.IsUUID(a) || a[14] != '7' || a == b {
		t.Fatalf("%s %s", a, b)
	}
	if store.IsUUID("0123456789abcdef") {
		t.Fatal("a local ID is not a UUID")
	}
}
