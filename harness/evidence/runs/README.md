# Evidence runs

Schema-validated logs, one per battery VM run. Every `evidence-*.md` file here
must match [`../FORMAT.md`](../FORMAT.md); CI lints each one with
`harness/battery/evidence.Tests.ps1`. Run the same check before pushing — it
takes under a second:

```sh
Invoke-Pester harness/battery
```

Only battery runs (#3, #9) belong here. Verification evidence for any other
ticket — e.g. artifact portability — goes on that ticket instead; a run that
cannot honestly fill FORMAT.md's fields is not a battery run.

Keep the directory; ignore nothing here yet.
