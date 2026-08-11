package cli

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"git-prune/internal/config"
	"git-prune/internal/git"
	"git-prune/internal/output"
)

// TestApp_DryRun_DoesNotDelete is the Phase 4 first-milestone gate: run
// the full App with --dry-run against a real temp repo, assert the merged
// branch is reported as a candidate, AND the remote still has the branch.
func TestApp_DryRun_DoesNotDelete(t *testing.T) {
	requireGit(t)

	// 1. Bare remote + clone with one merged branch + one unmerged branch.
	bare := t.TempDir()
	if out, err := exec.Command("git", "init", "--bare", "-q", bare).CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v\n%s", err, out)
	}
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
	if err := exec.Command("git", "-C", work, "commit", "--allow-empty", "-q", "-m", "init").Run(); err != nil {
		t.Fatalf("init commit: %v", err)
	}
	runIn(work, "branch", "-m", "main")
	runIn(work, "push", "-u", "-q", "origin", "main")

	// Merged branch: branch off, commit, merge back into main, push.
	runIn(work, "checkout", "-q", "-b", "feature/merged")
	if err := exec.Command("git", "-C", work, "commit", "--allow-empty", "-q", "-m", "tip").Run(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	runIn(work, "push", "-u", "-q", "origin", "feature/merged")
	runIn(work, "checkout", "-q", "main")
	runIn(work, "merge", "--no-ff", "-q", "feature/merged", "-m", "merge")
	runIn(work, "push", "-q", "origin", "main")

	// 2. Run the App with --dry-run.
	client := git.NewExecClient(work)
	outBuf := &bytes.Buffer{}
	errBuf := &bytes.Buffer{}
	out := output.NewCLI()
	out.Out = outBuf
	out.Err = errBuf
	out.JSONStream = outBuf
	out.DryRun = true
	out.Color = false

	cfg := config.Default()
	cfg.Fetch = false
	cfg.DryRun = true
	cfg.Now = time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)

	app := &App{
		Cfg:     cfg,
		Git:     client,
		Out:     out,
		Cleaner: nil, // no destructive code in Phase 4
	}
	code := app.Run(context.Background())
	if code != 0 {
		t.Fatalf("Run returned %d, want 0. stderr: %s", code, errBuf.String())
	}

	// 3. Assert output mentions the merged branch as a candidate.
	combined := outBuf.String() + errBuf.String()
	if !strings.Contains(combined, "feature/merged") {
		t.Errorf("expected feature/merged in candidates. output:\n%s", combined)
	}
	if !strings.Contains(combined, "DRY RUN") {
		t.Errorf("expected DRY RUN banner. output:\n%s", combined)
	}

	// 4. Assert the remote still has the branch.
	ls, err := exec.Command("git", "-C", work, "ls-remote", "--heads", "origin", "feature/merged").CombinedOutput()
	if err != nil {
		t.Fatalf("ls-remote: %v\n%s", err, ls)
	}
	if !strings.Contains(string(ls), "refs/heads/feature/merged") {
		t.Errorf("feature/merged should still exist on remote; ls-remote output:\n%s", ls)
	}
}
