package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rjbudzynski/radiogo/internal/radio"
)

func TestTruncate(t *testing.T) {
	tests := []struct {
		name string
		s    string
		max  int
		want string
	}{
		{"no truncation needed", "hello", 10, "hello"},
		{"exact length", "hello", 5, "hello"},
		{"truncate with ellipsis", "hello world", 8, "hello w…"},
		{"max=1", "hello", 1, "…"},
		{"max=0", "hello", 0, "…"},
		{"empty string", "", 5, ""},
		{"unicode runes", "héllo", 4, "hél…"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := truncate(tc.s, tc.max)
			if got != tc.want {
				t.Errorf("truncate(%q, %d) = %q, want %q", tc.s, tc.max, got, tc.want)
			}
		})
	}
}

func TestTabAtX(t *testing.T) {
	tests := []struct {
		x    int
		want int
	}{
		{0, 0},   // start of Browse
		{6, 0},   // middle of Browse
		{11, 0},  // end of Browse
		{12, -1}, // separator
		{13, 1},  // start of Favorites
		{20, 1},  // middle of Favorites
		{27, 1},  // end of Favorites
		{28, -1}, // separator
		{29, 2},  // start of Help
		{34, 2},  // middle of Help
		{38, 2},  // end of Help
		{39, -1}, // past all tabs
	}
	for _, tc := range tests {
		got := tabAtX(tc.x)
		if got != tc.want {
			t.Errorf("tabAtX(%d) = %d, want %d", tc.x, got, tc.want)
		}
	}
}

func TestTruncate_NoEllipsisWhenFits(t *testing.T) {
	got := truncate("abc", 3)
	if strings.Contains(got, "…") {
		t.Errorf("expected no ellipsis for exact-fit, got %q", got)
	}
}

func TestWrapText(t *testing.T) {
	got := wrapText("alpha beta gamma", 10)
	want := []string{"alpha beta", "gamma"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestRenderHelpParagraph_IndentsWrappedLines(t *testing.T) {
	got := renderHelpParagraph("alpha beta gamma delta", 12, 2)
	if !strings.Contains(got, "\n  gamma") {
		t.Fatalf("wrapped paragraph missing indented continuation line: %q", got)
	}
}

func TestClipLines(t *testing.T) {
	if got := clipLines("a\nb", 5); got != "a\nb" {
		t.Fatalf("clipLines within budget = %q, want unchanged", got)
	}

	got := clipLines("a\nb\nc\nd", 3)
	if n := strings.Count(got, "\n") + 1; n != 3 {
		t.Fatalf("clipLines kept %d lines, want 3 (%q)", n, got)
	}
	if !strings.Contains(got, "more") {
		t.Fatalf("clipped content should be marked: %q", got)
	}

	if got := clipLines("a\nb", 0); got != "" {
		t.Fatalf("clipLines(max=0) = %q, want empty", got)
	}
}

// fullModel fills the model with everything the panes can show at once: a
// station with every metadata field, active playback and a full history.
func fullModel(t *testing.T, width, height, tab int) Model {
	t.Helper()
	m := New(nil, nil, nil)
	m.width, m.height = width, height
	m.activeTab = tab
	m.loading = false
	m.browseStations = []radio.Station{{
		UUID: "s", Name: "Some Long Radio Station Name", URL: "http://example.com/stream.mp3",
		Country: "Poland", Language: "polish", Tags: "jazz,smooth", Codec: "MP3", Bitrate: 128,
		Votes: 1234, Homepage: "http://example.com",
	}}
	m.browseIndex = 0
	m.nowPlaying = &m.browseStations[0]
	m.trackTitle = "Artist - A Fairly Long Track Title That Keeps Going On"
	now := time.Now()
	for i := range 10 {
		m.recordHistory(now.Add(-time.Duration(i)*time.Minute), "Some Station",
			fmt.Sprintf("Track number %d", i))
	}
	return m
}

// lastLine returns the final line of a rendered frame.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	return lines[len(lines)-1]
}

// The rendered frame must never be taller than the terminal: lipgloss treats
// Height() as a minimum, so overflowing content used to push the status and
// help bars off screen on anything smaller than ~33 rows.
func TestView_NeverExceedsTerminalHeight(t *testing.T) {
	for _, h := range []int{16, 20, 24, 30, 40} {
		for _, w := range []int{60, 80, 100, 160} {
			for _, tab := range []int{tabBrowse, tabFavorites, tabHelp} {
				m := fullModel(t, w, h, tab)
				v := m.View()
				if lines := strings.Count(v, "\n") + 1; lines > h {
					t.Errorf("width=%d height=%d tab=%d: rendered %d lines", w, h, tab, lines)
				}
				// The footer must survive: proof the bars were not pushed off.
				wantFooter := "navigate"
				if tab == tabHelp {
					wantFooter = "switch tab"
				}
				if last := lastLine(v); !strings.Contains(last, wantFooter) {
					t.Errorf("width=%d height=%d tab=%d: footer missing, last line %q", w, h, tab, last)
				}
			}
		}
	}
}

// Same for width: a long station name or track title must not make a line wider
// than the terminal, which would wrap and add rows.
func TestView_NeverExceedsTerminalWidth(t *testing.T) {
	for _, w := range []int{60, 80, 100, 160} {
		for _, tab := range []int{tabBrowse, tabFavorites, tabHelp} {
			m := fullModel(t, w, 40, tab)
			for i, line := range strings.Split(m.View(), "\n") {
				if got := lipgloss.Width(line); got > w {
					t.Errorf("width=%d tab=%d: line %d is %d columns", w, tab, i, got)
				}
			}
		}
	}
}

// The help page renders as one full-width pane: squeezed into the 40% list
// pane it wraps so heavily that most of it would be clipped away.
func TestView_HelpTabUsesFullWidth(t *testing.T) {
	helpLines := strings.Split(fullModel(t, 100, 30, tabHelp).View(), "\n")
	browseLines := strings.Split(fullModel(t, 100, 30, tabBrowse).View(), "\n")

	if got := strings.Count(helpLines[1], "╭"); got != 1 {
		t.Errorf("help tab top border has %d boxes, want 1 (full width)", got)
	}
	if got := strings.Count(browseLines[1], "╭"); got != 2 {
		t.Errorf("browse tab top border has %d boxes, want 2", got)
	}
}

// The shortcut table must be reachable on a standard 24-row terminal, and the
// pane must say that more is below.
func TestView_HelpTabShowsShortcutTableAt24Rows(t *testing.T) {
	m := fullModel(t, 80, 24, tabHelp)
	v := m.View()
	for _, want := range []string{"Navigation", "Playback", "↓ more"} {
		if !strings.Contains(v, want) {
			t.Errorf("help at 80x24 is missing %q", want)
		}
	}
}

// Scrolling reaches the rest of the help page instead of clipping it away.
func TestView_HelpTabScrollsToTheEnd(t *testing.T) {
	m := fullModel(t, 80, 24, tabHelp)
	for range 10 {
		m = updatedModel(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("]")})
	}
	v := m.View()
	for _, want := range []string{"Stations", "toggle favorite", "quit"} {
		if !strings.Contains(v, want) {
			t.Errorf("after scrolling, help is missing %q:\n%s", want, v)
		}
	}
	if !strings.Contains(v, "↑ more") {
		t.Errorf("scrolled help should mark the content above:\n%s", v)
	}
}

// A tall terminal shows the help page in full, with no truncation marker.
func TestView_HelpTabCompleteOnTallTerminal(t *testing.T) {
	m := fullModel(t, 100, 40, tabHelp)
	v := m.View()
	if strings.Contains(v, "… more") {
		t.Errorf("help should not be clipped at 40 rows:\n%s", v)
	}
	for _, want := range []string{"Navigation", "Playback", "Stations", "General", "quit"} {
		if !strings.Contains(v, want) {
			t.Errorf("help at 100x40 is missing %q", want)
		}
	}
}

// A clipped history must say so rather than silently dropping entries.
func TestView_FullHistoryIsMarkedWhenClipped(t *testing.T) {
	m := fullModel(t, 100, 24, tabBrowse)
	if v := m.View(); !strings.Contains(v, "↓ more") {
		t.Fatalf("expected a scroll marker for the clipped history:\n%s", v)
	}
}

// Scrolling the info pane reaches the oldest entry, which used to be dropped.
func TestView_InfoPaneScrollsToOldestHistoryEntry(t *testing.T) {
	m := fullModel(t, 80, 24, tabBrowse)
	if v := m.View(); !strings.Contains(v, "↓ more") {
		t.Fatalf("expected a scroll marker at 80x24:\n%s", v)
	}

	for range 30 {
		m = updatedModel(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("]")})
	}

	v := m.View()
	if !strings.Contains(v, "Track number 0") {
		t.Fatalf("scrolling did not reach the oldest entry:\n%s", v)
	}
	if strings.Contains(v, "↓ more") {
		t.Errorf("no content should remain below at the end of the list:\n%s", v)
	}
	if !strings.Contains(v, "↑ more") {
		t.Errorf("expected a marker for content above:\n%s", v)
	}
}

// The scroll offset is clamped, so extra presses cannot scroll into blankness.
func TestView_InfoScrollIsClamped(t *testing.T) {
	m := fullModel(t, 80, 24, tabBrowse)
	for range 50 {
		m = updatedModel(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("]")})
	}
	if m.infoScroll != m.infoScrollLimit() {
		t.Fatalf("infoScroll = %d, want the limit %d", m.infoScroll, m.infoScrollLimit())
	}
	for range 50 {
		m = updatedModel(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("[")})
	}
	if m.infoScroll != 0 {
		t.Fatalf("infoScroll = %d, want 0 after scrolling back", m.infoScroll)
	}
}

// Moving to another station starts its info pane at the top again.
func TestInfoScroll_ResetsWhenSelectionChanges(t *testing.T) {
	m := fullModel(t, 80, 24, tabBrowse)
	m.browseStations = append(m.browseStations, m.browseStations[0])
	m.browseIndex = 0

	m = updatedModel(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("]")})
	if m.infoScroll == 0 {
		t.Fatal("expected the info pane to scroll")
	}

	m = updatedModel(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	if m.infoScroll != 0 {
		t.Fatalf("infoScroll = %d, want 0 after moving the selection", m.infoScroll)
	}
}

// A tall terminal still shows every history entry.
func TestView_TallTerminalShowsAllHistory(t *testing.T) {
	m := fullModel(t, 120, 45, tabBrowse)
	if v := m.View(); strings.Contains(v, "earlier") || strings.Contains(v, "… more") {
		t.Fatalf("nothing should be clipped at 45 rows:\n%s", v)
	}
}
