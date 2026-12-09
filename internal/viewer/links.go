package viewer

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/macintacos/coroner/internal/icons"
	"github.com/macintacos/coroner/internal/timeline"
)

// linkView is a link as the event at one of its ends reads it: outgoing from that end or not, and
// the other end, far.
type linkView struct {
	kind     timeline.LinkKind
	outgoing bool
	far      timeline.LinkEnd
}

// relationGlyph is the mark a link of kind shows from its from end when outgoing, otherwise from
// its to end, or "" for an unknown kind.
func relationGlyph(kind timeline.LinkKind, outgoing bool) string {
	switch kind {
	case timeline.LinkSameAs:
		return "≡"
	case timeline.LinkLedTo:
		if outgoing {
			return "⇢"
		}
		return "⇠"
	case timeline.LinkCopiedFrom:
		if outgoing {
			return "⇠"
		}
		return "⇢"
	}

	return ""
}

// relation is how a link of kind reads from its from end when outgoing, otherwise from its to end:
// its glyph and its words.
func relation(kind timeline.LinkKind, outgoing bool) string {
	words := string(kind)
	switch kind {
	case timeline.LinkSameAs:
		words = "same as"
	case timeline.LinkLedTo:
		words = "led from"
		if outgoing {
			words = "led to"
		}
	case timeline.LinkCopiedFrom:
		words = "copied to"
		if outgoing {
			words = "copied from"
		}
	}
	if glyph := relationGlyph(kind, outgoing); glyph != "" {
		return glyph + " " + words
	}

	return words
}

// linkLabel is v's relation and its target, the far timeline's short name and #seq. The detail and
// the hidden-by-filter status line name a link through it.
func (m Model) linkLabel(v linkView) (string, string) {
	return relation(v.kind, v.outgoing), m.farName(v.far) + seqRef(v.far.Seq)
}

// copyTexts name e's copies on its row: on a folded row ≡ and each folded copy's timeline, and on a
// copy alone on its row each of its links to its own copies, as the detail names them.
func (m Model) copyTexts(e timeline.Event) []string {
	var texts []string
	for _, o := range m.list.folded[e.ID] {
		texts = append(texts, relationGlyph(timeline.LinkSameAs, true)+" "+m.shortNames[m.timelineIndex[o.TimelineID]])
	}
	if len(texts) > 0 {
		return texts
	}

	set, ok := m.copies.set[e.ID]
	if !ok {
		return nil
	}
	for _, v := range m.links[e.ID] {
		if farSet, ok := m.copies.set[v.far.EventID]; ok && farSet == set && copyKind(v.kind) {
			_, target := m.linkLabel(v)
			texts = append(texts, relationGlyph(v.kind, v.outgoing)+" "+target)
		}
	}

	return texts
}

// farName is far's timeline's short name, among the open timelines when it is not one of them.
func (m Model) farName(far timeline.LinkEnd) string {
	if i, ok := m.timelineIndex[far.TimelineID]; ok {
		return m.shortNames[i]
	}

	open := make([]string, 0, len(m.snapshot.Timelines)+1)
	for _, t := range m.snapshot.Timelines {
		open = append(open, t.Name)
	}
	short := shortNames(append(open, far.TimelineName))

	return short[len(short)-1]
}

// linkLines are e's links, one line each: numbered when e has several, then a pill of the relation
// and the target, padded to the widest of e's, and the far event's text, cut to the window.
func (m Model) linkLines(e timeline.Event) []string {
	views := m.links[e.ID]
	numberWidth := len(strconv.Itoa(len(views)))
	pills := make([]string, len(views))
	room := m.detailWidth()
	if len(views) > 1 {
		room -= numberWidth + 1
	}
	widestPill := 0
	for i, v := range views {
		relation, target := m.linkLabel(v)
		pills[i] = m.pill(icons.Link, relation+" "+target, room)
		widestPill = max(widestPill, lipgloss.Width(pills[i]))
	}

	lines := make([]string, 0, len(views))
	for i, v := range views {
		line := expandedIndent
		if len(views) > 1 {
			line += pad(strconv.Itoa(i+1), numberWidth) + " "
		}
		line += pad(pills[i], widestPill) + "  " + oneLine(v.far.Text)
		lines = append(lines, m.fitDetail(line))
	}

	return lines
}

// followCursor follows the cursor event's link, or, when it has several, expands it and asks which.
func (m Model) followCursor() (tea.Model, tea.Cmd) {
	if len(m.list.rows) == 0 {
		return m, nil
	}

	id := m.list.rows[m.cursor].ID
	views := m.links[id]
	switch len(views) {
	case 0:
		return m.say(statusMessage{text: "No links on this event."}), nil
	case 1:
		return m.follow(views[0])
	}

	m.expanded[id] = true
	m, read := m.render().readImages()
	next, focus := m.openPrompt(linkPrompt, "")

	return next, tea.Batch(read, focus)
}

// followNumber follows the cursor event's link numbered value in its detail.
func (m Model) followNumber(value string) (Model, tea.Cmd) {
	if value == "" || len(m.list.rows) == 0 {
		return m, nil
	}

	views := m.links[m.list.rows[m.cursor].ID]
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > len(views) {
		return m.say(statusMessage{text: "Type a link's number, 1 to " + strconv.Itoa(len(views)) + ".", failed: true}), nil
	}

	return m.follow(views[n-1])
}

// follow moves the cursor to v's far event and expands it, remembering the event it left, or says
// why it cannot.
func (m Model) follow(v linkView) (Model, tea.Cmd) {
	if _, ok := m.timelineIndex[v.far.TimelineID]; !ok {
		target := v.far.TimelineName + seqRef(v.far.Seq)
		return m.say(statusMessage{text: target + " isn't open here. To see it too, run: " + m.openCommand(v.far.TimelineName)}), nil
	}

	i, ok := m.list.row[v.far.EventID]
	if !ok {
		_, target := m.linkLabel(v)
		return m.say(statusMessage{text: target + " is hidden by the filter."}), nil
	}

	if i != m.cursor {
		m.back = append(slices.Clip(m.back), m.list.rows[m.cursor].ID)
	}
	m.expanded[m.list.rows[i].ID] = true
	return m.render().landOn(i).readImages()
}

// goBack returns the cursor to the event l last left.
func (m Model) goBack() Model {
	if len(m.back) == 0 {
		return m
	}

	id := m.back[len(m.back)-1]
	m.back = m.back[:len(m.back)-1]
	i, ok := m.list.row[id]
	if !ok {
		return m.say(statusMessage{text: "The event l left isn't shown now."})
	}

	return m.landOn(i)
}

// landOn moves the cursor to row i: from below, scroll would keep a row taller than the list at
// its bottom, hiding its first line.
func (m Model) landOn(i int) Model {
	m = m.moveTo(i)
	if top := m.blocks[m.cursor].top; m.body.YOffset() > top {
		m.body.SetYOffset(top)
	}

	return m.scroll()
}

// openCommand is the command that opens the open timelines and the one named name.
func (m Model) openCommand(name string) string {
	var b strings.Builder
	b.WriteString("coroner timeline view")
	for _, t := range m.snapshot.Timelines {
		b.WriteString(" -t " + shellQuote(t.Name))
	}
	b.WriteString(" -t " + shellQuote(name))

	return b.String()
}

// shellQuote is s as one single-quoted POSIX word.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
