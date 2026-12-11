// Package persona loads Persona packs. A Persona is data, not code (spec #1):
// adding one means dropping in a pack directory, never changing Builder logic.
package persona

import (
	"embed"
	"encoding/json"
	"fmt"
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
	// ServerFiles lists the files an Operator must upload to their web host.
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
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("persona pack %q: %w", name, err)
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
	return nil
}
