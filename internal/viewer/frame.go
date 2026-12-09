package viewer

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

// header is the name line over the facts line, then, with several timelines open, the legend.
func (m Model) header() string {
	header := m.fit(m.nameLine()) + "\n" + m.factsLine()
	if len(m.snapshot.Timelines) > 1 {
		header += "\n" + m.fit(m.legendText)
	}

	return header
}

const (
	// legendSep is three spaces, so items read apart from the one space inside each.
	legendSep = "   "
	// minLegendName is the narrowest a legend name is cut to: a letter and the "…".
	minLegendName = 2
	// numberedTimelines is how many timelines the legend numbers: one digit each.
	numberedTimelines = 9
)

// shown reports whether timeline i of the snapshot's Timelines is shown.
func (m Model) shown(i int) bool {
	return len(m.match.Timelines) == 0 || slices.Contains(m.match.Timelines, m.snapshot.Timelines[i].ID)
}

// aloneIndex is where the one timeline shown of several is in the snapshot's Timelines, and
// false unless exactly one of several is shown.
func (m Model) aloneIndex() (int, bool) {
	if len(m.match.Timelines) != 1 || len(m.snapshot.Timelines) < 2 {
		return 0, false
	}
	return m.timelineIndex[m.match.Timelines[0]], true
}

// eventCount is how many events timeline i has under the filter's sources, tags and text, shown
// or not.
func (m Model) eventCount(i int) int { return m.snapshot.EventCounts[m.snapshot.Timelines[i].ID] }

// timelineMark is timeline i's number, for the first numberedTimelines, then in its colour its ▍,
// or ▯ while it is hidden.
func (m Model) timelineMark(i int) string {
	number := ""
	if i < numberedTimelines {
		number = strconv.Itoa(i + 1)
	}
	if !m.shown(i) {
		return number + m.timelineGlyph(i, hiddenBar)
	}

	return number + m.bar(i)
}

// legendItem is timeline i's mark, then name and count a space apart, either left out when "".
func (m Model) legendItem(i int, name, count string) string {
	return m.timelineMark(i) + strings.TrimSpace(name+" "+count)
}

// legendLine joins each timeline's legend item.
func (m Model) legendLine(names, counts []string) string {
	items := make([]string, len(names))
	for i := range names {
		items[i] = m.legendItem(i, names[i], counts[i])
	}

	return strings.Join(items, legendSep)
}

// legend is header line 3 with several timelines open: each timeline's legend item, names cut to
// one shared width until the line fits, then dropped, then the counts dropped; numbers and bars
// show while the bare marks fit.
func (m Model) legend() string {
	n := len(m.snapshot.Timelines)
	counts := make([]string, n)
	widest := 0
	for i := range n {
		counts[i] = strconv.Itoa(m.eventCount(i))
		widest = max(widest, lipgloss.Width(m.shortNames[i]))
	}

	for nameWidth := widest; nameWidth >= min(widest, minLegendName); nameWidth-- {
		names := make([]string, n)
		for i, name := range m.shortNames {
			names[i] = ansi.Truncate(name, nameWidth, "…")
		}
		if line := m.legendLine(names, counts); lipgloss.Width(line) <= m.width {
			return line
		}
	}

	blank := make([]string, n)
	if line := m.legendLine(blank, counts); lipgloss.Width(line) <= m.width {
		return line
	}

	// ponytail: past about 13 timelines at 60 columns even the bare marks overflow and header()'s
	// fit cuts them from the right; a second legend line is the upgrade.
	return m.legendLine(blank, blank)
}

// nameLine is the timeline's name and title, cut to keep the zone, or the overlay's name or
// timeline count, then the zone.
func (m Model) nameLine() string {
	const gap = "  "
	timelines := m.snapshot.Timelines
	right := "times in " + m.opts.ZoneLabel
	left := cmp.Or(m.opts.Overlay, count(len(timelines), "timeline"))
	if len(timelines) == 1 {
		left = timelines[0].Name
		room := m.width - lipgloss.Width(left+gap+gap+right)
		if timelines[0].Title != "" && room > 0 {
			left += gap + ansi.Truncate(oneLine(timelines[0].Title), room, "…")
		}
	}

	return left + strings.Repeat(" ", max(m.width-lipgloss.Width(left)-lipgloss.Width(right), 1)) + right
}

// factsLine is header line 2: the row count, the copies folded and the filter, the span, the refs
// and the annotations hint. It drops the refs as one, so a lone first ref never reads as the only
// one, then the span, until the line fits; a line still too wide is cut from the right, the hint
// first.
func (m Model) factsLine() string {
	head, span, refs, hint := []string{m.summary()}, m.span(), m.refItems(), m.annotationHint()
	for _, facts := range [][]string{slices.Concat(head, span, refs, hint), slices.Concat(head, span, hint)} {
		if line := strings.Join(facts, " · "); lipgloss.Width(line) <= m.width {
			return line
		}
	}

	return m.fit(strings.Join(slices.Concat(head, hint), " · "))
}

// annotationHint is how many annotations the whole timelines carry, with the (i) that shows them;
// empty with none.
func (m Model) annotationHint() []string {
	n := 0
	for _, as := range m.timelineAnnotations {
		n += len(as)
	}
	if n == 0 {
		return nil
	}

	return []string{count(n, "timeline annotation") + " (i)"}
}

// span is the first and last day the event list files events under, whatever the filter keeps;
// empty with no events.
func (m Model) span() []string {
	events := m.snapshot.allEvents()
	if len(events) == 0 {
		return nil
	}
	day := func(e timeline.Event) string {
		return date(timetext.Read(e, m.opts.Location).Day).Format("Mon Jan 2")
	}
	first, last := day(events[0]), day(events[len(events)-1])
	if first == last {
		return []string{first}
	}

	return []string{first + " → " + last}
}

// refItems are the timelines' first two distinct refs, then how many more there are.
func (m Model) refItems() []string {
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

// summary counts the rows and the copies folded into them, then names each filter applied, as in
// 3 events · 1 copy folded · timeline: checkout · source: mongod or slack · tag: election · text: "primary".
func (m Model) summary() string {
	parts := []string{count(len(m.list.rows), "event")}
	if folded := len(m.snapshot.Events) - len(m.list.rows); folded > 0 {
		noun := "copies"
		if folded == 1 {
			noun = "copy"
		}
		parts = append(parts, strconv.Itoa(folded)+" "+noun+" folded")
	}
	if len(m.match.Timelines) > 0 {
		var shownNames []string
		for i, name := range m.shortNames {
			if m.shown(i) {
				shownNames = append(shownNames, name)
			}
		}
		parts = append(parts, "timeline: "+strings.Join(shownNames, " or "))
	}
	if len(m.match.Sources) > 0 {
		parts = append(parts, "source: "+strings.Join(m.match.Sources, " or "))
	}
	if len(m.match.Tags) > 0 {
		parts = append(parts, "tag: "+strings.Join(m.match.Tags, " and "))
	}
	if m.match.Contains != "" {
		parts = append(parts, fmt.Sprintf("text: %q", m.match.Contains))
	}

	return strings.Join(parts, " · ")
}

// footer is the open prompt or the newest message, wrapped so a hint is never cut, then the
// matches row under a filter prompt, else the current mode's key bar.
func (m Model) footer() string {
	line := ""
	switch {
	case m.prompt != noPrompt:
		// textinput (bubbles v2.2.1) pads past its width by the completion's cells; only
		// padding lies past the window, so it is cut without a mark.
		line = ansi.Truncate(m.input.View(), m.width, "")
	case m.status.text != "":
		line = lipgloss.NewStyle().Width(m.width).Render(m.status.text)
	}
	if m.prompt.filters() {
		return line + "\n" + m.matchesRow()
	}

	return line + "\n" + m.keyBar(m.modeKeys())
}

// modeKeys are the keys of what has the keyboard: an open jump, link, attachment or search
// prompt (footer draws a filter prompt's matches row instead), the key list, the overview or
// the event list.
func (m Model) modeKeys() []key.Binding {
	switch {
	case m.prompt != noPrompt:
		return m.keys.PromptHelp(m.prompt)
	case m.screen == keysScreen:
		return m.keys.KeysHelp()
	case m.screen == overviewScreen:
		return m.keys.OverviewHelp()
	}

	// The bar has room at 80 columns for at most one of l and backspace, and with several
	// timelines open, for neither.
	keys := m.keys
	keys.link.SetEnabled(len(m.back) == 0)
	keys.back.SetEnabled(len(m.back) > 0)
	keys.all.SetEnabled(keys.all.Enabled() && len(m.pending.Timelines) > 0)
	keys.detailDown.SetEnabled(!m.paneFits())

	// = shows only when it changes the list, named for what it will do.
	keys.fold.SetEnabled(m.foldable)
	if m.unfolded {
		keys.fold.SetHelp("=", "fold")
	}
	if m.search.open() {
		return keys.SearchHelp()
	}

	return keys.ShortHelp()
}

// keyBar draws bar, dropping hints until it fits the window: the one before the last two first,
// which on the list are ? keys and q quit, then those two from the left.
func (m Model) keyBar(bar []key.Binding) string {
	h := m.help
	h.SetWidth(0)
	bar = slices.DeleteFunc(bar, func(b key.Binding) bool { return !b.Enabled() })
	for len(bar) > 0 && lipgloss.Width(h.ShortHelpView(bar)) > m.width {
		at := max(len(bar)-3, 0)
		bar = slices.Delete(bar, at, at+1)
	}

	return h.ShortHelpView(bar)
}

// keyHelp lists every key, filling the space the event list and the pane take.
func (m Model) keyHelp() string {
	h := m.help
	h.SetWidth(m.width)
	lines := strings.Split("Keys\n\n"+h.FullHelpView(m.keys.FullHelp()), "\n")
	height := m.bodyHeight()
	for len(lines) < height {
		lines = append(lines, "")
	}

	return strings.Join(lines[:height], "\n")
}
