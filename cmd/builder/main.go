// Command builder is the spike binary for issue #2: a minimal Windows exe
// proving this repo can produce a prerequisite-free .exe from Linux/CI.
// The real Builder GUI grows on top of this entry point.
package main

import (
	"fmt"
	"io"
	"os"
)

// version is the spike build's identity, printed so the CI smoke-run can
// assert it executed the binary we just built.
const version = "0.0.1-spike"

func main() {
	os.Exit(run(os.Stdout))
}

// run prints the Builder's identity and returns its exit code. Kept separate
// from main so tests observe behavior, not the process plumbing.
func run(out io.Writer) int {
	fmt.Fprintf(out, "builder %s: toolchain spike ok\n", version)
	return 0
}
