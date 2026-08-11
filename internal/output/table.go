package output

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"git-prune/internal/branches"
)

// Color codes. Respect NO_COLOR and --no-color.
const (
	colorReset  = "\x1b[0m"
	colorGreen  = "\x1b[32m"
	colorRed    = "\x1b[31m"
	colorYellow = "\x1b[33m"
	colorCyan   = "\x1b[36m"
	colorGray   = "\x1b[90m"
	colorBold   = "\x1b[1m"
)

// CLI is the production Output implementation. It writes human-readable
// output to stdout (or stderr for progress in JSON mode) and reads from
// stdin for prompts.
type CLI struct {
	// Out is the human-readable output sink (stdout in production).
	Out io.Writer
	// Err is the progress / error sink (stderr in production).
	Err io.Writer
	// In is the input source for prompts (stdin in production).
	In io.Reader
	// JSONStream is the JSON output sink (stdout in production).
	JSONStream io.Writer
	// Color, when false, disables ANSI escapes.
	Color bool
	// IsJSON, when true, suppresses human progress and routes data to
	// JSONStream.
	IsJSON bool
	// IsNonInteractive, when true, suppresses prompts.
	IsNonInteractive bool
	// DryRun, when true, makes SelectBranches return the empty set and
	// ConfirmDelete return true.
	DryRun bool
	// AutoYes, when true (--yes), makes SelectBranches return all
	// candidates and ConfirmDelete return true.
	AutoYes bool
}

// NewCLI returns a CLI rooted at os.Stdout, os.Stderr, os.Stdin.
// Color is auto-disabled if NO_COLOR is set in the environment.
func NewCLI() *CLI {
	noColor := os.Getenv("NO_COLOR") != ""
	return &CLI{
		Out:        os.Stdout,
		Err:        os.Stderr,
		In:         os.Stdin,
		JSONStream: os.Stdout,
		Color:      !noColor,
	}
}

// progress prints a progress message to Err (stderr). Visible in both
// human and JSON modes.
func (c *CLI) progress(format string, a ...any) {
	fmt.Fprintf(c.Err, format+"\n", a...)
}

func (c *CLI) green(s string) string {
	if !c.Color {
		return s
	}
	return colorGreen + s + colorReset
}
func (c *CLI) red(s string) string {
	if !c.Color {
		return s
	}
	return colorRed + s + colorReset
}
func (c *CLI) yellow(s string) string {
	if !c.Color {
		return s
	}
	return colorYellow + s + colorReset
}
func (c *CLI) cyan(s string) string {
	if !c.Color {
		return s
	}
	return colorCyan + s + colorReset
}
func (c *CLI) gray(s string) string {
	if !c.Color {
		return s
	}
	return colorGray + s + colorReset
}
func (c *CLI) bold(s string) string {
	if !c.Color {
		return s
	}
	return colorBold + s + colorReset
}

// --- Output interface implementation ---

func (c *CLI) ReportStart(msg string) {
	if c.IsJSON {
		return
	}
	c.progress(msg)
}

func (c *CLI) ReportFetch(remote string, err error) {
	if c.IsJSON {
		return
	}
	if err != nil {
		c.progress("  %s Fetch %s: %v", c.red("✗"), remote, err)
		return
	}
	c.progress("  %s Fetched %s", c.green("✓"), remote)
}

func (c *CLI) ReportBranches(remote string, total, protected int, defaultBranch string) {
	if c.IsJSON {
		return
	}
	c.progress("\nRemote: %s", c.bold(remote))
	c.progress("Default branch: %s", c.cyan(defaultBranch))
	c.progress("Remote branches: %d", total)
	if protected > 0 {
		c.progress("Protected branches: %d", protected)
	}
}

func (c *CLI) ReportCandidates(cands []branches.Candidate) {
	if c.IsJSON {
		return
	}
	if len(cands) == 0 {
		c.progress("\nNo candidates.")
		return
	}
	c.progress("\nCandidates:")
	tw := tabwriter.NewWriter(c.Out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  #\tBranch\tStatus\tAge\tReason")
	for i, c0 := range cands {
		status := string(c0.Category)
		age := ""
		if c0.AgeDays > 0 {
			age = fmt.Sprintf("%d days", c0.AgeDays)
		}
		reason := strings.Join(c0.Reasons, "; ")
		fmt.Fprintf(tw, "  %d\t%s\t%s\t%s\t%s\n", i+1, c0.Branch.Name, status, age, reason)
	}
	tw.Flush()
}

func (c *CLI) SelectBranches(cands []branches.Candidate) ([]branches.Candidate, error) {
	if c.IsJSON {
		// In JSON mode, callers either pass --yes or --dry-run; the App
		// never reaches this branch.
		return nil, fmt.Errorf("internal: SelectBranches called in JSON mode")
	}
	if c.DryRun {
		return nil, nil
	}
	if c.AutoYes {
		return cands, nil
	}
	if len(cands) == 0 {
		return nil, nil
	}

	c.progress("\nSelect branches to delete (e.g., 1,3,5-7), 'all', or 'none' [none]: ")
	line, err := readLine(c.In)
	if err != nil {
		return nil, err
	}
	line = strings.TrimSpace(strings.ToLower(line))
	if line == "" || line == "none" {
		return nil, nil
	}
	if line == "all" {
		return cands, nil
	}
	indices, err := parseSelection(line, len(cands))
	if err != nil {
		return nil, err
	}
	out := make([]branches.Candidate, 0, len(indices))
	for _, i := range indices {
		out = append(out, cands[i])
	}
	return out, nil
}

func (c *CLI) ConfirmDelete(selected []branches.Candidate) (bool, error) {
	if c.DryRun {
		return true, nil
	}
	if c.AutoYes {
		return true, nil
	}
	if len(selected) == 0 {
		return false, nil
	}
	c.progress("\nDelete %d branches? [y/N]: ", len(selected))
	line, err := readLine(c.In)
	if err != nil {
		return false, err
	}
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes", nil
}

func (c *CLI) ConfirmDeleteUnmerged() (bool, error) {
	if c.DryRun || c.AutoYes {
		return true, nil
	}
	c.progress("\n%s The selected branches include unmerged work.\n", c.yellow("WARNING:"))
	c.progress("Type %q to proceed: ", "delete-unmerged")
	line, err := readLine(c.In)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(line) == "delete-unmerged", nil
}

func (c *CLI) ReportPlan(selected []branches.Candidate, dryRun bool) {
	if c.IsJSON {
		return
	}
	if len(selected) == 0 {
		c.progress("\nNo branches selected for deletion.")
		return
	}
	if dryRun {
		c.progress("\n%s Would delete:", c.bold("DRY RUN"))
	} else {
		c.progress("\n%s Deleting remote branches:", c.bold(""))
	}
	for _, c0 := range selected {
		fmt.Fprintf(c.Out, "  %s %s/%s\n", c.gray("•"), c0.Branch.Remote, c0.Branch.Name)
	}
}

func (c *CLI) ReportResult(r DeleteResult) error {
	if c.IsJSON {
		return nil
	}
	if len(r.Deleted) > 0 {
		c.progress("\n%s Deleted %d remote branches.", c.green("✓"), len(r.Deleted))
	}
	if len(r.Skipped) > 0 {
		c.progress("%s Skipped %d branches:", c.yellow("⚠"), len(r.Skipped))
		for _, s := range r.Skipped {
			fmt.Fprintf(c.Out, "  %s %s: %s\n", c.yellow("⚠"), s.Branch.Name, s.Reason)
		}
	}
	if len(r.Failed) > 0 {
		c.progress("%s Failed to delete %d branches:", c.red("✗"), len(r.Failed))
		for _, f := range r.Failed {
			fmt.Fprintf(c.Out, "  %s %s: %v\n", c.red("✗"), f.Branch.Name, f.Err)
		}
	}
	return nil
}

func (c *CLI) ReportError(err error) {
	if err == nil {
		return
	}
	fmt.Fprintf(c.Err, "Error: %v\n", err)
}

func (c *CLI) JSON(v any) error {
	enc := json.NewEncoder(c.JSONStream)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// --- helpers ---

func readLine(r io.Reader) (string, error) {
	scanner := bufio.NewScanner(r)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return "", err
		}
		return "", io.EOF
	}
	return scanner.Text(), nil
}

// parseSelection parses a selection string like "1,3,5-7" into a sorted,
// de-duplicated slice of 0-based indices.
func parseSelection(s string, n int) ([]int, error) {
	if n <= 0 {
		return nil, nil
	}
	seen := make(map[int]bool)
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if idx := strings.Index(part, "-"); idx >= 0 {
			lo, err1 := strconv.Atoi(strings.TrimSpace(part[:idx]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(part[idx+1:]))
			if err1 != nil || err2 != nil || lo < 1 || hi < lo || hi > n {
				return nil, fmt.Errorf("invalid range %q", part)
			}
			for i := lo; i <= hi; i++ {
				seen[i-1] = true
			}
		} else {
			i, err := strconv.Atoi(part)
			if err != nil || i < 1 || i > n {
				return nil, fmt.Errorf("invalid index %q", part)
			}
			seen[i-1] = true
		}
	}
	out := make([]int, 0, len(seen))
	for i := range seen {
		out = append(out, i)
	}
	sort.Ints(out)
	return out, nil
}

// Helper used by main / app to format a duration like "143 days".
func formatAge(d time.Duration) string {
	days := int(d / (24 * time.Hour))
	return fmt.Sprintf("%d days", days)
}
