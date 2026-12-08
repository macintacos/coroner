package viewer

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

// header names the timeline, by its name and title cut to keep the zone, or an overlay, by its name
// or its timelines' count, and the zone times show in; then counts the events the filter keeps,
// and gives the span, the refs and the timeline-wide annotations.
func (m Model) header() string {
	timelines := m.snapshot.Timelines
	right := "times in " + m.opts.ZoneLabel
	left := cmp.Or(m.opts.Overlay, count(len(timelines), "timeline"))
	if len(timelines) == 1 {
		left = timelines[0].Name
		if room := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 4; timelines[0].Title != "" && room > 0 {
			left += "  " + ansi.Truncate(oneLine(timelines[0].Title), room, "…")
		}
	}
	space := max(m.width-lipgloss.Width(left)-lipgloss.Width(right), 1)

	segments := []string{m.summary()}
	if span := m.span(); span != "" {
		segments = append(segments, span)
	}
	segments = append(segments, m.refs()...)
	n := 0
	for _, as := range m.timelineAnnotations {
		n += len(as)
	}
	if n > 0 {
		segments = append(segments, count(n, "timeline annotation")+" (i)")
	}

	return m.fit(left+strings.Repeat(" ", space)+right) + "\n" + m.fit(strings.Join(segments, " · "))
}

// span is the first and last day the event list files events under, whatever the filter keeps.
func (m Model) span() string {
	events := m.snapshot.measured()
	if len(events) == 0 {
		return ""
	}
	day := func(e timeline.Event) string {
		return date(timetext.Read(e, m.opts.Location).Day).Format("Mon Jan 2")
	}
	first, last := day(events[0]), day(events[len(events)-1])
	if first == last {
		return first
	}

	return first + " → " + last
}

// refs are the timelines' first two distinct refs, then how many more there are.
func (m Model) refs() []string {
	var refs []string
	for _, t := range m.snapshot.Timelines {
		for _, r := range t.Refs {
			if !slices.Contains(refs, r) {
				refs = append(refs, r)
			}
		}
	}
	shown := make([]string, 0, 3)
	for _, r := range refs[:min(2, len(refs))] {
		shown = append(shown, oneLine(r))
	}
	if len(refs) > 2 {
		shown = append(shown, "+"+count(len(refs)-2, "ref"))
	}

	return shown
}

func count(n int, noun string) string {
	return strconv.Itoa(n) + " " + plural(n, noun)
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
