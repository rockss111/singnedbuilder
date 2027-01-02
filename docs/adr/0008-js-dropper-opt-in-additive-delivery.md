---
status: accepted
---

# JS Dropper is an opt-in, additive Kit artifact with two delivery routes

The Builder already emits the HTA/Decoy ClickFix Kit that reaches Hard Zero,
and JS Dropper delivery must not break it. We decided JS Dropper delivery is
an opt-in, additive artifact (CLI flag `-js-dropper`, default off; GUI checkbox
**Generate JS Dropper**, unchecked by default) emitted alongside the existing
Kit artifacts, never replacing them. The persona-named standalone encrypted JS
Dropper is `site/<installer stem>.js`, or `site/<installer stem>-dropper.js` when
`installerFile` already ends in `.js` so the legacy hosted installer stays
unchanged; the Target accepts the single unavoidable Windows Installer UAC
consent prompt, then sees no installer UI or installer console.

## Delivery surfaces

The implemented Builder emits the remaining surfaces additively:

- The hosted Continue ClickFix page for route (b) and the webpage/email button
  snippets for routes (a) and (b), with default button label **Continue**
  (editable and scanned as Target-visible plaintext). Email snippets are
  inline-styled anchor buttons because email clients strip scripts.
- The GUI checkbox **Generate JS Dropper** and summary surfacing: enabled builds
  list their extra hosted upload destinations (standalone JS Dropper and
  Continue page under `site/`) and their Kit-root Operator button snippets;
  disabled builds keep the baseline upload truth and omit the snippet section.
- The standalone JS Dropper is self-contained (ADR-0007, Encrypted copy plus
  plaintext launcher); the hosted `.msi` and pinned Payload stay byte-identical.

## Considered Options

- Default-on or replacing the HTA shape: rejected — would change or endanger
  the existing click-fix and Hard Zero behavior for Operators not asking for a
  JS Dropper.
- Single JS Dropper route only: rejected — both delivery shapes are needed:
  route (a) is a button link to the hosted standalone `.js` (the Target saves
  the opened source and launches it via Win+R/WSH), and route (b) is the
  ClickFix shape (button copies the `curl … .js && wscript … .js` Install
  command for Win+R), which extends the existing Install-command pattern.
- Runtime URL fetch instead of build-time embedding: rejected per ADR-0007;
  the self-contained standalone file is accepted.

## Consequences

- Existing `index.html`, HTA, ClickFix Install command, pinned Payload, and
  hosted `.msi` stay unchanged; JS Dropper artifacts are additive, listed for
  upload only when enabled, while the four `button-*.html` snippets remain
  Kit-root Operator artifacts (not server files or `manifest.json` entries).
- Route (a) and route (b) are judged separately per clean VM OS claimed; proof
  for one route never transfers to the other. Recorded evidence covers route-b
  on clean-from-ISO Win10/Win11 (#19/#20) and route-a on Win11 (#21); no Win10
  route-a run or claim exists.
- Email clients strip scripts, so email button snippets are plain anchors
  styled as buttons; the hosted Continue page carries the copy-to-clipboard
  interaction for route (b), and the **Continue** label defaults in every
  button snippet and the hosted page but remains editable in the generated
  pieces.
