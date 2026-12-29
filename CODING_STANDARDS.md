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

## Filesystem commits preserve the prior boundary contract

When introducing or changing a staged filesystem commit, preserve every prior
input shape and entry type at that boundary: normalize documented path forms
before deriving parents, validate required inputs before staging, reject
non-directory entries without replacing them, and preserve pre-existing output
content unless the API or ticket explicitly declares replacement. An atomic
swap replaces only what the prior write path could overwrite.

_Observer: review of issue #14 — staged `OutDir` broke documented `-out kit/`,
left parent residue on failed nested builds, replaced a regular file, and failed
late on empty `OutDir`; the first review pass caught the path form but missed
the file/empty inputs._

## Evidence claims name their source: observed or inferred

An evidence log reports guest-observed outcomes. A runtime gate that left no
guest log is reported as inferred from code or tests alongside that outcome;
only a guest-emitted log justifies saying the guest verified the gate.

_Observer: review of issue #19 — evidence stated the JS runtime decrypt/hash-
verified against the pinned Payload, but the guest emitted no hash log; only
code, unit tests, and a Node mock established the gate._