package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func parseApps(t *testing.T, data []byte) GlobalConfig {
	t.Helper()
	var cfg GlobalConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("result is not valid YAML: %v\n%s", err, data)
	}
	return cfg
}

func TestInsertAppsPreservesComments(t *testing.T) {
	in := `github_token: abc
apps:
  - name: one
    repo: o/one
    #release_type: latest
    asset_mask: "*.deb"
  - name: two
    repo: o/two

#  - name: Old
#    repo: o/old
`
	app := AppConfig{Name: "new", Repo: "o/new", ReleaseType: "latest", AssetMask: "new_*.tar.gz", DownloadDir: "/tmp/x"}
	out, err := insertApps([]byte(in), []AppConfig{app})
	if err != nil {
		t.Fatal(err)
	}
	outLines := strings.Split(string(out), "\n")
	j := 0
	for _, l := range strings.Split(in, "\n") {
		for j < len(outLines) && outLines[j] != l {
			j++
		}
		if j == len(outLines) {
			t.Fatalf("original line %q missing or out of order:\n%s", l, out)
		}
		j++
	}
	cfg := parseApps(t, out)
	if len(cfg.Apps) != 3 || !reflect.DeepEqual(cfg.Apps[2], app) {
		t.Fatalf("got apps %+v", cfg.Apps)
	}
}

func TestInsertAppsIndentZero(t *testing.T) {
	out, err := insertApps([]byte("apps:\n- name: a\n  repo: x/a\n"), []AppConfig{{Name: "b", Repo: "x/b"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "\n- name: \"b\"\n  repo: \"x/b\"\n") {
		t.Fatalf("new item not at column 0:\n%s", out)
	}
	if n := len(parseApps(t, out).Apps); n != 2 {
		t.Fatalf("got %d apps", n)
	}
}

func TestInsertAppsKeyAfterApps(t *testing.T) {
	out, err := insertApps([]byte("apps:\n  - name: a\n    repo: x/a\n\ngithub_token: t\n"), []AppConfig{{Name: "b", Repo: "x/b"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(string(out), "name: \"b\"") > strings.Index(string(out), "github_token") {
		t.Fatalf("new item after github_token:\n%s", out)
	}
	cfg := parseApps(t, out)
	if len(cfg.Apps) != 2 || cfg.GitHubToken != "t" {
		t.Fatalf("got %+v", cfg)
	}
}

func TestInsertAppsEmptyList(t *testing.T) {
	for _, in := range []string{"apps: []\n", "apps:\n"} {
		out, err := insertApps([]byte(in), []AppConfig{{Name: "a", Repo: "x/a"}})
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if n := len(parseApps(t, out).Apps); n != 1 {
			t.Fatalf("%q: got %d apps", in, n)
		}
	}
}

func TestInsertAppsNoAppsKey(t *testing.T) {
	out, err := insertApps([]byte("github_token: t\n"), []AppConfig{{Name: "a", Repo: "x/a"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "github_token: t\napps:\n") {
		t.Fatalf("got:\n%s", out)
	}
	if n := len(parseApps(t, out).Apps); n != 1 {
		t.Fatalf("got %d apps", n)
	}
}

func TestInsertAppsNoTrailingNewline(t *testing.T) {
	app := AppConfig{Name: `we"ird: \name`, Repo: "x/b"}
	out, err := insertApps([]byte("apps:\n  - name: a\n    repo: x/a"), []AppConfig{app})
	if err != nil {
		t.Fatal(err)
	}
	cfg := parseApps(t, out)
	if len(cfg.Apps) != 2 || cfg.Apps[1].Name != app.Name || cfg.Apps[0].Repo != "x/a" {
		t.Fatalf("got %+v", cfg.Apps)
	}
}

func TestInsertAppsRejectsInvalid(t *testing.T) {
	if _, err := insertApps([]byte("apps: [\n  - name: a\n"), []AppConfig{{Name: "b"}}); err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestWriteFileAtomicKeepsMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "afetch.yaml")
	if err := os.WriteFile(path, []byte("old"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(path, []byte("new"), 0640); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0640 {
		t.Fatalf("mode = %v", st.Mode().Perm())
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Fatalf("content = %q", b)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("leftover files: %v", entries)
	}
}

func TestSaveTrackedApps(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)

	path, err := saveTrackedApps([]AppConfig{{Name: "a", Repo: "x/a"}})
	if err != nil {
		t.Fatal(err)
	}
	if path != defaultConfigPath() {
		t.Fatalf("path = %s, want %s", path, defaultConfigPath())
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
		t.Fatalf("mode = %v", st.Mode().Perm())
	}

	if _, err := saveTrackedApps([]AppConfig{{Name: "b", Repo: "x/b"}}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	cfg := parseApps(t, data)
	if len(cfg.Apps) != 2 || cfg.Apps[1].Name != "b" {
		t.Fatalf("got %+v", cfg.Apps)
	}
}

func TestInsertAppsRejectsChangedExistingApp(t *testing.T) {
	in := "github_token: t\napps:\n  - repo: x/a\n    name: |+\n      a\n\n\n"
	if out, err := insertApps([]byte(in), []AppConfig{{Name: "b", Repo: "x/b"}}); err == nil {
		t.Fatalf("expected error, got:\n%s", out)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	path := defaultConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(in), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := saveTrackedApps([]AppConfig{{Name: "b", Repo: "x/b"}}); err == nil {
		t.Fatal("expected save error")
	}
	if b, _ := os.ReadFile(path); string(b) != in {
		t.Fatalf("config rewritten:\n%s", b)
	}
}

func TestInsertAppsKeepsEmptyListComment(t *testing.T) {
	out, err := insertApps([]byte("apps: [] # tracked tools\n"), []AppConfig{{Name: "a", Repo: "x/a"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "apps: # tracked tools\n") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestSaveTrackedAppsKeepsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	real := filepath.Join(home, "dotfiles", "afetch.yaml")
	os.MkdirAll(filepath.Dir(real), 0755)
	os.WriteFile(real, []byte("apps:\n"), 0600)
	link := defaultConfigPath()
	os.MkdirAll(filepath.Dir(link), 0755)
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}

	if _, err := saveTrackedApps([]AppConfig{{Name: "a", Repo: "x/a"}}); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Lstat(link); st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("symlink replaced by a regular file")
	}
	data, _ := os.ReadFile(real)
	if len(parseApps(t, data).Apps) != 1 {
		t.Fatalf("target not updated:\n%s", data)
	}
}
