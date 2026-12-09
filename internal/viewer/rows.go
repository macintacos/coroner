package viewer

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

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
	// minTextWidth is the fewest cells the text keeps before a row drops its source, then its badges.
	minTextWidth = 25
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
		w.source = max(w.source, lipgloss.Width(sourceText(e)))
		w.badges = max(w.badges, lipgloss.Width(m.badges(e, lipgloss.Style{})))
	}

	return w
}

// fit is the columns a row takes in a window width wide: the source capped at a quarter of the
// window less 8, and gone below minSourceScreen; then the source, then the badges, dropped while
// the text would get fewer than minTextWidth cells.
func (w widths) fit(width int) columns {
	c := columns{timeline: w.timeline, badges: w.badges, seq: w.seq}
	if width >= minSourceScreen {
		c.source = min(w.source, width/4-8)
	}
	c.text = width - c.fixed()
	if c.text < minTextWidth {
		c.source = 0
		c.text = width - c.fixed()
	}
	if c.text < minTextWidth {
		c.badges = 0
		c.text = width - c.fixed()
	}
	c.text = max(c.text, 0)

	return c
}

// fixed is the cells a row takes besides its text: row's two leading cells (gap or cursor mark,
// then match mark), time and separators, so the two change together.
func (c columns) fixed() int {
	n := len(indent) + timeWidth + 1 + 2 + c.seq
	if c.timeline > 0 {
		n += c.timeline + 2
	}
	if c.source > 0 {
		n += c.source + 1
	}
	if c.badges > 0 {
		n += c.badges + 1
	}

	return n
}

// row is e's line: in an overlay its timeline, then its time, text, source, badges and seq, which
// ends at the window's edge.
func (m Model) row(e timeline.Event, selected bool) string {
	c := m.columns
	evidence := m.styles.evidence
	if selected {
		evidence = lipgloss.Style{}
	}

	text := ansi.Truncate(textCell(e), c.text, "…")
	if !selected && m.search.matched[e.ID] {
		text = highlight(text, m.search.query, m.styles.searchMatch)
	}
	line := timeCell(e, m.opts.Location) + " " + pad(text, c.text) + "  "
	if c.source > 0 {
		line += pad(ansi.Truncate(sourceText(e), c.source, "…"), c.source) + " "
	}
	if c.badges > 0 {
		badges := m.badges(e, evidence)
		line += pad(badges, c.badges) + " "
	}
	seq := seqText(e)
	line += strings.Repeat(" ", max(c.seq-lipgloss.Width(seq), 0)) + seq

	if name, tint := m.timelineCell(e); name != "" {
		if selected {
			tint = lipgloss.Style{}
		}
		line = tint.Render(name) + "  " + line
	}

	mark := " "
	if m.search.matched[e.ID] {
		mark = matchMark
	}
	if selected {
		return m.styles.selected.Render(m.fit("›" + mark + line))
	}

	return m.fit(m.gapCell(e) + mark + line)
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

// textCell is an interval's length, then e's cause: tags, then its text on one line.
func textCell(e timeline.Event) string {
	var b strings.Builder
	if e.EndedAt != nil {
		b.WriteString("↦" + intervalLength(e.EndedAt.Sub(e.OccurredAt)) + " ")
	}
	for _, tag := range e.Tags {
		if strings.HasPrefix(tag, "cause:") {
			b.WriteString(tag + " ")
		}
	}
	b.WriteString(oneLine(e.Text))

	return b.String()
}

// intervalLength reads d as a gap does, or in seconds under a minute.
func intervalLength(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", d/time.Second)
	}

	return formatGap(d)
}

// badges are e's evidence ▌n, comment │n, attachment ▣n and link ⇄n counts, a kind it has none of
// left out, its ▌ drawn in evidence.
func (m Model) badges(e timeline.Event, evidence lipgloss.Style) string {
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
		parts = append(parts, evidence.Render("▌")+strconv.Itoa(evidenceN))
	}
	if commentN > 0 {
		parts = append(parts, "│"+strconv.Itoa(commentN))
	}
	if n := len(m.attachments[e.ID]); n > 0 {
		parts = append(parts, "▣"+strconv.Itoa(n))
	}
	if n := len(m.links[e.ID]); n > 0 {
		parts = append(parts, "⇄"+strconv.Itoa(n))
	}

	return strings.Join(parts, " ")
}

// timelineCell is e's timeline's short name, cut and padded to the timeline column, or "" when there
// is no timeline column, and the timeline's style.
func (m Model) timelineCell(e timeline.Event) (string, lipgloss.Style) {
	if m.widths.timeline == 0 {
		return "", lipgloss.Style{}
	}

	i := m.timelineIndex[e.TimelineID]
	name := pad(ansi.Truncate(m.shortNames[i], m.widths.timeline, "…"), m.widths.timeline)

	return name, m.styles.timelineStyles[i%len(m.styles.timelineStyles)]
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
