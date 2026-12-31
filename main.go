// Command specstatus shows which spec-driven work is waiting for a person.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"time"

	"github.com/kanywst/specstatus/internal/turn"
)

const usage = `specstatus shows which work is waiting for you, and which "done" does not hold up.

Usage: specstatus [flags] [dir ...]

Reads AI-DLC, OpenSpec and Spec Kit records under each dir (default: the
repository you are in). It never writes to them.

`

// version is set by the release build.
var version = ""

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("specstatus", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() {
		fmt.Fprint(errOut, usage)
		fs.PrintDefaults()
	}
	asJSON := fs.Bool("json", false, "print JSON")
	all := fs.Bool("all", false, "also list finished work and work untouched for 30 days")
	exitCode := fs.Bool("exit-code", false, "exit 1 when something is waiting for you or in doubt")
	depth := fs.Int("depth", 4, "how many folders deep to look for projects")
	showVersion := fs.Bool("version", false, "print the version")

	// flag stops at the first argument; keep going so flags work after it too.
	var dirs []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if args = fs.Args(); len(args) == 0 {
			break
		}
		dirs, args = append(dirs, args[0]), args[1:]
	}
	if *showVersion {
		fmt.Fprintln(out, buildVersion())
		return 0
	}
	if len(dirs) == 0 {
		dirs = []string{turn.RepoRoot(".")}
	}

	res, err := turn.Scan(dirs, *depth)
	if err != nil {
		fmt.Fprintln(errOut, "specstatus:", err)
		return 2
	}
	if *asJSON {
		err = turn.WriteJSON(out, res)
	} else {
		err = turn.WriteText(out, res, turn.TextOptions{All: *all, Color: useColor(out), Now: time.Now()})
	}
	if err != nil {
		fmt.Fprintln(errOut, "specstatus:", err)
		return 2
	}
	if *exitCode && res.NeedsYou() {
		return 1
	}
	return 0
}

func useColor(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func buildVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		return bi.Main.Version
	}
	return "unknown"
}
