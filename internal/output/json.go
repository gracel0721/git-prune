package output

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"git-prune/internal/branches"
)

// JSONReport is the machine-readable output for a git-prune run.
type JSONReport struct {
	Version       string            `json:"version"`
	Remote        string            `json:"remote"`
	DefaultBranch string            `json:"default_branch"`
	FetchedAt     time.Time         `json:"fetched_at"`
	Candidates    []JSONCandidate   `json:"candidates"`
	Deleted       []string          `json:"deleted"`
	Skipped       []JSONSkipped     `json:"skipped"`
	Errors        []string          `json:"errors"`
}

type JSONCandidate struct {
	Name           string    `json:"name"`
	SHA            string    `json:"sha"`
	Category       string    `json:"category"`
	LastCommitAt   time.Time `json:"last_commit_at"`
	AgeDays        int       `json:"age_days"`
	Protected      bool      `json:"protected"`
	Reason         string    `json:"reason"`
}

type JSONSkipped struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// JSONEncoder implements the logic for generating a JSON report.
// It is used by the CLI's JSON method.
type JSONEncoder struct {
	Stream io.Writer
}

func (e *JSONEncoder) Encode(report JSONReport) error {
	enc := json.NewEncoder(e.Stream)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

// ConvertReport transforms the internal Report and DeleteResult into
// a JSONReport.
func ConvertReport(remote, def string, rep branches.Report, res DeleteResult) JSONReport {
	cands := make([]JSONCandidate, 0, len(rep.All))
	for _, c := range rep.All {
		reason := ""
		if len(c.Reasons) > 0 {
			reason = c.Reasons[0]
		}
		cands = append(cands, JSONCandidate{
			Name:         c.Branch.Name,
			SHA:          c.Branch.SHA,
			Category:     string(c.Category),
			LastCommitAt: c.Branch.LastCommitAt,
			AgeDays:      c.AgeDays,
			Protected:    c.IsProtected,
			Reason:       reason,
		})
	}

	deleted := make([]string, 0, len(res.Deleted))
	for _, d := range res.Deleted {
		deleted = append(deleted, d.Branch.Name)
	}

	skipped := make([]JSONSkipped, 0, len(res.Skipped))
	for _, s := range res.Skipped {
		skipped = append(skipped, JSONSkipped{
			Name:   s.Branch.Name,
			Reason: s.Reason,
		})
	}

	failed := make([]string, 0, len(res.Failed))
	for _, f := range res.Failed {
		failed = append(failed, fmt.Sprintf("%s: %v", f.Branch.Name, f.Err))
	}

	return JSONReport{
		Version:       "0.1.0",
		Remote:        remote,
		DefaultBranch: def,
		FetchedAt:     time.Now().UTC(),
		Candidates:    cands,
		Deleted:       deleted,
		Skipped:       skipped,
		Errors:        failed,
	}
}
