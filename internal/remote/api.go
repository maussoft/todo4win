// Package remote syncs the lists and tasks with a 103mail server, through
// the task API of webmail-server (docs/openapi/v1/task.yaml there), so that
// they are the same on every computer and in the browser, and so that a
// list can be shared.
//
// A sync is a round in three steps. Plan runs on the window's thread and
// reads the data: what is new, changed or deleted since the last round.
// Run sends that to the server and reads what changed there, without
// touching the data, so it can run in a goroutine. Apply runs on the
// window's thread again and puts the answers in the data. Whatever the user
// changes while Run runs is sent in the next round.
//
// What changed is found by digest (store.SyncRef.Hash), not by marking
// every change: an item whose digest differs from the one last synced has
// changed here.
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client calls the API of one server with one token.
type Client struct {
	Server string // e.g. https://www.103mail.com, without /api/v1
	Token  string
	HTTP   *http.Client
}

// New returns a client with a timeout fit for a desktop app.
func New(server, token string) *Client {
	return &Client{Server: strings.TrimRight(server, "/"), Token: token,
		HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// StatusError is an answer other than 200.
type StatusError struct {
	Status int
	Path   string
}

func (e *StatusError) Error() string {
	switch e.Status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "the server did not accept the sign-in (" + strconv.Itoa(e.Status) + ")"
	}
	return fmt.Sprintf("the server answered %d to %s", e.Status, e.Path)
}

// IsStatus tells whether err is an answer with that status.
func IsStatus(err error, status int) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Status == status
}

// call sends body as JSON (nil: none) and decodes the answer into out (nil:
// ignored).
func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Server+"/api/v1/"+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return &StatusError{Status: resp.StatusCode, Path: path}
	}
	if out == nil {
		io.Copy(io.Discard, resp.Body)
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// SignIn gets a token for email and password, named after the app, and
// then the account it belongs to and its default mailbox, where new lists
// go.
func SignIn(ctx context.Context, server, email, password string) (*Account, error) {
	c := New(server, "")
	form := url.Values{"name": {"todo4win"}, "email": {email}, "password": {password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Server+"/api/v1/auth/token",
		strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return nil, errors.New("the email address or password is not right")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{Status: resp.StatusCode, Path: "auth/token"}
	}
	var tok struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil || tok.Value == "" {
		return nil, errors.New("the server did not give a token; is this a 103mail server?")
	}
	c.Token = tok.Value
	var user struct {
		CustomerID int64  `json:"customerId"`
		Email      string `json:"email"`
		Name       string `json:"name"`
	}
	if err := c.call(ctx, http.MethodGet, "auth/token", nil, &user); err != nil {
		return nil, err
	}
	var boxes []struct {
		MailboxID   int64  `json:"mailboxId"`
		IsDefault   bool   `json:"isDefault"`
		SenderEmail string `json:"senderEmail"`
	}
	if err := c.call(ctx, http.MethodGet, "email/mailbox/"+id(user.CustomerID), nil, &boxes); err != nil {
		return nil, err
	}
	a := &Account{Server: c.Server, Token: tok.Value, CustomerID: user.CustomerID,
		Email: user.Email, Name: user.Name}
	for _, b := range boxes {
		if a.MailboxID == 0 || b.IsDefault {
			a.MailboxID = b.MailboxID
			if b.SenderEmail != "" {
				a.Email = b.SenderEmail
			}
		}
	}
	if a.MailboxID == 0 {
		return nil, errors.New("the account has no mailbox to keep lists in")
	}
	if a.Email == "" {
		a.Email = email
	}
	return a, nil
}

// Account is what SignIn finds out.
type Account struct {
	Server     string
	Email      string
	Name       string
	CustomerID int64
	MailboxID  int64
	Token      string
}

func id(n int64) string { return strconv.FormatInt(n, 10) }

// The wire types of task.yaml.

// WireList is a TaskList.
type WireList struct {
	ListID        int64        `json:"listId"`
	MailboxID     int64        `json:"mailboxId"`
	FederationID  string       `json:"federationId"`
	Name          string       `json:"name"`
	OwnerEmail    string       `json:"ownerEmail"`
	OwnerName     string       `json:"ownerName"`
	IsOwner       bool         `json:"isOwner"`
	IsShared      bool         `json:"isShared"`
	IsDefault     bool         `json:"isDefault"`
	Members       []WireMember `json:"members"`
	GroupID       int64        `json:"groupId"`
	Position      float64      `json:"position"`
	Theme         int          `json:"theme"`
	SortBy        string       `json:"sortBy"`
	SortReverse   bool         `json:"sortReverse"`
	HideCompleted bool         `json:"hideCompleted"`
	CreatedAt     string       `json:"createdAt"`
	Deleted       bool         `json:"deleted"`
}

// WireMember is a Member.
type WireMember struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

// WireGroup is a TaskGroup.
type WireGroup struct {
	GroupID   int64   `json:"groupId"`
	Name      string  `json:"name"`
	Position  float64 `json:"position"`
	Collapsed bool    `json:"collapsed"`
	Deleted   bool    `json:"deleted"`
}

// WireRepeat is a Repeat.
type WireRepeat struct {
	Every    int      `json:"every"`
	Unit     string   `json:"unit"`
	Weekdays []string `json:"weekdays,omitempty"`
}

// WireStep is a Step.
type WireStep struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	IsDone bool   `json:"isDone"`
}

// WireTask is a Task.
type WireTask struct {
	TaskID       int64       `json:"taskId"`
	ListID       int64       `json:"listId"`
	FederationID string      `json:"federationId"`
	Title        string      `json:"title"`
	Note         string      `json:"note"`
	IsImportant  bool        `json:"isImportant"`
	IsDone       bool        `json:"isDone"`
	DoneAt       *string     `json:"doneAt"`
	DueDate      *string     `json:"dueDate"`
	Repeat       *WireRepeat `json:"repeat"`
	Steps        []WireStep  `json:"steps"`
	Categories   []string    `json:"categories"`
	Assignee     *string     `json:"assignee"`
	Position     float64     `json:"position"`
	MyDay        *string     `json:"myDay"`
	MyDayAt      *string     `json:"myDayAt"`
	RemindAt     *string     `json:"remindAt"`
	RemindedAt   *string     `json:"remindedAt"`
	CreatedAt    string      `json:"createdAt"`
	CreatedBy    string      `json:"createdBy"`
	ChangedAt    string      `json:"changedAt"`
	ChangedBy    string      `json:"changedBy"`
	Deleted      bool        `json:"deleted"`
}

// TaskInput is the body of POST and PUT /task/task. Every field is sent:
// a task travels whole, as it does between Domains.
type TaskInput struct {
	FederationID string      `json:"federationId,omitempty"`
	ListID       int64       `json:"listId,omitempty"`
	Title        string      `json:"title"`
	Note         string      `json:"note"`
	IsImportant  bool        `json:"isImportant"`
	IsDone       bool        `json:"isDone"`
	DueDate      *string     `json:"dueDate"`
	Repeat       *WireRepeat `json:"repeat"`
	Steps        []WireStep  `json:"steps"`
	// Categories and Assignee are always sent, [] and "" for none. They
	// are pointers so that a task without them hashes as it did before
	// they were synced (see taskHash).
	Categories *[]string `json:"categories,omitempty"`
	Assignee   *string   `json:"assignee,omitempty"`
	Position   float64   `json:"position"`
	MyDay      *string   `json:"myDay"`
	RemindAt   *string   `json:"remindAt"`
	RemindedAt *string   `json:"remindedAt"`
	ChangedAt  string    `json:"changedAt,omitempty"`
	// SentAt is this computer's clock when the request goes out, so that the
	// server can correct ChangedAt for a clock that is off.
	SentAt string `json:"sentAt,omitempty"`
}

// ListInput is the body of POST and PUT /task/list. Name is left out of a
// PUT on a list someone else owns, which only they can rename.
type ListInput struct {
	FederationID  string   `json:"federationId,omitempty"`
	Name          *string  `json:"name,omitempty"`
	GroupID       *int64   `json:"groupId,omitempty"`
	Position      *float64 `json:"position,omitempty"`
	Theme         *int     `json:"theme,omitempty"`
	SortBy        *string  `json:"sortBy,omitempty"`
	SortReverse   *bool    `json:"sortReverse,omitempty"`
	HideCompleted *bool    `json:"hideCompleted,omitempty"`
}

// GroupInput is the body of POST and PUT /task/group.
type GroupInput struct {
	Name      string  `json:"name"`
	Position  float64 `json:"position"`
	Collapsed bool    `json:"collapsed"`
}

// Changes is a TaskChanges.
type Changes struct {
	Cursor int64       `json:"cursor"`
	More   bool        `json:"more"`
	Lists  []WireList  `json:"lists"`
	Groups []WireGroup `json:"groups"`
	Tasks  []WireTask  `json:"tasks"`
}

// The calls.

func (c *Client) Changes(ctx context.Context, customer, since int64) (*Changes, error) {
	var out Changes
	err := c.call(ctx, http.MethodGet, "task/change/"+id(customer)+"?since="+id(since), nil, &out)
	return &out, err
}

func (c *Client) CreateList(ctx context.Context, mailbox int64, in ListInput) (*WireList, error) {
	var out WireList
	return &out, c.call(ctx, http.MethodPost, "task/list/"+id(mailbox), in, &out)
}

func (c *Client) EditList(ctx context.Context, list int64, in ListInput) (*WireList, error) {
	var out WireList
	return &out, c.call(ctx, http.MethodPut, "task/list/"+id(list), in, &out)
}

func (c *Client) DeleteList(ctx context.Context, list int64) error {
	return c.call(ctx, http.MethodDelete, "task/list/"+id(list), nil, nil)
}

func (c *Client) CreateGroup(ctx context.Context, customer int64, in GroupInput) (*WireGroup, error) {
	var out WireGroup
	return &out, c.call(ctx, http.MethodPost, "task/group/"+id(customer), in, &out)
}

func (c *Client) EditGroup(ctx context.Context, group int64, in GroupInput) (*WireGroup, error) {
	var out WireGroup
	return &out, c.call(ctx, http.MethodPut, "task/group/"+id(group), in, &out)
}

func (c *Client) DeleteGroup(ctx context.Context, group int64) error {
	return c.call(ctx, http.MethodDelete, "task/group/"+id(group), nil, nil)
}

func (c *Client) CreateTask(ctx context.Context, list int64, in TaskInput) (*WireTask, error) {
	in.SentAt = sentAt(in.ChangedAt)
	var out WireTask
	return &out, c.call(ctx, http.MethodPost, "task/task/"+id(list), in, &out)
}

func (c *Client) EditTask(ctx context.Context, task int64, in TaskInput) (*WireTask, error) {
	in.SentAt = sentAt(in.ChangedAt)
	var out WireTask
	return &out, c.call(ctx, http.MethodPut, "task/task/"+id(task), in, &out)
}

// sentAt is the clock now, to go with a changedAt.
func sentAt(changedAt string) string {
	if changedAt == "" {
		return ""
	}
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

func (c *Client) DeleteTask(ctx context.Context, task int64) error {
	return c.call(ctx, http.MethodDelete, "task/task/"+id(task), nil, nil)
}

// AddMember shares a list with an address. added is false when the address
// cannot be reached; the owner then gets a notice in their inbox.
func (c *Client) AddMember(ctx context.Context, list int64, email string) (added bool, l *WireList, err error) {
	var out struct {
		Added bool     `json:"added"`
		List  WireList `json:"list"`
	}
	err = c.call(ctx, http.MethodPost, "task/member/"+id(list), map[string]string{"email": email}, &out)
	return out.Added, &out.List, err
}

func (c *Client) RemoveMember(ctx context.Context, list int64, email string) error {
	// In the query, as task.yaml has it, and in the body, which is where the
	// server reads the parameters of other methods than GET.
	return c.call(ctx, http.MethodDelete, "task/member/"+id(list)+"?email="+url.QueryEscape(email),
		map[string]string{"email": email}, nil)
}
