---
status: accepted
---

# Hard Zero without code signing: MOTW-less delivery

Code signing is off the table as a hard requirement — no certificates, ever. Since the 2024 policy change, even EV certificates no longer buy instant SmartScreen trust, and reputation only accrues per-file-hash over weeks of clean installs. We decided to achieve Hard Zero structurally instead: files fetched by PowerShell/curl carry no Mark-of-the-Web, and Windows only runs its warning gates on marked files launched through the shell — so the payload simply never crosses a gate that checks it.

## Considered Options

- OV/EV certificate (~$200–700/yr): rejected — cost, plus no instant SmartScreen trust since 2024; certs cap at ~460 days and need upkeep.
- Microsoft Store / MSIX distribution: rejected — Microsoft re-signs and warnings are guaranteed-free, but it changes the distribution shape entirely (Store app, not a link).
- Enterprise-managed targets only: rejected — narrows targets to domain-joined machines; ours are arbitrary consumer and managed Windows 10/11.
- Redefine Hard Zero as "minimize warnings": rejected by the operator — zero is literal or it is nothing.

## Consequences

- The "browser-downloaded .exe" shape is dead: any file that arrives through a browser gets marked, and every marked unseen file is checked.
- Machines with Smart App Control fully On are a documented exception (Microsoft offers no per-app bypass); clean installs ship in Evaluation mode, which blocks nothing.
- Every gate claim must be empirically verified by the VM test harness, never assumed; Hard Zero is judged per artifact and delivery route, so JS Dropper routes each need separate evidence (ADR-0008).
