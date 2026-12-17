package store

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Date is a day without a time, as "2006-01-02", in the local time zone.
// The empty Date is no date. Dates compare as strings.
type Date string

const dateLayout = "2006-01-02"

// DateOf returns the day of a time.
func DateOf(t time.Time) Date { return Date(t.In(time.Local).Format(dateLayout)) }

// Time returns the start of the day, local time.
func (d Date) Time() time.Time {
	t, err := time.ParseInLocation(dateLayout, string(d), time.Local)
	if err != nil {
		return time.Time{}
	}
	return t
}

// AddDays returns the date n days later.
func (d Date) AddDays(n int) Date { return DateOf(d.Time().AddDate(0, 0, n)) }

// Weekday returns the day of the week.
func (d Date) Weekday() time.Weekday { return d.Time().Weekday() }

// Unit is the unit of a repetition.
type Unit string

const (
	Days   Unit = "day"
	Weeks  Unit = "week"
	Months Unit = "month"
	Years  Unit = "year"
)

// Repeat is how a task repeats: every Every units. For weeks, Days are the
// days of the week it falls on; none means the same day each week.
type Repeat struct {
	Every int            `json:"every"`
	Unit  Unit           `json:"unit"`
	Days  []time.Weekday `json:"days,omitempty"`
}

// The repetitions in the Repeat menu.
func Daily() *Repeat   { return &Repeat{Every: 1, Unit: Days} }
func Weekly() *Repeat  { return &Repeat{Every: 1, Unit: Weeks} }
func Monthly() *Repeat { return &Repeat{Every: 1, Unit: Months} }
func Yearly() *Repeat  { return &Repeat{Every: 1, Unit: Years} }
func Weekdays() *Repeat {
	return &Repeat{Every: 1, Unit: Weeks, Days: []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}}
}

// IsWeekdays tells whether it is the Weekdays repetition.
func (r *Repeat) IsWeekdays() bool {
	return r != nil && r.Every == 1 && r.Unit == Weeks && slices.Equal(r.sortedDays(), Weekdays().Days)
}

func (r *Repeat) sortedDays() []time.Weekday {
	d := slices.Clone(r.Days)
	slices.Sort(d)
	return slices.Compact(d)
}

// Next returns the next date after d.
func (r *Repeat) Next(d Date) Date {
	every := max(r.Every, 1)
	t := d.Time()
	switch r.Unit {
	case Weeks:
		days := r.sortedDays()
		if len(days) == 0 {
			return DateOf(t.AddDate(0, 0, 7*every))
		}
		// A later day in the same week, else the first day of the week
		// every weeks later. Weeks start on Sunday, as in To Do.
		wd := t.Weekday()
		for _, x := range days {
			if x > wd {
				return DateOf(t.AddDate(0, 0, int(x-wd)))
			}
		}
		start := t.AddDate(0, 0, -int(wd)+7*every)
		return DateOf(start.AddDate(0, 0, int(days[0])))
	case Months:
		return addMonths(d, every)
	case Years:
		return addMonths(d, 12*every)
	default:
		return DateOf(t.AddDate(0, 0, every))
	}
}

// addMonths adds months and keeps the day, or the last day of a month
// that is shorter: January 31 is followed by February 28.
func addMonths(d Date, n int) Date {
	t := d.Time()
	y, m, day := t.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.Local)
	last := first.AddDate(0, 1, -1).Day()
	return DateOf(time.Date(first.Year(), first.Month(), min(day, last), 0, 0, 0, 0, time.Local))
}

var shortDays = []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

// String returns the text of the detail pane: "Daily", "Weekdays",
// "Every 2 weeks on Mon, Thu".
func (r *Repeat) String() string {
	if r == nil {
		return ""
	}
	if r.IsWeekdays() {
		return "Weekdays"
	}
	names := map[Unit][2]string{Days: {"Daily", "day"}, Weeks: {"Weekly", "week"}, Months: {"Monthly", "month"}, Years: {"Yearly", "year"}}
	n, ok := names[r.Unit]
	if !ok {
		n = names[Days]
	}
	s := n[0]
	if r.Every > 1 {
		s = fmt.Sprintf("Every %d %ss", r.Every, n[1])
	}
	if r.Unit == Weeks && len(r.Days) > 0 {
		var ds []string
		for _, d := range r.sortedDays() {
			ds = append(ds, shortDays[d])
		}
		s += " on " + strings.Join(ds, ", ")
	}
	return s
}

// Bucket is a section of the Planned list.
type Bucket int

const (
	Earlier Bucket = iota
	Today
	Tomorrow
	ThisWeek
	Later
)

var bucketNames = []string{"Earlier", "Today", "Tomorrow", "This week", "Later"}

func (b Bucket) String() string { return bucketNames[b] }

// PlannedDate is the date a task is planned on: its due date, or else the
// day of its reminder.
func (t *Task) PlannedDate() Date {
	if t.Due != "" {
		return t.Due
	}
	if !t.Remind.IsZero() {
		return DateOf(t.Remind)
	}
	return ""
}

// BucketOf returns the section of the Planned list for a date. This week
// is up to and including Saturday; Sunday starts Later.
func BucketOf(d, today Date) Bucket {
	switch {
	case d < today:
		return Earlier
	case d == today:
		return Today
	case d == today.AddDays(1):
		return Tomorrow
	case d <= today.AddDays(int(time.Saturday-today.Weekday())):
		return ThisWeek
	}
	return Later
}

// DueText is what a task row and the detail pane say about a due date:
// "Today", "Tomorrow", "Yesterday", or "Fri, Dec 18", with the year when it
// is not this year.
func DueText(d, today Date) string {
	switch d {
	case today:
		return "Today"
	case today.AddDays(1):
		return "Tomorrow"
	case today.AddDays(-1):
		return "Yesterday"
	}
	t := d.Time()
	if t.Year() != today.Time().Year() {
		return t.Format("Mon, Jan 2, 2006")
	}
	return t.Format("Mon, Jan 2")
}

// RemindText is what the detail pane says about a reminder:
// "Remind me at 9:00 AM" and "Today", "Tomorrow" or "Fri, Dec 18".
func RemindText(t time.Time, today Date) (string, string) {
	return "Remind me at " + t.Format("3:04 PM"), DueText(DateOf(t), today)
}

// Quick dates of the menus, from now.

// NextWeek is the Monday of next week, as in To Do.
func NextWeek(today Date) Date {
	n := (8 - int(today.Weekday())) % 7
	if n == 0 {
		n = 7
	}
	return today.AddDays(n)
}

// LaterToday is a reminder later today: the next whole hour after now
// plus three hours, as in To Do ("Later today 4:00 PM"). It is past
// midnight when now is late.
func LaterToday(now time.Time) time.Time {
	hour := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), 0, 0, 0, now.Location())
	if hour.Equal(now) {
		return hour.Add(3 * time.Hour)
	}
	return hour.Add(4 * time.Hour)
}

// At returns the time on day d at hour h, local time.
func At(d Date, h, m int) time.Time {
	t := d.Time()
	return time.Date(t.Year(), t.Month(), t.Day(), h, m, 0, 0, time.Local)
}
