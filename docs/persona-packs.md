# Persona packs

A **Persona** is data, not code (spec #1): adding or overriding one means
dropping in a pack directory, never changing Builder logic. This document is
the pack schema's contract — the Builder validates every pack at the Kit
assembly boundary and rejects malformed ones with clear errors.

## Pack directory layout

```
<pack-dir>/
  pack.json          # the schema below (required)
  icon.ico / icon.png  # the pack's icon asset (required; named to match
                       # iconFile's extension; served under iconFile's name)
```

Built-in packs live in `internal/persona/packs/<name>/` and ship inside the
Builder binary. The four built-ins are **adobe**, **zoom**, **onedrive**, and
**o365**.

## pack.json schema

| Field | Type | Required | Meaning |
|---|---|---|---|
| `name` | string | yes | Pack identifier (the value Operators pass as `--persona`; for built-ins it is the directory name). |
| `displayName` | string | yes | What the Target sees (e.g., "Adobe Acrobat Updater"). |
| `payloadFile` | string | yes | Persona-named server path of the pinned Payload MSI (ADR-0003). |
| `installerFile` | string | yes | Persona-named server path of the Persona installer (HTA). |
| `iconFile` | string | yes | Persona-named server path of the icon; must end in `.ico` or `.png`, and must be listed in `serverFiles`. |
| `serverFiles` | string[] | yes | Baseline hosted files this pack defines. Must list `index.html`, `payloadFile`, `installerFile`, and `iconFile` — a missing entry fails validation rather than 404ing at run time. When JS Dropper is enabled, the Builder appends the derived hosted JS Dropper and Continue page to this baseline list for upload/manifest. |
| `decoyText.title` | string | yes | `<title>` of the Decoy page. |
| `decoyText.heading` | string | yes | Main heading of the Decoy page. |
| `decoyText.description` | string | no | Supporting copy on the Decoy page. |
| `installerText.windowTitle` | string | no | Persona installer window title. |
| `installerText.progress` | string | no | Installer UI text while the Payload downloads. |
| `installerText.complete` | string | no | Installer UI text after success. |
| `installerText.failure` | string | yes | Plausible generic failure state shown when the download fails (user story 23). Must not be a dead window. |
| `lures.setup-completion` | string | yes | Lure message template, pretext style 1: the setup already happened; one pending step remains. |
| `lures.verify-to-continue` | string | yes | Lure message template, pretext style 2: IT requires verification before work continues. |

Rules the Builder enforces at the boundary (each violation is a clear
rejection message, never a silently broken Kit):

- All fields marked *required* must be non-empty.
- Both lure pretext styles must be present per pack.
- **Both lure templates must include the credential-prompt preparation line**
  (user story 15): each template must mention the prompt (contains "password",
  "permission", or "administrator", case-insensitive) so a standard-user Target
  is not surprised mid-install.
- The pack directory must contain the icon asset (`icon.ico`, or `icon.png` if
  `iconFile` ends in `.png`) whose bytes are shaped like that file type.
- `serverFiles` must list every baseline hosted file: `index.html`, `payloadFile`,
  `installerFile`, and `iconFile`. Opt-in JS Dropper hosted files are derived
  from `installerFile` and appended by the Builder, so packs need no new field
  and need not pre-list the two conditional additions.
- No Target-visible text may contain `ScreenConnect` or any Operator-declared
  tenant string (`-tenant`); the boundary rejects leaks found while scanning
  staged artifact text before `manifest.json` is written, including pack-supplied
  text, the generated hosted Continue page, the editable **Continue** button
  label, and JS Dropper launcher/envelope metadata. Baseline hosted file names
  also appear in URLs, so avoid forbidden strings in them. Scanner binary
  exemptions are suffix-based (`.msi`, `.ico`, `.png`): a `payloadFile` not
  ending `.msi` is scanned as text. The two opaque AES ciphertext tokens are
  exempt per ADR-0007. See [README.md](../README.md) for atomic rejection
  behavior.

Template placeholder: lure templates may contain `{target}`, which the
Operator replaces (or the whole message is freely rewritten — user story 14)
before sending.

## Using a built-in

```sh
builder build -payload client.msi -persona zoom -server-url https://host.example -out kit/
```

## Operator override: supplying your own pack

Any valid pack directory can replace a built-in or add a new Persona — this is
the supported override path (issue #5):

```sh
cp -r internal/persona/packs/adobe my-pack/   # or start from scratch
# edit my-pack/pack.json, replace my-pack/icon.ico
builder build -payload client.msi -pack-dir my-pack -server-url https://host.example -out kit/
```

`-pack-dir` and `-persona` are mutually exclusive. Operator-supplied packs are
validated at the same boundary as built-ins; malformed ones are rejected with
messages naming the problem (missing fields, missing icon, absent lure style).

## Extracting assets from genuine installers

The shipped built-in icons are hand-generated placeholders, not extracted
assets. For a more authentic look, extract the real assets from the vendor's
own installer — this is the procedure Operator overrides exist to supplement:

1. Download the genuine installer from the vendor's official site (Adobe
   Acrobat, Zoom, OneDrive, Microsoft 365 — each publishes a direct download).
2. Extract its icon:
   - **Windows**: right-click the downloaded `.exe` → Properties can't expose
     it directly; instead open it with 7-Zip (`7z x installer.exe`) or
     [lessmsi](https://github.com/adoxa/lessmsi) for MSI-based installers and
     look for embedded `.ico` resources; alternatively use Resource Hacker to
     copy the icon out of the binary.
   - **Any platform**: `7z x installer.exe` or `7z l installer.exe | grep -i ico`
     usually surfaces `.ico`/`.dll` resources without installing anything.
3. Convert to `.ico` if needed (multi-size 16–256 px preferred; Windows
   renders smaller sizes in dialogs and the taskbar).
4. Replace the pack's icon asset (and adjust texts to match what you observed in
   the genuine UI: window titles, progress/failure wording).
5. Rebuild — validation checks the icon's shape at the boundary, so a wrong
   format is rejected with a clear error rather than shipping broken.

Texts should mirror the genuine software's wording where you can observe it
(update notices, download-progress phrasing, error messages); authenticity in
the small strings is what sells the Decoy and installer UI.

## Adding a Persona without Builder changes

1. Create a directory with a valid `pack.json` and icon asset.
2. Validate by building: `builder build ... -pack-dir <dir>` — any schema or
   masquerade violation fails loudly here.
3. To make it built-in, drop the directory into `internal/persona/packs/`:
   the CLI's built-in list is derived from what ships there, so no code
   change is needed.
