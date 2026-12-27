package store

import (
	"time"
)

// Demo returns made up lists and tasks for --demo, around the time now: a
// full My Day, starred and planned tasks, steps, notes, reminders,
// repeating and completed tasks, a group and a shared list. It is for
// screenshots and is never saved.
func Demo(now time.Time) *Data {
	d := New()
	today := DateOf(now)
	at := func(days, hour, minute int) time.Time {
		t := today.AddDays(days).Time()
		return time.Date(t.Year(), t.Month(), t.Day(), hour, minute, 0, 0, time.Local)
	}
	// Tasks are added oldest first; created is how many days ago.
	created := 40
	add := func(list *List, title string) *Task {
		t := d.AddTask(list.ID, title, false)
		t.Created = now.AddDate(0, 0, -created).Add(-time.Duration(len(d.Tasks)) * time.Minute)
		t.Modified = t.Created
		if created > 1 {
			created--
		}
		return t
	}
	steps := func(t *Task, done int, titles ...string) {
		for i, s := range titles {
			t.Steps = append(t.Steps, &Step{ID: NewUUID(), Title: s, Done: i < done})
		}
	}
	myDay := func(t *Task) {
		t.MyDay = today
		t.MyDayAt = now.Add(-time.Duration(len(d.Tasks)) * time.Minute)
	}
	done := func(t *Task, daysAgo int) {
		t.Done = true
		t.DoneAt = now.AddDate(0, 0, -daysAgo)
		t.Modified = t.DoneAt
	}

	tasks := d.List(TasksID)
	work := d.AddList("✏️ Work")
	work.Theme = 0
	home := d.AddList("❤️ Home")
	home.Theme = 5
	groceries := d.AddList("☕ Groceries")
	groceries.Theme = 6
	trip := d.AddList("✈️ Trip to Lisbon")
	trip.Theme = 4
	books := d.AddList("⭐ Books to read")
	books.Theme = 1
	holiday := d.AddGroup("Holidays")
	d.MoveList(trip.ID, holiday.ID, 0)
	d.MoveList(books.ID, holiday.ID, 1)
	family := d.AddList("⚽ Family")
	family.Theme = 2
	family.Share = &Share{Owner: "anna@example.com", OwnerName: "Anna", IsOwner: true,
		Members: []string{"anna@example.com", "tom@example.com", "lisa@example.com"}}

	// Tasks.
	t := add(tasks, "Renew passport")
	t.Important = true
	t.Due = today.AddDays(9)
	t.Note = "Book an appointment at the town hall, bring two photos."
	myDay(t)
	t = add(tasks, "Call the dentist")
	t.Remind = at(0, 14, 0)
	myDay(t)
	t = add(tasks, "Back up the photos")
	t.Due = today.AddDays(-2)
	t = add(tasks, "Pay the electricity bill")
	t.Due = today
	t.Repeat = Monthly()
	done(add(tasks, "Return the library books"), 1)

	// Work.
	t = add(work, "Prepare the quarterly review")
	t.Important = true
	t.Due = today.AddDays(1)
	t.Remind = at(1, 9, 0)
	steps(t, 2, "Collect the numbers", "Draft the slides", "Ask Mark for feedback", "Rehearse")
	t.Categories = []string{"Red category", "Q4"}
	t.Note = "Twenty minutes, then questions. The room has a projector, no HDMI adapter."
	myDay(t)
	t = add(work, "Reply to the supplier about the delivery")
	t.Categories = []string{"Blue category"}
	myDay(t)
	t = add(work, "Team meeting notes")
	t.Due = today
	t.Repeat = Weekly()
	t = add(work, "Book a room for the workshop")
	t.Due = today.AddDays(5)
	t = add(work, "Update the onboarding guide")
	steps(t, 0, "Accounts and access", "The first week")
	t = add(work, "Expense report")
	t.Due = today.AddDays(-1)
	t.Important = true
	done(add(work, "Send the invoice to Acme"), 0)
	done(add(work, "Order new business cards"), 3)

	// Home.
	t = add(home, "Water the plants")
	t.Repeat = &Repeat{Every: 1, Unit: Weeks, Days: []time.Weekday{time.Wednesday, time.Sunday}}
	t.Due = today.AddDays(1)
	t = add(home, "Fix the bike light")
	t.Categories = []string{"Errands"}
	myDay(t)
	t = add(home, "Clean out the garage")
	steps(t, 1, "Sort the boxes", "Bring old paint to the recycling centre", "Sell the lawnmower")
	t = add(home, "Change the smoke detector batteries")
	t.Due = today.AddDays(20)
	t.Repeat = Yearly()
	done(add(home, "Hang the new shelves"), 2)

	// Groceries.
	for _, s := range []string{"Bread", "Milk", "Tomatoes", "Coffee beans", "Pasta", "Olive oil", "Apples"} {
		add(groceries, s)
	}
	done(add(groceries, "Eggs"), 0)
	done(add(groceries, "Cheese"), 0)

	// Trip to Lisbon.
	t = add(trip, "Book the hotel")
	t.Important = true
	t.Due = today.AddDays(3)
	t.Note = "Alfama or Baixa, close to a tram stop."
	t = add(trip, "Check in for the flight")
	t.Remind = at(13, 10, 30)
	t.Due = today.AddDays(13)
	t = add(trip, "Pack")
	steps(t, 0, "Sunscreen", "Chargers", "Comfortable shoes", "Travel adapter")
	add(trip, "Tickets for the Oceanário")
	done(add(trip, "Ask for days off"), 6)

	// Books to read.
	for _, s := range []string{"The Name of the Rose", "Pride and Prejudice", "Moby-Dick", "The Count of Monte Cristo"} {
		add(books, s)
	}
	done(add(books, "Don Quixote"), 12)

	// Family, shared.
	t = add(family, "Birthday present for grandma")
	t.Due = today.AddDays(6)
	t.Important = true
	t.ChangedBy = "lisa@example.com"
	t.Assignee = "tom@example.com"
	t.Categories = []string{"Purple category"}
	t.Modified = now.Add(-2 * time.Hour)
	t = add(family, "Plan the weekend at the coast")
	t.ChangedBy = "tom@example.com"
	steps(t, 1, "Pick a date", "Rent a cottage", "Who brings what")
	add(family, "Take the car for its service")

	d.ensure()
	return d
}
