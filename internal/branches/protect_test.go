package branches

import "testing"

func TestIsProtectedBranch(t *testing.T) {
	cases := []struct {
		name     string
		branch   string
		globs    []string
		protect  bool
	}{
		// Default deny list.
		{"main default", "main", nil, true},
		{"master default", "master", nil, true},
		{"develop default", "develop", nil, true},
		{"development default", "development", nil, true},
		{"trunk default", "trunk", nil, true},
		// Non-default.
		{"feature/active", "feature/active", nil, false},
		{"main-ish but not main", "maintenance", nil, false},
		// User-supplied exact.
		{"user exact", "production", []string{"production"}, true},
		{"user exact no match", "staging", []string{"production"}, false},
		// User-supplied globs.
		{"release glob match", "release/1.2", []string{"release/*"}, true},
		{"release glob no match", "feature/x", []string{"release/*"}, false},
		// path.Match does NOT cross slashes with `*`.
		{"release glob no deep match", "release/foo/bar", []string{"release/*"}, false},
		// Hotfix pattern.
		{"hotfix v1 match", "hotfix/v1.2.3", []string{"hotfix/v1.*"}, true},
		{"hotfix v1 no match v2", "hotfix/v2.0.0", []string{"hotfix/v1.*"}, false},
		// Empty.
		{"empty branch", "", nil, false},
		// Multiple globs.
		{"multiple first match", "release/9", []string{"release/*", "hotfix/*"}, true},
		{"multiple second match", "hotfix/9", []string{"release/*", "hotfix/*"}, true},
		{"multiple no match", "feature/x", []string{"release/*", "hotfix/*"}, false},
		// Malformed pattern: must not match anything (defensive).
		{"malformed pattern", "feature/x", []string{"["}, false},
		// Empty pattern in list: ignored.
		{"empty pattern in list", "feature/x", []string{""}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := IsProtectedBranch(c.branch, c.globs)
			if got != c.protect {
				t.Errorf("IsProtectedBranch(%q, %v) = %v, want %v", c.branch, c.globs, got, c.protect)
			}
		})
	}
}
