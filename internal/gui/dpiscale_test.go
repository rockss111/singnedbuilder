package gui

import "testing"

// Issue #10: with PerMonitorV2 declared in the manifest, Windows no longer
// bitmap-stretches the window, so the app scales its own layout. These are
// the arithmetic rules that scaling runs on; the window glue itself is
// covered only by the CI self-test (ADR-0006), so the math gets pinned here.

func TestDPIExtentScaling(t *testing.T) {
	tests := []struct {
		name         string
		designLength int
		dpi          int
		want         int // scaleExtent(designLength, dpi)
	}{
		{"96 DPI is identity", 1004, 96, 1004},
		{"125 percent", 800, 120, 1000},
		{"150 percent", 1004, 144, 1506}, // 1506 exactly: 1004*144/96
		{"200 percent", 520, 192, 1040},
		{"floors toward the smaller extent", 101, 144, 151}, // exact 151.5
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := scaleExtent(tt.designLength, tt.dpi); got != tt.want {
				t.Errorf("scaleExtent(%d, %d) = %d, want %d", tt.designLength, tt.dpi, got, tt.want)
			}
		})
	}
}

func TestDPIMonitorRescaling(t *testing.T) {
	tests := []struct {
		name    string
		length  int
		fromDpi int
		toDpi   int
		want    int // rescaleExtent(length, fromDpi, toDpi)
	}{
		{"same DPI is identity", 300, 144, 144, 300},
		{"96 to 192 doubles", 300, 96, 192, 600},
		{"192 to 96 halves", 600, 192, 96, 300},
		{"96 to 144 is 1.5x", 100, 96, 144, 150},
		{"floors toward the smaller extent", 101, 96, 144, 151}, // exact 151.5
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rescaleExtent(tt.length, tt.fromDpi, tt.toDpi); got != tt.want {
				t.Errorf("rescaleExtent(%d, %d, %d) = %d, want %d", tt.length, tt.fromDpi, tt.toDpi, got, tt.want)
			}
		})
	}
}
