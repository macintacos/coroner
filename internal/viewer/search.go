package viewer

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/timeline"
)

// search is the newest search: what was searched for, and the indexes in the list's rows of the
// rows whose events' text, or an annotation's body, holds it, in list order.
type search struct {
	query   string
	matches []int
	// matched holds each matched row's event and each event whose text or annotation holds the
	// query, by id, for rows and detail lines to look up while rendering.
	matched map[string]bool
}

// matchMark sits in the gutter's second cell of a matched row and of each detail line the query
// shows on.
const matchMark = "◆"

// find returns the search for query over list's rows, their folded copies and the annotations of
// both by event id. A row matches when its event or a copy folded into it does; matched holds the
// row's event and each matching event.
func find(query string, list listing, annotations map[string][]timeline.Annotation) search {
	s := search{query: query, matched: map[string]bool{}}
	holds := func(e timeline.Event) bool {
		return containsASCIIFold(e.Text, query) || annotated(annotations[e.ID], query)
	}
	for i, row := range list.rows {
		found := holds(row)
		for _, c := range list.folded[row.ID] {
			if holds(c) {
				s.matched[c.ID], found = true, true
			}
		}
		if found {
			s.matches = append(s.matches, i)
			s.matched[row.ID] = true
		}
	}

	return s
}

// highlight draws style over each place query, which is never empty, shows in line, ASCII
// letters folded; line's own styles are kept outside those places.
func highlight(line, query string, style lipgloss.Style) string {
	plain := ansi.Strip(line)
	folded, q := asciiLower(plain), asciiLower(query)
	var ranges []lipgloss.Range
	for at := 0; ; {
		i := strings.Index(folded[at:], q)
		if i < 0 {
			break
		}
		start := at + i
		ranges = append(ranges, lipgloss.NewRange(ansi.StringWidth(plain[:start]), ansi.StringWidth(plain[:start+len(q)]), style))
		at = start + len(q)
	}

	return lipgloss.StyleRanges(line, ranges...)
}

// marked is lines with the query underlined wherever it shows, and matchMark in the second
// cell of each line it shows on; a new slice, since lines may share the detail cache's.
func (m Model) marked(lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = line
		// Every detail line starts with expandedIndent's plain spaces: the mark replaces the
		// second, and goes in before highlight, which could open an SGR there that this byte
		// slicing would cut.
		if containsASCIIFold(ansi.Strip(line), m.search.query) {
			out[i] = highlight(line[:1]+matchMark+line[2:], m.search.query, m.styles.plain.match)
		}
	}

	return out
}

// showMatch scrolls the list, when the cursor event's first marked detail line is outside it,
// so that line sits mid-list.
func (m Model) showMatch() Model {
	b := m.blocks[m.cursor]
	at := slices.IndexFunc(m.lines[b.row+1:b.bottom+1], func(l string) bool {
		return strings.HasPrefix(ansi.Strip(l), " "+matchMark)
	})
	if at < 0 {
		return m
	}

	line, top := b.row+1+at, m.body.YOffset()
	if line >= top && line < top+m.body.Height() {
		return m
	}
	m.body.SetYOffset(line - m.body.Height()/2)

	return m.scroll()
}

// annotated reports whether one of annotations' bodies holds query.
func annotated(annotations []timeline.Annotation, query string) bool {
	return slices.ContainsFunc(annotations, func(a timeline.Annotation) bool { return containsASCIIFold(a.Body, query) })
}

// containsASCIIFold reports whether s holds substr with ASCII letters folded, as the text
// filter's SQLite lower() folds them.
func containsASCIIFold(s, substr string) bool {
	return strings.Contains(asciiLower(s), asciiLower(substr))
}

// asciiLower is s with A–Z made a–z, byte by byte, so an offset into it is an offset into s.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}

	return string(b)
}

// after is the position in matches of the first match after event i, and false; or of the
// first match, and true, when none is after it and the search wraps.
func (s search) after(i int) (int, bool) {
	pos, _ := slices.BinarySearch(s.matches, i+1)
	if pos == len(s.matches) {
		return 0, true
	}

	return pos, false
}

// before is the position of the last match before event i, and false; or of the last match,
// and true, when none is before it and the search wraps.
func (s search) before(i int) (int, bool) {
	pos, _ := slices.BinarySearch(s.matches, i)
	if pos == 0 {
		return len(s.matches) - 1, true
	}

	return pos - 1, false
}

// open reports whether a search is in force.
func (s search) open() bool { return s.query != "" }

// endSearch is m with no search in force.
func (m Model) endSearch() Model {
	m.search = search{}
	return m.render()
}

// noMatch is what enter, n or N says when there is nothing to land on.
func (s search) noMatch() statusMessage {
	if !s.open() {
		return statusMessage{text: "press / to search"}
	}

	return statusMessage{text: fmt.Sprintf("no match for %q", s.query)}
}

// searchFor searches for value, clearing the search when it is blank, and lands on the first
// match at or after the cursor.
func (m Model) searchFor(value string) (Model, tea.Cmd) {
	if strings.TrimSpace(value) == "" {
		return m.endSearch(), nil
	}

	m.search = find(value, m.list, m.annotations)
	m = m.render()
	if len(m.search.matches) == 0 {
		return m.say(m.search.noMatch()), nil
	}

	pos, wrapped := m.search.after(m.cursor - 1)

	return m.landOnMatch(pos, wrapNote(wrapped, "first"))
}

// nextMatch lands on the first match after the cursor, wrapping to the first, or says why it cannot.
func (m Model) nextMatch() (Model, tea.Cmd) {
	if len(m.search.matches) == 0 {
		return m.say(m.search.noMatch()), nil
	}

	pos, wrapped := m.search.after(m.cursor)

	return m.landOnMatch(pos, wrapNote(wrapped, "first"))
}

// previousMatch lands on the last match before the cursor, wrapping to the last, or says why it
// cannot.
func (m Model) previousMatch() (Model, tea.Cmd) {
	if len(m.search.matches) == 0 {
		return m.say(m.search.noMatch()), nil
	}

	pos, wrapped := m.search.before(m.cursor)

	return m.landOnMatch(pos, wrapNote(wrapped, "last"))
}

func wrapNote(wrapped bool, end string) string {
	if !wrapped {
		return ""
	}

	return ", wrapped to the " + end
}

// landOnMatch lands on the match at pos, a position in search.matches, opening its row when an
// annotation of its event holds the query or a copy folded into it matches, since neither shows
// on the row itself; says which match it is, scrolls its first marked detail line into view, and
// starts reading its images.
func (m Model) landOnMatch(pos int, note string) (Model, tea.Cmd) {
	i := m.search.matches[pos]
	id := m.list.rows[i].ID
	hidden := annotated(m.annotations[id], m.search.query) ||
		slices.ContainsFunc(m.list.folded[id], func(c timeline.Event) bool { return m.search.matched[c.ID] })
	if !m.expanded[id] && hidden {
		m.expanded[id] = true
		m = m.render()
	}
	m = m.landOn(i)
	m = m.say(statusMessage{text: fmt.Sprintf("match %d of %d%s", pos+1, len(m.search.matches), note)})

	return m.showMatch().readImages()
}
