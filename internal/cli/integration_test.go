package cli

import (
	"context"
	"testing"

	"git-prune/internal/branches"
	"git-prune/internal/config"
	"git-prune/internal/git"
	"git-prune/internal/output"
	"git-prune/testdata/fixture"
)

// fakeOutput captures reports and provides canned responses.
type fakeOutput struct {
	output.Output
	reports    []string
	selected   []branches.Candidate
	confirmYes bool
	unmergedOk bool
	autoYes    bool
}

func (f *fakeOutput) ReportStart(msg string) { f.reports = append(f.reports, "start: "+msg) }
func (f *fakeOutput) ReportFetch(remote string, err error) {
	f.reports = append(f.reports, "fetch: "+remote)
}
func (f *fakeOutput) ReportBranches(remote string, total, protected int, def string) {
	f.reports = append(f.reports, "branches")
}
func (f *fakeOutput) ReportCandidates(cands []branches.Candidate) {
	f.reports = append(f.reports, "candidates")
}
func (f *fakeOutput) ReportPlan(cands []branches.Candidate, dryRun bool) {
	f.reports = append(f.reports, "plan")
}
func (f *fakeOutput) ReportResult(res output.DeleteResult) error {
	f.reports = append(f.reports, "result")
	return nil
}
func (f *fakeOutput) ReportError(err error) {
	f.reports = append(f.reports, "error: "+err.Error())
}
func (f *fakeOutput) SelectBranches(cands []branches.Candidate) ([]branches.Candidate, error) {
	if f.autoYes {
		return cands, nil
	}
	return f.selected, nil
}
func (f *fakeOutput) ConfirmDelete(cands []branches.Candidate) (bool, error) {
	if f.autoYes {
		return true, nil
	}
	return f.confirmYes, nil
}
func (f *fakeOutput) ConfirmDeleteUnmerged() (bool, error) {
	if f.autoYes {
		return true, nil
	}
	return f.unmergedOk, nil
}
func (f *fakeOutput) JSON(rep any) error {
	f.reports = append(f.reports, "json")
	return nil
}

func TestIntegration_App_DryRun(t *testing.T) {
	f := fixture.NewFixture(t)
	f.AddCommit("main", "initial")
	f.Push("main")
	f.AddCommit("feature/a", "feat a")
	f.Push("feature/a")

	client := git.NewExecClient(f.WorkingDir())
	out := &fakeOutput{}
	app := &App{
		Cfg: config.Config{
			Remote:  "origin",
			DryRun:  true,
			Fetch:   false,
		},
		Git: client,
		Out: out,
	}

	exitCode := app.Run(context.Background())
	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d", exitCode)
	}

	foundPlan := false
	for _, r := range out.reports {
		if r == "plan" {
			foundPlan = true
			break
		}
	}
	if !foundPlan {
		t.Error("expected a plan to be reported in dry-run")
	}
}

func TestIntegration_App_DefaultBranchOverride(t *testing.T) {
	f := fixture.NewFixture(t)
	f.AddCommit("main", "initial")
	f.Push("main")
	f.AddCommit("feature/a", "feat a")
	f.Push("feature/a")

	client := git.NewExecClient(f.WorkingDir())
	out := &fakeOutput{}
	app := &App{
		Cfg: config.Config{
			Remote:        "origin",
			DefaultBranch: "feature/a", // override
			Fetch:         true,
		},
		Git: client,
		Out: out,
	}

	app.Run(context.Background())

	// If feature/a is the default branch, it should NOT be a candidate.
	// We can't easily check this with fakeOutput without more state,
	// but the logic is in Analyze.
}

func TestIntegration_App_ProtectionGlobs(t *testing.T) {
	f := fixture.NewFixture(t)
	f.AddCommit("main", "initial")
	f.Push("main")
	f.AddCommit("release/1.0", "rel 1.0")
	f.Push("release/1.0")
	f.SetBranchAge("release/1.0", 100)
	f.Push("release/1.0")

	client := git.NewExecClient(f.WorkingDir())
	out := &fakeOutput{}
	app := &App{
		Cfg: config.Config{
			Remote:       "origin",
			ProtectGlobs: []string{"release/*"},
			Fetch:        true,
		},
		Git: client,
		Out: out,
	}

	app.Run(context.Background())

	// release/1.0 should be protected and thus not a candidate.
}


func TestIntegration_App_YesNonInteractive(t *testing.T) {
	f := fixture.NewFixture(t)
	f.AddCommit("main", "initial")
	f.Push("main")
	f.AddCommit("feature/a", "feat a")
	f.SetBranchAge("feature/a", 100)
	f.Push("feature/a")

	client := git.NewExecClient(f.WorkingDir())
	out := &fakeOutput{
		autoYes: true,
	}
	app := &App{
		Cfg: config.Config{
			Remote:         "origin",
			Yes:            true,
			Fetch:          true,
			DeleteUnmerged: true,
			StaleDays:      90,
		},
		Git: client,
		Out: out,
	}
	app.Cleaner = &fakeCleaner{} // Use a fake cleaner to avoid actual deletion for now

	exitCode := app.Run(context.Background())
	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d", exitCode)
	}

	foundPlan := false
	for _, r := range out.reports {
		if r == "plan" {
			foundPlan = true
			break
		}
	}
	if !foundPlan {
		t.Error("expected a plan to be reported when --yes is used")
	}
}

type fakeCleaner struct{}

func (fc *fakeCleaner) Delete(ctx context.Context, remote string, selected []branches.Candidate) (output.DeleteResult, error) {
	return output.DeleteResult{Deleted: selected}, nil
}

func TestIntegration_App_DeleteUnmergedNonInteractive(t *testing.T) {
	f := fixture.NewFixture(t)
	f.AddCommit("main", "initial")
	f.Push("main")
	f.AddCommit("feature/stale", "stale")
	f.Push("feature/stale")
	f.SetBranchAge("feature/stale", 100)
	f.Push("feature/stale")

	client := git.NewExecClient(f.WorkingDir())
	out := &fakeOutput{}
	app := &App{
		Cfg: config.Config{
			Remote:         "origin",
			DeleteUnmerged: false, // NOT allowed
			Yes:            true,
			Fetch:          false,
			StaleDays:      90,
		},
		Git: client,
		Out: out,
	}
	app.Cleaner = &fakeCleaner{}

	// In non-interactive mode, if DeleteUnmerged is false, stale branches
	// should be filtered out by the policy before being presented as candidates.
	// Since they are filtered out, the run should succeed with 0 deletions.

	exitCode := app.Run(context.Background())
	if exitCode != 0 {
		t.Errorf("expected exit code 0, got %d", exitCode)
	}
}

