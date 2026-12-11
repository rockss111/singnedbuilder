package gui

// DPI-scaling math for the per-monitor-v2 layout (issue #10, ADR-0006).
// This file carries no build tags on purpose: the arithmetic is pure, so
// TestDPIExtentScaling pins it in ordinary `go test` runs even though the
// only caller — the window glue in run_windows.go — exists on Windows.
// Same reasoning as winstructs.go: keep platform-independent facts visible
// to tests on every host.

// baseDpi is the design DPI: every layout coordinate in createControls and
// the 1004x520 client area are expressed at 96 DPI and scaled from there.
const baseDpi = 96

// scaleExtent converts a length or coordinate given in 96-DPI design units
// into device pixels for a display at dpi. Integer division floors, which
// is the safe direction here: a control comes out at most one pixel short
// of its exact scaled size rather than overlapping its neighbor.
func scaleExtent(designLength, dpi int) int {
	return designLength * dpi / baseDpi
}

// rescaleExtent converts a length or coordinate currently expressed at
// fromDpi device pixels into toDpi device pixels (moving between monitors
// of different DPI). Same floor-rounding rationale as scaleExtent.
func rescaleExtent(length, fromDpi, toDpi int) int {
	return length * toDpi / fromDpi
}
