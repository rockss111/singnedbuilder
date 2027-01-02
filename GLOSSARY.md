# Builder

A red-team delivery toolkit that assembles delivery Kits around a pinned ScreenConnect client MSI, designed to reach a target machine without tripping Windows' warning gates.

## Language

**Builder**:
The tool that produces the Kit for one operation under a chosen Persona.
_Avoid_: packer, crypter — the Builder pins one Payload; the only transformed copy is a JS Dropper's Encrypted copy.

**Payload**:
The ScreenConnect client MSI that gets delivered to and installed on the target machine. It ships only in pinned form: one stored copy whose bytes never change until an explicit republish.
_Avoid_: implant, wrapper (the wrapper is not the payload).

**Encrypted copy**:
A reversible encrypted copy of the pinned Payload carried inside a JS Dropper; decrypting it must yield bytes identical to the pinned Payload and match its stored hash before installation.
_Avoid_: encrypted payload, repacked Payload.

**Persona**:
The trusted-software identity — name, icon, and texts — that the Kit presents to the Target.
_Avoid_: brand, costume, disguise.

**Hard Zero**:
The non-negotiable acceptance criterion: the target's first run produces no SmartScreen warning, no browser download warning, and no Defender AV/PUA block or popup, achieved without code signing; every artifact and delivery route, including the JS Dropper's, is judged separately. Machines with Smart App Control fully On are a documented exception: Microsoft offers no per-app bypass there.
_Avoid_: "never warns" — Hard Zero is scoped to first run on a machine that has never seen the artifact.

**Decoy**:
The innocuous-looking first artifact the target engages with — an instructions page whose only job is to get the target to follow the install steps without suspicion. Carries no payload bytes of its own.
_Avoid_: bait, lure, payload (the Decoy never contains the install).

**Install command**:
The single innocuous-looking line of text the target pastes (e.g., into Win+R) to initiate the install. Because it runs in a terminal and the files it fetches carry no mark, no warning gate fires.
_Avoid_: one-liner, payload (the Install command carries no bytes).

**Persona installer**:
The persona-branded artifact the Install command runs on the target's machine: it presents the installer UI the target sees, and causes the Payload to be installed. Any Payload bytes it contains stay byte-identical.
_Avoid_: fake installer (it does real work), stage 2 (implementation shape, not domain).

**JS Dropper**:
An optional Persona-branded artifact the Target runs to install the Payload without a visible installer window or console; it carries an Encrypted copy of the pinned Payload.
_Avoid_: loader, dropper script, crypter.

**JS Dropper button**:
The webpage or email element that starts JS Dropper delivery for the Target.
_Avoid_: link, CTA.

**Lure message**:
The first message the operator sends the Target (email, chat, SMS) that gets them to engage with the Decoy — it sets the expectation that makes the paste step feel routine rather than abrupt. The story inside it is the pretext.
_Avoid_: phishing mail (too broad), payload.

**Kit**:
The complete set of artifacts the Builder produces for one operation: Decoy page, Install command, Persona installer, pinned Payload, Lure message, and — when the JS Dropper is enabled — the standalone JS Dropper, hosted Continue page, and Operator-facing route-a/route-b JS Dropper button snippets. Everything the Target ever touches comes from the Kit; the Operator hosts the server files and pastes the button snippets into the webpage or email.
_Avoid_: bundle, package, output (too generic).

**Target**:
The person — and their machine — for whom the Kit is prepared.
_Avoid_: victim, end user.
