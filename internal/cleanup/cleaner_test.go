package cleanup

import (
	"context"
	"errors"
	"testing"
	"time"

	"git-prune/internal/branches"
	"git-prune/internal/git"
	"git-prune/internal/output"
)

// recordingGit lets a test pre-program responses for RevParse and PushDelete
// while passing through all other Client methods as no-ops. We embed
// baseGit to keep the interface satisfied without re-implementing every
// method in each test.
type recordingGit struct {
	baseGit
	revParseFn   func(context.Context, string) (string, error)
	pushDeleteFn func(context.Context, string, string) error
}

func (r *recordingGit) RevParse(ctx context.Context, ref string) (string, error) {
	if r.revParseFn != nil {
		return r.revParseFn(ctx, ref)
	}
	return "", errors.New("recordingGit: RevParse not programmed")
}

func (r *recordingGit) PushDelete(ctx context.Context, remote, branch string) error {
	if r.pushDeleteFn != nil {
		return r.pushDeleteFn(ctx, remote, branch)
	}
	return nil
}

// baseGit is a no-op stub for every Client method that isn't relevant to
// the cleaner. Returning the zero values is fine because the cleaner
// never calls them.
type baseGit struct{}

func (baseGit) Fetch(context.Context, string, bool) error    { return nil }
func (baseGit) ListRemoteBranches(context.Context, string) ([]branches.Branch, error) {
	return nil, nil
}
func (baseGit) DefaultBranch(context.Context, string) (string, error) {
	return "", nil
}
func (baseGit) IsMerged(context.Context, string, string) (bool, error) {
	return false, nil
}
func (baseGit) LastCommitTime(context.Context, string) (time.Time, error) {
	return time.Time{}, nil
}
func (baseGit) RepoRoot(context.Context) (string, error)           { return "", nil }
func (baseGit) RemotePrune(context.Context, string) error          { return nil }

// Compile-time interface check.
var _ git.Client = (*recordingGit)(nil)

func TestCleaner_DeletesAll(t *testing.T) {
	g := &recordingGit{
		revParseFn: func(_ context.Context, ref string) (string, error) {
			switch ref {
			case "refs/remotes/origin/feature/a":
				return "aaaaaaa", nil
			case "refs/remotes/origin/feature/b":
				return "bbbbbbb", nil
			}
			return "", errors.New("unexpected ref: " + ref)
		},
	}
	c := New(g)
	selected := []branches.Candidate{
		{Branch: branches.Branch{Remote: "origin", Name: "feature/a", SHA: "aaaaaaa"}},
		{Branch: branches.Branch{Remote: "origin", Name: "feature/b", SHA: "bbbbbbb"}},
	}
	res, err := c.Delete(context.Background(), "origin", selected)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(res.Deleted) != 2 {
		t.Errorf("Deleted len = %d, want 2", len(res.Deleted))
	}
	if len(res.Skipped) != 0 || len(res.Failed) != 0 {
		t.Errorf("expected no skips/failures; got skipped=%d failed=%d", len(res.Skipped), len(res.Failed))
	}
}

func TestCleaner_SkipsOnSHAChange(t *testing.T) {
	g := &recordingGit{
		revParseFn: func(_ context.Context, _ string) (string, error) {
			return "different-sha", nil
		},
	}
	c := New(g)
	selected := []branches.Candidate{
		{Branch: branches.Branch{Remote: "origin", Name: "feature/a", SHA: "aaaaaaa"}},
	}
	res, err := c.Delete(context.Background(), "origin", selected)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(res.Deleted) != 0 {
		t.Errorf("expected 0 deleted, got %d", len(res.Deleted))
	}
	if len(res.Skipped) != 1 {
		t.Fatalf("expected 1 skipped, got %d", len(res.Skipped))
	}
	if res.Skipped[0].Branch.Name != "feature/a" {
		t.Errorf("skipped name = %q", res.Skipped[0].Branch.Name)
	}
	if res.Skipped[0].Reason == "" {
		t.Errorf("expected non-empty skip reason")
	}
}

func TestCleaner_PartialFailure(t *testing.T) {
	g := &recordingGit{
		revParseFn: func(_ context.Context, ref string) (string, error) {
			switch ref {
			case "refs/remotes/origin/feature/a":
				return "aaaaaaa", nil
			case "refs/remotes/origin/feature/b":
				return "bbbbbbb", nil
			}
			return "", errors.New("unexpected")
		},
		pushDeleteFn: func(_ context.Context, _ string, branch string) error {
			if branch == "feature/b" {
				return errors.New("remote rejected")
			}
			return nil
		},
	}
	c := New(g)
	selected := []branches.Candidate{
		{Branch: branches.Branch{Remote: "origin", Name: "feature/a", SHA: "aaaaaaa"}},
		{Branch: branches.Branch{Remote: "origin", Name: "feature/b", SHA: "bbbbbbb"}},
	}
	res, err := c.Delete(context.Background(), "origin", selected)
	if err == nil {
		t.Errorf("expected non-nil error for partial failure")
	}
	if len(res.Deleted) != 1 || res.Deleted[0].Branch.Name != "feature/a" {
		t.Errorf("Deleted = %v, want [feature/a]", namesOf(res.Deleted))
	}
	if len(res.Failed) != 1 || res.Failed[0].Branch.Name != "feature/b" {
		t.Errorf("Failed = %v, want [feature/b]", namesOfFailed(res.Failed))
	}
}

func TestCleaner_SkipsMissingRef(t *testing.T) {
	g := &recordingGit{
		revParseFn: func(_ context.Context, _ string) (string, error) {
			return "", errors.New("unknown revision")
		},
	}
	c := New(g)
	selected := []branches.Candidate{
		{Branch: branches.Branch{Remote: "origin", Name: "feature/a", SHA: "aaaaaaa"}},
	}
	res, _ := c.Delete(context.Background(), "origin", selected)
	if len(res.Skipped) != 1 {
		t.Errorf("expected skip on missing ref, got %+v", res)
	}
	if len(res.Deleted) != 0 {
		t.Errorf("expected no deletions")
	}
}

func namesOf(cs []branches.Candidate) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Branch.Name)
	}
	return out
}

func namesOfFailed(fs []output.FailedBranch) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Branch.Name)
	}
	return out
}

// failedBranch is intentionally removed; tests now use output.FailedBranch directly.
// (kept as a comment to make the intent explicit)
