---
status: accepted
---

# Builder implementation stack is Go (statically compiled)

ADR-0004 requires the Builder to be a single unsigned .exe for Windows 10/11 with no runtime prerequisites, working offline for local-input builds, and producible from the Linux dev machine or CI. We chose Go: `go build` cross-compiles from Linux to a self-contained `windows/amd64` exe with CGO disabled — one static file, zero installed-runtime dependencies (no .NET, no VC++ redist), fully offline after the module cache is warm, and every toolchain step runs identically on a Linux dev box and a GitHub-hosted Windows runner. The accepted trade-off is language lock-in for anyone contributing to the Builder; that is acceptable because the alternative stacks all fail at least one ADR-0004 constraint or complicate it (see options).

## Considered Options

- .NET (self-contained single-file publish): rejected — works, but produces large exes (~70–100 MB), and single-file extraction/trimming has Windows-version sharp edges that must be re-proven per target; slower to build in CI.
- Rust: rejected — no hard constraint violated, but cross-compiling from Linux to Windows needs extra toolchain setup (linker/target installs) and the ecosystem has no advantage over Go here; deferred as a fallback if Go hits a wall.
- C/C++ with MinGW-w64: rejected — viable but maximizes developer friction for a GUI app and offers no payoff at this project's scale.
- Python/PyInstaller or Node/pkg: rejected — PyInstaller is a prerequisite-ish bundle (antivirus-hostile, fragile across Windows versions); pkg is unmaintained and heavy.
- Statically compiled Go binary: accepted — meets every ADR-0004 constraint natively: cross-compiles from Linux, static single file, no prerequisites, offline builds, trivial CI.

## Consequences

- The Builder (GUI included, per ADR-0004) is expected to be written in Go; GUI framework choice is deferred to the GUI ticket but must stay within Go's CGO-free cross-compile story or explicitly re-decide here.
- Contributors need the Go toolchain; no Windows host required for building the Builder itself.
- This is a stack lock-in decision — changing it later means rewriting the Builder, which is why it is recorded as an ADR rather than a note.
