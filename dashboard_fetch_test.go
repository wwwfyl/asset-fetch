package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMakeTiles(t *testing.T) {
	apps := []AppConfig{
		{Name: "lazygit"},
		{Name: "delta"},
	}
	tiles := makeTiles(apps)
	if len(tiles) != 2 {
		t.Fatalf("got %d tiles, want 2", len(tiles))
	}
	for i, tile := range tiles {
		if tile.Name != apps[i].Name {
			t.Errorf("tile %d name = %q, want %q", i, tile.Name, apps[i].Name)
		}
		if tile.Status != TileStatusLoading {
			t.Errorf("tile %d status = %v, want loading", i, tile.Status)
		}
	}
}

func TestFetchTileDataInvalidRepo(t *testing.T) {
	cmd := fetchTileData(context.Background(), 0, AppConfig{Repo: "no-slash"}, "")
	msg := cmd().(tileUpdatedMsg)
	if msg.err == "" {
		t.Error("expected error for invalid repo")
	}
	if !strings.Contains(msg.err, "no-slash") {
		t.Errorf("error should reference the repo string, got %q", msg.err)
	}
}

func TestTileUpdatedMsgHandler(t *testing.T) {
	m := model{
		tiles: []TileInfo{
			{Name: "a", Status: TileStatusLoading},
			{Name: "b", Status: TileStatusLoading},
		},
	}

	// Successful update.
	out, _ := m.Update(tileUpdatedMsg{index: 0, latestVersion: "v1.0", installedVersion: "v0.9"})
	r := out.(model)
	if r.tiles[0].Status != TileStatusReady {
		t.Errorf("status = %v, want ready", r.tiles[0].Status)
	}
	if r.tiles[0].LatestVersion != "v1.0" || r.tiles[0].InstalledVersion != "v0.9" {
		t.Errorf("versions mismatch: %+v", r.tiles[0])
	}

	// Error update.
	out, _ = r.Update(tileUpdatedMsg{index: 1, err: "boom"})
	r = out.(model)
	if r.tiles[1].Status != TileStatusError {
		t.Errorf("status = %v, want error", r.tiles[1].Status)
	}
	if r.tiles[1].Err != "boom" {
		t.Errorf("err = %q, want boom", r.tiles[1].Err)
	}

	// Out-of-range index is ignored.
	out, _ = r.Update(tileUpdatedMsg{index: 99, latestVersion: "x"})
	if got := len(out.(model).tiles); got != 2 {
		t.Errorf("out-of-range update should not grow tiles, got len=%d", got)
	}
}

func TestIsFileApp(t *testing.T) {
	step := []InstallStep{{Run: "true"}}
	cases := []struct {
		name string
		app  AppConfig
		want bool
	}{
		{"zero", AppConfig{}, true},
		{"command", AppConfig{Version: VersionConfig{Command: "x --version"}}, false},
		{"steps", AppConfig{Install: InstallConfig{Steps: step}}, false},
		{"unpack", AppConfig{Install: InstallConfig{Unpack: step}}, false},
	}
	for _, c := range cases {
		if got := isFileApp(c.app); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLocalFileVersion(t *testing.T) {
	dir := t.TempDir()
	withBoth := filepath.Join(dir, "a.bin")
	if err := os.WriteFile(withBoth, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeMarker(withBoth, "v1.2"); err != nil {
		t.Fatal(err)
	}
	if got := localFileVersion(dir, "a.bin"); got != "1.2" {
		t.Errorf("both: got %q, want 1.2", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.bin"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := localFileVersion(dir, "b.bin"); got != "" {
		t.Errorf("no marker: got %q", got)
	}
	if err := writeMarker(filepath.Join(dir, "c.bin"), "v1"); err != nil {
		t.Fatal(err)
	}
	if got := localFileVersion(dir, "c.bin"); got != "" {
		t.Errorf("no file: got %q", got)
	}
}

func TestMakeTilesFileApp(t *testing.T) {
	tiles := makeTiles([]AppConfig{{Name: "f"}, {Name: "g", Version: VersionConfig{Command: "g -v"}}})
	if !tiles[0].FileApp || tiles[1].FileApp {
		t.Errorf("FileApp = %v, %v; want true, false", tiles[0].FileApp, tiles[1].FileApp)
	}
}
