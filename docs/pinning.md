# Payload pinning, republish, and Microsoft submission

Implements issue #6 per ADR-0003 (`docs/adr/0003-pin-payload-bytes.md`). The
Builder never repacks or mutates the Payload's bytes; it pins one exact copy and
ships that copy forever, so the fingerprint stays stable and any reputation
earned sticks. A JS Dropper's Encrypted copy is the recorded reversible exception
(ADR-0007): the standalone JS Dropper carries AES-256-CBC ciphertext of the
pinned Payload plus embedded key/IV and expected byte count/SHA-256; the
launcher must decrypt and require that byte count and SHA-256 before writing the
temporary MSI or starting installation, aborting on any mismatch, while the
pinned Payload and hosted `.msi` remain byte-identical.

Enabling the opt-in `-js-dropper` flag (or GUI checkbox **Generate JS Dropper**)
is additive: it embeds the same resolved Payload bytes as the **Encrypted
copy** in the standalone `site/<installer stem>.js` without repacking, refetching
a URL pin, or fetching the Payload at runtime. Baseline ClickFix artifacts and
the hosted `.msi` stay unchanged (ADR-0008). The two ciphertext tokens (Payload
copy and install helper) are opaque and exempt from the forbidden-string scan;
the minimal plaintext launcher, envelope metadata, hosted Continue page, and
editable **Continue** button label remain scanned.

## Pinning from a URL

```sh
builder build -payload-url https://your-server/client.msi -store ~/.config/builder-payload-store \
  -persona adobe -server-url https://updates.example-host.net -out kit/
```

- The first build fetches the URL **once**, validates it is MSI-shaped, and
  stores the bytes byte-exact in `-store` (`payload.msi` plus a `pin.json`
  record: SHA-256, size, pin time, source URL).
- Every later build with the same `-store` **reuses the pinned bytes without
  refetching**, and verifies the stored file's SHA-256 against the pin before
  shipping. Drift (corruption, manual edit) fails the build with a clear
  message instead of shipping silently broken bytes.
- The hash and pin date are surfaced at build time (stdout and
  `manifest.json`), so you can see exactly which Payload identity a Kit ships.

Local-file input (`-payload <file>`) still works and bypasses the store; use
it when there is no network path to your server. With JS Dropper enabled, a
local build hashes those local bytes for the manifest/envelope and embeds them
as the Encrypted copy; no persistent pin is created. URL builds reuse the
verified pinned bytes. Route-b evidence leaves the fetched standalone JS in
`%TEMP%`, route-a leaves saved JS on disk, and only temporary MSI cleanup is
claimed; see `README.md` for evidence limits (guest hash gate inferred from
reaching `msiexec` plus tests/Node mock).

## Republish: an explicit operator step

The ScreenConnect client MSI embeds tenant configuration (server host, port,
session key). When you change tenant configuration, regenerate the client on
your server — the new MSI has a **new hash**. The Builder deliberately does
not follow the change automatically: automation would recreate the churn
problem ADR-0003 exists to kill.

Republishing is one deliberate command:

```sh
builder build -payload-url https://your-server/client.msi -store ~/.config/builder-payload-store \
  -persona adobe -server-url ... -out kit/ -republish
```

`-republish` re-fetches the URL, replaces the store's pinned bytes and record,
and reports the new hash. Forgetting to republish ships the **old** client —
that is the documented trade: a stale client beats a churning fingerprint.
Until you republish and redeploy, targets keep installing the previous tenant
configuration.

Enabled JS Dropper builds reuse the same pin; `-js-dropper` is orthogonal to
`-republish` and never triggers a refetch by itself.

## Microsoft Security Intelligence submission

Because the pinned hash is stable across operations, submitting it to
Microsoft's Security Intelligence portal is meaningful (a churning hash would
make the submission meaningless). Each Kit embeds the workflow with the exact
pinned hash in `microsoft-submission.txt`:

1. Open https://www.microsoft.com/wdsi/filesubmission and sign in.
2. Choose the submission type for reviewing legitimate software flagged as a
   false positive / potentially unwanted app.
3. Upload the pinned payload file from the Kit's `site/` directory (or give
   the SHA-256 printed in that file) and describe it as legitimate
   remote-administration software distributed by your organization.
4. Wait for the review outcome; do not assume approval.

Submit **once per pin**. After a `-republish`, repeat the steps for the new
hash — never submit a hash from an older pin.

## Test seam

URL input is exercised in tests against a local fixture server
(`net/http/httptest`); the automated suite never touches the real network.
Tests observe only what lands on disk and in CLI output, at the same seam as
the rest of the Builder (spec #1).
