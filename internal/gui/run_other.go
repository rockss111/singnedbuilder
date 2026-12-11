//go:build !windows

package gui

import "errors"

// errNoGUI explains why the GUI cannot start here and what to use instead.
// The Builder GUI is a native Win32 shell (ADR-0006); other hosts run the
// headless entry point, which is also the only automated test seam (spec #1).
var errNoGUI = errors.New("the Builder GUI runs on Windows; on this system use the headless entry (builder build ...)")

// Run launches the Builder GUI and blocks until it closes. On non-Windows
// hosts it fails with guidance toward the headless entry point.
func Run() error { return errNoGUI }

// SelfTest exercises GUI initialization the way CI smoke-runs do: on
// non-Windows hosts there is no window system to initialize, so it fails
// with the same guidance as Run.
func SelfTest() error { return errNoGUI }

// DetachedLaunch reports whether the process was started without any console
// (issue #11: a double-click of builder.exe on Windows). Off Windows there is
// no console-less GUI launch to distinguish, so it is always false -- bare
// `builder` keeps printing usage on these hosts.
func DetachedLaunch() bool { return false }
