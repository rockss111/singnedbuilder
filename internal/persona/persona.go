// Package persona loads Persona packs. A Persona is data, not code (spec #1):
// adding one means dropping in a pack directory, never changing Builder logic.
package persona

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed packs/*
var packs embed.FS

// Pack is the data contract of a Persona: everything the Kit needs to wear
// this identity. Names and file names inside are Target-visible, so they must
// never reference the payload's real brand or the Operator's tenant.
type Pack struct {
	// Name is the pack directory name (the value Operators pass as --persona).
	Name string `json:"name"`
	// DisplayName is what the Target sees ("Adobe Acrobat Updater").
	DisplayName string `json:"displayName"`
	// InstallerFile / PayloadFile are persona-named server paths (ADR-0003).
	PayloadFile   string `json:"payloadFile"`
	InstallerFile string `json:"installerFile"`
	// IconFile is the persona-named server path of the pack's icon asset;
	// it must appear in ServerFiles so the baseline upload list stays complete.
	IconFile string `json:"iconFile"`
	// IconData is the raw icon asset, loaded from the pack directory's
	// icon.ico — never stored in pack.json. Validation rejects packs
	// without it, so every Pack that leaves a Load is dressable end to end.
	IconData []byte `json:"-"`
	// ServerFiles lists the pack's baseline hosted files. When the Builder's
	// opt-in JS Dropper option is enabled, it appends the derived hosted JS
	// Dropper and Continue page to the build Result's ServerFiles slice
	// (ADR-0008), leaving this slice unchanged.
	ServerFiles []string `json:"serverFiles"`
	// DecoyText supplies the Decoy page's visible copy.
	DecoyText DecoyText `json:"decoyText"`
	// InstallerText supplies the Persona installer UI strings, including the
	// plausible generic failure state shown when the download fails.
	InstallerText InstallerText `json:"installerText"`
	// Lures holds one template per pretext style (spec: setup-completion and
	// verify-to-continue). Templates include the credential-prompt prep line.
	Lures map[string]string `json:"lures"`
}

type DecoyText struct {
	Title       string `json:"title"`
	Heading     string `json:"heading"`
	Description string `json:"description"`
}

type InstallerText struct {
	WindowTitle string `json:"windowTitle"`
	Progress    string `json:"progress"`
	Complete    string `json:"complete"`
	Failure     string `json:"failure"`
}

// BuiltIns lists the built-in pack names, sorted, derived from the embedded
// packs directory so help text can never drift from what actually ships.
func BuiltIns() []string {
	entries, err := packs.ReadDir("packs")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

// Load returns the named built-in Persona pack. Unknown names are errors that
// name the available packs, so a typo never silently produces a bare Kit.
func Load(name string) (*Pack, error) {
	raw, err := packs.ReadFile("packs/" + name + "/pack.json")
	if err != nil {
		return nil, fmt.Errorf("persona %q not found", name)
	}
	var p Pack
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("persona pack %q is malformed: %w", name, err)
	}
	icon, err := packs.ReadFile("packs/" + name + "/" + iconName(&p))
	if err != nil {
		return nil, fmt.Errorf("persona pack %q is missing its icon asset (%s)", name, iconName(&p))
	}
	p.IconData = icon
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("persona pack %q: %w", name, err)
	}
	return &p, nil
}

// LoadDir loads an Operator-supplied pack directory — the override path for
// assets (issue #5): copy a built-in pack, adjust its texts or icon.ico, and
// point the Builder at the directory. It is validated exactly like a
// built-in pack; malformed directories are rejected with clear errors.
func LoadDir(dir string) (*Pack, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "pack.json"))
	if err != nil {
		return nil, fmt.Errorf("operator pack %s: no readable pack.json: %w", dir, err)
	}
	var p Pack
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("operator pack %s is malformed: %w", dir, err)
	}
	icon, err := os.ReadFile(filepath.Join(dir, iconName(&p)))
	if err != nil {
		return nil, fmt.Errorf("operator pack %s is missing its icon asset (%s in the pack directory)", dir, iconName(&p))
	}
	p.IconData = icon
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("operator pack %s: %w", dir, err)
	}
	return &p, nil
}

// Validate reports whether a pack is complete enough to dress a Kit; callers
// that construct packs from untrusted data can check them at the boundary.
func (p *Pack) Validate() error {
	required := map[string]string{
		"name":                  p.Name,
		"displayName":           p.DisplayName,
		"payloadFile":           p.PayloadFile,
		"installerFile":         p.InstallerFile,
		"decoyText.title":       p.DecoyText.Title,
		"decoyText.heading":     p.DecoyText.Heading,
		"installerText.failure": p.InstallerText.Failure,
		"iconFile":              p.IconFile,
	}
	for field, value := range required {
		if value == "" {
			return fmt.Errorf("missing required field %q", field)
		}
	}
	for _, style := range []string{"setup-completion", "verify-to-continue"} {
		if p.Lures[style] == "" {
			return fmt.Errorf("missing lure template for pretext style %q", style)
		}
	}
	// Baseline upload-list completeness: the pack must list its four hosted
	// files; enabled JS Dropper hosted additions are derived from InstallerFile
	// by the Builder, so packs need not list or control those two.
	listed := make(map[string]bool, len(p.ServerFiles))
	for _, name := range p.ServerFiles {
		listed[name] = true
	}
	for _, hosted := range []string{"index.html", p.PayloadFile, p.InstallerFile, p.IconFile} {
		if !listed[hosted] {
			return fmt.Errorf("serverFiles must list every baseline hosted file; %q is missing", hosted)
		}
	}
	if err := p.validateIcon(); err != nil {
		return err
	}
	// The credential-prompt preparation line (user story 15) is part of the
	// pack contract, so it is enforced here for every pack, built-in or not.
	for _, style := range []string{"setup-completion", "verify-to-continue"} {
		lower := strings.ToLower(p.Lures[style])
		if !strings.Contains(lower, "password") && !strings.Contains(lower, "permission") && !strings.Contains(lower, "administrator") {
			return fmt.Errorf("lure template for pretext style %q lacks the credential-prompt preparation line (mention the password or permission prompt)", style)
		}
	}
	return nil
}

// iconName is the file a pack directory must carry its icon asset under:
// it follows the extension the pack will serve the icon as.
func iconName(p *Pack) string {
	if strings.HasSuffix(p.IconFile, ".png") {
		return "icon.png"
	}
	return "icon.ico"
}

// validateIcon checks that the pack actually carries an icon asset and that
// its bytes match the file type it will be served as.
func (p *Pack) validateIcon() error {
	if len(p.IconData) == 0 {
		return errors.New("missing icon asset: the pack directory must contain icon.ico")
	}
	switch {
	case strings.HasSuffix(p.IconFile, ".ico"):
		icoMagic := []byte{0x00, 0x00, 0x01, 0x00}
		if len(p.IconData) < len(icoMagic) || string(p.IconData[:len(icoMagic)]) != string(icoMagic) {
			return fmt.Errorf("icon asset is not an .ico file (iconFile %q)", p.IconFile)
		}
	case strings.HasSuffix(p.IconFile, ".png"):
		pngMagic := []byte{0x89, 'P', 'N', 'G'}
		if len(p.IconData) < len(pngMagic) || string(p.IconData[:len(pngMagic)]) != string(pngMagic) {
			return fmt.Errorf("icon asset is not a .png file (iconFile %q)", p.IconFile)
		}
	default:
		return fmt.Errorf("iconFile %q must end in .ico or .png", p.IconFile)
	}
	return nil
}
