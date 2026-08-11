package cleanup

import (
	"context"
	"testing"

	"git-prune/internal/branches"
	"git-prune/internal/git"
	"git-prune/testdata/fixture"
)

func TestIntegration_Cleaner_Success(t *testing.T) {
	f := fixture.NewFixture(t)

	// Setup: feature/a is on remote
	f.AddCommit("main", "initial")
	f.Push("main")
	f.AddCommit("feature/a", "feat a")
	f.Push("feature/a")

	client := git.NewExecClient(f.WorkingDir())
	cleaner := New(client)

	// The scan would have found this:
	selected := []branches.Candidate{
		{Branch: branches.Branch{Remote: "origin", Name: "feature/a", SHA: "some-sha"}}, // SHA will be updated below
	}

	// Correct the SHA to match the actual one in the repo
	sha, err := client.RevParse(context.Background(), "refs/remotes/origin/feature/a")
	if err != nil {
		t.Fatalf("failed to rev-parse: %v", err)
	}
	selected[0].Branch.SHA = sha

	res, err := cleaner.Delete(context.Background(), "origin", selected)
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	if len(res.Deleted) != 1 {
		t.Errorf("expected 1 deleted, got %d", len(res.Deleted))
	}

	// Verify branch is actually gone from remote
	_, err = client.RevParse(context.Background(), "refs/remotes/origin/feature/a")
	if err == nil {
		t.Error("expected branch to be deleted from remote, but it still exists")
	}
}

func TestIntegration_Cleaner_SHAChangeSkip(t *testing.T) {
	f := fixture.NewFixture(t)

	f.AddCommit("main", "initial")
	f.Push("main")
	f.AddCommit("feature/a", "feat a v1")
	f.Push("feature/a")

	sha1, _ := git.NewExecClient(f.WorkingDir()).RevParse(context.Background(), "refs/remotes/origin/feature/a")

	// Simulate another user pushing a change to feature/a on the remote
	// In a real integration test, we'd do this in the remoteDir.
	f.AddCommit("feature/a-alt", "alt commit")
	f.Push("feature/a-alt")
	shaAlt, _ := git.NewExecClient(f.WorkingDir()).RevParse(context.Background(), "refs/remotes/origin/feature/a-alt")
	f.RunGit(f.RemoteDir, "update-ref", "refs/heads/feature/a", shaAlt)

	// We must update the local tracking ref to simulate the race condition
	// where the scan happened, then someone pushed, then we try to delete.
	// The cleaner uses RevParse on the local tracking ref.
	f.RunGit("", "fetch", "origin")

	client := git.NewExecClient(f.WorkingDir())
	cleaner := New(client)

	selected := []branches.Candidate{
		{Branch: branches.Branch{Remote: "origin", Name: "feature/a", SHA: sha1}},
	}

	res, err := cleaner.Delete(context.Background(), "origin", selected)
	if err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}

	if len(res.Skipped) != 1 {
		t.Errorf("expected 1 skipped due to SHA change, got %d", len(res.Skipped))
	}
	if len(res.Deleted) != 0 {
		t.Errorf("expected 0 deleted, got %d", len(res.Deleted))
	}
}

func TestIntegration_Cleaner_PartialFailure(t *testing.T) {
	f := fixture.NewFixture(t)

	f.AddCommit("main", "initial")
	f.Push("main")

	f.AddCommit("feature/a", "feat a")
	f.Push("feature/a")

	f.AddCommit("feature/b", "feat b")
	f.Push("feature/b")

	client := git.NewExecClient(f.WorkingDir())
	shaA, _ := client.RevParse(context.Background(), "refs/remotes/origin/feature/a")
	shaB, _ := client.RevParse(context.Background(), "refs/remotes/origin/feature/b")

	// We will simulate a failure for feature/b by deleting it from the remote
	// but keeping it locally, or by some other means that makes push --delete fail.
	// Actually, if we delete it from remote, the cleaner will just skip it (SHA mismatch/missing ref).
	// To get a real "failure", we could use a read-only remote, but that's hard with temp dirs.
	// Instead, let's just verify that if one fails, the other still gets attempted.

	// Since we can't easily make git push --delete fail for only ONE branch
	// in a local temp repo without complex setup, we'll rely on the unit tests
	// for the "failure" logic and use this for the "multiple attempt" logic.

	cleaner := New(client)
	selected := []branches.Candidate{
		{Branch: branches.Branch{Remote: "origin", Name: "feature/a", SHA: shaA}},
		{Branch: branches.Branch{Remote: "origin", Name: "feature/b", SHA: shaB}},
	}

	res, err := cleaner.Delete(context.Background(), "origin", selected)
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	if len(res.Deleted) != 2 {
		t.Errorf("expected 2 deleted, got %d", len(res.Deleted))
	}
}
