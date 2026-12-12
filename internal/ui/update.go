package ui

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/rjbudzynski/radiogo/internal/appstate"
	"github.com/rjbudzynski/radiogo/internal/favorites"
	"github.com/rjbudzynski/radiogo/internal/radio"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case stationsLoadedMsg:
		if msg.gen != m.searchGen {
			return m, nil // discard stale response
		}
		m.loading = false
		m.browseErr = nil
		// Resolve the station to keep selected *before* the list is replaced:
		// the persisted selection from state.json wins on the first load of the
		// session, otherwise follow the station the cursor was already on.
		prev := m.restoredSelection
		if prev.IsZero() {
			prev = m.selectedStationRef()
		}
		m.browseStations = msg.stations
		if m.searchQuery != "" || m.browseMode == browseModeResults {
			m.browseIndex = 0
			m.restoredSelection = appstate.StationRef{}
		} else {
			m.restoreBrowseSelectionWith(prev)
		}
		m.stateDirty = true
		return m, persistStateDelayed()

	case stationsErrMsg:
		if msg.gen != m.searchGen {
			return m, nil // failure of a superseded request
		}
		m.loading = false
		m.browseErr = msg.err
		if idx := stationIndex(m.favorites, m.restoredSelection); idx >= 0 {
			m.browseIndex = idx
		}
		m.restoredSelection = appstate.StationRef{}
		// browseStations stays empty; activeList() will fall back to favorites
		return m, nil

	case categoriesLoadedMsg:
		if msg.gen != m.searchGen {
			return m, nil
		}
		m.loading = false
		m.browseErr = nil
		m.browseMode = msg.mode
		m.browseCategories = msg.categories
		m.browseIndex = 0
		return m, nil

	case metaUpdateMsg:
		// mpv reports an empty icy-title when a stream carries no metadata and
		// between songs. Recording it wiped the title being shown and filled the
		// history with entries that the same-station collapsing then hid — the
		// net effect was a list stuck on a single row.
		title := strings.TrimSpace(msg.title)
		if title == "" {
			return m, nil
		}
		m.trackTitle = title
		if m.nowPlaying != nil {
			m.recordTrack(m.nowPlaying.Name, title)
		}
		// Persist the new history entry: without this the list only ever
		// reached disk via an unrelated navigation, so a session that ended
		// without a clean quit started again with an empty history.
		return m, persistStateDelayed()

	case pauseStateMsg:
		m.paused = msg.paused
		return m, nil

	case playerStoppedMsg:
		m.nowPlaying = nil
		m.trackTitle = ""
		m.paused = false
		if msg.err != nil {
			m.playErr = fmt.Errorf("playback stopped: %w", msg.err)
		}
		return m, nil

	case favSaveErrMsg:
		m.saveErr = msg.err
		return m, nil

	case stateSavedMsg:
		m.stateErr = nil
		return m, nil

	case stateSaveErrMsg:
		m.stateErr = msg.err
		return m, nil

	case persistStateMsg:
		// Persist state if still dirty after debounce delay.
		if m.stateDirty {
			m.stateDirty = false
			return m, m.persistStateCmd()
		}
		return m, nil

	case tea.MouseMsg:
		// Tab bar click (Y=0).
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft && msg.Y == 0 {
			if tab := tabAtX(msg.X); tab >= 0 {
				m.activeTab = tab
				m.stateDirty = true
				return m, persistStateDelayed()
			}
			return m, nil
		}

		// Scroll wheel — navigate the list on any Y.
		if msg.Button == tea.MouseButtonWheelUp && m.activeTab != tabHelp {
			idx := m.activeIndex() - 1
			if idx < 0 {
				idx = 0
			}
			m.setActiveIndex(idx)
			m.stateDirty = true
			return m, persistStateDelayed()
		}
		if msg.Button == tea.MouseButtonWheelDown && m.activeTab != tabHelp {
			count := m.activeCount()
			idx := m.activeIndex() + 1
			if idx >= count {
				idx = count - 1
			}
			m.setActiveIndex(idx)
			m.stateDirty = true
			return m, persistStateDelayed()
		}

		// Left click in the list pane — select and play.
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			leftWidth := m.width * 40 / 100
			if msg.X < leftWidth {
				if station := m.listHitTest(msg.Y); station >= 0 {
					m.setActiveIndex(station)
					m.stateDirty = true
					return m, tea.Batch(persistStateDelayed(), m.playSelected())
				}
			}
		}

		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	// Propagate spinner ticks.
	if m.loading {
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Ctrl+C quits unconditionally — including while the search box has focus,
	// where every other key belongs to the text input.
	if msg.Type == tea.KeyCtrlC {
		return m.quitNow()
	}

	// Search input mode — route most keys to the textinput.
	if m.searching {
		switch {
		case isKey(msg, keys.Escape):
			m.searching = false
			m.searchInput.Blur()
			return m, nil

		case isKey(msg, keys.Enter):
			m.searching = false
			m.searchInput.Blur()
			q := m.searchInput.Value()
			if q == "" && m.searchQuery == "" {
				return m, nil
			}
			m.searchQuery = q
			m.loading = true
			m.browseIndex = 0
			m.searchGen++
			return m, tea.Batch(m.persistStateCmd(), m.spinner.Tick, m.reloadBrowseCmd(m.searchGen))

		default:
			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			return m, cmd
		}
	}

	switch {
	case isKey(msg, keys.Quit):
		return m.quitNow()

	case isKey(msg, keys.Tab):
		m.activeTab = (m.activeTab + 1) % 3
		m.infoScroll = 0
		m.stateDirty = true
		return m, persistStateDelayed()

	case isKey(msg, keys.Up):
		if m.activeTab == tabHelp {
			return m, nil
		}
		idx := m.activeIndex() - 1
		if idx < 0 {
			idx = 0
		}
		m.setActiveIndex(idx)
		m.stateDirty = true
		return m, persistStateDelayed()

	case isKey(msg, keys.Down):
		if m.activeTab == tabHelp {
			return m, nil
		}
		count := m.activeCount()
		idx := m.activeIndex() + 1
		if idx >= count {
			idx = count - 1
		}
		m.setActiveIndex(idx)
		m.stateDirty = true
		return m, persistStateDelayed()

	case isKey(msg, keys.PaneUp):
		m.scrollInfo(-1)
		return m, nil

	case isKey(msg, keys.PaneDown):
		m.scrollInfo(1)
		return m, nil

	case isKey(msg, keys.PageUp):
		m.scrollInfo(-m.infoPageSize())
		return m, nil

	case isKey(msg, keys.PageDown):
		m.scrollInfo(m.infoPageSize())
		return m, nil

	case isKey(msg, keys.Enter):
		if m.activeTab == tabHelp {
			return m, nil
		}
		if m.activeTab == tabBrowse {
			switch m.browseMode {
			case browseModeCategories:
				idx := m.browseIndex
				m.browseHistory = append(m.browseHistory, m.browseMode)
				m.loading = true
				m.searchGen++
				switch idx {
				case 0: // Tags
					return m, loadTags(m.searchGen)
				case 1: // Countries
					return m, loadCountries(m.searchGen)
				case 2: // Languages
					return m, loadLanguages(m.searchGen)
				case 3: // Codecs
					return m, loadCodecs(m.searchGen)
				}
			case browseModeTags, browseModeCountries, browseModeLanguages, browseModeCodecs:
				idx := m.browseIndex
				if idx >= 0 && idx < len(m.browseCategories) {
					cat := m.browseCategories[idx]
					m.browseFilterValue = cat.Name
					m.browseFilterType = m.currentFilterType()
					m.browseHistory = append(m.browseHistory, m.browseMode)
					m.browseMode = browseModeResults
					m.loading = true
					m.searchGen++
					return m, tea.Batch(m.persistStateCmd(), m.spinner.Tick, m.reloadBrowseCmd(m.searchGen))
				}
			}
		}
		return m, m.playSelected()

	case isKey(msg, keys.Back):
		if m.activeTab == tabBrowse && m.searchQuery != "" {
			m.searchQuery = ""
			m.loading = true
			m.searchGen++
			return m, tea.Batch(m.persistStateCmd(), m.spinner.Tick, m.reloadBrowseCmd(m.searchGen))
		}
		if m.activeTab == tabBrowse && len(m.browseHistory) > 0 {
			prevMode := m.browseHistory[len(m.browseHistory)-1]
			m.browseHistory = m.browseHistory[:len(m.browseHistory)-1]
			m.browseMode = prevMode
			m.browseIndex = 0
			if prevMode != browseModeResults {
				m.browseFilterType = ""
				m.browseFilterValue = ""
			}
			if prevMode == browseModeCategories {
				m.browseCategories = categoryMenuCategories()
				return m, nil
			}
			if prevMode == browseModeTop {
				// The list still holds the last filtered page; refetch the
				// top stations (or the current sort/search of them).
				m.loading = true
				m.searchGen++
				return m, tea.Batch(m.persistStateCmd(), m.spinner.Tick, m.reloadBrowseCmd(m.searchGen))
			}
			return m, nil
		}
		return m, nil

	case isKey(msg, keys.Category):
		if m.activeTab == tabBrowse && m.browseMode == browseModeTop {
			m.browseHistory = append(m.browseHistory, m.browseMode)
			m.browseMode = browseModeCategories
			m.browseCategories = categoryMenuCategories()
			m.browseIndex = 0
			return m, nil
		}
		return m, nil

	case isKey(msg, keys.Sort):
		if m.activeTab == tabBrowse && !m.isCategoryMode() {
			m.browseSort = cycleBrowseSort(m.browseSort)
			m.loading = true
			m.searchGen++
			return m, tea.Batch(m.persistStateCmd(), m.spinner.Tick, m.reloadBrowseCmd(m.searchGen))
		}
		return m, nil

	case isKey(msg, keys.Fav):
		if m.activeTab == tabHelp {
			return m, nil
		}
		if s := m.selectedStation(); s != nil {
			m.favorites = favorites.Toggle(m.favorites, *s)
			m.clampSelection()
			favs := m.favorites
			m.stateDirty = true
			return m, tea.Batch(
				persistStateDelayed(),
				func() tea.Msg {
					if err := favorites.Save(favs); err != nil {
						return favSaveErrMsg{err}
					}
					return nil
				},
			)
		}
		return m, nil

	case isKey(msg, keys.Search):
		// Only a station list can be searched: in a category list the results
		// would be fetched but never rendered (the pane still shows categories).
		if m.activeTab == tabBrowse && !m.isCategoryMode() {
			m.searching = true
			m.searchInput.SetValue(m.searchQuery)
			m.searchInput.Focus()
		}
		return m, nil

	case isKey(msg, keys.Pause):
		if m.player.IsRunning() {
			m.player.Pause()
		}
		return m, nil

	case isKey(msg, keys.VolUp):
		if m.volume < 100 {
			m.volume += 5
			if m.volume > 100 {
				m.volume = 100
			}
			m.player.SetVolume(m.volume)
			m.stateDirty = true
			return m, persistStateDelayed()
		}
		return m, nil

	case isKey(msg, keys.VolDown):
		if m.volume > 0 {
			m.volume -= 5
			if m.volume < 0 {
				m.volume = 0
			}
			m.player.SetVolume(m.volume)
			m.stateDirty = true
			return m, persistStateDelayed()
		}
		return m, nil
	}

	return m, nil
}

// scrollInfo moves the info pane viewport by delta rows, clamped to its content.
func (m *Model) scrollInfo(delta int) {
	m.infoScroll = clamp(m.infoScroll+delta, 0, m.infoScrollLimit())
}

// infoPageSize is roughly one info pane viewport, for pgup/pgdown.
func (m Model) infoPageSize() int {
	_, _, innerH := m.paneSizes()
	return max(innerH-2, 1)
}

// quitNow persists the current state, stops playback and exits.
func (m Model) quitNow() (tea.Model, tea.Cmd) {
	if err := appstate.Save(m.stateSnapshot()); err != nil {
		m.stateErr = err
	}
	m.player.Stop()
	return m, tea.Quit
}

// playSelected starts playback of the currently highlighted station.
func (m *Model) playSelected() tea.Cmd {
	s := m.selectedStation()
	if s == nil {
		return nil
	}
	station := *s

	prog := currentProgram // set in main.go via SetProgram
	m.nowPlaying = &station
	m.trackTitle = ""
	m.paused = false
	m.playErr = nil // a fresh start clears the previous failure
	m.infoScroll = 0
	m.recordHistory(time.Now(), station.Name, "")

	err := m.player.Play(
		station,
		m.volume,
		func(mm radio.MetaMsg) {
			if prog != nil {
				prog.Send(metaUpdateMsg{title: mm.Title})
			}
		},
		func(pm radio.PauseStateMsg) {
			if prog != nil {
				prog.Send(pauseStateMsg{paused: pm.Paused})
			}
		},
		func(sm radio.PlayerStoppedMsg) {
			if prog != nil {
				prog.Send(playerStoppedMsg{err: sm.Err})
			}
		},
	)
	if err != nil {
		if isExecNotFound(err) {
			m.playErr = fmt.Errorf("mpv is required for playback but was not found in PATH")
		} else {
			m.playErr = err
		}
		m.nowPlaying = nil
	}
	// Persist the history entry this play just added.
	return persistStateDelayed()
}

// isKey is a small helper to check a key binding.
func isKey(msg tea.KeyMsg, b key.Binding) bool {
	return key.Matches(msg, b)
}

// isExecNotFound reports whether err is an "executable not found" error from exec.Command.
func isExecNotFound(err error) bool {
	var execErr *exec.Error
	return errors.As(err, &execErr) && execErr.Err == exec.ErrNotFound
}

// currentProgram is set by main so callbacks can send messages.
var currentProgram *tea.Program

// SetProgram injects the running tea.Program reference for async callbacks.
func SetProgram(p *tea.Program) { currentProgram = p }
