package viewer

import (
	"strconv"

	"github.com/macintacos/coroner/internal/timeline"
)

// relationWidth is the cells the widest relation, ⇠ copied from, takes.
const relationWidth = 13

// linkView is a link as the event at one of its ends reads it: how it relates to the other end, far.
type linkView struct {
	relation string
	far      timeline.LinkEnd
}

// linksOf are the links of the event with id, oldest first, each read from that event's end.
func (m Model) linksOf(id string) []linkView {
	var views []linkView
	for _, l := range m.links[id] {
		outgoing := l.Link.FromEventID == id
		far := l.From
		if outgoing {
			far = l.To
		}
		views = append(views, linkView{relation: relation(l.Link.Kind, outgoing), far: far})
	}

	return views
}

// relation is how a link of kind reads from its from end when outgoing, otherwise from its to end.
func relation(kind timeline.LinkKind, outgoing bool) string {
	switch {
	case kind == timeline.LinkSameAs:
		return "≡ same as"
	case kind == timeline.LinkLedTo && outgoing:
		return "⇢ led to"
	case kind == timeline.LinkLedTo:
		return "⇠ led from"
	case outgoing:
		return "⇠ copied from"
	}

	return "⇢ copied to"
}

// linkLabel is v's relation and its target, the far timeline's short name and #seq. The detail, the
// status line and the row marks of folded copies all name a link through it.
func (m Model) linkLabel(v linkView) (string, string) {
	name := v.far.TimelineName
	if i, ok := m.timelineIndex[v.far.TimelineID]; ok {
		name = m.shortNames[i]
	} else {
		open := make([]string, 0, len(m.snapshot.Timelines)+1)
		for _, t := range m.snapshot.Timelines {
			open = append(open, t.Name)
		}
		short := shortNames(append(open, name))
		name = short[len(short)-1]
	}

	return v.relation, name + "#" + strconv.FormatInt(v.far.Seq, 10)
}

// linkLines are e's links, one line each: numbered when e has several, then the relation, the
// target and the far event's text, cut to the window.
func (m Model) linkLines(e timeline.Event) []string {
	views := m.linksOf(e.ID)
	numberWidth := len(strconv.Itoa(len(views)))
	lines := make([]string, 0, len(views))
	for i, v := range views {
		line := expandedIndent
		if len(views) > 1 {
			line += pad(strconv.Itoa(i+1), numberWidth) + " "
		}
		relation, target := m.linkLabel(v)
		line += pad(relation, relationWidth) + " " + target + "  " + oneLine(v.far.Text)
		lines = append(lines, m.fit(line))
	}

	return lines
}
