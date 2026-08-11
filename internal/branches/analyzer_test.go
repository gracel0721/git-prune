package branches

import (
	"testing"
	"time"
)

func mustParse(t *testing.T, s string) time.Time {
	t.Helper()
	tt, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return tt.UTC()
}

func TestAnalyze_AgeBoundaries(t *testing.T) {
	now := mustParse(t, "2026-08-11T00:00:00Z")
	// 89/90/91 days back from now.
	d89 := now.AddDate(0, 0, -89)
	d90 := now.AddDate(0, 0, -90)
	d91 := now.AddDate(0, 0, -91)
	mk := func(name string, t time.Time) Branch {
		return Branch{Remote: "origin", Name: name, SHA: "abc", LastCommitAt: t}
	}

	cases := []struct {
		name      string
		branch    Branch
		staleDays int
		want      Category
	}{
		{"89 days not stale", mk("feature/a", d89), 90, CategoryActive},
		{"90 days stale", mk("feature/b", d90), 90, CategoryStale},
		{"91 days stale", mk("feature/c", d91), 90, CategoryStale},
		{"zero threshold disables stale", mk("feature/d", d91), 0, CategoryActive},
		{"future-dated commit clamps to zero age", mk("feature/e", now.Add(24*time.Hour)), 90, CategoryActive},
		{"zero LastCommitAt treated as age 0", Branch{Remote: "origin", Name: "feature/f"}, 90, CategoryActive},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rep := Analyze([]Branch{c.branch}, AnalyzeOptions{
				StaleDays: c.staleDays,
				Now:       now,
			})
			if len(rep.All) != 1 {
				t.Fatalf("All len = %d, want 1", len(rep.All))
			}
			got := rep.All[0].Category
			if got != c.want {
				t.Errorf("category = %q, want %q", got, c.want)
			}
		})
	}
}

func TestAnalyze_CategoryPrecedence(t *testing.T) {
	now := mustParse(t, "2026-08-11T00:00:00Z")
	old := now.AddDate(0, 0, -200) // very stale
	mergedSet := map[string]bool{
		"merged-into-default": true,
	}
	rep := Analyze([]Branch{
		{Remote: "origin", Name: "main", LastCommitAt: old},        // protected + default + stale
		{Remote: "origin", Name: "master", LastCommitAt: old},      // protected (default list) + stale
		{Remote: "origin", Name: "release/1", LastCommitAt: old},   // user-protected + stale
		{Remote: "origin", Name: "feature/x", LastCommitAt: old},   // stale (no allow)
		{Remote: "origin", Name: "merged-into-default", LastCommitAt: old}, // merged
		{Remote: "origin", Name: "recent", LastCommitAt: now},      // active
		{Remote: "origin", Name: "gone-branch", LastCommitAt: old, Gone: true}, // gone
	}, AnalyzeOptions{
		DefaultBranch: "main",
		StaleDays:     90,
		ProtectGlobs:  []string{"release/*"},
		Now:           now,
		MergedSet:     mergedSet,
	})
	want := map[string]Category{
		"main":              CategoryProtected,
		"master":            CategoryProtected,
		"release/1":         CategoryProtected,
		"feature/x":         CategoryStale,
		"merged-into-default": CategoryMerged,
		"recent":            CategoryActive,
		"gone-branch":       CategoryGone,
	}
	if len(rep.All) != len(want) {
		t.Fatalf("All len = %d, want %d", len(rep.All), len(want))
	}
	for _, c := range rep.All {
		if w, ok := want[c.Branch.Name]; !ok {
			t.Errorf("unexpected branch in output: %q", c.Branch.Name)
		} else if c.Category != w {
			t.Errorf("branch %q: category = %q, want %q (reasons: %v)", c.Branch.Name, c.Category, w, c.Reasons)
		}
	}

	// Candidates: only Merged and Gone. Stale is NOT a candidate by
	// default (allowUnmerged=false in Analyze).
	if len(rep.Candidates) != 2 {
		t.Errorf("Candidates len = %d, want 2 (merged + gone)", len(rep.Candidates))
	}
}

func TestAnalyze_MergedIntoMessage(t *testing.T) {
	now := mustParse(t, "2026-08-11T00:00:00Z")
	rep := Analyze([]Branch{
		{Remote: "origin", Name: "feature/foo", LastCommitAt: now},
	}, AnalyzeOptions{
		DefaultBranch: "main",
		StaleDays:     90,
		Now:           now,
		MergedSet:     map[string]bool{"feature/foo": true},
	})
	if len(rep.Candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(rep.Candidates))
	}
	c := rep.Candidates[0]
	if c.MergedInto != "main" {
		t.Errorf("MergedInto = %q, want %q", c.MergedInto, "main")
	}
	if len(c.Reasons) == 0 || c.Reasons[0] != "merged into main" {
		t.Errorf("Reasons = %v, want [merged into main]", c.Reasons)
	}
}

func TestAnalyze_EmptyInput(t *testing.T) {
	rep := Analyze(nil, AnalyzeOptions{Now: time.Now()})
	if rep.All == nil {
		t.Errorf("All should be empty slice, not nil")
	}
	if len(rep.All) != 0 {
		t.Errorf("All len = %d, want 0", len(rep.All))
	}
	if len(rep.Candidates) != 0 {
		t.Errorf("Candidates len = %d, want 0", len(rep.Candidates))
	}
}

func TestAgeInDays(t *testing.T) {
	now := time.Date(2026, 8, 11, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		t        time.Time
		wantDays int
	}{
		{now, 0},
		{now.Add(-24 * time.Hour), 1},
		{now.Add(-90 * 24 * time.Hour), 90},
		{now.Add(24 * time.Hour), 0}, // future clamps
		{time.Time{}, 0},             // zero clamps
	}
	for _, c := range cases {
		got := ageInDays(c.t, now)
		if got != c.wantDays {
			t.Errorf("ageInDays(%v, now) = %d, want %d", c.t, got, c.wantDays)
		}
	}
}

func TestItoa(t *testing.T) {
	cases := map[int]string{0: "0", 1: "1", 9: "9", 10: "10", 100: "100", -1: "-1", -42: "-42", 12345: "12345"}
	for n, want := range cases {
		got := itoa(n)
		if got != want {
			t.Errorf("itoa(%d) = %q, want %q", n, got, want)
		}
	}
}
