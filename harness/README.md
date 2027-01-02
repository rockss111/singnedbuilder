# Harness battery — operator protocol

Purpose: measure Windows' warning gates (SmartScreen, browser download, Defender)
on clean VMs instead of assuming them, so Hard Zero claims rest on evidence.
This is battery **phase 1** (issue #3): answer the open gate questions before any
promise is made. The evidence format is reused unchanged by release-gate (#9)
and the Hard Zero route runs documented in
[`evidence/runs/README.md`](evidence/runs/README.md).

Everything here runs on a **clean Windows VM you drive by hand**. The scripts do
the mechanical parts (download + check MOTW, apply MOTW, grade the sanity
controls); the warning-gate observations are human-recorded, because "a dialog
appeared" is the signal and only eyes on the real desktop can report it. Gate
behavior is never mocked (spec #1, Testing Decisions).

To reproduce such a guest from scratch on a Linux host with no sudo and no KVM,
follow [`docs/vm-runbook.md`](../docs/vm-runbook.md); its observation protocol is
how a non-human operator (or a vision-reading agent) records gates without
fighting the VM.

## What's in here

| Path | What it is |
|------|------------|
| `battery/motw-lib.ps1` | Pure helpers (Zone.Identifier parsing, run-validity grading). Unit-tested via `motw-lib.Tests.ps1`. |
| `battery/Invoke-FetcherBattery.ps1` | Downloads a fixture with each fetcher and reports which leave MOTW. |
| `battery/Apply-ManualMotw.ps1` | Writes a Zone.Identifier by hand for deterministic marked-file tests. |
| `battery/Invoke-SanityControls.ps1` | Records the two sanity controls and refuses to certify a broken run. |
| `controls/hello.exe` | Fresh unsigned build — **must** warn. If it doesn't, the VM is broken. |
| `candidates/stub-installer.exe` | Throwaway unsigned "installer-like" exe for Defender observation. |
| `candidates/persona-installer-hta.html` | Throwaway HTML-application candidate (rename a copy to `.hta`). |
| `evidence/FORMAT.md` | The per-run evidence log schema — one file per VM run, reused by #9. |

`hello.exe` and `stub-installer.exe` are built from `assets/` (Go, cross-compiled
from Linux, `CGO_ENABLED=0`) and committed as test assets so a copy of this repo
onto a VM is self-contained. Rebuild them with the commands at the bottom.

## Before you run: prepare two clean VMs

1. A clean **Windows 10 (1803+)** snapshot and a clean **Windows 11** snapshot,
   restored to their pristine state before every run. Any prior downloads, tweaks,
   or reputation carryover invalidate the run.
2. A reachable **fixture host** whose address maps to the **Internet** zone in the
   VM, serving a small test file. See the zone caveat below — this is the single
   most common way a fetcher test lies to you.

### Zone caveat (read this)

MOTW is applied based on the URL's security zone. A file fetched from a host the
VM classifies as **Intranet/Trusted** may arrive **unmarked even if the fetcher
would mark an Internet-zone file** — so testing against `localhost` or a LAN
address can produce a false "this fetcher is MOTW-free." Serve the fixture from
an Internet-zone address (or confirm the VM's zone mapping) before trusting any
fetcher result. The hello-world control is the backstop: if it doesn't warn, the
zone/environment is wrong and nothing else in the run counts.

## Running a battery run

Do these **in order**, on the clean VM, recording everything into one file per
`evidence/FORMAT.md`:

1. **Restore the clean snapshot.** Confirm it's pristine (no leftover test files).
2. **Sanity controls first — they gate everything.**
   - Run `controls/hello.exe`. Expect a SmartScreen "Windows protected your PC"
     prompt. **If none appears, stop** — the environment can't produce warnings,
     so every later "no warning" is a possible false pass.
   - Open a known-reputable file (e.g. a signed installer from a trusted vendor).
     Expect **no** warning.
   - Record both: `.\battery\Invoke-SanityControls.ps1 -HelloWorldWarned:<bool> -ReputableFileClean:<bool>`.
     A `FAIL` here ends the run — fix the VM and start over.
   - When invoking from a script, a remote shell, or WinRM, `-File` hands every
     argument over as a string and the `[bool]` parameters reject it. Use the
     verified form instead:
     `powershell.exe -NoProfile -Command "& '.\battery\Invoke-SanityControls.ps1' -HelloWorldWarned $true -ReputableFileClean $true"`.
3. **Fetcher MOTW measurement — run it under BOTH PowerShell versions.**
   MOTW behavior differs by host: Windows PowerShell 5.1 (`powershell.exe`) and
   PowerShell 7 (`pwsh.exe`) can mark the same URL differently, so each is a
   separate measurement row.
   - Under Windows PowerShell 5.1: `powershell.exe -File .\battery\Invoke-FetcherBattery.ps1 -SourceUrl http://<fixture-host>/probe.bin -OutFile <run>\fetchers-winps.csv`
   - Under PowerShell 7: `pwsh -File .\battery\Invoke-FetcherBattery.ps1 -SourceUrl http://<fixture-host>/probe.bin -OutFile <run>\fetchers-ps7.csv`

   The **fixture** is one small file (use the standard `probe.bin`, a few KB of
   random bytes) served from the fixture host; its content is irrelevant to MOTW,
   only its arrival path matters. Note which fetchers arrive unmarked on each host;
   those are the only candidates for the Install command on this OS.
4. **Gate observations** (human-recorded, per `evidence/FORMAT.md`):
   - **msiexec + MSI**: install a test/pinned MSI; record the exact UAC banner text
     (measure "Windows Installer", don't assume it).
   - **Explorer double-click vs terminal launch**: launch the same artifact both
     ways; record whether the gate treats them differently.
   - **Decoy HTML**: test `candidates/decoy-page.html` — open it via browser
     download (marked) and via double-click of an unmarked copy; record which gates
     fire. Use `battery\Apply-ManualMotw.ps1` to make a deterministically-marked
     copy. (`decoy-page.html` is a gate-observation fixture only; the shipping
     Decoy is generated by the Builder rather than shipped from `candidates/`.)
5. **Persona-installer candidates**: observe how Defender/SmartScreen treat
   `stub-installer.exe` and the `.hta` candidate on arrival and first run. This
   informs format direction; it does not by itself pick the shipping format.

## Recording decisions

Fill the **Decisions** section of each run's evidence file: validated MOTW-free
fetcher(s), persona-installer format direction, and whether the file-mode Decoy
promise (ADR-0002) is kept or withdrawn. Anything a single OS run can't settle is
written `deferred to #9` (the release-gate battery), never guessed. Decisions
are also posted on issue #3.

## Rebuilding the test assets

From the repo root (Linux or any host with Go), producing Windows exes:

```sh
cd harness/assets
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o ../controls/hello.exe ./hello
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o ../candidates/stub-installer.exe ./stub
```

Run the unit tests anywhere pwsh + Pester are available:

```sh
pwsh -NoProfile -Command "Invoke-Pester harness/battery"
```

That runs both `motw-lib.Tests.ps1` (pure helpers) and `evidence.Tests.ps1`
(lints every committed evidence run against `evidence/FORMAT.md`).
