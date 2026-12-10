---
status: accepted
---

# Builder ships as a portable Windows GUI app

The operator wants to run the Builder on any Windows PC by double-clicking — no install, no dev environment. We decided the Builder is a GUI application distributed as a single unsigned .exe for Windows 10/11. Accepted trade-off: an unsigned GUI exe has a worse first-run reputation profile than a CLI script — the tool about avoiding SmartScreen warnings will itself trigger one on the operator's first run on a fresh machine. That is resolved by operator tolerance ("Run anyway", once per machine), with a later option to self-deliver the Builder via its own decoy-and-paste mechanism (dogfooding the product to solve the bootstrap warning).

## Considered Options

- CLI script: rejected — operator explicitly wants a GUI and any-PC portability.
- Installed application (MSI/setup): rejected — "any PC" implies no installation step.
- Web-hosted builder UI (open in a browser from any device, build server-side or client-side): not rejected on merit — deferred; revisit if exe distribution friction materializes, since it would eliminate the unsigned-builder paradox entirely.

## Consequences

- Language/framework choice is deferred to the implementation plan; requirements are: Windows 10/11, no runtime prerequisites, single-file distribution, works offline.
- The Builder's own output quality bar (Hard Zero) does not apply to the Builder's own distribution — Hard Zero is scoped to what the Target sees.
