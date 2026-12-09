package viewer

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// rule is a full-width line carrying label, such as a gap or a date: style draws the line, and the
// label takes style without its foreground.
func (m Model) rule(label string, style lipgloss.Style) string {
	head := indent + style.Render("──") + " " + style.UnsetForeground().Render(label) + " "
	return m.fit(head + style.Render(strings.Repeat("─", max(m.width-lipgloss.Width(head), 2))))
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
