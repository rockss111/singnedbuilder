# Win32 interop: verification playbook

The Builder GUI (ADR-0006) hand-writes its Win32 bindings directly against the
stdlib `syscall` package: hand-laid-out structs in `internal/gui/winstructs.go`,
DLL and entry-point binding in `internal/gui/run_windows.go`. The facts baked
into those files — a struct's size, which DLL exports a function, which members
a header actually compiles on Windows — are invisible to the Go compiler. When
the GUI first landed, three of them settled wrong from memory: GetStockObject
attributed to user32 (a red CI self-test caught it), MSG missing its lPrivate
member and the class struct not matching WNDCLASSEXW (a Microsoft Learn audit
caught those), and OPENFILENAMEW sized 168 instead of 152 (a code-review
sub-agent caught that). This document records how binding facts get verified,
ruled on, and logged. Reach for it when touching the Win32 layer, adding a
struct or entry point, or adjudicating a disputed fact in review.

## Where each kind of fact lives

- **Struct sizes**: `TestWinStructSizes` (`internal/gui/winstructs_test.go`)
  pins each size; the test is the enforcement. Sizes appearing elsewhere in
  this document (the intro, the adjudication log) are episode history, never
  current pins.
- **Per-field derivations and struct rulings** (e.g., why OPENFILENAMEW omits
  the Macintosh-only members): the doc comments in `internal/gui/winstructs.go`.
- **DLL loading policy and the bound entry-point list**: the header comment and
  `bindProcs` in `internal/gui/run_windows.go`.

## Verification sources

In order of preference. A fact gets pinned in code, test, or comment only when
two independent sources agree — one source from memory is how the three errors
above happened.

1. **Local header mirrors** — `/home/rocks/tools/mingw-local/usr/x86_64-w64-mingw32/include/`
   (winuser.h, commdlg.h, shlobj.h, commctrl.h, ...): what the Windows
   toolchains actually compile. Caveat: mingw strips platform conditionals like
   `#ifdef _MAC`, so absence there is evidence but not proof — confirm the
   conditional in Microsoft's own sources before ruling a member out.
2. **Go stdlib** — `$GOROOT/src/internal/syscall/windows/sysdll/sysdll.go`
   (`IsSystemDLL`) and the `sysdll.Add(...)` calls across `$GOROOT/src/syscall/`:
   the DLL names Go itself treats as system DLLs. Read the file for the current
   list; it changes with the toolchain.
3. **Export tables** —
   `https://raw.githubusercontent.com/Mr-Un1k0d3r/WindowsDllsExport/main/Win11-22000/<dll>.dll.txt`
   settles "which DLL exports X" (used to correct the GetStockObject
   attribution).
4. **Microsoft Learn** — API and struct pages. Trap: a page's syntax block can
   list members that are not compiled on Windows; see the OPENFILENAMEW entry
   in the adjudication log below before trusting a field list.

Derive test expectations from these sources, never from the implementation
under test — a pin measured from the code blesses whatever drift the code
already carries (how OPENFILENAMEW=168 survived its own size test).

## Attribution snapshot

Which DLL owns the exports this GUI binds, per the Win11 22000 export tables.
This mirrors what `bindProcs` binds; if the two disagree, the code is right and
this table is stale.

| DLL | Exports bound here | Notes |
| --- | --- | --- |
| kernel32 | LoadLibraryExW, GetModuleHandleW, lstrcpynW, GlobalAlloc/Free/Lock/Unlock/Size, GetStdHandle, GetFileType | stdlib-known; lazy binding is safe — core exports since NT |
| user32 | window/class/message-loop functions, clipboard (Open/Close/Empty/Set/GetClipboardData), MessageBoxW, LoadCursorW, GetSysColorBrush, AdjustWindowRectEx, DPI/rescale (SetWindowPos, GetWindowRect, GetWindow, MapWindowPoints; GetDpiForWindow best-effort — pre-1607 keeps the legacy bitmap-stretched layout) | not stdlib-known — must be loaded explicitly |
| gdi32 | GetStockObject, SetBkMode, SetBkColor, CreateFontW, DeleteObject | not stdlib-known; GDI entry points — a standing misattribution to user32 |
| comdlg32 | GetOpenFileNameW | not stdlib-known; validates lStructSize against its own sizeof (CDERR_STRUCTSIZE) |
| shell32 | SHBrowseForFolderW, SHGetPathFromIDListW | stdlib-known, but loaded explicitly like the others for eager binding |
| ole32 | CoTaskMemFree | not stdlib-known; frees the PIDL that SHBrowseForFolderW allocates |

Why explicit loading matters: the stdlib's `LoadDLL` applies
`LOAD_LIBRARY_SEARCH_SYSTEM32` only to DLLs on its known list; anything else
gets a bare `LoadLibrary` whose search order a planted file next to the exe can
hijack. That is what `loadSystemDLL` exists for, and why every not-known DLL in
the table goes through it.

## Adding a binding

1. Find the definition in the local header mirrors; cross-check Microsoft's
   docs (member notes, not just the syntax block). Two sources must agree.
2. Mirror the header's field order and types exactly — including members that
   look unused. Layout faithfulness is what keeps `unsafe.Sizeof` honest.
3. Add the size pin to `TestWinStructSizes`, derived from the header. A size
   cannot see a trailing field that padding absorbs, so also pin an offset when
   dropping the field would leave the total size unchanged (MSG's lPrivate is
   the example in the test).
4. For a new entry point: check the stdlib known-DLL list first. A known DLL
   can stay lazily bound; an unknown one goes through `loadSystemDLL` and gets
   bound eagerly in `bindProcs`, so a missing export fails at startup with a
   clear error instead of panicking on first use.
5. Record the ruling where the fact is enforced (code or test comment), and add
   the episode to the adjudication log below if external research settled it.

## Adjudication log

- **2026-12-11, OPENFILENAMEW size.** MS Learn's syntax block lists
  lpEditInfo/lpstrPrompt between lpTemplateName and pvReserved → counted to 168
  → shipped and pinned by test → a review sub-agent challenged the count →
  mingw-w64, ReactOS, and SDK headers carry no such members; they are declared
  under `#ifdef _MAC` (Macintosh-only), and Microsoft amended the docs to say
  so (sdk-api commit 0daec12, 2022). Ruling: 152 bytes on x64 Windows. Lesson:
  a header mirror outranks a syntax block for "what compiles on Windows".
- **2026-12-11, GetStockObject and friends.** Attributed to user32 from memory
  → the CI self-test went red (no such entry point there) → export tables put
  GetStockObject, SetBkMode, SetBkColor, CreateFontW, and GetDeviceCaps in
  gdi32.dll. Lesson: attributions come from export tables, not memory.
- **2026-12-11, struct shapes.** MSG was written without its seventh member
  lPrivate, and the window class did not match WNDCLASSEXW (cbSize first,
  iconSm last, int32 extra counts) — both caught only by auditing the
  hand-laid-out types against Microsoft Learn's member notes. Lesson: a size
  check cannot see absorbed fields; audit field-by-field, and pin offsets where
  padding hides drift (see "Adding a binding", step 3).
- **2026-12-11, v6 manifest resource facts (issue #10).** RT_MANIFEST = 24 and
  CREATEPROCESS_MANIFEST_RESOURCE_ID = 1 come from winuser.h/winresrc.h in the
  mingw mirrors. Function existence was double-sourced (winuser.h/wingdi.h plus
  the Win11-22000 user32/gdi32 export tables): GetDpiForWindow, SetWindowPos,
  GetWindowRect, GetWindow, MapWindowPoints, DeleteObject. Constant *values*
  (WM_DPICHANGED = 0x02e0, SWP_* flags, GW_CHILD/GW_HWNDNEXT) have a single
  true source — the header — so they are additionally cross-checked against
  MS Learn's constant pages; an export table proves existence, never a value. The manifest itself is XML source (`cmd/builder/
  builder.manifest`) compiled by `x86_64-w64-mingw32-windres -O coff` into the
  committed `cmd/builder/rsrc_windows_amd64.syso`; Go links a `.syso` matching
  GOOS/GOARCH automatically, no cgo needed. Regenerate after editing the
  manifest with:
  `x86_64-w64-mingw32-windres -O coff cmd/builder/manifest.rc -o cmd/builder/rsrc_windows_amd64.syso`.
  `TestSysoEmbedsTheCommittedManifest` fails when the `.syso` goes stale, so
  drift is caught in ordinary test runs; the XML constants themselves are
  pinned by `cmd/builder/manifest_test.go`.
- **2026-12-11, stdout-handle facts (issue #11).** DetachedLaunch (GUI-first:
  a double-click has no console to print usage to) checks
  GetStdHandle(STD_OUTPUT_HANDLE) + GetFileType. Attributed to kernel32 from
  memory → export tables confirmed (a console-window function living in
  kernel32, not user32 — the same trap as GlobalAlloc). STD_OUTPUT_HANDLE =
  ((DWORD)-11) and FILE_TYPE_UNKNOWN = 0 come from winbase.h in the mingw
  mirror; -11 is passed as its uintptr two's-complement form. Lesson repeats:
  attribute from export tables, not from which facility (console vs. window)
  the API sounds like.
