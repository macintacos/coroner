package viewer

import (
	"cmp"
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/graphics"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

const (
	// gapThreshold is the shortest silence between events that gets its own row.
	gapThreshold     = 5 * time.Minute
	maxSourceWidth   = 16
	maxTimelineWidth = 16
	maxTagsWidth     = 24
	maxNameWidth     = 32
	maxTitleWidth    = 32
	indent           = "  "
	// expandedIndent is where an expanded event's attachments and annotations start.
	expandedIndent = indent + "    "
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

	h := m.help
	h.SetWidth(m.width)
	return line + "\n" + h.ShortHelpView(m.keys.ShortHelp())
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

// rule is a full-width line carrying label, such as a gap or a date: style draws the line, and the
// label takes style without its foreground.
func (m Model) rule(label string, style lipgloss.Style) string {
	head := indent + style.Render("──") + " " + style.UnsetForeground().Render(label) + " "
	return m.fit(head + style.Render(strings.Repeat("─", max(m.width-lipgloss.Width(head), 2))))
}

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

// annotationLines are the annotations on the event with eventID, evidence marked ▌ and comments │,
// each followed by its attachments.
func (m Model) annotationLines(eventID string) []string {
	annotations := m.annotations[eventID]
	if len(annotations) == 0 {
		return []string{m.fit(expandedIndent + "No annotations.")}
	}

	var lines []string
	for _, a := range annotations {
		mark, label, markStyle, textStyle := "▌", "evidence", m.styles.evidence, lipgloss.NewStyle()
		if a.Kind == timeline.AnnotationComment {
			mark, label, markStyle, textStyle = "│", "comment", m.styles.comment, m.styles.comment
		}

		styledMark := markStyle.Render(mark)
		head := styledMark + textStyle.Render(annotationHead(label))
		under := expandedIndent + annotationIndent(styledMark)
		body := strings.Split(printable(a.Body), "\n")
		lines = append(lines, m.fit(expandedIndent+head+textStyle.Render(body[0])+attribution(a)))
		for _, line := range body[1:] {
			lines = append(lines, m.fit(under+textStyle.Render(line)))
		}
		lines = append(lines, m.attachmentLines(m.attachments[a.ID], under)...)
	}

	return lines
}

// annotationHead is the space after an annotation's mark, then its kind, padded to where its body
// starts.
func annotationHead(label string) string { return fmt.Sprintf(" %-8s  ", label) }

// annotationIndent is what starts an annotation's lines under its head: its mark, then blanks to
// where its body starts, which is as far for every kind.
func annotationIndent(mark string) string {
	return mark + strings.Repeat(" ", lipgloss.Width(annotationHead("")))
}

// attachmentLines are attachments, each after prefix: an image sent to the terminal as its
// placeholder cells over its caption, anything else as its placeholder text.
func (m Model) attachmentLines(attachments []timeline.Attachment, prefix string) []string {
	var lines []string
	for _, a := range attachments {
		shown := m.images.shown[a.ID]
		caption := graphics.Caption{
			Filename: a.Filename, Size: a.Size, Width: shown.img.Width, Height: shown.img.Height, Image: graphics.IsImage(a.MIME),
		}
		if shown.state != imageSent {
			lines = append(lines, m.fit(prefix+caption.Placeholder()))
			continue
		}

		for _, cells := range graphics.Cells(shown.id, shown.grid) {
			lines = append(lines, m.fit(prefix+cells))
		}
		lines = append(lines, m.fit(prefix+caption.String()))
	}

	return lines
}

// attachmentIndentWidth is how far in a's lines start: under its event, or under its
// annotation's head, whose one-cell mark is any kind's.
func attachmentIndentWidth(a timeline.Attachment) int {
	width := lipgloss.Width(expandedIndent)
	if a.Owner.AnnotationID != nil {
		width += lipgloss.Width(annotationIndent("▌"))
	}

	return width
}

func attribution(a timeline.Annotation) string {
	var by []string
	if a.Source != nil {
		by = append(by, "from "+*a.Source)
	}
	if a.Author != nil {
		by = append(by, "by "+oneLine(*a.Author))
	}
	if len(by) == 0 {
		return ""
	}

	return "  (" + strings.Join(by, ", ") + ")"
}

// printable is s with escape sequences dropped whole, line endings made \n, tabs made four spaces
// and every other control character dropped, so stored text cannot move the cursor or send the
// terminal a sequence.
func printable(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(ansi.Strip(s), "\r\n", "\n"), "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// oneLine is s printable, with each run of white space made one space.
func oneLine(s string) string {
	return strings.Join(strings.Fields(printable(s)), " ")
}

// fit cuts line to the window's width.
func (m Model) fit(line string) string {
	return ansi.Truncate(line, m.width, "…")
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

// date is a 2006-01-02 date timetext wrote, so it always parses.
func date(day string) time.Time {
	t, _ := time.Parse(time.DateOnly, day)
	return t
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

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(width-lipgloss.Width(s), 0))
}

func plural(n int, noun string) string {
	if n == 1 {
		return noun
	}

	return noun + "s"
}
