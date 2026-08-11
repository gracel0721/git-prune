// Command git-prune identifies and safely deletes dead/stale remote Git
// branches. See ./spec.md for the full specification.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"git-prune/internal/cli"
	"git-prune/internal/cleanup"
	"git-prune/internal/config"
	"git-prune/internal/git"
	"git-prune/internal/output"
)

// version is injected via -ldflags "-X main.version=..." at build time.
// Default "dev" so local builds print something sensible.
var version = "dev"

// usage is printed for --help / -h.
const usage = `git-prune — safely identify and delete dead remote Git branches

Usage:
  git-prune [flags]

Flags:
  --all-remotes            Operate on every configured remote (mutually
                           exclusive with --remote).
  --remote <name>          Remote to operate on (default: origin).
  --default-branch <name>  Override the auto-detected default branch.
  --stale-days <n>         Inactivity threshold in days (default: 90).
  --protect <pattern>      Branch name or glob to protect. Repeatable.
                           Examples: main, release/*, hotfix/v1.*
  --no-fetch               Skip the pre-scan ` + "`git fetch --prune`" + `.
  --dry-run                Perform detection only; never delete anything.
  --yes                    Skip interactive confirmation. Does NOT bypass
                           safety rules.
  --delete-unmerged        Allow deletion of stale unmerged branches.
                           Requires interactive "delete-unmerged"
                           confirmation, or both --delete-unmerged and
                           --yes in non-interactive mode.
  --json                   Emit a machine-readable JSON document on stdout.
  --verbose                Enable debug logging.
  --no-color               Disable ANSI color in human output.
  --no-post-prune          Skip the post-delete ` + "`git remote prune`" + `.
  --repo <path>            Path to a Git repository (default: cwd).
  --version                Print the version and exit.
  --help, -h               Show this message.

Exit codes:
  0  success
  1  operational failure (git error)
  2  invalid CLI usage
  3  not a git repository
  4  deletion partially failed
  5  safety / confirmation failure
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is the testable entry point. It returns the exit code and never
// calls os.Exit directly.
func run(args []string, stdout, stderr io.Writer) int {
	// --version and --help are handled before flag.Parse so they work
	// even when other args are malformed.
	for _, a := range args {
		if a == "--version" {
			fmt.Fprintf(stdout, "git-prune %s\n", version)
			return cli.ExitSuccess
		}
	}
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(stdout, usage)
		return cli.ExitSuccess
	}

	cfg, err := cli.ParseArgs(args, stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			// Already printed by the flag library.
			return cli.ExitUsageError
		}
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return cli.ExitUsageError
	}

	// Build the Git client. Resolve directory first.
	dir := cfg.RepoPath
	probe := git.NewExecClient(dir)
	root, err := probe.RepoRoot(context.Background())
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return cli.ExitNotARepo
	}
	client := git.NewExecClient(root)

	// Build the output.
	cli2 := output.NewCLI()
	cli2.Out = stdout
	cli2.Err = stderr
	cli2.JSONStream = stdout
	cli2.Color = cli2.Color && !cfg.NoColor
	cli2.IsJSON = cfg.JSON
	cli2.DryRun = cfg.DryRun
	cli2.AutoYes = cfg.Yes

	app := &cli.App{
		Cfg: mergeWithDefaults(cfg),
		Git: client,
		Out: cli2,
	}

	// Wire the Cleaner only when deletion is actually possible.
	// In dry-run mode we never call it.
	if !cfg.DryRun {
		cleaner := cleanup.New(client)
		if cfg.Verbose {
			cleaner.Verbose = func(format string, args ...any) {
				fmt.Fprintf(os.Stderr, "DEBUG: "+format+"\n", args...)
			}
		}
		app.Cleaner = cleaner
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	return app.Run(ctx)
}

// mergeWithDefaults ensures all defaults are applied even when the user
// passes a sparse flag set. ParseArgs already does this via config.Default,
// but we centralize the call so future fields added to Config are less
// likely to be missed.
func mergeWithDefaults(c config.Config) config.Config {
	d := config.Default()
	if c.Remote == "" {
		c.Remote = d.Remote
	}
	if c.StaleDays == 0 {
		c.StaleDays = d.StaleDays
	}
	if c.Now.IsZero() {
		c.Now = d.Now
	}
	return c
}
