// Package git provides a small abstraction layer over the `git` CLI.
//
// All commands are executed via os/exec with explicit argument vectors —
// never through a shell. This makes the surface easy to unit-test by
// supplying a fake client and easy to audit for safety.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"git-prune/internal/branches"
)

// ErrNotARepo is returned when the working directory is not inside a Git
// repository (or `git` cannot be found).
var ErrNotARepo = errors.New("not a git repository")

// ErrCommandFailed is returned for any non-zero exit from a `git` command.
// The wrapped error includes the exit code and stderr.
type ErrCommandFailed struct {
	Args    []string
	Stderr  string
	ExitErr error
}

func (e *ErrCommandFailed) Error() string {
	return fmt.Sprintf("git %s: %s", strings.Join(e.Args, " "), strings.TrimSpace(e.Stderr))
}

func (e *ErrCommandFailed) Unwrap() error { return e.ExitErr }

// Client is the small set of Git operations git-prune needs. Defined as an
// interface so business logic can be unit-tested with a fake.
type Client interface {
	// RepoRoot returns the absolute path of the top-level directory of the
	// working repository.
	RepoRoot(ctx context.Context) (string, error)
	// Fetch refreshes the remote's tracking refs. If prune is true, stale
	// tracking references are removed.
	Fetch(ctx context.Context, remote string, prune bool) error
	// ListRemoteBranches enumerates branches known locally for a given
	// remote. The returned slice is empty (not nil) when no branches exist.
	ListRemoteBranches(ctx context.Context, remote string) ([]branches.Branch, error)
	// DefaultBranch returns the remote's default branch (e.g., "main").
	DefaultBranch(ctx context.Context, remote string) (string, error)
	// IsMerged reports whether `branch`'s tip is reachable from `base`.
	IsMerged(ctx context.Context, branch, base string) (bool, error)
	// LastCommitTime returns the committer date of the tip of `ref`.
	LastCommitTime(ctx context.Context, ref string) (time.Time, error)
	// RevParse returns the full SHA that `ref` currently resolves to.
	RevParse(ctx context.Context, ref string) (string, error)
	// PushDelete removes `branch` from `remote` via `git push --delete`.
	PushDelete(ctx context.Context, remote, branch string) error
	// RemotePrune cleans up stale local tracking refs for `remote`.
	RemotePrune(ctx context.Context, remote string) error
}

// ExecClient is the production implementation of Client that shells out to
// the real `git` binary.
type ExecClient struct {
	// Dir is the working directory for `git` invocations. If empty, the
	// process's current directory is used.
	Dir string
	// Env holds extra environment variables to set on each `git` invocation
	// (e.g., "GIT_TERMINAL_PROMPT=0"). They are added to the current
	// process's environment.
	Env []string
	// Timeout is applied to each individual git command. Zero means no
	// per-command timeout (the caller's context still applies).
	Timeout time.Duration
}

// NewExecClient returns an ExecClient rooted at the given directory.
func NewExecClient(dir string) *ExecClient {
	return &ExecClient{Dir: dir, Timeout: 60 * time.Second}
}

// run executes `git` with the given args, capturing stdout and stderr.
// It honors c for cancellation and applies c.Timeout if set on the client.
func (c *ExecClient) run(ctx context.Context, args ...string) (string, string, error) {
	if c.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	if c.Dir != "" {
		cmd.Dir = c.Dir
	}
	if len(c.Env) > 0 {
		cmd.Env = append([]string(nil), c.Env...)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), nil
	}
	// Detect "not a git repository" explicitly.
	if ee, ok := err.(*exec.ExitError); ok {
		msg := strings.TrimSpace(stderr.String())
		if strings.Contains(msg, "not a git repository") || strings.Contains(msg, "fatal: not a git repository") {
			return "", msg, ErrNotARepo
		}
		_ = ee
	}
	return stdout.String(), stderr.String(), &ErrCommandFailed{Args: args, Stderr: stderr.String(), ExitErr: err}
}

// RepoRoot returns the absolute path of the top-level directory of the
// working repository.
func (c *ExecClient) RepoRoot(ctx context.Context) (string, error) {
	out, _, err := c.run(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	root := strings.TrimSpace(out)
	if root == "" {
		return "", ErrNotARepo
	}
	return root, nil
}

// Fetch refreshes the remote's tracking refs.
func (c *ExecClient) Fetch(ctx context.Context, remote string, prune bool) error {
	args := []string{"fetch", "--quiet"}
	if prune {
		args = append(args, "--prune")
	}
	args = append(args, remote)
	_, _, err := c.run(ctx, args...)
	return err
}

// ListRemoteBranches enumerates branches known locally for a given remote.
// Uses a single `for-each-ref` call to avoid N process invocations.
func (c *ExecClient) ListRemoteBranches(ctx context.Context, remote string) ([]branches.Branch, error) {
	pattern := "refs/remotes/" + remote + "/"
	// Format fields, separated by real TAB characters (not the literal
	// escape sequence — `git for-each-ref` does not interpret \t):
	//   %(objectname)             full SHA
	//   %(refname:short)          e.g., "origin/feature/foo"
	//   %(committerdate:iso-strict) ISO-8601 date
	format := "%(objectname)\t%(refname:short)\t%(committerdate:iso-strict)"
	out, _, err := c.run(ctx, "for-each-ref", "--format="+format, pattern)
	if err != nil {
		return nil, err
	}
	return ParseForEachRef(out, remote)
}

// DefaultBranch returns the remote's default branch.
// Tries `git symbolic-ref refs/remotes/<remote>/HEAD` first, then falls
// back to `git remote show <remote>` and a `main`/`master` heuristic.
func (c *ExecClient) DefaultBranch(ctx context.Context, remote string) (string, error) {
	// 1. symbolic-ref is the most reliable when set.
	out, _, err := c.run(ctx, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+remote+"/HEAD")
	if err == nil {
		ref := strings.TrimSpace(out)
		// "origin/main" -> "main"
		if i := strings.LastIndex(ref, "/"); i >= 0 && i < len(ref)-1 {
			return ref[i+1:], nil
		}
		return ref, nil
	}

	// 2. Fallback: parse `git remote show <remote>` for the "HEAD branch:" line.
	showOut, _, showErr := c.run(ctx, "remote", "show", remote)
	if showErr == nil {
		for _, line := range strings.Split(showOut, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "HEAD branch:") {
				name := strings.TrimSpace(strings.TrimPrefix(line, "HEAD branch:"))
				if name != "" && name != "(unknown)" {
					return name, nil
				}
			}
		}
	}

	// 3. Last resort: probe for `main` and `master` on the remote.
	for _, guess := range []string{"main", "master"} {
		_, _, refErr := c.run(ctx, "show-ref", "--verify", "--quiet", "refs/remotes/"+remote+"/"+guess)
		if refErr == nil {
			return guess, nil
		}
	}
	return "", errors.New("unable to determine default branch; pass --default-branch")
}

// IsMerged reports whether `branch`'s tip is reachable from `base`.
func (c *ExecClient) IsMerged(ctx context.Context, branch, base string) (bool, error) {
	// `git merge-base --is-ancestor <branch> <base>` exits 0 if branch is
	// an ancestor of base, 1 otherwise, and >1 on error.
	_, _, err := c.run(ctx, "merge-base", "--is-ancestor", branch, base)
	if err == nil {
		return true, nil
	}
	var cfe *ErrCommandFailed
	if errors.As(err, &cfe) && cfe.ExitErr != nil {
		if exitErr, ok := cfe.ExitErr.(*exec.ExitError); ok {
			// Exit code 1 specifically means "not an ancestor", which is
			// not a command failure for our purposes.
			if exitErr.ExitCode() == 1 {
				return false, nil
			}
		}
	}
	return false, err
}

// LastCommitTime returns the committer date of the tip of `ref`.
func (c *ExecClient) LastCommitTime(ctx context.Context, ref string) (time.Time, error) {
	out, _, err := c.run(ctx, "log", "-1", "--format=%cI", ref)
	if err != nil {
		return time.Time{}, err
	}
	return parseISO8601(strings.TrimSpace(out))
}

// RevParse returns the full SHA that `ref` currently resolves to.
func (c *ExecClient) RevParse(ctx context.Context, ref string) (string, error) {
	out, _, err := c.run(ctx, "rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// PushDelete removes `branch` from `remote` via `git push --delete`.
func (c *ExecClient) PushDelete(ctx context.Context, remote, branch string) error {
	_, _, err := c.run(ctx, "push", remote, "--delete", branch)
	return err
}

// RemotePrune cleans up stale local tracking refs for `remote`.
func (c *ExecClient) RemotePrune(ctx context.Context, remote string) error {
	_, _, err := c.run(ctx, "remote", "prune", remote)
	return err
}

// Compile-time check that ExecClient satisfies Client.
var _ Client = (*ExecClient)(nil)
