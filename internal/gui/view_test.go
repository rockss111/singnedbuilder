package gui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rockss111/singnedbuilder/internal/kit"
)

// The GUI is a thin shell over the Kit assembly boundary (spec #1, ADR-0006):
// its job is to map control state onto a kit.Request without adding build
// logic. Local-file mode with a built-in Persona must arrive at the boundary
// exactly as the headless entry would express it.
func TestFormDataMapsLocalFileAndBuiltInPersonaOntoTheBoundary(t *testing.T) {
	f := formData{
		PersonaName:   "adobe",
		PayloadPath:   `C:\ops\client.msi`,
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        `C:\ops\kit-1`,
	}
	req := f.toRequest()
	if req.Persona != "adobe" {
		t.Errorf("Persona = %q, want %q", req.Persona, "adobe")
	}
	if req.PackDir != "" {
		t.Errorf("PackDir = %q, want empty for a built-in Persona", req.PackDir)
	}
	if req.PayloadPath != `C:\ops\client.msi` {
		t.Errorf("PayloadPath = %q, want the local file", req.PayloadPath)
	}
	if req.PayloadURL != "" || req.StoreDir != "" {
		t.Errorf("local-file mode must not set URL/store fields, got URL=%q store=%q", req.PayloadURL, req.StoreDir)
	}
	if req.ServerBaseURL != "https://updates.example-host.net" || req.OutDir != `C:\ops\kit-1` {
		t.Errorf("server/out not mapped: %+v", req)
	}
}

// Issue #18: the Generate JS Dropper checkbox defaults unchecked (Go zero
// value) and maps its checked state into the boundary's opt-in option without
// adding any build logic to the GUI shell.
func TestFormDataMapsJSDropperOptionOntoTheBoundary(t *testing.T) {
	unchecked := formData{
		PersonaName:   "adobe",
		PayloadPath:   `C:\ops\client.msi`,
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        `C:\ops\kit-1`,
	}
	if unchecked.toRequest().JSDropper {
		t.Error("unchecked Generate JS Dropper checkbox mapped to enabled")
	}

	checked := unchecked
	checked.JSDropper = true
	if !checked.toRequest().JSDropper {
		t.Error("checked Generate JS Dropper checkbox did not map to enabled")
	}
}

// URL mode must arrive as PayloadURL + StoreDir (the boundary's pinning
// inputs), and a custom Persona selection must arrive as PackDir — never both
// selectors at once, which the boundary rejects.
func TestFormDataMapsURLModeAndCustomPackOntoTheBoundary(t *testing.T) {
	f := formData{
		UseCustomPack:    true,
		PersonaName:      "adobe", // stale: the custom selection wins
		PackDir:          `C:\packs\acme`,
		PayloadFromURL:   true,
		PayloadPath:      `C:\ops\client.msi`, // stale: URL mode wins
		PayloadURL:       "https://server.example/client.msi",
		StoreDir:         `C:\ops\store`,
		Republish:        true,
		ServerBaseURL:    "https://updates.example-host.net",
		OutDir:           `C:\ops\kit-2`,
		TenantStringsRaw: "tenant-42.example.com, sc-portal.example.com;;",
	}
	req := f.toRequest()
	if req.PackDir != `C:\packs\acme` || req.Persona != "" {
		t.Errorf("custom pack mapping: PackDir=%q Persona=%q, want only PackDir set", req.PackDir, req.Persona)
	}
	if req.PayloadURL != "https://server.example/client.msi" || req.StoreDir != `C:\ops\store` {
		t.Errorf("URL mode mapping: URL=%q store=%q", req.PayloadURL, req.StoreDir)
	}
	if req.PayloadPath != "" {
		t.Errorf("URL mode must not carry PayloadPath, got %q", req.PayloadPath)
	}
	if !req.Republish {
		t.Error("Republish intent lost in URL mode")
	}
	want := []string{"tenant-42.example.com", "sc-portal.example.com"}
	if len(req.TenantStrings) != len(want) {
		t.Fatalf("TenantStrings = %v, want %v", req.TenantStrings, want)
	}
	for i := range want {
		if req.TenantStrings[i] != want[i] {
			t.Errorf("TenantStrings[%d] = %q, want %q", i, req.TenantStrings[i], want[i])
		}
	}
}

// Local-file mode must not smuggle store/republish state into the boundary:
// the boundary rejects Republish on local builds, and a store directory would
// imply a pin that never happens.
func TestFormDataDropsStoreStateInLocalFileMode(t *testing.T) {
	f := formData{
		PersonaName:    "zoom",
		PayloadFromURL: false,
		PayloadPath:    `C:\ops\client.msi`,
		PayloadURL:     "https://server.example/client.msi", // stale control value
		StoreDir:       `C:\ops\store`,                      // stale control value
		Republish:      true,                                // stale control value
		ServerBaseURL:  "https://updates.example-host.net",
		OutDir:         `C:\ops\kit-3`,
	}
	req := f.toRequest()
	if req.PayloadURL != "" || req.StoreDir != "" || req.Republish {
		t.Errorf("local-file mode leaked URL/store state: %+v", req)
	}
	if req.PayloadPath != `C:\ops\client.msi` {
		t.Errorf("PayloadPath = %q, want the local file", req.PayloadPath)
	}
}

// The results panel must show the Operator where the Kit landed, which bytes
// shipped (the boundary's own hash), and upload guidance naming exactly which
// files go on the server and where. Asserted against a real Kit assembled at
// the seam — the summary merely renders what the boundary produced.
func TestKitSummaryLocatesTheKitAndGuidesTheUpload(t *testing.T) {
	dir := t.TempDir()
	msi := filepath.Join(dir, "client.msi")
	if err := os.WriteFile(msi, append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("fixture")...), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "kit")
	res, err := kit.Build(kit.Request{
		PayloadPath:   msi,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	})
	if err != nil {
		t.Fatalf("kit.Build: %v", err)
	}

	summary := kitSummary(res, "https://updates.example-host.net")
	for _, want := range []string{
		outDir,            // where the Kit landed
		res.PayloadSHA256, // the boundary's hash identity
		"Upload",          // upload guidance present
		filepath.Join("site", res.ServerFiles[0]), // hosted file named
	} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary does not mention %q:\n%s", want, summary)
		}
	}
	// Every server file the boundary lists must appear with its destination
	// under the base URL — that is what "names exactly which files go on the
	// server and where" means (user story 16).
	for _, name := range res.ServerFiles {
		if !strings.Contains(summary, name) || !strings.Contains(summary, "https://updates.example-host.net/"+name) {
			t.Errorf("upload guidance missing %q or its destination:\n%s", name, summary)
		}
	}
	// Hash-submission prompt (user story 32): the summary must point at the
	// Kit's submission workflow file and repeat the hash it applies to.
	if !strings.Contains(summary, "microsoft-submission.txt") || !strings.Contains(summary, res.PayloadSHA256) {
		t.Errorf("summary lacks the hash-submission prompt:\n%s", summary)
	}
}

// A pinned (URL-sourced) build and a local-file build have different pinning
// stories — the boundary's own submission workflow says so, and the GUI must
// not overclaim a persistent pin for local builds (issue #6 review history;
// CODING_STANDARDS: docs describe what the code enforces).
func TestKitSummaryStatesThePinningTruth(t *testing.T) {
	dir := t.TempDir()
	msi := filepath.Join(dir, "client.msi")
	if err := os.WriteFile(msi, append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("fixture")...), 0o644); err != nil {
		t.Fatal(err)
	}

	localRes, err := kit.Build(kit.Request{
		PayloadPath:   msi,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        filepath.Join(dir, "kit-local"),
	})
	if err != nil {
		t.Fatalf("local kit.Build: %v", err)
	}
	if !localRes.PinnedAt.IsZero() {
		t.Fatalf("local build reports a pin time %s; fixture assumption broken", localRes.PinnedAt)
	}
	localSummary := kitSummary(localRes, "https://updates.example-host.net")
	if strings.Contains(localSummary, "pinned") && !strings.Contains(strings.ToLower(localSummary), "no persistent pin") {
		t.Errorf("local build summary overclaims a pin:\n%s", localSummary)
	}
	if !strings.Contains(localSummary, "no persistent pin") {
		t.Errorf("local build summary does not state the no-pin truth:\n%s", localSummary)
	}

	// URL mode against a local fixture server only — automated tests never
	// touch the real network (spec #1).
	contents := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("served fixture")...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(contents)
	}))
	defer srv.Close()
	urlRes, err := kit.Build(kit.Request{
		PayloadURL:    srv.URL + "/client.msi",
		StoreDir:      filepath.Join(dir, "store"),
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        filepath.Join(dir, "kit-url"),
	})
	if err != nil {
		t.Fatalf("URL kit.Build: %v", err)
	}
	if urlRes.PinnedAt.IsZero() {
		t.Fatal("URL build reports no pin time; fixture assumption broken")
	}
	urlSummary := kitSummary(urlRes, "https://updates.example-host.net")
	if !strings.Contains(urlSummary, "pinned") || !strings.Contains(urlSummary, "once per pin") {
		t.Errorf("pinned build summary does not state the pin truth and its submission cadence:\n%s", urlSummary)
	}
}

// Issue #18: enabled builds surface the hosted JS Dropper and Continue page
// upload destinations plus the Operator-facing button snippet artifacts in the
// summary (which Copy Summary copies verbatim). Asserted against a real Kit at
// the boundary so the panel renders the boundary's own truth.
func TestKitSummarySurfacesEnabledJSDropperHostedAndOperatorArtifacts(t *testing.T) {
	dir := t.TempDir()
	msi := filepath.Join(dir, "client.msi")
	if err := os.WriteFile(msi, append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("fixture")...), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "kit")
	res, err := kit.Build(kit.Request{
		PayloadPath:   msi,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
		JSDropper:     true,
	})
	if err != nil {
		t.Fatalf("kit.Build: %v", err)
	}

	summary := kitSummary(res, "https://updates.example-host.net")
	for _, name := range []string{"AdobeAcrobatUpdate.js", "AdobeAcrobatUpdateContinue.html"} {
		if !strings.Contains(summary, filepath.Join("site", name)) {
			t.Errorf("summary omits enabled hosted artifact %q:\n%s", name, summary)
		}
		if !strings.Contains(summary, "https://updates.example-host.net/"+name) {
			t.Errorf("summary omits upload destination for %q:\n%s", name, summary)
		}
	}
	for _, name := range res.OperatorFiles {
		if !strings.Contains(summary, filepath.Join(outDir, name)) {
			t.Errorf("summary omits enabled Operator artifact %q:\n%s", name, summary)
		}
	}
	for _, want := range []string{
		"Operator artifacts (not hosted server files; paste into webpage or email):",
		"button-webpage-a.html", "button-email-a.html", "button-webpage-b.html", "button-email-b.html",
	} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary does not surface %q:\n%s", want, summary)
		}
	}
}

// Issue #18: disabled builds retain the existing summary truth — no Operator
// artifact section and no JS Dropper hosted artifacts leaked into upload
// guidance (ADR-0008: opt-in additive).
func TestKitSummaryDisabledBuildKeepsExistingTruthAndOmitsJSDropperArtifacts(t *testing.T) {
	dir := t.TempDir()
	msi := filepath.Join(dir, "client.msi")
	if err := os.WriteFile(msi, append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("fixture")...), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "kit")
	res, err := kit.Build(kit.Request{
		PayloadPath:   msi,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	})
	if err != nil {
		t.Fatalf("kit.Build: %v", err)
	}

	summary := kitSummary(res, "https://updates.example-host.net")
	if len(res.OperatorFiles) != 0 {
		t.Fatalf("disabled Result.OperatorFiles = %v, want none", res.OperatorFiles)
	}
	for _, banned := range []string{
		"Operator artifacts", "button-webpage-a.html", "button-email-a.html",
		"button-webpage-b.html", "button-email-b.html",
		"AdobeAcrobatUpdate.js", "AdobeAcrobatUpdateContinue.html",
	} {
		if strings.Contains(summary, banned) {
			t.Errorf("disabled summary leaks enabled-only artifact %q:\n%s", banned, summary)
		}
	}
	for _, name := range res.ServerFiles {
		if !strings.Contains(summary, filepath.Join("site", name)) || !strings.Contains(summary, "https://updates.example-host.net/"+name) {
			t.Errorf("disabled summary lost upload truth for %q:\n%s", name, summary)
		}
	}
}

// The results panel shows the Install command and both Lure messages,
// copyable and editable before sending (issue #7). The shell must present
// exactly the bytes the boundary wrote into the Kit — no re-templating, no
// trimming surprises — and fail clearly when the artifacts are missing.
func TestInstallCommandAndLuresComeFromTheKitArtifacts(t *testing.T) {
	dir := t.TempDir()
	msi := filepath.Join(dir, "client.msi")
	if err := os.WriteFile(msi, append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("fixture")...), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "kit")
	if _, err := kit.Build(kit.Request{
		PayloadPath:   msi,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	}); err != nil {
		t.Fatalf("kit.Build: %v", err)
	}

	cmd, err := readInstallCommand(outDir)
	if err != nil {
		t.Fatalf("readInstallCommand: %v", err)
	}
	wantCmd, err := os.ReadFile(filepath.Join(outDir, "install-command.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if cmd != string(wantCmd) {
		t.Errorf("install command = %q, want the artifact's exact bytes %q", cmd, wantCmd)
	}

	for _, style := range []string{"setup-completion", "verify-to-continue"} {
		got, err := readLure(outDir, style)
		if err != nil {
			t.Errorf("readLure(%q): %v", style, err)
			continue
		}
		want, err := os.ReadFile(filepath.Join(outDir, "lure-"+style+".txt"))
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("lure %q = %q, want the artifact's exact bytes", style, got)
		}
	}

	if _, err := readInstallCommand(filepath.Join(dir, "missing")); err == nil {
		t.Error("readInstallCommand on a missing Kit directory should fail clearly")
	}
	if _, err := readLure(filepath.Join(dir, "missing"), "setup-completion"); err == nil {
		t.Error("readLure on a missing Kit directory should fail clearly")
	}
}
