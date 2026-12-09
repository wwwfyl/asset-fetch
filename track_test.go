package main

import "testing"

func TestDeriveMask(t *testing.T) {
	cases := map[string]string{
		"afetch_1.2.3_linux_x86_64.tar.gz": "afetch_*_linux_x86_64.tar.gz",
		"robot-root-v9.2.1.tpg":            "robot-root-*.tpg",
		"instos.iso":                       "instos.iso",
		"tool-v2.0-amd64.zip":              "tool-*-amd64.zip",
	}
	for in, want := range cases {
		if got := deriveMask(in); got != want {
			t.Errorf("deriveMask(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseRepoRef(t *testing.T) {
	cases := []struct {
		in              string
		owner, repo, tg string
		ok              bool
	}{
		{"https://github.com/o/r/releases", "o", "r", "", true},
		{"https://github.com/o/r", "o", "r", "", true},
		{"https://www.github.com/o/r/releases/tag/v0.1.0", "o", "r", "v0.1.0", true},
		{"owner/repo", "owner", "repo", "", true},
		{"foo", "", "", "", false},
		{"https://gitlab.com/a/b", "", "", "", false},
		{"", "", "", "", false},
	}
	for _, c := range cases {
		o, r, tg, ok := parseRepoRef(c.in)
		if o != c.owner || r != c.repo || tg != c.tg || ok != c.ok {
			t.Errorf("parseRepoRef(%q) = %q,%q,%q,%v", c.in, o, r, tg, ok)
		}
	}
}
