// Package output renders results for the user (or for scripts).
//
// The Output interface is the testability seam: real rendering reads from
// os.Stdin / writes to os.Stdout; tests inject a fake that records calls
// and supplies canned answers.
package output

import (
	"io"

	"git-prune/internal/branches"
)

// Output is the set of side-effects the App may produce.
//
// All methods MUST be safe to call from a single goroutine. Concurrency is
// not used in v1.
type Output interface {
	// ReportStart is called once at the beginning of a run, with a short
	// human-readable message ("Scanning origin..."). In JSON mode this
	// is a no-op (progress goes to stderr, not the JSON stream).
	ReportStart(msg string)

	// ReportFetch shows the result of `git fetch`.
	ReportFetch(remote string, err error)

	// ReportBranches shows the discovered branch summary.
	ReportBranches(remote string, total, protected int, defaultBranch string)

	// ReportCandidates shows the list of candidates. `cands` is the
	// full slice, indexed the same way as the prompt's selection.
	ReportCandidates(cands []branches.Candidate)

	// SelectBranches prompts the user to choose which candidates to
	// delete. Allowed answers: "all", "none", or comma-separated indices
	// and ranges like "1,3,5-7". Returns the chosen candidates in the
	// same order they appear in `cands`.
	//
	// In non-interactive modes (Yes/DryRun) this is expected to return
	// all candidates (Yes) or none (DryRun) without prompting.
	SelectBranches(cands []branches.Candidate) ([]branches.Candidate, error)

	// ConfirmDelete asks the user "Delete N branches? [y/N]" and returns
	// true on 'y'. Default is no. In DryRun or Yes modes, ConfirmDelete
	// is expected to return (true, nil) without prompting.
	ConfirmDelete(selected []branches.Candidate) (bool, error)

	// ConfirmDeleteUnmerged asks the user to type the literal string
	// "delete-unmerged" to confirm deletion of stale unmerged branches.
	// This is the belt-and-suspenders guard on top of the DeleteUnmerged
	// flag. Returns true only on exact match.
	ConfirmDeleteUnmerged() (bool, error)

	// ReportPlan prints a description of what would be done, before
	// deletion. Always called before any destructive operation.
	ReportPlan(selected []branches.Candidate, dryRun bool)

	// ReportResult prints the result of the deletion loop. It is called
	// once at the end of a run.
	ReportResult(result DeleteResult) error

	// ReportError prints an error to the user in a friendly format.
	ReportError(err error)

	// JSON writes a machine-readable document to the JSON stream.
	// Mutually exclusive with the human-facing methods above; the App
	// only calls this in JSON mode.
	JSON(v any) error
}

// DeleteResult summarizes the outcome of a deletion loop.
type DeleteResult struct {
	Deleted []branches.Candidate
	Skipped []SkippedBranch
	Failed  []FailedBranch
}

// SkippedBranch is a branch that was a candidate but was not deleted for a
// non-error reason (typically: SHA changed between scan and delete).
type SkippedBranch struct {
	Branch branches.Branch
	Reason string
}

// FailedBranch is a branch that the server refused to delete.
type FailedBranch struct {
	Branch branches.Branch
	Err    error
}

// stdoutWriter is the interface Output needs to write to. Tests inject a
// bytes.Buffer; production uses os.Stdout.
type writer interface {
	io.Writer
}
