package ui

import (
	"strings"
	"testing"
	"time"
)

// The pane shows the current track, then a history of tracks interleaved with
// the station switches, newest first, without repeating the current track.
func TestView_HistoryInterleavesTracksAndSwitches(t *testing.T) {
	m := fullModel(t, 120, 43, tabBrowse)
	base := time.Date(2026, 12, 13, 9, 20, 0, 0, time.Local)

	m.recentHistory = nil
	m.recordHistory(base.Add(-20*time.Minute), "Jazz24", "")
	m.recordHistory(base.Add(-15*time.Minute), "Jazz24", "Bill Evans - Waltz for Debby")
	m.recordHistory(base.Add(-11*time.Minute), "Jazz24", "Chet Baker - Almost Blue")
	m.recordHistory(base.Add(-6*time.Minute), "Radio Nowy Świat 256k", "")
	m.recordHistory(base, "Radio Nowy Świat 256k", "Pion i poziom!")

	m.browseStations[0].Name = "Radio Nowy Świat 256k"
	m.nowPlaying = &m.browseStations[0]
	m.trackTitle = "Pion i poziom!"

	v := m.View()
	for _, want := range []string{
		"▶ Playing",
		"♪ Pion i poziom!",        // current track, above the list
		"→ Radio Nowy Świat 256k", // switch row
		"♪ Chet Baker - Almost Blue",
		"♪ Bill Evans - Waltz for Debby",
		"→ Jazz24", // switch row for the older station
	} {
		if !strings.Contains(v, want) {
			t.Errorf("view is missing %q", want)
		}
	}

	// Newest first.
	order := []string{
		"→ Radio Nowy Świat 256k",
		"♪ Chet Baker - Almost Blue",
		"♪ Bill Evans - Waltz for Debby",
		"→ Jazz24",
	}
	last := -1
	for _, s := range order {
		i := strings.Index(v, s)
		if i < last {
			t.Errorf("%q is out of order in the history", s)
		}
		last = i
	}

	// The list must not repeat the track that is already shown above it.
	for _, line := range m.recentHistoryLines(80) {
		if strings.Contains(line, "♪ Pion i poziom!") {
			t.Errorf("history repeats the now-playing track: %q", line)
		}
	}
}
