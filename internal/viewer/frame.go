package viewer

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// header names the timeline, by its name and title, or an overlay, by its timelines' names, and
// the zone times show in, then counts the events the filter keeps.
func (m Model) header() string {
	timelines := m.snapshot.Timelines
	names := make([]string, 0, len(timelines))
	for _, t := range timelines {
		names = append(names, t.Name)
	}
	left := strings.Join(names, " + ")
	if len(timelines) == 1 && timelines[0].Title != "" {
		left += "  " + oneLine(timelines[0].Title)
	}
	right := "times in " + m.opts.ZoneLabel
	space := max(m.width-lipgloss.Width(left)-lipgloss.Width(right), 1)

	return m.fit(left+strings.Repeat(" ", space)+right) + "\n" + m.fit(m.summary())
}

// summary counts the events and says what the filter keeps.
func (m Model) summary() string {
	count := strconv.Itoa(len(m.snapshot.Events)) + " events"
	if len(m.snapshot.Events) == 1 {
		count = "1 event"
	}

	var kept []string
	if len(m.match.Sources) > 0 {
		kept = append(kept, "from "+strings.Join(m.match.Sources, " or "))
	}
	if len(m.match.Tags) > 0 {
		kept = append(kept, "tagged "+strings.Join(m.match.Tags, " and "))
	}
	if m.match.Contains != "" {
		kept = append(kept, fmt.Sprintf("containing %q", m.match.Contains))
	}

	return strings.TrimSpace(count + " " + strings.Join(kept, ", "))
}

// footer is the open prompt or the newest message, wrapped so a hint is never cut, then the short
// help.
func (m Model) footer() string {
	line := ""
	switch {
	case m.prompt != noPrompt:
		line = m.fit(m.input.View())
	case m.status.text != "":
		line = lipgloss.NewStyle().Width(m.width).Render(m.status.text)
	}

	// The bar has room at 80 columns for only one of l and backspace.
	keys := m.keys
	keys.link.SetEnabled(len(m.back) == 0)
	keys.back.SetEnabled(len(m.back) > 0)

	// i shows only where it pushes no other key off the bar.
	bar := keyMap.ShortHelp
	if m.search.query != "" {
		bar = keyMap.SearchHelp
	}
	h := m.help
	keys.overview.SetEnabled(lipgloss.Width(h.ShortHelpView(bar(keys))) <= m.width)
	h.SetWidth(m.width)

	return line + "\n" + h.ShortHelpView(bar(keys))
}

// keyHelp lists every key, filling the space the event list takes.
func (m Model) keyHelp() string {
	h := m.help
	h.SetWidth(m.width)
	lines := strings.Split("Keys\n\n"+h.FullHelpView(m.keys.FullHelp()), "\n")
	height := m.body.Height()
	for len(lines) < height {
		lines = append(lines, "")
	}

	return strings.Join(lines[:height], "\n")
}
