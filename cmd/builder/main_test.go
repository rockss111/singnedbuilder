package main

import (
	"bytes"
	"strings"
	"testing"
)

// The spike's acceptance bar is behavioral: the produced exe must run on a
// clean Windows machine with no prerequisites and identify itself. This test
// pins that observable behavior; the CI job runs the real exe on a Windows
// runner and asserts the same output.
func TestRunIdentifiesTheBuilder(t *testing.T) {
	var out bytes.Buffer
	code := run(&out)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	got := out.String()
	if !strings.Contains(got, "builder") {
		t.Errorf("output %q does not mention builder", got)
	}
	if !strings.Contains(got, version) {
		t.Errorf("output %q does not contain version %q", got, version)
	}
}
