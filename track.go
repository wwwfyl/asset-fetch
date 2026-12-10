package main

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
)

var versionRe = regexp.MustCompile(`v?\d+(?:\.\d+)+`)

func deriveMask(assetName string) string {
	return versionRe.ReplaceAllString(assetName, "*")
}

func parseRepoRef(s string) (owner, repo, tag string, ok bool) {
	var parts []string
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		u, err := url.Parse(s)
		if err != nil || (u.Host != "github.com" && u.Host != "www.github.com") {
			return "", "", "", false
		}
		parts = strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) > 4 && parts[2] == "releases" && parts[3] == "tag" {
			tag = parts[4]
		}
	} else {
		parts = strings.Split(s, "/")
		if len(parts) != 2 {
			return "", "", "", false
		}
	}
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	return parts[0], parts[1], tag, true
}

type trackEntry struct {
	App           AppConfig
	Asset         AssetInfo
	ReleaseAssets []string
	Matches       int
	Dup           bool
}

type trackPrompt struct {
	Entries []trackEntry
	Dir     string
	Focus   int
	Err     string
}

func countMatches(mask string, names []string) int {
	n := 0
	for _, name := range names {
		if ok, err := path.Match(mask, name); err == nil && ok {
			n++
		}
	}
	return n
}

func buildTrackPrompt(owner, repo string, assets []AssetInfo, releases []Release, apps []AppConfig, cwd string) *trackPrompt {
	p := &trackPrompt{Dir: cwd}
	allDup := true
	for _, a := range assets {
		e := trackEntry{Asset: a}
		app := AppConfig{Name: repo, Repo: owner + "/" + repo, AssetMask: deriveMask(a.Name)}
		if len(assets) > 1 {
			app.Name = fmt.Sprintf("%s (%s)", repo, app.AssetMask)
		}
		for _, r := range releases {
			if r.TagName != a.ReleaseTag {
				continue
			}
			for _, ra := range r.Assets {
				e.ReleaseAssets = append(e.ReleaseAssets, ra.Name)
			}
			if !r.Prerelease {
				app.ReleaseType = "latest-stable"
			}
			break
		}
		e.App = app
		e.Matches = countMatches(app.AssetMask, e.ReleaseAssets)
		e.Dup = isTracked(apps, app)
		allDup = allDup && e.Dup
		p.Entries = append(p.Entries, e)
	}
	if allDup {
		return nil
	}
	return p
}

func isTracked(apps []AppConfig, app AppConfig) bool {
	for _, a := range apps {
		if strings.EqualFold(a.Repo, app.Repo) && a.AssetMask == app.AssetMask {
			return true
		}
	}
	return false
}

func (p *trackPrompt) fields() []*string {
	var fs []*string
	for i := range p.Entries {
		if !p.Entries[i].Dup {
			fs = append(fs, &p.Entries[i].App.Name, &p.Entries[i].App.AssetMask)
		}
	}
	return append(fs, &p.Dir)
}

func (m model) handleTrackInput(key string) (tea.Model, tea.Cmd) {
	p := m.track
	fields := p.fields()
	switch key {
	case "esc":
		return m.finishTrack()
	case "tab", "down":
		p.Focus = (p.Focus + 1) % len(fields)
	case "shift+tab", "up":
		p.Focus = (p.Focus - 1 + len(fields)) % len(fields)
	case "backspace":
		r := []rune(*fields[p.Focus])
		if len(r) > 0 {
			*fields[p.Focus] = string(r[:len(r)-1])
		}
	case "enter":
		return m.saveTrack()
	default:
		if utf8.RuneCountInString(key) == 1 {
			return m.insertText(key)
		}
	}
	p.updateMatches()
	return m, nil
}

func (p *trackPrompt) updateMatches() {
	for i := range p.Entries {
		p.Entries[i].Matches = countMatches(p.Entries[i].App.AssetMask, p.Entries[i].ReleaseAssets)
	}
}

func (m model) saveTrack() (tea.Model, tea.Cmd) {
	p := m.track
	dir, err := filepath.Abs(expandHome(p.Dir))
	if err != nil {
		p.Err = err.Error()
		return m, nil
	}
	var apps []AppConfig
	for _, e := range p.Entries {
		if e.Dup {
			continue
		}
		if strings.TrimSpace(e.App.Name) == "" {
			p.Err = "name is required"
			return m, nil
		}
		if e.Matches == 0 {
			p.Err = "mask matches no asset in this release"
			return m, nil
		}
		if isTracked(m.apps, e.App) || isTracked(apps, e.App) {
			p.Err = "already tracked: " + e.App.Repo + " " + e.App.AssetMask
			return m, nil
		}
		e.App.DownloadDir = dir
		apps = append(apps, e.App)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		p.Err = err.Error()
		return m, nil
	}
	if _, err := saveTrackedApps(apps); err != nil {
		p.Err = err.Error()
		return m, nil
	}
	m.downloadDir = dir
	m.apps = append(m.apps, apps...)
	m.tiles = append(m.tiles, makeTiles(apps)...)
	return m.finishTrack()
}

func (m model) finishTrack() (tea.Model, tea.Cmd) {
	var assets []AssetInfo
	for _, e := range m.track.Entries {
		assets = append(assets, e.Asset)
	}
	m.track = nil
	return m.startQueue(assets)
}

func renderTrackPrompt(p *trackPrompt) string {
	var b strings.Builder
	b.WriteString(dashboardHeaderStyle.Render("Track in afetch.yaml?") + "\n\n")
	focus := 0
	field := func(label, v string) {
		cursor := "  "
		if focus == p.Focus {
			cursor = "> "
			v += "_"
		}
		focus++
		fmt.Fprintf(&b, "%s%-7s %s\n", cursor, label, v)
	}
	for _, e := range p.Entries {
		if e.Dup {
			fmt.Fprintf(&b, "  %s: %s\n\n", e.Asset.Name, statusLoadingStyle.Render("already tracked"))
			continue
		}
		fmt.Fprintf(&b, "  %s\n", e.Asset.Name)
		field("Name:", e.App.Name)
		field("Mask:", e.App.AssetMask)
		word := "matches"
		if e.Matches == 1 {
			word = "match"
		}
		line := fmt.Sprintf("%d %s in %s", e.Matches, word, e.Asset.ReleaseTag)
		switch {
		case e.Matches == 0:
			line = statusErrorStyle.Render(line)
		case e.Matches > 1:
			line = statusUpdateStyle.Render(line + " (warning: the first match will be used)")
		}
		fmt.Fprintf(&b, "          %s\n\n", line)
	}
	field("Folder:", p.Dir)
	if p.Err != "" {
		b.WriteString("\n" + statusErrorStyle.Render(p.Err) + "\n")
	}
	b.WriteString(dashboardBarStyle.Render("Tab next field · Enter save & download · Esc skip") + "\n")
	return b.String()
}
