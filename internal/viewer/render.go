package viewer

import (
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/graphics"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

const (
	// gapThreshold is the shortest silence between events that gets its own row.
	gapThreshold = 5 * time.Minute
	// loudGap is the shortest silence the viewer calls loud, which the strip labels with its length.
	loudGap       = 20 * time.Minute
	maxTitleWidth = 32
	indent        = "  "
)

type styles struct {
	gap, evidence, comment, selected lipgloss.Style
	// timelineStyles are an overlay's timeline colors, taken in the order the timelines were selected
	// and wrapping after the last.
	timelineStyles []lipgloss.Style
}

// newStyles colors only glyphs, rules and an overlay's timeline names, in the 16 ANSI colors so the
// terminal's theme picks the shades; words stay in the default foreground, and only a gap is bold.
func newStyles() styles {
	s := lipgloss.NewStyle()
	timelineColors := []color.Color{
		lipgloss.Blue, lipgloss.Yellow, lipgloss.Green, lipgloss.Red,
		lipgloss.BrightBlue, lipgloss.BrightYellow, lipgloss.BrightGreen, lipgloss.BrightRed,
	}
	timelineStyles := make([]lipgloss.Style, 0, len(timelineColors))
	for _, c := range timelineColors {
		timelineStyles = append(timelineStyles, s.Foreground(c))
	}
	return styles{
		timelineStyles: timelineStyles,
		gap:            s.Bold(true).Foreground(lipgloss.Yellow),
		evidence:       s.Foreground(lipgloss.Green),
		comment:        s.Italic(true),
		selected:       s.Reverse(true),
	}
}

// block is where an event's lines sit in the event list: the rules above it, its row and its
// annotations.
type block struct {
	top, row, bottom int
}

// bodyLines returns the event list's lines, and each event's block in them.
func (m Model) bodyLines() ([]string, []block) {
	events := m.snapshot.Events
	if len(events) == 0 {
		return []string{indent + m.emptyMessage()}, nil
	}

	gaps := map[int]time.Duration{}
	for _, g := range timeline.Gaps(events, gapThreshold) {
		gaps[g.Before] = g.Duration
	}

	lines := make([]string, 0, len(events))
	blocks := make([]block, len(events))
	day := ""
	for i, e := range events {
		top := len(lines)
		if d, ok := gaps[i]; ok {
			lines = append(lines, m.rule(formatGap(d), m.styles.gap))
		}
		if eventDay := timetext.Read(e, m.opts.Location).Day; eventDay != day {
			lines = append(lines, m.rule(date(eventDay).Format("Mon 2006-01-02"), lipgloss.NewStyle()))
			day = eventDay
		}
		row := len(lines)
		lines = append(lines, m.row(e, i == m.cursor))
		if m.expanded[e.ID] {
			lines = append(lines, m.attachmentLines(m.attachments[e.ID], expandedIndent)...)
			lines = append(lines, m.annotationLines(e.ID)...)
		}
		blocks[i] = block{top: top, row: row, bottom: len(lines) - 1}
	}

	return lines, blocks
}

func (m Model) emptyMessage() string {
	if len(m.match.Sources) > 0 || len(m.match.Tags) > 0 || m.match.Contains != "" {
		return "No events match. Press s, t or / to change the filter."
	}

	return "No events yet. Add one with: coroner event add <text>"
}

// printable is s with line endings made \n, tabs made four spaces and every other control
// character, escape sequences included, shown as text by graphics.Visible, so stored text can
// never move the cursor or send the terminal a sequence.
func printable(s string) string {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\t", "    "), "\n")
	for i, line := range lines {
		lines[i] = graphics.Visible(line)
	}

	return strings.Join(lines, "\n")
}

// oneLine is s printable, with each run of white space made one space.
func oneLine(s string) string {
	return strings.Join(strings.Fields(printable(s)), " ")
}

// fit cuts line to the window's width.
func (m Model) fit(line string) string {
	return ansi.Truncate(line, m.width, "…")
}

// date is a 2006-01-02 date timetext wrote, so it always parses.
func date(day string) time.Time {
	t, _ := time.Parse(time.DateOnly, day)
	return t
}

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(width-lipgloss.Width(s), 0))
}

func plural(n int, noun string) string {
	if n == 1 {
		return noun
	}

	return noun + "s"
}
