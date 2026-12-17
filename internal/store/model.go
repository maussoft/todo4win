// Package store holds the lists and tasks of todo4win and everything that
// can be said about them without a window: the smart lists, sorting,
// search, repeating tasks and the file they are kept in. It works like
// Microsoft To Do, see the README.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"time"
)

// TasksID is the ID of the built-in Tasks list. It cannot be renamed or
// deleted, and tasks that are added in a smart list go there.
const TasksID = "tasks"

// Data is everything in the file.
type Data struct {
	Version int `json:"version"`
	// Order is the order of the lists and groups in the sidebar, by ID,
	// without the Tasks list and without the lists in a group.
	Order  []string `json:"order"`
	Lists  []*List  `json:"lists"`
	Groups []*Group `json:"groups"`
	// Tasks are in their manual order, which is what a list shows when it
	// is not sorted.
	Tasks []*Task `json:"tasks"`
	// Smart holds the sort order of the smart lists, by their ID.
	Smart map[string]*View `json:"smart,omitempty"`
	// Sync is what was last synced with a 103mail server, nil when the
	// lists are not synced. See internal/remote.
	Sync *SyncState `json:"sync,omitempty"`
}

// SyncState is what the server has of the lists, groups and tasks, by
// their local ID, as it was when they were last synced.
type SyncState struct {
	// Cursor is where the next read of the server's changes starts.
	Cursor int64 `json:"cursor"`
	// Linked is set after the first round, which matches what the server
	// has to what is here before anything is sent.
	Linked bool                `json:"linked"`
	Lists  map[string]*SyncRef `json:"lists"`
	Groups map[string]*SyncRef `json:"groups"`
	Tasks  map[string]*SyncRef `json:"tasks"`
}

// SyncRef ties a local list, group or task to the server's.
type SyncRef struct {
	ID  int64  `json:"id"`            // the server's listId, groupId or taskId
	Fed string `json:"fed,omitempty"` // the federation ID of a list or task
	// Hash is a digest of the item as it was last sent or received: when
	// the item's digest differs, it changed here since.
	Hash string  `json:"hash"`
	Pos  float64 `json:"pos"`
	// List is the local list of a task, so that deleting a list does not
	// also delete its tasks one by one on the server.
	List string `json:"list,omitempty"`
}

// Share is who a synced list belongs to and who it is shared with.
type Share struct {
	Owner     string   `json:"owner"`
	OwnerName string   `json:"ownerName,omitempty"`
	IsOwner   bool     `json:"isOwner"`
	Members   []string `json:"members,omitempty"`
}

// Shared tells whether a list has members besides its owner.
func (l *List) Shared() bool { return l.Share != nil && len(l.Share.Members) > 1 }

// Mine tells whether a list can be renamed and shared here: it is not
// synced, or its owner is the signed in account.
func (l *List) Mine() bool { return l.Share == nil || l.Share.IsOwner }

// View is how a list is shown.
type View struct {
	Sort          Sort `json:"sort,omitempty"`
	Reverse       bool `json:"reverse,omitempty"`
	HideCompleted bool `json:"hideCompleted,omitempty"`
	Theme         int  `json:"theme,omitempty"` // index in the themes of the window
}

// List is a list of tasks.
type List struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	View
	Created time.Time `json:"created"`
	Share   *Share    `json:"share,omitempty"`
}

// Group is a folder of lists in the sidebar.
type Group struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Lists     []string `json:"lists"`
	Collapsed bool     `json:"collapsed,omitempty"`
}

// Task is one thing to do.
type Task struct {
	ID        string `json:"id"`
	List      string `json:"list"`
	Title     string `json:"title"`
	Important bool   `json:"important,omitempty"`
	// MyDay is the day the task was added to My Day. It is in My Day on
	// that day only; on later days it is a suggestion.
	MyDay   Date      `json:"myDay,omitempty"`
	MyDayAt time.Time `json:"myDayAt,omitzero"`
	Due     Date      `json:"due,omitempty"`
	// Remind is the time of the reminder, zero for none. Reminded tells
	// that it was shown.
	Remind   time.Time `json:"remind,omitzero"`
	Reminded bool      `json:"reminded,omitempty"`
	Repeat   *Repeat   `json:"repeat,omitempty"`
	Steps    []*Step   `json:"steps,omitempty"`
	Note     string    `json:"note,omitempty"`
	// Categories are names, coloured by CategoryColor, in the order they
	// were picked.
	Categories []string `json:"categories,omitempty"`
	// Assignee is the member of a shared list the task is assigned to, an
	// email address; empty for nobody.
	Assignee string    `json:"assignee,omitempty"`
	Done     bool      `json:"done,omitempty"`
	DoneAt   time.Time `json:"doneAt,omitzero"`
	Created  time.Time `json:"created"`
	Modified time.Time `json:"modified"`
	// ChangedBy is who last changed the task, in a synced list: an email
	// address.
	ChangedBy string `json:"changedBy,omitempty"`
}

// Step is a part of a task.
type Step struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done,omitempty"`
}

// StepsDone counts the steps that are done.
func (t *Task) StepsDone() int {
	n := 0
	for _, s := range t.Steps {
		if s.Done {
			n++
		}
	}
	return n
}

// InMyDay tells whether the task is in My Day on day today.
func (t *Task) InMyDay(today Date) bool { return t.MyDay == today }

// Planned tells whether the task has a due date or a reminder, which puts
// it in the Planned list.
func (t *Task) Planned() bool { return t.Due != "" || !t.Remind.IsZero() }

// NewID returns a random ID.
func NewID() string {
	var b [8]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// NewUUID returns a UUIDv7, the IDs a 103mail server and its federation
// use for lists, tasks and steps: the time in milliseconds, then random.
func NewUUID() string {
	var b [16]byte
	rand.Read(b[:])
	ms := uint64(time.Now().UnixMilli())
	for i := range 6 {
		b[i] = byte(ms >> (40 - 8*i))
	}
	b[6] = b[6]&0x0f | 0x70
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// IsUUID tells whether id has the shape of a UUID.
func IsUUID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdef", c) {
				return false
			}
		}
	}
	return true
}

// New returns the data of a first start: only the Tasks list.
func New() *Data {
	d := &Data{Version: 1}
	d.ensure()
	return d
}

// ensure repairs what a hand-edited or older file can lack: the Tasks list,
// lists that are in no group and not in the order, IDs that point nowhere.
func (d *Data) ensure() {
	if d.Version == 0 {
		d.Version = 1
	}
	if d.Smart == nil {
		d.Smart = map[string]*View{}
	}
	if d.List(TasksID) == nil {
		d.Lists = append([]*List{{ID: TasksID, Name: "Tasks", Created: time.Now()}}, d.Lists...)
	}
	known := map[string]bool{}
	var order []string
	for _, id := range d.Order {
		if known[id] || id == TasksID || (d.List(id) == nil && d.Group(id) == nil) {
			continue
		}
		known[id] = true
		order = append(order, id)
	}
	for _, g := range d.Groups {
		var lists []string
		for _, id := range g.Lists {
			if !known[id] && id != TasksID && d.List(id) != nil {
				known[id] = true
				lists = append(lists, id)
			}
		}
		g.Lists = lists
		if !slices.Contains(order, g.ID) {
			known[g.ID] = true
			order = append(order, g.ID)
		}
	}
	for _, l := range d.Lists {
		if !known[l.ID] && l.ID != TasksID {
			known[l.ID] = true
			order = append(order, l.ID)
		}
	}
	d.Order = order
	tasks := d.Tasks[:0]
	for _, t := range d.Tasks {
		if t == nil {
			continue
		}
		if d.List(t.List) == nil {
			t.List = TasksID
		}
		if t.ID == "" {
			t.ID = NewID()
		}
		tasks = append(tasks, t)
	}
	d.Tasks = tasks
}

// List returns a list by ID, or nil.
func (d *Data) List(id string) *List {
	for _, l := range d.Lists {
		if l.ID == id {
			return l
		}
	}
	return nil
}

// Group returns a group by ID, or nil.
func (d *Data) Group(id string) *Group {
	for _, g := range d.Groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

// GroupOf returns the group a list is in, or nil.
func (d *Data) GroupOf(listID string) *Group {
	for _, g := range d.Groups {
		if slices.Contains(g.Lists, listID) {
			return g
		}
	}
	return nil
}

// Task returns a task by ID, or nil.
func (d *Data) Task(id string) *Task {
	for _, t := range d.Tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// UserLists returns the lists in the order of the sidebar, without Tasks.
func (d *Data) UserLists() []*List {
	var out []*List
	for _, id := range d.Order {
		if l := d.List(id); l != nil {
			out = append(out, l)
		} else if g := d.Group(id); g != nil {
			for _, lid := range g.Lists {
				if l := d.List(lid); l != nil {
					out = append(out, l)
				}
			}
		}
	}
	return out
}

// uniqueName returns name, or name with a number after it when a list or
// group (as group tells) already has that name: "Untitled list (1)".
func (d *Data) uniqueName(name string, group bool) string {
	taken := func(n string) bool {
		if group {
			return slices.ContainsFunc(d.Groups, func(g *Group) bool { return strings.EqualFold(g.Name, n) })
		}
		return slices.ContainsFunc(d.Lists, func(l *List) bool { return strings.EqualFold(l.Name, n) })
	}
	if !taken(name) {
		return name
	}
	for i := 1; ; i++ {
		n := name + " (" + strconv.Itoa(i) + ")"
		if !taken(n) {
			return n
		}
	}
}

// AddList adds a list at the end of the sidebar. An empty name becomes
// "Untitled list", and a name that is taken gets a number.
func (d *Data) AddList(name string) *List {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Untitled list"
	}
	l := &List{ID: NewID(), Name: d.uniqueName(name, false), Created: time.Now()}
	d.Lists = append(d.Lists, l)
	d.Order = append(d.Order, l.ID)
	return l
}

// RenameList renames a list; an empty name keeps the old one.
func (d *Data) RenameList(id, name string) {
	l := d.List(id)
	name = strings.TrimSpace(name)
	if l == nil || id == TasksID || name == "" || name == l.Name {
		return
	}
	l.Name = name
}

// DeleteList deletes a list and its tasks.
func (d *Data) DeleteList(id string) {
	if id == TasksID {
		return
	}
	d.Lists = slices.DeleteFunc(d.Lists, func(l *List) bool { return l.ID == id })
	d.Tasks = slices.DeleteFunc(d.Tasks, func(t *Task) bool { return t.List == id })
	d.Order = slices.DeleteFunc(d.Order, func(s string) bool { return s == id })
	for _, g := range d.Groups {
		g.Lists = slices.DeleteFunc(g.Lists, func(s string) bool { return s == id })
	}
}

// DuplicateList copies a list with its open tasks, and puts the copy right
// after it, like To Do does: "Groceries (1)".
func (d *Data) DuplicateList(id string) *List {
	src := d.List(id)
	if src == nil {
		return nil
	}
	l := &List{ID: NewID(), Name: d.uniqueName(src.Name, false), View: src.View, Created: time.Now()}
	d.Lists = append(d.Lists, l)
	if g := d.GroupOf(id); g != nil {
		i := slices.Index(g.Lists, id)
		g.Lists = slices.Insert(g.Lists, i+1, l.ID)
	} else if i := slices.Index(d.Order, id); i >= 0 {
		d.Order = slices.Insert(d.Order, i+1, l.ID)
	} else {
		d.Order = append(d.Order, l.ID)
	}
	for _, t := range slices.Clone(d.Tasks) {
		if t.List == id && !t.Done {
			c := t.Copy()
			c.List = l.ID
			c.Assignee = "" // the copy is shared with nobody
			d.Tasks = append(d.Tasks, c)
		}
	}
	return l
}

// AddGroup adds an "Untitled group" at the end of the sidebar.
func (d *Data) AddGroup(name string) *Group {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Untitled group"
	}
	g := &Group{ID: NewID(), Name: d.uniqueName(name, true)}
	d.Groups = append(d.Groups, g)
	d.Order = append(d.Order, g.ID)
	return g
}

// RenameGroup renames a group; an empty name keeps the old one.
func (d *Data) RenameGroup(id, name string) {
	if g := d.Group(id); g != nil && strings.TrimSpace(name) != "" {
		g.Name = strings.TrimSpace(name)
	}
}

// Ungroup removes a group and puts its lists where it was.
func (d *Data) Ungroup(id string) {
	g := d.Group(id)
	if g == nil {
		return
	}
	i := slices.Index(d.Order, id)
	d.Order = slices.Delete(d.Order, i, i+1)
	d.Order = slices.Insert(d.Order, i, g.Lists...)
	d.Groups = slices.DeleteFunc(d.Groups, func(x *Group) bool { return x.ID == id })
}

// MoveList puts a list in a group (groupID empty: in no group) at position
// index of that group or of the top level, counted without the list itself.
// An index past the end puts it last.
func (d *Data) MoveList(listID, groupID string, index int) {
	if listID == TasksID || d.List(listID) == nil {
		return
	}
	d.Order = slices.DeleteFunc(d.Order, func(s string) bool { return s == listID })
	for _, g := range d.Groups {
		g.Lists = slices.DeleteFunc(g.Lists, func(s string) bool { return s == listID })
	}
	if g := d.Group(groupID); g != nil {
		g.Lists = slices.Insert(g.Lists, max(0, min(index, len(g.Lists))), listID)
		return
	}
	d.Order = slices.Insert(d.Order, max(0, min(index, len(d.Order))), listID)
}

// MoveGroup moves a group to position index of the top level.
func (d *Data) MoveGroup(groupID string, index int) {
	if d.Group(groupID) == nil {
		return
	}
	d.Order = slices.DeleteFunc(d.Order, func(s string) bool { return s == groupID })
	d.Order = slices.Insert(d.Order, max(0, min(index, len(d.Order))), groupID)
}

// AddTask adds a task to a list, at the top or the bottom of its manual
// order. It does not set My Day, Important or a due date: the caller does,
// for a task added in a smart list.
func (d *Data) AddTask(listID, title string, onTop bool) *Task {
	if d.List(listID) == nil {
		listID = TasksID
	}
	now := time.Now()
	t := &Task{ID: NewID(), List: listID, Title: strings.TrimSpace(title), Created: now, Modified: now}
	if onTop {
		d.Tasks = slices.Insert(d.Tasks, 0, t)
	} else {
		d.Tasks = append(d.Tasks, t)
	}
	return t
}

// MoveTaskTo puts a task in another list. Its assignee stays only when they
// are a member of that list.
func (d *Data) MoveTaskTo(t *Task, listID string) {
	if l := d.List(listID); l != nil {
		t.List = listID
		if !l.IsMember(t.Assignee) {
			t.Assignee = ""
		}
	}
}

// IsMember tells whether an address is a member of a shared list.
func (l *List) IsMember(address string) bool {
	if l.Share == nil || address == "" {
		return false
	}
	for _, m := range l.Share.Members {
		if strings.EqualFold(m, address) {
			return true
		}
	}
	return false
}

// DeleteTask deletes a task.
func (d *Data) DeleteTask(id string) {
	d.Tasks = slices.DeleteFunc(d.Tasks, func(t *Task) bool { return t.ID == id })
}

// Copy returns a copy of a task with new IDs, not done.
func (t *Task) Copy() *Task {
	c := *t
	c.ID = NewID()
	c.Done, c.DoneAt = false, time.Time{}
	c.Created, c.Modified = time.Now(), time.Now()
	c.ChangedBy = ""
	c.Categories = slices.Clone(t.Categories)
	c.Steps = nil
	for _, s := range t.Steps {
		c.Steps = append(c.Steps, &Step{ID: NewUUID(), Title: s.Title, Done: s.Done})
	}
	if t.Repeat != nil {
		r := *t.Repeat
		r.Days = slices.Clone(t.Repeat.Days)
		c.Repeat = &r
	}
	return &c
}

// MoveTaskBefore puts a task right before another one in the manual
// order; before empty puts it last.
func (d *Data) MoveTaskBefore(id, before string) {
	i := slices.IndexFunc(d.Tasks, func(t *Task) bool { return t.ID == id })
	if i < 0 || id == before {
		return
	}
	t := d.Tasks[i]
	d.Tasks = slices.Delete(d.Tasks, i, i+1)
	j := slices.IndexFunc(d.Tasks, func(t *Task) bool { return t.ID == before })
	if j < 0 {
		d.Tasks = append(d.Tasks, t)
		return
	}
	d.Tasks = slices.Insert(d.Tasks, j, t)
}

// SetDone marks a task done or not done. A repeating task that is done
// gets its next one: a new task like it, due on the next date of the
// repetition, with its steps open again. That task is returned; nil when
// there is none.
func (d *Data) SetDone(t *Task, done bool, now time.Time) *Task {
	if t.Done == done {
		return nil
	}
	t.Done = done
	t.Modified = now
	if !done {
		t.DoneAt = time.Time{}
		return nil
	}
	t.DoneAt = now
	if t.Repeat == nil {
		return nil
	}
	next := t.Copy()
	for _, s := range next.Steps {
		s.Done = false
	}
	today := DateOf(now)
	base := t.Due
	if base == "" {
		base = today
	}
	due := t.Repeat.Next(base)
	// A task that was overdue goes to the next date after today, not to a
	// date that is gone already.
	for due <= today && t.Due != "" && t.Due < today {
		due = t.Repeat.Next(due)
	}
	next.Due = due
	if !t.Remind.IsZero() {
		delta := due.Time().Sub(base.Time())
		next.Remind = t.Remind.Add(delta)
		next.Reminded = false
	}
	next.MyDay, next.MyDayAt = "", time.Time{}
	// The next one takes the place of the done one in the manual order.
	i := slices.Index(d.Tasks, t)
	d.Tasks = slices.Insert(d.Tasks, max(i, 0), next)
	// The done task no longer repeats: only the open one does.
	t.Repeat = nil
	return next
}

// AddStep adds a step at the end of a task.
func (t *Task) AddStep(title string) *Step {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil
	}
	s := &Step{ID: NewUUID(), Title: title}
	t.Steps = append(t.Steps, s)
	return s
}

// DeleteStep deletes a step.
func (t *Task) DeleteStep(id string) {
	t.Steps = slices.DeleteFunc(t.Steps, func(s *Step) bool { return s.ID == id })
}

// PromoteStep makes a step a task of its own, after the task, in the same
// list, and removes it from the task.
func (d *Data) PromoteStep(t *Task, stepID string) *Task {
	i := slices.IndexFunc(t.Steps, func(s *Step) bool { return s.ID == stepID })
	if i < 0 {
		return nil
	}
	s := t.Steps[i]
	t.DeleteStep(stepID)
	now := time.Now()
	n := &Task{ID: NewID(), List: t.List, Title: s.Title, Done: s.Done, Created: now, Modified: now}
	if s.Done {
		n.DoneAt = now
	}
	j := slices.Index(d.Tasks, t)
	d.Tasks = slices.Insert(d.Tasks, j+1, n)
	return n
}
