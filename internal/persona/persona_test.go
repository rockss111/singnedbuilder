package persona_test

import (
	"strings"
	"testing"

	"github.com/rockss111/singnedbuilder/internal/persona"
)

// The Adobe pack must load and be complete: it is the Persona the tracer
// bullet (#4) is specified against.
func TestAdobePackLoads(t *testing.T) {
	p, err := persona.Load("adobe")
	if err != nil {
		t.Fatalf("Load(adobe): %v", err)
	}
	if p.DisplayName == "" || p.PayloadFile == "" || p.InstallerFile == "" {
		t.Errorf("adobe pack is missing core identity fields: %+v", p)
	}
	for _, style := range []string{"setup-completion", "verify-to-continue"} {
		if p.Lures[style] == "" {
			t.Errorf("adobe pack lacks the %q lure template", style)
		}
	}
}

func TestUnknownPersonaIsAnError(t *testing.T) {
	_, err := persona.Load("acme")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("Load(acme) error = %v, want a clear not-found", err)
	}
}

// Malformed packs are validated as boundary inputs and rejected with clear
// errors (spec #1, Testing Decisions).
func TestMalformedPackIsRejected(t *testing.T) {
	p := persona.Pack{Name: "x"} // missing displayName, file names, texts, lures
	if err := p.Validate(); err == nil {
		t.Fatal("Validate accepted an empty pack")
	} else {
		t.Logf("rejected with: %v", err)
	}
}
