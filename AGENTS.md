## Agent skills

### Build and test

The Builder is Go (ADR-0005); `cmd/builder` is the entry point.

```sh
# Local parity with .github/workflows/build.yml; run before pushing.
test -z "$(gofmt -l .)" &&
go vet ./... &&
GOOS=windows go vet ./... &&
go test ./... &&
pwsh -NoProfile -Command "Invoke-Pester harness/battery" &&
! grep -nP '[^\x00-\x7F]' harness/battery/*.ps1   # battery scripts stay ASCII
```

Review judgement rules: `CODING_STANDARDS.md`.

No sudo needed for the toolchain: if `go` is missing, install it user-local (e.g., tarball into `~/.local`). The Windows exe cross-compiles from Linux (`GOOS=windows CGO_ENABLED=0 go build`).

Sandbox note: connections to fixed low-numbered ports can hang ~30s instead of refusing. For "connection refused" fixtures, close an ephemeral listener (`net.Listen("tcp", "127.0.0.1:0")` then `Close`) and use its address.

CI (`.github/workflows/build.yml`) runs only on pushes to `master`, PRs, and manual dispatch — a branch push shows no run. To test a branch: `gh workflow run build.yml --ref <branch>`.

### Release

The portable `builder.exe` is published by `.github/workflows/release.yml` on `v*` tags (and dry-runnable via `workflow_dispatch`). Bump the `version` constant in `cmd/builder/main.go`, then tag. See `docs/release.md`.

Windows workflow steps must invoke builder.exe via `Start-Process -Wait -PassThru`: it is a windowsgui-subsystem exe, so PowerShell launches it asynchronously — `$LASTEXITCODE` stays null and output is lost.

### Issue tracker

Issues and specs are tracked as GitHub Issues via the `gh` CLI. See `docs/agents/issue-tracker.md`.

Closing tickets: when the work is committed, CI is green, and the diff has had a two-axis code review (Standards + Spec axes; the `code-review` skill runs this where installed — skip only for docs- or comment-only diffs, noted in the close comment), resolve the issue per `docs/agents/issue-tracker.md` (comment with evidence, then close).

### Triage labels

The five canonical default label strings (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Windows guest VMs

To reproduce the guests the harness evidence was measured on (no sudo, no KVM),
follow `docs/vm-runbook.md`.

Evidence runs: author and lint them against `harness/evidence/FORMAT.md` and
`harness/evidence/runs/README.md`.

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

Persona pack schema and the asset-extraction procedure: `docs/persona-packs.md`.

Payload pinning, the republish step, and the Microsoft submission workflow:
`docs/pinning.md`.
