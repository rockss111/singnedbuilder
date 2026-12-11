package kit

// Payload pinning (issue #6, ADR-0003): the Payload is fetched at most once
// per pin and stored byte-exact in a persistent store; every build ships
// those stored bytes. Republishing after tenant configuration changes is an
// explicit Operator step (Republish), never automated away — automation
// would recreate the hash-churn problem ADR-0003 exists to kill.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// pinRecord is the store's metadata for the pinned Payload: what it is, when
// it was pinned, and where it came from. The hash is the Payload's identity —
// it is verified at pin time and again at every subsequent build.
type pinRecord struct {
	SHA256    string    `json:"sha256"`
	SizeBytes int64     `json:"sizeBytes"`
	PinnedAt  time.Time `json:"pinnedAt"`
	SourceURL string    `json:"sourceURL,omitempty"`
}

// pinnedPayload is what a resolved Payload source yields: the store's bytes,
// their verified hash, and when they were pinned.
type pinnedPayload struct {
	data     []byte
	sha256   string
	pinnedAt time.Time // zero when the source was a local file (no pin)
}

// resolvePayload produces the exact Payload bytes for this build. With
// PayloadPath it reads the local file (validating MSI shape). With PayloadURL
// it pins through the persistent store in StoreDir: fetch once, store
// byte-exact, and reuse on every later build with hash verification — unless
// req.Republish explicitly requests a re-pin.
func resolvePayload(req Request) (*pinnedPayload, error) {
	if req.PayloadPath != "" && req.PayloadURL != "" {
		return nil, fmt.Errorf("use exactly one of PayloadPath and PayloadURL, not both")
	}
	switch {
	case req.PayloadURL != "":
		return resolveFromStore(req)
	case req.PayloadPath != "":
		if req.Republish {
			return nil, fmt.Errorf("Republish applies to PayloadURL builds only: the store pins URL-sourced payloads")
		}
		return readLocalPayload(req.PayloadPath)
	default:
		return nil, fmt.Errorf("PayloadPath or PayloadURL is required")
	}
}

func resolveFromStore(req Request) (*pinnedPayload, error) {
	if req.StoreDir == "" {
		return nil, fmt.Errorf("PayloadURL requires StoreDir (the persistent payload store)")
	}
	rec, err := loadPin(req.StoreDir)
	if err == nil && !req.Republish {
		// Reuse: no refetch. Verify the stored bytes still match the pin.
		data, readErr := os.ReadFile(filepath.Join(req.StoreDir, storePayloadName))
		if readErr != nil {
			return nil, fmt.Errorf("reading pinned payload from store: %w", readErr)
		}
		gotHex := hashBytes(data)
		if gotHex != rec.SHA256 {
			return nil, fmt.Errorf("pinned payload in %s drifted: stored bytes hash to %s but the pin records %s — restore the pinned file or run a republish", req.StoreDir, gotHex, rec.SHA256)
		}
		return &pinnedPayload{data: data, sha256: rec.SHA256, pinnedAt: rec.PinnedAt}, nil
	}
	// Pin (or republish). A missing record is a new store; a corrupt one
	// never blocks a republish — that is the store's repair path, and the
	// re-pin replaces the record.
	if err != nil && !req.Republish && !os.IsNotExist(err) {
		return nil, err
	}

	// Pin (or republish): fetch once and store byte-exact.
	data, err := fetchPayload(req.PayloadURL)
	if err != nil {
		return nil, err
	}
	rec = pinRecord{
		SHA256:    hashBytes(data),
		SizeBytes: int64(len(data)),
		PinnedAt:  time.Now().UTC(),
		SourceURL: req.PayloadURL,
	}
	if err := writePin(req.StoreDir, data, rec); err != nil {
		return nil, err
	}
	return &pinnedPayload{data: data, sha256: rec.SHA256, pinnedAt: rec.PinnedAt}, nil
}

const storePayloadName = "payload.msi"

const storePinName = "pin.json"

func loadPin(storeDir string) (pinRecord, error) {
	var rec pinRecord
	raw, err := os.ReadFile(filepath.Join(storeDir, storePinName))
	if err != nil {
		return rec, err
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		return rec, fmt.Errorf("store pin record in %s is corrupt: %w", storeDir, err)
	}
	return rec, nil
}

// writePin stores the payload and its record atomically enough for a local
// tool: payload first, then the record that attests to it.
func writePin(storeDir string, data []byte, rec pinRecord) error {
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		return fmt.Errorf("creating payload store: %w", err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, storePayloadName), data, 0o644); err != nil {
		return fmt.Errorf("writing pinned payload: %w", err)
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding pin record: %w", err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, storePinName), append(raw, '\n'), 0o644); err != nil {
		return fmt.Errorf("writing pin record: %w", err)
	}
	return nil
}

// payloadFetchTimeout bounds a pin fetch so a hung server fails the build
// instead of hanging it.
const payloadFetchTimeout = 60 * time.Second

var payloadHTTPClient = &http.Client{Timeout: payloadFetchTimeout}

// fetchPayload downloads the URL once and validates it is MSI-shaped at pin
// time (user stories 1 and 3): a non-MSI or unreachable source fails here,
// before any Kit is promised.
func fetchPayload(rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("%q is not a fetchable URL (http/https required)", rawURL)
	}
	resp, err := payloadHTTPClient.Get(rawURL)
	if err != nil {
		return nil, fmt.Errorf("fetching payload from %s: %w", rawURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching payload from %s: server returned %s", rawURL, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading payload from %s: %w", rawURL, err)
	}
	if err := validateMSI(rawURL, data); err != nil {
		return nil, err
	}
	return data, nil
}

// validateMSI checks the OLE compound-file shape at pin time (user story 3),
// naming the source so the Operator knows which input to fix.
func validateMSI(source string, data []byte) error {
	if len(data) < 8 || !isMSI(data[:8]) {
		return fmt.Errorf("%s is not a valid MSI (missing OLE compound-file header)", source)
	}
	return nil
}

func readLocalPayload(path string) (*pinnedPayload, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("opening payload source: %w", err)
	}
	if err := validateMSI(filepath.Base(path), data); err != nil {
		return nil, err
	}
	return &pinnedPayload{data: data, sha256: hashBytes(data)}, nil
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
