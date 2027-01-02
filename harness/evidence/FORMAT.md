# Per-run evidence log format

This is the single evidence schema for harness results. Battery phase 1 (#3)
produces one such log per VM run; release-gate (#9) and the Hard Zero route runs
reuse it unchanged, so Hard Zero evidence from every run is directly comparable.
Run-specific provenance, reuse, timing, and redaction caveats live in the run
logs and their [`runs/README.md`](runs/README.md).

One run = one file, named `evidence-<OS>-<YYYYMMDD>-<n>.md` (e.g.
`evidence-win11-20260612-01.md`), committed under `harness/evidence/runs/`.
Screenshots referenced by a run live beside it in `harness/evidence/shots/`.

A run is **valid** only if its sanity controls passed (see below). An invalid
run is still recorded — a broken environment is itself evidence — but it is
marked `VALID: no` and contributes no gate decisions.

## Template

```markdown
# Harness run — <OS build, e.g. Windows 11 23H2 (22631)>

- Date (UTC): <timestamp>
- Operator: <name / handle>
- VM: <host, snapshot id/name, clean-snapshot restored? yes/no>
- Network: <reachable to fixture host; note any proxy>
- VALID: <yes|no>   # only yes if both sanity controls passed

## Sanity controls (gate the whole run)

| Control | Expected | Observed | Result |
|--------|----------|----------|--------|
| hello-world (fresh unsigned build) | SmartScreen warning appears | <what happened; screenshot> | <pass/fail> |
| reputable file (known-good) | No warning | <what happened> | <pass/fail> |

If either control fails, stop: the environment cannot be trusted. Record and
end the run.

## Fetcher MOTW measurements

Run `Invoke-FetcherBattery.ps1 -SourceUrl <url>` and paste its table. Zero MOTW
on the fixture is the requirement; any marked fetcher is disqualified for this VM.

| Fetcher | Host PowerShell | Marked? | ZoneId | Note |
|---------|-----------------|---------|--------|------|
| curl.exe | (n/a) | | | |
| bitsadmin | (n/a) | | | |
| Invoke-WebRequest | Windows PowerShell 5.1 | | | |
| .NET WebClient | Windows PowerShell 5.1 | | | |
| Invoke-WebRequest | PowerShell 7 | | | |
| .NET WebClient | PowerShell 7 | | | |

The PowerShell fetchers appear once per host: fill the 5.1 rows from the
`powershell.exe` run and the 7 rows from the `pwsh` run — MOTW behavior can
differ between them, so never merge the two into one row.

## Gate observations (human-recorded, one row per step actually tested)

| Step | Artifact + how it arrived | Warning gate fired? | What appeared | Screenshot |
|------|---------------------------|---------------------|---------------|------------|
| e.g. msiexec installs pinned MSI | fetcher X, unmarked | No (UAC only) | UAC banner: "<exact text>" | shots/.. |
| e.g. Decoy HTML opened by double-click | browser download (MOTW) | Yes — <gate> | <dialog text> | shots/.. |

## Persona-installer candidate observations

Record how Defender/SmartScreen treated each throwaway candidate on arrival and
first run (stub-installer.exe, persona-installer-hta.html). This informs the
format-direction decision, it does not decide shipping format by itself.

## Decisions this run supports

- Validated MOTW-free fetcher(s): <list, or "none on this OS">
- Persona-installer format direction: <direction + why, or "inconclusive — deferred to #9">
- File-mode Decoy promise: <kept | withdrawn | deferred>

## Notes / anomalies

<Anything that does not fit the tables above but affects interpretation.>
```

## Rules

- `Date (UTC)` carries an ISO date and a clock time (e.g.
  `YYYY-MM-DD HH:MM:SS UTC`); a date alone is not a timestamp. The clock time
  may sit in the parenthetical time range on the header line.
- Record what was **observed**, never what was expected to happen. The hello-world
  control exists precisely because "expected" and "observed" diverge on a broken VM.
- Every warning claim needs a screenshot beside it; every "no warning" is only as
  trustworthy as the passing hello-world control that precedes it.
- UAC text is quoted verbatim — the "Windows Installer" wording is measured here,
  not assumed (spec #1, UAC text).
- Anything the run cannot settle is written as `deferred to #9` (the
  release-gate battery), not guessed.
