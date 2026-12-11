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
- Classic (non-themed) control visuals: no v6 comctl32 manifest ships yet, so
  controls render in the classic style. Acceptable for an internal tool;
  packaging (issue #8) may add a manifest and the `windowsgui` subsystem so a
  plain double-click launches the GUI instead of a console window.
- No DPI awareness is declared either: on high-DPI displays Windows
  bitmap-stretches the window, so it stays correctly sized but slightly soft.
  The same manifest work in issue #8 can enable per-monitor-v2 awareness and
  crisp rendering; until then the layout is fixed at 96-DPI coordinates.
- The headless entry (`builder build ...`) is unchanged and remains the only
  automated test seam for Kit assembly behavior (spec #1): tests observe the
  filesystem, never the pixels.