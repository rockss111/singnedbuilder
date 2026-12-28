---
status: accepted
---

# Allow an encrypted Payload copy inside a JS Dropper

ADR-0003 fixes the pinned Payload's bytes so its hash and reputation stay stable,
while the JS Dropper must be standalone and encrypted at rest for a silent
button-driven install. We decided to allow a reversible **Encrypted copy** of
the Payload inside the JS Dropper: the file carries a minimal plaintext launcher
plus an AES-256-CBC envelope (embedded key and IV); before any install,
decryption must reproduce bytes identical to the pinned Payload and match its
SHA-256. The pinned Payload and hosted `.msi` remain byte-identical; this is a
recorded reversible exception, not a repack or modification of the Payload.

## Considered Options

- Plain embedded pinned Payload: byte-identical and simple, but exposes all
  bytes and fails the "completely encrypted" requirement.
- Runtime fetch from the hosted `.msi`: keeps the pinned bytes byte-identical
  on the wire, but adds network and delivery gates; rejected because the JS
  Dropper is self-contained.
- Transform/repack the MSI itself: rejected by ADR-0003 and invites the
  heuristics Hard Zero exists to avoid.
- Encrypted copy inside the JS Dropper: accepted, provided decryption yields
  byte-identical bytes and the hash matches the pin.

## Consequences

- The JS Dropper is not the Payload; its **Encrypted copy** is allowed only
  inside a JS Dropper.
- A decryption or SHA-256 mismatch must abort the JS Dropper before install.
- The minimal launcher is plaintext by necessity (WSH must parse JavaScript to
  start); everything else — ciphertext, install command, and sensitive strings
  — is encrypted, with the key embedded.
- `GLOSSARY.md` carries the canonical terms **Encrypted copy** and **JS
  Dropper**; ADR-0003's byte-identity rule remains in force for the pinned
  Payload and hosted `.msi`.
