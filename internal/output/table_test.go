package output

import (
	"bytes"
	"strings"
	"testing"

	"git-prune/internal/branches"
)

func TestParseSelection(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want []int
	}{
		{"", 5, nil},
		{"1", 5, []int{0}},
		{"1,3,5", 5, []int{0, 2, 4}},
		{"1-3", 5, []int{0, 1, 2}},
		{"1,3-5,2", 5, []int{0, 1, 2, 3, 4}},
		{"  1 , 2 ", 5, []int{0, 1}},
		{"5", 5, []int{4}},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			got, err := parseSelection(c.in, c.n)
			if err != nil {
				t.Fatalf("parseSelection(%q, %d) error: %v", c.in, c.n, err)
			}
			if !equalInts(got, c.want) {
				t.Errorf("parseSelection(%q, %d) = %v, want %v", c.in, c.n, got, c.want)
			}
		})
	}
}

func TestParseSelection_Invalid(t *testing.T) {
	cases := []struct {
		in string
		n  int
	}{
		{"0", 5},    // out of range low
		{"6", 5},    // out of range high
		{"3-2", 5},  // descending
		{"abc", 5},  // not a number
		{"1-9", 5},  // hi > n
		{"3-abc", 5}, // partial bad
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			if _, err := parseSelection(c.in, c.n); err == nil {
				t.Errorf("parseSelection(%q, %d): expected error, got nil", c.in, c.n)
			}
		})
	}
}

func TestCLI_SelectBranches_AutoYes(t *testing.T) {
	out, errOut, in := &bytes.Buffer{}, &bytes.Buffer{}, &bytes.Buffer{}
	cli := &CLI{Out: out, Err: errOut, In: in, AutoYes: true}
	cands := []branches.Candidate{
		{Branch: branches.Branch{Remote: "origin", Name: "a"}},
		{Branch: branches.Branch{Remote: "origin", Name: "b"}},
	}
	got, err := cli.SelectBranches(cands)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(got) != 2 {
		t.Errorf("got %d, want 2", len(got))
	}
}

func TestCLI_SelectBranches_DryRunReturnsEmpty(t *testing.T) {
	out, errOut, in := &bytes.Buffer{}, &bytes.Buffer{}, &bytes.Buffer{}
	cli := &CLI{Out: out, Err: errOut, In: in, DryRun: true}
	cands := []branches.Candidate{
		{Branch: branches.Branch{Remote: "origin", Name: "a"}},
	}
	got, err := cli.SelectBranches(cands)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("dry-run should return empty; got %d", len(got))
	}
}

func TestCLI_SelectBranches_ReadsInput(t *testing.T) {
	out, errOut, in := &bytes.Buffer{}, &bytes.Buffer{}, strings.NewReader("1,3\n")
	cli := &CLI{Out: out, Err: errOut, In: in}
	cands := []branches.Candidate{
		{Branch: branches.Branch{Remote: "origin", Name: "a"}},
		{Branch: branches.Branch{Remote: "origin", Name: "b"}},
		{Branch: branches.Branch{Remote: "origin", Name: "c"}},
	}
	got, err := cli.SelectBranches(cands)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d, want 2", len(got))
	}
	if got[0].Branch.Name != "a" || got[1].Branch.Name != "c" {
		t.Errorf("got names %q,%q; want a,c", got[0].Branch.Name, got[1].Branch.Name)
	}
}

func TestCLI_ConfirmDeleteUnmerged_TypeExact(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"delete-unmerged", true},
		{"Delete-Unmerged", false}, // case-sensitive on purpose
		{"  delete-unmerged  ", true},
		{"yes", false},
		{"", false},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			cli := &CLI{In: strings.NewReader(c.in + "\n"), Err: &bytes.Buffer{}}
			got, err := cli.ConfirmDeleteUnmerged()
			if err != nil && err.Error() != "EOF" {
				t.Fatalf("err: %v", err)
			}
			if got != c.want {
				t.Errorf("input %q: got %v, want %v", c.in, got, c.want)
			}
		})
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
