package git

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"git-prune/internal/branches"
)

func TestParseForEachRef_Valid(t *testing.T) {
	in := strings.Join([]string{
		"a81c9f2b1f9a8e1d1c2b3a4b5c6d7e8f9a0b1c2d\torigin/main\t2026-03-11T15:32:00-07:00",
		"b81c9f2b1f9a8e1d1c2b3a4b5c6d7e8f9a0b1c2e\torigin/feature/foo\t2026-04-01T09:00:00+00:00",
		"c81c9f2b1f9a8e1d1c2b3a4b5c6d7e8f9a0b1c2f\torigin/HEAD\t2026-05-01T12:00:00Z",
	}, "\n")
	got, err := ParseForEachRef(in, "origin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 branches, got %d", len(got))
	}
	if got[0].Name != "main" {
		t.Errorf("branch 0 name: got %q, want %q", got[0].Name, "main")
	}
	if got[0].SHA != "a81c9f2b1f9a8e1d1c2b3a4b5c6d7e8f9a0b1c2d" {
		t.Errorf("branch 0 sha: got %q", got[0].SHA)
	}
	wantTime := time.Date(2026, 3, 11, 22, 32, 0, 0, time.UTC)
	if !got[0].LastCommitAt.Equal(wantTime) {
		t.Errorf("branch 0 time: got %v, want %v", got[0].LastCommitAt, wantTime)
	}
	if got[2].Name != "HEAD" {
		t.Errorf("branch 2 name: got %q, want %q", got[2].Name, "HEAD")
	}
}

func TestParseForEachRef_SkipsMalformed(t *testing.T) {
	in := strings.Join([]string{
		"a81c9f2b1f9a8e1d1c2b3a4b5c6d7e8f9a0b1c2d\torigin/main\t2026-03-11T15:32:00Z",
		"junk-line-without-tabs",
		"\t\t",
		"a81c9f2b1f9a8e1d1c2b3a4b5c6d7e8f9a0b1c2d\torigin/feature/x\t2026-03-11T15:32:00Z",
	}, "\n")
	got, err := ParseForEachRef(in, "origin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 valid branches, got %d", len(got))
	}
}

func TestParseForEachRef_StripsRemotePrefix(t *testing.T) {
	in := "sha1234567890abcdef1234567890abcdef123456\tupstream/feature/y\t2026-01-01T00:00:00Z"
	got, err := ParseForEachRef(in, "upstream")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1, got %d", len(got))
	}
	if got[0].Name != "feature/y" {
		t.Errorf("name: got %q, want %q", got[0].Name, "feature/y")
	}
	if got[0].Remote != "upstream" {
		t.Errorf("remote: got %q, want %q", got[0].Remote, "upstream")
	}
}

func TestParseISO8601_Variants(t *testing.T) {
	cases := []struct {
		in   string
		want time.Time
	}{
		{"2026-03-11T15:32:00-07:00", time.Date(2026, 3, 11, 22, 32, 0, 0, time.UTC)},
		{"2026-03-11T15:32:00+00:00", time.Date(2026, 3, 11, 15, 32, 0, 0, time.UTC)},
		{"2026-03-11T15:32:00Z", time.Date(2026, 3, 11, 15, 32, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		got, err := parseISO8601(c.in)
		if err != nil {
			t.Errorf("parseISO8601(%q): %v", c.in, err)
			continue
		}
		if !got.Equal(c.want) {
			t.Errorf("parseISO8601(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// --- fakeGitClient for business-logic tests ---

type fakeGitClient struct {
	repoRootFn         func(context.Context) (string, error)
	fetchFn            func(context.Context, string, bool) error
	listFn             func(context.Context, string) ([]branches.Branch, error)
	defaultBranchFn    func(context.Context, string) (string, error)
	isMergedFn         func(context.Context, string, string) (bool, error)
	lastCommitTimeFn   func(context.Context, string) (time.Time, error)
	revParseFn         func(context.Context, string) (string, error)
	pushDeleteFn       func(context.Context, string, string) error
	remotePruneFn      func(context.Context, string) error

	lastArgs    []string
	calls       []string
	recordedCmd []string
}

func (f *fakeGitClient) RepoRoot(ctx context.Context) (string, error) {
	f.calls = append(f.calls, "RepoRoot")
	return f.repoRootFn(ctx)
}
func (f *fakeGitClient) Fetch(ctx context.Context, remote string, prune bool) error {
	f.calls = append(f.calls, "Fetch")
	return f.fetchFn(ctx, remote, prune)
}
func (f *fakeGitClient) ListRemoteBranches(ctx context.Context, remote string) ([]branches.Branch, error) {
	f.calls = append(f.calls, "ListRemoteBranches")
	return f.listFn(ctx, remote)
}
func (f *fakeGitClient) DefaultBranch(ctx context.Context, remote string) (string, error) {
	f.calls = append(f.calls, "DefaultBranch")
	return f.defaultBranchFn(ctx, remote)
}
func (f *fakeGitClient) IsMerged(ctx context.Context, branch, base string) (bool, error) {
	f.calls = append(f.calls, "IsMerged")
	return f.isMergedFn(ctx, branch, base)
}
func (f *fakeGitClient) LastCommitTime(ctx context.Context, ref string) (time.Time, error) {
	f.calls = append(f.calls, "LastCommitTime")
	return f.lastCommitTimeFn(ctx, ref)
}
func (f *fakeGitClient) RevParse(ctx context.Context, ref string) (string, error) {
	f.calls = append(f.calls, "RevParse")
	return f.revParseFn(ctx, ref)
}
func (f *fakeGitClient) PushDelete(ctx context.Context, remote, branch string) error {
	f.calls = append(f.calls, "PushDelete")
	return f.pushDeleteFn(ctx, remote, branch)
}
func (f *fakeGitClient) RemotePrune(ctx context.Context, remote string) error {
	f.calls = append(f.calls, "RemotePrune")
	return f.remotePruneFn(ctx, remote)
}

func TestErrCommandFailed_Error(t *testing.T) {
	e := &ErrCommandFailed{
		Args:    []string{"push", "origin", "--delete", "feature/foo"},
		Stderr:  "remote rejected\n",
		ExitErr: errors.New("exit 1"),
	}
	got := e.Error()
	if !strings.Contains(got, "push origin --delete feature/foo") {
		t.Errorf("error message missing args: %q", got)
	}
	if !strings.Contains(got, "remote rejected") {
		t.Errorf("error message missing stderr: %q", got)
	}
}

// TestClient_InterfaceCompilation ensures the fake satisfies the interface.
func TestClient_InterfaceCompilation(t *testing.T) {
	var _ Client = (*fakeGitClient)(nil)
	var _ Client = (*ExecClient)(nil)
}

func TestFakeGitClient_Dispatch(t *testing.T) {
	now := time.Now().UTC()
	f := &fakeGitClient{
		repoRootFn: func(context.Context) (string, error) { return "/tmp/repo", nil },
		listFn: func(_ context.Context, _ string) ([]branches.Branch, error) {
			return []branches.Branch{{Name: "x", SHA: "abc", LastCommitAt: now, Remote: "origin"}}, nil
		},
	}
	if _, err := f.RepoRoot(context.Background()); err != nil {
		t.Fatalf("RepoRoot: %v", err)
	}
	bs, err := f.ListRemoteBranches(context.Background(), "origin")
	if err != nil {
		t.Fatalf("ListRemoteBranches: %v", err)
	}
	if !reflect.DeepEqual(bs[0].Name, "x") {
		t.Errorf("name: %q", bs[0].Name)
	}
	if !reflect.DeepEqual(f.calls, []string{"RepoRoot", "ListRemoteBranches"}) {
		t.Errorf("calls: %v", f.calls)
	}
}
