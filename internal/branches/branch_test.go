package branches

import "testing"

func TestNormalizedName(t *testing.T) {
	cases := []struct {
		name   string
		remote string
		ref    string
		want   string
	}{
		{"strips remote-tracking with remote", "origin", "refs/remotes/origin/feature/foo", "feature/foo"},
		{"strips heads ref", "origin", "refs/heads/feature/foo", "feature/foo"},
		{"passes through short name", "origin", "feature/foo", "feature/foo"},
		{"strips remote-only prefix when remote not set", "", "refs/remotes/origin/feature/foo", "origin/feature/foo"},
		{"empty remote, plain name", "", "main", "main"},
		{"HEAD ref", "origin", "refs/remotes/origin/HEAD", "HEAD"},
		{"unrelated path", "origin", "refs/notes/commits", "refs/notes/commits"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := NormalizedName(c.remote, c.ref)
			if got != c.want {
				t.Errorf("NormalizedName(%q, %q) = %q, want %q", c.remote, c.ref, got, c.want)
			}
		})
	}
}
