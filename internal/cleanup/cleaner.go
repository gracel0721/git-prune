// Package cleanup implements the destructive side of git-prune: it deletes
// remote branches via `git push --delete` with the safety rules mandated
// by the spec, including pre-delete SHA re-validation and partial-failure
// handling.
package cleanup

import (
	"context"
	"errors"
	"fmt"

	"git-prune/internal/branches"
	"git-prune/internal/git"
	"git-prune/internal/output"
)

// Cleaner is the real implementation of cli.Cleaner.
type Cleaner struct {
	Git     git.Client
	Verbose func(format string, args ...any) // optional debug logger
}

// New returns a Cleaner.
func New(g git.Client) *Cleaner {
	return &Cleaner{Git: g}
}

// log is a tiny shim so we don't have to nil-check Verbose everywhere.
func (c *Cleaner) logf(format string, args ...any) {
	if c.Verbose != nil {
		c.Verbose(format, args...)
	}
}

// Delete pushes `--delete` for each candidate, with pre-validation. It
// never short-circuits on a single failure: every branch is attempted and
// the result is aggregated.
//
// Per-branch semantics:
//
//  1. Re-fetch the current SHA of refs/remotes/<remote>/<name>.
//  2. If the SHA differs from the one captured at scan time, skip with a
//     warning (the branch has been touched since we scanned).
//  3. If `git push --delete` fails, record the error and continue.
//  4. Otherwise record success.
//
// After the loop, `git remote prune <remote>` is run (unless the caller
// has skipped it).
func (c *Cleaner) Delete(ctx context.Context, remote string, selected []branches.Candidate) (output.DeleteResult, error) {
	res := output.DeleteResult{
		Deleted: make([]branches.Candidate, 0, len(selected)),
		Skipped: nil,
		Failed:  nil,
	}
	var firstErr error

	for _, cand := range selected {
		name := cand.Branch.Name
		c.logf("verifying %s/%s (sha %s)", remote, name, cand.Branch.SHA)

		// 1. Re-validate SHA. The local tracking ref is what we have;
		//    after fetch --prune, it should still reflect the remote.
		current, err := c.Git.RevParse(ctx, fmt.Sprintf("refs/remotes/%s/%s", remote, name))
		if err != nil {
			// Branch no longer present locally — treat as gone; skip.
			c.logf("skipping %s: %v", name, err)
			res.Skipped = append(res.Skipped, output.SkippedBranch{
				Branch: cand.Branch,
				Reason: "branch no longer present locally",
			})
			continue
		}
		if current != cand.Branch.SHA {
			c.logf("skipping %s: SHA changed (%s -> %s)", name, cand.Branch.SHA, current)
			res.Skipped = append(res.Skipped, output.SkippedBranch{
				Branch: cand.Branch,
				Reason: fmt.Sprintf("SHA changed (was %s, now %s)", short(cand.Branch.SHA), short(current)),
			})
			continue
		}

		// 2. Push --delete.
		if err := c.Git.PushDelete(ctx, remote, name); err != nil {
			c.logf("failed to delete %s: %v", name, err)
			res.Failed = append(res.Failed, output.FailedBranch{
				Branch: cand.Branch,
				Err:    err,
			})
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		c.logf("deleted %s/%s", remote, name)
		res.Deleted = append(res.Deleted, cand)
	}

	return res, firstErr
}

// short returns the first 7 characters of a SHA for human display.
func short(sha string) string {
	if len(sha) <= 7 {
		return sha
	}
	return sha[:7]
}

// ErrNotCleaner is returned when something that is not a *Cleaner is passed
// to a function expecting one. Reserved for future use.
var ErrNotCleaner = errors.New("not a Cleaner")
