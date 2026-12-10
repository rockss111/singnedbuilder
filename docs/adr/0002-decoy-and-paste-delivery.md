---
status: accepted
---

# Decoy-and-paste delivery instead of a double-clickable artifact

The target is unknown and cannot be asked cold to paste a command — they must be decoyed into it, with no step raising suspicion. Meanwhile a single unsigned .exe delivered through the browser can never reach Hard Zero (it always arrives marked, and marked means checked). We decided to adopt the ClickFix shape validated by 2026 campaigns: a persona-branded Decoy page instructs the target to copy and paste one line; the pasted Install command fetches everything via PowerShell/curl (no mark written), and `msiexec` performs the install — so the UAC prompt naturally reads "Windows Installer".

## Considered Options

- Single double-clickable artifact: rejected — fails Hard Zero without a signature or borrowed reputation (renamed signed binaries get patched/burned; fragile, needs catalog upkeep).
- Borrowed-reputation LOLBin host (e.g., renamed signed MSBuild loading a proxying DLL): kept as a possible experimental mode only, harness-verified before ever being promised.

## Consequences

- The builder's output is a kit — Decoy page, Install command, persona installer, pinned Payload — not one .exe. The original "one clean file" wish survives as "one clean link".
- Hosted-page delivery is primary (no stage-1 file gate at all); a downloaded HTML decoy file is a secondary mode the harness must prove warning-free.
- The Decoy page carries no payload bytes; all deception lives in presentation, never in transformed payload bytes.
