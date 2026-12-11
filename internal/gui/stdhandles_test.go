package gui

import "testing"

// Pin the two's-complement arithmetic: a wrong XOR (e.g. ^uintptr(9) for
// -10) would silently ask GetStdHandle about the wrong handle number. The
// DWORD view is what Windows receives, so assert on the truncated value.
func TestStdOutputHandleIsMinusEleven(t *testing.T) {
	h := stdOutputHandle
	if got := uint32(h); got != 0xFFFFFFF5 { // (DWORD)-11
		t.Errorf("stdOutputHandle as DWORD = %#x, want 0xFFFFFFF5 ((DWORD)-11)", got)
	}
}

func TestInvalidHandleValueIsMinusOne(t *testing.T) {
	h := invalidHandleVals
	if got := uint32(h); got != 0xFFFFFFFF { // (DWORD)-1
		t.Errorf("invalidHandleVals as DWORD = %#x, want 0xFFFFFFFF (INVALID_HANDLE_VALUE)", got)
	}
}
