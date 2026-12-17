// Command todo4win is Microsoft To Do for Windows, without an account: lists
// and tasks with My Day, steps, reminders and repeating tasks, kept in a
// file on the computer.
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"

	"github.com/maussoft/todo4win/internal/diag"
	"github.com/maussoft/todo4win/internal/ui"
	"github.com/maussoft/todo4win/internal/update"
	"github.com/rodrigocfd/windigo/co"
	wui "github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// version is set at build time by release.sh (-ldflags -X main.version=...).
var version = "dev"

func main() {
	runtime.LockOSThread() // the Win32 GUI is single-threaded

	// --background starts in the notification area, which is how Windows
	// starts it when the user signs in. --demo shows made up lists, for
	// screenshots, and reads and writes nothing.
	var opts ui.Options
	for _, arg := range os.Args[1:] {
		switch arg {
		case "/background", "--background":
			opts.Background = true
		case "/demo", "-demo", "--demo":
			opts.Demo = true
		}
	}
	if !opts.Demo {
		diag.Start("todo4win", version, update.Verify)
	}

	defer func() {
		if r := recover(); r != nil {
			diag.Crash(r, debug.Stack())
			wui.MsgError(nil, "todo4win", "todo4win crashed", fmt.Sprintf("%v\n\n%s", r, debug.Stack()))
			os.Exit(2)
		}
	}()

	// COM is needed for the shell.
	win.CoInitializeEx(co.COINIT_APARTMENTTHREADED | co.COINIT_DISABLE_OLE1DDE)
	defer win.CoUninitialize()

	diag.Exit(ui.Run(version, opts))
}
