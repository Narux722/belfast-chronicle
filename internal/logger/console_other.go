//go:build !windows

package logger

// NoConsoleSelection does nothing: only a Windows console stops its program when
// text is selected in it.
func NoConsoleSelection() (restore func()) { return func() {} }
