package gui

// Guidance texts shown in the GUI. These are static Operator-facing strings:
// they explain things about running the Builder itself, which the Kit
// boundary knows nothing about, so they live here rather than in internal/kit.

// firstRunGuidance covers the Builder's own first-run SmartScreen prompt
// (ADR-0004): an unsigned GUI exe has a worse first-run reputation profile
// than a CLI script, and the operator resolves it once per machine. Without
// this note the warning reads as a broken tool (user story 34).
func firstRunGuidance() string {
	return "First run of the Builder itself: Windows may show \"Windows protected " +
		"your PC\" (SmartScreen) because this Builder is unsigned. That prompt is " +
		"expected, not a broken tool: click \"More info\", then \"Run anyway\". " +
		"You only need to do this once per machine."
}
