package main

import (
	"encoding/xml"
	"io"
	"os"
	"strings"
	"testing"
)

// Issue #10: builder.exe ships an application manifest declaring the v6
// common controls (themed visuals) and PerMonitorV2 DPI awareness. The
// manifest is consumed by Windows, not by the Go compiler, so nothing else
// catches a typo or a stale .syso — these tests are the net, mirroring how
// TestWinStructSizes pins struct layouts the compiler cannot see.

// manifestXML mirrors just enough of the manifest schema to assert on the
// declarations that matter.
type manifestXML struct {
	Dependencies []struct {
		DependentAssembly struct {
			AssemblyIdentity struct {
				Name           string `xml:"name,attr"`
				Version        string `xml:"version,attr"`
				ProcessorArch  string `xml:"processorArchitecture,attr"`
				PublicKeyToken string `xml:"publicKeyToken,attr"`
			} `xml:"assemblyIdentity"`
		} `xml:"dependentAssembly"`
	} `xml:"dependency"`
	Applications []struct {
		WindowsSettings struct {
			DPIAwareness string `xml:"dpiAwareness"`
		} `xml:"windowsSettings"`
	} `xml:"application"`
}

func TestManifestDeclaresTheV6CommonControls(t *testing.T) {
	m := readManifest(t)
	if len(m.Dependencies) != 1 || len(m.Dependencies[0].DependentAssembly.AssemblyIdentity.Name) == 0 {
		t.Fatalf("manifest has no dependentAssembly: %+v", m)
	}
	id := m.Dependencies[0].DependentAssembly.AssemblyIdentity
	// These exact attribute values are the ones Microsoft documents for the
	// v6 Common-Controls assembly; any deviation silently reverts the process
	// to classic (version 5) control visuals.
	want := struct{ name, version, arch, token string }{
		name:    "Microsoft.Windows.Common-Controls",
		version: "6.0.0.0",
		arch:    "*",
		token:   "6595b64144ccf1df",
	}
	if id.Name != want.name || id.Version != want.version || id.ProcessorArch != want.arch || id.PublicKeyToken != want.token {
		t.Errorf("assemblyIdentity = %+v, want {%+v}", id, want)
	}
}

func TestManifestDeclaresPerMonitorV2DPIAwareness(t *testing.T) {
	m := readManifest(t)
	if len(m.Applications) != 1 {
		t.Fatalf("manifest has no application/windowsSettings: %+v", m)
	}
	if got := m.Applications[0].WindowsSettings.DPIAwareness; got != "PerMonitorV2" {
		t.Errorf("dpiAwareness = %q, want PerMonitorV2", got)
	}
}

// TestSysoEmbedsTheCommittedManifest catches the drift that matters: someone
// edits builder.manifest and forgets to regenerate rsrc_windows_amd64.syso,
// so Windows keeps loading the old declarations with no visible error.
func TestSysoEmbedsTheCommittedManifest(t *testing.T) {
	syo, err := os.ReadFile("rsrc_windows_amd64.syso")
	if err != nil {
		t.Fatalf("reading rsrc_windows_amd64.syso: %v (regenerate: x86_64-w64-mingw32-windres -O coff -i manifest.rc -o rsrc_windows_amd64.syso)", err)
	}
	man, err := os.ReadFile("builder.manifest")
	if err != nil {
		t.Fatalf("reading builder.manifest: %v", err)
	}
	if !strings.Contains(string(syo), string(man)) {
		t.Fatal("rsrc_windows_amd64.syso does not embed the current builder.manifest bytes; regenerate it with windres (see manifest.rc)")
	}
}

// TestRCRegistersTheManifestAsTheProcessManifest pins the .rc line: a wrong
// resource type or ID (it must be RT_MANIFEST=24, ID 1) would compile and pass
// the bytes-embedded test above, yet Windows would never load it -- controls
// silently revert to classic visuals. The values come from winuser.h
// (RT_MANIFEST) and winresrc.h (CREATEPROCESS_MANIFEST_RESOURCE_ID).
func TestRCRegistersTheManifestAsTheProcessManifest(t *testing.T) {
	rc, err := os.ReadFile("manifest.rc")
	if err != nil {
		t.Fatalf("reading manifest.rc: %v", err)
	}
	if !strings.Contains(string(rc), `1 24 "builder.manifest"`) {
		t.Errorf("manifest.rc does not register builder.manifest as resource 1 type 24 (RT_MANIFEST); got: %s", rc)
	}
}

func readManifest(t *testing.T) manifestXML {
	t.Helper()
	f, err := os.Open("builder.manifest")
	if err != nil {
		t.Fatalf("opening builder.manifest: %v", err)
	}
	defer f.Close()
	var m manifestXML
	dec := xml.NewDecoder(f)
	if err := dec.Decode(&m); err != nil && err != io.EOF {
		t.Fatalf("parsing builder.manifest: %v", err)
	}
	return m
}
