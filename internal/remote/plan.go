package remote

import (
	"math"
	"slices"

	"github.com/maussoft/todo4win/internal/store"
)

// What an Op does.
const (
	Create = "create"
	Edit   = "edit"
	Delete = "delete"
)

// Op is one change to send.
type Op struct {
	Kind   string // "group", "list" or "task"
	Act    string // Create, Edit or Delete
	Local  string // the local ID
	Remote int64  // the server's ID, for Edit and Delete
	Fed    string // the federation ID to create with
	Hash   string // the digest of what is sent, kept when it was
	Pos    float64

	Group     GroupInput
	List      ListInput
	ListGroup string // local ID of the group a list goes in, "" for none
	Task      TaskInput
	TaskList  string // local ID of the list of a task
}

// Round is one sync: the changes to send, and where to read from.
type Round struct {
	Customer int64
	Mailbox  int64
	Cursor   int64
	// First is a first sync: nothing is sent, and what is read is matched
	// to the lists and tasks that are here by name and title, so that
	// signing in on a second computer does not double them.
	First bool
	Ops   []Op
	// The server's IDs of the lists and groups that have one, by local ID.
	Lists  map[string]int64
	Groups map[string]int64
}

// Plan finds what changed here since the last round. It may give steps of
// tasks that were never synced new IDs, which the server needs as UUIDs.
func Plan(d *store.Data, customer, mailbox int64) *Round {
	if d.Sync == nil {
		d.Sync = &store.SyncState{}
	}
	s := d.Sync
	if s.Lists == nil {
		s.Lists, s.Groups, s.Tasks = map[string]*store.SyncRef{}, map[string]*store.SyncRef{}, map[string]*store.SyncRef{}
	}
	r := &Round{Customer: customer, Mailbox: mailbox, Cursor: s.Cursor, First: !s.Linked,
		Lists: map[string]int64{}, Groups: map[string]int64{}}
	for k, ref := range s.Lists {
		r.Lists[k] = ref.ID
	}
	for k, ref := range s.Groups {
		r.Groups[k] = ref.ID
	}
	if r.First {
		return r
	}

	// Groups, then lists, then tasks, so that what a list or task points
	// to exists by the time it is sent.
	groupPos, sides := sidebar(d)
	for _, g := range d.Groups {
		pos := groupPos[g.ID]
		h := groupHash(g, pos)
		in := GroupInput{Name: g.Name, Position: pos, Collapsed: g.Collapsed}
		if ref := s.Groups[g.ID]; ref == nil {
			r.Ops = append(r.Ops, Op{Kind: "group", Act: Create, Local: g.ID, Hash: h, Pos: pos, Group: in})
		} else if ref.Hash != h {
			r.Ops = append(r.Ops, Op{Kind: "group", Act: Edit, Local: g.ID, Remote: ref.ID, Hash: h, Pos: pos, Group: in})
		}
	}
	for _, l := range d.Lists {
		side := sides[l.ID]
		h := listHash(l, side)
		in := ListInput{Position: &side.Pos, Theme: &l.Theme, SortReverse: &l.Reverse, HideCompleted: &l.HideCompleted}
		sortBy := string(l.Sort)
		in.SortBy = &sortBy
		if l.Mine() {
			name := l.Name
			in.Name = &name
		}
		ref := s.Lists[l.ID]
		if ref == nil {
			in.FederationID = store.NewUUID()
			r.Ops = append(r.Ops, Op{Kind: "list", Act: Create, Local: l.ID, Fed: in.FederationID, Hash: h,
				Pos: side.Pos, List: in, ListGroup: side.Group})
		} else if ref.Hash != h {
			r.Ops = append(r.Ops, Op{Kind: "list", Act: Edit, Local: l.ID, Remote: ref.ID, Hash: h,
				Pos: side.Pos, List: in, ListGroup: side.Group})
		}
	}
	pos := positions(d)
	for _, t := range d.Tasks {
		ref := s.Tasks[t.ID]
		if ref == nil {
			for _, st := range t.Steps {
				if !store.IsUUID(st.ID) {
					st.ID = store.NewUUID()
				}
			}
		}
		p := pos[t.ID]
		h := taskHash(t, p)
		in := taskInput(t, p)
		if at := stamp(t.Modified); at != nil {
			in.ChangedAt = *at
		}
		switch {
		case ref == nil:
			in.FederationID = store.NewUUID()
			r.Ops = append(r.Ops, Op{Kind: "task", Act: Create, Local: t.ID, Fed: in.FederationID, Hash: h, Pos: p,
				Task: in, TaskList: t.List})
		case ref.Hash != h:
			r.Ops = append(r.Ops, Op{Kind: "task", Act: Edit, Local: t.ID, Remote: ref.ID, Hash: h, Pos: p,
				Task: in, TaskList: t.List})
		}
	}

	// Deletes: what the server has and is gone here. Tasks go with their
	// list, and lists in a deleted group stay.
	goneLists := map[string]bool{}
	for k := range s.Lists {
		if d.List(k) == nil {
			goneLists[k] = true
		}
	}
	for _, k := range sortedKeys(s.Tasks) {
		ref := s.Tasks[k]
		if d.Task(k) == nil && !goneLists[ref.List] {
			r.Ops = append(r.Ops, Op{Kind: "task", Act: Delete, Local: k, Remote: ref.ID})
		}
	}
	for _, k := range sortedKeys(s.Lists) {
		if goneLists[k] {
			r.Ops = append(r.Ops, Op{Kind: "list", Act: Delete, Local: k, Remote: s.Lists[k].ID})
		}
	}
	for _, k := range sortedKeys(s.Groups) {
		if d.Group(k) == nil {
			r.Ops = append(r.Ops, Op{Kind: "group", Act: Delete, Local: k, Remote: s.Groups[k].ID})
		}
	}
	return r
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// sidebar gives the position of every group, and the group and position of
// every list: the top level counts groups and lists in no group together,
// and the lists in a group count from 0 in it. The Tasks list comes first.
func sidebar(d *store.Data) (map[string]float64, map[string]listSide) {
	groups, lists := map[string]float64{}, map[string]listSide{store.TasksID: {Pos: -1}}
	for i, id := range d.Order {
		if g := d.Group(id); g != nil {
			groups[id] = float64(i)
			for j, lid := range g.Lists {
				lists[lid] = listSide{Group: id, Pos: float64(j)}
			}
		} else {
			lists[id] = listSide{Pos: float64(i)}
		}
	}
	return groups, lists
}

// positions gives every task a position that follows the order here,
// keeping the position it was synced with where that still fits, so that
// moving one task changes one position.
func positions(d *store.Data) map[string]float64 {
	out := map[string]float64{}
	byList := map[string][]*store.Task{}
	for _, t := range d.Tasks {
		byList[t.List] = append(byList[t.List], t)
	}
	for _, tasks := range byList {
		old := make([]float64, len(tasks))
		for i, t := range tasks {
			old[i] = math.NaN()
			if ref := d.Sync.Tasks[t.ID]; ref != nil {
				old[i] = ref.Pos
			}
		}
		keep := increasing(old)
		prev := math.Inf(-1)
		for i, t := range tasks {
			if keep[i] {
				out[t.ID], prev = old[i], old[i]
				continue
			}
			// The next kept position after this one bounds the new one.
			next := math.Inf(1)
			for j := i + 1; j < len(old); j++ {
				if keep[j] {
					next = old[j]
					break
				}
			}
			var p float64
			switch {
			case math.IsInf(prev, -1) && math.IsInf(next, 1):
				p = 0
			case math.IsInf(prev, -1):
				p = next - 1
			case math.IsInf(next, 1):
				p = prev + 1
			default:
				p = (prev + next) / 2
			}
			out[t.ID], prev = p, p
		}
	}
	return out
}

// increasing marks a longest strictly increasing run of the positions that
// are not NaN: the tasks that can keep theirs.
func increasing(pos []float64) []bool {
	n := len(pos)
	length, from := make([]int, n), make([]int, n)
	best := -1
	for i := range n {
		from[i] = -1
		if math.IsNaN(pos[i]) {
			continue
		}
		length[i] = 1
		for j := range i {
			if !math.IsNaN(pos[j]) && pos[j] < pos[i] && length[j]+1 > length[i] {
				length[i], from[i] = length[j]+1, j
			}
		}
		if best < 0 || length[i] > length[best] {
			best = i
		}
	}
	keep := make([]bool, n)
	for i := best; i >= 0; i = from[i] {
		keep[i] = true
	}
	return keep
}
