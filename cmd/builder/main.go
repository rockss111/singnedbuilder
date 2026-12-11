// Command builder assembles delivery Kits (spec #1). The headless entry is
// the only automated test seam: internal/kit.Build is verified at file level,
// and this CLI is a thin shell over it that the future GUI will also call.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/rockss111/singnedbuilder/internal/kit"
	"github.com/rockss111/singnedbuilder/internal/persona"
)

// version identifies this build; CI's smoke-run asserts it executed the
// binary we just built.
const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

// run dispatches subcommands and returns the process exit code. Kept
// separate from main so tests observe behavior, not process plumbing.
func run(args []string, out io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintf(out, "builder %s: no operation given\n", version)
		fmt.Fprint(out, usageText())
		return 0
	}
	switch args[0] {
	case "build":
		return runBuild(args[1:], out)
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
  builder build -payload <local MSI> (-persona <name> | -pack-dir <dir>) -server-url <URL> -out <dir> [-tenant <string>]...

Assembles a complete Kit (Decoy page, Install command, Persona installer,
pinned Payload, hash manifest, Lure messages) into <dir>.

Built-in personas: %s

-pack-dir points at an Operator-supplied pack directory instead of a
built-in (see docs/persona-packs.md). -tenant may be repeated for each
string that must stay out of Target-visible text (e.g., the tenant host).
`, strings.Join(persona.BuiltIns(), ", "))
}

type buildFlags struct {
	payload   string
	persona   string
	packDir   string
	serverURL string
	out       string
	tenants   tenantList
}

type tenantList []string

func (t *tenantList) String() string     { return strings.Join(*t, ",") }
func (t *tenantList) Set(v string) error { *t = append(*t, v); return nil }

func runBuild(args []string, out io.Writer) int {
	var f buildFlags
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.StringVar(&f.payload, "payload", "", "local Payload MSI to pin")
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
		Persona:       f.persona,
		PackDir:       f.packDir,
		ServerBaseURL: f.serverURL,
		OutDir:        f.out,
		TenantStrings: f.tenants,
	})
	if err != nil {
		fmt.Fprintf(out, "build failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "builder %s: Kit assembled in %s (payload SHA-256 %s)\n", version, res.KitDir, res.PayloadSHA256)
	fmt.Fprintln(out, "upload these files to the web host:")
	for _, name := range res.ServerFiles {
		fmt.Fprintf(out, "  site/%s\n", name)
	}
	return 0
}
