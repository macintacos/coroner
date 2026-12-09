package viewer

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

// paneOuterWidth is the pane's width, its frame included: half the window beside the list, all of
// it under the list. It reads only the window, so gridFor sizes images before render lays out.
func (m Model) paneOuterWidth() int {
	if m.width >= paneBesideWidth {
		return m.width / 2
	}

	return m.width
}

// paneHeight is the pane's height, its frame included: the whole region beside the list, half of
// it under the list, leaving the list a row.
func (m Model) paneHeight() int {
	region := m.bodyHeight()
	if m.width >= paneBesideWidth {
		return region
	}

	return min(max(region/2, 3), region-1)
}

// paneLines are the cursor row's event's detail, then each copy folded into it under its
// timeline's ▍name #seq head; keep in sync with paneAttachments.
func (m Model) paneLines() []string {
	if len(m.list.rows) == 0 {
		return nil
	}

	e := m.list.rows[m.cursor]
	lines := m.detailLines(e)
	for _, c := range m.list.folded[e.ID] {
		t := m.timelineIndex[c.TimelineID]
		lines = append(lines, m.fitDetail(detailIndent+m.bar(t)+m.shortNames[t]+" "+seqText(c)))
		lines = append(lines, m.detailLines(c)...)
	}

	return lines
}

// paneAttachments are the attachments the pane shows: the cursor row's event's, then each folded
// copy's, in the order they show.
func (m Model) paneAttachments() []timeline.Attachment {
	if len(m.list.rows) == 0 {
		return nil
	}

	row := m.list.rows[m.cursor]
	var owned []timeline.Attachment
	for _, e := range append([]timeline.Event{row}, m.list.folded[row.ID]...) {
		owned = append(owned, m.eventAttachments(e.ID)...)
	}

	return owned
}

// paneFits reports whether the pane shows all its lines at once.
func (m Model) paneFits() bool { return m.pane.TotalLineCount() <= m.pane.Height() }

// paneView is the pane's lines in a rounded frame, the cursor's event's seq and time set into its
// top edge and its counts into its bottom one, with ↓ more while lines remain below.
func (m Model) paneView() string {
	var head, counts []string
	if len(m.list.rows) > 0 {
		e := m.list.rows[m.cursor]
		r := timetext.ReadExact(e, m.opts.Location)
		start := partText(r.Start, "")
		if r.Approximate {
			start = "~" + start
		}
		head = []string{seqText(e) + " · " + start}
		for _, c := range []struct {
			n    int
			noun string
		}{{len(m.annotations[e.ID]), "annotation"}, {len(m.links[e.ID]), "link"}, {len(m.eventAttachments(e.ID)), "file"}} {
			if c.n > 0 {
				counts = append(counts, count(c.n, c.noun))
			}
		}
	}
	if m.pane.YOffset()+m.pane.Height() < m.pane.TotalLineCount() {
		counts = append(counts, "↓ more")
	}

	inner := m.paneWidth - 3
	lines := []string{paneEdge("╭", head, m.paneWidth, "╮")}
	if m.pane.Height() > 0 {
		for line := range strings.SplitSeq(m.pane.View(), "\n") {
			lines = append(lines, "│"+pad(ansi.Truncate(line, inner, ""), inner)+" │")
		}
	}

	return strings.Join(append(lines, paneEdge("╰", counts, m.paneWidth, "╯")), "\n")
}

// paneEdge is a frame edge width cells wide: corner, ─, pieces set off by spaces and " · ", a rule
// and end. Where the edge is too narrow for them and a rule cell, it drops the last pieces, then
// cuts the first short.
func paneEdge(corner string, pieces []string, width int, end string) string {
	// The ─ and space before the pieces, the space after them, and a rule cell.
	room := width - lipgloss.Width(corner+end) - 4
	for len(pieces) > 1 && lipgloss.Width(strings.Join(pieces, " · ")) > room {
		pieces = pieces[:len(pieces)-1]
	}
	text := ansi.Truncate(strings.Join(pieces, " · "), max(room, 0), "…")
	if text == "" {
		return corner + strings.Repeat("─", max(width-2, 0)) + end
	}

	return corner + "─ " + text + " " + strings.Repeat("─", max(width-lipgloss.Width(corner+end+text)-3, 0)) + end
}
