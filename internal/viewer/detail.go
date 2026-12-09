package viewer

import (
	"cmp"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/graphics"
	"github.com/macintacos/coroner/internal/icons"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

// detailIndent is where an event's detail starts.
const detailIndent = indent + "  "

// detailCache holds the wrapped lines of events and of their annotations, and of the annotations
// on the whole timeline the overview shows, at one detail width, by event or annotation id.
type detailCache struct {
	width int
	lines map[string][]string
}

func newDetailCache(width int) *detailCache {
	return &detailCache{width: width, lines: map[string][]string{}}
}

// of returns id's lines, building them with build the first time they are asked for. The result is
// clipped, so appending to it never writes into the cache.
func (c *detailCache) of(id string, build func() []string) []string {
	lines, ok := c.lines[id]
	if !ok {
		lines = build()
		c.lines[id] = lines
	}

	return slices.Clip(lines)
}

// detailLines are e's detail: its text wrapped, its meta line, its tags, its links,
// each annotation with its attachments, then e's own attachments.
func (m Model) detailLines(e timeline.Event) []string {
	lines := m.details.of(e.ID, func() []string { return m.eventBlock(e) })
	lines = append(lines, m.annotationLines(m.annotations[e.ID])...)
	lines = append(lines, m.attachmentLines(m.attachments[e.ID], detailIndent)...)
	if m.search.matched[e.ID] {
		return m.marked(lines)
	}

	return lines
}

// annotationLines are each of annotations' cached block followed by its attachments.
func (m Model) annotationLines(annotations []timeline.Annotation) []string {
	var lines []string
	for _, a := range annotations {
		lines = append(lines, m.details.of(a.ID, func() []string { return m.annotationBlock(a) })...)
		lines = append(lines, m.attachmentLines(m.attachments[a.ID], m.annotationPrefix(a))...)
	}

	return lines
}

// eventBlock is e's text wrapped, its meta line, its tags and its links, each after the detail's
// indent.
func (m Model) eventBlock(e timeline.Event) []string {
	lines := m.wrapped(detailIndent, printable(e.Text), lipgloss.NewStyle())
	lines = append(lines, m.packed(m.metaItems(e), "  ")...)
	lines = append(lines, m.packed(m.tagPills(e.Tags), " ")...)

	return append(lines, m.linkLines(e)...)
}

// detailWidth is the cells a detail line has after the detail's indent.
func (m Model) detailWidth() int {
	return m.details.width - lipgloss.Width(detailIndent)
}

// metaItems are e's timeline and its title with several timelines open, then its source pill,
// author, URL, end and length, seq and exact time, each only where e has it.
func (m Model) metaItems(e timeline.Event) []string {
	r := timetext.ReadExact(e, m.opts.Location)
	var items []string
	if len(m.snapshot.Timelines) > 1 {
		t := m.snapshot.Timelines[m.timelineIndex[e.TimelineID]]
		items = append(items, strings.TrimSpace(oneLine(t.Name)+"  "+oneLine(t.Title)))
	}
	if s := sourceText(e); s != "" {
		items = append(items, m.pill(icons.Source, s, m.detailWidth()))
	}
	if e.Author != nil {
		items = append(items, m.icon(icons.Author)+nbsp+oneLine(*e.Author))
	}
	if e.URL != nil {
		items = append(items, m.icon(icons.URL)+nbsp+oneLine(*e.URL))
	}
	if e.EndedAt != nil {
		end := partText(*r.End, r.Start.Date)
		items = append(items, "until "+end+" ("+intervalLength(e.EndedAt.Sub(e.OccurredAt))+")")
	}

	return append(items, seqText(e), startText(r))
}

// startText is r's start, marked ~ when it is approximate.
func startText(r timetext.Reading) string {
	if r.Approximate {
		return "~" + partText(r.Start, "")
	}

	return partText(r.Start, "")
}

// partText is p's date where it differs from after or p is a day, then its clock and zone label,
// which a day leaves out.
func partText(p timetext.Part, after string) string {
	var parts []string
	if p.Date != after || p.Clock == "" {
		parts = append(parts, p.Date)
	}
	if p.Clock != "" {
		zone := p.Abbreviation
		if p.OwnOffset {
			zone = p.Offset
		}
		parts = append(parts, p.Clock, zone)
	}

	return strings.Join(parts, " ")
}

// tagItems are tags with cause: tags first, then phase: tags, then the rest, each group in stored order.
func tagItems(tags []string) []string {
	rank := func(tag string) int {
		switch {
		case strings.HasPrefix(tag, "cause:"):
			return 0
		case strings.HasPrefix(tag, "phase:"):
			return 1
		}
		return 2
	}
	sorted := slices.Clone(tags)
	slices.SortStableFunc(sorted, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })

	return sorted
}

// tagPills are tags in tagItems order, each a pill no wider than the detail.
func (m Model) tagPills(tags []string) []string {
	pills := tagItems(tags)
	for i, tag := range pills {
		pills[i] = m.pill(icons.Tag, tag, m.detailWidth())
	}

	return pills
}

// annotationBlock is a under its head, evidence's body after ▌ and keeping its lines, a comment's
// after │ and wrapped.
func (m Model) annotationBlock(a timeline.Annotation) []string {
	prefix := m.annotationPrefix(a)
	lines := []string{m.fitDetail(detailIndent + m.annotationHead(a))}
	switch a.Kind {
	case timeline.AnnotationEvidence:
		for line := range strings.SplitSeq(printable(a.Body), "\n") {
			lines = append(lines, m.cut(prefix, line))
		}
	case timeline.AnnotationComment:
		lines = append(lines, m.wrapped(prefix, printable(a.Body), m.styles.comment)...)
	}

	return lines
}

// annotationPrefix starts each of a's lines: the detail's indent, then ▌ for evidence or │ for a comment.
func (m Model) annotationPrefix(a timeline.Annotation) string {
	var mark string
	switch a.Kind {
	case timeline.AnnotationEvidence:
		mark = m.styles.evidence.Render("▌")
	case timeline.AnnotationComment:
		mark = m.styles.comment.Render("│")
	}

	return annotationIndent(mark)
}

// annotationIndent is the detail's indent, then mark and a space.
func annotationIndent(mark string) string { return detailIndent + mark + " " }

// annotationHead is a's kind after its icon, then its source pill and author where it has them, two
// spaces between them; a comment's words are italic and its pill roman.
func (m Model) annotationHead(a timeline.Annotation) string {
	words := lipgloss.NewStyle()
	kind := icons.Evidence
	if a.Kind == timeline.AnnotationComment {
		words, kind = m.styles.comment, icons.Comment
	}

	head := words.Render(m.icon(kind) + " " + string(a.Kind))
	author := ""
	if a.Author != nil {
		author = words.Render("  " + m.icon(icons.Author) + " " + oneLine(*a.Author))
	}
	if a.Source != nil {
		room := m.detailWidth() - lipgloss.Width(head) - 2 - lipgloss.Width(author)
		head += words.Render("  ") + m.pill(icons.Source, *a.Source, room)
	}

	return head + author
}

// wrapped is text broken between words to fit the detail's width after prefix, each line after prefix in style.
func (m Model) wrapped(prefix, text string, style lipgloss.Style) []string {
	limit := max(m.details.width-lipgloss.Width(prefix), 1)
	var lines []string
	for line := range strings.SplitSeq(ansi.Wrap(text, limit, ""), "\n") {
		lines = append(lines, prefix+style.Render(line))
	}

	return lines
}

// nbsp joins an icon to its text, since ansi.Wrap never breaks at it; packed turns it back into a
// plain space, so none reaches the screen.
const nbsp = "\u00a0"

// packed puts items on lines that fit the window after the detail's indent, sep between them,
// splitting only an item wider than that on its own, between words, each line after the indent. A
// split item ends its line, so its tail never reads as part of the next item.
func (m Model) packed(items []string, sep string) []string {
	limit := max(m.detailWidth(), 1)
	var lines []string
	lastItemSplit := false
	for _, item := range items {
		last := len(lines) - 1
		if last >= 0 && !lastItemSplit && lipgloss.Width(lines[last]+sep+item) <= limit {
			lines[last] += sep + item
			continue
		}
		parts := strings.Split(ansi.Wrap(item, limit, ""), "\n")
		lastItemSplit = len(parts) > 1
		lines = append(lines, parts...)
	}

	for i, line := range lines {
		lines[i] = detailIndent + strings.ReplaceAll(line, nbsp, " ")
	}

	return lines
}

// cut is prefix and line cut to the detail's width, ending in …→ where it was cut.
func (m Model) cut(prefix, line string) string {
	return ansi.Truncate(prefix+line, m.details.width, "…→")
}

// attachmentLines are attachments, each after prefix as the attachment icon and its caption, an
// image sent to the terminal with its placeholder cells above. A row's own event's attachment also
// shows its number and ends in the o key's hint, which the caption is cut to make room for.
func (m Model) attachmentLines(attachments []timeline.Attachment, prefix string) []string {
	var lines []string
	for _, a := range attachments {
		shown := m.images.shown[a.ID]
		caption := graphics.Caption{
			Filename: a.Filename, Size: a.Size, Width: shown.img.Width, Height: shown.img.Height,
		}
		if shown.state == imageSent {
			for _, cells := range graphics.Cells(shown.id, shown.grid) {
				lines = append(lines, m.fitDetail(prefix+cells))
			}
		}
		line := m.icon(icons.Attachment) + " " + caption.String()
		number, listed := m.attachmentNumbers[a.ID]
		if !listed {
			lines = append(lines, m.fitDetail(prefix+line))
			continue
		}
		if number != "" {
			line = number + " " + line
		}
		hint := "  o export"
		if m.unopened(a) == "" {
			hint = "  o open"
		}
		lines = append(lines, ansi.Truncate(prefix+line, m.details.width-lipgloss.Width(hint), "…")+hint)
	}

	return lines
}

// attachmentIndentWidth is how far in a's lines start: under its event, or under its annotation's
// mark and a space.
func attachmentIndentWidth(a timeline.Attachment) int {
	if a.Owner.AnnotationID != nil {
		return lipgloss.Width(annotationIndent("▌"))
	}

	return lipgloss.Width(detailIndent)
}
