package kit_test

import (
	"crypto/aes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/rockss111/singnedbuilder/internal/kit"
	"github.com/rockss111/singnedbuilder/internal/persona"
)

// Disabled builds must emit exactly the pre-JS-Dropper artifact set and
// server-file list; enabling the option is additive only (ADR-0008).
func TestDisabledBuildEmitsExactExistingArtifactSetAndUploadList(t *testing.T) {
	msiPath, contents := fakeMSI(t)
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

	want := []string{
		"install-command.txt",
		"lure-setup-completion.txt",
		"lure-verify-to-continue.txt",
		"manifest.json",
		"microsoft-submission.txt",
		"site/AdobeAcrobatUpdate.hta",
		"site/AdobeAcrobatUpdate.ico",
		"site/AdobeAcrobatUpdate.msi",
		"site/index.html",
	}
	got := treeFiles(t, outDir)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("disabled build artifact set = %v, want %v", got, want)
	}
	wantServerFiles := []string{
		"index.html", "AdobeAcrobatUpdate.hta", "AdobeAcrobatUpdate.msi", "AdobeAcrobatUpdate.ico",
	}
	if !reflect.DeepEqual(res.ServerFiles, wantServerFiles) {
		t.Errorf("disabled Result.ServerFiles = %v, want %v", res.ServerFiles, wantServerFiles)
	}

	manifestRaw, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		PayloadSHA256 string   `json:"payloadSHA256"`
		PayloadBytes  int64    `json:"payloadBytes"`
		ServerFiles   []string `json:"serverFiles"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(manifest.ServerFiles, wantServerFiles) {
		t.Errorf("disabled manifest serverFiles = %v, want %v", manifest.ServerFiles, wantServerFiles)
	}
	if manifest.PayloadBytes != int64(len(contents)) {
		t.Errorf("disabled manifest payloadBytes = %d, want %d", manifest.PayloadBytes, len(contents))
	}
	pinned, err := os.ReadFile(filepath.Join(outDir, "site", "AdobeAcrobatUpdate.msi"))
	if err != nil {
		t.Fatal(err)
	}
	if string(pinned) != string(contents) {
		t.Error("disabled build payload copy changed")
	}
}

// Enabled builds emit a standalone persona-named JS Dropper hosted under
// site/, derived from the Persona installer stem, and list it in the Result
// and manifest upload truth while keeping the existing artifacts intact.
func TestEnabledJSDropperEmitsPersonaNamedArtifactAndUploadTruth(t *testing.T) {
	msiPath, contents := fakeMSI(t)
	outDir := filepath.Join(t.TempDir(), "kit")

	res, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
		JSDropper:     true,
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	jsPath := filepath.Join(outDir, "site", "AdobeAcrobatUpdate.js")
	if _, err := os.Stat(jsPath); err != nil {
		t.Errorf("enabled build is missing persona-named JS Dropper %s: %v", jsPath, err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "site", "AdobeAcrobatUpdateContinue.html")); err != nil {
		t.Errorf("enabled build is missing hosted Continue page: %v", err)
	}
	wantServerFiles := []string{
		"index.html", "AdobeAcrobatUpdate.hta", "AdobeAcrobatUpdate.msi", "AdobeAcrobatUpdate.ico", "AdobeAcrobatUpdate.js", "AdobeAcrobatUpdateContinue.html",
	}
	if !reflect.DeepEqual(res.ServerFiles, wantServerFiles) {
		t.Errorf("enabled Result.ServerFiles = %v, want %v", res.ServerFiles, wantServerFiles)
	}

	manifestRaw, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		PayloadSHA256 string   `json:"payloadSHA256"`
		PayloadBytes  int64    `json:"payloadBytes"`
		ServerFiles   []string `json:"serverFiles"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(manifest.ServerFiles, wantServerFiles) {
		t.Errorf("enabled manifest serverFiles = %v, want %v", manifest.ServerFiles, wantServerFiles)
	}
	if manifest.PayloadSHA256 == "" || manifest.PayloadBytes != int64(len(contents)) {
		t.Errorf("enabled manifest lost payload truth: %+v", manifest)
	}
	if !strings.Contains(string(manifestRaw), hexOf(contents)) {
		t.Error("enabled manifest does not report the pinned Payload SHA-256 truthfully")
	}
	pinned, err := os.ReadFile(filepath.Join(outDir, "site", "AdobeAcrobatUpdate.msi"))
	if err != nil {
		t.Fatal(err)
	}
	if string(pinned) != string(contents) {
		t.Error("enabled build changed the byte-identical pinned Payload copy")
	}
}

// hexOf computes the fixture Payload's SHA-256 independently of the Builder.
func hexOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Plaintext launcher portions remain Target-visible and must be scanned for
// forbidden strings; a leak there rejects the enabled build and names the
// leaking JS artifact.
func TestJSDropperScanScansPlaintextLauncher(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	_, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        filepath.Join(t.TempDir(), "kit"),
		JSDropper:     true,
		TenantStrings: []string{"DROPPER_ENVELOPE"},
	})
	if err == nil {
		t.Fatal("Build accepted a JS Dropper launcher that leaks a forbidden string")
	}
	if !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("error does not report forbidden leak: %v", err)
	}
	if !strings.Contains(err.Error(), "AdobeAcrobatUpdate.js") {
		t.Errorf("error does not name the leaking JS Dropper artifact: %v", err)
	}
}

// Opaque ciphertext is exempt from forbidden-string scanning like the pinned
// Payload bytes: a tenant string inside the encrypted Payload does not leak
// into the JS Dropper's plaintext.
func TestJSDropperScanExemptsOpaqueCiphertext(t *testing.T) {
	const tenantInPayload = "tenant-secret-in-payload-bytes"
	contents := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1},
		[]byte("fake msi fixture body\x00"+tenantInPayload)...)
	msiPath := filepath.Join(t.TempDir(), "client.msi")
	if err := os.WriteFile(msiPath, contents, 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(t.TempDir(), "kit")
	_, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
		JSDropper:     true,
		TenantStrings: []string{tenantInPayload},
	})
	if err != nil {
		t.Fatalf("Build false-rejected opaque ciphertext (or leaked plaintext): %v", err)
	}
}

// Built-in and Operator-supplied Personas alike produce the enabled artifact
// without requiring any new pack fields (issue #16). Every built-in is
// exercised, plus a minimal custom pack directory.
func TestEnabledJSDropperAllBuiltInsAndCustomPack(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	for _, name := range persona.BuiltIns() {
		t.Run("built-in-"+name, func(t *testing.T) {
			pack, err := persona.Load(name)
			if err != nil {
				t.Fatal(err)
			}
			stem := strings.TrimSuffix(pack.InstallerFile, filepath.Ext(pack.InstallerFile))
			outDir := filepath.Join(t.TempDir(), "kit")
			res, err := kit.Build(kit.Request{
				PayloadPath:   msiPath,
				Persona:       name,
				ServerBaseURL: "https://updates.example-host.net",
				OutDir:        outDir,
				JSDropper:     true,
			})
			if err != nil {
				t.Fatalf("Build(%s): %v", name, err)
			}
			if _, err := os.Stat(filepath.Join(outDir, "site", stem+".js")); err != nil {
				t.Errorf("built-in %q missing persona-derived %s.js: %v", name, stem, err)
			}
			if _, err := os.Stat(filepath.Join(outDir, "site", stem+"Continue.html")); err != nil {
				t.Errorf("built-in %q missing persona-derived %sContinue.html: %v", name, stem, err)
			}
			wantServerFiles := append(append([]string(nil), pack.ServerFiles...), stem+".js", stem+"Continue.html")
			if !reflect.DeepEqual(res.ServerFiles, wantServerFiles) {
				t.Errorf("built-in %q ServerFiles = %v, want legacy pack list plus %s.js and %sContinue.html", name, res.ServerFiles, stem, stem)
			}
		})
	}

	// Minimal Operator pack: only the existing required fields, no extra JS
	// Dropper field. Its installer stem is AcmeSetup.hta -> AcmeSetup.js.
	packDir := writePackDir(t, `{"name":"acme","displayName":"Acme Setup","payloadFile":"Acme.msi",
		"installerFile":"AcmeSetup.hta","iconFile":"Acme.ico",
		"serverFiles":["index.html","AcmeSetup.hta","Acme.msi","Acme.ico"],
		"decoyText":{"title":"t","heading":"h"},"installerText":{"failure":"f"},
		"lures":{"setup-completion":"a password prompt may appear","verify-to-continue":"b permission prompt"}}`, writeICO())
	outDir := filepath.Join(t.TempDir(), "kit")
	res, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		PackDir:       packDir,
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
		JSDropper:     true,
	})
	if err != nil {
		t.Fatalf("Build custom pack: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "site", "AcmeSetup.js")); err != nil {
		t.Errorf("custom pack missing persona-derived AcmeSetup.js: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "site", "AcmeSetupContinue.html")); err != nil {
		t.Errorf("custom pack missing persona-derived AcmeSetupContinue.html: %v", err)
	}
	if !reflect.DeepEqual(res.ServerFiles, []string{"index.html", "AcmeSetup.hta", "Acme.msi", "Acme.ico", "AcmeSetup.js", "AcmeSetupContinue.html"}) {
		t.Errorf("custom pack ServerFiles = %v, want legacy list plus AcmeSetup.js and AcmeSetupContinue.html", res.ServerFiles)
	}
}

// A custom Persona whose installerFile already ends in .js keeps its legacy
// hosted installer file unchanged; the JS Dropper takes a collision-free
// persona-derived name instead of overwriting or duplicating the upload list.
func TestEnabledJSDropperCustomJSInstallerDoesNotOverwriteInstaller(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	packJSON := `{"name":"acme","displayName":"Acme Setup","payloadFile":"Raw.msi",
		"installerFile":"Raw.js","iconFile":"Raw.ico",
		"serverFiles":["index.html","Raw.js","Raw.msi","Raw.ico"],
		"decoyText":{"title":"t","heading":"h"},"installerText":{"failure":"f"},
		"lures":{"setup-completion":"a password prompt may appear","verify-to-continue":"b permission prompt"}}`
	packDir := writePackDir(t, packJSON, writeICO())

	disabledDir := filepath.Join(t.TempDir(), "kit-disabled")
	if _, err := kit.Build(kit.Request{
		PayloadPath: msiPath, PackDir: packDir,
		ServerBaseURL: "https://updates.example-host.net", OutDir: disabledDir,
	}); err != nil {
		t.Fatalf("disabled custom pack build: %v", err)
	}
	legacyInstaller, err := os.ReadFile(filepath.Join(disabledDir, "site", "Raw.js"))
	if err != nil {
		t.Fatal(err)
	}

	enabledDir := filepath.Join(t.TempDir(), "kit-enabled")
	res, err := kit.Build(kit.Request{
		PayloadPath: msiPath, PackDir: packDir,
		ServerBaseURL: "https://updates.example-host.net", OutDir: enabledDir, JSDropper: true,
	})
	if err != nil {
		t.Fatalf("enabled custom .js installer build: %v", err)
	}
	keptInstaller, err := os.ReadFile(filepath.Join(enabledDir, "site", "Raw.js"))
	if err != nil {
		t.Fatal(err)
	}
	if string(keptInstaller) != string(legacyInstaller) {
		t.Error("enabled build overwrote the legacy .js Persona installer")
	}
	if _, err := os.Stat(filepath.Join(enabledDir, "site", "Raw-dropper.js")); err != nil {
		t.Errorf("collision-free JS Dropper Raw-dropper.js missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(enabledDir, "site", "RawContinue.html")); err != nil {
		t.Errorf("installer-stem-derived Continue page RawContinue.html missing: %v", err)
	}
	if !reflect.DeepEqual(res.ServerFiles, []string{"index.html", "Raw.js", "Raw.msi", "Raw.ico", "Raw-dropper.js", "RawContinue.html"}) {
		t.Errorf("collision ServerFiles = %v, want legacy list plus Raw-dropper.js and RawContinue.html", res.ServerFiles)
	}
}

// dropperEnvelope is the artifact-level envelope contract: a minimal
// plaintext launcher carries this AES-256-CBC envelope with an embedded key
// and IV; ciphertext decrypts directly to the Encrypted copy of the Payload.
type dropperEnvelope struct {
	Cipher            string `json:"cipher"`
	Key               string `json:"key"`
	IV                string `json:"iv"`
	SHA256            string `json:"sha256"`
	Bytes             int    `json:"bytes"`
	Ciphertext        string `json:"ciphertext"`
	InstallCiphertext string `json:"installCiphertext"`
}

// readDropperEnvelope extracts and parses the generated JS artifact's
// envelope so tests can decode it independently of the Builder's JS logic.
func readDropperEnvelope(t *testing.T, jsPath string) dropperEnvelope {
	t.Helper()
	raw, err := os.ReadFile(jsPath)
	if err != nil {
		t.Fatalf("reading JS Dropper: %v", err)
	}
	text := string(raw)
	const marker = "var DROPPER_ENVELOPE = "
	start := strings.Index(text, marker)
	if start < 0 {
		t.Fatalf("JS Dropper has no envelope marker: %q", text[:min(len(text), 200)])
	}
	start += len(marker)
	end := strings.Index(text[start:], ";")
	if end < 0 {
		t.Fatalf("JS Dropper envelope has no terminator")
	}
	var env dropperEnvelope
	if err := json.Unmarshal([]byte(text[start:start+end]), &env); err != nil {
		t.Fatalf("JS Dropper envelope is not valid JSON: %v", err)
	}
	return env
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// decryptAESCBC independently decodes AES-256-CBC + PKCS#7 envelope tokens,
// failing the test on malformed key/IV/ciphertext/padding.
func decryptAESCBC(t *testing.T, keyHex, ivHex, ciphertextBase64 string) []byte {
	t.Helper()
	plain, err := decryptAESCBCBytes(keyHex, ivHex, ciphertextBase64)
	if err != nil {
		t.Fatalf("independent AES-256-CBC decode: %v", err)
	}
	return plain
}

// decryptAESCBCBytes is the shared independent decoder: key/IV supplied as
// lowercase hex in the envelope; ciphertext as base64.
func decryptAESCBCBytes(keyHex, ivHex, ciphertextBase64 string) ([]byte, error) {
	key, err := hex.DecodeString(keyHex)
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("envelope key is not 32-byte hex: %v", err)
	}
	iv, err := hex.DecodeString(ivHex)
	if err != nil || len(iv) != 16 {
		return nil, fmt.Errorf("envelope IV is not 16-byte hex: %v", err)
	}
	ct, err := base64.StdEncoding.DecodeString(ciphertextBase64)
	if err != nil {
		return nil, fmt.Errorf("envelope ciphertext is not base64: %v", err)
	}
	if len(ct) == 0 || len(ct)%16 != 0 {
		return nil, fmt.Errorf("ciphertext length %d is not a positive multiple of AES block size", len(ct))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("AES-256 key rejected: %v", err)
	}
	plain := make([]byte, len(ct))
	var prev []byte = iv
	for off := 0; off < len(ct); off += aes.BlockSize {
		block.Decrypt(plain[off:off+aes.BlockSize], ct[off:off+aes.BlockSize])
		for i := 0; i < aes.BlockSize; i++ {
			plain[off+i] ^= prev[i]
		}
		prev = ct[off : off+aes.BlockSize]
	}
	// PKCS#7 unpadding.
	pad := int(plain[len(plain)-1])
	if pad < 1 || pad > aes.BlockSize {
		return nil, fmt.Errorf("invalid PKCS#7 padding length %d", pad)
	}
	for i := len(plain) - pad; i < len(plain); i++ {
		if plain[i] != byte(pad) {
			return nil, fmt.Errorf("invalid PKCS#7 padding byte at %d", i)
		}
	}
	return plain[:len(plain)-pad], nil
}

// Enabled standalone JS Dropper contract: minimal plaintext launcher plus an
// AES-256-CBC envelope with embedded key/IV. Everything sensitive — payload
// bytes and install command — is ciphertext; independent decode yields the
// byte-identical pinned Payload bytes and the pinned SHA-256 truth.
func TestJSDropperEncryptionAndHashContract(t *testing.T) {
	msiPath, contents := fakeMSI(t)
	outDir := filepath.Join(t.TempDir(), "kit")

	res, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
		JSDropper:     true,
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	jsPath := filepath.Join(outDir, "site", "AdobeAcrobatUpdate.js")
	raw, err := os.ReadFile(jsPath)
	if err != nil {
		t.Fatal(err)
	}
	js := string(raw)

	// The envelope declares AES-256-CBC with embedded key/IV.
	env := readDropperEnvelope(t, jsPath)
	if env.Cipher != "AES-256-CBC" {
		t.Errorf("envelope cipher = %q, want AES-256-CBC", env.Cipher)
	}
	if len(env.Key) != 64 || len(env.IV) != 32 {
		t.Errorf("envelope key/IV lengths = %d/%d, want 64/32 hex", len(env.Key), len(env.IV))
	}

	// Plaintext launcher exists and contains the decrypt/hash gate but no
	// contiguous MSI bytes.
	if !strings.Contains(js, "DROPPER_ENVELOPE") || !strings.Contains(js, "WScript.Quit") {
		t.Error("JS Dropper lacks a minimal WSH launcher")
	}
	if !strings.Contains(strings.ToLower(js), "sha-256") && !strings.Contains(strings.ToLower(js), "sha256") {
		t.Error("JS Dropper launcher does not name the SHA-256 hash gate")
	}
	if strings.Contains(js, string(contents)) {
		t.Error("JS Dropper exposes contiguous plaintext Payload bytes")
	}

	// Decrypt, byte-count, SHA-256, and command-decrypt gates all abort before
	// any temporary MSI is written or shell.Run launches an install.
	writeIdx := strings.Index(js, "writeBytes(tempPath, payload);")
	runIdx := strings.Index(js, "exitCode = shell.Run(command, 0, true);")
	if writeIdx < 0 || runIdx < 0 {
		t.Fatal("JS Dropper launcher lacks temp write / install launch")
	}
	for _, gate := range []string{
		"if (payload === null) abort();",
		"if (payload.length !== E.bytes) abort();",
		"if (sha256hex(payload) !== String(E.sha256).toLowerCase()) abort();",
		"if (commandBytes === null) abort();",
	} {
		idx := strings.Index(js, gate)
		if idx < 0 {
			t.Errorf("JS Dropper launcher lacks gate %q", gate)
		} else if idx > writeIdx || idx > runIdx {
			t.Errorf("gate %q runs after temp write/install launch (%d > write %d / run %d)", gate, idx, writeIdx, runIdx)
		}
	}

	// Independent artifact-level decode produces byte-identical pinned
	// Payload bytes and matches the pinned SHA-256.
	decoded := decryptAESCBC(t, env.Key, env.IV, env.Ciphertext)
	if string(decoded) != string(contents) {
		t.Errorf("decoded Payload bytes differ from pinned Payload (%d vs %d bytes)", len(decoded), len(contents))
	}
	if env.Bytes != len(contents) {
		t.Errorf("envelope byte count = %d, want %d", env.Bytes, len(contents))
	}
	wantHash := hexOf(contents)
	if env.SHA256 != wantHash {
		t.Errorf("envelope SHA-256 = %q, want pinned %q", env.SHA256, wantHash)
	}
	if res.PayloadSHA256 != wantHash {
		t.Errorf("Result SHA-256 = %q, want pinned %q", res.PayloadSHA256, wantHash)
	}

	cmd := string(decryptAESCBC(t, env.Key, env.IV, env.InstallCiphertext))
	if !strings.Contains(cmd, "msiexec") || !strings.Contains(cmd, "/quiet") || !strings.Contains(cmd, "/norestart") {
		t.Errorf("decrypted install command is not a silent msiexec install: %q", cmd)
	}
	if !strings.Contains(cmd, "-Verb RunAs") {
		t.Errorf("decrypted install command does not request UAC consent: %q", cmd)
	}
	if strings.Contains(strings.ToLower(cmd), "curl.exe") {
		t.Errorf("standalone JS install command fetches at runtime: %q", cmd)
	}

	// Tampered ciphertext fails before launch (independent decode no longer
	// reproduces the pinned bytes / valid padding).
	tampered := mutateBase64(env.Ciphertext)
	if tampered == env.Ciphertext {
		t.Fatal("test tampering did not change ciphertext")
	}
	if _, err := decodeStrict(env.Key, env.IV, tampered, env.SHA256); err == nil {
		t.Error("tampered ciphertext decoded successfully; decryption gate did not fail")
	}

	// Mismatched expected hash fails the hash gate even with intact ciphertext
	// and valid padding: decodeStrict must invoke the SHA-256 gate and reject.
	const zeroHash = "0000000000000000000000000000000000000000000000000000000000000000"
	if _, err := decodeStrict(env.Key, env.IV, env.Ciphertext, zeroHash); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("mismatched expected SHA-256 was not rejected by the hash gate: %v", err)
	}
}

// mutateBase64 flips one byte in the ciphertext so decoding still yields
// padded-looking blocks but the plaintext changes and breaks PKCS#7/hash.
func mutateBase64(b64 string) string {
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(data) == 0 {
		return b64
	}
	data[0] ^= 0xff
	return base64.StdEncoding.EncodeToString(data)
}

// decodeStrict mirrors the launcher's decrypt gate: shared AES-256-CBC
// decrypt/unpad then SHA-256 verification against the expected hash.
func decodeStrict(keyHex, ivHex, ciphertextBase64, expectedSHA string) ([]byte, error) {
	plain, err := decryptAESCBCBytes(keyHex, ivHex, ciphertextBase64)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(plain)
	if hex.EncodeToString(sum[:]) != strings.ToLower(expectedSHA) {
		return nil, fmt.Errorf("SHA-256 mismatch")
	}
	return plain, nil
}

// treeFiles returns the Kit's relative file list, sorted, directories omitted.
func treeFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	}); err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	sort.Strings(files)
	return files
}
