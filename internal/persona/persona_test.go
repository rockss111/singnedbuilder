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

// The spec (issue #1, story 4; issue #5) ships exactly these four built-ins.
// Coverage tests derive from BuiltIns() so everything embedded is validated;
// this pin keeps the advertised set an explicit product decision — adding a
// fifth pack must update this list on purpose.
func TestBuiltInsPinTheFourSpecBuiltins(t *testing.T) {
	got := persona.BuiltIns()
	want := []string{"adobe", "o365", "onedrive", "zoom"}
	if len(got) != len(want) {
		t.Fatalf("BuiltIns() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("BuiltIns()[%d] = %q, want %q", i, got[i], want[i])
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
