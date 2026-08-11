package branches

import "path"

// DefaultProtectedBranches are the branch names git-prune will never delete,
// regardless of user configuration. They are matched exactly (no glob).
var DefaultProtectedBranches = []string{
	"main",
	"master",
	"develop",
	"development",
	"trunk",
}

// matchRef tests whether `name` matches the glob `pattern`. Git ref names
// are `/`-separated POSIX-style strings, so we use `path.Match` rather than
// `filepath.Match` (the latter is OS-aware and would treat `\` specially on
// Windows, which is not what we want for refs).
//
// Returns false on a malformed pattern. A malformed pattern therefore
// cannot accidentally match everything.
func matchRef(pattern, name string) bool {
	ok, err := path.Match(pattern, name)
	if err != nil {
		return false
	}
	return ok
}

// IsProtectedBranch reports whether a branch name matches the default
// deny list exactly, OR any of the user-supplied glob patterns.
//
// User globs use `path.Match` semantics:
//   - `*`  matches any sequence of non-`/` characters
//   - `release/*` matches `release/1.2` but NOT `release/foo/bar`
//   - `release/**` is NOT supported (path.Match has no `**`); users who
//     want recursive matches should list each level separately.
//
// An empty `name` is never considered protected.
func IsProtectedBranch(name string, userGlobs []string) bool {
	if name == "" {
		return false
	}
	for _, def := range DefaultProtectedBranches {
		if name == def {
			return true
		}
	}
	for _, pat := range userGlobs {
		if pat == "" {
			continue
		}
		// Exact strings match without needing a glob.
		if pat == name {
			return true
		}
		if matchRef(pat, name) {
			return true
		}
	}
	return false
}
