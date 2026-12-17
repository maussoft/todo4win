package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// FileName is the file of the lists and tasks, in the settings folder.
const FileName = "todo.json"

// backups is how many daily copies of the file are kept, in the backups
// folder next to it.
const backups = 14

// Load reads the file in dir. Without a file it returns the data of a
// first start. A file that cannot be read is an error, so that it is not
// overwritten by an empty one.
func Load(dir string) (*Data, error) {
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return New(), nil
	}
	if err != nil {
		return nil, err
	}
	d := &Data{}
	if err := json.Unmarshal(b, d); err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", FileName, err)
	}
	d.ensure()
	return d, nil
}

// Save writes the file in dir: to a temporary file first, which then
// replaces it, so that a crash never leaves half a file. Once a day the
// old file is kept as a backup first.
func (d *Data) Save(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, FileName)
	backup(dir, path, time.Now())
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// backup copies the file to backups/todo-2026-12-17.json when there is no
// copy of today yet, and removes the oldest copies.
func backup(dir, path string, now time.Time) {
	bdir := filepath.Join(dir, "backups")
	name := "todo-" + string(DateOf(now)) + ".json"
	if _, err := os.Stat(filepath.Join(bdir, name)); err == nil {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if os.MkdirAll(bdir, 0o700) != nil || os.WriteFile(filepath.Join(bdir, name), b, 0o600) != nil {
		return
	}
	entries, _ := os.ReadDir(bdir)
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "todo-") && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	for len(names) > backups {
		os.Remove(filepath.Join(bdir, names[0]))
		names = names[1:]
	}
}

// Text returns a list as plain text, for printing and e-mail: the name, the
// open tasks with their steps and notes as withDetails tells, and the
// completed ones.
func Text(name string, sections []Section, today Date, withDetails bool) string {
	var b strings.Builder
	b.WriteString(name + "\n\n")
	for _, s := range sections {
		if len(s.Tasks) == 0 {
			continue
		}
		if s.Title != "" {
			b.WriteString(s.Title + "\n")
		}
		for _, t := range s.Tasks {
			box := "[ ]"
			if t.Done {
				box = "[x]"
			}
			line := box + " " + t.Title
			if t.Important {
				line += " (important)"
			}
			if t.Due != "" {
				line += " - due " + DueText(t.Due, today)
			}
			b.WriteString(line + "\n")
			if !withDetails {
				continue
			}
			for _, st := range t.Steps {
				box := "[ ]"
				if st.Done {
					box = "[x]"
				}
				b.WriteString("      " + box + " " + st.Title + "\n")
			}
			if note := strings.TrimSpace(t.Note); note != "" {
				for _, l := range strings.Split(strings.ReplaceAll(note, "\r\n", "\n"), "\n") {
					b.WriteString("      " + l + "\n")
				}
			}
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}
