package viewer

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

const (
	// paneFrameCols are the frame's "│" before a pane line and " │" after it.
	paneFrameCols = 3
	// paneFrameRows are the frame's top and bottom edges.
	paneFrameRows = 2
	// paneGap sits between the list and a pane beside it.
	paneGap = " "
)

// split is how the region between the header and the strip or footer is shared: the list's
// width and rows, and the pane's, its frame included. A pane with no rows is not drawn.
type split struct {
	beside              bool
	listWidth, listRows int
	paneWidth, paneRows int
}

// splitFor shares a region of region rows in a window width columns wide: from paneBesideWidth
// the pane takes the right half beside the list, else half the rows under it, at least 3 and
// leaving the list one. Where the pane has no room for its two edges, the list takes it all.
func splitFor(width, region int) split {
	if width >= paneBesideWidth {
		if region < paneFrameRows {
			return split{listWidth: width, listRows: region}
		}
		paneWidth := width / 2
		return split{beside: true, listWidth: width - paneWidth - len(paneGap), listRows: region, paneWidth: paneWidth, paneRows: region}
	}

	paneRows := min(max(region/2, 3), region-1)
	if paneRows < paneFrameRows {
		return split{listWidth: width, listRows: region}
	}

	return split{listWidth: width, listRows: region - paneRows, paneWidth: width, paneRows: paneRows}
}

// innerWidth is the cells a pane line has inside the frame.
func (s split) innerWidth() int { return max(s.paneWidth-paneFrameCols, 0) }

// innerRows is the lines the pane shows inside the frame.
func (s split) innerRows() int { return max(s.paneRows-paneFrameRows, 0) }

// paneEvents are the cursor row's event, then each copy folded into it, in the order the pane
// shows them.
func (m Model) paneEvents() []timeline.Event {
	if len(m.list.rows) == 0 {
		return nil
	}

	row := m.list.rows[m.cursor]
	return append([]timeline.Event{row}, m.list.folded[row.ID]...)
}

// paneLines are the cursor row's event's detail, then each copy folded into it under its
// timeline's ▍name #seq head. They are a copy, since the viewport rewrites its lines in place.
func (m Model) paneLines() []string {
	var lines []string
	for i, e := range m.paneEvents() {
		if i > 0 {
			t := m.timelineIndex[e.TimelineID]
			lines = append(lines, m.fitDetail(detailIndent+m.bar(t)+m.shortNames[t]+" "+seqText(e)))
		}
		lines = append(lines, m.detailLines(e)...)
	}

	return slices.Clone(lines)
}

// paneAttachments are the attachments the pane shows, in the order they show.
func (m Model) paneAttachments() []timeline.Attachment {
	var owned []timeline.Attachment
	for _, e := range m.paneEvents() {
		owned = append(owned, m.eventAttachments(e.ID)...)
	}

	return owned
}

// paneEventID is the id of the event the pane shows, or "" with no rows.
func (m Model) paneEventID() string {
	if len(m.list.rows) == 0 {
		return ""
	}

	return m.list.rows[m.cursor].ID
}

// fillPane sets the pane's lines from the detail cache, back at its top when its event changed.
func (m Model) fillPane() Model {
	m.pane.SetContentLines(m.paneLines())
	if id := m.paneEventID(); id != m.paneEvent {
		m.paneEvent = id
		m.pane.GotoTop()
	}

	return m
}

// scrollPaneTo brings the lines at reports, first to last, into the pane: nothing moves when they
// all show already, they are centred when they fit, and otherwise the first is the top line.
func (m Model) scrollPaneTo(at func(line string) bool) Model {
	var found []int
	for i, l := range m.paneLines() {
		if at(ansi.Strip(l)) {
			found = append(found, i)
		}
	}
	if len(found) == 0 {
		return m
	}
	first, last := found[0], found[len(found)-1]

	top, height := m.pane.YOffset(), m.pane.Height()
	if first >= top && last < top+height {
		return m
	}
	m.pane.SetYOffset(first - max(height-(last-first), 0)/2)

	return m
}

// numberedLine reports whether line, its styling stripped, holds icon right after a number, as a
// numbered link or attachment line does.
func numberedLine(line, icon string) bool {
	before, _, ok := strings.Cut(line, icon)
	fields := strings.Fields(before)
	if !ok || len(fields) == 0 {
		return false
	}
	_, err := strconv.Atoi(fields[len(fields)-1])

	return err == nil
}

// paneFits reports whether the pane shows all its lines at once.
func (m Model) paneFits() bool { return m.pane.TotalLineCount() <= m.pane.Height() }

// paneView is the pane's lines in a rounded frame, the cursor's event's seq and time set into its
// top edge and its counts into its bottom one, with ↓ more while lines remain below.
func (m Model) paneView() string {
	var head, counts []string
	if len(m.list.rows) > 0 {
		e := m.list.rows[m.cursor]
		head = []string{seqText(e) + " · " + startText(timetext.ReadExact(e, m.opts.Location))}
		if n := len(m.annotations[e.ID]); n > 0 {
			counts = append(counts, count(n, "annotation"))
		}
		if n := len(m.links[e.ID]); n > 0 {
			counts = append(counts, count(n, "link"))
		}
		if n := m.attachmentCount(e.ID); n > 0 {
			counts = append(counts, count(n, "file"))
		}
	}

	width := m.split.paneWidth
	lines := []string{paneEdge("╭", head, false, width, "╮")}
	if m.pane.Height() > 0 {
		for line := range strings.SplitSeq(m.pane.View(), "\n") {
			lines = append(lines, "│"+line+" │")
		}
	}

	return strings.Join(append(lines, paneEdge("╰", counts, !m.pane.AtBottom(), width, "╯")), "\n")
}

// attachmentCount is how many attachments the event with id and its annotations hold.
func (m Model) attachmentCount(id string) int {
	n := len(m.attachments[id])
	for _, a := range m.annotations[id] {
		n += len(m.attachments[a.ID])
	}

	return n
}

// paneEdge is a frame edge width cells wide: corner, ─, pieces set off by spaces and " · ", a rule
// and end, with ↓ more last when more. Where the edge is too narrow for them and a rule cell, it
// keeps ↓ more, drops the last pieces, then cuts the first short.
func paneEdge(corner string, pieces []string, more bool, width int, end string) string {
	// The ─ and space before the text, the space after it, and a rule cell.
	room := width - lipgloss.Width(corner+end) - 4
	tail := ""
	if more {
		tail = "↓ more"
		room -= lipgloss.Width(" · " + tail)
	}
	for len(pieces) > 1 && lipgloss.Width(strings.Join(pieces, " · ")) > room {
		pieces = pieces[:len(pieces)-1]
	}
	text := ansi.Truncate(strings.Join(pieces, " · "), max(room, 0), "…")
	switch {
	case more && text != "":
		text += " · " + tail
	case more:
		text = ansi.Truncate(tail, max(width-lipgloss.Width(corner+end)-4, 0), "")
	}
	if text == "" {
		return corner + strings.Repeat("─", max(width-2, 0)) + end
	}

	return corner + "─ " + text + " " + strings.Repeat("─", max(width-lipgloss.Width(corner+end+text)-3, 0)) + end
}
