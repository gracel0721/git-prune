package fixture

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Fixture provides a managed environment with a bare remote and a clone.
type Fixture struct {
	t          *testing.T
	RemoteDir  string
	LocalDir   string
	RemoteName string
}

// NewFixture sets up a bare remote and a clone in temporary directories.
func NewFixture(t *testing.T) *Fixture {
	t.Helper()

	tmp := t.TempDir()
	remoteDir := filepath.Join(tmp, "remote")
	localDir := filepath.Join(tmp, "local")
	remoteName := "origin"

	f := &Fixture{
		t:          t,
		RemoteDir:  remoteDir,
		LocalDir:   localDir,
		RemoteName: remoteName,
	}

	// 1. Create bare remote
	if err := os.MkdirAll(remoteDir, 0755); err != nil {
		t.Fatalf("failed to create remote dir: %v", err)
	}
	f.RunGit(remoteDir, "init", "--bare")

	// 2. Clone it
	f.RunGit(tmp, "clone", remoteDir, localDir)

	return f
}

// RunGit executes a git command. If dir is empty, it uses the local directory.
func (f *Fixture) RunGit(dir string, args ...string) string {
	f.t.Helper()
	if dir == "" {
		dir = f.LocalDir
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v failed: %v\nOutput: %s", args, err, string(out))
	}
	return string(out)
}

// AddCommit creates a commit on the specified branch.
// If the branch doesn't exist, it's created from the current HEAD.
func (f *Fixture) AddCommit(branch, msg string) {
	f.t.Helper()

	// Ensure we are on the branch
	f.RunGit("", "checkout", "-B", branch)

	// Create a file to change
	filename := fmt.Sprintf("file_%s.txt", branch)
	filename = strings.ReplaceAll(filename, "/", "_")
	content := fmt.Sprintf("content for %s", msg)
	if err := os.WriteFile(filepath.Join(f.LocalDir, filename), []byte(content), 0644); err != nil {
		f.t.Fatalf("failed to write file: %v", err)
	}


	f.RunGit("", "add", ".")
	f.RunGit("", "commit", "-m", msg)
}

// Push pushes the specified branch to the remote.
func (f *Fixture) Push(branch string) {
	f.t.Helper()
	f.RunGit("", "push", f.RemoteName, branch)
}

// MergeInto merges src into target.
func (f *Fixture) MergeInto(target, src string) {
	f.t.Helper()
	f.RunGit("", "checkout", target)
	f.RunGit("", "merge", src)
}

// SetBranchAge stamps a commit on the branch with a specific date.
func (f *Fixture) SetBranchAge(branch string, days int) {
	f.t.Helper()
	f.RunGit("", "checkout", branch)

	filename := "age_stamp.txt"
	if err := os.WriteFile(filepath.Join(f.LocalDir, filename), []byte("stamping age"), 0644); err != nil {
		f.t.Fatalf("failed to write file: %v", err)
	}
	f.RunGit("", "add", ".")

	// Set author and committer dates to X days ago
	date := time.Now().AddDate(0, 0, -days).Format(time.RFC3339)

	cmd := exec.Command("git", "commit", "-m", "stale commit")
	cmd.Dir = f.LocalDir
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("GIT_AUTHOR_DATE=%s", date),
		fmt.Sprintf("GIT_COMMITTER_DATE=%s", date),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git commit failed: %v\nOutput: %s", err, string(out))
	}
}

// DeleteRemoteBranch removes a branch from the remote.
func (f *Fixture) DeleteRemoteBranch(branch string) {
	f.t.Helper()
	f.RunGit("", "push", f.RemoteName, "--delete", branch)
}

// WorkingDir returns the path to the cloned repository.
func (f *Fixture) WorkingDir() string {
	return f.LocalDir
}
