# Releasing and running the Builder

The Builder ships as a single portable Windows executable (ADR-0004): one
unsigned `builder.exe`, no install, nothing else to obtain. This page covers
how an Operator runs it and how a maintainer cuts a release.

## Running the Builder (Operator)

Download `builder.exe` from the repository's Releases page and run it on any
Windows 10/11 PC. There is nothing to install: the exe is a static binary that
imports only DLLs already present in Windows (no .NET, no VC++ runtime), and
local-input builds (`-payload` with a local file) work fully offline.

### First run: the SmartScreen warning is expected

Because the Builder is unsigned (ADR-0001, ADR-0004), Windows may show a
**"Windows protected your PC"** (SmartScreen) prompt the first time you run it.
**This is expected, not a broken tool.** Click **"More info"**, then
**"Run anyway"**. You only need to do this once per machine.

The warning is a reputation effect of unsigned exes on a machine that has never
seen the file — it says nothing about the Builder's safety, and it is separate
from the Builder's own goal: the Kits it assembles are what must run warning-free
on a Target machine (Hard Zero, GLOSSARY). The Builder repeats this guidance in
its GUI on first run, so the warning is documented at the point of use, not
hidden.

### Using it

- Open the GUI: double-click `builder.exe` (no console window opens), or run
  `builder.exe gui`.
- Assemble a Kit headlessly, e.g.:
  `builder.exe build -payload <file.msi> -persona <name> -server-url <url> -out <dir>`
  (`builder.exe` with no arguments in a terminal prints the full usage; the
  exe is a GUI-subsystem build (issue #11), so it also opens the GUI when
  double-clicked. Piped and redirected output from cmd/PowerShell works as
  usual.)
- **JS Dropper is opt-in and off by default:** leave the GUI checkbox
  **Generate JS Dropper** unchecked or omit the CLI flag `-js-dropper` to keep
  the existing ClickFix artifacts, upload list, and summary unchanged. Ticking
  the checkbox or adding `-js-dropper` emits the additive hosted standalone
  encrypted JS Dropper (`site/<installer stem>.js`, or `-dropper.js` on a `.js`
  installer collision), hosted Continue page
  (`site/<installer stem>Continue.html`), and Kit-root webpage/email button
  snippets for routes (a)/(b); the label defaults to editable **Continue**.
  Enabled CLI summaries list the two extra hosted files and Operator snippets
  separately; GUI summaries pair hosted files with their upload destinations and
  list snippets separately (snippets are not hosted server files). See
  `README.md`, ADR-0007/ADR-0008, and the route evidence caveats for details.

## Cutting a release (Maintainer)

Releases are produced by `.github/workflows/release.yml`. To cut one:

1. **Update the version.** The Builder's version is the `version` constant in
   `cmd/builder/main.go`; set it to the release you are about to tag (this step
   is manual — there is no link-time version stamping yet).
2. **Tag and push:** `git tag v<version> && git push origin v<version>`.

The `v*` tag triggers the release workflow, which on a clean Windows runner:
builds the single-file exe (CGO off, GUI subsystem — verified against the PE
header), smoke-runs it and its GUI self-test, computes a SHA-256, and publishes
a GitHub Release containing `builder.exe`,
`builder.exe.sha256`, and notes that document the expected first-run SmartScreen
warning.

You can validate the pipeline without publishing by running it manually
(**Actions → release → Run workflow**, i.e. `workflow_dispatch`); that builds,
smoke-runs, and uploads the artifact but skips the public Release step.

`workflow_dispatch` only sees workflows on the repo's **default branch** — if a dispatch 404s, check `gh repo view --json defaultBranchRef` and repoint with `gh repo edit --default-branch <branch>` if it's stale.
