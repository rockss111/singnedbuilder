// Package kit holds the Kit assembly boundary: the single automated test
// seam for the Builder (spec #1, Implementation Decisions). Everything here
// is verified at file level — what lands in the Kit directory — never via
// internal steps. The GUI is a thin shell over this boundary and is tested
// nowhere in the automated suite.
package kit_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rockss111/singnedbuilder/internal/kit"
)

// fakeMSI is a fixture Payload stand-in: arbitrary bytes carrying the OLE
// compound-file magic that every real MSI starts with. The Builder must not
// care what is inside, only that the shape is an MSI and that the bytes it
// stores are exactly the bytes it was given.
func fakeMSI(t *testing.T) (path string, contents []byte) {
	t.Helper()
	contents = append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1},
		[]byte("fake msi fixture body")...)
	path = filepath.Join(t.TempDir(), "tenant-client.msi")
	if err := os.WriteFile(path, contents, 0o644); err != nil {
		t.Fatalf("writing fixture MSI: %v", err)
	}
	return path, contents
}

// AC1: one headless invocation produces a complete Kit from a local MSI +
// Adobe persona. The expected file set comes from the issue's Kit definition:
// Decoy page, Install command, Persona installer, pinned Payload, Lure message.
func TestKitBuildProducesTheCompleteKit(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	outDir := filepath.Join(t.TempDir(), "kit")

	res, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if res == nil {
		t.Fatal("Build returned no result")
	}

	for _, rel := range []string{
		filepath.Join("site", "index.html"),             // Decoy (hosted page)
		filepath.Join("site", "AdobeAcrobatUpdate.hta"), // Persona installer
		filepath.Join("site", "AdobeAcrobatUpdate.msi"), // pinned Payload copy
		"install-command.txt",                           // Install command
		"manifest.json",                                 // hash manifest
		"lure-setup-completion.txt",                     // Lure message, style 1
		"lure-verify-to-continue.txt",                   // Lure message, style 2
	} {
		if _, err := os.Stat(filepath.Join(outDir, rel)); err != nil {
			t.Errorf("Kit is missing %s: %v", rel, err)
		}
	}
}

// AC2: the Payload copy is hash-identical to source and the manifest records
// that hash. The expected hash is computed here from the fixture bytes — an
// independent source of truth, not whatever the Builder claims.
func TestPinnedPayloadIsByteIdenticalAndManifestRecordsTheHash(t *testing.T) {
	msiPath, source := fakeMSI(t)
	outDir := filepath.Join(t.TempDir(), "kit")

	if _, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	}); err != nil {
		t.Fatalf("Build: %v", err)
	}

	copied, err := os.ReadFile(filepath.Join(outDir, "site", "AdobeAcrobatUpdate.msi"))
	if err != nil {
		t.Fatalf("reading pinned Payload copy: %v", err)
	}
	if string(copied) != string(source) {
		t.Errorf("Payload copy is not byte-identical to source (%d vs %d bytes)", len(copied), len(source))
	}

	want := sha256.Sum256(source)
	wantHex := hex.EncodeToString(want[:])

	manifestRaw, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	if err != nil {
		t.Fatalf("reading manifest: %v", err)
	}
	var manifest struct {
		PayloadSHA256 string `json:"payloadSHA256"`
		PayloadBytes  int64  `json:"payloadBytes"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	if manifest.PayloadSHA256 != wantHex {
		t.Errorf("manifest SHA-256 = %q, want %q", manifest.PayloadSHA256, wantHex)
	}
	if manifest.PayloadBytes != int64(len(source)) {
		t.Errorf("manifest payload size = %d, want %d", manifest.PayloadBytes, len(source))
	}
}

// AC3: the Install command uses only fetchers the battery validated as
// MOTW-free (evidence-win10-20261211-01.md): curl.exe, Invoke-WebRequest,
// .NET WebClient. bitsadmin was disqualified. The command must also carry no
// ScreenConnect/tenant references (user story 11).
func TestInstallCommandUsesOnlyBatteryValidatedFetchers(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	outDir := filepath.Join(t.TempDir(), "kit")

	if _, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	}); err != nil {
		t.Fatalf("Build: %v", err)
	}

	cmdRaw, err := os.ReadFile(filepath.Join(outDir, "install-command.txt"))
	if err != nil {
		t.Fatalf("reading install command: %v", err)
	}
	cmdText := strings.ToLower(string(cmdRaw))

	validated := []string{"curl.exe", "invoke-webrequest", "webclient"}
	usedAny := false
	for _, f := range validated {
		if strings.Contains(cmdText, f) {
			usedAny = true
			break
		}
	}
	if !usedAny {
		t.Errorf("install command does not use any battery-validated fetcher: %q", cmdRaw)
	}
	// "only" means no unvalidated downloader rides along: every known
	// fetcher outside the battery's validated set must be absent.
	for _, banned := range []string{"bitsadmin", "certutil", "esentutl"} {
		if strings.Contains(cmdText, banned) {
			t.Errorf("install command uses non-validated fetcher %q", banned)
		}
	}
}

// AC (forbidden strings): nothing Target-visible contains "ScreenConnect" or
// the tenant host. Checked across every text artifact in the Kit. The Payload
// MSI itself is exempt — it legitimately embeds tenant configuration; the
// masquerade only has to hold for what the Target reads.
func TestNothingTargetVisibleLeaksScreenConnectOrTenantStrings(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	outDir := filepath.Join(t.TempDir(), "kit")

	if _, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
		// Operator-declared tenant strings the Builder must keep out of sight.
		TenantStrings: []string{"screenconnect", "tenant-42.example.com"},
	}); err != nil {
		t.Fatalf("Build: %v", err)
	}

	var offending []string
	err := filepath.WalkDir(outDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || strings.HasSuffix(path, ".msi") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lower := strings.ToLower(string(data))
		for _, bad := range []string{"screenconnect", "tenant-42.example.com"} {
			if strings.Contains(lower, bad) {
				offending = append(offending, fmt.Sprintf("%s contains %q", rel(outDir, path), bad))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking kit: %v", err)
	}
	if len(offending) > 0 {
		t.Errorf("forbidden strings leaked into Target-visible files:\n  %s", strings.Join(offending, "\n  "))
	}
}

func rel(root, path string) string {
	r, _ := filepath.Rel(root, path)
	return r
}

// AC4: the Persona installer presents persona-branded UI, installs the
// Payload silently, and shows a plausible failure state when the download
// fails. Asserted from the file the Kit ships (file-level verification).
func TestPersonaInstallerIsBrandedSilentAndHasAFailureState(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	outDir := filepath.Join(t.TempDir(), "kit")

	if _, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	}); err != nil {
		t.Fatalf("Build: %v", err)
	}

	htaRaw, err := os.ReadFile(filepath.Join(outDir, "site", "AdobeAcrobatUpdate.hta"))
	if err != nil {
		t.Fatalf("reading persona installer: %v", err)
	}
	hta := string(htaRaw)

	if !strings.Contains(hta, "Adobe Acrobat Updater") {
		t.Error("persona installer does not present persona-branded UI")
	}
	if !strings.Contains(hta, "msiexec") || !strings.Contains(hta, "/quiet") {
		t.Error("persona installer does not install the Payload silently (msiexec /quiet)")
	}
	// The failure state must reference the payload URL it failed to fetch and
	// be generic and plausible — no tenant leakage, no jargon.
	if !strings.Contains(hta, "https://updates.example-host.net/AdobeAcrobatUpdate.msi") {
		t.Error("persona installer does not fetch the pinned Payload from the server")
	}
	if !strings.Contains(strings.ToLower(hta), "could not be downloaded") {
		t.Error("persona installer lacks a plausible generic failure state for download failure")
	}
}

// AC (spec story 3): invalid inputs are rejected with a clear message so a
// broken Kit is never produced silently.
func TestBuildRejectsInputsThatWouldBreakTheKit(t *testing.T) {
	dir := t.TempDir()

	validMSI := filepath.Join(dir, "client.msi")
	if err := os.WriteFile(validMSI, append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, 'x'), 0o644); err != nil {
		t.Fatal(err)
	}
	notAnMSI := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notAnMSI, []byte("just text"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		req  kit.Request
	}{
		{"missing payload", kit.Request{PayloadPath: filepath.Join(dir, "absent.msi"), Persona: "adobe", ServerBaseURL: "https://x.example", OutDir: filepath.Join(dir, "o1")}},
		{"not an MSI", kit.Request{PayloadPath: notAnMSI, Persona: "adobe", ServerBaseURL: "https://x.example", OutDir: filepath.Join(dir, "o2")}},
		{"unknown persona", kit.Request{PayloadPath: validMSI, Persona: "zoom", ServerBaseURL: "https://x.example", OutDir: filepath.Join(dir, "o3")}},
		{"no server URL", kit.Request{PayloadPath: validMSI, Persona: "adobe", OutDir: filepath.Join(dir, "o4")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := kit.Build(tc.req); err == nil {
				t.Errorf("Build accepted %s", tc.name)
			} else {
				t.Logf("rejected with: %v", err)
			}
		})
	}
}

// The masquerade must hold even if the Target reads the command (user story
// 11): the Decoy page carries the Install command, and neither may leak.
func TestDecoyPageCarriesTheInstallCommandWithACopyAction(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	outDir := filepath.Join(t.TempDir(), "kit")

	if _, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	}); err != nil {
		t.Fatalf("Build: %v", err)
	}

	cmdRaw, err := os.ReadFile(filepath.Join(outDir, "install-command.txt"))
	if err != nil {
		t.Fatal(err)
	}
	pageRaw, err := os.ReadFile(filepath.Join(outDir, "site", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	// The page HTML-escapes the command (&& -> &amp;&amp;); the browser
	// decodes entities in textContent, so the copied text is exact. Compare
	// against the decoded form — that is what the Target's clipboard gets.
	if !strings.Contains(html.UnescapeString(string(pageRaw)), strings.TrimSpace(string(cmdRaw))) {
		t.Error("Decoy page does not carry the Install command for one-click copy")
	}
	if !strings.Contains(string(pageRaw), "Copy") {
		t.Error("Decoy page has no copy action")
	}
}

// The forbidden-string gate must actually bite: if the Operator's server URL
// itself contains a tenant string, every artifact that embeds the URL leaks,
// and Build must reject instead of shipping it (user story 3).
func TestBuildRejectsKitWhenForbiddenStringsWouldLeak(t *testing.T) {
	msiPath, _ := fakeMSI(t)

	_, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://tenant-42.example-host.net",
		OutDir:        filepath.Join(t.TempDir(), "kit"),
		TenantStrings: []string{"tenant-42.example-host.net"},
	})
	if err == nil {
		t.Fatal("Build accepted a Kit whose URLs leak the tenant string")
	}
	if !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("error does not clearly report the leak: %v", err)
	}
}
