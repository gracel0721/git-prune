package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"git-prune/internal/config"
)

// ParseArgs parses CLI flags from `args` (typically os.Args[1:]) and
// returns the resolved Config plus the remaining positional args (the
// tool does not currently use positional args, but the API reserves them).
//
// `--help` and `-h` print usage to `out` and return an error tagged with
// exit code 2 (caller passes through to os.Exit). Same for unknown flags.
func ParseArgs(args []string, out io.Writer) (config.Config, error) {
	fs := flag.NewFlagSet("git-prune", flag.ContinueOnError)
	fs.SetOutput(out)

	var c config.Config
	// Start from defaults.
	c = config.Default()

	var protectList multiFlag
	var staleDays int
	var remote string
	var defaultBranch string
	var repoPath string

	fs.BoolVar(&c.AllRemotes, "all-remotes", c.AllRemotes, "operate on every configured remote")
	fs.StringVar(&remote, "remote", "", "remote to operate on (default: origin)")
	fs.StringVar(&defaultBranch, "default-branch", "", "override the auto-detected default branch")
	fs.IntVar(&staleDays, "stale-days", c.StaleDays, "inactivity threshold in days (default 90)")
	fs.Var(&protectList, "protect", "branch name or glob to protect (repeatable)")
	fs.BoolVar(&c.Fetch, "fetch", c.Fetch, "run `git fetch --prune` before scanning")
	fs.StringVar(&repoPath, "repo", "", "path to a Git repository (default: current directory)")
	fs.BoolVar(&c.DryRun, "dry-run", c.DryRun, "perform detection only; never delete")
	fs.BoolVar(&c.Yes, "yes", c.Yes, "skip interactive confirmation (does NOT bypass safety)")
	fs.BoolVar(&c.DeleteUnmerged, "delete-unmerged", c.DeleteUnmerged, "also delete stale unmerged branches (dangerous)")
	fs.BoolVar(&c.JSON, "json", c.JSON, "machine-readable JSON output")
	fs.BoolVar(&c.Verbose, "verbose", c.Verbose, "enable debug logging")
	fs.BoolVar(&c.NoColor, "no-color", c.NoColor, "disable ANSI color")
	fs.BoolVar(&c.NoPostPrune, "no-post-prune", c.NoPostPrune, "skip the post-delete `git remote prune`")

	// Customize usage.
	fs.Usage = func() {
		fmt.Fprintln(out, "git-prune — safely identify and delete dead remote Git branches")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Usage:")
		fmt.Fprintln(out, "  git-prune [flags]")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Flags:")
		fs.PrintDefaults()
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Use --no-fetch to skip `git fetch --prune` before scanning.")
	}

	// --no-fetch must be processed BEFORE fs.Parse, because the stdlib
	// flag library will reject unknown flags. Strip it from a local copy
	// of args so fs.Parse never sees it.
	parsedArgs := args
	for _, a := range args {
		if a == "--no-fetch" {
			c.Fetch = false
			parsedArgs = make([]string, 0, len(args)-1)
			for _, b := range args {
				if b != "--no-fetch" {
					parsedArgs = append(parsedArgs, b)
				}
			}
			break
		}
	}

	if err := fs.Parse(parsedArgs); err != nil {
		return c, err
	}

	if remote != "" {
		c.Remote = remote
	}
	c.DefaultBranch = defaultBranch
	c.RepoPath = repoPath
	c.StaleDays = staleDays
	c.ProtectGlobs = protectList
	c.Now = time.Now().UTC()

	if err := c.Validate(); err != nil {
		return c, err
	}

	// Strip unknown positional args (we accept none for now).
	if rest := fs.Args(); len(rest) > 0 {
		return c, fmt.Errorf("unexpected positional arguments: %v", rest)
	}
	return c, nil
}

// multiFlag is a flag.Value that accumulates repeated string flags.
type multiFlag []string

func (m *multiFlag) String() string {
	if m == nil {
		return ""
	}
	return strings.Join(*m, ",")
}

func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

// PrintVersion writes the version string to out.
func PrintVersion(out io.Writer, version string) {
	fmt.Fprintf(out, "git-prune %s\n", version)
}

// Exit codes — defined here for documentation; the App.Run returns them
// directly. main maps them to os.Exit.
const (
	ExitSuccess         = 0
	ExitOperationalFail = 1
	ExitUsageError      = 2
	ExitNotARepo        = 3
	ExitPartialFailure  = 4
	ExitSafetyAbort     = 5
)

// hasFlag reports whether `args` contains the named flag.
func hasFlag(args []string, name string) bool {
	for _, a := range args {
		if a == name || a == name+"=true" {
			return true
		}
	}
	return false
}

// Compile-time guard that os/exit doesn't drift.
var _ = os.Exit
