package store

import (
	"hash/fnv"
	"slices"
	"strings"
)

// CategoryColors are the colours a category can have, in the order every
// client of the tasks API uses: a category is only its name, and its colour
// follows from that the same way everywhere.
var CategoryColors = []string{"Blue", "Green", "Orange", "Purple", "Red", "Yellow"}

// DefaultCategories are the categories To Do offers before any is made.
var DefaultCategories = []string{"Blue category", "Green category", "Orange category", "Purple category",
	"Red category", "Yellow category"}

// maxCategories is how many categories a task can have (RFC 16.3).
const maxCategories = 25

// CategoryColor returns the index in CategoryColors of a category: the
// colour its first word names, or else one picked by the FNV-1a hash of the
// name in lower case.
func CategoryColor(name string) int {
	name = strings.ToLower(strings.TrimSpace(name))
	if f := strings.Fields(name); len(f) > 0 {
		for i, c := range CategoryColors {
			if f[0] == strings.ToLower(c) {
				return i
			}
		}
	}
	h := fnv.New32a()
	h.Write([]byte(name))
	return int(h.Sum32() % uint32(len(CategoryColors)))
}

// Categories returns the categories to pick from: the defaults, then every
// other one a task has, alphabetically.
func (d *Data) Categories() []string {
	out := slices.Clone(DefaultCategories)
	var more []string
	for _, t := range d.Tasks {
		for _, c := range t.Categories {
			if !containsFold(out, c) && !containsFold(more, c) {
				more = append(more, c)
			}
		}
	}
	slices.SortFunc(more, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return append(out, more...)
}

// HasCategory tells whether a task has a category, case ignored.
func (t *Task) HasCategory(name string) bool { return containsFold(t.Categories, name) }

// ToggleCategory adds a category to a task, at the end, or removes it. A
// name that is empty, too long, or one more than a task can have is left
// out.
func (t *Task) ToggleCategory(name string) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 255 {
		return
	}
	if t.HasCategory(name) {
		t.Categories = slices.DeleteFunc(t.Categories, func(c string) bool { return strings.EqualFold(c, name) })
		return
	}
	if len(t.Categories) < maxCategories {
		t.Categories = append(t.Categories, name)
	}
}

func containsFold(list []string, s string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, s) })
}
