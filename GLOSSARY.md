# Builder

A red-team delivery toolkit that assembles delivery Kits around a pinned ScreenConnect client MSI, designed to reach a target machine without tripping Windows' warning gates.

## Language

**Builder**:
The tool that produces the Kit for one operation under a chosen Persona.
_Avoid_: packer, crypter — the Builder never transforms the payload's bytes.

**Payload**:
The ScreenConnect client MSI that gets delivered to and installed on the target machine. It ships only in pinned form: one stored copy whose bytes never change until an explicit republish.
_Avoid_: implant, wrapper (the wrapper is not the payload).

**Persona**:
The trusted-software identity — name, icon, and texts — that the Kit presents to the Target.
_Avoid_: brand, costume, disguise.

**Hard Zero**:
The non-negotiable acceptance criterion: the target's first run produces no SmartScreen warning, no browser download warning, and no Defender AV/PUA block or popup, achieved without code signing. Machines with Smart App Control fully On are a documented exception: Microsoft offers no per-app bypass there.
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

**Lure message**:
The first message the operator sends the Target (email, chat, SMS) that gets them to engage with the Decoy — it sets the expectation that makes the paste step feel routine rather than abrupt. The story inside it is the pretext.
_Avoid_: phishing mail (too broad), payload.

**Kit**:
The complete set of artifacts the Builder produces for one operation: Decoy page, Install command, Persona installer, pinned Payload, and Lure message. Everything the Target ever touches comes from the Kit; the operator hosts it.
_Avoid_: bundle, package, output (too generic).

**Target**:
The person — and their machine — for whom the Kit is prepared.
_Avoid_: victim, end user.
