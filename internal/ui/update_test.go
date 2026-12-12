package ui

import (
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rjbudzynski/radiogo/internal/radio"
)

func TestUpdate_PauseStateMsgSyncsPausedFlag(t *testing.T) {
	m := baseModel()

	updated, cmd := m.Update(pauseStateMsg{paused: true})
	if cmd != nil {
		t.Fatal("expected no command for pause state update")
	}

	got := updated.(Model)
	if !got.paused {
		t.Fatal("paused = false, want true")
	}

	updated, _ = got.Update(pauseStateMsg{paused: false})
	got = updated.(Model)
	if got.paused {
		t.Fatal("paused = true, want false")
	}
}

func TestHandleKey_SortsBrowseList(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseMode = browseModeTop
	m.browseSort = browseSortVotesDesc

	updated, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	if cmd == nil {
		t.Fatal("expected command when cycling sort")
	}

	got := updated.(Model)
	if got.browseSort != browseSortBitrateDesc {
		t.Fatalf("browseSort = %v, want bitrate desc", got.browseSort)
	}
}

func TestHandleKey_BackspaceRestoresCategoryMenu(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.browseMode = browseModeTags
	m.browseHistory = []BrowseMode{browseModeCategories}
	m.browseCategories = []radio.Category{{Name: "Jazz"}}

	updated, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyBackspace, Alt: false})
	if cmd != nil {
		t.Fatal("expected no command on backspace navigation")
	}

	got := updated.(Model)
	if got.browseMode != browseModeCategories {
		t.Fatalf("browseMode = %v, want categories", got.browseMode)
	}
	if len(got.browseCategories) != 4 || got.browseCategories[3].Name != "Codecs" {
		t.Fatalf("browseCategories = %#v, want restored category menu", got.browseCategories)
	}
}

func TestHandleKey_BackspaceClearsNameSearchFirst(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.searchQuery = "jazz"
	m.browseMode = browseModeResults
	m.browseFilterType = "codec"
	m.browseFilterValue = "ogg"
	m.loading = false

	updated, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyBackspace, Alt: false})
	if cmd == nil {
		t.Fatal("expected command when clearing name search")
	}

	got := updated.(Model)
	if got.searchQuery != "" {
		t.Fatalf("searchQuery = %q, want empty", got.searchQuery)
	}
	if got.browseFilterType != "codec" || got.browseFilterValue != "ogg" {
		t.Fatalf("category filter changed unexpectedly: %#v", got)
	}
}

func TestStationsLoadedMsg_ResetsSelectionForSearchResults(t *testing.T) {
	m := baseModel()
	m.searchGen = 3
	m.searchQuery = "jazz"
	m.browseIndex = 2
	m.browseStations = stationsOf("old-a", "old-b", "old-c")

	updated, cmd := m.Update(stationsLoadedMsg{
		stations: stationsOf("new-a", "new-b"),
		gen:      3,
	})
	if cmd == nil {
		t.Fatal("expected persistence command after loading stations")
	}

	got := updated.(Model)
	if got.browseIndex != 0 {
		t.Fatalf("browseIndex = %d, want 0 for search results", got.browseIndex)
	}
}

func TestStationsLoadedMsg_ResetsSelectionForCategoryResults(t *testing.T) {
	m := baseModel()
	m.searchGen = 4
	m.browseMode = browseModeResults
	m.browseFilterType = "codec"
	m.browseFilterValue = "ogg"
	m.browseIndex = 2
	m.browseStations = stationsOf("old-a", "old-b", "old-c")

	updated, _ := m.Update(stationsLoadedMsg{
		stations: stationsOf("new-a", "new-b"),
		gen:      4,
	})

	got := updated.(Model)
	if got.browseIndex != 0 {
		t.Fatalf("browseIndex = %d, want 0 for category results", got.browseIndex)
	}
}

func TestHandleKey_SearchEnterWithEmptyQueryAndNoPriorSearchIsNoOp(t *testing.T) {
	m := baseModel()
	m.loading = false
	m.activeTab = tabBrowse
	m.searching = true
	// searchInput starts empty in baseModel; searchQuery is also empty.

	updated, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("expected no command when pressing Enter with empty input and no prior search")
	}

	got := updated.(Model)
	if got.searchQuery != "" {
		t.Fatalf("searchQuery = %q, want empty", got.searchQuery)
	}
}

func TestHandleKey_SearchEnterWithEmptyQueryButPriorSearchDispatchesSearch(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.searchQuery = "jazz"
	m.searching = true
	// searchInput starts empty in baseModel, so the input field is empty
	// but searchQuery shows the prior query.

	updated, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected command when pressing Enter with prior search query even if input is empty")
	}

	got := updated.(Model)
	if !got.loading {
		t.Fatal("expected loading=true")
	}
	if got.searchQuery != "" {
		t.Fatalf("searchQuery = %q, want empty (cleared by empty Enter)", got.searchQuery)
	}
}

// isolateConfig points the config/state paths at a temp dir so quit paths that
// persist state don't touch the developer's real ~/.config.
func isolateConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
}

// Favouriting while a category list is shown must be a no-op: the cursor is on a
// category name, so there is no station to toggle. It used to reach into the
// previous station list at the same index and favourite an unrelated station.
func TestHandleKey_FavoriteInCategoryModeDoesNotTouchFavorites(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.loading = false
	m.browseMode = browseModeTags
	m.browseCategories = []radio.Category{{Name: "jazz"}, {Name: "rock"}}
	m.browseIndex = 1
	m.browseStations = stationsOf("Unrelated A", "Unrelated B")
	m.favorites = nil

	updated, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})

	if got := updated.(Model); len(got.favorites) != 0 {
		t.Fatalf("favorites = %v, want untouched in category mode", got.favorites)
	}
}

// Clicking a row in a category list must not start playback of a station from
// the previous list.
func TestUpdate_ClickInCategoryModeDoesNotPlay(t *testing.T) {
	m, spy := spyModel()
	m.activeTab = tabBrowse
	m.loading = false
	m.browseMode = browseModeCountries
	m.browseCategories = []radio.Category{{Name: "Poland"}}
	m.browseIndex = 0

	_, cmd := m.Update(tea.MouseMsg{
		X: 5, Y: 3,
		Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
	})

	if spy.playStation != nil {
		t.Fatalf("played %q from a category list", spy.playStation.Name)
	}
	if cmd != nil {
		t.Fatal("expected no command for a click that hits no station row")
	}
}

// "/" only makes sense on a station list; in a category list the fetched results
// would never be rendered.
func TestHandleKey_SearchIgnoredInCategoryMode(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.loading = false
	m.browseMode = browseModeCategories
	m.browseCategories = categoryMenuCategories()

	updated, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})

	if got := updated.(Model); got.searching {
		t.Fatal("search input opened while a category list is shown")
	}
}

// Backing out of a filtered result list to the top must refetch, otherwise the
// old filtered page stays on screen under a "top stations" breadcrumb.
func TestHandleKey_BackToTopReloadsList(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.loading = false
	m.browseMode = browseModeResults
	m.browseFilterType = "tag"
	m.browseFilterValue = "jazz"
	m.browseHistory = []BrowseMode{browseModeTop}
	m.browseStations = stationsOf("Jazz FM", "Smooth Jazz")

	updated, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyBackspace})

	got := updated.(Model)
	if got.browseMode != browseModeTop {
		t.Fatalf("browseMode = %v, want top", got.browseMode)
	}
	if got.browseFilterType != "" || got.browseFilterValue != "" {
		t.Fatalf("filter = %q/%q, want cleared", got.browseFilterType, got.browseFilterValue)
	}
	if !got.loading {
		t.Fatal("expected loading=true while the top list is refetched")
	}
	if cmd == nil {
		t.Fatal("expected a reload command when returning to top stations")
	}
}

// Ctrl+C must quit even while the search box has focus.
func TestHandleKey_CtrlCQuitsWhileSearching(t *testing.T) {
	isolateConfig(t)
	m := baseModel()
	m.activeTab = tabBrowse
	m.loading = false
	m.searching = true
	m.searchInput.Focus()

	_, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("expected a command from ctrl+c in search mode")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("ctrl+c in search mode did not quit")
	}
}

// ...but a plain "q" typed into the search box is text, not a quit.
func TestHandleKey_QInSearchModeIsTypedNotQuit(t *testing.T) {
	m := baseModel()
	m.activeTab = tabBrowse
	m.loading = false
	m.searching = true
	m.searchInput.Focus()

	updated, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})

	got := updated.(Model)
	if got.searchInput.Value() != "q" {
		t.Fatalf("searchInput = %q, want \"q\"", got.searchInput.Value())
	}
	if !got.searching {
		t.Fatal("typing in the search box must not close it")
	}
}
