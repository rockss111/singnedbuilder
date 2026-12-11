// Tests for the pinning behavior (issue #6): URL input, the persistent
// payload store, and hash verification. Everything is exercised against a
// local fixture server (net/http/httptest) — automated tests never touch the
// real network — and observed at the same file-level seam as kit_test.go.
package kit_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rockss111/singnedbuilder/internal/kit"
)

// msiFixture returns bytes that are shaped like an MSI (OLE compound-file
// magic plus a body) — the Builder must not care what is inside.
func msiFixture(body string) []byte {
	return append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte(body)...)
}

// serveMSI starts a local fixture server that serves the given bytes at
// /client.msi and reports how many requests it received. The counter lets
// later tests prove the store pins once and never refetches.
func serveMSI(t *testing.T, contents []byte) (url string, hits *int) {
	t.Helper()
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/client.msi" {
			http.NotFound(w, r)
			return
		}
		count++
		w.Write(contents)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/client.msi", &count
}

// AC (issue #6): URL input produces a complete Kit; tested against a local
// fixture server only. The pinned copy must be byte-identical to the served
// bytes and the manifest must record their hash.
func TestURLInputProducesTheCompleteKit(t *testing.T) {
	contents := msiFixture("fixture body served over http")
	url, _ := serveMSI(t, contents)
	outDir := filepath.Join(t.TempDir(), "kit")

	res, err := kit.Build(kit.Request{
		PayloadURL:    url,
		StoreDir:      filepath.Join(t.TempDir(), "store"),
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	})
	if err != nil {
		t.Fatalf("Build from URL: %v", err)
	}

	for _, rel := range []string{
		filepath.Join("site", "index.html"),
		filepath.Join("site", "AdobeAcrobatUpdate.hta"),
		filepath.Join("site", "AdobeAcrobatUpdate.msi"),
		"install-command.txt",
		"manifest.json",
	} {
		if _, err := os.Stat(filepath.Join(outDir, rel)); err != nil {
			t.Errorf("Kit is missing %s: %v", rel, err)
		}
	}

	copied, err := os.ReadFile(filepath.Join(outDir, "site", "AdobeAcrobatUpdate.msi"))
	if err != nil {
		t.Fatal(err)
	}
	if string(copied) != string(contents) {
		t.Errorf("pinned Payload copy is not byte-identical to the served bytes (%d vs %d)", len(copied), len(contents))
	}

	want := sha256.Sum256(contents)
	wantHex := hex.EncodeToString(want[:])
	if res.PayloadSHA256 != wantHex {
		t.Errorf("Result SHA-256 = %q, want %q", res.PayloadSHA256, wantHex)
	}

	manifestRaw, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		PayloadSHA256 string `json:"payloadSHA256"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.PayloadSHA256 != wantHex {
		t.Errorf("manifest SHA-256 = %q, want %q", manifest.PayloadSHA256, wantHex)
	}
}

// AC (issue #6): the store pins once and reuses. A second build against the
// same store performs no refetch — the fixture server's request count stays
// at one — and the hash it ships matches the pin.
func TestStorePinsOnceAndReuses(t *testing.T) {
	contents := msiFixture("pinned once")
	url, hits := serveMSI(t, contents)
	storeDir := filepath.Join(t.TempDir(), "store")
	kit2Dir := filepath.Join(t.TempDir(), "kit2")

	first, err := kit.Build(kit.Request{
		PayloadURL: url, StoreDir: storeDir, Persona: "adobe",
		ServerBaseURL: "https://updates.example-host.net", OutDir: filepath.Join(t.TempDir(), "kit1"),
	})
	if err != nil {
		t.Fatalf("first build: %v", err)
	}
	if *hits != 1 {
		t.Fatalf("fixture server saw %d requests after the first build, want 1", *hits)
	}

	second, err := kit.Build(kit.Request{
		PayloadURL: url, StoreDir: storeDir, Persona: "adobe",
		ServerBaseURL: "https://updates.example-host.net", OutDir: kit2Dir,
	})
	if err != nil {
		t.Fatalf("second build: %v", err)
	}
	if *hits != 1 {
		t.Errorf("second build refetched the payload (server saw %d requests, want 1)", *hits)
	}
	if second.PayloadSHA256 != first.PayloadSHA256 {
		t.Errorf("second build hash %q does not match the pin %q", second.PayloadSHA256, first.PayloadSHA256)
	}
	if second.PinnedAt.IsZero() || !second.PinnedAt.Equal(first.PinnedAt) {
		t.Error("reuse did not report the original pin time")
	}

	copied, err := os.ReadFile(filepath.Join(kit2Dir, "site", "AdobeAcrobatUpdate.msi"))
	if err != nil {
		t.Fatal(err)
	}
	if string(copied) != string(contents) {
		t.Error("reused Payload copy is not byte-identical to the pin")
	}
}

// AC (issue #6, user story 7): the Payload hash is verified at every build.
// If the stored bytes drift from the pin (corruption, manual edit), the build
// fails with a clear message naming the store — byte drift is caught before a
// Kit ships, and the failure happens without touching the network.
func TestBuildVerifiesPinnedHashEveryBuild(t *testing.T) {
	contents := msiFixture("original pinned bytes")
	url, hits := serveMSI(t, contents)
	storeDir := filepath.Join(t.TempDir(), "store")

	if _, err := kit.Build(kit.Request{
		PayloadURL: url, StoreDir: storeDir, Persona: "adobe",
		ServerBaseURL: "https://updates.example-host.net", OutDir: filepath.Join(t.TempDir(), "kit"),
	}); err != nil {
		t.Fatalf("first build: %v", err)
	}

	// Corrupt the stored bytes behind the Builder's back.
	stored := filepath.Join(storeDir, "payload.msi")
	if err := os.WriteFile(stored, []byte("tampered with the pinned bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := kit.Build(kit.Request{
		PayloadURL: url, StoreDir: storeDir, Persona: "adobe",
		ServerBaseURL: "https://updates.example-host.net", OutDir: filepath.Join(t.TempDir(), "kit2"),
	})
	if err == nil {
		t.Fatal("Build accepted a store whose bytes no longer match the pin")
	}
	if !strings.Contains(err.Error(), "drift") || !strings.Contains(err.Error(), storeDir) {
		t.Errorf("error does not clearly report drift and name the store: %v", err)
	}
	if *hits != 1 {
		t.Errorf("drift check silently refetched instead of failing (server saw %d requests, want 1)", *hits)
	}
}

// AC (issue #6, user story 8): republishing after tenant configuration
// changes is an explicit step, never automated away. A plain build against a
// store whose source has changed still ships the old pinned bytes (the pin
// wins, no refetch); only Republish re-pins — and afterwards builds ship the
// new bytes under the new hash.
func TestRepublishIsAnExplicitStep(t *testing.T) {
	var mu sync.Mutex
	contents := msiFixture("tenant config v1")
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		body := append([]byte(nil), contents...)
		hits++
		mu.Unlock()
		if r.URL.Path != "/client.msi" {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	}))
	defer srv.Close()
	url := srv.URL + "/client.msi"
	storeDir := filepath.Join(t.TempDir(), "store")

	first, err := kit.Build(kit.Request{
		PayloadURL: url, StoreDir: storeDir, Persona: "adobe",
		ServerBaseURL: "https://updates.example-host.net", OutDir: filepath.Join(t.TempDir(), "kit1"),
	})
	if err != nil {
		t.Fatalf("first build: %v", err)
	}

	// Tenant configuration changed upstream: the served bytes are now new.
	mu.Lock()
	newContents := msiFixture("tenant config v2")
	contents = newContents
	mu.Unlock()

	// A plain build must NOT notice: the pin wins, no refetch, old hash.
	second, err := kit.Build(kit.Request{
		PayloadURL: url, StoreDir: storeDir, Persona: "adobe",
		ServerBaseURL: "https://updates.example-host.net", OutDir: filepath.Join(t.TempDir(), "kit2"),
	})
	if err != nil {
		t.Fatalf("build after upstream change: %v", err)
	}
	mu.Lock()
	h := hits
	mu.Unlock()
	if h != 1 {
		t.Errorf("a plain build refetched after the source changed (%d fetches, want 1)", h)
	}
	if second.PayloadSHA256 != first.PayloadSHA256 {
		t.Error("a plain build silently followed the changed source instead of the pin")
	}

	// The explicit republish step re-pins.
	repo, err := kit.Build(kit.Request{
		PayloadURL: url, StoreDir: storeDir, Persona: "adobe", Republish: true,
		ServerBaseURL: "https://updates.example-host.net", OutDir: filepath.Join(t.TempDir(), "kit3"),
	})
	if err != nil {
		t.Fatalf("republish build: %v", err)
	}
	want := sha256.Sum256(newContents)
	wantHex := hex.EncodeToString(want[:])
	if repo.PayloadSHA256 != wantHex {
		t.Errorf("republished hash = %q, want the new source's %q", repo.PayloadSHA256, wantHex)
	}
	mu.Lock()
	h = hits
	mu.Unlock()
	if h != 2 {
		t.Errorf("republish should have refetched once (fetches = %d, want 2)", h)
	}

	// And subsequent builds reuse the new pin without refetching.
	if _, err := kit.Build(kit.Request{
		PayloadURL: url, StoreDir: storeDir, Persona: "adobe",
		ServerBaseURL: "https://updates.example-host.net", OutDir: filepath.Join(t.TempDir(), "kit4"),
	}); err != nil {
		t.Fatalf("post-republish build: %v", err)
	}
	mu.Lock()
	h = hits
	mu.Unlock()
	if h != 2 {
		t.Errorf("post-republish build refetched (%d fetches, want 2)", h)
	}
}

// AC (issue #6): the Microsoft Security Intelligence submission workflow is
// embedded in the Kit output — every Kit carries the steps and the pinned
// hash they apply to, so the Operator never submits a stale or wrong hash.
func TestKitEmbedsTheSubmissionWorkflowWithThePinnedHash(t *testing.T) {
	contents := msiFixture("submission workflow fixture")
	url, _ := serveMSI(t, contents)
	outDir := filepath.Join(t.TempDir(), "kit")

	if _, err := kit.Build(kit.Request{
		PayloadURL: url, StoreDir: filepath.Join(t.TempDir(), "store"), Persona: "adobe",
		ServerBaseURL: "https://updates.example-host.net", OutDir: outDir,
	}); err != nil {
		t.Fatalf("Build: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(outDir, "microsoft-submission.txt"))
	if err != nil {
		t.Fatalf("Kit does not embed the submission workflow: %v", err)
	}
	text := string(raw)
	want := sha256.Sum256(contents)
	wantHex := hex.EncodeToString(want[:])
	for _, want := range []string{"Microsoft Security Intelligence", wantHex, "SHA-256"} {
		if !strings.Contains(text, want) {
			t.Errorf("submission steps do not mention %q", want)
		}
	}
}

// AC (issue #6, user story 3): invalid URL inputs are rejected with clear
// messages so a broken Kit is never produced silently.
func TestURLInputRejectsBadSourcesWithClearErrors(t *testing.T) {
	okURL, _ := serveMSI(t, msiFixture("valid"))
	notAnMSI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("just a text file, not an installer"))
	}))
	defer notAnMSI.Close()
	errorSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer errorSrv.Close()

	cases := []struct {
		name   string
		req    kit.Request
		wantIn string
	}{
		{"URL without store", kit.Request{PayloadURL: okURL, Persona: "adobe", ServerBaseURL: "https://x.example", OutDir: filepath.Join(t.TempDir(), "o1")}, "StoreDir"},
		{"both path and URL", kit.Request{PayloadPath: "/tmp/x.msi", PayloadURL: okURL, Persona: "adobe", ServerBaseURL: "https://x.example", OutDir: filepath.Join(t.TempDir(), "o2")}, "exactly one"},
		{"neither path nor URL", kit.Request{Persona: "adobe", ServerBaseURL: "https://x.example", OutDir: filepath.Join(t.TempDir(), "o3")}, "PayloadPath"},
		{"non-HTTP scheme", kit.Request{PayloadURL: "ftp://example.invalid/x.msi", StoreDir: filepath.Join(t.TempDir(), "s4"), Persona: "adobe", ServerBaseURL: "https://x.example", OutDir: filepath.Join(t.TempDir(), "o4")}, "http"},
		{"unreachable URL", kit.Request{PayloadURL: deadURL(), StoreDir: filepath.Join(t.TempDir(), "s5"), Persona: "adobe", ServerBaseURL: "https://x.example", OutDir: filepath.Join(t.TempDir(), "o5")}, "fetching payload"},
		{"server error status", kit.Request{PayloadURL: errorSrv.URL + "/client.msi", StoreDir: filepath.Join(t.TempDir(), "s6"), Persona: "adobe", ServerBaseURL: "https://x.example", OutDir: filepath.Join(t.TempDir(), "o6")}, "404"},
		{"URL serves a non-MSI", kit.Request{PayloadURL: notAnMSI.URL, StoreDir: filepath.Join(t.TempDir(), "s7"), Persona: "adobe", ServerBaseURL: "https://x.example", OutDir: filepath.Join(t.TempDir(), "o7")}, "not a valid MSI"},
		{"republish without a URL source", kit.Request{PayloadPath: "/tmp/x.msi", Republish: true, StoreDir: filepath.Join(t.TempDir(), "s8"), Persona: "adobe", ServerBaseURL: "https://x.example", OutDir: filepath.Join(t.TempDir(), "o8")}, "Republish"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := kit.Build(tc.req)
			if err == nil {
				t.Fatalf("Build accepted %s", tc.name)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantIn)) {
				t.Errorf("error %q does not clearly mention %q", err, tc.wantIn)
			}
			t.Logf("rejected with: %v", err)
		})
	}
}

// deadURL returns an http URL on a port nothing listens on, so fetches to it
// fail with connection-refused immediately (a closed local listener RSTs;
// this never depends on external network state).
func deadURL() string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	l.Close()
	return "http://" + addr + "/client.msi"
}

// Republish is the store's repair path: even a corrupt pin record must not
// block it — the operator's one recovery command has to work.
func TestRepublishRepairsACorruptPinRecord(t *testing.T) {
	contents := msiFixture("v2 bytes")
	url, _ := serveMSI(t, contents)
	storeDir := filepath.Join(t.TempDir(), "store")

	if _, err := kit.Build(kit.Request{
		PayloadURL: url, StoreDir: storeDir, Persona: "adobe",
		ServerBaseURL: "https://updates.example-host.net", OutDir: filepath.Join(t.TempDir(), "kit1"),
	}); err != nil {
		t.Fatalf("first build: %v", err)
	}

	// Corrupt the pin record (e.g., interrupted write).
	if err := os.WriteFile(filepath.Join(storeDir, "pin.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := kit.Build(kit.Request{
		PayloadURL: url, StoreDir: storeDir, Persona: "adobe", Republish: true,
		ServerBaseURL: "https://updates.example-host.net", OutDir: filepath.Join(t.TempDir(), "kit2"),
	})
	if err != nil {
		t.Fatalf("republish could not repair a corrupt pin record: %v", err)
	}
	want := sha256.Sum256(contents)
	if res.PayloadSHA256 != hex.EncodeToString(want[:]) {
		t.Errorf("repaired pin hash = %q, want %q", res.PayloadSHA256, hex.EncodeToString(want[:]))
	}
}
