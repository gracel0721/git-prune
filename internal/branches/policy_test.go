package branches

import (
	"errors"
	"strings"
	"testing"
)

func TestPolicy_AllowedToDelete(t *testing.T) {
	cases := []struct {
		name      string
		branch    string
		category  Category
		allow     bool // AllowUnmerged
		remote    string
		protGlobs []string
		wantErr   error
	}{
		{"merged branch deletable", "feature/foo", CategoryMerged, false, "origin", nil, nil},
		{"gone branch deletable (unprotected)", "feature/gone", CategoryGone, false, "origin", nil, nil},
		{"gone branch protected refused", "release/1", CategoryGone, false, "origin", []string{"release/*"}, ErrProtected},
		{"stale without allow refused", "feature/stale", CategoryStale, false, "origin", nil, ErrUnmergedNotAllowed},
		{"stale with allow deletable", "feature/stale", CategoryStale, true, "origin", nil, nil},
		{"default branch refused (only)", "defaulted", CategoryDefaultBranch, false, "origin", nil, ErrDefaultBranch},
		{"protected branch refused", "main", CategoryProtected, false, "origin", nil, ErrProtected},
		{"main is both — protected wins", "main", CategoryDefaultBranch, false, "origin", nil, ErrProtected},
		{"user-glob protected refused", "release/1", CategoryMerged, false, "origin", []string{"release/*"}, ErrProtected},
		{"local branch refused", "feature/x", CategoryMerged, false, "", nil, ErrLocalBranch},
		{"active never a candidate (test via category)", "feature/x", CategoryActive, false, "origin", nil, nil},
		{"empty branch name refused", "", CategoryMerged, false, "origin", nil, ErrProtected},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := NewPolicy(c.protGlobs, c.allow)
			cand := Candidate{
				Branch:   Branch{Remote: c.remote, Name: c.branch},
				Category: c.category,
			}
			err := p.AllowedToDelete(cand)
			if c.wantErr == nil {
				if err != nil {
					t.Errorf("AllowedToDelete: unexpected error %v", err)
				}
				return
			}
			if err == nil {
				t.Errorf("AllowedToDelete: expected error %v, got nil", c.wantErr)
				return
			}
			if !errors.Is(err, c.wantErr) {
				t.Errorf("AllowedToDelete: got %v, want errors.Is %v", err, c.wantErr)
			}
			// Error message should include the branch name.
			if c.branch != "" && !strings.Contains(err.Error(), c.branch) {
				t.Errorf("error %q should mention branch %q", err.Error(), c.branch)
			}
		})
	}
}

func TestPolicy_IsProtected(t *testing.T) {
	p := NewPolicy([]string{"release/*"}, false)
	if !p.IsProtected("main") {
		t.Error("main should be protected by default")
	}
	if !p.IsProtected("release/1.0") {
		t.Error("release/1.0 should match user glob")
	}
	if p.IsProtected("feature/x") {
		t.Error("feature/x should not be protected")
	}
}
