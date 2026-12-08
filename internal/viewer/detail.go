package viewer

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/macintacos/coroner/internal/graphics"
	"github.com/macintacos/coroner/internal/timeline"
)

// expandedIndent is where an expanded event's attachments and annotations start.
const expandedIndent = indent + "    "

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
