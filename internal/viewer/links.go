package viewer

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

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

// followCursor follows the cursor event's link, or, when it has several, expands it and asks which.
func (m Model) followCursor() (tea.Model, tea.Cmd) {
	if len(m.snapshot.Events) == 0 {
		return m, nil
	}

	views := m.linksOf(m.snapshot.Events[m.cursor].ID)
	switch len(views) {
	case 0:
		return m.say(statusMessage{text: "No links on this event."}), nil
	case 1:
		return m.follow(views[0])
	}

	m.expanded[m.snapshot.Events[m.cursor].ID] = true
	return m.render().openPrompt(linkPrompt, "")
}

// followNumber follows the cursor event's link numbered value in its detail.
func (m Model) followNumber(value string) (tea.Model, tea.Cmd) {
	if value == "" || len(m.snapshot.Events) == 0 {
		return m, nil
	}

	views := m.linksOf(m.snapshot.Events[m.cursor].ID)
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
		target := v.far.TimelineName + "#" + strconv.FormatInt(v.far.Seq, 10)
		return m.say(statusMessage{text: target + " isn't open here. To see it too, run: " + m.openCommand(v.far.TimelineName)}), nil
	}

	i := m.eventIndex(v.far.EventID)
	if i < 0 {
		_, target := m.linkLabel(v)
		return m.say(statusMessage{text: target + " is hidden by the filter."}), nil
	}

	m.back = append(slices.Clip(m.back), m.snapshot.Events[m.cursor].ID)
	m.expanded[v.far.EventID] = true
	return m.render().moveTo(i).readImages()
}

// goBack returns the cursor to the event l last left.
func (m Model) goBack() Model {
	if len(m.back) == 0 {
		return m
	}

	id := m.back[len(m.back)-1]
	m.back = m.back[:len(m.back)-1]
	i := m.eventIndex(id)
	if i < 0 {
		return m.say(statusMessage{text: "The event l left isn't shown now."})
	}

	// From below, scroll would keep an event taller than the list at its bottom, hiding its row.
	m = m.moveTo(i)
	m.body.SetYOffset(m.blocks[i].top)
	return m.scroll()
}

// eventIndex is where the event with id is in the snapshot's events, or -1.
func (m Model) eventIndex(id string) int {
	return slices.IndexFunc(m.snapshot.Events, func(e timeline.Event) bool { return e.ID == id })
}

// openCommand is the command that opens the open timelines and the one named name.
func (m Model) openCommand(name string) string {
	// The timeline name grammar holds no ', so single quotes make each a whole POSIX quote.
	var b strings.Builder
	b.WriteString("coroner timeline view")
	for _, t := range m.snapshot.Timelines {
		b.WriteString(" -t '" + t.Name + "'")
	}
	b.WriteString(" -t '" + name + "'")

	return b.String()
}
