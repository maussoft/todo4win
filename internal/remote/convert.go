package remote

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"

	"github.com/maussoft/todo4win/internal/store"
)

// weekdays are the weekday codes of RFC 15.6, by time.Weekday.
var weekdays = []string{"su", "mo", "tu", "we", "th", "fr", "sa"}

func repeatOut(r *store.Repeat) *WireRepeat {
	if r == nil {
		return nil
	}
	w := &WireRepeat{Every: r.Every, Unit: string(r.Unit)}
	if r.Unit == store.Weeks {
		days := slices.Clone(r.Days)
		slices.Sort(days)
		for _, d := range days {
			w.Weekdays = append(w.Weekdays, weekdays[d])
		}
	}
	return w
}

func repeatIn(w *WireRepeat) *store.Repeat {
	if w == nil || w.Every < 1 {
		return nil
	}
	r := &store.Repeat{Every: w.Every, Unit: store.Unit(w.Unit)}
	for _, code := range w.Weekdays {
		if i := slices.Index(weekdays, code); i >= 0 {
			r.Days = append(r.Days, time.Weekday(i))
		}
	}
	return r
}

func stepsOut(steps []*store.Step) []WireStep {
	out := []WireStep{}
	for _, s := range steps {
		out = append(out, WireStep{ID: s.ID, Title: s.Title, IsDone: s.Done})
	}
	return out
}

func stepsIn(steps []WireStep) []*store.Step {
	var out []*store.Step
	for _, s := range steps {
		out = append(out, &store.Step{ID: s.ID, Title: s.Title, Done: s.IsDone})
	}
	return out
}

// stamp is a time as the API writes it, to the second; nil for zero.
func stamp(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Truncate(time.Second).Format(time.RFC3339)
	return &s
}

func unstamp(s *string) time.Time {
	if s == nil || *s == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, *s, time.UTC); err == nil {
			return t.Local()
		}
	}
	return time.Time{}
}

func date(d store.Date) *string {
	if d == "" {
		return nil
	}
	s := string(d)
	return &s
}

func undate(s *string) store.Date {
	if s == nil || len(*s) < 10 {
		return ""
	}
	return store.Date((*s)[:10])
}

// taskInput is a task as the server is sent it.
func taskInput(t *store.Task, pos float64) TaskInput {
	categories := append([]string{}, t.Categories...)
	assignee := t.Assignee
	return TaskInput{
		Categories:  &categories,
		Assignee:    &assignee,
		Title:       t.Title,
		Note:        t.Note,
		IsImportant: t.Important,
		IsDone:      t.Done,
		DueDate:     date(t.Due),
		Repeat:      repeatOut(t.Repeat),
		Steps:       stepsOut(t.Steps),
		Position:    pos,
		MyDay:       date(t.MyDay),
		RemindAt:    stamp(t.Remind),
		RemindedAt:  reminded(t),
	}
}

// reminded is when the reminder was shown, as far as this computer knows:
// it keeps only whether, so the time of the reminder stands in for it.
func reminded(t *store.Task) *string {
	if !t.Reminded || t.Remind.IsZero() {
		return nil
	}
	return stamp(t.Remind)
}

// digest is a short hash of what v says.
func digest(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

// taskHash is the digest of everything of a task that is synced, so that
// a change to any of it is sent.
func taskHash(t *store.Task, pos float64) string {
	in := taskInput(t, pos)
	// Without categories and an assignee a task hashes as it did before
	// they were synced, so that an update does not send every task again.
	if len(*in.Categories) == 0 {
		in.Categories = nil
	}
	if *in.Assignee == "" {
		in.Assignee = nil
	}
	return digest(struct {
		List string
		In   TaskInput
		Done *string
	}{t.List, in, stamp(t.DoneAt)})
}

// listSide is where a list is in the sidebar: its group (local ID, empty
// for none) and its position there.
type listSide struct {
	Group string
	Pos   float64
}

func listHash(l *store.List, side listSide) string {
	return digest(struct {
		Name    string
		View    store.View
		Side    listSide
		Members []string
	}{l.Name, l.View, side, nil})
}

func groupHash(g *store.Group, pos float64) string {
	return digest(struct {
		Name      string
		Collapsed bool
		Pos       float64
	}{g.Name, g.Collapsed, pos})
}

// putTask makes t what the server says, keeping what is only local: its
// ID and whether its reminder was shown.
func putTask(t *store.Task, w *WireTask, list string) {
	remind := unstamp(w.RemindAt)
	switch {
	case w.RemindedAt != nil:
		t.Reminded = true // shown on another computer or in the browser
	case !remind.Equal(t.Remind):
		t.Reminded = !remind.IsZero() && remind.Before(time.Now())
	}
	t.List = list
	t.Title = w.Title
	t.Note = w.Note
	t.Important = w.IsImportant
	t.Done = w.IsDone
	t.DoneAt = unstamp(w.DoneAt)
	t.Due = undate(w.DueDate)
	t.Repeat = repeatIn(w.Repeat)
	t.Steps = stepsIn(w.Steps)
	t.Categories = append([]string(nil), w.Categories...)
	t.Assignee = ""
	if w.Assignee != nil {
		t.Assignee = *w.Assignee
	}
	t.MyDay = undate(w.MyDay)
	if at := unstamp(w.MyDayAt); !at.IsZero() {
		t.MyDayAt = at
	}
	t.Remind = remind
	if c := unstamp(&w.CreatedAt); !c.IsZero() {
		t.Created = c
	}
	if c := unstamp(&w.ChangedAt); !c.IsZero() {
		t.Modified = c
	}
	t.ChangedBy = w.ChangedBy
}

// putList makes l what the server says, apart from where it is in the
// sidebar, which the caller sorts out.
func putList(l *store.List, w *WireList) {
	if l.ID != store.TasksID {
		l.Name = w.Name
	}
	l.Theme = w.Theme
	l.Sort = store.Sort(w.SortBy)
	l.Reverse = w.SortReverse
	l.HideCompleted = w.HideCompleted
	if c := unstamp(&w.CreatedAt); !c.IsZero() {
		l.Created = c
	}
	sh := &store.Share{Owner: w.OwnerEmail, OwnerName: w.OwnerName, IsOwner: w.IsOwner}
	for _, m := range w.Members {
		sh.Members = append(sh.Members, m.Email)
	}
	l.Share = sh
}
