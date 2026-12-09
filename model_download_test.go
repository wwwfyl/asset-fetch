package main

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func hasQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	switch msg := cmd().(type) {
	case tea.QuitMsg:
		return true
	case tea.BatchMsg:
		for _, c := range msg {
			if hasQuit(c) {
				return true
			}
		}
	}
	return false
}

func queueModel(n int) model {
	m := model{state: StateDownloading, downloadCtx: context.Background()}
	assets := make([]AssetInfo, n)
	for i := range assets {
		assets[i] = AssetInfo{Name: "a", Size: 1}
	}
	m.downloadQueue.AddMultiple(assets)
	return m
}

func TestQueueErrorThenSuccessReportsErrors(t *testing.T) {
	m := queueModel(2)
	next, _ := m.Update(downloadErrorMsg("boom"))
	next, _ = next.Update(downloadCompleteMsg{})
	got := next.(model)
	if got.downloadSuccess || !strings.Contains(got.downloadResult, "errors") {
		t.Fatalf("success=%v result=%q", got.downloadSuccess, got.downloadResult)
	}
}

func TestQueueFinishInAddFlowReturnsToDashboard(t *testing.T) {
	m := queueModel(1)
	m.addFlow, m.fromDashboard = true, true
	next, cmd := m.Update(downloadCompleteMsg{})
	got := next.(model)
	if got.state != StateDashboard || got.addFlow || got.fromDashboard {
		t.Fatalf("state=%v addFlow=%v fromDashboard=%v", got.state, got.addFlow, got.fromDashboard)
	}
	if hasQuit(cmd) {
		t.Fatal("unexpected quit")
	}
}

func TestQueueFinishURLModeQuits(t *testing.T) {
	m := queueModel(1)
	next, cmd := m.Update(downloadCompleteMsg{})
	if next.(model).state != StateFinished || !hasQuit(cmd) {
		t.Fatal("expected finished + quit")
	}
}

func TestProgressTickStopsAfterQueueFinish(t *testing.T) {
	m := queueModel(1)
	m.addFlow, m.fromDashboard = true, true
	m.downloading = true
	m.currentProgress = &ProgressState{}
	asset := *m.downloadQueue.GetCurrent()
	_, cmd := m.Update(updateDownloadProgressMsg{asset: asset})
	if cmd == nil {
		t.Fatal("tick should re-arm while downloading")
	}
	next, _ := m.Update(downloadCompleteMsg{})
	if _, cmd := next.Update(updateDownloadProgressMsg{asset: asset}); cmd != nil {
		t.Fatal("tick re-armed after queue finished")
	}
}
