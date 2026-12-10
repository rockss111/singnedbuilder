// Command stub is a throwaway candidate Persona-installer artifact, used only
// to observe how Defender heuristics treat an unsigned "installer-like" exe:
// it prints progress-style lines and exits without installing anything. It is
// a test asset, not shipping code — the real Persona installer format is
// chosen by the harness-driven experiment (spec #1) after these observations.
package main

import (
	"fmt"
	"time"
)

func main() {
	fmt.Println("Setup is getting things ready...")
	time.Sleep(500 * time.Millisecond)
	fmt.Println("Installing components... done.")
	fmt.Println("stub: candidate persona-installer artifact, no real work performed")
}
