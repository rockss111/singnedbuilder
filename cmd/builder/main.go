// Command builder assembles delivery Kits (spec #1). The headless entry is
// the only automated test seam: internal/kit.Build is verified at file level,
// and this CLI is a thin shell over it, as is the GUI (ADR-0006).
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rockss111/singnedbuilder/internal/gui"
	"github.com/rockss111/singnedbuilder/internal/kit"
	"github.com/rockss111/singnedbuilder/internal/persona"
)

// version identifies this build; CI's smoke-run asserts it executed the
// binary we just built.
const version = "0.2.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

// run dispatches subcommands and returns the process exit code. Kept
// separate from main so tests observe behavior, not process plumbing.
func run(args []string, out io.Writer) int {
	if len(args) == 0 {
		// Issue #11 (GUI-first): a bare double-click of builder.exe has no
		// console to print usage to, so it opens the GUI instead. Terminal and
		// piped invocations (CI's smoke-run) keep the usage output pinned by
		// TestRunIdentifiesTheBuilder.
		if gui.DetachedLaunch() {
			return cmdGUI(nil, out)
		}
		fmt.Fprintf(out, "builder %s: no operation given\n", version)
		fmt.Fprint(out, usageText())
		return 0
	}
	switch args[0] {
	case "build":
		return runBuild(args[1:], out)
	case "gui":
		return cmdGUI(args[1:], out)
	default:
		fmt.Fprintf(out, "builder %s: unknown operation %q\n", version, args[0])
		fmt.Fprint(out, usageText())
		return 2
	}
}

// usageText builds the help from the packs that actually ship, so the
// built-in list can never drift from the embedded pack directory.
func usageText() string {
	return fmt.Sprintf(`usage:
  builder gui [-selftest]   open the Builder window (Windows; ADR-0006)
  builder build -payload <local MSI> (-persona <name> | -pack-dir <dir>) -server-url <URL> -out <dir> [-tenant <string>]... [-js-dropper]
  builder build -payload-url <URL> -store <dir> (-persona <name> | -pack-dir <dir>) -server-url <URL> -out <dir> [-republish] [-js-dropper]

Assembles a complete Kit (Decoy page, Install command, Persona installer,
pinned Payload, hash manifest, Lure messages, submission steps) into <dir>.

Built-in personas: %s

-payload-url fetches the Payload once and pins it into the persistent store
at -store; later builds reuse those exact bytes with hash verification
(see docs/pinning.md). -republish is the explicit re-pin step after a tenant
configuration change — never run it automatically.

-pack-dir points at an Operator-supplied pack directory instead of a
built-in (see docs/persona-packs.md). -tenant may be repeated for each
string that must stay out of Target-visible text (e.g., the tenant host).
-js-dropper opts into the hosted standalone encrypted JS Dropper, its hosted
Continue ClickFix page, and Operator-facing webpage/email button snippets
(default off; existing click-fix artifacts stay unchanged).
`, strings.Join(persona.BuiltIns(), ", "))
}

// cmdGUI launches the Builder GUI (issue #7, ADR-0006). The window is a thin
// shell over the Kit assembly boundary; on platforms without the native
// window, gui.Run points the Operator at the headless entry. -selftest is
// CI's smoke run: it exercises the GUI stack and exits without pixel checks.
func cmdGUI(args []string, out io.Writer) int {
	selfTest := false
	for _, a := range args {
		switch a {
		case "-selftest":
			selfTest = true
		default:
			fmt.Fprintf(out, "gui: unknown flag %q\n", a)
			return 2
		}
	}
	if selfTest {
		if err := gui.SelfTest(); err != nil {
			fmt.Fprintf(out, "builder: GUI self-test failed: %v\n", err)
			return 1
		}
		fmt.Fprintln(out, "builder: GUI self-test passed")
		return 0
	}
	if err := gui.Run(); err != nil {
		fmt.Fprintf(out, "builder: %v\n", err)
		return 1
	}
	return 0
}

type buildFlags struct {
	payload    string
	payloadURL string
	store      string
	republish  bool
	jsDropper  bool
	persona    string
	packDir    string
	serverURL  string
	out        string
	tenants    tenantList
}

type tenantList []string

func (t *tenantList) String() string     { return strings.Join(*t, ",") }
func (t *tenantList) Set(v string) error { *t = append(*t, v); return nil }

func runBuild(args []string, out io.Writer) int {
	var f buildFlags
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.StringVar(&f.payload, "payload", "", "local Payload MSI to pin")
	fs.StringVar(&f.payloadURL, "payload-url", "", "URL to fetch the Payload from (pinned into -store on first use)")
	fs.StringVar(&f.store, "store", "", "persistent payload store directory (required with -payload-url)")
	fs.BoolVar(&f.republish, "republish", false, "force a re-pin from the source (explicit republish step after tenant changes)")
	fs.BoolVar(&f.jsDropper, "js-dropper", false, "generate the opt-in hosted standalone encrypted JS Dropper, hosted Continue page, and Operator button snippets")
	fs.StringVar(&f.persona, "persona", "", "Persona pack name (built-in: "+strings.Join(persona.BuiltIns(), ", ")+")")
	fs.StringVar(&f.packDir, "pack-dir", "", "Operator-supplied pack directory (instead of -persona)")
	fs.StringVar(&f.serverURL, "server-url", "", "base URL the Kit will be hosted at")
	fs.StringVar(&f.out, "out", "", "Kit output directory")
	fs.Var(&f.tenants, "tenant", "string that must not appear in Target-visible text (repeatable)")
	fs.SetOutput(out)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(out, "builder build: unexpected arguments %v\n", fs.Args())
		return 2
	}
	if f.persona != "" && f.packDir != "" {
		fmt.Fprintln(out, "builder build: use either -persona or -pack-dir, not both")
		return 2
	}

	res, err := kit.Build(kit.Request{
		PayloadPath:   f.payload,
		PayloadURL:    f.payloadURL,
		StoreDir:      f.store,
		Republish:     f.republish,
		Persona:       f.persona,
		PackDir:       f.packDir,
		ServerBaseURL: f.serverURL,
		OutDir:        f.out,
		TenantStrings: f.tenants,
		JSDropper:     f.jsDropper,
	})
	if err != nil {
		fmt.Fprintf(out, "build failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "builder %s: Kit assembled in %s\n", version, res.KitDir)
	if !res.PinnedAt.IsZero() {
		fmt.Fprintf(out, "pinned payload SHA-256 %s (pinned %s at store %s)\n",
			res.PayloadSHA256, res.PinnedAt.Format(time.RFC3339), f.store)
	} else {
		fmt.Fprintf(out, "payload SHA-256 %s\n", res.PayloadSHA256)
	}
	if !res.PinnedAt.IsZero() {
		fmt.Fprintln(out, "submit the pinned hash to Microsoft Security Intelligence once per pin:")
	} else {
		fmt.Fprintln(out, "submit this Kit's payload hash to Microsoft Security Intelligence:")
	}
	fmt.Fprintf(out, "  see %s\n", filepath.Join(res.KitDir, "microsoft-submission.txt"))
	fmt.Fprintln(out, "upload these files to the web host:")
	for _, name := range res.ServerFiles {
		fmt.Fprintf(out, "  site/%s\n", name)
	}
	if len(res.OperatorFiles) > 0 {
		fmt.Fprintln(out, "Operator artifacts (not hosted server files; paste into webpage or email):")
		for _, name := range res.OperatorFiles {
			fmt.Fprintf(out, "  %s\n", name)
		}
	}
	return 0
}
