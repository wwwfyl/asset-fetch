package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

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

func trackFixture() ([]AssetInfo, []Release) {
	rel := Release{TagName: "v9.2.1", Assets: []Asset{{Name: "robot-root-v9.2.1.tpg"}, {Name: "other.zip"}}}
	return []AssetInfo{{Name: "robot-root-v9.2.1.tpg", ReleaseTag: "v9.2.1"}}, []Release{rel}
}

func TestBuildTrackPromptDefaults(t *testing.T) {
	assets, releases := trackFixture()
	cwd := t.TempDir()
	p := buildTrackPrompt("o", "r", assets, releases, nil, cwd)
	if p == nil || len(p.Entries) != 1 {
		t.Fatalf("prompt = %+v", p)
	}
	e := p.Entries[0]
	if e.App.Name != "r" || e.App.AssetMask != "robot-root-*.tpg" || e.App.Repo != "o/r" || e.App.ReleaseType != "latest-stable" {
		t.Errorf("app = %+v", e.App)
	}
	if e.Matches != 1 || e.Dup {
		t.Errorf("matches=%d dup=%v", e.Matches, e.Dup)
	}
	if p.Dir != cwd || !filepath.IsAbs(p.Dir) {
		t.Errorf("dir = %q", p.Dir)
	}
}

func TestBuildTrackPromptPrerelease(t *testing.T) {
	assets, releases := trackFixture()
	releases[0].Prerelease = true
	p := buildTrackPrompt("o", "r", assets, releases, nil, t.TempDir())
	if p == nil {
		t.Fatal("prompt is nil")
	}
	if p.Entries[0].App.ReleaseType != "" {
		t.Errorf("release_type = %q", p.Entries[0].App.ReleaseType)
	}
}

func TestBuildTrackPromptMultiple(t *testing.T) {
	assets, releases := trackFixture()
	assets = append(assets, AssetInfo{Name: "other.zip", ReleaseTag: "v9.2.1"})
	p := buildTrackPrompt("o", "r", assets, releases, nil, t.TempDir())
	if p.Entries[0].App.Name != "r (robot-root-*.tpg)" || p.Entries[1].App.Name != "r (other.zip)" {
		t.Errorf("names = %q, %q", p.Entries[0].App.Name, p.Entries[1].App.Name)
	}
}

func TestBuildTrackPromptDup(t *testing.T) {
	assets, releases := trackFixture()
	apps := []AppConfig{{Repo: "O/R", AssetMask: "robot-root-*.tpg"}}
	if p := buildTrackPrompt("o", "r", assets, releases, apps, t.TempDir()); p != nil {
		t.Errorf("all dups: want nil, got %+v", p)
	}
	assets = append(assets, AssetInfo{Name: "other.zip", ReleaseTag: "v9.2.1"})
	p := buildTrackPrompt("o", "r", assets, releases, apps, t.TempDir())
	if p == nil || !p.Entries[0].Dup || p.Entries[1].Dup {
		t.Fatalf("prompt = %+v", p)
	}
}

func trackModel(t *testing.T) model {
	t.Helper()
	assets, releases := trackFixture()
	return model{
		state:       StateTrackPrompt,
		downloadCtx: context.Background(),
		downloadDir: "/orig",
		track:       buildTrackPrompt("o", "r", assets, releases, nil, t.TempDir()),
	}
}

func TestTrackInputEditing(t *testing.T) {
	m := trackModel(t)
	press := func(k string) {
		next, _ := m.handleTrackInput(k)
		m = next.(model)
	}
	press("x")
	if m.track.Entries[0].App.Name != "rx" {
		t.Fatalf("name = %q", m.track.Entries[0].App.Name)
	}
	press("backspace")
	if m.track.Entries[0].App.Name != "r" {
		t.Fatalf("name = %q", m.track.Entries[0].App.Name)
	}
	press("tab")
	press("backspace")
	press("backspace")
	press("backspace")
	press("backspace")
	press("x")
	if m.track.Entries[0].App.AssetMask != "robot-root-*x" || m.track.Entries[0].Matches != 0 {
		t.Fatalf("mask = %q matches = %d", m.track.Entries[0].App.AssetMask, m.track.Entries[0].Matches)
	}
	press("tab")
	if m.track.Focus != 2 {
		t.Fatalf("focus = %d", m.track.Focus)
	}
	press("tab")
	if m.track.Focus != 0 {
		t.Fatalf("focus wrap = %d", m.track.Focus)
	}
	press("shift+tab")
	if m.track.Focus != 2 {
		t.Fatalf("shift+tab focus = %d", m.track.Focus)
	}
}

func TestTrackInputZeroMatchesBlocks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	m := trackModel(t)
	m.track.Entries[0].App.AssetMask = "nomatch*"
	m.track.Entries[0].Matches = 0
	next, _ := m.handleTrackInput("enter")
	m = next.(model)
	if m.track == nil || m.track.Err == "" || m.state != StateTrackPrompt {
		t.Fatalf("state=%v track=%+v", m.state, m.track)
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Errorf("home written: %v", entries)
	}
}

func TestTrackInputSaveValidation(t *testing.T) {
	cases := map[string]func(m *model){
		"empty name": func(m *model) { m.track.Entries[0].App.Name = "  " },
		"dup after edit": func(m *model) {
			m.apps = []AppConfig{{Name: "x", Repo: "O/R", AssetMask: "robot-*.tpg"}}
			m.track.Entries[0].App.AssetMask = "robot-*.tpg"
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("LOCALAPPDATA", home)
			m := trackModel(t)
			mutate(&m)
			m.track.updateMatches()
			next, _ := m.handleTrackInput("enter")
			m = next.(model)
			if m.track == nil || m.track.Err == "" || m.state != StateTrackPrompt {
				t.Fatalf("state=%v track=%+v", m.state, m.track)
			}
			if entries, _ := os.ReadDir(home); len(entries) != 0 {
				t.Errorf("home written: %v", entries)
			}
		})
	}
}

func TestTrackInputEscSkips(t *testing.T) {
	m := trackModel(t)
	next, _ := m.handleTrackInput("esc")
	m = next.(model)
	if m.track != nil || m.downloadDir != "/orig" {
		t.Fatalf("track=%+v dir=%q", m.track, m.downloadDir)
	}
	if len(m.downloadQueue.assets) != 1 || m.downloadQueue.assets[0].Name != "robot-root-v9.2.1.tpg" {
		t.Errorf("queue = %+v", m.downloadQueue.assets)
	}
}

func TestTrackInputEnterSaves(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	m := trackModel(t)
	dir := filepath.Join(m.track.Dir, "images")
	m.track.Dir = dir
	next, _ := m.handleTrackInput("enter")
	m = next.(model)
	if m.track != nil || m.downloadDir != dir || len(m.apps) != 1 || len(m.tiles) != 1 {
		t.Fatalf("track=%+v dir=%q apps=%d tiles=%d", m.track, m.downloadDir, len(m.apps), len(m.tiles))
	}
	if m.apps[0].DownloadDir != dir {
		t.Errorf("download_dir = %q", m.apps[0].DownloadDir)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("dir not created: %v", err)
	}
	if len(m.downloadQueue.assets) != 1 {
		t.Errorf("queue = %+v", m.downloadQueue.assets)
	}
}

func TestTrackPromptTypesQ(t *testing.T) {
	m := trackModel(t)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	m = next.(model)
	if m.quitting || m.track.Entries[0].App.Name != "rq" {
		t.Fatalf("quitting=%v name=%q", m.quitting, m.track.Entries[0].App.Name)
	}
}
