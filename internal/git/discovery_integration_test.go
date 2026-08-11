package git

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git-prune/internal/branches"
)

// TestExecClient_DiscoveryEndToEnd sets up a bare remote + clone, pushes
// branches, fetches, and exercises the discovery methods.
func TestExecClient_DiscoveryEndToEnd(t *testing.T) {
	requireGit(t)

	// 1. Bare remote.
	bare := t.TempDir()
	if out, err := exec.Command("git", "init", "--bare", "-q", bare).CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v\n%s", err, out)
	}

	// 2. Clone.
	work := t.TempDir()
	if out, err := exec.Command("git", "clone", "-q", bare, work).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	runIn := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
		}
	}
	runIn(work, "config", "user.email", "test@example.com")
	runIn(work, "config", "user.name", "Test")

	// Set up a master branch with an initial commit so the bare remote has
	// something concrete to track.
	if err := exec.Command("git", "-C", work, "commit", "--allow-empty", "-q", "-m", "init").Run(); err != nil {
		t.Fatalf("init commit: %v", err)
	}
	runIn(work, "branch", "-m", "master")
	runIn(work, "push", "-u", "-q", "origin", "master")

	// 3. Create branches and push.
	for _, b := range []string{"feature/alpha", "feature/beta", "fix/gamma"} {
		runIn(work, "checkout", "-q", "master")
		runIn(work, "checkout", "-q", "-b", b)
		if err := exec.Command("git", "-C", work, "commit", "--allow-empty", "-q", "-m", "tip of "+b).Run(); err != nil {
			t.Fatalf("commit on %s: %v", b, err)
		}
		runIn(work, "push", "-q", "-u", "origin", b)
	}

	// 4. Test discovery.
	c := NewExecClient(work)
	ctx := context.Background()

	branches, err := c.ListRemoteBranches(ctx, "origin")
	if err != nil {
		t.Fatalf("ListRemoteBranches: %v", err)
	}
	// We expect 4 tracking refs: develop, feature/alpha, feature/beta, fix/gamma,
	// plus possibly HEAD. We don't enforce exact count (depends on whether HEAD
	// is set) but we verify all named branches are present.
	want := map[string]bool{"master": false, "feature/alpha": false, "feature/beta": false, "fix/gamma": false}
	for _, b := range branches {
		if _, ok := want[b.Name]; ok {
			want[b.Name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("expected to find %q in remote branches; got: %v", name, namesOf(branches))
		}
	}

	// 5. Default branch — symbolic-ref points at the remote's HEAD.
	def, err := c.DefaultBranch(ctx, "origin")
	if err != nil {
		t.Fatalf("DefaultBranch: %v", err)
	}
	if def != "master" {
		t.Errorf("DefaultBranch = %q, want %q", def, "master")
	}

	// 6. LastCommitTime / RevParse on a known branch.
	t1, err := c.LastCommitTime(ctx, "origin/feature/alpha")
	if err != nil {
		t.Fatalf("LastCommitTime: %v", err)
	}
	if time.Since(t1) > 5*time.Minute {
		t.Errorf("LastCommitTime is suspiciously old: %v", t1)
	}
	sha, err := c.RevParse(ctx, "origin/feature/alpha")
	if err != nil {
		t.Fatalf("RevParse: %v", err)
	}
	if len(sha) < 7 {
		t.Errorf("RevParse returned too-short SHA: %q", sha)
	}

	// 7. IsMerged — feature/alpha was branched from master and has a single
	//    empty commit, so its tip is NOT merged into master. Confirm negative.
	merged, err := c.IsMerged(ctx, "origin/feature/alpha", "origin/master")
	if err != nil {
		t.Fatalf("IsMerged: %v", err)
	}
	if merged {
		t.Errorf("feature branch with unmerged commit should not be merged into master")
	}

	// 8. RepoRoot.
	root, err := c.RepoRoot(ctx)
	if err != nil {
		t.Fatalf("RepoRoot: %v", err)
	}
	abs, _ := filepath.Abs(work)
	if !pathsEqual(root, abs) {
		t.Errorf("RepoRoot = %q, want %q", root, abs)
	}

	// 9. PushDelete — make a disposable branch and delete it.
	runIn(work, "checkout", "-q", "master")
	runIn(work, "checkout", "-q", "-b", "feature/disposable")
	if err := exec.Command("git", "-C", work, "commit", "--allow-empty", "-q", "-m", "disposable").Run(); err != nil {
		t.Fatalf("disposable commit: %v", err)
	}
	runIn(work, "push", "-q", "-u", "origin", "feature/disposable")
	if err := c.PushDelete(ctx, "origin", "feature/disposable"); err != nil {
		t.Fatalf("PushDelete: %v", err)
	}
	// Verify it's gone.
	if out, err := exec.Command("git", "-C", work, "ls-remote", "--heads", "origin", "feature/disposable").CombinedOutput(); err != nil {
		t.Fatalf("ls-remote: %v\n%s", err, out)
	} else if strings.TrimSpace(string(out)) != "" {
		t.Errorf("expected no refs for feature/disposable, got: %s", out)
	}

	// 10. RemotePrune — should succeed (no-op when nothing to prune).
	if err := c.RemotePrune(ctx, "origin"); err != nil {
		t.Errorf("RemotePrune: %v", err)
	}
}

func namesOf(bs []branches.Branch) []string {
	out := make([]string, 0, len(bs))
	for _, b := range bs {
		out = append(out, b.Name)
	}
	return out
}
