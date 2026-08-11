package git

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// requireGit skips the test if `git` is not available in PATH.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found in PATH")
	}
}

// TestExecClient_RepoRoot is an end-to-end test against a real temp repo.
func TestExecClient_RepoRoot(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	run("init", "-q", "--initial-branch=main")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	// Make a commit so HEAD resolves.
	if err := exec.Command("git", "-C", dir, "commit", "--allow-empty", "-q", "-m", "init").Run(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	c := NewExecClient(dir)
	got, err := c.RepoRoot(context.Background())
	if err != nil {
		t.Fatalf("RepoRoot: %v", err)
	}
	// Compare canonical paths to avoid symlink quirks.
	abs, _ := filepath.Abs(dir)
	if !pathsEqual(got, abs) {
		t.Errorf("RepoRoot = %q, want %q", got, abs)
	}
}

func pathsEqual(a, b string) bool {
	ap, _ := filepath.EvalSymlinks(a)
	bp, _ := filepath.EvalSymlinks(b)
	return ap == bp
}
