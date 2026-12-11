package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rockss111/singnedbuilder/internal/persona"
)

// The spike's acceptance bar is behavioral: the produced exe must run on a
// clean Windows machine with no prerequisites and identify itself. This test
// pins that observable behavior; the CI job runs the real exe on a Windows
// runner and asserts the same output.
func TestRunIdentifiesTheBuilder(t *testing.T) {
	var out bytes.Buffer
	code := run(nil, &out)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	got := out.String()
	if !strings.Contains(got, "builder") {
		t.Errorf("output %q does not mention builder", got)
	}
	if !strings.Contains(got, version) {
		t.Errorf("output %q does not contain version %q", got, version)
	}
}

// The headless build entry is the seam the GUI will later wrap: one
// invocation must assemble a Kit directory on disk. Asserted only through
// observable output (the filesystem and stdout), never internals.
func TestBuildAssemblesAKitHeadlessly(t *testing.T) {
	dir := t.TempDir()
	msi := filepath.Join(dir, "client.msi")
	if err := os.WriteFile(msi, append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("fixture")...), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "kit")

	var out bytes.Buffer
	code := run([]string{"build", "-payload", msi, "-persona", "adobe",
		"-server-url", "https://updates.example-host.net", "-out", outDir,
		"-tenant", "tenant-42.example.com"}, &out)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (output: %s)", code, out.String())
	}
	for _, rel := range []string{
		filepath.Join("site", "index.html"),
		filepath.Join("site", "AdobeAcrobatUpdate.msi"),
		"install-command.txt",
		"manifest.json",
	} {
		if _, err := os.Stat(filepath.Join(outDir, rel)); err != nil {
			t.Errorf("Kit is missing %s: %v", rel, err)
		}
	}
	if !strings.Contains(out.String(), "SHA-256") {
		t.Errorf("stdout does not report the payload hash: %q", out.String())
	}
}

func TestBuildRejectsBadInputsWithAClearMessage(t *testing.T) {
	var out bytes.Buffer
	code := run([]string{"build", "-payload", "/nonexistent.msi", "-persona", "adobe",
		"-server-url", "https://x.example", "-out", filepath.Join(t.TempDir(), "kit")}, &out)
	if code == 0 {
		t.Fatalf("expected nonzero exit for missing payload")
	}
	if !strings.Contains(out.String(), "build failed") {
		t.Errorf("error output lacks a clear message: %q", out.String())
	}
}

// Issue #5: the four built-in personas are selectable, and an Operator-supplied
// pack directory is accepted as the override. Asserted only through exit codes
// and the filesystem — the CLI is a thin shell over the Kit boundary.
func TestBuildSelectsBuiltInPersonasAndOperatorPackDirs(t *testing.T) {
	dir := t.TempDir()
	msi := filepath.Join(dir, "client.msi")
	if err := os.WriteFile(msi, append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("fixture")...), 0o644); err != nil {
		t.Fatal(err)
	}

	// Iterate what actually ships: the usage text advertises persona.BuiltIns(),
	// so every advertised name must build through the CLI.
	for i, name := range persona.BuiltIns() {
		var out bytes.Buffer
		code := run([]string{"build", "-payload", msi, "-persona", name,
			"-server-url", "https://updates.example-host.net",
			"-out", filepath.Join(dir, fmt.Sprintf("kit-%d", i))}, &out)
		if code != 0 {
			t.Errorf("persona %q: exit code = %d (output: %s)", name, code, out.String())
		}
	}

	packDir := filepath.Join(dir, "pack")
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		t.Fatal(err)
	}
	packJSON := `{"name":"acme","displayName":"Acme Setup","payloadFile":"Acme.msi",` +
		`"installerFile":"Acme.hta","iconFile":"Acme.ico","serverFiles":["index.html","Acme.msi","Acme.hta","Acme.ico"],` +
		`"decoyText":{"title":"t","heading":"h"},"installerText":{"failure":"f"},` +
		`"lures":{"setup-completion":"a password prompt may appear","verify-to-continue":"b permission prompt"}}`
	if err := os.WriteFile(filepath.Join(packDir, "pack.json"), []byte(packJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	// Minimal valid .ico: header + one directory entry + 1x1 32-bit DIB.
	ico := []byte{0, 0, 1, 0, 1, 1, 0, 0, 1, 0, 32, 0, 48, 0, 0, 0, 22, 0, 0, 0,
		40, 0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0, 1, 0, 32, 0, 0, 0, 0, 0, 8, 0, 0, 0,
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	if err := os.WriteFile(filepath.Join(packDir, "icon.ico"), ico, 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	code := run([]string{"build", "-payload", msi, "-pack-dir", packDir,
		"-server-url", "https://updates.example-host.net",
		"-out", filepath.Join(dir, "kit-pack")}, &out)
	if code != 0 {
		t.Fatalf("-pack-dir: exit code = %d (output: %s)", code, out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "kit-pack", "site", "Acme.msi")); err != nil {
		t.Errorf("operator pack Kit is missing its persona-named payload: %v", err)
	}

	// Mutually exclusive selectors fail fast with a clear message.
	out.Reset()
	code = run([]string{"build", "-payload", msi, "-persona", "adobe", "-pack-dir", packDir,
		"-server-url", "https://updates.example-host.net", "-out", filepath.Join(dir, "kit-both")}, &out)
	if code == 0 || !strings.Contains(out.String(), "either -persona or -pack-dir") {
		t.Errorf("-persona with -pack-dir: exit = %d, output = %q", code, out.String())
	}
}
