package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// tileWidth is the inner content width of one dashboard card (Width set on the
// lipgloss style, excluding border but already including the horizontal padding
// that the style applies). tileOuterWidth adds the two-rune rounded border.
const (
	tileWidth      = 24
	tileOuterWidth = tileWidth + 2
)

// renderDashboard returns the multi-app dashboard view, laying out one card
// per app and wrapping rows to fit the current terminal width.
func renderDashboard(m model) string {
	if len(m.tiles) == 0 {
		return "No apps configured.\n"
	}

	boxes := make([]string, len(m.tiles))
	for i, t := range m.tiles {
		boxes[i] = renderTile(t, i == m.selectedTile)
	}

	cols := len(boxes)
	if m.width > 0 {
		cols = m.width / tileOuterWidth
		if cols < 1 {
			cols = 1
		}
		if cols > len(boxes) {
			cols = len(boxes)
		}
	}

	rows := make([]string, 0, (len(boxes)+cols-1)/cols)
	for i := 0; i < len(boxes); i += cols {
		end := i + cols
		if end > len(boxes) {
			end = len(boxes)
		}
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, boxes[i:end]...))
	}
	grid := lipgloss.JoinVertical(lipgloss.Left, rows...)
	bar := dashboardBarStyle.Render(dashboardBarText(m))

	header := dashboardHeaderStyle.Render("afetch")
	return header + "\n\n" + grid + "\n" + bar + "\n"
}

// dashboardBarText returns the bottom hint line; the uninstall confirm prompt
// replaces the default key hints while it is active.
func dashboardBarText(m model) string {
	if m.confirmUninstall && m.selectedTile >= 0 && m.selectedTile < len(m.tiles) {
		return confirmPromptStyle.Render("Uninstall " + m.tiles[m.selectedTile].Name + "? [y/N]")
	}
	if m.addInputActive {
		out := "Add repo: " + m.addInput + "█"
		if m.addInputErr != "" {
			out += "  " + m.addInputErr
		}
		return out
	}
	if anyTileBusy(m.tiles) {
		return "Tab/←/→ navigate · operation in progress… · ctrl+c force quit"
	}
	return "Tab/←/→ navigate · a add · u update · d uninstall · Enter releases · q quit"
}

// anyTileBusy reports whether any tile has an update or uninstall in flight.
func anyTileBusy(tiles []TileInfo) bool {
	for _, t := range tiles {
		if t.Status == TileStatusUpdating || t.Status == TileStatusUninstalling {
			return true
		}
	}
	return false
}

// renderTile renders one card. selected toggles the accent border.
func renderTile(t TileInfo, selected bool) string {
	lines := []string{
		tileNameStyle.Render(t.Name),
		"GitHub: " + dashVersion(t.LatestVersion),
		"Local:  " + dashVersion(t.InstalledVersion),
		renderTileStatus(t),
	}
	body := strings.Join(lines, "\n")
	if selected {
		return tileSelectedStyle.Render(body)
	}
	return tileStyle.Render(body)
}

// renderTileStatus formats the bottom status line based on the tile state.
func renderTileStatus(t TileInfo) string {
	switch t.Status {
	case TileStatusLoading:
		return statusLoadingStyle.Render("loading…")
	case TileStatusError:
		msg := t.Err
		if msg == "" {
			msg = "error"
		}
		return statusErrorStyle.Render("✗ " + truncateStatus(msg, tileWidth-2))
	case TileStatusUpdating:
		return statusLoadingStyle.Render("↻ updating…")
	case TileStatusUninstalling:
		return statusLoadingStyle.Render("↻ removing…")
	case TileStatusReady:
		if t.InstalledVersion == "" && t.FileApp {
			return statusUpdateStyle.Render("● update available")
		}
		if t.InstalledVersion == "" {
			return statusLoadingStyle.Render("(not installed)")
		}
		if t.LatestVersion != "" && t.InstalledVersion != t.LatestVersion {
			return statusUpdateStyle.Render("● update available")
		}
		return statusUpToDateStyle.Render("✓ up to date")
	}
	return ""
}

// dashVersion replaces an empty version string with a dash placeholder so the
// card stays aligned visually.
func dashVersion(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// truncateStatus trims s to at most max runes, appending an ellipsis when cut.
func truncateStatus(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

var (
	tileStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("240")).
			Padding(0, 1).
			Width(tileWidth)

	tileSelectedStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("205")).
				Padding(0, 1).
				Width(tileWidth)

	tileNameStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231"))

	statusLoadingStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	statusErrorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	statusUpdateStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	statusUpToDateStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("82"))

	dashboardHeaderStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231"))
	dashboardBarStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).PaddingTop(1)
	confirmPromptStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
)
