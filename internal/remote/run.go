package remote

import (
	"context"
	"net/http"
)

// Done is an Op the server took, with what it answered.
type Done struct {
	Op
	List  *WireList  // the answer to a list Create or Edit
	Group *WireGroup // the answer to a group Create or Edit
	Task  *WireTask  // the answer to a task Create or Edit
	// Gone is an Edit or Delete of something the server no longer has, or
	// that this account no longer may see: it is dropped here too.
	Gone bool
}

// Result is what a round did and read.
type Result struct {
	Done    []Done
	Changes Changes // everything read, in one
	Cursor  int64
	// Skipped counts the changes the server refused as they were.
	Skipped int
	// Err is the first failure. The ops before it are in Done; the ones
	// after it are sent in a later round.
	Err error
}

// Run sends the round's changes and reads what changed on the server. It
// does not touch the data, so it can run in a goroutine.
func (c *Client) Run(ctx context.Context, r *Round) *Result {
	res := &Result{Cursor: r.Cursor}
	lists, groups := clone(r.Lists), clone(r.Groups)
	for _, op := range r.Ops {
		done, err := c.send(ctx, r, op, lists, groups)
		if skippable(err) {
			// This one change cannot be made as it is, which should not
			// hold up the others. It is tried again next round.
			res.Skipped++
			continue
		}
		if err != nil {
			res.Err = err
			break
		}
		res.Done = append(res.Done, done)
		if done.List != nil {
			lists[op.Local] = done.List.ListID
		}
		if done.Group != nil {
			groups[op.Local] = done.Group.GroupID
		}
	}
	// Read even after a failure to send: what others changed is still
	// worth having.
	since := r.Cursor
	for range 100 {
		ch, err := c.Changes(ctx, r.Customer, since)
		if err != nil {
			if res.Err == nil {
				res.Err = err
			}
			break
		}
		res.Changes.Lists = append(res.Changes.Lists, ch.Lists...)
		res.Changes.Groups = append(res.Changes.Groups, ch.Groups...)
		res.Changes.Tasks = append(res.Changes.Tasks, ch.Tasks...)
		if ch.Cursor > since {
			since = ch.Cursor
		}
		if !ch.More {
			break
		}
	}
	res.Cursor = since
	return res
}

func clone(m map[string]int64) map[string]int64 {
	out := make(map[string]int64, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// skippable tells whether err is about one change only, not about the
// connection or the sign-in.
func skippable(err error) bool {
	return IsStatus(err, http.StatusBadRequest) || IsStatus(err, http.StatusForbidden) ||
		IsStatus(err, http.StatusConflict)
}

// gone tells whether err means the thing is not there any more for this
// account: deleted, left, or never shared with it.
func gone(err error) bool {
	return IsStatus(err, http.StatusNotFound) || IsStatus(err, http.StatusGone)
}

func (c *Client) send(ctx context.Context, r *Round, op Op, lists, groups map[string]int64) (Done, error) {
	done := Done{Op: op}
	var err error
	switch op.Kind + "/" + op.Act {
	case "group/" + Create:
		done.Group, err = c.CreateGroup(ctx, r.Customer, op.Group)
	case "group/" + Edit:
		done.Group, err = c.EditGroup(ctx, op.Remote, op.Group)
	case "group/" + Delete:
		err = c.DeleteGroup(ctx, op.Remote)

	case "list/" + Create, "list/" + Edit:
		in := op.List
		var g int64
		if op.ListGroup != "" {
			g = groups[op.ListGroup]
		}
		in.GroupID = &g
		if op.Act == Create {
			done.List, err = c.CreateList(ctx, r.Mailbox, in)
		} else {
			done.List, err = c.EditList(ctx, op.Remote, in)
			if IsStatus(err, http.StatusForbidden) {
				// Renamed here, but someone else owns it: send the rest,
				// and the name comes back from the server.
				in.Name = nil
				done.List, err = c.EditList(ctx, op.Remote, in)
			}
		}
	case "list/" + Delete:
		err = c.DeleteList(ctx, op.Remote)

	case "task/" + Create, "task/" + Edit:
		list := lists[op.TaskList]
		if list == 0 {
			// Its list could not be made this round; try again later.
			return done, &StatusError{Status: http.StatusConflict, Path: "task/task"}
		}
		in := op.Task
		if op.Act == Create {
			done.Task, err = c.CreateTask(ctx, list, in)
		} else {
			in.ListID = list
			done.Task, err = c.EditTask(ctx, op.Remote, in)
		}
	case "task/" + Delete:
		err = c.DeleteTask(ctx, op.Remote)
	}
	if err != nil && op.Act != Create && gone(err) {
		done.Gone, err = true, nil
		done.List, done.Group, done.Task = nil, nil, nil
	}
	return done, err
}
