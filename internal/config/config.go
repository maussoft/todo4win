// Package config keeps the settings of todo4win in
// %APPDATA%\todo4win\settings.json. The lists and tasks are in todo.json in
// the same folder, see package store.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings is everything that is remembered between runs, apart from the
// lists and tasks.
type Settings struct {
	// The window, in pixels; a width of 0 lets Windows choose.
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized"`
	// SidebarHidden is the sidebar folded away (Ctrl+1 or the menu button).
	SidebarHidden bool `json:"sidebarHidden"`
	// Selected is the list that was open.
	Selected string `json:"selected"`

	// Theme is "light", "dark" or "" for the Windows app mode.
	Theme string `json:"theme"`

	// General.
	ConfirmDelete   bool `json:"confirmDelete"`
	AddOnTop        bool `json:"addOnTop"`
	StarredOnTop    bool `json:"starredOnTop"`
	CompletionSound bool `json:"completionSound"`
	DueTodayInMyDay bool `json:"dueTodayInMyDay"`
	// Reminders shows a notification when a reminder is due.
	Reminders bool `json:"reminders"`
	// Background keeps todo4win running in the notification area when its
	// window is closed, so that reminders still come.
	Background bool `json:"background"`

	// Smart lists in the sidebar. My Day and Tasks are always there.
	ShowImportant bool `json:"showImportant"`
	ShowPlanned   bool `json:"showPlanned"`
	// ShowAssigned is Assigned to me, which shows only with an account.
	ShowAssigned  bool `json:"showAssigned"`
	ShowAll       bool `json:"showAll"`
	ShowCompleted bool `json:"showCompleted"`
	// AutoHideEmpty hides smart lists without tasks.
	AutoHideEmpty bool `json:"autoHideEmpty"`

	// PrintDetails prints the steps and notes of the tasks.
	PrintDetails bool `json:"printDetails"`

	// Account is the 103mail account the lists sync with; nil when they
	// stay on this computer.
	Account *Account `json:"account,omitempty"`
}

// Account is a 103mail account. Token is the API token, encrypted for the
// Windows user (see ui.protect), so that settings.json can be copied
// without it.
type Account struct {
	Server     string `json:"server"` // e.g. https://www.103mail.com
	Email      string `json:"email"`
	Name       string `json:"name,omitempty"`
	CustomerID int64  `json:"customerId"`
	MailboxID  int64  `json:"mailboxId"`
	Token      string `json:"token"`
}

// Default returns the settings of a first run, which are those of To Do.
func Default() *Settings {
	return &Settings{
		ConfirmDelete:   true,
		StarredOnTop:    true,
		CompletionSound: true,
		DueTodayInMyDay: true,
		Reminders:       true,
		Background:      true,
		ShowImportant:   true,
		ShowPlanned:     true,
		ShowAssigned:    true,
		PrintDetails:    true,
	}
}

// Dir returns the folder of the settings file.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "todo4win"), nil
}

// Load reads the settings; without a readable file it returns the defaults.
func Load(dir string) *Settings {
	s := Default()
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		return s
	}
	if json.Unmarshal(data, s) != nil {
		return Default()
	}
	return s
}

// Save writes the settings.
func (s *Settings) Save(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "settings.json.tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "settings.json"))
}
