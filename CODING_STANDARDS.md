# Coding standards

Judgement rules for review — things no linter or test can substitute for.
A rule earns its place here only after a review caught the mistake it
prevents; mechanical patterns belong in CI (`.github/workflows/build.yml`),
not this file.

## Docs describe what the code enforces

When a doc lists rules under "enforced", "validated", or "required", the
code at that boundary implements them. Behaviour that is only intended goes
under a clearly-marked planned heading, never among enforced rules.

_Observer: review of issue #5 — the pack schema doc listed the credential-prompt
preparation line as boundary-enforced while `Validate()` only checked lures were
non-empty._