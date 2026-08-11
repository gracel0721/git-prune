package branches

import "time"

// Category classifies a branch for deletion candidacy.
//
// Precedence (highest to lowest, applied during analysis):
//
//	Protected > DefaultBranch > Gone > Merged > Stale > Active
//
// A protected branch is never a candidate even if it is also stale. The
// default branch is never a candidate even if it is also merged.
type Category string

const (
	CategoryProtected     Category = "protected"
	CategoryDefaultBranch Category = "default_branch"
	CategoryGone          Category = "gone"
	CategoryMerged        Category = "merged"
	CategoryStale         Category = "stale"
	CategoryActive        Category = "active"
)

// Candidate is a branch that the analyzer has classified. Only Merged and
// (when allowed) Stale and Gone are deletion candidates; the others are
// reported for visibility.
type Candidate struct {
	Branch   Branch
	Category Category
	// AgeDays is the number of days since the most recent commit (rounded
	// down; uses opts.Now for determinism).
	AgeDays int
	// MergedInto is set to the default branch name when Category == Merged.
	MergedInto string
	// Reasons is a human-readable list explaining the classification.
	Reasons []string
	// IsProtected is true if the branch matches a protection pattern.
	// Mirrors Category == CategoryProtected, but kept as a separate field
	// for callers that filter on protection without changing the category.
	IsProtected bool
}

// AnalyzeOptions configures a single Analyze call. `Now` MUST be set by the
// caller (typically to time.Now().UTC()); the analyzer does not call
// time.Now() so tests are deterministic.
type AnalyzeOptions struct {
	// DefaultBranch is the name of the repo's default branch (e.g., "main").
	// Empty string disables the default-branch rule.
	DefaultBranch string
	// StaleDays is the inactivity threshold for stale classification. A
	// branch whose most recent commit is older than this is stale.
	StaleDays int
	// ProtectGlobs are user-supplied protection patterns (path.Match
	// syntax). The default deny list is always enforced.
	ProtectGlobs []string
	// Now is the reference time for age calculations.
	Now time.Time
	// AllowUnmerged, when true, includes stale unmerged branches as
	// deletion candidates. False is the safe default.
	AllowUnmerged bool
	// MergedSet is a set of branch names that are known to be merged into
	// the default branch. The caller computes this with `git merge-base
	// --is-ancestor` for each branch and passes the set here. Branches
	// in the set are classified as Merged.
	MergedSet map[string]bool
}

// Report is the analyzer's output.
type Report struct {
	// All contains every input branch with its classification, including
	// branches that are NOT candidates (Active, Protected, etc.) so the
	// UI can show the full picture.
	All []Candidate
	// Candidates is the subset of All that are deletion candidates: the
	// branches the user may be asked to confirm.
	Candidates []Candidate
}

// Analyze classifies each branch. The function is pure: it makes no I/O
// calls and does not depend on the system clock. `opts.Now` and the
// pre-computed `opts.MergedSet` are the only inputs that vary with time.
func Analyze(bs []Branch, opts AnalyzeOptions) Report {
	rep := Report{All: make([]Candidate, 0, len(bs))}
	for _, b := range bs {
		cat, c := classify(b, opts)
		rep.All = append(rep.All, c)
		if isCandidateCategory(cat) {
			rep.Candidates = append(rep.Candidates, c)
		}
	}
	return rep
}

// classify applies the precedence rules. The function is small enough to
// reason about, and the table tests in analyzer_test.go pin the behavior.
func classify(b Branch, opts AnalyzeOptions) (Category, Candidate) {
	age := ageInDays(b.LastCommitAt, opts.Now)

	c := Candidate{
		Branch:   b,
		AgeDays:  age,
		Category: CategoryActive, // overwritten below
	}

	// 1. Protected — always wins.
	if IsProtectedBranch(b.Name, opts.ProtectGlobs) {
		c.Category = CategoryProtected
		c.IsProtected = true
		c.Reasons = append(c.Reasons, "matches a protected pattern")
		return c.Category, c
	}
	// 2. Default branch — second precedence.
	if opts.DefaultBranch != "" && b.Name == opts.DefaultBranch {
		c.Category = CategoryDefaultBranch
		c.Reasons = append(c.Reasons, "is the default branch")
		return c.Category, c
	}
	// 3. Gone — local tracking ref with no remote counterpart. Cleaning
	//    up the local ref is a separate concern from remote deletion;
	//    we report it but keep the operation distinct.
	if b.Gone {
		c.Category = CategoryGone
		c.Reasons = append(c.Reasons, "remote branch no longer exists")
		return c.Category, c
	}
	// 4. Merged — strong deletion signal.
	if opts.MergedSet != nil && opts.MergedSet[b.Name] {
		c.Category = CategoryMerged
		c.MergedInto = opts.DefaultBranch
		if opts.DefaultBranch != "" {
			c.Reasons = append(c.Reasons, "merged into "+opts.DefaultBranch)
		} else {
			c.Reasons = append(c.Reasons, "merged")
		}
		return c.Category, c
	}
	// 5. Stale — older than threshold and not merged. Only a candidate
	//    when AllowUnmerged is set (handled in the caller via
	//    isCandidateCategory).
	if opts.StaleDays > 0 && age >= opts.StaleDays {
		c.Category = CategoryStale
		c.Reasons = append(c.Reasons, "inactive for "+itoa(age)+" days")
		return c.Category, c
	}
	// 6. Active — recent and unmerged.
	c.Category = CategoryActive
	return c.Category, c
}

// isCandidateCategory reports whether a category should be considered a
// deletion candidate. CategoryStale is included only when the policy
// allows unmerged deletion — but the analyzer does not have a Policy
// reference (kept pure). Instead, the CLI layer applies the policy after
// classification, and CategoryStale branches remain in the Report so the
// UI can show them as "stale, not a candidate" when --delete-unmerged is
// off. We do NOT include CategoryStale here.
func isCandidateCategory(cat Category) bool {
	switch cat {
	case CategoryMerged, CategoryGone:
		return true
	}
	return false
}

// ageInDays returns the number of full days between `t` and `now`. Negative
// values (clock skew, future-dated commits) are clamped to zero.
func ageInDays(t, now time.Time) int {
	if t.IsZero() {
		return 0
	}
	delta := now.Sub(t)
	if delta < 0 {
		return 0
	}
	return int(delta / (24 * time.Hour))
}

// itoa is a small helper to avoid importing strconv in this hot path.
// Negative values are formatted as "-N".
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	negative := n < 0
	if negative {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if negative {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
