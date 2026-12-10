// Command hello is the harness's known-unknown control: a fresh, unsigned
// build that must trip SmartScreen on first run. If it does NOT warn, the VM
// environment is broken (stale reputation, tampered SmartScreen settings) and
// every other "no warning" result from this run is untrustworthy.
package main

import "fmt"

func main() {
	fmt.Println("hello: fresh build, expect a SmartScreen warning")
}
