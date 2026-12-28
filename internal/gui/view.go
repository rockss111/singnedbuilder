package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rockss111/singnedbuilder/internal/kit"
)

// formData is the raw state of the GUI's input controls, as read from the
// window. It is deliberately a dumb record: every field maps to exactly one
// control, and all interpretation happens at the Kit assembly boundary.
type formData struct {
	// PersonaName selects a built-in Persona pack; empty when UseCustomPack.
	PersonaName string
	// UseCustomPack routes the build through PackDir instead (issue #5).
	UseCustomPack bool
	// PackDir is the Operator-supplied pack directory.
	PackDir string
	// PayloadFromURL chooses URL input (pinned into StoreDir) over a local
	// file (issue #6).
	PayloadFromURL bool
	// PayloadPath is the local MSI; PayloadURL the fetch source. Exactly one
	// is meaningful, decided by PayloadFromURL.
	PayloadPath string
	PayloadURL  string
	// StoreDir is the persistent payload store for URL builds.
	StoreDir string
	// Republish is the explicit re-pin step (issue #6); only meaningful for
	// URL builds.
	Republish bool
	// JSDropper is the Generate JS Dropper checkbox (issue #18): false when
	// unchecked, true maps the opt-in option into the boundary request.
	JSDropper bool
	// ServerBaseURL is where the Operator will host site/.
	ServerBaseURL string
	// OutDir is the Kit directory to create.
	OutDir string
	// TenantStringsRaw is the tenant-hide list as typed: one line, separated
	// by commas or semicolons. The CLI expresses the same input as a repeated
	// flag; splitting here is control plumbing, not build logic.
	TenantStringsRaw string
}

// toRequest maps the control state onto the Kit assembly boundary's single
// input type. This mapping is the GUI's entire relationship with build
// behavior: no validation, no defaults beyond what a control displayed —
// kit.Build rejects bad inputs with the clear messages the GUI shows.
func (f formData) toRequest() kit.Request {
	req := kit.Request{
		PayloadPath:   f.PayloadPath,
		PayloadURL:    f.PayloadURL,
		StoreDir:      f.StoreDir,
		Republish:     f.Republish,
		ServerBaseURL: f.ServerBaseURL,
		OutDir:        f.OutDir,
		JSDropper:     f.JSDropper,
	}
	if f.UseCustomPack {
		req.PackDir = f.PackDir
	} else {
		req.Persona = f.PersonaName
	}
	if f.PayloadFromURL {
		// URL mode carries no local path: send only what the boundary defines
		// for it, so a stale control value cannot make the boundary reject an
		// otherwise valid build (it requires exactly one payload source).
		req.PayloadPath = ""
	} else {
		// Local-file mode carries no store or re-pin intent; same reasoning.
		req.PayloadURL = ""
		req.StoreDir = ""
		req.Republish = false
	}
	req.TenantStrings = splitTenantStrings(f.TenantStringsRaw)
	return req
}

// splitTenantStrings parses the tenant-hide list into the boundary's string
// slice: separators are commas and semicolons, whitespace around entries is
// insignificant, empty entries drop out.
func splitTenantStrings(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if t := strings.TrimSpace(f); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// kitSummary renders the results panel: where the Kit landed, the Payload's
// hash identity as reported by the boundary, upload guidance naming every
// hosted file and its destination, and the hash-submission prompt. Pure
// presentation of kit.Build's Result — no build behavior lives here.
func kitSummary(res *kit.Result, serverBaseURL string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Kit assembled in: %s\n", res.KitDir)
	fmt.Fprintf(&b, "Payload SHA-256: %s\n\n", res.PayloadSHA256)
	b.WriteString("Upload these files to your web host:\n")
	siteDir := filepath.Join(res.KitDir, "site")
	for _, name := range res.ServerFiles {
		fmt.Fprintf(&b, "  %s\n    -> %s/%s\n", filepath.Join(siteDir, name),
			strings.TrimRight(serverBaseURL, "/"), name)
	}
	if len(res.OperatorFiles) > 0 {
		// Enabled builds (issue #18): Operator-facing button snippets are not
		// hosted server files, so they live under the Kit directory instead.
		b.WriteString("\nOperator artifacts (not hosted server files; paste into webpage or email):\n")
		for _, name := range res.OperatorFiles {
			fmt.Fprintf(&b, "  %s\n", filepath.Join(res.KitDir, name))
		}
	}
	b.WriteString("\n")
	if res.PinnedAt.IsZero() {
		// Local-file builds pin no persistent copy (issue #6): say exactly
		// that, never overclaim a pin the store does not hold.
		fmt.Fprintf(&b, "This Payload came from a local file: this Kit has no persistent "+
			"pin, and the hash above is exact for these bytes only.\n")
	} else {
		fmt.Fprintf(&b, "This Payload is pinned (stored byte-exact, pinned %s): the hash "+
			"above stays valid across builds, so submit it to Microsoft once per pin.\n",
			res.PinnedAt.Format(time.RFC3339))
	}
	fmt.Fprintf(&b, "\nHash submission: submit this Payload's SHA-256 (%s) to Microsoft "+
		"Security Intelligence using the steps in:\n  %s\n",
		res.PayloadSHA256, filepath.Join(res.KitDir, "microsoft-submission.txt"))
	return b.String()
}

// Lure pretext styles are the boundary's template keys; the Kit names its
// artifacts after them (internal/kit writes lure-<style>.txt). The GUI shows
// one per style, editable before sending.
const (
	lureSetupCompletion  = "setup-completion"
	lureVerifyToContinue = "verify-to-continue"
)

// readInstallCommand returns the Kit's Install command exactly as the
// boundary wrote it — the starting bytes for copy-or-edit before sending
// (user story 10), the same contract as the lure templates.
func readInstallCommand(kitDir string) (string, error) {
	return readKitArtifact(kitDir, "install-command.txt")
}

// readLure returns one Lure message template exactly as the boundary wrote
// it; the Operator edits the copy in the control before sending (user story
// 14), but the starting bytes are the Kit's.
func readLure(kitDir, style string) (string, error) {
	return readKitArtifact(kitDir, "lure-"+style+".txt")
}

func readKitArtifact(kitDir, name string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(kitDir, name))
	if err != nil {
		return "", fmt.Errorf("reading %s from the Kit: %w", name, err)
	}
	return string(raw), nil
}
