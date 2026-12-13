package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rjbudzynski/radiogo/internal/appstate"
	"github.com/rjbudzynski/radiogo/internal/radio"
)

func baseModel() Model {
	m := New(nil, nil, nil)
	m.width = 120
	m.height = 40
	return m
}

func stationsOf(names ...string) []radio.Station {
	out := make([]radio.Station, len(names))
	for i, n := range names {
		out[i] = radio.Station{UUID: n, Name: n, URL: "http://" + n + "/stream"}
	}
	return out
}

// --- activeList ---

func TestActiveList_Browse(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseStations = stationsOf("a", "b")
	list := m.activeList()
	if len(list) != 2 {
		t.Fatalf("want 2 browse stations, got %d", len(list))
	}
}

func TestActiveList_BrowseFallback(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseStations = nil
	m.browseErr = fmt.Errorf("api unreachable")
	m.favorites = stationsOf("fav1")
	list := m.activeList()
	if len(list) != 1 || list[0].UUID != "fav1" {
		t.Fatalf("expected favorites fallback, got %v", list)
	}
}

func TestActiveList_Favorites(t *testing.T) {
	m := baseModel()
	m.activeTab = tabFavorites
	m.favorites = stationsOf("fav1", "fav2")
	list := m.activeList()
	if len(list) != 2 {
		t.Fatalf("want 2 favorites, got %d", len(list))
	}
}

func TestActiveList_Help(t *testing.T) {
	m := baseModel()
	m.activeTab = tabHelp
	list := m.activeList()
	if list != nil {
		t.Fatalf("want nil for help tab, got %v", list)
	}
}

// --- browseIsFallback ---

func TestBrowseIsFallback_True(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseStations = nil
	m.browseErr = fmt.Errorf("api unreachable")
	m.favorites = stationsOf("x")
	if !m.browseIsFallback() {
		t.Error("expected browseIsFallback() = true")
	}
}

func TestBrowseIsFallback_FalseWhenStationsExist(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseStations = stationsOf("a")
	if m.browseIsFallback() {
		t.Error("expected browseIsFallback() = false when browse stations exist")
	}
}

func TestBrowseIsFallback_FalseWhenNoError(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseStations = nil
	m.browseErr = nil // API succeeded but returned zero results
	m.favorites = stationsOf("x")
	if m.browseIsFallback() {
		t.Error("expected browseIsFallback() = false when browseErr is nil (zero results, not fallback)")
	}
}

func TestActiveList_EmptyOnZeroResults(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseStations = nil
	m.browseErr = nil // API succeeded, zero results
	m.favorites = stationsOf("fav1")
	list := m.activeList()
	if len(list) != 0 {
		t.Fatalf("expected empty list for zero results, got %d items", len(list))
	}
}

func TestBrowseIsFallback_FalseOnFavTab(t *testing.T) {
	m := baseModel()
	m.activeTab = tabFavorites
	m.favorites = stationsOf("f")
	if m.browseIsFallback() {
		t.Error("expected browseIsFallback() = false on favorites tab")
	}
}

// --- selectedStation ---

func TestSelectedStation(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseStations = stationsOf("a", "b", "c")
	m.browseIndex = 1
	s := m.selectedStation()
	if s == nil || s.UUID != "b" {
		t.Fatalf("want station 'b', got %v", s)
	}
}

func TestSelectedStation_OutOfBounds(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseStations = stationsOf("a")
	m.browseIndex = 5
	if s := m.selectedStation(); s != nil {
		t.Fatalf("want nil for out-of-bounds index, got %v", s)
	}
}

func TestSelectedStation_EmptyList(t *testing.T) {
	m := baseModel()
	m.activeTab = tabFavorites
	m.favorites = nil
	if s := m.selectedStation(); s != nil {
		t.Fatalf("want nil for empty list, got %v", s)
	}
}

// --- listHeaderLines ---

func TestListHeaderLines_Browse(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseErr = nil
	if got := m.listHeaderLines(); got != 1 {
		t.Errorf("want 1 (search line only), got %d", got)
	}
}

func TestListHeaderLines_BrowseWithError(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseErr = fmt.Errorf("oops")
	m.browseStations = stationsOf("a") // stations present → not a fallback
	if got := m.listHeaderLines(); got != 2 {
		t.Errorf("want 2 (error + search line), got %d", got)
	}
}

func TestListHeaderLines_Favorites(t *testing.T) {
	m := baseModel()
	m.activeTab = tabFavorites
	if got := m.listHeaderLines(); got != 0 {
		t.Errorf("want 0 for favorites tab, got %d", got)
	}
}

// --- listHitTest ---

func TestListHitTest_BasicClick(t *testing.T) {
	m := baseModel()
	m.height = 40
	m.loading = false
	m.activeTab = tabBrowse
	m.browseStations = stationsOf("a", "b", "c", "d", "e")
	m.browseIndex = 0

	// listStartY = tabBar(1) + top border(1) + headerLines(1) = 3
	if got := m.listHitTest(3); got != 0 {
		t.Errorf("Y=3 should hit station 0, got %d", got)
	}
	if got := m.listHitTest(4); got != 1 {
		t.Errorf("Y=4 should hit station 1, got %d", got)
	}
}

func TestListHitTest_OutOfBounds(t *testing.T) {
	m := baseModel()
	m.height = 40
	m.loading = false
	m.activeTab = tabBrowse
	m.browseStations = stationsOf("a")
	m.browseIndex = 0

	if got := m.listHitTest(0); got != -1 {
		t.Errorf("Y=0 (tab bar) should miss, got %d", got)
	}
	if got := m.listHitTest(1); got != -1 {
		t.Errorf("Y=1 (pane border) should miss, got %d", got)
	}
}

func TestListHitTest_HelpTab(t *testing.T) {
	m := baseModel()
	m.loading = false
	m.activeTab = tabHelp
	if got := m.listHitTest(3); got != -1 {
		t.Errorf("help tab should always return -1, got %d", got)
	}
}

func TestListHitTest_FavoritesTab(t *testing.T) {
	m := baseModel()
	m.height = 40
	m.loading = false
	m.activeTab = tabFavorites
	m.favorites = stationsOf("fav0", "fav1")
	m.favIndex = 0

	// No header lines for favorites: listStartY = 2
	if got := m.listHitTest(2); got != 0 {
		t.Errorf("Y=2 on favorites should hit fav0, got %d", got)
	}
	if got := m.listHitTest(3); got != 1 {
		t.Errorf("Y=3 on favorites should hit fav1, got %d", got)
	}
}

func TestNew_AppliesRestoredState(t *testing.T) {
	restored := &appstate.State{
		Volume:      35,
		ActiveTab:   tabFavorites,
		SearchQuery: "jazz",
		BrowseSort:  "bitrate_desc",
		SelectedStation: appstate.StationRef{
			UUID: "fav2",
			URL:  "http://fav2/stream",
		},
	}

	m := New(stationsOf("fav1", "fav2"), restored, nil)

	if m.volume != 35 {
		t.Fatalf("volume = %d, want 35", m.volume)
	}
	if m.activeTab != tabFavorites {
		t.Fatalf("activeTab = %d, want favorites", m.activeTab)
	}
	if m.searchQuery != "jazz" {
		t.Fatalf("searchQuery = %q, want jazz", m.searchQuery)
	}
	if m.browseSort != browseSortBitrateDesc {
		t.Fatalf("browseSort = %v, want bitrate desc", m.browseSort)
	}
	if m.favIndex != 1 {
		t.Fatalf("favIndex = %d, want 1", m.favIndex)
	}
}

func TestBrowseSortCycle(t *testing.T) {
	if got := cycleBrowseSort(browseSortVotesDesc); got != browseSortBitrateDesc {
		t.Fatalf("cycle from votes = %v, want bitrate", got)
	}
	if got := cycleBrowseSort(browseSortBitrateDesc); got != browseSortNameAsc {
		t.Fatalf("cycle from bitrate = %v, want name", got)
	}
	if got := cycleBrowseSort(browseSortNameAsc); got != browseSortVotesDesc {
		t.Fatalf("cycle from name = %v, want votes", got)
	}
}

func TestCurrentFilterType_Codecs(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseMode = browseModeCodecs
	if got := m.currentFilterType(); got != "codec" {
		t.Fatalf("currentFilterType() = %q, want codec", got)
	}
}

func TestCategoryMenuIncludesCodecs(t *testing.T) {
	menu := categoryMenuCategories()
	if len(menu) != 4 {
		t.Fatalf("menu length = %d, want 4", len(menu))
	}
	if menu[3].Name != "Codecs" {
		t.Fatalf("menu[3] = %q, want Codecs", menu[3].Name)
	}
}

func TestBrowseSearchOptions_CombinesNameAndCategory(t *testing.T) {
	m := baseModel()
	m.browseSort = browseSortBitrateDesc
	m.browseFilterType = "codec"
	m.browseFilterValue = "ogg"

	opts := m.browseSearchOptions("jazz")
	if opts.Name != "jazz" {
		t.Fatalf("Name = %q, want jazz", opts.Name)
	}
	if opts.Codec != "ogg" {
		t.Fatalf("Codec = %q, want ogg", opts.Codec)
	}
	if opts.Order != "bitrate" || !opts.Reverse {
		t.Fatalf("Order/Reverse = %q/%v, want bitrate/true", opts.Order, opts.Reverse)
	}
}

// The selection saved in state.json must be picked up when the first browse
// list arrives — this goes through Update, not the helper in isolation.
func TestStationsLoadedMsg_RestoresPersistedSelection(t *testing.T) {
	m := baseModel()
	m.loading = true
	m.restoredSelection = appstate.StationRef{
		UUID: "c",
		URL:  "http://c/stream",
	}

	updated, cmd := m.Update(stationsLoadedMsg{stations: stationsOf("a", "b", "c"), gen: m.searchGen})
	if cmd == nil {
		t.Fatal("expected persistence command after loading stations")
	}

	got := updated.(Model)
	if got.browseIndex != 2 {
		t.Fatalf("browseIndex = %d, want 2 (the station saved in state)", got.browseIndex)
	}
	if !got.restoredSelection.IsZero() {
		t.Fatalf("restoredSelection = %#v, want cleared once used", got.restoredSelection)
	}
}

// A reload that reorders the list must keep the same station selected, not the
// same row index. The old code read the "previous" selection out of the list it
// had just replaced, which made this a no-op.
func TestStationsLoadedMsg_FollowsStationAcrossReorder(t *testing.T) {
	m := baseModel()
	m.loading = false
	m.browseStations = stationsOf("a", "b", "c")
	m.browseIndex = 2 // "c" selected

	updated, _ := m.Update(stationsLoadedMsg{stations: stationsOf("c", "a", "b"), gen: m.searchGen})

	got := updated.(Model)
	if name := got.browseStations[got.browseIndex].Name; name != "c" {
		t.Fatalf("cursor landed on %q, want c (the previously selected station)", name)
	}
}

// A failure from a request that has since been superseded must not overwrite
// the results of the newer one.
func TestStationsErrMsg_IgnoresSupersededRequest(t *testing.T) {
	m := baseModel()
	m.loading = false
	m.searchGen = 5
	m.browseStations = stationsOf("fresh-a", "fresh-b")

	updated, cmd := m.Update(stationsErrMsg{err: errors.New("old request timed out"), gen: 4})
	if cmd != nil {
		t.Fatal("expected no command for a superseded failure")
	}
	got := updated.(Model)
	if got.browseErr != nil {
		t.Fatalf("browseErr = %v, want nil (stale failure discarded)", got.browseErr)
	}
	if got.loading {
		t.Fatal("stale failure must not clear the loading flag of the live request")
	}

	// The current generation still surfaces its own error.
	updated2, _ := got.Update(stationsErrMsg{err: errors.New("boom"), gen: 5})
	if updated2.(Model).browseErr == nil {
		t.Fatal("expected the current generation's error to be shown")
	}
}

func TestRecordHistory_AddsEntry(t *testing.T) {
	m := baseModel()
	now := time.Now()
	m.recordHistory(now, "Jazz FM", "Take Five")
	if len(m.recentHistory) != 1 {
		t.Fatalf("len = %d, want 1", len(m.recentHistory))
	}
	e := m.recentHistory[0]
	if !e.Time.Equal(now) {
		t.Fatalf("time = %v, want %v", e.Time, now)
	}
	if e.StationName != "Jazz FM" {
		t.Fatalf("station = %q, want Jazz FM", e.StationName)
	}
	if e.TrackTitle != "Take Five" {
		t.Fatalf("track = %q, want Take Five", e.TrackTitle)
	}
}

func TestRecordHistory_CapsAtLimit(t *testing.T) {
	m := baseModel()
	now := time.Now()
	for i := range recentHistoryLimit + 5 {
		m.recordHistory(now, fmt.Sprintf("S%d", i), fmt.Sprintf("T%d", i))
	}
	if len(m.recentHistory) != recentHistoryLimit {
		t.Fatalf("len = %d, want %d", len(m.recentHistory), recentHistoryLimit)
	}
	newest := fmt.Sprintf("S%d", recentHistoryLimit+4)
	if m.recentHistory[0].StationName != newest {
		t.Fatalf("newest = %q, want %q", m.recentHistory[0].StationName, newest)
	}
	oldest := fmt.Sprintf("S%d", 5)
	if m.recentHistory[recentHistoryLimit-1].StationName != oldest {
		t.Fatalf("oldest = %q, want %q", m.recentHistory[recentHistoryLimit-1].StationName, oldest)
	}
}

// A station announcing itself between songs is not a track.
func TestStationBanner(t *testing.T) {
	cases := []struct {
		title, station string
		want           bool
	}{
		// The real case: the banner drops the quality suffix.
		{"Radio Nowy Świat - Pion i poziom!", "Radio Nowy Świat 256k", true},
		{"RADIO NOWY ŚWIAT", "Radio Nowy Świat 256k", true},
		{"Jazz24 - Late Night Jazz", "Jazz24", true},
		// Real tracks that must survive.
		{"Satya - KRAJOBRAZ WOJNY", "Radio Nowy Świat 256k", false},
		{"Sweet Relief & Lady Blackbird - Use Me", "Radio Nowy Świat 256k", false},
		{"Chet Baker - Almost Blue", "Jazz24", false},
		// A short station name must not swallow tracks by a similar artist.
		{"Radiohead - Creep", "Radio", false},
		{"", "Radio Nowy Świat 256k", false},
		{"Some Track", "", false},
	}
	for _, c := range cases {
		if got := stationBanner(c.title, c.station); got != c.want {
			t.Errorf("stationBanner(%q, %q) = %v, want %v", c.title, c.station, got, c.want)
		}
	}
}

func TestRecordTrack_SkipsStationBanner(t *testing.T) {
	m := baseModel()
	m.recordTrack("Radio Nowy Świat 256k", "Radio Nowy Świat - Pion i poziom!")
	if n := len(m.recentHistory); n != 0 {
		t.Fatalf("history = %d entries, want 0 for a station banner", n)
	}
	m.recordTrack("Radio Nowy Świat 256k", "Satya - KRAJOBRAZ WOJNY")
	if n := len(m.recentHistory); n != 1 {
		t.Fatalf("history = %d entries, want 1 for a real track", n)
	}
}

// Banners already stored by an older build must not reappear either.
func TestRecentHistoryLines_HidesStoredBanner(t *testing.T) {
	m := baseModel()
	now := time.Now()
	m.recordHistory(now, "Radio Nowy Świat 256k", "Sweet Relief & Lady Blackbird - Use Me")
	m.recordHistory(now, "Radio Nowy Świat 256k", "Radio Nowy Świat - Pion i poziom!")

	lines := m.recentHistoryLines(80)
	if len(lines) != 1 {
		t.Fatalf("lines = %d, want only the real track: %v", len(lines), lines)
	}
	if !strings.Contains(lines[0], "Use Me") {
		t.Fatalf("kept the wrong row: %q", lines[0])
	}
}

// One switch row per change of station; replaying the station already at the top
// is not a switch.
func TestRecordStationSwitch(t *testing.T) {
	m := baseModel()

	m.recordStationSwitch("Jazz FM")
	if n := len(m.recentHistory); n != 1 {
		t.Fatalf("history = %d entries, want 1", n)
	}
	if e := m.recentHistory[0]; e.StationName != "Jazz FM" || e.TrackTitle != "" {
		t.Fatalf("entry = %+v, want a Jazz FM switch", e)
	}

	m.recordStationSwitch("Jazz FM")
	if n := len(m.recentHistory); n != 1 {
		t.Errorf("replaying the same station added a row: %d entries", n)
	}

	m.recordStationSwitch("Rock FM")
	if n := len(m.recentHistory); n != 2 {
		t.Fatalf("history = %d entries, want 2 after a real switch", n)
	}
	if e := m.recentHistory[0]; e.StationName != "Rock FM" {
		t.Errorf("newest = %+v, want the Rock FM switch", e)
	}
}

// Each new track gets its own row; mpv repeating the same title does not.
func TestRecordTrack(t *testing.T) {
	m := baseModel()

	m.recordTrack("Jazz FM", "Take Five")
	m.recordTrack("Jazz FM", "Take Five") // same title still playing
	if n := len(m.recentHistory); n != 1 {
		t.Fatalf("history = %d entries, want 1 (repeat ignored)", n)
	}

	m.recordTrack("Jazz FM", "So What")
	if n := len(m.recentHistory); n != 2 {
		t.Fatalf("history = %d entries, want 2", n)
	}
	if e := m.recentHistory[0]; e.TrackTitle != "So What" || e.StationName != "Jazz FM" {
		t.Fatalf("newest = %+v, want So What on Jazz FM", e)
	}
}

func TestRecordHistory_MarksStateDirty(t *testing.T) {
	m := baseModel()
	m.stateDirty = false
	m.recordHistory(time.Now(), "X", "")
	if !m.stateDirty {
		t.Fatal("expected stateDirty = true after recordHistory")
	}
}

func TestStateSnapshot_IncludesRecentHistory(t *testing.T) {
	m := baseModel()
	now := time.Now()
	m.recordHistory(now, "Jazz FM", "Take Five")
	m.recordHistory(now.Add(time.Minute), "Rock FM", "")

	state := m.stateSnapshot()
	if len(state.RecentHistory) != 2 {
		t.Fatalf("state history len = %d, want 2", len(state.RecentHistory))
	}
	// Newest first.
	if state.RecentHistory[0].StationName != "Rock FM" {
		t.Fatalf("newest = %q, want Rock FM", state.RecentHistory[0].StationName)
	}
	if state.RecentHistory[0].TrackTitle != "" {
		t.Fatalf("track = %q, want empty", state.RecentHistory[0].TrackTitle)
	}
	if state.RecentHistory[1].StationName != "Jazz FM" {
		t.Fatalf("oldest = %q, want Jazz FM", state.RecentHistory[1].StationName)
	}
	if state.RecentHistory[1].TrackTitle != "Take Five" {
		t.Fatalf("track = %q, want Take Five", state.RecentHistory[1].TrackTitle)
	}
}

func TestNew_RestoresRecentHistory(t *testing.T) {
	now := time.Now()
	restored := &appstate.State{
		RecentHistory: []appstate.RecentEntry{
			{Time: now, StationName: "Jazz FM", TrackTitle: "So What"},
			{Time: now.Add(-time.Minute), StationName: "Rock FM", TrackTitle: ""},
		},
	}

	m := New(nil, restored, nil)
	if len(m.recentHistory) != 2 {
		t.Fatalf("len = %d, want 2", len(m.recentHistory))
	}
	if m.recentHistory[0].StationName != "Jazz FM" {
		t.Fatalf("name = %q, want Jazz FM", m.recentHistory[0].StationName)
	}
	if m.recentHistory[0].TrackTitle != "So What" {
		t.Fatalf("track = %q, want So What", m.recentHistory[0].TrackTitle)
	}
}

// --- category mode has no station cursor ---

func TestSelectedStation_NilInCategoryMode(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseMode = browseModeTags
	m.browseCategories = []radio.Category{{Name: "jazz"}, {Name: "rock"}}
	m.browseStations = stationsOf("Unrelated A", "Unrelated B")
	m.browseIndex = 1

	if s := m.selectedStation(); s != nil {
		t.Fatalf("selectedStation() = %q, want nil while a category list is shown", s.Name)
	}
	if ref := m.selectedStationRef(); !ref.IsZero() {
		t.Fatalf("selectedStationRef() = %#v, want zero while a category list is shown", ref)
	}
}

func TestListHitTest_CategoryMode(t *testing.T) {
	m := baseModel()
	m.loading = false
	m.activeTab = tabBrowse
	m.browseMode = browseModeCategories
	m.browseCategories = categoryMenuCategories()
	m.browseStations = stationsOf("Unrelated A", "Unrelated B", "Unrelated C")

	if got := m.listHitTest(3); got != -1 {
		t.Fatalf("listHitTest(3) = %d, want -1 (no station rows are rendered)", got)
	}
}
