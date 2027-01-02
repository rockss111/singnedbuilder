# Evidence runs

Schema-validated logs, one per battery VM run. Every `evidence-*.md` file here
must match [`../FORMAT.md`](../FORMAT.md); CI lints each one with
`harness/battery/evidence.Tests.ps1`. Run the same check before pushing — it
takes under a second:

```sh
Invoke-Pester harness/battery
```

Only battery runs (#3, #9) and Hard Zero route verification runs (#19 route-b,
#21 route-a, #22 Win10 Decoy/HTA click-fix regression, #23 Win11 Decoy/HTA click-fix
regression) belong here; route runs
fill the fetcher/decoy fields as deferred to #9 when that battery was not
re-run. Verification evidence for any other ticket — e.g. artifact
portability — goes on that ticket instead; a run that cannot honestly fill
FORMAT.md's fields is not a battery run.

Keep the directory; ignore nothing here yet.

Route runs that redact the fixture endpoint carry the `<fixture-host>`
placeholder in prose. `evidence.Tests.ps1` rejects any other literal
`http://`/`https://` URL in a run that opts into that placeholder; runs from
before redaction keep their recorded raw fixture URLs.
