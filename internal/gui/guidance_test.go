package gui

import (
	"strings"
	"testing"
)

// The Builder is itself an unsigned GUI exe (ADR-0004), so its own first run
// on a fresh machine may draw the SmartScreen prompt. The guidance must be
// present in the GUI and say what to do — "Run anyway", once per machine —
// so the warning is not mistaken for a broken tool (user story 34).
func TestFirstRunGuidanceCoversTheBuilderItsOwnWarning(t *testing.T) {
	g := firstRunGuidance()
	for _, want := range []string{
		"SmartScreen",
		"Windows protected your PC",
		"More info",
		"Run anyway",
		"once per machine",
	} {
		if !strings.Contains(g, want) {
			t.Errorf("first-run guidance does not mention %q:\n%s", want, g)
		}
	}
	// It must be scoped to the Builder itself, not to the Kit's targets.
	if !strings.Contains(g, "Builder") {
		t.Errorf("first-run guidance does not say it is about the Builder:\n%s", g)
	}
}
