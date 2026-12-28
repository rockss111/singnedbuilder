package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rockss111/singnedbuilder/internal/gui"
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

// The headless build entry exercises the same Kit assembly seam the GUI calls: one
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

// Issue #16 (ADR-0008): -js-dropper is opt-in. Disabled CLI builds keep the
// exact legacy artifact set, site upload list, and stdout output. Enabled
// builds emit the persona-named standalone JS Dropper for local .msi inputs.
func TestBuildJSDropperIsCLIOptInAndDisabledOutputIsExact(t *testing.T) {
	dir := t.TempDir()
	contents := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("fixture")...)
	msi := filepath.Join(dir, "client.msi")
	if err := os.WriteFile(msi, contents, 0o644); err != nil {
		t.Fatal(err)
	}

	disabledDir := filepath.Join(dir, "kit-disabled")
	var disabledOut bytes.Buffer
	code := run([]string{"build", "-payload", msi, "-persona", "adobe",
		"-server-url", "https://updates.example-host.net", "-out", disabledDir}, &disabledOut)
	if code != 0 {
		t.Fatalf("disabled build exit = %d (output: %s)", code, disabledOut.String())
	}
	wantDisabled := fmt.Sprintf("builder %s: Kit assembled in %s\n"+
		"payload SHA-256 %x\n"+
		"submit this Kit's payload hash to Microsoft Security Intelligence:\n"+
		"  see %s\n"+
		"upload these files to the web host:\n"+
		"  site/index.html\n"+
		"  site/AdobeAcrobatUpdate.hta\n"+
		"  site/AdobeAcrobatUpdate.msi\n"+
		"  site/AdobeAcrobatUpdate.ico\n",
		version, disabledDir, sha256.Sum256(contents), filepath.Join(disabledDir, "microsoft-submission.txt"))
	if disabledOut.String() != wantDisabled {
		t.Errorf("disabled CLI output changed:\n got: %q\nwant: %q", disabledOut.String(), wantDisabled)
	}
	if _, err := os.Stat(filepath.Join(disabledDir, "site", "AdobeAcrobatUpdate.js")); !os.IsNotExist(err) {
		t.Errorf("disabled build emitted a JS Dropper: %v", err)
	}
	for _, rel := range []string{
		filepath.Join("site", "AdobeAcrobatUpdate.js"),
		filepath.Join("site", "AdobeAcrobatUpdateContinue.html"),
		"button-webpage-a.html", "button-email-a.html", "button-webpage-b.html", "button-email-b.html",
	} {
		if _, err := os.Stat(filepath.Join(disabledDir, rel)); !os.IsNotExist(err) {
			t.Errorf("disabled CLI build emitted route artifact %s: %v", rel, err)
		}
	}

	enabledDir := filepath.Join(dir, "kit-enabled")
	var enabledOut bytes.Buffer
	code = run([]string{"build", "-payload", msi, "-persona", "adobe",
		"-server-url", "https://updates.example-host.net", "-out", enabledDir,
		"-js-dropper"}, &enabledOut)
	if code != 0 {
		t.Fatalf("enabled build exit = %d (output: %s)", code, enabledOut.String())
	}
	jsPath := filepath.Join(enabledDir, "site", "AdobeAcrobatUpdate.js")
	jsRaw, err := os.ReadFile(jsPath)
	if err != nil {
		t.Fatalf("enabled local build missing persona-named JS Dropper: %v", err)
	}
	if !strings.Contains(enabledOut.String(), "  site/AdobeAcrobatUpdate.js\n") {
		t.Errorf("enabled build stdout upload list omits the JS Dropper: %q", enabledOut.String())
	}
	wantUploadAndOperator := "upload these files to the web host:\n" +
		"  site/index.html\n" +
		"  site/AdobeAcrobatUpdate.hta\n" +
		"  site/AdobeAcrobatUpdate.msi\n" +
		"  site/AdobeAcrobatUpdate.ico\n" +
		"  site/AdobeAcrobatUpdate.js\n" +
		"  site/AdobeAcrobatUpdateContinue.html\n" +
		"Operator artifacts (not hosted server files; paste into webpage or email):\n" +
		"  button-webpage-a.html\n" +
		"  button-email-a.html\n" +
		"  button-webpage-b.html\n" +
		"  button-email-b.html\n"
	if !strings.Contains(enabledOut.String(), wantUploadAndOperator) {
		t.Errorf("enabled CLI stdout upload/Operator truth mismatch:\n got: %q\nwant substring: %q", enabledOut.String(), wantUploadAndOperator)
	}
	if strings.Contains(enabledOut.String(), "site/button-") {
		t.Errorf("CLI listed an Operator snippet as a hosted server file: %q", enabledOut.String())
	}
	js := string(jsRaw)
	if strings.Contains(js, "https://") || strings.Contains(js, "http://") || strings.Contains(js, "curl") {
		t.Errorf("standalone JS Dropper carries a runtime payload fetch: %s", js[:min(len(js), 160)])
	}
}

// Enabled URL-sourced builds also emit the persona-named standalone JS
// Dropper from the pinned Payload bytes; the source URL is not embedded as a
// runtime fetch, and the persistent pin is fetched once as before.
func TestBuildJSDropperWithURLInputEmitsStandaloneArtifact(t *testing.T) {
	dir := t.TempDir()
	contents := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("served fixture")...)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write(contents)
	}))
	defer srv.Close()

	outDir := filepath.Join(dir, "kit")
	var out bytes.Buffer
	code := run([]string{"build", "-payload-url", srv.URL + "/client.msi",
		"-store", filepath.Join(dir, "store"), "-persona", "adobe",
		"-server-url", "https://updates.example-host.net", "-out", outDir,
		"-js-dropper"}, &out)
	if code != 0 {
		t.Fatalf("enabled URL build exit = %d (output: %s)", code, out.String())
	}
	jsRaw, err := os.ReadFile(filepath.Join(outDir, "site", "AdobeAcrobatUpdate.js"))
	if err != nil {
		t.Fatalf("enabled URL build missing persona-named JS Dropper: %v", err)
	}
	if strings.Contains(string(jsRaw), srv.URL) {
		t.Errorf("JS Dropper embeds source URL %q for a runtime fetch", srv.URL)
	}
	if hits != 1 {
		t.Errorf("URL pin fetched %d times, want 1", hits)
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

// Issue #6: the CLI accepts a URL as payload input, pins it into a persistent
// store, and surfaces the pinned identity (hash + pin time) at build time.
// Tested against a local fixture server only — no real network.
func TestBuildAcceptsURLInputAndSurfacesThePin(t *testing.T) {
	dir := t.TempDir()
	contents := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("served fixture")...)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write(contents)
	}))
	defer srv.Close()

	baseArgs := []string{"build", "-payload-url", srv.URL + "/client.msi",
		"-store", filepath.Join(dir, "store"), "-persona", "adobe",
		"-server-url", "https://updates.example-host.net"}
	args := append(append([]string{}, baseArgs...), "-out", filepath.Join(dir, "kit"))

	var out bytes.Buffer
	if code := run(args, &out); code != 0 {
		t.Fatalf("URL build: exit = %d (output: %s)", code, out.String())
	}
	firstOut := out.String()
	if !strings.Contains(firstOut, "SHA-256") || !strings.Contains(firstOut, "pinned") {
		t.Errorf("stdout does not surface the pinned payload identity: %q", firstOut)
	}
	firstHash := extractHash(t, firstOut)
	if _, err := os.Stat(filepath.Join(dir, "kit", "site", "AdobeAcrobatUpdate.msi")); err != nil {
		t.Errorf("URL build did not ship the pinned payload: %v", err)
	}

	// Second build: no refetch, same hash surfaced.
	second := append(append([]string{}, baseArgs...), "-out", filepath.Join(dir, "kit2"))
	out.Reset()
	if code := run(second, &out); code != 0 {
		t.Fatalf("second URL build: exit = %d (output: %s)", code, out.String())
	}
	if hits != 1 {
		t.Errorf("second build refetched the payload (server saw %d requests, want 1)", hits)
	}
	if got := extractHash(t, out.String()); got != firstHash {
		t.Errorf("second build surfaced hash %q, want the pin's %q", got, firstHash)
	}
}

// extractHash pulls the 64-hex-digit SHA-256 out of CLI output.
func extractHash(t *testing.T, s string) string {
	t.Helper()
	for _, f := range strings.Fields(s) {
		f = strings.Trim(f, "(),")
		if len(f) == 64 && strings.Trim(f, "0123456789abcdef") == "" {
			return f
		}
	}
	t.Fatalf("no SHA-256 hex in output %q", s)
	return ""
}

// Issue #7: the GUI is reachable as a subcommand. Only flag parsing and the
// usage text are asserted here — on Windows, gui.Run blocks in the message
// loop, so tests never call it directly. The window itself is exercised by
// `builder gui -selftest` in CI.
func TestGuiSubcommandRejectsUnknownFlags(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"gui", "-nope"}, &out); code != 2 {
		t.Errorf("exit code = %d, want 2 (output: %q)", code, out.String())
	}
	if !strings.Contains(out.String(), "unknown flag") {
		t.Errorf("error output lacks a clear message: %q", out.String())
	}
}

func TestUsageMentionsTheGui(t *testing.T) {
	if u := usageText(); !strings.Contains(u, "builder gui") {
		t.Errorf("usage text does not mention the gui operation:\n%s", u)
	}
}

// Issue #17: CLI usage truth includes the hosted Continue page and
// Operator-facing button snippets enabled by -js-dropper.
func TestUsageMentionsJSDropperRouteArtifacts(t *testing.T) {
	u := usageText()
	for _, want := range []string{"-js-dropper", "Continue", "button snippets"} {
		if !strings.Contains(u, want) {
			t.Errorf("usage text does not mention %q:\n%s", want, u)
		}
	}
}

// On platforms without the native window, `builder gui` must point the
// Operator at the headless entry rather than failing silently.
func TestGuiOnNonWindowsPointsAtTheHeadlessEntry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the native window only exists on Windows")
	}
	var out bytes.Buffer
	if code := run([]string{"gui"}, &out); code == 0 {
		t.Errorf("expected nonzero exit on %s (output: %q)", runtime.GOOS, out.String())
	} else if !strings.Contains(out.String(), "builder build") {
		t.Errorf("output does not point at the headless entry: %q", out.String())
	}
}

func TestBuildRejectsIncompleteURLInputs(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"build", "-payload-url", "http://127.0.0.1/x.msi", "-persona", "adobe",
			"-server-url", "https://x.example", "-out", filepath.Join(dir, "k1")}, // no -store
		{"build", "-payload", "/tmp/x.msi", "-payload-url", "http://127.0.0.1/x.msi", "-persona", "adobe",
			"-server-url", "https://x.example", "-out", filepath.Join(dir, "k2")}, // both sources
	}
	for i, args := range cases {
		var out bytes.Buffer
		if code := run(args, &out); code == 0 {
			t.Errorf("case %d: expected nonzero exit (output: %s)", i, out.String())
		} else if !strings.Contains(out.String(), "build failed") {
			t.Errorf("case %d: error output lacks a clear message: %q", i, out.String())
		}
	}
}

// Issue #11 (GUI-first, option B): a bare double-click of builder.exe must
// open the GUI instead of printing usage into a nonexistent console. The
// decision seam is gui.DetachedLaunch: true only on Windows when no stdout
// handle is attached. On every other host it is false, so bare `builder`
// keeps printing usage here (pinned by TestRunIdentifiesTheBuilder).
func TestDetachedLaunchIsFalseOffWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stdout-handle check is Windows glue; CI covers the other side")
	}
	if gui.DetachedLaunch() {
		t.Errorf("DetachedLaunch() = true on %s, want false", runtime.GOOS)
	}
}
