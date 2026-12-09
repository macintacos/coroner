package viewer

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/macintacos/coroner/internal/timeline"
)

// listGaps are the silences of at least gapThreshold the event list shows, by the id of the event
// each ends at: none under a source, tag or text filter, where a silence between matches says
// nothing of the timeline.
func listGaps(events []timeline.Event, match Match) map[string]time.Duration {
	gaps := map[string]time.Duration{}
	if match.narrows() {
		return gaps
	}
	for _, g := range timeline.Gaps(events, gapThreshold) {
		gaps[events[g.Before].ID] = g.Duration
	}

	return gaps
}

// loudGapEndsAt reports whether a loud gap ends at row i.
func (m Model) loudGapEndsAt(i int) bool { return m.gaps[m.list.rows[i].ID] >= loudGap }

// breaks are the lines above an event: newDay's rule when the event starts a day, and the gap that
// ends at it. A loud gap is a rule of its own, or shares the day's rule when both fall there; a
// quiet gap is a line of its own, below the day's rule when both fall there, its length in the
// clock's column; a shorter gap is a mark in the row's gutter.
func (m Model) breaks(gap time.Duration, newDay string) []string {
	if gap >= loudGap {
		where := "recorded"
		if i, ok := m.aloneIndex(); ok {
			where = "in " + m.shortNames[i]
		}
		label := m.styles.gap.UnsetForeground().Render(formatGap(gap) + " · nothing " + where)
		if newDay != "" {
			label = newDay + " · " + label
		}
		return []string{m.rule(label, m.styles.gap)}
	}

	var lines []string
	if newDay != "" {
		lines = append(lines, m.rule(newDay, lipgloss.NewStyle()))
	}
	if gap >= quietGap {
		lines = append(lines, m.fitList(m.gapMark()+"  "+strings.Repeat(" ", m.columns.timelineCells())+formatGap(gap)))
	}

	return lines
}

// gapMark is the ┆ a quiet gap's line and a short gap's row start with, in the gap's colour
// without its bold.
func (m Model) gapMark() string {
	return m.styles.gap.UnsetBold().Render("┆")
}

// rule is a full-width line carrying label, such as a date or a loud gap: line draws the line, and
// label shows as its caller styled it.
func (m Model) rule(label string, line lipgloss.Style) string {
	head := indent + line.Render("──") + " " + label + " "
	return m.fitList(head + line.Render(strings.Repeat("─", max(m.split.listWidth-lipgloss.Width(head), 2))))
}

// formatGap renders d to the minute, as in 47m, 1h05m or 2d03h.
func formatGap(d time.Duration) string {
	const day = 24 * time.Hour
	switch {
	case d >= day:
		return fmt.Sprintf("%dd%02dh", d/day, d%day/time.Hour)
	case d >= time.Hour:
		return fmt.Sprintf("%dh%02dm", d/time.Hour, d%time.Hour/time.Minute)
	}

	return fmt.Sprintf("%dm", d/time.Minute)
}
