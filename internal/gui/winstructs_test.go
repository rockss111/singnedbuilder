package gui

import (
	"testing"
	"unsafe"
)

// TestWinStructSizes pins each hand-laid-out Win32 struct to the size its C
// header implies on 64-bit Windows. The expected values are derived
// field-by-field from the headers named in the structs' doc comments, not
// measured from this code -- measuring would let a truncated tail or a wrong
// struct variant pass unnoticed, which is exactly the drift this test exists
// to catch. On 32-bit hosts the layouts genuinely differ, so the check skips
// rather than blesses numbers that do not apply.
func TestWinStructSizes(t *testing.T) {
	if bits := unsafe.Sizeof(uintptr(0)) * 8; bits != 64 {
		t.Skipf("expected sizes are 64-bit Windows layouts; host pointers are %d-bit", bits)
	}
	for _, tt := range []struct {
		header string
		got    uintptr
		want   uintptr
	}{
		{"WNDCLASSEXW", unsafe.Sizeof(wndclassEx{}), 80},
		{"MSG", unsafe.Sizeof(msg{}), 48},
		{"OPENFILENAMEW", unsafe.Sizeof(openFileName{}), 152},
		{"BROWSEINFOW", unsafe.Sizeof(browseInfo{}), 64},
		{"RECT", unsafe.Sizeof(rect{}), 16},
	} {
		if tt.got != tt.want {
			t.Errorf("%s size = %d bytes, header layout says %d", tt.header, tt.got, tt.want)
		}
	}
	// MSG's total size cannot see lPrivate: without the field, trailing
	// padding still makes the struct 48 bytes. Its offset can -- and if the
	// field is ever dropped, this file stops compiling, which is the catch.
	var m msg
	if off := unsafe.Offsetof(m.lPrivate); off != 44 {
		t.Errorf("msg.lPrivate offset = %d, header layout says 44", off)
	}
}
