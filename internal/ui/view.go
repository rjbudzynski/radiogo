package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/rjbudzynski/radiogo/internal/favorites"
)

func (m Model) View() string {
	if m.width == 0 {
		return ""
	}

	// Pane widths (left ~40%, right ~60%). lipgloss applies Width() to the
	// content box and adds the border outside it, so knock the borders off
	// here — otherwise the frame is three columns wider than the terminal and
	// every pane line wraps.
	leftWidth, rightWidth, innerHeight := m.paneSizes()

	tabBar := m.renderTabBar(m.width)
	statusBar := m.renderStatusBar(m.width)
	helpBar := m.renderHelpBar(m.width)

	var mainRow string
	if m.activeTab == tabHelp {
		// The help page gets the full width: in the narrow list pane it wraps
		// so heavily that most of it would be clipped away.
		helpWidth, helpContent := m.scrollContent()
		mainRow = renderScrolledPane(stylePane, helpWidth, innerHeight, helpContent, m.infoScroll)
	} else {
		mainRow = lipgloss.JoinHorizontal(lipgloss.Top,
			m.renderListPane(leftWidth, innerHeight),
			m.renderInfoPane(rightWidth, innerHeight),
		)
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		tabBar,
		mainRow,
		statusBar,
		helpBar,
	)
}

// renderPane renders content inside a bordered pane whose content box is
// width x height, clipped so the pane can never grow taller than its box.
// lipgloss's Height() is only a minimum, so without the clip any pane taller
// than the terminal pushes the status and help bars off the screen. Content is
// wrapped to the box width first, because a wrapped line adds a row that the
// clip — which counts newlines — would otherwise not see.
func renderPane(style lipgloss.Style, width, height int, content string) string {
	// A trailing newline would be rendered as an extra (blank) row, which the
	// height budget does not count; drop it — Height() pads the box anyway.
	trimmed := strings.TrimSuffix(content, "\n")
	wrapped := lipgloss.NewStyle().Width(width).Render(trimmed)
	return style.Width(width).Height(height).Render(clipLines(wrapped, height))
}

// blockRows reports how many rows content occupies once word-wrapped to width.
func blockRows(content string, width int) int {
	trimmed := strings.TrimSuffix(content, "\n")
	return strings.Count(lipgloss.NewStyle().Width(width).Render(trimmed), "\n") + 1
}

// paneSizes returns the panes' content boxes for the current terminal size.
// View and the info-pane scroll limit both derive from here, so the layout maths
// lives in one place.
func (m Model) paneSizes() (leftW, rightW, innerH int) {
	leftW = max(m.width*40/100-2, 1)
	rightW = max(m.width-m.width*40/100-3, 1)
	innerH = max(m.height-5, 1)
	return leftW, rightW, innerH
}

// infoScrollLimit returns the largest useful scroll offset for the scrollable
// pane in the current tab.
func (m Model) infoScrollLimit() int {
	width, content := m.scrollContent()
	_, _, innerH := m.paneSizes()
	return max(blockRows(content, width)-innerH, 0)
}

// scrollContent returns the width and content of the scrollable pane for the
// current tab: the help page spans the frame, otherwise it is the info pane.
func (m Model) scrollContent() (width int, content string) {
	if m.activeTab == tabHelp {
		width = max(m.width-3, 1)
		return width, renderHelpContent(width)
	}
	_, rightW, _ := m.paneSizes()
	return rightW, m.infoContent(rightW)
}

// clipLines keeps at most max lines, replacing the last visible line with a
// marker when content is dropped. It splits on newlines only, so ANSI escape
// sequences inside a line are never cut.
func clipLines(s string, max int) string {
	if max <= 0 {
		return ""
	}
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	if len(lines) <= max {
		return s
	}
	out := append([]string{}, lines[:max]...)
	out[max-1] = styleHelp.Render("  … more")
	return strings.Join(out, "\n")
}

// tabAtX returns the tab index (0=Browse, 1=Favorites, 2=Help) for a given
// X coordinate in the tab bar row, or -1 if x doesn't hit any tab.
func tabAtX(x int) int {
	labels := []string{"Browse", "Favorites", "Help"}
	cursor := 0
	for i, l := range labels {
		w := lipgloss.Width(styleTabInactive.Render("[ " + l + " ]"))
		if x >= cursor && x < cursor+w {
			return i
		}
		cursor += w + 1 // +1 for the " " separator between tabs
	}
	return -1
}

func (m Model) renderTabBar(width int) string {
	tabs := []string{"Browse", "Favorites", "Help"}
	var parts []string
	for i, t := range tabs {
		if i == m.activeTab {
			parts = append(parts, styleTabActive.Render("[ "+t+" ]"))
		} else {
			parts = append(parts, styleTabInactive.Render("[ "+t+" ]"))
		}
	}
	bar := strings.Join(parts, " ")
	appName := styleTabInactive.Render("radiogo")
	gap := width - lipgloss.Width(bar) - lipgloss.Width(appName)
	if gap > 0 {
		bar += strings.Repeat(" ", gap) + appName
	}
	return bar
}

// renderListPane renders the station list on the left.
func (m Model) renderListPane(width, height int) string {
	innerW := width // width is already the pane's content box

	var sb strings.Builder

	// Loading spinner.
	if m.loading {
		sb.WriteString("\n  " + m.spinner.View() + " Loading stations…")
		return renderPane(stylePane, width, height, sb.String())
	}

	// Inline error banner — shown at top but does not hide the list.
	if m.browseErr != nil && m.activeTab == tabBrowse {
		errText := truncate("⚠  "+m.browseErr.Error(), innerW-2)
		sb.WriteString(styleErr.Render(errText) + "\n")
		if m.browseIsFallback() {
			sb.WriteString(styleHelp.Render("  directory unavailable — showing favorites") + "\n")
		}
	}

	// Search prompt (browse tab only).
	searchLine := ""
	if m.activeTab == tabBrowse {
		if m.searching {
			searchLine = styleSearchPrompt.Render("/") + " " + m.searchInput.View()
		} else {
			// Breadcrumbs / Mode context
			switch m.browseMode {
			case browseModeTop:
				if m.searchQuery != "" {
					searchLine = styleHelp.Render("search: " + m.searchQuery + "  (/ to edit, Backspace to clear)")
				} else {
					searchLine = styleHelp.Render("top stations  (/ search, c categories)")
				}
			case browseModeCategories:
				searchLine = styleHelp.Render("Browse > Categories")
			case browseModeTags:
				searchLine = styleHelp.Render("Browse > Tags")
			case browseModeCountries:
				searchLine = styleHelp.Render("Browse > Countries")
			case browseModeLanguages:
				searchLine = styleHelp.Render("Browse > Languages")
			case browseModeCodecs:
				searchLine = styleHelp.Render("Browse > Codecs")
			case browseModeResults:
				base := fmt.Sprintf("Browse > %s > %s", prettyFilterType(m.browseFilterType), m.browseFilterValue)
				if m.searchQuery != "" {
					searchLine = styleHelp.Render(base + "  · search: " + m.searchQuery)
				} else {
					searchLine = styleHelp.Render(base)
				}
			}
		}
	}

	if m.activeTab == tabBrowse && !m.isCategoryMode() {
		sortLine := styleHelp.Render("sort: " + m.browseSort.String())
		if searchLine != "" {
			searchLine += "  " + sortLine
		} else {
			searchLine = sortLine
		}
	}

	if m.isCategoryMode() {
		return m.renderCategoryList(width, height, innerW, searchLine)
	}

	list := m.activeList()
	if len(list) == 0 {
		msg := "No stations."
		switch {
		case m.activeTab == tabFavorites:
			if m.favLoadErr != nil {
				msg = "⚠  could not load favorites: " + m.favLoadErr.Error()
			} else {
				msg = "No favorites yet.  Press f on any station to add one."
			}
		case m.activeTab == tabBrowse && m.searchQuery != "":
			msg = "No stations matching \"" + m.searchQuery + "\"."
		case m.activeTab == tabBrowse && m.browseFilterType != "":
			msg = "No stations found."
		case m.activeTab == tabBrowse:
			msg = "No stations available."
		}
		if searchLine != "" {
			sb.WriteString(searchLine + "\n")
		}
		content := sb.String() + "\n  " + styleHelp.Render(msg)
		return renderPane(stylePaneFocused, width, height, content)
	}

	// Write the search/context line before the station list.
	if searchLine != "" {
		sb.WriteString(searchLine + "\n")
	}

	idx := m.activeIndex()
	// Count already-written header lines to size the scroll window.
	headerLines := strings.Count(sb.String(), "\n")
	innerH := height - headerLines - 2 // borders
	if innerH < 1 {
		innerH = 1
	}

	// Simple scrolling window centred on cursor.
	start := 0
	if idx > innerH-1 {
		start = idx - innerH + 1
	}
	end := start + innerH
	if end > len(list) {
		end = len(list)
	}

	for i := start; i < end; i++ {
		s := list[i]
		label := truncate(s.Name, innerW-5) // "  " prefix + optional " ★" marker
		isFav := favorites.Contains(m.favorites, s)
		isPlaying := m.nowPlaying != nil && (m.nowPlaying.UUID == s.UUID || m.nowPlaying.URL == s.URL)

		var line string
		switch {
		case i == idx && isPlaying:
			line = styleItemSelected.Render(styleItemPlaying.Render("▶ ")+label) + favMarker(isFav)
		case i == idx:
			line = styleItemSelected.Render("  "+label) + favMarker(isFav)
		case isPlaying:
			line = styleItemPlaying.Render("▶ " + label)
		default:
			line = styleItemNormal.Render("  " + label)
			if isFav {
				line += styleItemFav.Render(" ★")
			}
		}
		sb.WriteString(line + "\n")
	}

	paneStyle := stylePane
	if !m.searching {
		paneStyle = stylePaneFocused
	}
	return renderPane(paneStyle, width, height, sb.String())
}

func (m Model) renderCategoryList(width, height, innerW int, searchLine string) string {
	var sb strings.Builder
	if searchLine != "" {
		sb.WriteString(searchLine + "\n")
	}

	idx := m.browseIndex
	headerLines := strings.Count(sb.String(), "\n")
	innerH := height - headerLines - 2
	if innerH < 1 {
		innerH = 1
	}

	start := 0
	if idx > innerH-1 {
		start = idx - innerH + 1
	}
	end := start + innerH
	if end > len(m.browseCategories) {
		end = len(m.browseCategories)
	}

	for i := start; i < end; i++ {
		c := m.browseCategories[i]
		label := truncate(c.Name, innerW-10)
		if c.Count > 0 {
			label = fmt.Sprintf("%- *s %d", innerW-10, label, c.Count)
		}

		line := styleItemNormal.Render("  " + label)
		if i == idx {
			line = styleItemSelected.Render("  " + label)
		}
		sb.WriteString(line + "\n")
	}

	return renderPane(stylePaneFocused, width, height, sb.String())
}

func favMarker(isFav bool) string {
	if isFav {
		return styleItemFav.Render(" ★")
	}
	return ""
}

// renderHelpContent returns the text shown in the list pane on the Help tab.
func renderHelpContent(width int) string {
	// Clamp to a sensible minimum so sub-expressions don't go negative.
	if width < 20 {
		width = 20
	}
	var sb strings.Builder

	// Help titles render without the section style's bottom margin: on a 24-row
	// terminal those four blank rows are the difference between showing the
	// shortcut table and truncating it.
	helpTitle := styleSectionTitle.MarginBottom(0)
	section := func(title string) {
		sb.WriteString(helpTitle.Render(title) + "\n")
	}
	keyW := 12
	row := func(key, desc string) {
		sb.WriteString(renderHelpRow(key, desc, keyW, width))
	}

	// Terminate the title's margin so it doesn't indent the first section.
	sb.WriteString(styleSectionTitle.Render("radiogo — keyboard shortcuts") + "\n")

	section("Navigation")
	row("↑ / k", "move up")
	row("↓ / j", "move down")
	row("Tab", "cycle tabs: Browse → Favorites → Help")
	row("Backspace", "back (browse categories)")
	row("Esc", "cancel search edit")
	row("[ / ]", "scroll the info pane")
	row("PgUp / PgDn", "scroll a page at a time")

	section("Playback")
	row("Enter", "play selected station")
	row("p", "pause / resume")
	row("+ / =", "volume up  (+5%)")
	row("-", "volume down  (−5%)")

	section("Stations")
	row("/", "search by name in the current browse context")
	row("c", "browse categories: tags, countries, languages, codecs")
	row("s", "cycle sort: votes, bitrate, name")
	row("f", "toggle favorite on selected")

	section("General")
	row("q / Ctrl+C", "quit")

	divider := strings.Repeat("─", width)
	sb.WriteString("\n" + styleDivider.Render(divider) + "\n")

	notes := "Stations sourced from radio-browser.info\n" +
		"Favorites: ~/.config/radiogo/favorites.json\n" +
		"If the directory is unreachable, favorites are shown in Browse as a fallback.\n" +
		"Backspace clears the name search first, then backs out of categories.\n" +
		"Browse sort preference is saved automatically."
	sb.WriteString(styleHelp.Render(renderHelpParagraph(notes, width, 2)) + "\n")

	return sb.String()
}

// renderInfoPane renders the right-hand station detail + now playing panel.
func (m Model) renderInfoPane(width, height int) string {
	return renderScrolledPane(stylePane, width, height, m.infoContent(width), m.infoScroll)
}

// renderScrolledPane renders content inside a bordered pane whose content box is
// width x height, scrolled down by scroll rows. Content above and below the
// viewport is marked, so the pane never hides anything silently.
func renderScrolledPane(style lipgloss.Style, width, height int, content string, scroll int) string {
	wrapped := lipgloss.NewStyle().Width(width).Render(strings.TrimSuffix(content, "\n"))
	lines := strings.Split(wrapped, "\n")
	rows := len(lines)

	if height < 1 {
		height = 1
	}
	scroll = clamp(scroll, 0, max(rows-height, 0))

	end := min(scroll+height, rows)
	visible := append([]string{}, lines[scroll:end]...)
	for len(visible) < height {
		visible = append(visible, "")
	}

	// Repurpose the edge rows for the scroll markers; a 1-row box has none.
	if height >= 2 {
		if scroll > 0 {
			visible[0] = styleHelp.Render("  ↑ more (press [)")
		}
		if end < rows {
			visible[height-1] = styleHelp.Render("  ↓ more (press ])")
		}
	}

	return style.Width(width).Height(height).Render(strings.Join(visible, "\n"))
}

// infoContent builds the whole right-hand pane: station details, now playing and
// the complete recently-played list. The pane scrolls, so nothing is dropped
// here.
func (m Model) infoContent(width int) string {
	if m.isCategoryMode() {
		return m.categoryInfoContent(width)
	}

	sel := m.selectedStation()
	if sel == nil {
		return "\n  No station selected."
	}

	var sb strings.Builder

	sb.WriteString(styleSectionTitle.Render(sel.Name) + "\n")
	sb.WriteString(infoRow("Country", sel.Country))
	sb.WriteString(infoRow("Language", sel.Language))
	if sel.Tags != "" {
		tags := truncate(sel.Tags, width-14)
		sb.WriteString(infoRow("Tags", tags))
	}
	if sel.Codec != "" {
		codec := sel.Codec
		if sel.Bitrate > 0 {
			codec += fmt.Sprintf("  %d kbps", sel.Bitrate)
		}
		sb.WriteString(infoRow("Codec", codec))
	}
	if sel.Votes > 0 {
		sb.WriteString(infoRow("Votes", fmt.Sprintf("%d", sel.Votes)))
	}
	if sel.Homepage != "" {
		sb.WriteString(infoRow("Home", truncate(sel.Homepage, width-14)))
	}
	if sel.URL != "" {
		sb.WriteString(infoRow("Stream", truncate(sel.URL, width-14)))
	}

	isFav := favorites.Contains(m.favorites, *sel)
	favStr := "no  (press f to add)"
	if isFav {
		favStr = styleItemFav.Render("★ yes  (press f to remove)")
	}
	sb.WriteString(infoRow("Favorite", favStr))

	// Now playing section.
	sb.WriteString("\n" + styleDivider.Render(strings.Repeat("─", width-4)) + "\n")

	if m.nowPlaying != nil {
		isThisStation := m.nowPlaying.UUID == sel.UUID || m.nowPlaying.URL == sel.URL
		if isThisStation {
			status := "▶ Playing"
			if m.paused {
				status = "⏸ Paused"
			}
			sb.WriteString(styleNowPlaying.Render(status) + "\n")
			if m.trackTitle != "" {
				sb.WriteString(styleNowPlaying.Render("♪ "+m.trackTitle) + "\n")
			} else {
				sb.WriteString(styleHelp.Render("  (no track metadata)") + "\n")
			}
		} else {
			sb.WriteString(styleHelp.Render("Now playing: "+truncate(m.nowPlaying.Name, width-16)) + "\n")
			if m.trackTitle != "" {
				sb.WriteString(styleHelp.Render("♪ "+m.trackTitle) + "\n")
			}
		}
	} else {
		sb.WriteString(styleHelp.Render("Not playing") + "\n")
	}

	// Recently played section. The full list is emitted: the pane scrolls, so
	// older entries stay reachable instead of being silently dropped.
	if lines := m.recentHistoryLines(width); len(lines) > 0 {
		sb.WriteString("\n" + styleDivider.Render(strings.Repeat("─", width-4)) + "\n")
		sb.WriteString(styleHelp.Render("Recently played") + "\n")
		sb.WriteString(strings.Join(lines, "\n") + "\n")
	}

	return sb.String()
}

// recentHistoryLines renders the history newest first: tracks as "♪ title" and
// station changes as "→ station", filling as many rows as the pane can show.
// The track playing right now is omitted because the now-playing block above
// already shows it.
func (m Model) recentHistoryLines(width int) []string {
	var lines []string
	shownCurrent := false
	for _, entry := range m.recentHistory {
		ts := entry.Time.Format("15:04")
		if entry.TrackTitle == "" {
			if entry.StationName == "" {
				continue
			}
			lines = append(lines, styleHelp.Render("  "+ts+"  → "+truncate(entry.StationName, width-14)))
			continue
		}
		// Entries stored before banners were filtered out still name the station
		// here; they are not tracks and must not reappear in the list.
		if stationBanner(entry.TrackTitle, entry.StationName) {
			continue
		}
		if !shownCurrent && m.isNowPlayingEntry(entry) {
			shownCurrent = true
			continue
		}
		lines = append(lines, styleInfoValue.Render("  "+ts+"  ♪ "+truncate(entry.TrackTitle, width-16)))
	}
	return lines
}

// isNowPlayingEntry reports whether entry describes the track playing right now.
func (m Model) isNowPlayingEntry(entry recentEntry) bool {
	return m.nowPlaying != nil && m.trackTitle != "" &&
		entry.StationName == m.nowPlaying.Name && entry.TrackTitle == m.trackTitle
}

func (m Model) categoryInfoContent(width int) string {
	idx := m.browseIndex
	if idx < 0 || idx >= len(m.browseCategories) {
		return "\n  Select a category."
	}
	cat := m.browseCategories[idx]

	var sb strings.Builder
	sb.WriteString(styleSectionTitle.Render(cat.Name) + "\n\n")
	if cat.Count > 0 {
		sb.WriteString(infoRow("Stations", fmt.Sprintf("%d", cat.Count)))
	}

	switch m.browseMode {
	case browseModeCategories:
		sb.WriteString("\n  Press Enter to browse by " + cat.Name + ".")
	default:
		sb.WriteString("\n  Press Enter to see stations for this " + m.currentFilterType() + ".")
	}

	sb.WriteString("\n\n  Press Backspace to go back.")

	return sb.String()
}

func infoRow(label, value string) string {
	if value == "" {
		return ""
	}
	return styleInfoLabel.Render(label+":") + " " + styleInfoValue.Render(value) + "\n"
}

// renderStatusBar renders the bottom now-playing status line.
func (m Model) renderStatusBar(width int) string {
	// Prioritise error messages over playback status.
	if m.stateErr != nil {
		return errorBar(width, "could not save state: ", m.stateErr)
	}
	if m.saveErr != nil {
		return errorBar(width, "could not save favorites: ", m.saveErr)
	}
	if m.playErr != nil {
		return errorBar(width, "", m.playErr)
	}

	var parts []string

	if m.nowPlaying != nil {
		icon := "▶"
		if m.paused {
			icon = "⏸"
		}
		parts = append(parts, styleStatusPlaying.Render(icon+" "+truncate(m.nowPlaying.Name, width-14)))
		if m.trackTitle != "" {
			parts = append(parts, styleStatusTrack.Render("  ♪ "+truncate(m.trackTitle, width/2)))
		}
		parts = append(parts, styleHelp.Render(fmt.Sprintf("  vol:%d%%", m.volume)))
	} else {
		parts = append(parts, styleHelp.Render("No station playing"))
	}

	content := strings.Join(parts, "")
	// Drop trailing segments (volume, then track title) rather than let a long
	// name push the bar past the terminal width and wrap onto an extra line.
	for lipgloss.Width(content) > width-1 && len(parts) > 1 {
		parts = parts[:len(parts)-1]
		content = strings.Join(parts, "")
	}

	pad := width - lipgloss.Width(content)
	if pad > 0 {
		content += strings.Repeat(" ", pad)
	}
	return styleStatusBar.Width(width).Render(content)
}

// errorBar renders a full-width status line carrying an error message.
func errorBar(width int, prefix string, err error) string {
	content := styleErr.Render(truncate("⚠  "+prefix+err.Error(), width-2))
	if pad := width - lipgloss.Width(content); pad > 0 {
		content += strings.Repeat(" ", pad)
	}
	return styleStatusBar.Width(width).Render(content)
}

// renderHelpBar renders the one-line key-hint footer.
func (m Model) renderHelpBar(width int) string {
	if m.activeTab == tabHelp {
		return styleHelp.Render(truncate("  Tab  switch tab    q  quit", width))
	}
	hints := []string{
		keys.Up.Help().Key + " " + keys.Down.Help().Key + " navigate",
		keys.Enter.Help().Key + " play",
		keys.Fav.Help().Key + " fav",
	}
	if m.activeTab == tabBrowse {
		hints = append(hints, keys.Search.Help().Key+" search")
		hints = append(hints, keys.Category.Help().Key+" cat")
		if !m.isCategoryMode() {
			hints = append(hints, keys.Sort.Help().Key+" sort")
		}
		if len(m.browseHistory) > 0 {
			hints = append(hints, keys.Back.Help().Key+" back")
		}
	}
	if m.infoScrollLimit() > 0 {
		hints = append(hints, keys.PaneUp.Help().Key+keys.PaneDown.Help().Key+" scroll")
	}
	hints = append(hints,
		keys.Tab.Help().Key+" tab",
		keys.Pause.Help().Key+" pause",
		keys.VolUp.Help().Key+keys.VolDown.Help().Key+" vol",
		keys.Quit.Help().Key+" quit",
	)
	return styleHelp.Render(truncate("  "+strings.Join(hints, "  "), width))
}

// truncate shortens s to max runes, appending "…" if cut.
func truncate(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return string(runes[:max-1]) + "…"
}

func prettyFilterType(s string) string {
	switch s {
	case "tag":
		return "Tags"
	case "country":
		return "Countries"
	case "language":
		return "Languages"
	case "codec":
		return "Codecs"
	default:
		return s
	}
}

func renderHelpRow(key, desc string, keyW, width int) string {
	descW := width - keyW
	if descW < 1 {
		descW = 1
	}

	lines := wrapText(desc, descW)
	if len(lines) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString(styleInfoLabel.Width(keyW).Render(key))
	sb.WriteString(styleInfoValue.Width(descW).Render(lines[0]))
	sb.WriteString("\n")

	pad := strings.Repeat(" ", keyW)
	for _, line := range lines[1:] {
		sb.WriteString(pad)
		sb.WriteString(styleInfoValue.Width(descW).Render(line))
		sb.WriteString("\n")
	}

	return sb.String()
}

func renderHelpParagraph(text string, width, indent int) string {
	if width < 1 {
		width = 1
	}
	if indent < 0 {
		indent = 0
	}

	var sb strings.Builder
	paragraphs := strings.Split(text, "\n")
	for i, para := range paragraphs {
		if i > 0 {
			sb.WriteString("\n")
		}
		lines := wrapText(para, width-indent)
		if len(lines) == 0 {
			sb.WriteString(strings.Repeat(" ", indent))
			continue
		}
		for j, line := range lines {
			if j > 0 {
				sb.WriteString("\n")
			}
			sb.WriteString(strings.Repeat(" ", indent))
			sb.WriteString(line)
		}
	}
	return sb.String()
}

func wrapText(text string, width int) []string {
	if width < 1 {
		width = 1
	}

	var lines []string
	for _, para := range strings.Split(text, "\n") {
		if para == "" {
			lines = append(lines, "")
			continue
		}

		words := strings.Fields(para)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}

		current := words[0]
		currentLen := len([]rune(current))
		for currentLen > width {
			runes := []rune(current)
			lines = append(lines, string(runes[:width]))
			current = string(runes[width:])
			currentLen = len([]rune(current))
		}
		for _, word := range words[1:] {
			wordLen := len([]rune(word))
			if current == "" {
				current = word
				currentLen = wordLen
				for currentLen > width {
					runes := []rune(current)
					lines = append(lines, string(runes[:width]))
					current = string(runes[width:])
					currentLen = len([]rune(current))
				}
				continue
			}
			if currentLen+1+wordLen <= width {
				current += " " + word
				currentLen += 1 + wordLen
				continue
			}
			lines = append(lines, current)
			current = word
			currentLen = wordLen
			for currentLen > width {
				runes := []rune(current)
				lines = append(lines, string(runes[:width]))
				current = string(runes[width:])
				currentLen = len([]rune(current))
			}
		}
		if current != "" {
			lines = append(lines, current)
		}
	}

	return lines
}
