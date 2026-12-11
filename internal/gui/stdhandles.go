// Handle constants for the DetachedLaunch check (issue #11), in a
// build-tag-free file like winstructs.go and dpiscale.go: the values are
// platform-independent arithmetic that tests can pin on every host, even
// though only run_windows.go consumes them.

package gui

const (
	// stdOutputHandle is STD_OUTPUT_HANDLE = ((DWORD)-11) per winbase.h,
	// in the two's-complement form syscall expects for a uintptr argument.
	stdOutputHandle = ^uintptr(10)
	// invalidHandleVals is INVALID_HANDLE_VALUE (-1 as a handle).
	invalidHandleVals = ^uintptr(0)
	// fileTypeUnknown is FILE_TYPE_UNKNOWN, what GetFileType reports for a
	// handle that exists but connects nowhere.
	fileTypeUnknown = 0x0
)
