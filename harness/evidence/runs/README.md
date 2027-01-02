# Evidence runs

Schema-validated logs, one per battery VM run. Every `evidence-*.md` file here
must match [`../FORMAT.md`](../FORMAT.md); CI lints each one with
`harness/battery/evidence.Tests.ps1`. Run the same check before pushing — it
takes under a second:

```sh
Invoke-Pester harness/battery
```

Only battery runs (#3, #9) and Hard Zero route verification runs (#19 Win10
route-b, #20 Win11 route-b, #21 Win11 route-a, #22 Win10 Decoy/HTA click-fix
regression, #23 Win11 Decoy/HTA click-fix regression) belong here; route runs
fill the fetcher/decoy fields as deferred to #9 when that battery was not
re-run. Verification evidence for any other ticket — e.g. artifact
portability — goes on that ticket instead; a run that cannot honestly fill
FORMAT.md's fields is not a battery run. No Win10 route-a run is recorded, so
no Win10 route-a claim is made; each artifact/route/OS needs its own proof.

Route-run caveats are part of the evidence: provenance lines state
clean-from-ISO disk vs clean-snapshot restored, route-a saved JS is marked
(`ZoneId=3`) and starts a SmartScreen scanner process with no dialog, route-b
fetches JS with `curl.exe` and leaves a visible `cmd.exe` launcher console,
prior failed attempts remain listed, and guest decrypt/hash gate success is
inferred from reaching `msiexec` plus tests/Node mock (no separate hash log).
TCG-only timing spans are recorded caveats, not gate changes.

Keep the directory; ignore nothing here yet.

Route runs that redact the fixture endpoint carry the `<fixture-host>`
placeholder in prose. `evidence.Tests.ps1` rejects any other literal
`http://`/`https://` URL in a run that opts into that placeholder; runs from
before redaction keep their recorded fixture URLs. Test-only tenant secrets and
downloaded fixtures stay outside commits via `.gitignore` (`.env.test.local`,
`.test-assets/`); no tenant/secret URLs are committed.
