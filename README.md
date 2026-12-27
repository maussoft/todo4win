# todo4win

Microsoft To Do for Windows, without an account. Microsoft retires the To Do
apps on June 30, 2027, and offers no replacement for personal accounts.
todo4win looks and works like the To Do app of Windows: the same sidebar
with My Day and the smart lists, the same lists, groups, steps, reminders and
repeating tasks, the same shortcuts. Your tasks stay in one file on your
computer. Written in Go with [Windigo](https://github.com/rodrigocfd/windigo).

![todo4win](screenshot1.png)

## Features

- **My Day**, the list that starts empty every day. A task added to My Day
  is in it until midnight; after that the light bulb (Suggestions) offers it
  again, under Yesterday or Earlier, together with overdue tasks, tasks due
  soon and recently added ones. Tasks due today can show in My Day by
  themselves (a setting).
- **Smart lists**: Important (starred tasks), Planned (tasks with a due date
  or a reminder, in Earlier, Today, Tomorrow, This week and Later),
  Assigned to me (when signed in), All, Completed and Tasks, the list that
  is always there. Important, Planned, Assigned to me, All and Completed can
  be hidden in the settings, or hidden when empty.
- **Lists and groups**: New list (Ctrl+L) and the button next to it for a
  group. Drag lists to put them in another order or in a group. An emoji at
  the start of a list name is shown as its icon; Change icon picks one.
  The "..." menu of a list has Rename list, Change icon, Sort by, Change theme, Move list to, Print list, Email
  list, Hide completed tasks, Duplicate list and Delete list.
- **Tasks**: the round check box completes a task, with a sound; the star
  makes it important. Click a task for the detail pane, with its title,
  steps (with Promote to task), Add to My Day, Remind me, Add due date,
  Repeat and a note. The right-click menu of a task has the same, and Move
  task to. Drag a task to another place in the list, or onto a list,
  My Day, Important or Planned in the sidebar.
- **Categories**: "Pick a category" in the detail pane, or Categories in
  the right-click menu of a task, puts it in Blue category, Red category
  and the others, or in a category of your own (New category...). A task
  shows its categories in their colours, and search finds them.
- **Assign to**: in a shared list, "Assign to" gives a task to one of the
  people on the list, and Assigned to me shows what was given to you.
- **Due dates** Today, Tomorrow, Next week or any date; **reminders** Later
  today, Tomorrow, Next week or any date and time; **repeat** Daily,
  Weekdays, Weekly, Monthly, Yearly or Custom (every n days, weeks on chosen
  days, months or years). When a repeating task is completed, the next one
  appears with the next due date.
- **Sort** by importance, due date, added to My Day, alphabetically or
  creation date, reversed or not, per list.
- **Search** (Ctrl+F) in titles, steps, notes and list names.
- A theme colour per list, light and dark mode (or the one of Windows).

## Reminders

To Do sends its reminders from the cloud. todo4win has no cloud, so it shows
them itself as Windows notifications, and for that it has to run. When you
close its window it keeps running in the notification area (a setting), and
it can start there when you sign in to Windows (a setting too). Click a
notification to open the task. Exit, in the settings menu or the menu of the
icon in the notification area, or Ctrl+Q, stops it.

Only one todo4win runs at a time: starting it again brings the window back.

## Keyboard

| Key           | Action                                  |
| ------------- | --------------------------------------- |
| Ctrl+N        | Add a task                              |
| Ctrl+L        | New list                                |
| Ctrl+T        | Add the selected task to My Day         |
| Ctrl+D        | Complete the selected task              |
| Ctrl+I        | Mark the selected task as important     |
| Ctrl+F        | Search                                  |
| Ctrl+R        | Sync (without an account: reload the file) |
| Ctrl+1        | Hide or show the sidebar                |
| Ctrl+P        | Print the list                          |
| Ctrl+Q        | Exit                                    |
| Up, Down      | Select the previous or next task        |
| Enter, F2     | Edit the title of the selected task     |
| Space         | Complete the selected task              |
| Delete        | Delete the selected task                |
| Esc           | Close the detail pane                   |
| F1            | This page                               |

## Sync and sharing

Without an account your lists stay on this computer. Settings menu, "Sign
in to sync...", connects todo4win to a [103mail](https://www.103mail.com)
account, or to an account on any server that runs webmail-server. Your lists
then are the same on every computer you sign in on and in the 103mail web
client, which also works on a phone, and they sync every 30 seconds, when
the window comes to the front and on Ctrl+R. todo4win keeps working without
a connection and sends what changed when it is back.

A list can then be shared, as in To Do: "Share list..." in the menu of the
list. Whoever you share it with can add, change, complete and delete its
tasks; they need an address on 103mail or on another server that shares
lists (the Webmail-Federation tasks extension). A shared list has a people
icon, and a task that someone else changed says so at the bottom of its
details. Only the owner renames a shared list, adds and removes people, and
deletes it, which deletes it for everyone; the others can leave it.
Everyone on the list can assign a task to one of the people on it, and
sees the same categories. My Day, reminders, groups and how a list is
sorted stay your own.

When two people change the same task at the same moment, the later change
wins as a whole. The first time you sign in, lists and tasks with the same
name are matched rather than doubled, so signing in on a second computer is
safe.

The password is not kept. The token the server gives instead is kept in
`settings.json`, encrypted for your Windows user.

## What is different

There is no Microsoft account. Flagged email, which needs one, is not
there, and neither are file attachments on tasks. Assigned to me needs a
103mail account, since a task is assigned in a shared list. Reminders
come only while todo4win runs (see above).

## Data

The lists and tasks are in `%APPDATA%\todo4win\todo.json`, a JSON file you
can read and back up. Once a day the previous version is copied to the
`backups` folder next to it, which keeps the last 14 days. "Open data
folder" in the settings menu opens it. The settings are in `settings.json` in the
same folder. Without an account nothing is sent anywhere, and the only
network access is the update check you start yourself.

When you record a problem in bugs4win, todo4win sends it what you do and what
it does, with pictures of its windows, until you stop the recording.

## Install

Download `todo4win-<version>-amd64.msi` from the
[releases](https://github.com/maussoft/todo4win/releases) and run it. It
installs `todo4win.exe` in `%LOCALAPPDATA%\Programs\todo4win` and adds a
"todo4win" shortcut to the Start menu, for the current user only, without
admin rights. To use it without installing, download
`todo4win-<version>-amd64.exe` (or `-arm64.exe` for Windows on ARM) and run
it from anywhere. Check for Updates opens the download page for those.

The installer and the exes are signed by Maussoft B.V. Each release has a
`SHA256SUMS` file. It runs on 64-bit Windows 10 and 11.

## Build (on Linux)

Install the tools once:

    sudo apt install jq wixl msitools wine
    go install github.com/tc-hib/go-winres@latest

Then:

    go test ./...
    ./run.sh

`run.sh` builds `todo4win.exe` and runs it with Wine, which keeps its own
`%APPDATA%`. `./run.sh --demo` opens it with made up lists and tasks, for
screenshots: the settings are the defaults, and nothing is read or saved.
`TODO4WIN_THEME=dark ./run.sh` shows the dark colours. Wine has
no Windows icon font, so the icons are stand-ins there.

`./screenshot.sh` makes the picture in this readme, with `--demo` in Wine, an
icon font and the title bar of Windows 11 drawn around it.

The icon is `winres/icon.svg`. After changing it, run `go run ./tools/genicon`
(needs Inkscape).

## Release

    ./release.sh          # 0.0.0 -> 0.0.1 (build, the default)
    ./release.sh minor    # 0.0.1 -> 0.1.0
    ./release.sh msi      # only build the MSI of the current version

The same script as the other 4win programs: it raises the version in
`winres/winres.json`, runs the tests, builds and signs the MSI and the
portable exes, and creates the GitHub release.

## Layout

- `internal/remote`: syncing with a 103mail account, through the task API of
  webmail-server.
- `internal/store`: the lists and tasks. Smart lists, sorting, search,
  suggestions, repeating, the file, and the made up lists of `--demo`
  (`demo.go`). No user interface, tested on any
  platform.
- `internal/ui`: the window. `app.go` ties it together, `sidebar.go`,
  `tasks.go` and `detail.go` are the three panes, `suggest.go` the
  suggestions of My Day, `menus.go` and `dialogs.go` the menus and dialogs,
  `tray.go` the reminders and the notification area.
- `internal/config`, `internal/update`, `internal/diag`: settings, the
  update check and bugs4win, as in the other 4win programs.
