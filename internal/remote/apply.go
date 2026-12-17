package remote

import (
	"math"
	"slices"
	"strings"

	"github.com/maussoft/todo4win/internal/store"
)

// Apply puts what a round did and read in the data, on the window's
// thread. A change made here since Plan wins over what the server says
// when it is the later one, and is sent next round.
func Apply(d *store.Data, r *Round, res *Result) {
	if d.Sync == nil {
		d.Sync = &store.SyncState{}
	}
	s := d.Sync
	if s.Lists == nil {
		s.Lists, s.Groups, s.Tasks = map[string]*store.SyncRef{}, map[string]*store.SyncRef{}, map[string]*store.SyncRef{}
	}
	a := &applier{d: d, s: s, first: r.First}

	// What was sent: the server has it now as it was sent.
	var answers []WireTask
	for _, done := range res.Done {
		op := done.Op
		switch op.Kind {
		case "group":
			switch {
			case done.Gone:
				delete(s.Groups, op.Local)
				if op.Act == Edit {
					d.Ungroup(op.Local)
				}
			case op.Act == Delete:
				delete(s.Groups, op.Local)
			default:
				s.Groups[op.Local] = &store.SyncRef{ID: done.Group.GroupID, Hash: op.Hash, Pos: op.Pos}
			}
		case "list":
			switch {
			case done.Gone:
				a.dropList(op.Local)
			case op.Act == Delete:
				a.forgetList(op.Local)
			default:
				w := done.List
				s.Lists[op.Local] = &store.SyncRef{ID: w.ListID, Fed: w.FederationID, Hash: op.Hash, Pos: op.Pos}
				if l := d.List(op.Local); l != nil {
					a.share(l, w)
				}
			}
		case "task":
			switch {
			case done.Gone:
				delete(s.Tasks, op.Local)
				if op.Act == Edit {
					d.DeleteTask(op.Local)
				}
			case op.Act == Delete:
				delete(s.Tasks, op.Local)
			default:
				w := done.Task
				s.Tasks[op.Local] = &store.SyncRef{ID: w.TaskID, Fed: w.FederationID, Hash: op.Hash, Pos: op.Pos,
					List: op.TaskList}
				answers = append(answers, *w)
			}
		}
	}

	// What was read, and the answers, which may not be what was sent when
	// someone else's change won (RFC 16.4).
	for _, w := range res.Changes.Groups {
		a.group(w)
	}
	for _, w := range res.Changes.Lists {
		a.list(w)
	}
	a.sidebar()
	pos := positions(d)
	for _, w := range append(answers, res.Changes.Tasks...) {
		a.task(w, pos)
	}
	if a.moved {
		a.order()
	}
	if res.Err == nil || res.Cursor > s.Cursor {
		s.Cursor = max(s.Cursor, res.Cursor)
	}
	if r.First && res.Err == nil {
		s.Linked = true
	}
}

type applier struct {
	d     *store.Data
	s     *store.SyncState
	first bool
	// lists are the lists that were read, for sidebar.
	lists []pulledList
	moved bool // a task's position was read
}

type pulledList struct {
	local string
	group int64
	pos   float64
}

func (a *applier) localOf(refs map[string]*store.SyncRef, id int64, fed string) string {
	for k, ref := range refs {
		if ref.ID == id || (fed != "" && ref.Fed == fed) {
			return k
		}
	}
	return ""
}

func (a *applier) share(l *store.List, w *WireList) {
	sh := &store.Share{Owner: w.OwnerEmail, OwnerName: w.OwnerName, IsOwner: w.IsOwner}
	for _, m := range w.Members {
		sh.Members = append(sh.Members, m.Email)
	}
	l.Share = sh
}

func (a *applier) group(w WireGroup) {
	d, s := a.d, a.s
	k := a.localOf(s.Groups, w.GroupID, "")
	if w.Deleted {
		if k != "" {
			delete(s.Groups, k)
			d.Ungroup(k)
		}
		return
	}
	if k == "" && a.first {
		for _, g := range d.Groups {
			if s.Groups[g.ID] == nil && strings.EqualFold(g.Name, w.Name) {
				k = g.ID
				break
			}
		}
	}
	if k == "" {
		g := &store.Group{ID: store.NewID(), Name: w.Name, Collapsed: w.Collapsed}
		d.Groups = append(d.Groups, g)
		d.Order = append(d.Order, g.ID)
		s.Groups[g.ID] = &store.SyncRef{ID: w.GroupID, Pos: w.Position}
		return
	}
	ref := s.Groups[k]
	if ref == nil {
		ref = &store.SyncRef{ID: w.GroupID}
		s.Groups[k] = ref
	}
	g := d.Group(k)
	gpos, _ := sidebar(d)
	if g == nil || (ref.Hash != "" && groupHash(g, gpos[k]) != ref.Hash) {
		return // changed here too: this computer's version is sent
	}
	g.Name, g.Collapsed = w.Name, w.Collapsed
	ref.Pos = w.Position
	ref.Hash = "" // set by sidebar, once the order is known
}

func (a *applier) list(w WireList) {
	d, s := a.d, a.s
	k := a.localOf(s.Lists, w.ListID, w.FederationID)
	if w.Deleted {
		if k != "" {
			a.dropList(k)
		}
		return
	}
	if k == "" && w.IsDefault && s.Lists[store.TasksID] == nil {
		k = store.TasksID
	}
	if k == "" && a.first {
		if w.IsOwner && strings.EqualFold(w.Name, "Tasks") && s.Lists[store.TasksID] == nil {
			k = store.TasksID
		} else {
			for _, l := range d.Lists {
				if s.Lists[l.ID] == nil && l.ID != store.TasksID && strings.EqualFold(l.Name, w.Name) {
					k = l.ID
					break
				}
			}
		}
	}
	var l *store.List
	if k == "" {
		l = &store.List{ID: store.NewID(), Name: w.Name}
		d.Lists = append(d.Lists, l)
		d.Order = append(d.Order, l.ID)
		k = l.ID
		s.Lists[k] = &store.SyncRef{ID: w.ListID, Fed: w.FederationID}
	} else {
		l = d.List(k)
		if l == nil {
			return
		}
		ref := s.Lists[k]
		if ref == nil {
			ref = &store.SyncRef{ID: w.ListID, Fed: w.FederationID}
			s.Lists[k] = ref
		}
		_, sides := sidebar(d)
		if ref.Hash != "" && listHash(l, sides[k]) != ref.Hash {
			a.share(l, &w) // who it is shared with is the server's alone
			return
		}
	}
	ref := s.Lists[k]
	ref.ID, ref.Fed, ref.Pos, ref.Hash = w.ListID, w.FederationID, w.Position, ""
	putList(l, &w)
	a.lists = append(a.lists, pulledList{local: k, group: w.GroupID, pos: w.Position})
}

// dropList removes a list the server no longer has for this account, with
// its tasks. The Tasks list stays, empty, and is made again next round.
func (a *applier) dropList(k string) {
	a.forgetList(k)
	if k == store.TasksID {
		a.d.Tasks = slices.DeleteFunc(a.d.Tasks, func(t *store.Task) bool { return t.List == k })
		return
	}
	a.d.DeleteList(k)
}

func (a *applier) forgetList(k string) {
	delete(a.s.Lists, k)
	for id, ref := range a.s.Tasks {
		if ref.List == k {
			delete(a.s.Tasks, id)
		}
	}
}

// sidebar puts the lists and groups that were read where the server has
// them, and records their digests.
func (a *applier) sidebar() {
	d, s := a.d, a.s
	for _, p := range a.lists {
		if p.local == store.TasksID {
			continue
		}
		group := ""
		if p.group != 0 {
			group = a.localOf(s.Groups, p.group, "")
		}
		cur := ""
		if g := d.GroupOf(p.local); g != nil {
			cur = g.ID
		}
		if cur != group {
			d.MoveList(p.local, group, math.MaxInt)
		}
	}
	// Sort the top level and every group by position, the ones that were
	// never synced staying right after the one before them.
	key := func(id string) (float64, bool) {
		if ref := s.Lists[id]; ref != nil {
			return ref.Pos, true
		}
		if ref := s.Groups[id]; ref != nil {
			return ref.Pos, true
		}
		return 0, false
	}
	sortBy := func(ids []string) {
		keys := map[string]float64{}
		prev := math.Inf(-1)
		for _, id := range ids {
			if k, ok := key(id); ok {
				prev = k
			} else {
				prev += 1e-6
			}
			keys[id] = prev
		}
		slices.SortStableFunc(ids, func(x, y string) int {
			switch {
			case keys[x] < keys[y]:
				return -1
			case keys[x] > keys[y]:
				return 1
			}
			return 0
		})
	}
	if len(a.lists) > 0 {
		sortBy(d.Order)
		for _, g := range d.Groups {
			sortBy(g.Lists)
		}
	}
	gpos, sides := sidebar(d)
	for k, ref := range s.Groups {
		if g := d.Group(k); g != nil && ref.Hash == "" {
			ref.Hash = groupHash(g, gpos[k])
		}
	}
	for k, ref := range s.Lists {
		if l := d.List(k); l != nil && ref.Hash == "" {
			ref.Hash = listHash(l, sides[k])
		}
	}
}

func (a *applier) task(w WireTask, pos map[string]float64) {
	d, s := a.d, a.s
	k := a.localOf(s.Tasks, w.TaskID, w.FederationID)
	if w.Deleted {
		if k != "" {
			delete(s.Tasks, k)
			d.DeleteTask(k)
		}
		return
	}
	list := a.localOf(s.Lists, w.ListID, "")
	if list == "" || d.List(list) == nil {
		return // a list that is being deleted here
	}
	changed := unstamp(&w.ChangedAt)
	if k == "" && a.first {
		for _, t := range d.Tasks {
			if s.Tasks[t.ID] == nil && t.List == list && t.Title == w.Title && t.Done == w.IsDone {
				k = t.ID
				ref := &store.SyncRef{ID: w.TaskID, Fed: w.FederationID, Pos: w.Position, List: list}
				s.Tasks[k] = ref
				if t.Modified.After(changed) {
					ref.Hash = "adopted" // this computer's is newer: send it
					return
				}
				break
			}
		}
	}
	var t *store.Task
	if k == "" {
		t = &store.Task{ID: store.NewID()}
		d.Tasks = append(d.Tasks, t)
		k = t.ID
		s.Tasks[k] = &store.SyncRef{}
	} else {
		t = d.Task(k)
		if t == nil {
			return // deleted here, which is sent next round
		}
		ref := s.Tasks[k]
		if ref.Hash != "" && taskHash(t, pos[k]) != ref.Hash && t.Modified.After(changed) {
			ref.ID, ref.Fed = w.TaskID, w.FederationID
			return // changed here later: this computer's version is sent
		}
	}
	putTask(t, &w, list)
	ref := s.Tasks[k]
	if ref.Pos != w.Position || ref.ID == 0 {
		a.moved = true
	}
	*ref = store.SyncRef{ID: w.TaskID, Fed: w.FederationID, Pos: w.Position, List: list,
		Hash: taskHash(t, w.Position)}
}

// order sorts the tasks of each list by position, in the places the
// list's tasks have, keeping the ones that were never synced right after
// the task before them.
func (a *applier) order() {
	slots := map[string][]int{}
	for i, t := range a.d.Tasks {
		slots[t.List] = append(slots[t.List], i)
	}
	for _, idx := range slots {
		tasks := make([]*store.Task, len(idx))
		keys := make(map[*store.Task]float64, len(idx))
		prev := math.Inf(-1)
		for j, i := range idx {
			t := a.d.Tasks[i]
			tasks[j] = t
			if ref := a.s.Tasks[t.ID]; ref != nil && ref.ID != 0 {
				prev = ref.Pos
			} else {
				prev += 1e-9
			}
			keys[t] = prev
		}
		slices.SortStableFunc(tasks, func(x, y *store.Task) int {
			switch {
			case keys[x] < keys[y]:
				return -1
			case keys[x] > keys[y]:
				return 1
			}
			return 0
		})
		for j, i := range idx {
			a.d.Tasks[i] = tasks[j]
		}
	}
}
