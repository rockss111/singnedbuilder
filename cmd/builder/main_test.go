package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
