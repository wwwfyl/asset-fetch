package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
)

// Model structure for bubbletea - simplified unified version
type model struct {
	// Unified state management
	state    ViewState
	loading  bool
	quitting bool
	errorMsg string

	// Unified list view
	listView UnifiedListView

	// Download queue (always used, even for single downloads)
	downloadQueue    DownloadQueue
	downloading      bool
	downloadFinished bool
	downloadSuccess  bool
	downloadResult   string

	downloadHadErrors bool
	addFlow           bool
	offerTrack        bool
	track             *trackPrompt

	addInputActive bool
	addInput       string
	addInputErr    string

	// Helper components
	assetFormatter    AssetFormatter
	progressFormatter ProgressFormatter

	// Legacy fields for compatibility during transition
	releases         []Release
	fromReleasesView bool // true when user navigated from releases list

	// URL-based execution
	repoOwner         string
	repoName          string
	tag               string
	assetMask         string
	startWithReleases bool

	// Download lifecycle (per-model, not global)
	downloadCtx    context.Context
	downloadCancel context.CancelFunc
	queueCtx       context.Context // child of downloadCtx, one per download queue
	queueCancel    context.CancelFunc

	// Injected from config at startup
	gitHubToken string // effective token for the current single-app session
	globalToken string // top-level github_token from the YAML config, used as the per-app fallback
	downloadDir string // directory where assets are saved; defaults to cwd

	// All apps from the YAML config; consumed by the dashboard.
	apps []AppConfig

	// Dashboard state: one tile per app, plus the focused index.
	tiles        []TileInfo
	selectedTile int

	// fromDashboard is set when releases/assets were opened from a dashboard
	// tile, so `q` returns to the dashboard instead of quitting.
	fromDashboard bool

	// confirmUninstall toggles the "Uninstall <name>? [y/N]" overlay.
	confirmUninstall bool

	// Per-download progress shared between the download goroutine and the tick loop.
	currentProgress *ProgressState

	// Last known terminal width from tea.WindowSizeMsg; 0 until the first resize.
	width int
}

// Init bubbletea initialization
func (m model) Init() tea.Cmd {
	if m.errorMsg != "" {
		return nil
	}
	if m.state == StateDashboard {
		return initDashboardTiles(m)
	}
	return fetchReleases(m)
}

// Update bubbletea message processing - unified version
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		return m, nil
	case tea.KeyMsg:
		// Text fields take runes literally (including "q"); a paste arrives as one multi-rune KeyMsg.
		if msg.Type == tea.KeyRunes && !msg.Alt && (m.state == StateTrackPrompt || m.state == StateDashboard && m.addInputActive) {
			return m.insertText(strings.NewReplacer("\r", "", "\n", "").Replace(string(msg.Runes)))
		}
		key := msg.String()
		// While search input is active, "q" is a literal character, not the quit/back key.
		searchTyping := key == "q" && m.listView.searchActive && (m.state == StateReleases || m.state == StateAssets)
		if (key == "ctrl+c" || key == "q") && !searchTyping {
			if key == "q" && m.addFlow && m.errorMsg != "" {
				m.errorMsg = ""
				m.leaveAddFlow()
				m.loading = false
				m.state = StateDashboard
				return m, nil
			}
			if m.state == StateDownloading {
				if m.addFlow && key == "q" {
					m.queueCancel()
					m.downloadQueue.Reset()
					m.downloading = false
					m.errorMsg = ""
					m.leaveAddFlow()
					m.state = StateDashboard
					return m, initDashboardTiles(m)
				}
				if m.downloadCancel != nil {
					m.downloadCancel()
				}
				return m, func() tea.Msg {
					return cancelDownloadMsg{}
				}
			} else if m.state == StateAssets && m.fromReleasesView {
				// Go back to releases list
				m.listView.SetReleases(m.releases)
				m.state = StateReleases
				m.fromReleasesView = false
				return m, nil
			} else if m.fromDashboard && (m.state == StateReleases || m.state == StateAssets) {
				// Go back to the dashboard.
				m.state = StateDashboard
				m.fromReleasesView = false
				m.leaveAddFlow()
				return m, nil
			} else if m.state == StateDashboard && m.confirmUninstall {
				m.confirmUninstall = false
				return m, nil
			} else if key == "q" && m.state == StateDashboard && anyTileBusy(m.tiles) {
				// Quitting now would kill install/uninstall shell steps
				// mid-way and could leave an app half-installed; ctrl+c
				// stays as the emergency exit.
				return m, nil
			} else {
				m.quitting = true
				return m, tea.Quit
			}
		}

		// Handle state-specific navigation and actions
		switch m.state {
		case StateDashboard:
			return m.handleDashboardInput(key)
		case StateReleases:
			return m.handleReleasesInput(key)
		case StateAssets:
			return m.handleAssetsInput(key)
		case StateTrackPrompt:
			return m.handleTrackInput(key)
		case StateDownloading, StateFinished:
			// No input handling during download states
			return m, nil
		}

	case releasesMsg:
		m.releases = msg.releases
		// If a specific tag was requested, go directly to assets
		if m.tag != "" {
			m.listView.SetAssets(msg.assets)
			m.state = StateAssets
			m.loading = false
		} else if len(msg.assets) > 0 && !m.startWithReleases {
			// Show filtered assets directly if ASSET_MASK was used and not overridden by URL
			m.listView.SetAssets(msg.assets)
			m.state = StateAssets
			m.loading = false
		} else {
			// Show releases list
			m.listView.SetReleases(msg.releases)
			m.state = StateReleases
			m.loading = false
		}

	case errorMsg:
		m.errorMsg = string(msg)
		m.loading = false

	case tileUpdatedMsg:
		if msg.index >= 0 && msg.index < len(m.tiles) {
			t := &m.tiles[msg.index]
			if t.Status == TileStatusUpdating || t.Status == TileStatusUninstalling {
				break
			}
			if msg.err != "" {
				t.Status = TileStatusError
				t.Err = msg.err
			} else {
				t.LatestVersion = msg.latestVersion
				t.InstalledVersion = msg.installedVersion
				t.Status = TileStatusReady
			}
		}

	case tileOpCompleteMsg:
		if msg.index >= 0 && msg.index < len(m.tiles) {
			t := &m.tiles[msg.index]
			if msg.err != "" {
				t.Status = TileStatusError
				t.Err = msg.err
			} else {
				t.Status = TileStatusReady
				t.InstalledVersion = msg.newInstalled
				t.Err = ""
			}
		}

	case startDownloadProgressMsg:
		if m.downloadQueue.GetCurrent() == nil {
			return m, nil // queue already finished or cancelled
		}
		m.downloading = true
		m.state = StateDownloading
		return m, tea.Tick(time.Second, func(tick time.Time) tea.Msg {
			if !m.downloadQueue.IsEmpty() {
				return updateDownloadProgressMsg{asset: msg.asset}
			}
			return nil
		})

	case updateDownloadProgressMsg:
		cur := m.downloadQueue.GetCurrent()
		if !m.downloading || m.state != StateDownloading || cur == nil || *cur != msg.asset {
			return m, nil
		}
		downloaded, _ := m.currentProgress.Get()
		m.downloadQueue.UpdateProgress(downloaded, msg.asset.Size)

		return m, tea.Tick(time.Second, func(tick time.Time) tea.Msg {
			return updateDownloadProgressMsg{asset: msg.asset}
		})

	case downloadErrorMsg:
		if m.downloadQueue.GetCurrent() == nil {
			return m, nil
		}
		m.downloading = false
		m.downloadHadErrors = true
		return m.advanceQueue()

	case cancelDownloadMsg:
		// The shared download context is cancelled for good, so downloads
		// cannot be retried in this session — exit instead of stranding the
		// user on a dead screen. main() prints the cancellation notice.
		m.downloading = false
		m.quitting = true
		return m, tea.Quit

	case downloadCompleteMsg:
		if m.downloadQueue.GetCurrent() == nil {
			return m, nil
		}
		m.downloading = false

		// Get actual file size from filesystem for completed download
		var actualSize int64
		if fileInfo, err := os.Stat(msg.filename); err == nil {
			actualSize = fileInfo.Size()
		}

		// Mark current download as completed with actual file size
		m.downloadQueue.CompleteCurrentDownload(actualSize)

		return m.advanceQueue()
	}

	return m, nil
}

// Handle input when in releases state
func (m model) handleReleasesInput(key string) (tea.Model, tea.Cmd) {
	maxItems := len(m.listView.filteredItems)

	if m.listView.searchActive {
		if !m.listView.HandleSearchKey(key) {
			m.listView.searchActive = false
			if selectedRelease := m.listView.GetCurrentRelease(); selectedRelease != nil {
				m.selectRelease(selectedRelease)
			}
		}
		return m, nil
	}

	// Nav mode
	switch key {
	case "/":
		m.listView.ActivateSearch()
	case "up", "k":
		if m.listView.cursor > 0 {
			m.listView.cursor--
		}
	case "down", "j":
		if m.listView.cursor < maxItems-1 {
			m.listView.cursor++
		}
	case "esc":
		if m.listView.filter != "" {
			m.listView.SetFilter("")
		}
	case "enter", " ":
		if selectedRelease := m.listView.GetCurrentRelease(); selectedRelease != nil {
			m.selectRelease(selectedRelease)
		}
	}

	return m, nil
}

func (m *model) selectRelease(selectedRelease *Release) {
	m.listView.SetAssets(m.assetFormatter.BuildAssetInfos(*selectedRelease))
	m.state = StateAssets
	m.fromReleasesView = true
}

// Handle input when in assets state
func (m model) handleAssetsInput(key string) (tea.Model, tea.Cmd) {
	maxItems := len(m.listView.filteredItems)

	if m.listView.searchActive {
		if !m.listView.HandleSearchKey(key) {
			m.listView.searchActive = false
			return m.startDownload()
		}
		return m, nil
	}

	// Nav mode
	switch key {
	case "/":
		m.listView.ActivateSearch()
	case "up", "k":
		if m.listView.cursor > 0 {
			m.listView.cursor--
		}
	case "down", "j":
		if m.listView.cursor < maxItems-1 {
			m.listView.cursor++
		}
	case "esc":
		if m.listView.filter != "" {
			m.listView.SetFilter("")
		}
	case " ":
		m.listView.ToggleSelection()
	case "enter":
		return m.startDownload()
	}

	return m, nil
}

func (m model) startDownload() (tea.Model, tea.Cmd) {
	selectedAssets := m.listView.GetSelectedAssets()
	if len(selectedAssets) == 0 {
		if currentAsset := m.listView.GetCurrentAsset(); currentAsset != nil {
			selectedAssets = []AssetInfo{*currentAsset}
		}
	}
	if m.offerTrack {
		cwd, _ := os.Getwd()
		if p := buildTrackPrompt(m.repoOwner, m.repoName, selectedAssets, m.releases, m.apps, cwd); p != nil {
			m.track = p
			m.state = StateTrackPrompt
			return m, nil
		}
	}
	return m.startQueue(selectedAssets)
}

func (m model) startQueue(assets []AssetInfo) (tea.Model, tea.Cmd) {
	if len(assets) == 0 {
		return m, nil
	}
	m.downloadHadErrors = false
	m.downloadQueue.Reset()
	m.downloadQueue.AddMultiple(assets)
	m.queueCtx, m.queueCancel = context.WithCancel(m.downloadCtx)
	return m.startCurrent()
}

func (m model) startCurrent() (tea.Model, tea.Cmd) {
	asset := m.downloadQueue.GetCurrent()
	m.currentProgress = &ProgressState{}
	return m, tea.Batch(
		func() tea.Msg {
			return startDownloadProgressMsg{asset: *asset}
		},
		downloadAsset(m.queueCtx, *asset, m.gitHubToken, m.downloadDir, m.currentProgress),
	)
}

func (m model) advanceQueue() (tea.Model, tea.Cmd) {
	if m.downloadQueue.NextDownload() {
		return m.startCurrent()
	}
	return m.finishQueue()
}

func (m model) finishQueue() (tea.Model, tea.Cmd) {
	if m.queueCancel != nil {
		m.queueCancel()
	}
	m.downloadFinished = true
	m.downloadSuccess = !m.downloadHadErrors
	if m.downloadHadErrors {
		m.downloadResult = "Downloads completed with errors"
	} else {
		m.downloadResult = "All files downloaded and verified successfully"
	}
	if m.addFlow {
		m.leaveAddFlow()
		m.state = StateDashboard
		return m, initDashboardTiles(m)
	}
	m.state = StateFinished
	return m, tea.Quit
}

// leaveAddFlow drops the add-flow state so later dashboard downloads neither
// offer tracking nor reuse the folder picked in the prompt.
func (m *model) leaveAddFlow() {
	m.addFlow, m.fromDashboard, m.offerTrack = false, false, false
	m.downloadDir, _ = os.Getwd()
}

// handleDashboardInput handles key input when the dashboard is the active state.
func (m model) handleDashboardInput(key string) (tea.Model, tea.Cmd) {
	if m.loading {
		return m, nil
	}
	if m.confirmUninstall {
		switch key {
		case "y", "Y":
			m.confirmUninstall = false
			if m.selectedTile >= 0 && m.selectedTile < len(m.tiles) && m.selectedTile < len(m.apps) {
				t := &m.tiles[m.selectedTile]
				if t.Status == TileStatusUpdating || t.Status == TileStatusUninstalling {
					return m, nil
				}
				t.Status = TileStatusUninstalling
				t.Err = ""
				return m, startAppUninstall(m.selectedTile, m.apps[m.selectedTile])
			}
			return m, nil
		case "n", "N", "esc":
			m.confirmUninstall = false
		}
		return m, nil
	}

	if m.addInputActive {
		return m.handleAddInput(key)
	}
	if key == "a" {
		m.addInputActive = true
		m.addInput = ""
		m.addInputErr = ""
		return m, nil
	}

	n := len(m.tiles)
	if n == 0 {
		return m, nil
	}

	switch key {
	case "tab", "right", "l":
		m.selectedTile = (m.selectedTile + 1) % n
	case "shift+tab", "left", "h":
		m.selectedTile = (m.selectedTile - 1 + n) % n
	case "enter":
		return m.openAppReleases(m.selectedTile)
	case "u":
		if m.selectedTile >= 0 && m.selectedTile < len(m.tiles) && m.selectedTile < len(m.apps) {
			t := &m.tiles[m.selectedTile]
			if t.Status == TileStatusUpdating || t.Status == TileStatusUninstalling {
				return m, nil
			}
			t.Status = TileStatusUpdating
			t.Err = ""
			return m, startAppUpdate(m.downloadCtx, m.selectedTile, m.apps[m.selectedTile], m.globalToken)
		}
	case "d":
		if m.selectedTile >= 0 && m.selectedTile < len(m.apps) {
			m.confirmUninstall = true
		}
	}
	return m, nil
}

func (m model) handleAddInput(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.addInputActive = false
		m.addInput = ""
		m.addInputErr = ""
	case "backspace":
		if r := []rune(m.addInput); len(r) > 0 {
			m.addInput = string(r[:len(r)-1])
		}
	case "enter":
		owner, repo, tag, ok := parseRepoRef(strings.TrimSpace(m.addInput))
		if !ok {
			m.addInputErr = "expected owner/repo or a GitHub URL"
			return m, nil
		}
		m.addInputActive = false
		m.addInput = ""
		m.addInputErr = ""
		m.repoOwner, m.repoName, m.tag = owner, repo, tag
		m.startWithReleases = tag == ""
		m.assetMask = ""
		m.gitHubToken = tokenForRepo(owner, repo, m.apps, m.globalToken)
		m.addFlow = true
		m.fromDashboard = true
		m.offerTrack = true
		m.loading = true
		return m, fetchReleases(m)
	default:
		if utf8.RuneCountInString(key) == 1 {
			return m.insertText(key)
		}
	}
	return m, nil
}

func (m model) insertText(s string) (tea.Model, tea.Cmd) {
	if m.state == StateTrackPrompt {
		*m.track.fields()[m.track.Focus] += s
		m.track.updateMatches()
		return m, nil
	}
	m.addInput += s
	m.addInputErr = ""
	return m, nil
}

// openAppReleases switches the model to the releases/assets list for the app
// at idx, reusing the existing fetchReleases pipeline. fromDashboard is set so
// `q` later returns to the dashboard.
func (m model) openAppReleases(idx int) (tea.Model, tea.Cmd) {
	if idx < 0 || idx >= len(m.apps) {
		return m, nil
	}
	app := m.apps[idx]
	owner, name, ok := splitRepo(app.Repo)
	if !ok {
		m.errorMsg = "invalid repo: " + app.Repo
		return m, nil
	}
	m.repoOwner = owner
	m.repoName = name
	m.tag = ""
	m.startWithReleases = true
	m.assetMask = app.AssetMask
	m.gitHubToken = tokenForApp(app, m.globalToken)
	m.fromDashboard = true
	m.offerTrack = false
	m.loading = true
	return m, fetchReleases(m)
}

// View interface display - unified version
func (m model) View() string {
	// Overlay states take precedence over the in-progress view so that
	// errors and loading spinners are visible before lists are populated.
	switch {
	case m.quitting:
		return "Goodbye!\n"
	case m.errorMsg != "" && m.addFlow:
		return fmt.Sprintf("Error: %s\n\nPress q to return to the dashboard\n", m.errorMsg)
	case m.errorMsg != "":
		return fmt.Sprintf("Error: %s\n", m.errorMsg)
	case m.loading:
		return "Searching for available artifacts...\n"
	}

	switch m.state {
	case StateDashboard:
		return renderDashboard(m)
	case StateReleases, StateAssets:
		return m.listView.Render()
	case StateTrackPrompt:
		return renderTrackPrompt(m.track)
	case StateDownloading:
		return "Download progress:\n\n" +
			m.progressFormatter.RenderProgressTable(m.downloadQueue.assets, m.downloadQueue.progress)
	case StateFinished:
		return "Download results:\n\n" +
			m.progressFormatter.RenderProgressTable(m.downloadQueue.assets, m.downloadQueue.progress) +
			"\n" + m.downloadResult + "\n"
	}

	return "No artifacts found\n"
}
