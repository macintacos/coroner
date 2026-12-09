package viewer

import (
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/graphics"
	"github.com/macintacos/coroner/internal/icons"
	"github.com/macintacos/coroner/internal/timetext"
)

const (
	// gapThreshold is the shortest silence the event list shows: a mark in the next row's gutter.
	gapThreshold = 5 * time.Minute
	// quietGap is the shortest silence that gets a line of its own.
	quietGap = 10 * time.Minute
	// loudGap is the shortest silence the viewer calls loud: a rule in the list, labelled with its
	// length in the strip.
	loudGap = 20 * time.Minute
	indent  = "  "
)

type styles struct {
	gap, evidence, comment lipgloss.Style
	// plain paints every row but the cursor's, and the detail; cursor paints the cursor row.
	plain, cursor paint
	// timelineStyles are an overlay's timeline bar colours, taken in the order the timelines were
	// selected and wrapping after the last. Red is left out because it reads as failure, and the
	// bright slots because many themes draw one as its normal twin.
	timelineStyles []lipgloss.Style
}

// newStyles colors only glyphs, rules and an overlay's timeline bars, in the 16 ANSI colors so the
// terminal's theme picks the shades; words stay in the default foreground, only a loud gap is bold,
// and the search's matches are underlined.
func newStyles() styles {
	s := lipgloss.NewStyle()
	timelineColors := []color.Color{lipgloss.Blue, lipgloss.Magenta, lipgloss.Cyan, lipgloss.Green, lipgloss.Yellow}
	timelineStyles := make([]lipgloss.Style, 0, len(timelineColors))
	for _, c := range timelineColors {
		timelineStyles = append(timelineStyles, s.Foreground(c))
	}
	return styles{
		timelineStyles: timelineStyles,
		gap:            s.Bold(true).Foreground(lipgloss.Yellow),
		evidence:       s.Foreground(lipgloss.Green),
		comment:        s.Italic(true),
		plain:          paint{chip: s.Reverse(true), match: s.Underline(true)},
		cursor:         paint{words: s.Reverse(true)},
	}
}

// pillCells and labelCells are what a pill with and without an icon takes besides its text. Both
// sets draw each as wide: emoji pad each side, glyphs cap each side, and an emoji is one cell wider
// than a glyph.
const (
	pillCells  = 5
	labelCells = 2
)

// paint is a line's styles: words, the chips of its pills, and the search's matches in its text. On
// the cursor row the words are reverse video, the chips normal video so a pill still reads as a
// chip, and matches unmarked; elsewhere chips are reverse video and matches underlined.
type paint struct{ words, chip, match lipgloss.Style }

// spaces are n spaces in p's words, so the cursor row's padding stays reversed.
func (p paint) spaces(n int) string {
	return p.words.Render(strings.Repeat(" ", max(n, 0)))
}

func (m Model) icon(k icons.Kind) string {
	return m.opts.Icons.Icon(k)
}

// pill is text, shown through oneLine and cut with … so the pill is at most width cells, in a plain
// chip after k's icon; "" when text is.
func (m Model) pill(k icons.Kind, text string, width int) string {
	return m.chip(m.icon(k)+" ", text, width-pillCells, m.styles.plain)
}

// label is a pill with no icon, for a row, where its place says what its text is.
func (m Model) label(text string, width int, p paint) string {
	return m.chip("", text, width-labelCells, p)
}

// chip is head then text, shown through oneLine and cut with … to room cells, in a chip padded each
// side with emoji, or capped with glyphs, where a head also puts a space after the text; "" when
// text is.
func (m Model) chip(head, text string, room int, p paint) string {
	if text == "" {
		return ""
	}

	body := head + ansi.Truncate(oneLine(text), max(room, 0), "…")
	left, right := m.opts.Icons.Caps()
	if left == "" {
		return p.chip.Render(" " + body + " ")
	}
	if head != "" {
		body += " "
	}

	return p.words.Render(left) + p.chip.Render(body) + p.words.Render(right)
}

// bar is the ▍ of the timeline at index i of the snapshot's Timelines, in its colour.
func (m Model) bar(i int) string { return m.timelineGlyph(i, timelineBar) }

// timelineGlyph is glyph in the colour of the timeline at index i of the snapshot's Timelines.
func (m Model) timelineGlyph(i int, glyph string) string {
	return m.styles.timelineStyles[i%len(m.styles.timelineStyles)].Render(glyph)
}

// block is where an event's lines sit in the event list: the lines above it, its row and its
// detail.
type block struct {
	top, row, bottom int
	// newDay marks an event the list files first under its day, under the day's rule.
	newDay bool
}

// bodyLines returns the event list's lines, and each row's block in them; an open row shows the
// detail of its event, then of each copy folded into it.
func (m Model) bodyLines() ([]string, []block) {
	rows := m.list.rows
	if len(rows) == 0 {
		return m.emptyLines(), nil
	}

	lines := make([]string, 0, len(rows))
	blocks := make([]block, len(rows))
	day := ""
	for i, e := range rows {
		top := len(lines)
		newDay := ""
		if eventDay := timetext.Read(e, m.opts.Location).Day; eventDay != day {
			newDay, day = date(eventDay).Format("Mon 2006-01-02"), eventDay
		}
		lines = append(lines, m.breaks(m.gaps[e.ID], newDay)...)
		row := len(lines)
		lines = append(lines, m.row(e, i == m.cursor))
		if m.expanded[e.ID] {
			lines = append(lines, m.detailLines(e)...)
			for _, c := range m.list.folded[e.ID] {
				t := m.timelineIndex[c.TimelineID]
				lines = append(lines, m.fitDetail(expandedIndent+m.bar(t)+m.shortNames[t]+" "+seqText(c)))
				lines = append(lines, m.detailLines(c)...)
			}
		}
		blocks[i] = block{top: top, row: row, bottom: len(lines) - 1, newDay: newDay != ""}
	}

	return lines, blocks
}

// emptyLines says why the list is empty and, for an empty timeline, the command that adds to it.
// The command takes its own line because a long timeline name pushes the one-line form past 80
// columns, and '<text>' is quoted because a bare <text> is a shell redirection.
func (m Model) emptyLines() []string {
	if m.match.narrows() {
		return []string{indent + "No events match. x clears the filter; s, t or f change it."}
	}

	name := m.snapshot.Timelines[0].Name
	if i, ok := m.aloneIndex(); ok {
		name = m.snapshot.Timelines[i].Name
	}

	return []string{
		indent + "No events yet. Add one with:",
		m.fitList(expandedIndent + "coroner event add -t " + shellQuote(name) + " '<text>'"),
	}
}

// printable is s with CRLF made LF, tabs made four spaces, and every other control character,
// escape sequences included, shown as text by graphics.Visible, so stored text can never move
// the cursor or send the terminal a sequence.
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

// fitList cuts line to the event list's width.
func (m Model) fitList(line string) string {
	return ansi.Truncate(line, m.listWidth, "…")
}

// fitDetail cuts line to the detail's width.
func (m Model) fitDetail(line string) string {
	return ansi.Truncate(line, m.details.width, "…")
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
