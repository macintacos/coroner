package viewer

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/icons"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

const (
	// minTimelineCap is the least the timeline column's cap falls to; otherwise the cap is a quarter
	// of the window.
	minTimelineCap = 16
	maxNameWidth   = 32
	// timeWidth is the ~ slot, then a clock to the second.
	timeWidth = 9
	// minSourceScreen is the narrowest window that keeps the source column.
	minSourceScreen = 60
	// minTextWidth is the fewest cells the text keeps: the source narrows or drops to leave them, then
	// the badges drop.
	minTextWidth = 25
	// minSourceName is the fewest cells of a source's name its pill keeps before the row drops it.
	minSourceName = 5
)

// widths are what the event list's columns need, measured over every event of the timelines, so a
// filter never moves them; timeline is also capped by the window.
type widths struct {
	timeline, seq, source, badges int
}

// columns are the cells each part of a row takes in the window; source or badges is 0 when the row
// drops it.
type columns struct {
	timeline, source, badges, seq, text int
}

// timelineWidth is the timeline column's width in a window that many columns wide, or 0 for a single
// name, which needs none: the widest of names up to a quarter of the window but at least
// minTimelineCap, widened up to maxNameWidth until no two cut names match, since without color
// only the name tells rows apart.
func timelineWidth(names []string, window int) int {
	if len(names) < 2 {
		return 0
	}

	widest := 0
	for _, n := range names {
		widest = max(widest, lipgloss.Width(n))
	}
	width := min(widest, max(minTimelineCap, window/4))
	for width < min(widest, maxNameWidth) && !distinctNames(names, width) {
		width++
	}

	return width
}

// distinctNames reports whether every one of names differs from the others when cut to width.
func distinctNames(names []string, width int) bool {
	seen := make(map[string]bool, len(names))
	for _, n := range names {
		cut := ansi.Truncate(n, width, "…")
		if seen[cut] {
			return false
		}
		seen[cut] = true
	}

	return true
}

// measure is the widths events need, their badges counted from m's annotations, attachments and
// links, which hold every one of the timelines'.
func (m Model) measure(events []timeline.Event) widths {
	var w widths
	for _, e := range events {
		w.seq = max(w.seq, lipgloss.Width(seqText(e)))
		if s := sourceText(e); s != "" {
			w.source = max(w.source, lipgloss.Width(oneLine(s))+labelCells)
		}
		w.badges = max(w.badges, lipgloss.Width(m.badges(e)))
	}

	return w
}

// fit is the columns a row takes in a window width wide: the source pill as wide as the widest, up
// to a quarter of the window less 8 plus labelCells, and never so wide that the text gets fewer
// than half the cells left after the timeline column or minTextWidth; it goes below
// minSourceScreen, or when that would cut its name to fewer than minSourceName cells. Then the
// badges, dropped while the text would get fewer than minTextWidth cells.
func (w widths) fit(width int) columns {
	c := columns{timeline: w.timeline, badges: w.badges, seq: w.seq}
	if width >= minSourceScreen {
		sourceRoom := width - c.fixed() - 1 - max(minTextWidth, (width-c.timelineCells())/2)
		c.source = min(w.source, width/4-8+labelCells, sourceRoom)
		if c.source < min(w.source, labelCells+minSourceName) {
			c.source = 0
		}
	}
	c.text = width - c.fixed()
	if c.text < minTextWidth {
		c.badges = 0
		c.text = width - c.fixed()
	}
	c.text = max(c.text, 0)

	return c
}

// fixed is the cells a row takes besides its text cell: row's two leading cells (gap or cursor
// mark, then match mark), the timeline, time, source pill, badges and seq columns and the
// separators between them, so the two change together.
func (c columns) fixed() int {
	n := len(indent) + timeWidth + 1 + 2 + c.seq + c.timelineCells()
	if c.source > 0 {
		n += c.source + 1
	}
	if c.badges > 0 {
		n += c.badges + 1
	}

	return n
}

// timelineCells is the cells a row spends on its timeline: the ▍, the name column and two
// spaces; 0 with one timeline.
func (c columns) timelineCells() int {
	if c.timeline == 0 {
		return 0
	}

	return lipgloss.Width(timelineBar) + c.timeline + 2
}

// row is e's line: the gap or cursor mark and the match mark, in an overlay its timeline's bar and
// name, then its time, text cell, source pill, badges and seq, which ends at the window's edge. Each
// part is painted on its own, so on the cursor row the words are reverse video, the pills normal and
// the bar in its timeline's colour.
func (m Model) row(e timeline.Event, selected bool) string {
	c := m.columns
	p := m.styles.plain
	if selected {
		p = m.styles.cursor
	}

	lead := m.gapCell(e)
	if selected {
		lead = p.words.Render("›")
	}
	mark := " "
	if m.search.matched[e.ID] {
		mark = matchMark
	}
	line := lead + p.words.Render(mark)

	line += m.timelineCell(e, p)
	line += p.words.Render(timeCell(e, m.opts.Location)+" ") + m.textCell(e, p)
	// Everything after the source pill (its padding, the badges and the seq) is one run in the words style.
	tail := "  "
	if c.source > 0 {
		source := m.label(sourceText(e), c.source, p)
		line += p.spaces(2) + source
		tail = strings.Repeat(" ", c.source-lipgloss.Width(source)+1)
	}
	if c.badges > 0 {
		tail += pad(m.badges(e), c.badges) + " "
	}
	seq := seqText(e)
	tail += strings.Repeat(" ", max(c.seq-lipgloss.Width(seq), 0)) + seq

	return m.fitList(line + p.words.Render(tail))
}

// gapCell is the one cell an unselected row starts with: a short gap's mark when one ends at e.
func (m Model) gapCell(e timeline.Event) string {
	if gap, ok := m.gaps[e.ID]; ok && gap < quietGap {
		return m.gapMark()
	}

	return " "
}

// timeCell is a ~ for an approximate time or a space, then the start's clock to the second, or all
// day for a day-precision event, padded to timeWidth.
func timeCell(e timeline.Event, loc *time.Location) string {
	r := timetext.Read(e, loc)
	mark := " "
	if r.Approximate {
		mark = "~"
	}
	clock, _, _ := strings.Cut(r.Start.Clock, ".")
	if clock == "" {
		clock = "all day"
	}

	return pad(mark+clock, timeWidth)
}

// textCell is the text column of e's row: an interval's length, then its text on one line, cut and
// padded so that e's pills, its copies then its causes, in a third of the column, or a half with
// copies, end at its right edge. A search match is marked in the text with p's match style, never
// in a pill.
func (m Model) textCell(e timeline.Event, p paint) string {
	width := m.columns.text
	copies := m.copyTexts(e)
	room := width / 3
	if len(copies) > 0 {
		room = width / 2
	}
	pills := m.rowPills(append(copies, causeValues(e.Tags)...), room, p)
	width -= lipgloss.Width(pills)

	var b strings.Builder
	if e.EndedAt != nil {
		b.WriteString("↦" + intervalLength(e.EndedAt.Sub(e.OccurredAt)) + " ")
	}
	b.WriteString(oneLine(e.Text))
	text := cutWords(b.String(), max(width, 0))
	if m.search.matched[e.ID] {
		text = highlight(text, m.search.query, p.match)
	}

	return p.words.Render(pad(text, width)) + pills
}

// causeValues are the values of tags' cause: tags, in order.
func causeValues(tags []string) []string {
	var values []string
	for _, tag := range tags {
		if v, ok := strings.CutPrefix(tag, "cause:"); ok && v != "" {
			values = append(values, v)
		}
	}

	return values
}

// cutWords is s cut with … to width cells, with no space left before the ….
func cutWords(s string, width int) string {
	if width < 1 || lipgloss.Width(s) <= width {
		return ansi.Truncate(s, width, "")
	}

	return strings.TrimRight(ansi.Truncate(s, width-1, ""), " ") + "…"
}

// rowPills are values as pills with no icon, a space before each, in at most room cells: those
// that fit whole, then +N for the N left out. When not even the first fits whole with its +N, it
// is cut inside its chip to leave room for the +N.
func (m Model) rowPills(values []string, room int, p paint) string {
	if len(values) == 0 {
		return ""
	}

	pills, shown := "", 0
	for i, v := range values {
		pill := p.spaces(1) + m.label(v, room, p)
		if lipgloss.Width(pills+pill)+len(moreText(len(values)-i-1)) > room {
			break
		}
		pills += pill
		shown++
	}
	if shown == 0 {
		more := moreText(len(values) - 1)
		pills = p.spaces(1) + m.label(values[0], room-1-len(more), p)
		shown = 1
	}

	return pills + p.words.Render(moreText(len(values)-shown))
}

// moreText is " +n", or "" when n is 0.
func moreText(n int) string {
	if n == 0 {
		return ""
	}

	return " +" + strconv.Itoa(n)
}

// intervalLength reads d as a gap does, or in seconds under a minute.
func intervalLength(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", d/time.Second)
	}

	return formatGap(d)
}

// badges are e's evidence, comment, attachment and link counts, each after its kind's icon, a kind
// it has none of left out, with no colour, so the column is as wide as the set's icons make it.
func (m Model) badges(e timeline.Event) string {
	var evidenceN, commentN int
	for _, a := range m.annotations[e.ID] {
		if a.Kind == timeline.AnnotationEvidence {
			evidenceN++
		} else {
			commentN++
		}
	}

	var parts []string
	if evidenceN > 0 {
		parts = append(parts, m.icon(icons.Evidence)+strconv.Itoa(evidenceN))
	}
	if commentN > 0 {
		parts = append(parts, m.icon(icons.Comment)+strconv.Itoa(commentN))
	}
	if n := len(m.attachments[e.ID]); n > 0 {
		parts = append(parts, m.icon(icons.Attachment)+strconv.Itoa(n))
	}
	if n := len(m.links[e.ID]); n > 0 {
		parts = append(parts, m.icon(icons.Link)+strconv.Itoa(n))
	}

	return strings.Join(parts, " ")
}

// timelineBar starts each row of a view of several timelines, in its timeline's colour.
const timelineBar = "▍"

// hiddenBar stands in for a hidden timeline's timelineBar in the legend and the overview's heads.
const hiddenBar = "▯"

// timelineCell is e's timeline's ▍, then its short name cut and padded to the timeline column and
// two spaces in p's words, as timelineCells counts them; "" with no timeline column.
func (m Model) timelineCell(e timeline.Event, p paint) string {
	if m.columns.timeline == 0 {
		return ""
	}

	return m.timelineHead(m.timelineIndex[e.TimelineID], p)
}

// timelineHead is timeline i's ▍, then its short name cut and padded to the timeline column, then
// two spaces: a row's timeline cell, and a strip lane's head.
func (m Model) timelineHead(i int, p paint) string {
	name := pad(ansi.Truncate(m.shortNames[i], m.columns.timeline, "…"), m.columns.timeline)

	return m.bar(i) + p.words.Render(name+"  ")
}

func seqText(e timeline.Event) string {
	return seqRef(e.Seq)
}

func seqRef(seq int64) string {
	return "#" + strconv.FormatInt(seq, 10)
}

func sourceText(e timeline.Event) string {
	if e.Source == nil {
		return ""
	}

	return *e.Source
}
