//go:build windows

package ui

// Syncing with a 103mail account (internal/remote): signing in and out,
// the rounds, and sharing a list.

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/maussoft/todo4win/internal/config"
	"github.com/maussoft/todo4win/internal/remote"
	"github.com/maussoft/todo4win/internal/store"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
	"golang.org/x/sys/windows"
)

const (
	timerSync = 3
	// syncEvery is how often the lists are synced while todo4win runs.
	syncEvery = 30 * time.Second
	// defaultServer is where an account is, unless the user says otherwise.
	defaultServer = "https://www.103mail.com"
)

// wmSynced tells the window that a round is back.
const wmSynced = co.WM(co.WM_APP + 2)

// syncer runs one round at a time.
type syncer struct {
	busy  bool
	again bool // a round was asked for while one ran
	last  time.Time
	err   error // of the last round, shown in the settings menu

	mu     sync.Mutex
	round  *remote.Round
	result *remote.Result
}

// signedIn tells whether the lists sync with an account.
func (a *App) signedIn() bool { return a.cfg.Account != nil && a.cfg.Account.Token != "" }

// client returns the API client of the account.
func (a *App) client() *remote.Client {
	acc := a.cfg.Account
	return remote.New(acc.Server, unprotect(acc.Token))
}

// syncEvents adds the timer and the message of the rounds.
func (a *App) syncEvents() {
	on := a.wnd.On()
	on.WmTimer(timerSync, func() { a.syncNow() })
	on.Wm(wmSynced, func(_ ui.Wm) uintptr {
		a.synced()
		return 0
	})
}

// startSync syncs now and every syncEvery from now on.
func (a *App) startSync() {
	if !a.signedIn() {
		return
	}
	a.wnd.Hwnd().SetTimer(timerSync, int(syncEvery/time.Millisecond))
	a.syncNow()
}

// syncSoon syncs when the last round is more than a few seconds ago, for
// when the window comes back to the front.
func (a *App) syncSoon() {
	if a.signedIn() && time.Since(a.sync.last) > 10*time.Second {
		a.syncNow()
	}
}

// syncNow starts a round, or asks for another one after the one that runs.
func (a *App) syncNow() {
	if !a.signedIn() {
		return
	}
	if a.sync.busy {
		a.sync.again = true
		return
	}
	a.detail.commit()
	acc := a.cfg.Account
	round := remote.Plan(a.data, acc.CustomerID, acc.MailboxID)
	a.sync.busy, a.sync.again = true, false
	c := a.client()
	hwnd := a.wnd.Hwnd()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		res := c.Run(ctx, round)
		a.sync.mu.Lock()
		a.sync.round, a.sync.result = round, res
		a.sync.mu.Unlock()
		hwnd.PostMessage(wmSynced, 0, 0)
	}()
}

// synced puts a round's result in the lists, on the window's thread.
func (a *App) synced() {
	a.sync.mu.Lock()
	round, res := a.sync.round, a.sync.result
	a.sync.round, a.sync.result = nil, nil
	a.sync.mu.Unlock()
	a.sync.busy = false
	if round == nil || !a.signedIn() {
		return
	}
	a.sync.last = time.Now()
	a.sync.err = res.Err
	if remote.IsStatus(res.Err, 401) {
		a.signOut(false)
		a.wnd.Hwnd().MessageBox("Your 103mail sign-in has ended, so your lists no longer sync.\n\n"+
			"Sign in again from the settings menu.", appName, co.MB_ICONEXCLAMATION)
		return
	}
	before := a.fingerprint()
	remote.Apply(a.data, round, res)
	a.markDirty()
	if a.fingerprint() != before {
		if t := a.selected(); t == nil || !a.detail.editing() {
			a.detail.body.shown = "" // show what the server says
		}
		if !store.IsSmart(a.sel) && a.data.List(a.sel) == nil {
			a.sel = store.MyDayID
		}
		a.refresh()
	}
	a.checkReminders()
	// The first round only reads; what is here is sent right after it.
	if a.sync.again || round.First && res.Err == nil {
		a.syncNow()
	}
}

// fingerprint tells whether a round changed what is shown.
func (a *App) fingerprint() string {
	var b strings.Builder
	for _, l := range a.data.Lists {
		b.WriteString(l.ID + l.Name)
	}
	for _, t := range a.data.Tasks {
		b.WriteString(t.ID + t.Modified.String() + t.Title + t.Note)
	}
	b.WriteString(strings.Join(a.data.Order, ","))
	return b.String()
}

// signIn asks for the account and syncs with it.
func (a *App) signIn() {
	if a.demo {
		a.wnd.Hwnd().MessageBox("The demo does not sync: its lists are made up and not saved.", appName, co.MB_ICONINFORMATION)
		return
	}
	const w = 400
	wnd := newModal(a.wnd, ui.OptsModal().Title("Sign in to 103mail").Size(ui.Dpi(w, 262)))
	y := 14
	ui.NewStatic(wnd, ui.OptsStatic().Text("Your lists sync with your 103mail account, so they are the same on "+
		"your other computers and in the browser, and you can share a list.").
		Position(ui.Dpi(16, y)).Size(ui.Dpi(w-32, 50)))
	y += 58
	field := func(label, text string, style co.ES) *ui.Edit {
		ui.NewStatic(wnd, ui.OptsStatic().Text(label).Position(ui.Dpi(16, y+3)).Size(ui.Dpi(80, 20)))
		e := ui.NewEdit(wnd, ui.OptsEdit().Text(text).Position(ui.Dpi(100, y)).Width(ui.DpiX(w-116)).
			CtrlStyle(co.ES_AUTOHSCROLL|style).WndExStyle(co.WS_EX_CLIENTEDGE))
		y += 32
		return e
	}
	server, email := defaultServer, ""
	if acc := a.cfg.Account; acc != nil {
		server, email = acc.Server, acc.Email
	}
	srv := field("Server", server, 0)
	mail := field("Email", email, 0)
	pass := field("Password", "", co.ES_PASSWORD)
	status := ui.NewStatic(wnd, ui.OptsStatic().Text("").Position(ui.Dpi(16, y)).Size(ui.Dpi(w-32, 36)))
	y += 40
	bw := 84
	btnOK := ui.NewButton(wnd, ui.OptsButton().Text("Sign in").Position(ui.Dpi(w-2*bw-24, y)).Width(ui.DpiX(bw)).
		CtrlId(uint16(co.ID_OK)).CtrlStyle(co.BS_DEFPUSHBUTTON))
	btnCancel := ui.NewButton(wnd, ui.OptsButton().Text("Cancel").Position(ui.Dpi(w-bw-16, y)).Width(ui.DpiX(bw)).
		CtrlId(uint16(co.ID_CANCEL)))
	btnCancel.On().BnClicked(func() { closeModal(wnd) })
	var acc *remote.Account
	btnOK.On().BnClicked(func() {
		s := strings.TrimSpace(srv.Text())
		if s != "" && !strings.Contains(s, "://") {
			s = "https://" + s
		}
		status.Hwnd().SetWindowText("Signing in...")
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		got, err := remote.SignIn(ctx, s, strings.TrimSpace(mail.Text()), pass.Text())
		cancel()
		if err != nil {
			status.Hwnd().SetWindowText("Cannot sign in: " + err.Error())
			return
		}
		acc = got
		closeModal(wnd)
	})
	wnd.On().WmCreate(func(_ ui.WmCreate) int {
		if email == "" {
			mail.Hwnd().SetFocus()
		} else {
			pass.Hwnd().SetFocus()
		}
		return 1
	})
	wnd.ShowModal()
	if acc == nil {
		return
	}
	a.cfg.Account = &config.Account{Server: acc.Server, Email: acc.Email, Name: acc.Name,
		CustomerID: acc.CustomerID, MailboxID: acc.MailboxID, Token: protect(acc.Token)}
	a.cfg.Save(a.cfgDir)
	// Another account's state is of no use: match the lists again.
	a.data.Sync = nil
	a.markDirty()
	a.startSync()
}

// signOut stops syncing. The lists stay on this computer as they are.
func (a *App) signOut(ask bool) {
	if ask && !confirm(a.wnd.Hwnd(), "Stop syncing with "+a.cfg.Account.Email+"?\n\n"+
		"Your lists stay on this computer as they are now.", co.MB_ICONQUESTION) {
		return
	}
	a.wnd.Hwnd().KillTimer(timerSync)
	if a.cfg.Account != nil {
		a.cfg.Account.Token = ""
		a.cfg.Save(a.cfgDir)
	}
	a.data.Sync = nil
	for _, l := range a.data.Lists {
		l.Share = nil
	}
	a.changed()
}

// shareList shows who a list is shared with, and lets its owner add and
// remove people, and anyone else leave it.
func (a *App) shareList(id string) {
	l := a.data.List(id)
	if l == nil || !a.signedIn() {
		return
	}
	ref := (*store.SyncRef)(nil)
	if a.data.Sync != nil {
		ref = a.data.Sync.Lists[id]
	}
	if ref == nil {
		a.wnd.Hwnd().MessageBox("This list is not on the server yet. Try again in a moment.", appName, co.MB_ICONINFORMATION)
		a.syncNow()
		return
	}
	const w = 420
	wnd := newModal(a.wnd, ui.OptsModal().Title("Share \u201c"+l.Name+"\u201d").Size(ui.Dpi(w, 330)))
	owner := l.Mine()
	intro := "People you share this list with can add, change, complete and delete its tasks. " +
		"They need an address on 103mail or another Webmail Domain."
	if !owner {
		intro = "This list is shared with you by " + l.Share.Owner + ". Only they can add or remove people."
	}
	ui.NewStatic(wnd, ui.OptsStatic().Text(intro).Position(ui.Dpi(16, 12)).Size(ui.Dpi(w-32, 46)))
	members := ui.NewListView(wnd, ui.OptsListView().Position(ui.Dpi(16, 62)).Size(ui.Dpi(w-32, 140)).
		CtrlStyle(co.LVS_REPORT|co.LVS_NOCOLUMNHEADER|co.LVS_SINGLESEL|co.LVS_SHOWSELALWAYS).
		WndExStyle(co.WS_EX_CLIENTEDGE).Column("Member", ui.DpiX(w-60)))
	fill := func() {
		members.DeleteAllItems()
		if l.Share == nil {
			return
		}
		for _, m := range l.Share.Members {
			text := m
			if strings.EqualFold(m, l.Share.Owner) {
				text += "  (owner)"
			}
			members.AddItem(text).SetData(m)
		}
	}
	status := ui.NewStatic(wnd, ui.OptsStatic().Text("").Position(ui.Dpi(16, 250)).Size(ui.Dpi(w-32, 36)))
	busy := func(fn func() error) {
		status.Hwnd().SetWindowText("")
		err := fn()
		if err != nil {
			status.Hwnd().SetWindowText(err.Error())
		}
		fill()
	}
	put := func(wl *remote.WireList) {
		sh := &store.Share{Owner: wl.OwnerEmail, OwnerName: wl.OwnerName, IsOwner: wl.IsOwner}
		for _, m := range wl.Members {
			sh.Members = append(sh.Members, m.Email)
		}
		l.Share = sh
	}
	ctx := func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.Background(), 20*time.Second)
	}
	y := 212
	var focus *ui.Edit
	if owner {
		email := ui.NewEdit(wnd, ui.OptsEdit().Position(ui.Dpi(16, y)).Width(ui.DpiX(w-32-2*92)).
			CtrlStyle(co.ES_AUTOHSCROLL).WndExStyle(co.WS_EX_CLIENTEDGE))
		setCue(email.Hwnd(), "Email address")
		focus = email
		add := ui.NewButton(wnd, ui.OptsButton().Text("Add").Position(ui.Dpi(w-16-2*88-4, y-1)).Width(ui.DpiX(88)).
			CtrlStyle(co.BS_DEFPUSHBUTTON).CtrlId(uint16(co.ID_OK)))
		remove := ui.NewButton(wnd, ui.OptsButton().Text("Remove").Position(ui.Dpi(w-16-88, y-1)).Width(ui.DpiX(88)))
		add.On().BnClicked(func() {
			addr := strings.TrimSpace(email.Text())
			if !strings.Contains(addr, "@") {
				status.Hwnd().SetWindowText("Type the email address of the person to share with.")
				return
			}
			busy(func() error {
				c, cancel := ctx()
				defer cancel()
				added, wl, err := a.client().AddMember(c, ref.ID, addr)
				if err != nil {
					return friendly(err)
				}
				put(wl)
				email.SetText("")
				if !added {
					return errors.New(addr + " cannot be reached. Your 103mail inbox has the details.")
				}
				return nil
			})
		})
		remove.On().BnClicked(func() {
			sel := members.SelectedItems()
			if len(sel) == 0 {
				return
			}
			m, _ := sel[0].Data().(string)
			if strings.EqualFold(m, l.Share.Owner) {
				status.Hwnd().SetWindowText("You own the list. To stop sharing it with everyone, delete it.")
				return
			}
			busy(func() error {
				c, cancel := ctx()
				defer cancel()
				if err := a.client().RemoveMember(c, ref.ID, m); err != nil {
					return friendly(err)
				}
				l.Share.Members = removeString(l.Share.Members, m)
				return nil
			})
		})
	} else {
		leave := ui.NewButton(wnd, ui.OptsButton().Text("Leave list").Position(ui.Dpi(16, y-1)).Width(ui.DpiX(110)))
		leave.On().BnClicked(func() {
			if !confirm(wnd.Hwnd(), "Leave \u201c"+l.Name+"\u201d? It is removed from your lists, and "+
				l.Share.Owner+" has to share it again to give it back.", co.MB_ICONQUESTION) {
				return
			}
			closeModal(wnd)
			a.data.DeleteList(id) // the next round leaves it on the server
			if a.sel == id {
				a.sel, a.task = store.TasksID, ""
			}
			a.changed()
			a.syncNow()
		})
	}
	closeBtn := ui.NewButton(wnd, ui.OptsButton().Text("Close").Position(ui.Dpi(w-16-88, 290)).Width(ui.DpiX(88)).
		CtrlId(uint16(co.ID_CANCEL)))
	closeBtn.On().BnClicked(func() { closeModal(wnd) })
	wnd.On().WmCreate(func(_ ui.WmCreate) int {
		if darkMode {
			h := members.Hwnd()
			h.SendMessage(0x1001, 0, win.LPARAM(colors.field)) // LVM_SETBKCOLOR
			h.SendMessage(0x1026, 0, win.LPARAM(colors.field)) // LVM_SETTEXTBKCOLOR
			h.SendMessage(0x1024, 0, win.LPARAM(colors.text))  // LVM_SETTEXTCOLOR
		}
		fill()
		if focus != nil {
			focus.Hwnd().SetFocus()
			return 0 // the focus is set
		}
		return 1
	})
	wnd.ShowModal()
	a.refresh()
	a.syncNow()
}

// confirm asks OK or Cancel.
func confirm(h win.HWND, text string, icon co.MB) bool {
	id, _ := h.MessageBox(text, appName, co.MB_OKCANCEL|icon)
	return id == co.ID_OK
}

func removeString(list []string, s string) []string {
	var out []string
	for _, x := range list {
		if !strings.EqualFold(x, s) {
			out = append(out, x)
		}
	}
	return out
}

// friendly turns an API error into a sentence for the dialog.
func friendly(err error) error {
	switch {
	case remote.IsStatus(err, 403):
		return errors.New("Only the owner of the list can do that.")
	case remote.IsStatus(err, 404):
		return errors.New("The list is no longer on the server.")
	case remote.IsStatus(err, 400):
		return errors.New("The server did not accept that address.")
	}
	return errors.New("Cannot reach the server: " + err.Error())
}

// syncStatus is the line about the account in the settings menu.
func (a *App) syncStatus() string {
	if !a.signedIn() {
		return ""
	}
	switch {
	case a.sync.err != nil:
		return "Not synced: " + truncate(a.sync.err.Error(), 50)
	case a.sync.last.IsZero():
		return "Syncing..."
	}
	return "Synced " + a.sync.last.Format("15:04")
}

// protect encrypts the token for the Windows user, so that settings.json
// does not carry a usable token when it is copied.
func protect(s string) string {
	if s == "" {
		return ""
	}
	in := []byte(s)
	var out windows.DataBlob
	err := windows.CryptProtectData(&windows.DataBlob{Size: uint32(len(in)), Data: &in[0]}, nil, nil, 0, nil,
		0x1 /* CRYPTPROTECT_UI_FORBIDDEN */, &out)
	if err != nil {
		return "plain:" + s
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return "dpapi:" + base64.StdEncoding.EncodeToString(unsafe.Slice(out.Data, out.Size))
}

func unprotect(s string) string {
	if v, ok := strings.CutPrefix(s, "plain:"); ok {
		return v
	}
	v, ok := strings.CutPrefix(s, "dpapi:")
	if !ok {
		return ""
	}
	in, err := base64.StdEncoding.DecodeString(v)
	if err != nil || len(in) == 0 {
		return ""
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&windows.DataBlob{Size: uint32(len(in)), Data: &in[0]}, nil, nil, 0, nil,
		0x1, &out); err != nil {
		return ""
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return string(unsafe.Slice(out.Data, out.Size))
}
