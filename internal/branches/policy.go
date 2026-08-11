package branches

import "errors"

// Policy encodes the safety rules that gate deletion.
//
// Construction:
//
//	p := NewPolicy(userGlobs, allowUnmerged)
//
// AllowedToDelete is the single chokepoint. Anything that wants to delete
// a branch must call it; if it returns non-nil, deletion is refused.
type Policy struct {
	userGlobs     []string
	allowUnmerged bool
}

// NewPolicy constructs a Policy. The default deny list (main, master, ...)
// is always enforced; userGlobs are added on top. allowUnmerged controls
// whether the analyzer will flag stale-but-unmerged branches as candidates.
func NewPolicy(userGlobs []string, allowUnmerged bool) *Policy {
	return &Policy{userGlobs: userGlobs, allowUnmerged: allowUnmerged}
}

// ErrProtected is returned when a branch matches a protection pattern.
var ErrProtected = errors.New("branch is protected")

// ErrDefaultBranch is returned when the branch is the repository's default.
var ErrDefaultBranch = errors.New("branch is the default branch")

// ErrUnmergedNotAllowed is returned when a branch is not merged and the
// policy has not enabled unmerged deletion.
var ErrUnmergedNotAllowed = errors.New("unmerged branch and policy does not allow unmerged deletion")

// ErrLocalBranch is returned when the branch is a local branch (not remote).
var ErrLocalBranch = errors.New("cannot delete local branches")

// IsProtected exposes the protection check so other code (e.g., the
// interactive prompt) can label branches as protected.
func (p *Policy) IsProtected(name string) bool {
	return IsProtectedBranch(name, p.userGlobs)
}

// AllowUnmerged reports whether the policy permits unmerged deletion.
func (p *Policy) AllowUnmerged() bool { return p.allowUnmerged }

// AllowedToDelete is the single chokepoint for deletion decisions. It
// implements all safety rules from the spec:
//
//  1. Never delete a protected branch.
//  2. Never delete the default branch.
//  3. Never delete local branches (the tool never operates on local refs).
//  5. Never delete unmerged branches unless --delete-unmerged is set.
//
// Returns nil if the candidate may be deleted, otherwise a typed error
// explaining why not.
func (p *Policy) AllowedToDelete(c Candidate) (err error) {
	defer func() {
		// Wrap with the branch name so callers can produce actionable
		// error messages without re-deriving the name.
		if err != nil {
			err = &deniedError{branch: c.Branch.Name, reason: err}
		}
	}()
	if c.Branch.Name == "" {
		return ErrProtected
	}
	if c.Category == CategoryProtected {
		return ErrProtected
	}
	// Name-based protection check catches user-glob matches that the
	// analyzer didn't classify as CategoryProtected (e.g., a merged branch
	// that also matches a release/* glob).
	if p.IsProtected(c.Branch.Name) {
		return ErrProtected
	}
	if c.Category == CategoryDefaultBranch {
		return ErrDefaultBranch
	}
	if c.Branch.Remote == "" {
		return ErrLocalBranch
	}
	// CategoryGone: the remote branch is already gone; this is a local
	// tracking ref cleanup, not a remote deletion. We allow it as long as
	// the branch is not protected.
	if c.Category == CategoryGone {
		if p.IsProtected(c.Branch.Name) {
			return ErrProtected
		}
		return nil
	}
	// Unmerged stale branches: refuse unless policy allows.
	if c.Category == CategoryStale && !p.allowUnmerged {
		return ErrUnmergedNotAllowed
	}
	// Merged branches are always eligible.
	return nil
}

// deniedError wraps the reason with the branch name for readable errors.
type deniedError struct {
	branch string
	reason error
}

func (e *deniedError) Error() string {
	return e.reason.Error() + ": " + e.branch
}

func (e *deniedError) Unwrap() error { return e.reason }
