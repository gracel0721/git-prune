// Package config holds the runtime configuration for a single git-prune
// invocation. It is constructed from CLI flags (and in the future, a
// config file) by internal/cli/args.go.
package config

import "time"

// Config is the resolved, validated configuration for one run.
type Config struct {
	// Remote is the remote to operate on. Default: "origin".
	Remote string
	// AllRemotes, when true, iterates every configured remote.
	AllRemotes bool
	// DefaultBranch overrides the auto-detected default branch. Empty
	// means "auto-detect".
	DefaultBranch string
	// StaleDays is the inactivity threshold. Default: 90.
	StaleDays int
	// ProtectGlobs are user-supplied protection patterns. The default
	// deny list is always applied on top.
	ProtectGlobs []string
	// Fetch, when true (default), refreshes remote state via
	// `git fetch --prune` before scanning.
	Fetch bool
	// DryRun, when true, performs detection but never deletes anything.
	// --dry-run also forces a non-interactive run.
	DryRun bool
	// Yes, when true, skips the interactive confirmation prompt. Note
	// that this does NOT bypass safety rules.
	Yes bool
	// DeleteUnmerged, when true, allows deletion of stale unmerged
	// branches. In non-interactive mode this also requires Yes.
	DeleteUnmerged bool
	// JSON, when true, switches output to machine-readable JSON.
	JSON bool
	// Verbose, when true, enables debug logging.
	Verbose bool
	// NoColor, when true, disables ANSI color codes.
	NoColor bool
	// NoPostPrune, when true, skips the post-delete `git remote prune`.
	NoPostPrune bool
	// RepoPath overrides the auto-detected repository. Empty means
	// "auto-detect from the current working directory".
	RepoPath string
	// Now is the reference time for age calculations. The CLI sets this
	// to time.Now().UTC() at startup; tests inject a fixed time.
	Now time.Time
}

// Default returns a Config with the documented defaults applied.
func Default() Config {
	return Config{
		Remote:    "origin",
		StaleDays: 90,
		Fetch:     true,
		Now:       time.Now().UTC(),
	}
}

// Validate enforces invariants that must hold regardless of how the config
// was constructed. Returns nil on success or a human-readable error.
//
// Checks:
//   - Remote != "" when AllRemotes is false
//   - StaleDays >= 0
//   - AllRemotes and Remote are not both specified
func (c *Config) Validate() error {
	if c.StaleDays < 0 {
		return errInvalid("stale-days must be >= 0")
	}
	if c.AllRemotes && c.Remote != "" && c.Remote != "origin" {
		return errInvalid("--all-remotes and --remote are mutually exclusive")
	}
	if !c.AllRemotes && c.Remote == "" {
		return errInvalid("remote must be specified")
	}
	return nil
}

type invalidError struct{ msg string }

func (e *invalidError) Error() string { return e.msg }
func errInvalid(msg string) error      { return &invalidError{msg: msg} }
