# Windows guest runbook (harness evidence VMs)

How to reproduce a clean Windows guest for the battery, on a Linux host with no
sudo and no KVM. Everything here was established empirically during the #3
evidence run; each recipe names the channel that proved it. Use this instead of
rediscovering the dead ends at the bottom.

Provenance rule: install from official Microsoft ISOs only. Prebuilt community
images are a dead end on this host (the old modern.ie CDN is gone; archive.org
copies crawl at ~300 KB/s).

## Host prerequisites (user-local, no sudo)

- QEMU with VNC and PNG screendump support. Debian's package may lack VNC in a
  usable build; a user-local source build (`--enable-vnc --enable-png`, deps
  extracted from debs into a prefix tree) works. Set `PATH`/`LD_LIBRARY_PATH`
  to the build and its prefix on every invocation.
- `genisoimage` (for the answer-file ISO), `vncdotool` and `pywinrm` via
  `pip install --user --break-system-packages`, Python for HMP/QMP sockets.
- Run `vmctl preflight` before starting a guest (or `vmctl preflight <vm>` for
  one); it checks the safe CPU default, helper permissions, live PID/VNC/WinRM
  ports, and flags stale pidfiles.
- No KVM group membership and no passwordless sudo: software emulation (TCG)
  only, roughly 10-20x slower than hardware virtualization. Budget hours, not
  minutes, and use multiple vCPUs once an install has completed.

## Unattended install recipe

1. Answer file essentials (`autounattend.xml`):
   - `windowsPE`: locale block; `Microsoft-Windows-Setup` with a `UserData`
     ProductKey (Win10 Pro KMS client key
     `W269N-WFGWX-YVC9B-4J6C9-T83GX`) and `WillShowUI=Never`, edition
     `Windows 10 Pro`, plus `AcceptEula`.
   - **No `DiskConfiguration` and no `InstallTo`.** Setup's own partitioning of
     a blank disk succeeds; hand-rolled layouts fail with `0x80042565` /
     "could not prepare the partition". This was THE fix that started installs.
   - `specialize`: BypassTPM/SecureBoot/RAM checks.
   - **Windows 11 only — the hardware-gate bypass must run in `windowsPE`:**
     Win11 media (verified on 24H2-era and 25H2 ISOs) refuses to continue at
     "This PC doesn't currently meet Windows 11 system requirements" before the
     unattend's other passes apply, and LabConfig keys written into the running
     WinPE registry afterwards are ignored (measured: fresh `setup.exe` re-runs
     still gate; a second instance only hands off to the first). The recipe that
     works is a `<RunSynchronous>` block on the `Microsoft-Windows-Setup`
     component **inside the `windowsPE` pass** writing, before evaluation:
     `LabConfig\BypassTPMCheck`, `BypassSecureBootCheck`, `BypassRAMCheck`,
     `BypassCPUCheck`, `BypassStorageCheck`, and
     `Setup\MoSetup\AllowUpgradesWithUnsupportedTPMOrCPU` (all REG_DWORD 1).
     With that block the wall disappears and setup proceeds to disk selection;
     omit `<ImageInstall>` and let the product key select the edition.
   - `oobeSystem`: create the operator account; FirstLogonCommands enable WinRM.
2. Deliver the answer file as a **second CD-ROM** (`genisoimage -J`). Setup
   scans it as removable media at boot. A FAT floppy image is NOT reliable:
   hand-made FAT12 reads as "unrecognized file system" in WinPE, and WinPE here
   has no IP stack, so network delivery into the PE phase is impossible too.
3. Boot with legacy BIOS (`-bios /usr/share/seabios/bios.bin -boot order=cd`).
   The UEFI path on this host is a dead end (see below).
4. Expect no language dialog and an install-page with Unallocated Space; the
   verified Next target is framebuffer `(768,620)` on the 1024x768 console.
   Under TCG with 1 vCPU the copy phase takes hours; after the first reboot,
   restart the guest with more vCPUs (e.g. 4) or the post-install phase stalls
   at a saturation plateau (guest pinned at ~110% of one core).

   `run-vm.sh` launches with `Skylake-Client,+smep,+smap,-avx,-avx2` by default:
   QEMU 11.0.5 TCG can abort in `gen_pinsr` when AVX/AVX2 is enabled. Explicit
   AVX experiments must opt in with `QEMU_ALLOW_AVX=1`. After the first clean
   boot, stop the guest and record a named snapshot
   (`vmctl snapshot create <vm> clean`); `vmctl reset <vm> clean` restores it
   and restarts the saved launch command for a pristine baseline.
5. Escape OOBE structurally with **Audit Mode** (`Ctrl+Shift+F3` at the first
   setup screen): you land on the desktop with the built-in Administrator, no
   OOBE UI to fight. Mouse clicks are unreliable during OOBE; keyboard focus-ring
   navigation is the reliable input there, and plain mouse works everywhere else.
   (If a run needs the normal OOBE path instead — e.g. #9's clean-VM gate runs —
   vncdotool clicks do work in OOBE: see the coordinate note under
   "vncdotool input quirks" below.)

## Guest-side automation setup

- Enable + password the built-in Administrator for WinRM automation, and keep a
  separate non-built-in operator account (`harness`) for console observation
  (the harness model is "operator observes on the console"). On this host,
  account bootstrap lives in `/home/rocks/vms/serve/setup-guest*.ps1`;
  `/home/rocks/vms/VM-INVENTORY.md` lists current VMs, credentials, ports,
  snapshots, and the host helper index (including `vmctl`), while historical
  findings remain in `/home/rocks/vms/NOTES.md`.
- WinRM over HTTP: `winrm quickconfig -q`, then allow Basic auth and
  unencrypted traffic on the listener, restart WinRM. Forward the guest's 5985
  to a host port; drive it from the host with `pywinrm`
  (`transport='basic'`). A bare TCP connect to SLIRP's forward succeeds long
  before WinRM is ready — confirm with an HTTP request, not `/dev/tcp`.
- Measured token asymmetry: WinRM sessions run at **High** Mandatory Level; the
  interactive console runs at **Medium** for the non-built-in operator account
  (`harness`) only. The built-in Administrator console measured **High** on an
  audit-mode install. Log off the Administrator session and log on as `harness`
  to get Medium; verify with Win+R
  `cmd.exe /c whoami /groups > C:\Users\Public\whoami.txt` (absolute path;
  `%TEMP%` follows the account) and read it via WinRM. Never assume one channel's
  elevation behavior for the other.
- For file transfer into the guest, serve the repo from the host over HTTP
  (SLIRP gateway = `10.0.2.2`) and pull with `Invoke-WebRequest` inside WinRM
  sessions; verify sizes against the host afterwards.

## Observation protocol (keeps vision reads cheap and honest)

- **Look before declaring a hang.** A black screen plus static blockstats is not
  necessarily a livelock: Setup sits at interactive dialogs under TCG. Screenshot
  first; this misdiagnosis cost hours.
- Capture screenshots via the monitor socket (`python3 /home/rocks/vms/shot.py
  <vm> <out.png>` or `vmctl shot`); no VNC client is needed for observation.
- Frame-diff first: hash two consecutive captures; read frames with vision only
  when something changed or a gate is expected.
- Zoom into dialog text regions before reading them: verbatim gate wording
  (SmartScreen body, UAC banner) needs the crop to be legible and quotable.
- Progress without vision: QMP `query-blockstats` deltas prove real work even
  when the screen is dark.

## Dead ends (do not repeat)

- EDK II / OVMF shell volume access: every FS0:/FS1: and raw device path syntax
  fails to open a volume under TCG here; `bcfg boot dump` works, so NVRAM is
  fine and the problem is volume access. Do not retry UEFI-shell tricks.
- Hand-made FAT12 floppy for autounattend (WinPE misreads it).
- Network delivery into WinPE (no IP stack, no certutil/powershell on PATH).
- `DiskConfiguration`/`InstallTo` in the answer file for BIOS installs.
- Prebuilt VM images from dead CDNs or slow archive.org mirrors.

## vncdotool input quirks (US layout)

- No `mouseRelease`; use `mouseDown`/`mouseUp`. No `typeString`.
- `keyPress` takes one character: multi-char strings raise `TypeError`. Press
  shift explicitly (`keyDown('shift')` + `keyPress(ch)` + `keyUp('shift')`) only
  for characters that truly need it; `.`, `/`, `\` do not. Keep >=100 ms sleeps
  between keys under TCG.
- **Click coordinates are framebuffer pixels (1024x768 at default geometry).**
  Screenshots handed to vision are downscaled (720x540): multiply preview
  coordinates by ~1.42 before clicking, or clicks land just off the target.
  The mouse cursor is rendered in screendumps — use it to confirm aim before
  pressing. "Clicks don't work in OOBE" was a coordinate-math bug, not an input
  limitation (#9, measured).
