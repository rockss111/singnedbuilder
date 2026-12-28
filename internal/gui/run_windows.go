//go:build windows

// The Builder GUI window (ADR-0006): a native Win32 shell implemented
// directly against the syscall package — no third-party GUI dependency, no
// CGO, cross-compiles from Linux per ADR-0005.
//
// This file is control-and-message plumbing ONLY: it reads controls into
// formData, calls the platform-neutral adapter (toRequest, kitSummary,
// readInstallCommand, readLure), and renders what comes back. All build
// behavior lives behind the Kit assembly boundary (internal/kit); tests
// observe that seam, never these pixels.
//
// System DLLs are loaded with LoadLibraryExW(LOAD_LIBRARY_SEARCH_SYSTEM32)
// so a planted copy next to the portable exe cannot be substituted. The
// stdlib's LoadDLL applies that safe search only to the DLLs Go itself
// imports (kernel32, shell32, advapi32, ...); user32, gdi32, comdlg32 and
// ole32 are not among them, so loadSystemDLL loads those explicitly.
//
// Binding facts -- struct derivations, DLL attributions, verification sources
// -- are logged in docs/win32-interop.md.
package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/rockss111/singnedbuilder/internal/kit"
	"github.com/rockss111/singnedbuilder/internal/persona"
)

// ---------------------------------------------------------------------------
// DLL and procedure loading
// ---------------------------------------------------------------------------

const loadLibrarySearchSystem32 = 0x800

var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll") // always loaded in-process; safe via stdlib's known-DLL handling
	procLoadLibraryExW   = kernel32.NewProc("LoadLibraryExW")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	// lstrcpynW copies a NUL-terminated string between two buffers for us, so
	// the clipboard code never has to turn a locked-memory address into an
	// unsafe.Pointer (which vet cannot prove safe). Locked handles stay
	// uintptr syscall arguments; only Go-allocated buffers become pointers.
	procLstrcpynW = kernel32.NewProc("lstrcpynW")
	// Global memory management lives in kernel32, not user32, even though the
	// clipboard is a user32 facility that uses it. These are core kernel32
	// exports present on every Windows since NT, so lazy resolution is safe
	// here -- unlike the DLLs loaded explicitly in bindProcs, whose entry
	// points are bound eagerly to fail fast with a clear error.
	procGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	procGlobalFree   = kernel32.NewProc("GlobalFree")
	procGlobalLock   = kernel32.NewProc("GlobalLock")
	procGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	procGlobalSize   = kernel32.NewProc("GlobalSize")
	// GetStdHandle/GetFileType back DetachedLaunch (issue #11): they answer
	// "was this exe double-clicked, with no console to print usage to?".
	procGetStdHandle = kernel32.NewProc("GetStdHandle")
	procGetFileType  = kernel32.NewProc("GetFileType")
)

func loadSystemDLL(name string) (*syscall.DLL, error) {
	namep, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, _, lastErr := procLoadLibraryExW.Call(uintptr(unsafe.Pointer(namep)), 0, loadLibrarySearchSystem32)
	if h == 0 {
		return nil, fmt.Errorf("loading %s: %w", name, lastErr)
	}
	return &syscall.DLL{Name: name, Handle: syscall.Handle(h)}, nil
}

// user32/gdi32/comdlg32/shell32/ole32 procedures, bound eagerly at startup so a
// missing entry point fails with a clear error instead of panicking on first use.
var (
	user32, gdi32, comdlg32, shell32, ole32 *syscall.DLL

	procCreateWindowExW      *syscall.Proc
	procDefWindowProcW       *syscall.Proc
	procRegisterClassExW     *syscall.Proc
	procDestroyWindow        *syscall.Proc
	procGetMessageW          *syscall.Proc
	procTranslateMessage     *syscall.Proc
	procDispatchMessageW     *syscall.Proc
	procPostMessageW         *syscall.Proc
	procSendMessageW         *syscall.Proc
	procSetWindowTextW       *syscall.Proc
	procGetWindowTextW       *syscall.Proc
	procGetWindowTextLengthW *syscall.Proc
	procEnableWindow         *syscall.Proc
	procShowWindow           *syscall.Proc
	procSetTimer             *syscall.Proc
	procKillTimer            *syscall.Proc
	procMessageBoxW          *syscall.Proc
	procPostQuitMessage      *syscall.Proc
	procLoadCursorW          *syscall.Proc
	procGetSysColorBrush     *syscall.Proc
	procGetStockObject       *syscall.Proc
	procSetBkMode            *syscall.Proc
	procSetBkColor           *syscall.Proc
	procCreateFontW          *syscall.Proc
	procDeleteObject         *syscall.Proc
	procAdjustWindowRectEx   *syscall.Proc
	procGetDpiForWindow      *syscall.Proc
	procSetWindowPos         *syscall.Proc
	procGetWindowRect        *syscall.Proc
	procGetWindow            *syscall.Proc
	procMapWindowPoints      *syscall.Proc
	procOpenClipboard        *syscall.Proc
	procCloseClipboard       *syscall.Proc
	procEmptyClipboard       *syscall.Proc
	procSetClipboardData     *syscall.Proc
	procGetClipboardData     *syscall.Proc

	procGetOpenFileNameW     *syscall.Proc
	procSHBrowseForFolderW   *syscall.Proc
	procSHGetPathFromIDListW *syscall.Proc
	procCoTaskMemFree        *syscall.Proc
)

func bindProcs() error {
	dll, err := loadSystemDLL("user32.dll")
	if err != nil {
		return err
	}
	user32 = dll
	for _, b := range []struct {
		p    **syscall.Proc
		name string
	}{
		{&procCreateWindowExW, "CreateWindowExW"},
		{&procDefWindowProcW, "DefWindowProcW"},
		{&procRegisterClassExW, "RegisterClassExW"},
		{&procDestroyWindow, "DestroyWindow"},
		{&procGetMessageW, "GetMessageW"},
		{&procTranslateMessage, "TranslateMessage"},
		{&procDispatchMessageW, "DispatchMessageW"},
		{&procPostMessageW, "PostMessageW"},
		{&procSendMessageW, "SendMessageW"},
		{&procSetWindowTextW, "SetWindowTextW"},
		{&procGetWindowTextW, "GetWindowTextW"},
		{&procGetWindowTextLengthW, "GetWindowTextLengthW"},
		{&procEnableWindow, "EnableWindow"},
		{&procShowWindow, "ShowWindow"},
		{&procSetTimer, "SetTimer"},
		{&procKillTimer, "KillTimer"},
		{&procMessageBoxW, "MessageBoxW"},
		{&procPostQuitMessage, "PostQuitMessage"},
		{&procLoadCursorW, "LoadCursorW"},
		{&procGetSysColorBrush, "GetSysColorBrush"},
		{&procAdjustWindowRectEx, "AdjustWindowRectEx"},
		{&procSetWindowPos, "SetWindowPos"},
		{&procGetWindowRect, "GetWindowRect"},
		{&procGetWindow, "GetWindow"},
		{&procMapWindowPoints, "MapWindowPoints"},
		{&procOpenClipboard, "OpenClipboard"},
		{&procCloseClipboard, "CloseClipboard"},
		{&procEmptyClipboard, "EmptyClipboard"},
		{&procSetClipboardData, "SetClipboardData"},
		{&procGetClipboardData, "GetClipboardData"},
	} {
		p, err := user32.FindProc(b.name)
		if err != nil {
			return fmt.Errorf("user32.%s: %w", b.name, err)
		}
		*b.p = p
	}
	// GetDpiForWindow (Win10 1607+) is bound best-effort: pre-1607 ignores the
	// manifest's dpiAwareness and bitmap-stretches the window anyway, so a
	// missing export degrades to that legacy behavior (base-DPI layout) instead
	// of failing startup. WM_DPICHANGED likewise never arrives there.
	if procGetDpiForWindow, err = user32.FindProc("GetDpiForWindow"); err != nil {
		procGetDpiForWindow = nil
	}
	// GetStockObject, the background attributes, CreateFontW and
	// DeleteObject are GDI entry points: they live in gdi32.dll, not user32.
	gdi32, err = loadSystemDLL("gdi32.dll")
	if err != nil {
		return err
	}
	for _, b := range []struct {
		p    **syscall.Proc
		name string
	}{
		{&procGetStockObject, "GetStockObject"},
		{&procSetBkMode, "SetBkMode"},
		{&procSetBkColor, "SetBkColor"},
		{&procCreateFontW, "CreateFontW"},
		{&procDeleteObject, "DeleteObject"},
	} {
		p, err := gdi32.FindProc(b.name)
		if err != nil {
			return fmt.Errorf("gdi32.%s: %w", b.name, err)
		}
		*b.p = p
	}
	comdlg32, err = loadSystemDLL("comdlg32.dll")
	if err != nil {
		return err
	}
	if procGetOpenFileNameW, err = comdlg32.FindProc("GetOpenFileNameW"); err != nil {
		return fmt.Errorf("comdlg32.GetOpenFileNameW: %w", err)
	}
	shell32, err = loadSystemDLL("shell32.dll")
	if err != nil {
		return err
	}
	if procSHBrowseForFolderW, err = shell32.FindProc("SHBrowseForFolderW"); err != nil {
		return fmt.Errorf("shell32.SHBrowseForFolderW: %w", err)
	}
	if procSHGetPathFromIDListW, err = shell32.FindProc("SHGetPathFromIDListW"); err != nil {
		return fmt.Errorf("shell32.SHGetPathFromIDListW: %w", err)
	}
	ole32, err = loadSystemDLL("ole32.dll")
	if err != nil {
		return err
	}
	if procCoTaskMemFree, err = ole32.FindProc("CoTaskMemFree"); err != nil {
		return fmt.Errorf("ole32.CoTaskMemFree: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Constants (winuser.h / windowsx.h / commdlg.h / shlobj.h values)
// ---------------------------------------------------------------------------

const (
	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsVscroll          = 0x00200000
	esMultiline        = 0x0004
	esAutoVscroll      = 0x0040
	esAutoHscroll      = 0x0080
	esReadonly         = 0x0800
	esWantReturn       = 0x1000
	bsPushButton       = 0x0000
	bsAutoCheckbox     = 0x0003
	bsAutoRadioButton  = 0x0009
	cbsDropdownList    = 0x0003

	cbAddString = 0x0143
	cbGetCurSel = 0x0147
	cbSetCurSel = 0x0149
	bmSetCheck  = 0x00F1
	bmGetCheck  = 0x00F0

	cbnSelchange = 1
	bnClicked    = 0

	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmEraseBkgnd  = 0x0014
	wmCreate      = 0x0001
	wmSetfont     = 0x0030
	wmCommand     = 0x0111
	wmTimer       = 0x0113
	wmCtlColorSta = 0x0138
	wmDpiChanged  = 0x02e0
	wmApp         = 0x8000

	wmAppBuildDone = wmApp + 1

	swShow = 5

	csHredraw = 0x0002
	csVredraw = 0x0001

	idcArrow = 32512

	colorWindow       = 5
	colorBtnFace      = 15
	nullBrush         = 5
	gmemMoveable      = 0x0002
	cfUnicodeText     = 13
	bkModeTransparent = 1

	ofnExplorer         = 0x00080000
	ofnFileMustExist    = 0x00001000
	ofnPathMustExist    = 0x00000800
	ofnHideReadOnly     = 0x00000004
	bifReturnOnlyFsDirs = 0x0001

	mbOK              = 0x00000000
	mbIconInformation = 0x00000040
	mbIconQuestion    = 0x00000020
	mbYesNo           = 0x00000004
	idYes             = 6

	gwChild       = 5
	gwHwndNext    = 2
	swpNoMove     = 0x0002
	swpNoZorder   = 0x0004
	swpNoActivate = 0x0010

	// stdOutputHandle, invalidHandleVals, and fileTypeUnknown live in
	// stdhandles.go (tag-free) so their arithmetic is pinned by tests on
	// every host.

	selfTestTimerID = 1
	selfTestTimerMS = 300
)

// Control identifiers.
const (
	idPersonaCombo = iota + 1000
	idPackDirEdit
	idPackDirBrowse
	idRadioFile
	idRadioURL
	idPayloadEdit
	idPayloadBrowse
	idStoreDirEdit
	idRepublishCheck
	idJSDropperCheck
	idServerURLEdit
	idTenantEdit
	idOutDirEdit
	idOutDirBrowse
	idBuild
	idStatus
	idSummary
	idCopySummary
	idInstallCmd
	idCopyCmd
	idLure1
	idCopyLure1
	idLure2
	idCopyLure2
)

// ---------------------------------------------------------------------------
// Small Win32 helpers
// ---------------------------------------------------------------------------

func setText(hwnd uintptr, s string) {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return // control text is best-effort; NUL cannot occur in our strings
	}
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(p)))
}

func getText(hwnd uintptr) string {
	n, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	got, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if got == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func enable(hwnd uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	procEnableWindow.Call(hwnd, v)
}

// utf16MultiNull builds a double-NUL-terminated, NUL-separated string list
// as Win32 dialog filters expect ("Desc\0pat\0\0"). The stdlib UTF-16 helper
// rejects embedded NULs, so the pieces are converted individually.
func utf16MultiNull(pieces ...string) []uint16 {
	var out []uint16
	for _, p := range pieces {
		u, err := syscall.UTF16FromString(p)
		if err != nil {
			continue
		}
		out = append(out, u[:len(u)-1]...) // drop the terminating NUL UTF16FromString added
		out = append(out, 0)
	}
	return append(out, 0)
}

// copyToClipboard places text on the Windows clipboard. The clipboard is a
// shared resource: opening it can fail transiently while another process
// holds it, so retry briefly before reporting failure.
func copyToClipboard(text string) error {
	u16, err := syscall.UTF16FromString(text) // NUL-terminated, as CF_UNICODETEXT requires
	if err != nil {
		return err
	}
	opened := false
	for i := 0; i < 10; i++ {
		r, _, _ := procOpenClipboard.Call(0)
		if r != 0 {
			opened = true
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !opened {
		return errors.New("clipboard is busy (another application holds it); try again")
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	mem, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(u16)*2))
	if mem == 0 {
		return errors.New("allocating clipboard memory failed")
	}
	dst, _, _ := procGlobalLock.Call(mem)
	src, _ := syscall.UTF16PtrFromString(text) // Go memory: safe to point at directly
	if dst == 0 || src == nil {
		procGlobalFree.Call(mem)
		return errors.New("locking clipboard memory failed")
	}
	// len(u16) includes the NUL terminator; lstrcpynW copies at most
	// max-1 characters plus the NUL, exactly filling the allocation.
	procLstrcpynW.Call(dst, uintptr(unsafe.Pointer(src)), uintptr(len(u16)))
	procGlobalUnlock.Call(mem)
	h, _, _ := procSetClipboardData.Call(cfUnicodeText, mem)
	if h == 0 {
		// SetClipboardData did not take ownership, so the allocation is still
		// ours to release.
		procGlobalFree.Call(mem)
		return errors.New("setting clipboard data failed")
	}
	return nil // the system owns mem now; do not free it
}

// clipboardText reads text back off the clipboard (used by the self-test to
// verify the clipboard path end to end).
func clipboardText() (string, error) {
	r, _, _ := procOpenClipboard.Call(0)
	if r == 0 {
		return "", errors.New("clipboard is busy")
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", errors.New("clipboard holds no text")
	}
	size, _, _ := procGlobalSize.Call(h) // bytes, including the NUL terminator
	if size <= 2 {
		return "", nil
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return "", errors.New("locking clipboard memory failed")
	}
	defer procGlobalUnlock.Call(h)
	buf := make([]uint16, size/2)
	procLstrcpynW.Call(uintptr(unsafe.Pointer(&buf[0])), p, uintptr(size/2))
	return syscall.UTF16ToString(buf), nil
}

// pickFile shows the standard open-file dialog and returns the chosen path.
func pickFile(parent uintptr, title string) (string, bool) {
	filter := utf16MultiNull("MSI files", "*.msi", "All files", "*.*")
	fileBuf := make([]uint16, 4096)
	var ofn openFileName
	ofn.structSize = uint32(unsafe.Sizeof(ofn))
	ofn.hwndOwner = parent
	ofn.filter = &filter[0]
	ofn.file = &fileBuf[0]
	ofn.maxFile = uint32(len(fileBuf))
	ofn.flags = ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnHideReadOnly
	if title != "" {
		ofn.title, _ = syscall.UTF16PtrFromString(title)
	}
	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false // cancel (or dialog error): no selection to report
	}
	return syscall.UTF16ToString(fileBuf), true
}

// pickFolder shows the folder browser and returns the chosen path. The
// classic dialog style is kept deliberately; the new-style dialog
// (BIF_NEWDIALOGSTYLE) is available now that the v6 comctl32 manifest ships
// (issue #10), but adopting it would change the dialog's shape (resizable,
// with a "Create Folder" button) and belongs in its own ticket.
func pickFolder(parent uintptr, title string) (string, bool) {
	var bi browseInfo
	if title != "" {
		bi.title, _ = syscall.UTF16PtrFromString(title)
	}
	bi.flags = bifReturnOnlyFsDirs
	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", false // cancel
	}
	defer procCoTaskMemFree.Call(pidl)
	pathBuf := make([]uint16, 2048)
	ok, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&pathBuf[0])))
	if ok == 0 {
		return "", false
	}
	return syscall.UTF16ToString(pathBuf), true
}

// sysColorBrush and stockObject wrap Call's three return values for the
// single-handle contexts (WM_CTLCOLORSTATIC's brush, window-class background).
func sysColorBrush(color int) uintptr {
	h, _, _ := procGetSysColorBrush.Call(uintptr(color))
	return h
}

func stockObject(idx int) uintptr {
	h, _, _ := procGetStockObject.Call(uintptr(idx))
	return h
}

// createUiFont builds the shared UI font: 9pt sized for a display at the
// given DPI. The DPI is passed in (rather than read from the screen DC) so
// the font always matches the DPI the layout was scaled for -- after the
// PerMonitorV2 manifest (issue #10) those can differ per monitor.
func createUiFont(dpi int) uintptr {
	height := -int32((9*dpi + 36) / 72) // 9pt at the given DPI; negative = character height
	face, _ := syscall.UTF16PtrFromString("Segoe UI")
	h, _, _ := procCreateFontW.Call(
		uintptr(int32(height)), 0, 0, 0,
		0,       // weight: default
		0, 0, 0, // italic, underline, strikeOut
		1,    // charset: default
		0, 0, // output/clip precision: default
		0, // quality: default
		0, // pitch and family: default
		uintptr(unsafe.Pointer(face)))
	return h
}

// rescaleWindow resizes a top-level window from one DPI to another, keeping
// its position: the outer width/height are scaled with the same integer math
// as the controls inside it (rescaleExtent), so frame and contents stay
// consistent. No-op when the DPI is unchanged.
func rescaleWindow(hwnd uintptr, fromDpi, toDpi int) {
	if fromDpi <= 0 || toDpi <= 0 || fromDpi == toDpi {
		return
	}
	var wr rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	w := rescaleExtent(int(wr.right-wr.left), fromDpi, toDpi)
	h := rescaleExtent(int(wr.bottom-wr.top), fromDpi, toDpi)
	procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(w), uintptr(h),
		swpNoMove|swpNoZorder|swpNoActivate)
}

// eachChild calls fn for every direct child of hwnd. The next sibling is
// captured before fn runs so a fn that moves or resizes the child (SetWindowPos
// can reorder) cannot corrupt the walk. This is deliberately brute-force --
// every control in this window is a direct child, so no nested traversal exists.
func eachChild(hwnd uintptr, fn func(child uintptr)) {
	for child, _, _ := procGetWindow.Call(hwnd, gwChild); child != 0; {
		next, _, _ := procGetWindow.Call(child, gwHwndNext)
		fn(child)
		child = next
	}
}

// rescaleChildren repositions every direct child of hwnd from one DPI to
// another. Each child's client-relative rect is scaled with rescaleExtent;
// positions are converted into the parent's client space first because
// GetWindowRect reports screen coordinates.
func rescaleChildren(hwnd uintptr, fromDpi, toDpi int) {
	if fromDpi <= 0 || toDpi <= 0 || fromDpi == toDpi {
		return
	}
	eachChild(hwnd, func(child uintptr) {
		var cr rect
		procGetWindowRect.Call(child, uintptr(unsafe.Pointer(&cr)))
		// Translate the child's screen-space rect into the parent's client
		// space before scaling: two points (top-left, bottom-right) suffice.
		pts := [2]struct{ x, y int32 }{{cr.left, cr.top}, {cr.right, cr.bottom}}
		procMapWindowPoints.Call(0, hwnd, uintptr(unsafe.Pointer(&pts[0])), 2)
		x := rescaleExtent(int(pts[0].x), fromDpi, toDpi)
		y := rescaleExtent(int(pts[0].y), fromDpi, toDpi)
		w := rescaleExtent(int(pts[1].x-pts[0].x), fromDpi, toDpi)
		h := rescaleExtent(int(pts[1].y-pts[0].y), fromDpi, toDpi)
		procSetWindowPos.Call(child, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			swpNoZorder|swpNoActivate)
	})
}

// refreshUiFont swaps the shared UI font to one sized for dpi and re-applies
// it to every direct child. The old font is deleted only after all controls
// reference the new one, so no control is ever left painting with a freed
// font even if CreateFontW fails (in which case a.font keeps the old handle).
func refreshUiFont(a *app, hwnd uintptr, dpi int) {
	newFont := createUiFont(dpi)
	if newFont == 0 {
		return // keep the existing font rather than risk a null WM_SETFONT
	}
	eachChild(hwnd, func(child uintptr) {
		procSendMessageW.Call(child, wmSetfont, newFont, 1)
	})
	if a.font != 0 {
		procDeleteObject.Call(a.font)
	}
	a.font = newFont
}

// applyDpi retargets the window, its controls, and the shared font from
// fromDpi to toDpi: the one sequence every DPI change runs (startup on a
// non-96-DPI monitor, and WM_DPICHANGED). Callers keep a.dpi in step.
func applyDpi(hwnd uintptr, a *app, fromDpi, toDpi int) {
	rescaleWindow(hwnd, fromDpi, toDpi)
	rescaleChildren(hwnd, fromDpi, toDpi)
	refreshUiFont(a, hwnd, toDpi)
}

// ---------------------------------------------------------------------------
// Application state and entry points
// ---------------------------------------------------------------------------

// app is the single window's state. One Builder process owns one GUI (Run is
// called once per process), so package-level state beats threading it through
// every Win32 callback.
type app struct {
	hwnd uintptr
	font uintptr

	personaCombo uintptr
	packDirEdit  uintptr
	packDirBtn   uintptr
	radioFile    uintptr
	radioURL     uintptr
	payloadEdit  uintptr
	payloadBtn   uintptr
	storeEdit    uintptr
	republish    uintptr
	jsDropper    uintptr
	serverEdit   uintptr
	tenantEdit   uintptr
	outDirEdit   uintptr
	outDirBtn    uintptr
	buildBtn     uintptr
	statusEdit   uintptr
	summaryEdit  uintptr
	cmdEdit      uintptr
	lure1Edit    uintptr
	lure2Edit    uintptr

	personas []string // built-in names; the last combo entry is the custom-pack choice

	// dpi is the display DPI the current layout and font are scaled for;
	// baseDpi until WM_DPICHANGED says otherwise (issue #10).
	dpi int

	mu       sync.Mutex
	outcome  *buildOutcome // result of the in-flight/completed build, for the UI thread
	building bool          // UI-thread only: a build is in flight
}

type buildOutcome struct {
	res *kit.Result
	err error
	// serverBaseURL is what the Operator typed; kitSummary renders it back.
	serverBaseURL string
}

var instance *app

// Run launches the Builder GUI and blocks until the Operator closes it.
func Run() error { return run(false) }

// DetachedLaunch reports whether the process has no usable stdout: true when
// builder.exe was double-clicked (issue #11's GUI-first decision). Under the
// windowsgui subsystem an Explorer launch inherits no console, so
// GetStdHandle(STD_OUTPUT_HANDLE) returns NULL (0) or INVALID_HANDLE_VALUE
// (-1 as uintptr); a terminal run or a pipe (the CI smoke-run) yields a real
// handle and stays on the CLI path. GetFileType then rules out a handle that
// exists but is not connected anywhere.
//
// Binding facts: GetStdHandle/GetFileType live in kernel32 (winbase.h; the
// Win11-22000 export table), so they join the stdlib-known lazy-bound set
// like GlobalAlloc -- kernel32 is always loaded in-process. STD_OUTPUT_HANDLE
// is ((DWORD)-11) per winbase.h; FILE_TYPE_UNKNOWN is 0.
func DetachedLaunch() bool {
	h, _, _ := procGetStdHandle.Call(stdOutputHandle)
	if h == 0 || h == invalidHandleVals {
		return true
	}
	t, _, _ := procGetFileType.Call(h)
	return t == fileTypeUnknown
}

// SelfTest initializes the GUI the way CI smoke-runs do: it verifies the
// clipboard path, registers the window class, creates the window with all its
// controls, pumps messages on a timer, and exits. No pixels are asserted —
// this proves the exe's GUI stack comes up on a real Windows session.
func SelfTest() error {
	if err := bindProcs(); err != nil {
		return err
	}
	if err := copyToClipboard("Builder GUI self-test"); err != nil {
		return fmt.Errorf("clipboard write: %w", err)
	}
	if got, err := clipboardText(); err != nil {
		return fmt.Errorf("clipboard read-back: %w", err)
	} else if got != "Builder GUI self-test" {
		return fmt.Errorf("clipboard round-trip = %q, want %q", got, "Builder GUI self-test")
	}
	return run(true)
}

func run(selfTest bool) error {
	if err := bindProcs(); err != nil {
		return err
	}
	hInst, _, _ := procGetModuleHandleW.Call(0)

	classPtr, _ := syscall.UTF16PtrFromString("BuilderMainWindow")
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndclassEx{
		style:      csHredraw | csVredraw,
		wndproc:    syscall.NewCallback(windowProc),
		instance:   hInst,
		cursor:     cursor,
		background: sysColorBrush(colorBtnFace),
		className:  classPtr,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	atom, _, lastErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return fmt.Errorf("registering the window class: %w", lastErr)
	}

	instance = &app{personas: personaChoices(), dpi: baseDpi}
	// The font must exist before CreateWindowExW: WM_CREATE fires inside that
	// call, and createControls applies a.font to every control it creates.
	// It is built at baseDpi; if the window lands on a higher-DPI monitor the
	// scaling pass below replaces it before anything is shown.
	instance.font = createUiFont(baseDpi)

	// Desired client area; AdjustWindowRectEx converts it to an outer window
	// size for CreateWindowExW.
	client := rect{left: 0, top: 0, right: 1004, bottom: 548}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&client)), wsOverlappedWindow, 0, 0)
	title, _ := syscall.UTF16PtrFromString("Builder")
	hwnd, _, lastErr := procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(classPtr)), uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow,
		0x80000000, 0x80000000, // CW_USEDEFAULT position
		uintptr(client.right-client.left), uintptr(client.bottom-client.top),
		0, 0, hInst, 0)
	if hwnd == 0 {
		return fmt.Errorf("creating the window: %w", lastErr)
	}
	instance.hwnd = hwnd

	// PerMonitorV2 (issue #10): Windows no longer bitmap-stretches this
	// process, so a base-DPI layout on a high-DPI monitor would render small
	// and clipped. Scale the window and every control to the monitor's actual
	// DPI before the first ShowWindow -- nothing is visible yet, so there is
	// no flicker. GetDpiForWindow returns 0 on failure, and is unbound on
	// pre-1607 Windows (which bitmap-stretches regardless): both stay at 96.
	if procGetDpiForWindow != nil {
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi != 0 && int(dpi) != instance.dpi {
			applyDpi(hwnd, instance, baseDpi, int(dpi))
			instance.dpi = int(dpi)
		}
	}

	procShowWindow.Call(hwnd, swShow)
	if selfTest {
		procSetTimer.Call(hwnd, selfTestTimerID, selfTestTimerMS, 0)
	}

	var m msg
	for {
		r, _, lastErr := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) < 0 {
			return fmt.Errorf("message loop: %w", lastErr)
		}
		if int32(r) == 0 { // WM_QUIT
			return nil
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// personaChoices lists the combo entries: every built-in pack (derived from
// what actually ships, so the GUI can never drift) plus the custom-pack choice.
func personaChoices() []string {
	builtIns := persona.BuiltIns()
	return append(builtIns, customPackChoice)
}

const customPackChoice = "Custom pack directory..."

// ---------------------------------------------------------------------------
// Window procedure: control plumbing only
// ---------------------------------------------------------------------------

func windowProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	a := instance
	switch uMsg {
	case wmCreate:
		// The window being created is this callback's own hwnd argument:
		// instance.hwnd is not assigned yet (CreateWindowExW has not
		// returned), so controls parented to it would come out as stray
		// top-level windows.
		if err := createControls(a, hwnd); err != nil {
			// WM_CREATE failure aborts CreateWindowExW on any value < 1;
			// ^uintptr(0) is the -1 Win32 convention in uintptr form.
			return ^uintptr(0)
		}
		updateDependentStates(a)
		setText(a.statusEdit, "Ready.")
		setText(a.summaryEdit, "Build a Kit to see its output here.")
		return 0

	case wmCommand:
		id := wParam & 0xFFFF
		code := uint32(wParam >> 16)
		switch {
		case id == idPersonaCombo && code == cbnSelchange:
			updateDependentStates(a)
		case id == idRadioFile || id == idRadioURL:
			updateDependentStates(a)
		case id == idBuild:
			startBuild(a)
		case id == idPayloadBrowse:
			if p, ok := pickFile(hwnd, "Choose the Payload MSI"); ok {
				setText(a.payloadEdit, p)
			}
		case id == idPackDirBrowse || id == idOutDirBrowse:
			edit := a.packDirEdit
			if id == idOutDirBrowse {
				edit = a.outDirEdit
			}
			if p, ok := pickFolder(hwnd, "Choose the directory"); ok {
				setText(edit, p)
			}
		case id == idCopySummary:
			copyFrom(a, a.summaryEdit, "summary")
		case id == idCopyCmd:
			copyFrom(a, a.cmdEdit, "install command")
		case id == idCopyLure1:
			copyFrom(a, a.lure1Edit, "setup-completion lure")
		case id == idCopyLure2:
			copyFrom(a, a.lure2Edit, "verify-to-continue lure")
		}
		return 0

	case wmCtlColorSta:
		// Result edits render on the window background like other statics,
		// except the ones showing Kit text, which stay white for readability.
		hdc := wParam
		which := lParam
		if which == a.summaryEdit || which == a.cmdEdit || which == a.lure1Edit || which == a.lure2Edit || which == a.statusEdit {
			procSetBkColor.Call(hdc, uintptr(colorWindow))
			return sysColorBrush(colorWindow)
		}
		procSetBkMode.Call(hdc, bkModeTransparent)
		return stockObject(nullBrush)

	case wmDpiChanged:
		// The window moved to a monitor with a different DPI (or its monitor's
		// scaling changed). wParam's loword carries the new X DPI. Windows also
		// hands over a suggested RECT in lParam, but reading it would need an
		// unsafe uintptr-to-pointer cast vet cannot verify; rescaling from the
		// window's known current DPI is self-consistent instead and uses the
		// same integer math TestDPIMonitorRescaling pins.
		newDpi := int(uint32(wParam) & 0xFFFF)
		if newDpi > 0 && newDpi != a.dpi {
			applyDpi(hwnd, a, a.dpi, newDpi)
			a.dpi = newDpi
		}
		return 0

	case wmEraseBkgnd:
		return 1 // erase is handled by the class brush; skipping avoids flicker

	case wmAppBuildDone:
		finishBuild(a)
		return 0

	case wmTimer:
		if wParam == selfTestTimerID {
			procKillTimer.Call(hwnd, selfTestTimerID)
			procPostQuitMessage.Call(0)
		}
		return 0

	case wmClose:
		a.mu.Lock()
		building := a.building
		a.mu.Unlock()
		if building {
			caption, _ := syscall.UTF16PtrFromString("Builder")
			text, _ := syscall.UTF16PtrFromString("A build is in progress. Close anyway?")
			r, _, _ := procMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(caption)),
				mbYesNo|mbIconQuestion)
			if int32(r) != idYes {
				return 0
			}
		}
		procDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return r
}

// updateDependentStates enables/disables controls whose meaning depends on
// the Persona and Payload-source selections. Pure UI state; the boundary
// does the real validation.
func updateDependentStates(a *app) {
	custom := comboSel(a.personaCombo) == int32(len(a.personas)-1)
	enable(a.packDirEdit, custom)
	enable(a.packDirBtn, custom)

	urlMode := isChecked(a.radioURL)
	enable(a.storeEdit, urlMode)
	enable(a.republish, urlMode)
	enable(a.payloadBtn, !urlMode) // the file dialog only makes sense for local files
}

// isChecked and comboSel are the only two ways this file asks a control about
// its state; both updateDependentStates and startBuild read controls through
// them so the query shapes cannot drift apart.
func isChecked(hwnd uintptr) bool {
	v, _, _ := procSendMessageW.Call(hwnd, bmGetCheck, 0, 0)
	return v != 0
}

func comboSel(hwnd uintptr) int32 {
	v, _, _ := procSendMessageW.Call(hwnd, cbGetCurSel, 0, 0)
	return int32(v)
}

func copyFrom(a *app, hwnd uintptr, what string) {
	text := getText(hwnd)
	if err := copyToClipboard(text); err != nil {
		setText(a.statusEdit, "Copy failed: "+err.Error())
		return
	}
	setText(a.statusEdit, "Copied the "+what+" to the clipboard.")
}

// startBuild reads the controls into formData and runs the build off the UI
// thread so a slow URL fetch cannot freeze the window. The goroutine posts
// itself back; the outcome travels through a mutex-guarded slot.
func startBuild(a *app) {
	f := formData{
		PackDir:          getText(a.packDirEdit),
		PayloadFromURL:   isChecked(a.radioURL),
		PayloadPath:      getText(a.payloadEdit),
		PayloadURL:       getText(a.payloadEdit),
		StoreDir:         getText(a.storeEdit),
		Republish:        isChecked(a.republish),
		JSDropper:        isChecked(a.jsDropper),
		ServerBaseURL:    getText(a.serverEdit),
		OutDir:           getText(a.outDirEdit),
		TenantStringsRaw: getText(a.tenantEdit),
	}
	if idx := comboSel(a.personaCombo); idx >= 0 && idx < int32(len(a.personas)-1) {
		f.UseCustomPack = false
		f.PersonaName = a.personas[idx]
	} else {
		f.UseCustomPack = true
	}
	req := f.toRequest()

	a.mu.Lock()
	a.building = true
	a.outcome = nil
	a.mu.Unlock()
	enable(a.buildBtn, false)
	setText(a.statusEdit, "Building... (URL fetches can take up to a minute.)")
	// Clear the previous build's outputs so nothing stale can be copied
	// while this build runs — or after it fails.
	setText(a.summaryEdit, "")
	setText(a.cmdEdit, "")
	setText(a.lure1Edit, "")
	setText(a.lure2Edit, "")

	go func() {
		res, err := kit.Build(req)
		a.mu.Lock()
		a.outcome = &buildOutcome{res: res, err: err, serverBaseURL: f.ServerBaseURL}
		a.mu.Unlock()
		procPostMessageW.Call(a.hwnd, wmAppBuildDone, 0, 0)
	}()
}

// finishBuild renders the boundary's result into the results panel (UI
// thread, driven by the posted message).
func finishBuild(a *app) {
	a.mu.Lock()
	out := a.outcome
	a.building = false
	a.mu.Unlock()
	enable(a.buildBtn, true)
	if out == nil {
		setText(a.statusEdit, "Internal error: build finished without an outcome.")
		return
	}
	if out.err != nil {
		setText(a.statusEdit, "Build failed: "+out.err.Error())
		return
	}
	setText(a.summaryEdit, kitSummary(out.res, out.serverBaseURL))
	cmd, err := readInstallCommand(out.res.KitDir)
	if err != nil {
		setText(a.statusEdit, "Kit assembled, but: "+err.Error())
		return
	}
	setText(a.cmdEdit, cmd)
	lure1, err1 := readLure(out.res.KitDir, lureSetupCompletion)
	lure2, err2 := readLure(out.res.KitDir, lureVerifyToContinue)
	if err1 != nil || err2 != nil {
		setText(a.statusEdit, "Kit assembled, but reading the lure templates failed.")
		return
	}
	setText(a.lure1Edit, lure1)
	setText(a.lure2Edit, lure2)
	setText(a.statusEdit, "Kit assembled in "+out.res.KitDir)
}

// ---------------------------------------------------------------------------
// Control creation
// ---------------------------------------------------------------------------

func createControls(a *app, parent uintptr) error {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	newControl := func(class, text string, style uint32, x, y, w, h int, id int) (uintptr, error) {
		classPtr, _ := syscall.UTF16PtrFromString(class)
		textPtr, _ := syscall.UTF16PtrFromString(text)
		hwnd, _, lastErr := procCreateWindowExW.Call(
			0, uintptr(unsafe.Pointer(classPtr)), uintptr(unsafe.Pointer(textPtr)),
			uintptr(style|wsChild|wsVisible), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			parent, uintptr(id), hInst, 0)
		if hwnd == 0 {
			return 0, fmt.Errorf("creating %s control %q: %w", class, text, lastErr)
		}
		if a.font != 0 {
			procSendMessageW.Call(hwnd, wmSetfont, a.font, 1)
		}
		return hwnd, nil
	}

	var err error
	if a.personaCombo, err = newControl("COMBOBOX", "", cbsDropdownList|wsVscroll, 128, 10, 230, 300, idPersonaCombo); err != nil {
		return err
	}
	for _, name := range a.personas {
		p, _ := syscall.UTF16PtrFromString(name)
		procSendMessageW.Call(a.personaCombo, cbAddString, 0, uintptr(unsafe.Pointer(p)))
	}
	procSendMessageW.Call(a.personaCombo, cbSetCurSel, 0, 0)

	if a.packDirEdit, err = newControl("EDIT", "", esAutoHscroll, 128, 42, 300, 24, idPackDirEdit); err != nil {
		return err
	}
	if a.packDirBtn, err = newControl("BUTTON", "Browse...", bsPushButton, 436, 40, 76, 26, idPackDirBrowse); err != nil {
		return err
	}
	if _, err = newControl("STATIC", "Pack dir:", 0, 12, 44, 110, 20, 0); err != nil {
		return err
	}
	if _, err = newControl("STATIC", "Persona:", 0, 12, 14, 110, 20, 0); err != nil {
		return err
	}
	if _, err = newControl("STATIC", "Payload source:", 0, 12, 76, 110, 20, 0); err != nil {
		return err
	}
	if a.radioFile, err = newControl("BUTTON", "Local file", bsAutoRadioButton, 128, 74, 100, 22, idRadioFile); err != nil {
		return err
	}
	if a.radioURL, err = newControl("BUTTON", "URL", bsAutoRadioButton, 236, 74, 60, 22, idRadioURL); err != nil {
		return err
	}
	procSendMessageW.Call(a.radioFile, bmSetCheck, 1, 0) // local file is the default source
	if a.payloadEdit, err = newControl("EDIT", "", esAutoHscroll, 128, 102, 300, 24, idPayloadEdit); err != nil {
		return err
	}
	if a.payloadBtn, err = newControl("BUTTON", "Browse...", bsPushButton, 436, 100, 76, 26, idPayloadBrowse); err != nil {
		return err
	}
	if _, err = newControl("STATIC", "Store dir:", 0, 12, 134, 110, 20, 0); err != nil {
		return err
	}
	if a.storeEdit, err = newControl("EDIT", "", esAutoHscroll, 128, 132, 300, 24, idStoreDirEdit); err != nil {
		return err
	}
	setText(a.storeEdit, defaultStoreDir())
	if a.republish, err = newControl("BUTTON", "Republish from URL (tenant changed)", bsAutoCheckbox, 128, 162, 300, 22, idRepublishCheck); err != nil {
		return err
	}
	// Issue #18: opt-in checkbox, unchecked by default (no initial BM_SETCHECK),
	// using the same bsAutoCheckbox convention as the republish control.
	if a.jsDropper, err = newControl("BUTTON", "Generate JS Dropper", bsAutoCheckbox, 128, 190, 220, 22, idJSDropperCheck); err != nil {
		return err
	}
	if _, err = newControl("STATIC", "Server URL:", 0, 12, 222, 110, 20, 0); err != nil {
		return err
	}
	if a.serverEdit, err = newControl("EDIT", "", esAutoHscroll, 128, 220, 300, 24, idServerURLEdit); err != nil {
		return err
	}
	if _, err = newControl("STATIC", "Tenants to hide:", 0, 12, 252, 110, 20, 0); err != nil {
		return err
	}
	if a.tenantEdit, err = newControl("EDIT", "", esAutoHscroll, 128, 250, 300, 24, idTenantEdit); err != nil {
		return err
	}
	if _, err = newControl("STATIC", "Output dir:", 0, 12, 282, 110, 20, 0); err != nil {
		return err
	}
	if a.outDirEdit, err = newControl("EDIT", "", esAutoHscroll, 128, 280, 300, 24, idOutDirEdit); err != nil {
		return err
	}
	setText(a.outDirEdit, defaultOutDir())
	if a.outDirBtn, err = newControl("BUTTON", "Browse...", bsPushButton, 436, 278, 76, 26, idOutDirBrowse); err != nil {
		return err
	}
	if a.buildBtn, err = newControl("BUTTON", "Build Kit", bsPushButton, 128, 312, 140, 30, idBuild); err != nil {
		return err
	}
	if a.statusEdit, err = newControl("EDIT", "", esMultiline|esAutoVscroll|esReadonly|wsVscroll, 12, 352, 500, 60, idStatus); err != nil {
		return err
	}

	// Right column: results.
	if _, err = newControl("STATIC", "Kit output:", 0, 530, 12, 200, 20, 0); err != nil {
		return err
	}
	if a.summaryEdit, err = newControl("EDIT", "", esMultiline|esAutoVscroll|esReadonly|wsVscroll, 530, 32, 380, 168, idSummary); err != nil {
		return err
	}
	if _, err = newControl("BUTTON", "Copy summary", bsPushButton, 918, 32, 80, 28, idCopySummary); err != nil {
		return err
	}
	if _, err = newControl("STATIC", "Install command (editable):", 0, 530, 210, 300, 20, 0); err != nil {
		return err
	}
	if a.cmdEdit, err = newControl("EDIT", "", esMultiline|esAutoVscroll|esWantReturn|wsVscroll, 530, 230, 380, 50, idInstallCmd); err != nil {
		return err
	}
	if _, err = newControl("BUTTON", "Copy", bsPushButton, 918, 230, 80, 28, idCopyCmd); err != nil {
		return err
	}
	if _, err = newControl("STATIC", "Lure - setup-completion (editable):", 0, 530, 290, 380, 20, 0); err != nil {
		return err
	}
	if a.lure1Edit, err = newControl("EDIT", "", esMultiline|esAutoVscroll|esWantReturn|wsVscroll, 530, 310, 380, 62, idLure1); err != nil {
		return err
	}
	if _, err = newControl("BUTTON", "Copy", bsPushButton, 918, 310, 80, 28, idCopyLure1); err != nil {
		return err
	}
	if _, err = newControl("STATIC", "Lure - verify-to-continue (editable):", 0, 530, 382, 380, 20, 0); err != nil {
		return err
	}
	if a.lure2Edit, err = newControl("EDIT", "", esMultiline|esAutoVscroll|esWantReturn|wsVscroll, 530, 402, 380, 62, idLure2); err != nil {
		return err
	}
	if _, err = newControl("BUTTON", "Copy", bsPushButton, 918, 402, 80, 28, idCopyLure2); err != nil {
		return err
	}

	// First-run guidance for the Builder itself (user story 34, ADR-0004):
	// always visible, borderless, read-only.
	guidance := firstRunGuidance()
	if _, err = newControl("STATIC", "First run of the Builder:", 0, 12, 424, 300, 20, 0); err != nil {
		return err
	}
	if _, err = newControl("EDIT", guidance, esMultiline|esAutoVscroll|esReadonly, 12, 444, 500, 92, 0); err != nil {
		return err
	}
	return nil
}

// defaultStoreDir keeps URL-mode pins in a stable per-user location so the
// pin (and any trust earned with it) survives across Kit builds and output
// directories.
func defaultStoreDir() string {
	if base := os.Getenv("LOCALAPPDATA"); base != "" {
		return filepath.Join(base, "singnedbuilder", "store")
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		return filepath.Join(cfg, "singnedbuilder", "store")
	}
	return "store"
}

// defaultOutDir puts each Kit in a fresh timestamped directory next to the
// executable: discoverable, and never silently overwriting an earlier Kit.
func defaultOutDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "kit"
	}
	return filepath.Join(filepath.Dir(exe), "kit-"+time.Now().Format("20060102-150405"))
}
