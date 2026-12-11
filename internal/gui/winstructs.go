// Hand-laid-out Win32 struct layouts (ADR-0006): field order and types mirror
// the C headers so Go's alignment reproduces the MSVC layout. This file carries
// no build tags on purpose -- the types are pure data, and keeping them visible
// on every host lets TestWinStructSizes pin their sizes against the headers in
// ordinary `go test` runs, instead of leaving layout drift to surface in the CI
// Windows self-test or on an Operator's machine.
package gui

// wndclassEx mirrors WNDCLASSEXW (winuser.h), the structure RegisterClassExW
// takes. cbSize must come first and hold sizeof(WNDCLASSEX); hIconSm comes
// last. Handing RegisterClassExW the older WNDCLASSW shape (no cbSize/hIconSm,
// and 16-bit cbClsExtra/cbWndExtra) would make Windows read `style` as
// `cbSize` and misregister or reject the class.
type wndclassEx struct {
	cbSize     uint32
	style      uint32
	wndproc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

// msg mirrors MSG (winuser.h). lPrivate is filled by GetMessageW and never read
// here; it is listed so the struct matches the C layout exactly instead of
// leaning on trailing padding for the bytes GetMessageW writes.
type msg struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	x, y     int32
	lPrivate uint32
}

// openFileName mirrors OPENFILENAMEW (commdlg.h). The trailing editInfo, prompt,
// pvReserved, dwReserved and flagsEx fields are unused but must be present:
// GetOpenFileNameW requires lStructSize == sizeof(OPENFILENAME), so dropping the
// unused tail would shrink the struct and leave those fields at wrong offsets.
type openFileName struct {
	structSize    uint32
	hwndOwner     uintptr
	hInstance     uintptr
	filter        *uint16
	customFilter  *uint16
	maxCustFilter uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	templateName  *uint16
	editInfo      uintptr
	prompt        *uint8
	pvReserved    uintptr
	dwReserved    uint32
	flagsEx       uint32
}

// browseInfo mirrors BROWSEINFOW (shlobj.h).
type browseInfo struct {
	hwndOwner   uintptr
	pidlRoot    uintptr
	displayName *uint16
	title       *uint16
	flags       uint32
	callback    uintptr
	lParam      uintptr
	image       int32
}

// rect mirrors RECT (windef.h), used for AdjustWindowRectEx.
type rect struct {
	left, top, right, bottom int32
}
