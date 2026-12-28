---
status: accepted
---

# JS Dropper is an opt-in, additive Kit artifact with two delivery routes

The Builder already emits the HTA/Decoy ClickFix Kit that reaches Hard Zero,
and JS Dropper delivery must not break it. We decided JS Dropper delivery is
an opt-in, additive artifact (CLI flag `-js-dropper`, default off, implemented
by issue #16; GUI checkbox **Generate JS Dropper** planned downstream by issue
#18) emitted alongside the existing Kit artifacts, never replacing them.
Issue #16 emits the persona-named standalone encrypted JS Dropper
(`site/<installer stem>.js`, or `site/<installer stem>-dropper.js` when
`installerFile` already ends in `.js` so the legacy hosted installer stays
unchanged); the Target accepts the single unavoidable
Windows Installer UAC consent prompt, then sees no installer UI or console.

## Planned delivery (downstream issues)

The remaining pieces named below are planned, not enforced by issue #16:

- Issue #17 emits the hosted Continue ClickFix button page for route (b) and
  the webpage/email button snippets for routes (a) and (b), with default button
  label **Continue** (editable); email snippets are anchor buttons because
  email clients strip scripts.
- Issue #18 adds the GUI checkbox **Generate JS Dropper** and summary
  surfacing.

## Considered Options

- Default-on or replacing the HTA shape: rejected — would change or endanger
  the existing click-fix and Hard Zero behavior for Operators not asking for a
  JS Dropper.
- Single JS Dropper route only: rejected — both delivery shapes are needed:
  route (a) is a button link that delivers/downloads/opens the standalone `.js`
  via WSH; route (b) is the ClickFix shape (button copies the
  `curl … .js && wscript … .js` install command for Win+R), which extends the
  existing Install-command delivery pattern.
- Runtime URL fetch instead of build-time embedding: rejected per ADR-0007;
  the self-contained standalone file is accepted.

## Consequences

- Existing `index.html`, HTA, ClickFix Install command, pinned Payload, and
  hosted `.msi` stay unchanged; JS Dropper artifacts are additive and listed
  for upload only when enabled.
- Once issue #17 emits the route artifacts, route (a) and route (b) each
  require their own Hard Zero evidence on clean Windows 10 and Windows 11 VMs;
  proof for one route never transfers to the other.
- Planned with issue #17: email clients strip scripts, so email button snippets
  are links styled as buttons; the hosted Continue page carries the
  copy-to-clipboard interaction for route (b), and the button label defaults to
  **Continue** and remains editable in the generated pieces.
