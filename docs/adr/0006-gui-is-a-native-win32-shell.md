---
status: accepted
---

# Builder GUI is a native Win32 shell over the Kit boundary

ADR-0004 requires the Builder to be double-clickable on any Windows PC; ADR-0005
chose Go but deferred the GUI framework to the GUI ticket (issue #7), under one
constraint: whatever is chosen must stay within Go's CGO-free cross-compile
story or explicitly re-decide the stack. This record makes that choice: the GUI
is a native Win32 application window implemented directly against the
`syscall` package (stdlib only), as a thin shell over the Kit assembly
boundary. All build logic stays in `internal/kit`; the GUI maps controls to a
`kit.Request` and renders the boundary's outputs.

## Considered Options

- Native widget toolkit from a third party (Fyne, Wails, walk): rejected —
  Fyne needs CGO (OpenGL bindings), breaking the ADR-0005 cross-compile story;
  Wails drags in a Node toolchain for its frontend; walk is pure Go but adds a
  dependency whose maintenance has stalled, and still needs a resource step for
  manifests. None buys capability this one-window form app cannot get from the
  stdlib.
- Localhost web UI opened in the default browser: not rejected on merit —
  ADR-0004 already defers web-delivered Builder UIs — but the Operator asked
  for an application, and a browser dependency (plus port binding) is friction
  this tool does not need. Revisit if the Win32 shell proves painful.
- Raw Win32 via stdlib `syscall` (`LoadLibraryExW` with
  `LOAD_LIBRARY_SEARCH_SYSTEM32`, hand-laid-out struct definitions, message
  loop): accepted — zero dependencies, CGO-free, cross-compiles from Linux per
  ADR-0005, and the app's surface (one window of form controls) is small
  enough that the syscall layer stays thin.

## Consequences

- `internal/gui` splits in two: platform-neutral adapter code (form-state to
  `kit.Request` mapping, rendering of boundary outputs, guidance texts) that
  runs and is tested on any OS, and the Windows-only window/message-loop glue,
  which contains no build logic by construction.
- The window glue cannot be exercised on the Linux dev machine or in `go
  test`; its safety net is `builder gui -selftest` (create the window, pump
  messages, exit) smoke-run on the CI Windows runner, plus `GOOS=windows
  go vet` in CI. Struct layouts get one more net: the hand-laid-out types
  live in a build-tag-free file so `TestWinStructSizes` pins each size to its
  C header value in ordinary `go test` runs — truncation or a wrong struct
  variant fails there before any push. What no net reaches is the dialog
  calls themselves: opening and dismissing open/file and folder-browse
  dialogs is first exercised on an Operator's machine. The binding facts behind
  these nets — how each size was derived, which DLL owns which export, where to
  verify — are logged in `docs/win32-interop.md`.
- Themed control visuals ship via an embedded v6 comctl32 activation context
  (`cmd/builder/builder.manifest`, compiled into the exe as a `.syso` resource
  on Windows/amd64; issue #10). The manifest is source text guarded by
  `manifest_test.go`; regenerating the `.syso` after editing it is documented
  in `docs/win32-interop.md`. The exe also carries the `windowsgui` PE
  subsystem (issue #11, GUI-first): a double-click launches the GUI with no
  console window, while terminal and piped invocations keep the CLI usage
  output — `DetachedLaunch` decides which path a bare `builder` takes.
- Per-monitor-v2 DPI awareness is declared in the same manifest, and the GUI
  implements the layout scaling that commitment requires: control rectangles
  and the shared font are rescaled when the window is created on a non-96-DPI
  monitor and on `WM_DPICHANGED` (`internal/gui/dpiscale.go` holds the
  integer math, pinned by tests on any OS; the message glue runs only on
  Windows). Layout coordinates in `createControls` stay written at base-DPI
  (96) units.
- The headless entry (`builder build ...`) is unchanged and remains the only
  automated test seam for Kit assembly behavior (spec #1): tests observe the
  filesystem, never the pixels.
