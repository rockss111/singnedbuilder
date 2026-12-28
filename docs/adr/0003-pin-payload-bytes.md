---
status: accepted
---

# Pin the payload bytes; republish as an explicit workflow

The ScreenConnect client MSI embeds tenant configuration (server host, port, session key), so its hash is private to us and changes on every regeneration — reputation resets to zero each time, and submitting hashes to Microsoft's portal is meaningless against a churning fingerprint. We decided the Builder pins: it fetches the MSI once, stores those exact bytes, and always ships that copy under persona-named paths; when tenant configuration changes, republishing is an explicit, documented step. The pinned hash gets submitted to Microsoft's Security Intelligence portal to accelerate whitelisting.

## Considered Options

- Live-proxy the server URL on every operation: rejected — always fresh, but hash churn keeps reputation permanently zero and makes the Defender PUA half of Hard Zero unachievable.
- Transform/repack the MSI to change its fingerprint: rejected — violates the byte-identical rule and invites exactly the heuristics we're dodging (this is what $499 "crypters" in this niche do, and it shows).

## Consequences

- A manual republish step whenever tenant configuration changes; forgetting it ships a stale client (documented, not automated away — automation would recreate the churn problem).
- Runtime freshness is traded for fingerprint stability: any trust earned by the pinned hash sticks.
- Embedding the pinned MSI inside other artifacts (e.g., the persona installer) preserves byte identity and is allowed; rewriting its bytes is not.
- ADR-0007 records the deliberate exception: an Encrypted copy inside a JS Dropper decrypts back to these bytes (hash-verified), while the pinned Payload and hosted `.msi` themselves stay byte-identical.
