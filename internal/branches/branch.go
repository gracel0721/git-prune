// Package branches contains the domain types and pure logic for analyzing
// remote branches. Nothing in this package (other than a thin helpers file)
// should perform I/O — the analyzer and policy are pure functions.
package branches

import "time"

// Branch describes a remote-tracking branch discovered by the Git client.
//
// Name is normalized: it is the short branch name with no remote prefix
// (e.g., "feature/foo", not "origin/feature/foo" and not
// "refs/remotes/origin/feature/foo").
type Branch struct {
	// Remote is the name of the remote this branch belongs to (e.g., "origin").
	Remote string
	// Name is the short branch name (e.g., "feature/foo").
	Name string
	// SHA is the commit SHA at the tip of the branch.
	SHA string
	// LastCommitAt is the committer date of the tip commit, in UTC.
	LastCommitAt time.Time
	// Gone is true when a local tracking reference exists but the remote
	// no longer has the branch. Set by the discovery layer after a fetch.
	Gone bool
}

// NormalizedName strips remote-tracking ref prefixes so the name can be
// compared against user-supplied protection globs.
//
// Examples:
//
//	"refs/remotes/origin/feature/foo" -> "feature/foo"
//	"refs/heads/feature/foo"          -> "feature/foo"
//	"feature/foo"                     -> "feature/foo"
func NormalizedName(remote, fullRef string) string {
	const remotePrefix = "refs/remotes/"
	const headsPrefix = "refs/heads/"
	if remote != "" {
		prefix := remotePrefix + remote + "/"
		if len(fullRef) > len(prefix) && fullRef[:len(prefix)] == prefix {
			return fullRef[len(prefix):]
		}
	}
	if len(fullRef) > len(headsPrefix) && fullRef[:len(headsPrefix)] == headsPrefix {
		return fullRef[len(headsPrefix):]
	}
	if len(fullRef) > len(remotePrefix) && fullRef[:len(remotePrefix)] == remotePrefix {
		// Strip just refs/remotes/ and keep the rest (e.g., "origin/feature/foo").
		// The caller can re-split on "/" if they need to.
		return fullRef[len(remotePrefix):]
	}
	return fullRef
}
