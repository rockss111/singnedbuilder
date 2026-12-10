# Builder

A red-team delivery toolkit that turns a ScreenConnect client MSI into a disguised delivery artifact, designed to reach a target machine without tripping Windows' warning gates.

## Language

**Builder**:
The tool that converts a payload into a delivery artifact presented under a chosen persona.
_Avoid_: packer, crypter — the Builder never transforms the payload's bytes.

**Payload**:
The ScreenConnect client MSI that gets delivered to and installed on the target machine.
_Avoid_: implant, wrapper (the wrapper is not the payload).

**Persona**:
The trusted-software identity — a name, and later icon and text — under which the delivery artifact is presented to the target.
_Avoid_: brand, costume, disguise.

**Hard Zero**:
The non-negotiable acceptance criterion: the target's first run produces no SmartScreen warning, no browser download warning, and no Defender AV/PUA block or popup, achieved without code signing. Machines with Smart App Control switched fully On are a documented exception: Microsoft offers no per-app bypass there, and clean installs ship in Evaluation mode, which blocks nothing.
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
The person, and the machine they run, for whom the delivery artifact is prepared.
_Avoid_: victim, end user.
