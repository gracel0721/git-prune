// Package cli wires together the Git client, branch analyzer, policy, and
// output. The App is the single entry point for a git-prune run.
package cli

import (
	"context"
	"errors"
	"fmt"

	"git-prune/internal/branches"
	"git-prune/internal/config"
	"git-prune/internal/git"
	"git-prune/internal/output"
)

// App holds the resolved components for a run. It is constructed by
// internal/cli/args.go and executed by main.
type App struct {
	Cfg     config.Config
	Git     git.Client
	Out     output.Output
	// Cleaner is set in Phase 5; nil in Phase 4 means destructive
	// deletion is not available (the App will still run end-to-end and
	// report the plan, but will not actually delete).
	Cleaner Cleaner
}

// Cleaner is the destructive side of the tool. Defined here as a small
// interface so tests can inject a fake without depending on the cleanup
// package directly. The real implementation lives in internal/cleanup.
type Cleaner interface {
	Delete(ctx context.Context, remote string, selected []branches.Candidate) (output.DeleteResult, error)
}

// Run is the single entry point. It executes the full scan-and-delete
// (or scan-only) flow and returns the process exit code.
func (a *App) Run(ctx context.Context) int {
	cfg := a.Cfg

	// 1. Fetch.
	if cfg.Fetch {
		a.Out.ReportStart(fmt.Sprintf("Fetching %s...", cfg.Remote))
		if err := a.Git.Fetch(ctx, cfg.Remote, true); err != nil {
			a.Out.ReportFetch(cfg.Remote, err)
		} else {
			a.Out.ReportFetch(cfg.Remote, nil)
		}
	}

	// 2. Default branch.
	defBranch, err := a.Git.DefaultBranch(ctx, cfg.Remote)
	if err != nil {
		if cfg.DefaultBranch != "" {
			defBranch = cfg.DefaultBranch
		} else {
			a.Out.ReportError(fmt.Errorf("could not determine default branch: %w", err))
			return 3
		}
	}
	if cfg.DefaultBranch != "" {
		defBranch = cfg.DefaultBranch
	}

	// 3. Enumerate remote branches.
	allBranches, err := a.Git.ListRemoteBranches(ctx, cfg.Remote)
	if err != nil {
		a.Out.ReportError(fmt.Errorf("list remote branches: %w", err))
		return 1
	}

	// 4. Compute merged set.
	mergedSet := map[string]bool{}
	for _, b := range allBranches {
		if b.Name == defBranch {
			continue
		}
		isMerged, err := a.Git.IsMerged(ctx, b.Name, defBranch)
		if err != nil {
			isMerged = false
		}
		if isMerged {
			mergedSet[b.Name] = true
		}
	}

	// 5. Classify.
	report := branches.Analyze(allBranches, branches.AnalyzeOptions{
		DefaultBranch: defBranch,
		StaleDays:     cfg.StaleDays,
		ProtectGlobs:  cfg.ProtectGlobs,
		Now:           cfg.Now,
		AllowUnmerged: cfg.DeleteUnmerged,
		MergedSet:     mergedSet,
	})

	// 6. Apply policy.
	policy := branches.NewPolicy(cfg.ProtectGlobs, cfg.DeleteUnmerged)
	cands := filterCandidates(policy, report.All)

	protectedCount := 0
	for _, c := range report.All {
		if c.IsProtected {
			protectedCount++
		}
	}

	a.Out.ReportBranches(cfg.Remote, len(report.All), protectedCount, defBranch)
	a.Out.ReportCandidates(cands)

	// Dry-run: print the plan and exit 0.
	if cfg.DryRun {
		a.Out.ReportPlan(cands, true)
		a.Out.ReportResult(output.DeleteResult{})
		return 0
	}

	// 7. Interactive: prompt for selection.
	var selected []branches.Candidate
	if cfg.JSON {
		selected = cands
	} else {
		var err error
		selected, err = a.Out.SelectBranches(cands)
		if err != nil {
			a.Out.ReportError(err)
			return 5
		}
	}
	if len(selected) == 0 {
		if cfg.JSON {
			jsonRep := output.ConvertReport(cfg.Remote, defBranch, report, output.DeleteResult{})
			if err := a.Out.JSON(jsonRep); err != nil {
				a.Out.ReportError(fmt.Errorf("JSON encode error: %w", err))
			}
			return 0
		}
		a.Out.ReportResult(output.DeleteResult{})
		return 0
	}

	// 8. --delete-unmerged extra confirmation.
	if !cfg.Yes {
		hasUnmerged := false
		for _, c := range selected {
			if c.Category == branches.CategoryStale {
				hasUnmerged = true
				break
			}
		}
		if hasUnmerged {
			ok, err := a.Out.ConfirmDeleteUnmerged()
			if err != nil {
				a.Out.ReportError(err)
				return 5
			}
			if !ok {
				a.Out.ReportResult(output.DeleteResult{})
				return 0
			}
		}
	}

	// 9. Final confirm.
	ok, err := a.Out.ConfirmDelete(selected)
	if err != nil {
		a.Out.ReportError(err)
		return 5
	}
	if !ok {
		a.Out.ReportResult(output.DeleteResult{})
		return 0
	}

	// Re-apply policy filter defensively.
	finalSelected := make([]branches.Candidate, 0, len(selected))
	var refused []branches.Candidate
	for _, c := range selected {
		if err := policy.AllowedToDelete(c); err == nil {
			finalSelected = append(finalSelected, c)
		} else {
			refused = append(refused, c)
		}
	}
	if len(refused) > 0 {
		a.Out.ReportStart(fmt.Sprintf("\n%d branches were refused by policy after confirmation:", len(refused)))
		for _, c := range refused {
			a.Out.ReportStart(fmt.Sprintf("  - %s", c.Branch.Name))
		}
	}

	a.Out.ReportPlan(finalSelected, false)

	// 10. Destructive deletion.
	if a.Cleaner == nil {
		a.Out.ReportResult(output.DeleteResult{})
		return 0
	}
	result, err := a.Cleaner.Delete(ctx, cfg.Remote, finalSelected)
	if err != nil {
		a.Out.ReportError(err)
	}

	if cfg.JSON {
		jsonRep := output.ConvertReport(cfg.Remote, defBranch, report, result)
		if err := a.Out.JSON(jsonRep); err != nil {
			a.Out.ReportError(fmt.Errorf("JSON encode error: %w", err))
		}
	} else {
		if err := a.Out.ReportResult(result); err != nil {
			a.Out.ReportError(err)
		}
	}

	for _, f := range result.Failed {
		_ = f
		return 4
	}
	return 0
}

func filterCandidates(p *branches.Policy, all []branches.Candidate) []branches.Candidate {
	out := make([]branches.Candidate, 0, len(all))
	for _, c := range all {
		if err := p.AllowedToDelete(c); err == nil {
			if c.Category == branches.CategoryActive {
				continue
			}
			out = append(out, c)
		}
	}
	return out
}

var _ = errors.New("unused")
