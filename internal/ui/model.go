package ui

import (
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rjbudzynski/radiogo/internal/appstate"
	"github.com/rjbudzynski/radiogo/internal/config"
	"github.com/rjbudzynski/radiogo/internal/radio"
)

const (
	tabBrowse    = 0
	tabFavorites = 1
	tabHelp      = 2
)

type BrowseMode int

const (
	browseModeTop BrowseMode = iota
	browseModeCategories
	browseModeTags
	browseModeCountries
	browseModeLanguages
	browseModeCodecs
	browseModeResults
)

type BrowseSort int

const (
	browseSortVotesDesc BrowseSort = iota
	browseSortBitrateDesc
	browseSortNameAsc
)

func parseBrowseSort(s string) BrowseSort {
	switch s {
	case "bitrate_desc":
		return browseSortBitrateDesc
	case "name_asc":
		return browseSortNameAsc
	default:
		return browseSortVotesDesc
	}
}

func cycleBrowseSort(s BrowseSort) BrowseSort {
	switch s {
	case browseSortVotesDesc:
		return browseSortBitrateDesc
	case browseSortBitrateDesc:
		return browseSortNameAsc
	default:
		return browseSortVotesDesc
	}
}

func (s BrowseSort) order() (string, bool) {
	switch s {
	case browseSortBitrateDesc:
		return "bitrate", true
	case browseSortNameAsc:
		return "name", false
	default:
		return "votes", true
	}
}

func (s BrowseSort) String() string {
	switch s {
	case browseSortBitrateDesc:
		return "bitrate↓"
	case browseSortNameAsc:
		return "name↑"
	default:
		return "votes↓"
	}
}

func (s BrowseSort) snapshot() string {
	switch s {
	case browseSortBitrateDesc:
		return "bitrate_desc"
	case browseSortNameAsc:
		return "name_asc"
	default:
		return "votes_desc"
	}
}

// Async messages sent by background goroutines into the Bubble Tea loop.

type stationsLoadedMsg struct {
	stations []radio.Station
	gen      int
}
type stationsErrMsg struct {
	err error
	gen int
}
type categoriesLoadedMsg struct {
	categories []radio.Category
	mode       BrowseMode
	gen        int
}
type metaUpdateMsg struct{ title string }
type pauseStateMsg struct{ paused bool }
type playerStoppedMsg struct{ err error }
type favSaveErrMsg struct{ err error }
type stateSavedMsg struct{}
type stateSaveErrMsg struct{ err error }
type persistStateMsg struct{} // triggers deferred state persistence

// recentEntry is a single item in the recently-played history.
type recentEntry struct {
	Time        time.Time `json:"time"`
	StationName string    `json:"station_name"`
	TrackTitle  string    `json:"track_title,omitempty"`
}

// PlayerController is the subset of Player the model needs, broken out as an
// interface so tests can verify playback commands without a real mpv.
type PlayerController interface {
	Play(station radio.Station, volume int, onMeta radio.MetaCallback, onPause radio.PauseCallback, onStop radio.StopCallback) error
	Pause()
	SetVolume(vol int)
	Stop()
	IsRunning() bool
}

// Model is the root Bubble Tea model.
type Model struct {
	// Layout
	width  int
	height int

	// Tabs / navigation
	activeTab   int
	browseIndex int
	favIndex    int
	searching   bool
	searchInput textinput.Model
	searchQuery string

	// Categorized browsing
	browseMode        BrowseMode
	browseCategories  []radio.Category
	browseHistory     []BrowseMode
	browseFilterType  string // tag, country, language, codec
	browseFilterValue string
	browseSort        BrowseSort

	// Data
	browseStations    []radio.Station
	favorites         []radio.Station
	searchGen         int // incremented on each search/load; stale responses are discarded
	restoredSelection appstate.StationRef

	// Playback
	player        PlayerController
	nowPlaying    *radio.Station
	trackTitle    string
	volume        int
	paused        bool
	recentHistory []recentEntry // up to 10 most recent; newest first

	// UI state
	loading    bool
	browseErr  error // non-fatal: shown as inline banner
	favLoadErr error // non-fatal: shown on Favorites tab
	saveErr    error // non-fatal: shown as inline banner
	stateErr   error // non-fatal: shown as inline banner
	playErr    error // non-fatal: shown in the status bar when playback dies
	infoScroll int   // first visible row of the info pane
	spinner    spinner.Model
	stateDirty bool // true if state needs persistence (debounced)
}

// New constructs a fresh Model.
func New(favs []radio.Station, restored *appstate.State, favLoadErr error) Model {
	si := textinput.New()
	si.Placeholder = "station name…"
	si.CharLimit = 80

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(colorAccent)

	m := Model{
		activeTab:   tabBrowse,
		favorites:   favs,
		favLoadErr:  favLoadErr,
		player:      &radio.Player{},
		volume:      80,
		searchInput: si,
		spinner:     sp,
		loading:     true,
		searchGen:   1, // matches the gen passed by Init
	}

	if restored == nil {
		return m
	}

	m.volume = clamp(restored.Volume, 0, 100)
	m.activeTab = normalizeTab(restored.ActiveTab)
	m.searchQuery = restored.SearchQuery
	m.browseSort = parseBrowseSort(restored.BrowseSort)
	m.restoredSelection = restored.SelectedStation

	if idx := stationIndex(favs, restored.SelectedStation); idx >= 0 {
		m.favIndex = idx
	}

	if len(restored.RecentHistory) > 0 {
		m.recentHistory = make([]recentEntry, len(restored.RecentHistory))
		for i, e := range restored.RecentHistory {
			m.recentHistory[i] = recentEntry{
				Time:        e.Time,
				StationName: e.StationName,
				TrackTitle:  e.TrackTitle,
			}
		}
	}

	return m
}

// Init starts the spinner and loads the initial browse list.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		m.reloadBrowseCmd(m.searchGen),
	)
}

func (m *Model) browseSearchOptions(name string) radio.SearchOptions {
	order, reverse := m.browseSort.order()
	opts := radio.SearchOptions{
		Order:   order,
		Reverse: reverse,
		Limit:   config.DefaultLimit,
	}
	if name != "" {
		opts.Name = name
	}
	if m.browseFilterType != "" && m.browseFilterValue != "" {
		switch m.browseFilterType {
		case "tag":
			opts.Tag = m.browseFilterValue
		case "country":
			opts.Country = m.browseFilterValue
		case "language":
			opts.Language = m.browseFilterValue
		case "codec":
			opts.Codec = m.browseFilterValue
		}
	}
	return opts
}

func (m *Model) reloadBrowseCmd(gen int) tea.Cmd {
	return func() tea.Msg {
		var (
			stations []radio.Station
			err      error
		)
		if m.searchQuery == "" && m.browseFilterType == "" && m.browseSort == browseSortVotesDesc {
			stations, err = radio.TopStations(config.DefaultLimit)
		} else {
			stations, err = radio.SearchStationsWithOptions(m.browseSearchOptions(m.searchQuery))
		}
		if err != nil {
			return stationsErrMsg{err, gen}
		}
		return stationsLoadedMsg{stations, gen}
	}
}

func loadTags(gen int) tea.Cmd {
	return func() tea.Msg {
		cats, err := radio.ListTags(config.DefaultLimit)
		if err != nil {
			return stationsErrMsg{err, gen}
		}
		return categoriesLoadedMsg{cats, browseModeTags, gen}
	}
}

func loadCountries(gen int) tea.Cmd {
	return func() tea.Msg {
		cats, err := radio.ListCountries()
		if err != nil {
			return stationsErrMsg{err, gen}
		}
		return categoriesLoadedMsg{cats, browseModeCountries, gen}
	}
}

func loadLanguages(gen int) tea.Cmd {
	return func() tea.Msg {
		cats, err := radio.ListLanguages()
		if err != nil {
			return stationsErrMsg{err, gen}
		}
		return categoriesLoadedMsg{cats, browseModeLanguages, gen}
	}
}

func loadCodecs(gen int) tea.Cmd {
	return func() tea.Msg {
		cats, err := radio.ListCodecs(config.DefaultLimit)
		if err != nil {
			return stationsErrMsg{err, gen}
		}
		return categoriesLoadedMsg{cats, browseModeCodecs, gen}
	}
}

func categoryMenuCategories() []radio.Category {
	return []radio.Category{
		{Name: "Tags"},
		{Name: "Countries"},
		{Name: "Languages"},
		{Name: "Codecs"},
	}
}

// listHeaderLines returns the number of lines rendered above the station rows
// inside the list pane (error banner + search/context line).
func (m *Model) listHeaderLines() int {
	n := 0
	if m.browseErr != nil && m.activeTab == tabBrowse {
		n++ // error line
		if m.browseIsFallback() {
			n++ // "directory unavailable — showing favorites" notice
		}
	}
	if m.activeTab == tabBrowse {
		n++ // search/context line (always present on Browse tab)
	}
	return n
}

// hasStationCursor reports whether the current view has a station under the
// cursor. Category lists (tags, countries, …) and the Help tab do not, so
// actions that need a station — favouriting, playing, clicking a row, saving a
// selection — must be no-ops there rather than reaching into a stale list.
func (m *Model) hasStationCursor() bool {
	return m.activeTab != tabHelp && !m.isCategoryMode()
}

// listHitTest maps a terminal Y coordinate to a station index in activeList,
// or returns -1 if the coordinate is outside the visible station rows.
// It mirrors the scroll-window calculation in renderListPane.
func (m *Model) listHitTest(y int) int {
	if m.loading || !m.hasStationCursor() {
		return -1
	}
	list := m.activeList()
	if len(list) == 0 {
		return -1
	}

	headerLines := m.listHeaderLines()
	// innerH mirrors renderListPane: height arg is (m.height - statusBarHeight - tabBarHeight - 2)
	innerH := (m.height - 5) - headerLines - 2
	if innerH < 1 {
		return -1
	}

	// Reproduce the scroll-window start offset used at render time.
	idx := m.activeIndex()
	start := 0
	if idx > innerH-1 {
		start = idx - innerH + 1
	}

	// List rows start at: tabBar(1) + top pane border(1) + headerLines
	listStartY := 2 + headerLines
	row := y - listStartY
	if row < 0 || row >= innerH {
		return -1
	}
	station := start + row
	if station < 0 || station >= len(list) {
		return -1
	}
	return station
}

// For the Help tab (or Browse fallback when directory unreachable), returns favorites.
func (m *Model) activeList() []radio.Station {
	switch m.activeTab {
	case tabFavorites:
		return m.favorites
	case tabHelp:
		return nil
	default: // tabBrowse
		if len(m.browseStations) == 0 && m.browseErr != nil {
			return m.favorites // fallback when directory unreachable
		}
		return m.browseStations
	}
}

// browseIsFallback reports whether the Browse tab is showing favorites as a fallback
// due to a directory error (not zero search results).
func (m *Model) browseIsFallback() bool {
	return m.activeTab == tabBrowse && len(m.browseStations) == 0 && len(m.favorites) > 0 && m.browseErr != nil
}

// isCategoryMode reports whether the Browse tab is currently showing category names.
func (m *Model) isCategoryMode() bool {
	if m.activeTab != tabBrowse {
		return false
	}
	switch m.browseMode {
	case browseModeCategories, browseModeTags, browseModeCountries, browseModeLanguages, browseModeCodecs:
		return true
	default:
		return false
	}
}

// activeIndex returns/sets the cursor for the current tab/mode.
func (m *Model) activeIndex() int {
	if m.activeTab == tabFavorites {
		return m.favIndex
	}
	return m.browseIndex
}

func (m *Model) activeCount() int {
	if m.activeTab == tabFavorites {
		return len(m.favorites)
	}
	if m.activeTab == tabHelp {
		return 0
	}
	// tabBrowse
	if m.isCategoryMode() {
		return len(m.browseCategories)
	}
	return len(m.activeBrowseList())
}

func (m *Model) currentFilterType() string {
	switch m.browseMode {
	case browseModeTags:
		return "tag"
	case browseModeCountries:
		return "country"
	case browseModeLanguages:
		return "language"
	case browseModeCodecs:
		return "codec"
	default:
		return ""
	}
}

func (m *Model) setActiveIndex(i int) {
	if m.activeTab == tabFavorites {
		if m.favIndex == i {
			return
		}
		m.favIndex = i
	} else {
		if m.browseIndex == i {
			return
		}
		m.browseIndex = i
	}
	// A different station is in the info pane now: start it at the top.
	m.infoScroll = 0
}

func (m *Model) selectedStation() *radio.Station {
	if !m.hasStationCursor() {
		return nil
	}
	list := m.activeList()
	idx := m.activeIndex()
	if idx < 0 || idx >= len(list) {
		return nil
	}
	s := list[idx]
	return &s
}

func (m *Model) stationForTab(tab int) *radio.Station {
	switch tab {
	case tabFavorites:
		return stationAt(m.favorites, m.favIndex)
	case tabBrowse:
		if len(m.browseStations) == 0 && m.browseErr != nil {
			return stationAt(m.favorites, m.browseIndex)
		}
		return stationAt(m.browseStations, m.browseIndex)
	default:
		if s := stationAt(m.browseStations, m.browseIndex); s != nil {
			return s
		}
		return stationAt(m.favorites, m.favIndex)
	}
}

func (m *Model) selectedStationRef() appstate.StationRef {
	if !m.hasStationCursor() {
		return appstate.StationRef{}
	}
	s := m.stationForTab(m.activeTab)
	if s == nil {
		return appstate.StationRef{}
	}
	return appstate.StationRef{
		UUID: s.UUID,
		URL:  s.URL,
	}
}

func (m *Model) stateSnapshot() appstate.State {
	history := make([]appstate.RecentEntry, len(m.recentHistory))
	for i, e := range m.recentHistory {
		history[i] = appstate.RecentEntry{
			Time:        e.Time,
			StationName: e.StationName,
			TrackTitle:  e.TrackTitle,
		}
	}
	return appstate.State{
		Volume:          m.volume,
		ActiveTab:       m.activeTab,
		SearchQuery:     m.searchQuery,
		BrowseSort:      m.browseSort.snapshot(),
		SelectedStation: m.selectedStationRef(),
		RecentHistory:   history,
	}
}

func (m *Model) persistStateCmd() tea.Cmd {
	state := m.stateSnapshot()
	return func() tea.Msg {
		if err := appstate.Save(state); err != nil {
			return stateSaveErrMsg{err: err}
		}
		return stateSavedMsg{}
	}
}

// persistStateDelayed returns a command that persists state after a short delay.
// This debounces rapid state changes (e.g., navigation) to reduce disk I/O.
func persistStateDelayed() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg {
		return persistStateMsg{}
	})
}

// restoreBrowseSelectionWith moves the cursor to ref in the current browse list
// and clamps it to the list length. The persisted selection is consumed here.
func (m *Model) restoreBrowseSelectionWith(ref appstate.StationRef) {
	if !ref.IsZero() {
		if idx := stationIndex(m.browseStations, ref); idx >= 0 {
			m.browseIndex = idx
		}
	}
	m.restoredSelection = appstate.StationRef{}
	m.browseIndex = clampIndex(m.browseIndex, len(m.browseStations))
}

func (m *Model) clampSelection() {
	m.browseIndex = clampIndex(m.browseIndex, len(m.activeBrowseList()))
	m.favIndex = clampIndex(m.favIndex, len(m.favorites))
}

func (m *Model) activeBrowseList() []radio.Station {
	if len(m.browseStations) == 0 && m.browseErr != nil {
		return m.favorites
	}
	return m.browseStations
}

func stationAt(list []radio.Station, idx int) *radio.Station {
	if idx < 0 || idx >= len(list) {
		return nil
	}
	s := list[idx]
	return &s
}

func stationIndex(list []radio.Station, ref appstate.StationRef) int {
	for i, station := range list {
		if ref.UUID != "" && station.UUID == ref.UUID {
			return i
		}
		if ref.URL != "" && station.URL == ref.URL {
			return i
		}
	}
	return -1
}

func clampIndex(idx, n int) int {
	if n <= 0 {
		return 0
	}
	if idx < 0 {
		return 0
	}
	if idx >= n {
		return n - 1
	}
	return idx
}

func clamp(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func normalizeTab(tab int) int {
	if tab < tabBrowse || tab > tabHelp {
		return tabBrowse
	}
	return tab
}

// recentHistoryLimit bounds the stored history. It is larger than any pane so
// the list always fills the space available on tall terminals.
const recentHistoryLimit = 30

// recordHistory prepends a playback entry, keeping the newest entries only.
func (m *Model) recordHistory(t time.Time, stationName, trackTitle string) {
	m.recentHistory = append(
		[]recentEntry{{Time: t, StationName: stationName, TrackTitle: trackTitle}},
		m.recentHistory...,
	)
	if len(m.recentHistory) > recentHistoryLimit {
		m.recentHistory = m.recentHistory[:recentHistoryLimit]
	}
	m.stateDirty = true
}

// recordTrack notes a track title for the station that is playing. mpv repeats
// the same title while a track lasts, so a repeat of the newest title is
// ignored rather than filling the history with duplicates. A station
// broadcasting its own name between songs is not a track either.
func (m *Model) recordTrack(stationName, title string) {
	if stationBanner(title, stationName) {
		return
	}
	if n := len(m.recentHistory); n > 0 {
		newest := m.recentHistory[0]
		if newest.StationName == stationName && newest.TrackTitle == title {
			return
		}
	}
	m.recordHistory(time.Now(), stationName, title)
}

// stationBanner reports whether title is the station naming itself rather than a
// track. Between songs stations send a banner as their ICY title — "Radio Nowy
// Świat - Pion i poziom!" on "Radio Nowy Świat 256k" — which would otherwise put
// a line naming the station between every pair of tracks.
func stationBanner(title, stationName string) bool {
	t, s := foldForMatch(title), foldForMatch(stationName)
	if t == "" || s == "" {
		return false
	}
	// The title opens with the station's name.
	if len(s) >= 6 && strings.HasPrefix(t, s) {
		return true
	}
	// ...or shares most of its opening with it, which is how a banner reads when
	// the station name carries a suffix the banner drops ("… 256k" vs "… - Pion
	// i poziom!"). Guarded so short names cannot swallow real tracks.
	common := 0
	for common < len(t) && common < len(s) && t[common] == s[common] {
		common++
	}
	shorter := min(len(t), len(s))
	return common >= 8 && common*5 >= shorter*3
}

// foldForMatch lowercases and drops everything that is not a letter or digit, so
// "Radio Nowy Świat 256k" and "RADIO NOWY ŚWIAT" compare equal up to the noise.
func foldForMatch(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// recordStationSwitch notes that playback moved to stationName, so the history
// can show where a run of tracks came from. Starting the station already at the
// top is not a switch: replaying it adds no row.
func (m *Model) recordStationSwitch(stationName string) {
	if n := len(m.recentHistory); n > 0 && m.recentHistory[0].StationName == stationName {
		return
	}
	m.recordHistory(time.Now(), stationName, "")
}
