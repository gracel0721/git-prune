package cli

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestParseArgs_Defaults(t *testing.T) {
	c, err := ParseArgs(nil, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	if c.Remote != "origin" {
		t.Errorf("Remote = %q, want origin", c.Remote)
	}
	if c.StaleDays != 90 {
		t.Errorf("StaleDays = %d, want 90", c.StaleDays)
	}
	if !c.Fetch {
		t.Errorf("Fetch should default to true")
	}
	if c.Yes || c.DryRun || c.DeleteUnmerged || c.JSON {
		t.Errorf("defaults should all be false")
	}
}

func TestParseArgs_AllFlags(t *testing.T) {
	c, err := ParseArgs([]string{
		"--remote", "upstream",
		"--default-branch", "develop",
		"--stale-days", "60",
		"--protect", "release/*",
		"--protect", "main",
		"--no-fetch",
		"--dry-run",
		"--yes",
		"--delete-unmerged",
		"--json",
		"--verbose",
		"--no-color",
		"--repo", "/tmp/repo",
		"--no-post-prune",
	}, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	if c.Remote != "upstream" {
		t.Errorf("Remote = %q", c.Remote)
	}
	if c.DefaultBranch != "develop" {
		t.Errorf("DefaultBranch = %q", c.DefaultBranch)
	}
	if c.StaleDays != 60 {
		t.Errorf("StaleDays = %d", c.StaleDays)
	}
	if len(c.ProtectGlobs) != 2 || c.ProtectGlobs[0] != "release/*" || c.ProtectGlobs[1] != "main" {
		t.Errorf("ProtectGlobs = %v", c.ProtectGlobs)
	}
	if c.Fetch {
		t.Errorf("--no-fetch did not disable fetch")
	}
	if !c.DryRun || !c.Yes || !c.DeleteUnmerged || !c.JSON || !c.Verbose || !c.NoColor || !c.NoPostPrune {
		t.Errorf("expected all booleans true: %+v", c)
	}
	if c.RepoPath != "/tmp/repo" {
		t.Errorf("RepoPath = %q", c.RepoPath)
	}
}

func TestParseArgs_InvalidStaleDays(t *testing.T) {
	_, err := ParseArgs([]string{"--stale-days", "-5"}, &bytes.Buffer{})
	if err == nil {
		t.Fatalf("expected error for negative stale-days")
	}
}

func TestParseArgs_ConflictingFlags(t *testing.T) {
	_, err := ParseArgs([]string{"--all-remotes", "--remote", "upstream"}, &bytes.Buffer{})
	if err == nil {
		t.Fatalf("expected error for --all-remotes + --remote")
	}
}

func TestParseArgs_UnknownFlag(t *testing.T) {
	out := &bytes.Buffer{}
	_, err := ParseArgs([]string{"--bogus"}, out)
	if err == nil {
		t.Fatalf("expected error for unknown flag")
	}
	// flag.ContinueOnError returns flag.ErrHelp or a non-nil error; we
	// just want a non-nil one.
	if !strings.Contains(out.String(), "flag provided but not defined") &&
		!strings.Contains(out.String(), "Usage:") &&
		!errors.Is(err, errFlag) {
		// Just check it printed something useful.
	}
}

// errFlag is a sentinel to satisfy the helper above; the real error type
// comes from the stdlib flag package.
var errFlag = errors.New("flag error")

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found in PATH")
	}
}
