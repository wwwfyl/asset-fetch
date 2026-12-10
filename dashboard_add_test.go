package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func press(m model, s string) model {
	var msg tea.KeyMsg
	switch s {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
	next, _ := m.Update(msg)
	return next.(model)
}

func typeText(m model, s string) model {
	for _, r := range s {
		m = press(m, string(r))
	}
	return m
}

func TestAKeyOpensInput(t *testing.T) {
	m := press(model{state: StateDashboard}, "a")
	if !m.addInputActive {
		t.Fatal("a should open the input")
	}
	m = typeText(m, "qx/y")
	if m.addInput != "qx/y" {
		t.Fatalf("addInput = %q", m.addInput)
	}
	m = press(m, "esc")
	if m.addInputActive || m.addInput != "" {
		t.Fatalf("esc should close and clear: %v %q", m.addInputActive, m.addInput)
	}
}

func TestAddInputRejectsBadRef(t *testing.T) {
	m := typeText(press(model{state: StateDashboard}, "a"), "foo")
	m = press(m, "enter")
	if m.addInputErr == "" || m.errorMsg != "" || m.state != StateDashboard || !m.addInputActive {
		t.Fatalf("bad ref handling wrong: %+v", m)
	}
}

func TestAddInputStartsFlow(t *testing.T) {
	m := model{state: StateDashboard, globalToken: "g"}
	m = typeText(press(m, "a"), "owner/repo")
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if cmd == nil {
		t.Fatal("expected fetch cmd")
	}
	if m.repoOwner != "owner" || m.repoName != "repo" || !m.addFlow || !m.fromDashboard || !m.offerTrack || !m.loading {
		t.Fatalf("flow not started: %+v", m)
	}
	if m.assetMask != "" || !m.startWithReleases {
		t.Fatal("mask/startWithReleases wrong")
	}
	if m.gitHubToken != tokenForRepo("owner", "repo", m.apps, m.globalToken) {
		t.Fatal("token mismatch")
	}
	if m.addInputActive || m.addInput != "" {
		t.Fatal("input should close")
	}
}

func TestAddFlowErrorQReturnsToDashboard(t *testing.T) {
	m := model{state: StateDashboard, addFlow: true, fromDashboard: true, offerTrack: true, errorMsg: "boom"}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	m = next.(model)
	if m.state != StateDashboard || m.errorMsg != "" || m.addFlow || m.quitting || cmd != nil {
		t.Fatalf("unexpected: %+v", m)
	}
}

func TestDashboardBarText(t *testing.T) {
	if !strings.Contains(dashboardBarText(model{}), "a add") {
		t.Fatal("bar lacks a add")
	}
	got := dashboardBarText(model{addInputActive: true, addInput: "ow", addInputErr: "bad"})
	if !strings.Contains(got, "Add repo: ow█") || !strings.Contains(got, "bad") {
		t.Fatalf("got %q", got)
	}
}

func TestPasteIntoAddInputAndTrackField(t *testing.T) {
	for _, paste := range []bool{true, false} {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("https://github.com/o/r\r\n"), Paste: paste}
		next, _ := press(model{state: StateDashboard}, "a").Update(msg)
		if got := next.(model).addInput; got != "https://github.com/o/r" {
			t.Errorf("paste=%v addInput = %q", paste, got)
		}
		next, _ = trackModel(t).Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-quick\n"), Paste: paste})
		if got := next.(model).track.Entries[0].App.Name; got != "r-quick" {
			t.Errorf("paste=%v name = %q", paste, got)
		}
	}
}

func TestDashboardIgnoresKeysWhileLoading(t *testing.T) {
	m := model{state: StateDashboard, loading: true, tiles: []TileInfo{{Name: "a"}}, apps: []AppConfig{{Name: "a", Repo: "o/a"}}}
	for _, k := range []string{"a", "d", "u"} {
		m = press(m, k)
	}
	if m.addInputActive || m.confirmUninstall || m.tiles[0].Status == TileStatusUpdating {
		t.Fatalf("dashboard reacted while loading: %+v", m)
	}
}

func TestAddFlowErrorShowsReturnHint(t *testing.T) {
	m := model{state: StateDashboard, addFlow: true, errorMsg: "boom"}
	if !strings.Contains(m.View(), "Press q to return to the dashboard") {
		t.Fatalf("view = %q", m.View())
	}
}

func TestTileUpdateKeepsBusyStatus(t *testing.T) {
	m := model{state: StateDashboard, tiles: []TileInfo{{Name: "a", Status: TileStatusUpdating}}}
	next, _ := m.Update(tileUpdatedMsg{index: 0, latestVersion: "2"})
	if s := next.(model).tiles[0].Status; s != TileStatusUpdating {
		t.Fatalf("status = %v", s)
	}
}
