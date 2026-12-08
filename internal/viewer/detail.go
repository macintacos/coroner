package viewer

import (
	"cmp"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/graphics"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

// expandedIndent is where an expanded event's detail starts.
const expandedIndent = indent + "  "

// detailCache holds the wrapped lines of expanded events and of their annotations at one window
// width, by event or annotation id.
type detailCache struct {
	width int
	lines map[string][]string
}

func newDetailCache(width int) *detailCache {
	return &detailCache{width: width, lines: map[string][]string{}}
}

// of returns id's lines, building them with build the first time they are asked for.
func (c *detailCache) of(id string, build func() []string) []string {
	lines, ok := c.lines[id]
	if !ok {
		lines = build()
		c.lines[id] = lines
	}

	return lines
}

// detailLines are expanded e under its row: its text wrapped, its meta line, its tags, each annotation
// with its attachments, then e's own attachments.
func (m Model) detailLines(e timeline.Event) []string {
	lines := slices.Clone(m.details.of(e.ID, func() []string {
		limit := m.width - lipgloss.Width(expandedIndent)
		lines := m.wrapped(expandedIndent, printable(e.Text), lipgloss.NewStyle())
		lines = append(lines, prefixed(expandedIndent, packed(m.metaItems(e), " · ", limit))...)
		return append(lines, prefixed(expandedIndent, packed(tagItems(e.Tags), "  ", limit))...)
	}))
	for _, a := range m.annotations[e.ID] {
		lines = append(lines, m.details.of(a.ID, func() []string { return m.annotationBlock(a) })...)
		lines = append(lines, m.attachmentLines(m.attachments[a.ID], m.annotationPrefix(a))...)
	}

	return append(lines, m.attachmentLines(m.attachments[e.ID], expandedIndent)...)
}

// metaItems are e's source, author, URL, end and length, seq and exact time, each only where e has it.
func (m Model) metaItems(e timeline.Event) []string {
	r := timetext.ReadExact(e, m.opts.Location)
	var items []string
	if e.Source != nil {
		items = append(items, sourceText(e))
	}
	if e.Author != nil {
		items = append(items, "added by "+oneLine(*e.Author))
	}
	if e.URL != nil {
		items = append(items, oneLine(*e.URL))
	}
	if r.End != nil && e.EndedAt != nil {
		end := partText(*r.End, r.End.Date != r.Start.Date)
		items = append(items, "until "+end+" ("+intervalLength(e.EndedAt.Sub(e.OccurredAt))+")")
	}

	start := partText(r.Start, true)
	if r.Approximate {
		start = "~" + start
	}

	return append(items, seqText(e), start)
}

// partText is p's date when withDate, then its clock and zone label, which a day leaves out.
func partText(p timetext.Part, withDate bool) string {
	var parts []string
	if withDate {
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

// annotationBlock is a under its kind · source · author head, evidence marked ▌ and keeping its
// lines, a comment marked │ and wrapped.
func (m Model) annotationBlock(a timeline.Annotation) []string {
	kind, textStyle := "evidence", lipgloss.NewStyle()
	if a.Kind == timeline.AnnotationComment {
		kind, textStyle = "comment", m.styles.comment
	}

	prefix := m.annotationPrefix(a)
	lines := []string{m.fit(prefix + textStyle.Render(annotationHead(kind, a)))}
	if a.Kind == timeline.AnnotationComment {
		lines = append(lines, m.wrapped(prefix, printable(a.Body), textStyle)...)
	} else {
		for line := range strings.SplitSeq(printable(a.Body), "\n") {
			lines = append(lines, m.cut(prefix, line))
		}
	}

	return lines
}

// annotationPrefix starts each of a's lines: the detail's indent, then ▌ for evidence or │ for a comment.
func (m Model) annotationPrefix(a timeline.Annotation) string {
	if a.Kind == timeline.AnnotationComment {
		return expandedIndent + m.styles.comment.Render("│") + " "
	}
	return expandedIndent + m.styles.evidence.Render("▌") + " "
}

// annotationHead is kind, then a's source and author where it has them, · between them.
func annotationHead(kind string, a timeline.Annotation) string {
	parts := []string{kind}
	if a.Source != nil {
		parts = append(parts, *a.Source)
	}
	if a.Author != nil {
		parts = append(parts, oneLine(*a.Author))
	}

	return strings.Join(parts, " · ")
}

// wrapped is text broken between words to fit the window after prefix, each line after prefix in style.
func (m Model) wrapped(prefix, text string, style lipgloss.Style) []string {
	limit := max(m.width-lipgloss.Width(prefix), 1)
	var lines []string
	for line := range strings.SplitSeq(ansi.Wrap(text, limit, ""), "\n") {
		lines = append(lines, prefix+style.Render(line))
	}

	return lines
}

// packed puts items on lines no wider than limit, sep between them, splitting only an item wider than
// limit on its own. A split item ends its line, so its tail never reads as part of the next item.
func packed(items []string, sep string, limit int) []string {
	var lines []string
	split := false
	for _, item := range items {
		last := len(lines) - 1
		if last >= 0 && !split && lipgloss.Width(lines[last]+sep+item) <= limit {
			lines[last] += sep + item
			continue
		}
		parts := strings.Split(ansi.Hardwrap(item, max(limit, 1), true), "\n")
		split = len(parts) > 1
		lines = append(lines, parts...)
	}

	return lines
}

func prefixed(prefix string, lines []string) []string {
	for i, line := range lines {
		lines[i] = prefix + line
	}

	return lines
}

// cut is prefix and line cut to the window's width, ending in …→ where it was cut.
func (m Model) cut(prefix, line string) string {
	return ansi.Truncate(prefix+line, m.width, "…→")
}

// attachmentLines are attachments, each after prefix as ▣ and its caption, an image sent to the
// terminal with its placeholder cells above.
func (m Model) attachmentLines(attachments []timeline.Attachment, prefix string) []string {
	var lines []string
	for _, a := range attachments {
		shown := m.images.shown[a.ID]
		caption := graphics.Caption{
			Filename: a.Filename, Size: a.Size, Width: shown.img.Width, Height: shown.img.Height, Image: graphics.IsImage(a.MIME),
		}
		if shown.state == imageSent {
			for _, cells := range graphics.Cells(shown.id, shown.grid) {
				lines = append(lines, m.fit(prefix+cells))
			}
		}
		lines = append(lines, m.fit(prefix+"▣ "+caption.String()))
	}

	return lines
}

// attachmentIndentWidth is how far in a's lines start: under its event, or under its annotation's
// one-cell mark and a space.
func attachmentIndentWidth(a timeline.Attachment) int {
	width := lipgloss.Width(expandedIndent)
	if a.Owner.AnnotationID != nil {
		width += 2
	}

	return width
}
