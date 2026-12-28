package kit

import (
	"strings"
	"testing"
)

// The forbidden-string scan exemption blanks both ciphertext token values—
// even if forbidden text somehow appears inside them—while keeping plaintext
// launcher and envelope metadata bytes for scanning (ADR-0007).
func TestStripDropperCiphertextTokens(t *testing.T) {
	const inCipherToken = "TENANT-INSIDE-PAYLOAD-CIPHERTEXT"
	const inCommandToken = "TENANT-INSIDE-COMMAND-CIPHERTEXT"
	const plaintextLeak = "TENANT-IN-PLAINTEXT-LAUNCHER"
	sample := `var DROPPER_ENVELOPE = {
  "cipher": "AES-256-CBC",
  "key": "embedded-key-is-scanned",
  "iv": "embedded-iv-is-scanned",
  "sha256": "expected-hash-is-scanned",
  "bytes": 123,
  "ciphertext": "` + inCipherToken + `",
  "installCiphertext": "` + inCommandToken + `"
};
var launcherLiteral = "` + plaintextLeak + `";`

	stripped := stripDropperCiphertextTokens(sample)
	if strings.Contains(stripped, inCipherToken) {
		t.Error("payload ciphertext token value was left in scan text")
	}
	if strings.Contains(stripped, inCommandToken) {
		t.Error("install ciphertext token value was left in scan text")
	}
	if !strings.Contains(stripped, plaintextLeak) {
		t.Error("plaintext launcher bytes were stripped from scan text")
	}
	for _, kept := range []string{`"cipher": "AES-256-CBC"`, `"key": "embedded-key-is-scanned"`, `"sha256": "expected-hash-is-scanned"`} {
		if !strings.Contains(stripped, kept) {
			t.Errorf("scan text lost non-ciphertext metadata %q", kept)
		}
	}
}
