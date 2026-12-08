package viewer

import (
	"cmp"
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
	maxSourceWidth   = 16
	maxTimelineWidth = 16
	maxTagsWidth     = 24
	maxNameWidth     = 32
)

// widths are the event list's column widths.
type widths struct {
	timeline, seq, time, source, tags int
}

// timelineWidth is the timeline column's width, or 0 for a single timeline, which has none: the
// widest name up to maxTimelineWidth, widened up to maxNameWidth until no two cut names match,
// since without color only the name tells rows apart.
func timelineWidth(timelines []timeline.Timeline) int {
	if len(timelines) < 2 {
		return 0
	}

	widest := 0
	for _, t := range timelines {
		widest = max(widest, lipgloss.Width(t.Name))
	}
	width := min(widest, maxTimelineWidth)
	for width < min(widest, maxNameWidth) && !distinctNames(timelines, width) {
		width++
	}

	return width
}

// distinctNames reports whether every one of timelines' names differs from the others when cut to
// width.
func distinctNames(timelines []timeline.Timeline, width int) bool {
	seen := make(map[string]bool, len(timelines))
	for _, t := range timelines {
		name := ansi.Truncate(t.Name, width, "…")
		if seen[name] {
			return false
		}
		seen[name] = true
	}

	return true
}

func measure(events []timeline.Event, loc *time.Location) widths {
	var w widths
	for _, e := range events {
		w.seq = max(w.seq, lipgloss.Width(seqText(e)))
		w.time = max(w.time, lipgloss.Width(eventTime(e, loc)))
		w.source = max(w.source, min(lipgloss.Width(sourceText(e)), maxSourceWidth))
		w.tags = max(w.tags, min(lipgloss.Width(tagsText(e)), maxTagsWidth))
	}

	return w
}

// row is e's line: in an overlay its timeline, then seq, time, source, tags, text and how many
// annotations and attachments it has.
func (m Model) row(e timeline.Event, selected bool) string {
	w := m.widths
	fields := []string{
		pad(seqText(e), w.seq),
		pad(eventTime(e, m.opts.Location), w.time),
		pad(ansi.Truncate(sourceText(e), w.source, "…"), w.source),
		pad(ansi.Truncate(tagsText(e), w.tags, "…"), w.tags),
		oneLine(e.Text),
	}
	var counts []string
	if n := len(m.annotations[e.ID]); n > 0 {
		counts = append(counts, fmt.Sprintf("%d %s", n, plural(n, "annotation")))
	}
	if n := len(m.attachments[e.ID]); n > 0 {
		counts = append(counts, fmt.Sprintf("%d %s", n, plural(n, "attachment")))
	}
	count := ""
	if len(counts) > 0 {
		count = "  (" + strings.Join(counts, ", ") + ")"
	}

	tinted := fields
	if name, tint := m.timelineCell(e); name != "" {
		fields, tinted = append([]string{name}, fields...), append([]string{tint.Render(name)}, fields...)
	}

	if selected {
		return m.styles.selected.Render(m.fit("› " + strings.Join(fields, "  ") + count))
	}

	return m.fit(indent + strings.Join(tinted, "  ") + count)
}

// timelineCell is e's timeline name padded to the timeline column, or "" when there is no timeline
// column, and the timeline's style.
func (m Model) timelineCell(e timeline.Event) (string, lipgloss.Style) {
	if m.widths.timeline == 0 {
		return "", lipgloss.Style{}
	}

	i := m.timelineIndex[e.TimelineID]
	name := pad(ansi.Truncate(m.snapshot.Timelines[i].Name, m.widths.timeline, "…"), m.widths.timeline)

	return name, m.styles.timelineStyles[i%len(m.styles.timelineStyles)]
}

func seqText(e timeline.Event) string {
	return "#" + strconv.FormatInt(e.Seq, 10)
}

func sourceText(e timeline.Event) string {
	if e.Source == nil {
		return "-"
	}

	return *e.Source
}

func tagsText(e timeline.Event) string {
	if len(e.Tags) == 0 {
		return "-"
	}

	return strings.Join(e.Tags, ",")
}

// eventTime lays out e's reading in loc; a space stands in for ~ so times align.
func eventTime(e timeline.Event, loc *time.Location) string {
	r := timetext.Read(e, loc)
	text := " "
	if r.Approximate {
		text = "~"
	}
	text += partTime(r.Start, r.Day)
	if r.End != nil {
		text += "–" + partTime(*r.End, r.Start.Date)
	}

	if r.Start.OwnOffset {
		return text + " " + r.Start.Offset
	}

	return text + " " + r.Start.Abbreviation
}

// partTime is p's clock, dashes for a day, after its date when that is not after.
func partTime(p timetext.Part, after string) string {
	text := cmp.Or(p.Clock, "--:--")
	if p.Date != after {
		return date(p.Date).Format("Jan 02 ") + text
	}

	return text
}
