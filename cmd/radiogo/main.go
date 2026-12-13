package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rjbudzynski/radiogo/internal/appstate"
	"github.com/rjbudzynski/radiogo/internal/config"
	"github.com/rjbudzynski/radiogo/internal/favorites"
	"github.com/rjbudzynski/radiogo/internal/ui"
)

func main() {
	action, err := parseArgs(os.Args[1:], os.Stdout, os.Stderr)
	if err != nil {
		os.Exit(2)
	}
	if action != actionRun {
		return
	}

	if err := config.EnsureDirs(); err != nil {
		fmt.Fprintf(os.Stderr, "radiogo: config error: %v\n", err)
		os.Exit(1)
	}

	favs, err := favorites.Load()
	var favLoadErr error
	if err != nil {
		fmt.Fprintf(os.Stderr, "radiogo: could not load favorites: %v\n", err)
		favLoadErr = err
	}

	state, err := appstate.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "radiogo: could not load saved state: %v\n", err)
	}

	model := ui.New(favs, state, favLoadErr)

	p := tea.NewProgram(
		model,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	ui.SetProgram(p)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "radiogo: %v\n", err)
		os.Exit(1)
	}
}

// argAction says what the command line asked for.
type argAction int

const (
	actionRun argAction = iota
	actionHelp
	actionVersion
)

func parseArgs(args []string, stdout, stderr io.Writer) (argAction, error) {
	fs := flag.NewFlagSet("radiogo", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	help := fs.Bool("help", false, "show help")
	fs.BoolVar(help, "h", false, "show help")
	version := fs.Bool("version", false, "print version and build revision")
	fs.BoolVar(version, "V", false, "print version and build revision")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			printUsage(stdout)
			return actionHelp, nil
		}
		fmt.Fprintf(stderr, "radiogo: %v\n\n", err)
		printUsage(stderr)
		return actionRun, err
	}

	if *help {
		printUsage(stdout)
		return actionHelp, nil
	}

	if *version {
		fmt.Fprintln(stdout, versionString())
		return actionVersion, nil
	}

	return actionRun, nil
}

// versionString names the commit the binary was built from, so a stale binary
// cannot pass for a current one.
func versionString() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "radiogo (build information unavailable)"
	}

	var rev, when string
	modified := false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.time":
			when = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}

	if rev == "" {
		return fmt.Sprintf("radiogo %s (no VCS information)", info.Main.Version)
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	state := "clean"
	if modified {
		state = "modified"
	}
	return fmt.Sprintf("radiogo %s  built %s  (%s)", rev, when, state)
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, usageText())
}

func usageText() string {
	name := filepath.Base(os.Args[0])
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = "radiogo"
	}

	return fmt.Sprintf(`%s - terminal radio player

Usage:
  %s [--help] [--version]

Options:
  -h, --help     Show this help message
  -V, --version  Show the build revision
`, name, name)
}
