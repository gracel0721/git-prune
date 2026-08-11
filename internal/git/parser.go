package git

import (
	"bufio"
	"strings"
	"time"

	"git-prune/internal/branches"
)

// ParseForEachRef parses the tab-separated output of:
//
//	git for-each-ref --format='%(objectname)\t%(refname:short)\t%(committerdate:iso-strict)' refs/remotes/<remote>
//
// The `remote` argument is the name of the remote (e.g., "origin") and is
// used to normalize branch names by stripping the "<remote>/" prefix.
//
// Lines that cannot be parsed are silently skipped — this is intentional so
// the tool still produces a partial report if a single ref has a corrupt
// committer date.
func ParseForEachRef(out string, remote string) ([]branches.Branch, error) {
	var result []branches.Branch
	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		sha := strings.TrimSpace(parts[0])
		shortRef := strings.TrimSpace(parts[1]) // e.g., "origin/feature/foo"
		dateStr := strings.TrimSpace(parts[2])
		if sha == "" || shortRef == "" || dateStr == "" {
			continue
		}
		// Strip the remote prefix to get the short branch name.
		name := shortRef
		prefix := remote + "/"
		if strings.HasPrefix(shortRef, prefix) {
			name = shortRef[len(prefix):]
		}
		t, err := parseISO8601(dateStr)
		if err != nil {
			continue
		}
		result = append(result, branches.Branch{
			Remote:       remote,
			Name:         name,
			SHA:          sha,
			LastCommitAt: t,
		})
	}
	return result, nil
}

// parseISO8601 parses Git's committerdate:iso-strict format
// (e.g., "2026-03-11T15:32:00-07:00") and returns UTC time.
func parseISO8601(s string) (time.Time, error) {
	// Try a few common variants.
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05-07:00",
		"2006-01-02T15:04:05+0000",
		"2006-01-02T15:04:05Z",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, &time.ParseError{Value: s, Layout: "iso-strict", LayoutElem: "iso-strict"}
}
