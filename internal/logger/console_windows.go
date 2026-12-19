package logger

import (
	"os"

	"golang.org/x/sys/windows"
)

// NoConsoleSelection takes from the server's console window the selection with
// the mouse (quick edit), so that a click in it doesn't stop what is written. It
// gives what leaves the window as it was. Without a console there is nothing to
// do.
func NoConsoleSelection() (restore func()) {
	input := windows.Handle(os.Stdin.Fd())
	var mode uint32
	if windows.GetConsoleMode(input, &mode) != nil || mode&windows.ENABLE_QUICK_EDIT_MODE == 0 {
		return func() {}
	}
	if windows.SetConsoleMode(input, mode&^windows.ENABLE_QUICK_EDIT_MODE|windows.ENABLE_EXTENDED_FLAGS) != nil {
		return func() {}
	}
	return func() { _ = windows.SetConsoleMode(input, mode|windows.ENABLE_EXTENDED_FLAGS) }
}
