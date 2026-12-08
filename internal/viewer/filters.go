package viewer

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/macintacos/coroner/internal/timeline"
)

// shownMatches is how many matches the matches row lists at most.
const shownMatches = 5

// suggestions are the values the prompt p offers for value: at s and t, value through its last
// comma and the spaces after it, then each of the timeline's sources or tags not listed before
// that comma; at f, the sources then the tags, whole; nil at any other prompt. Each leaves out
// the name typed, so the row's matches are textinput's.
func suggestions(p prompt, value string, s Snapshot) []string {
	var names []string
	switch p {
	case sourcePrompt:
		names = s.Sources
	case tagPrompt:
		names = s.Tags
	case containsPrompt:
		var both []string
		for _, name := range slices.Concat(s.Sources, s.Tags) {
			if name != value && !slices.Contains(both, name) {
				both = append(both, name)
			}
		}
		return both
	case noPrompt, jumpPrompt, linkPrompt, attachmentPrompt, searchPrompt:
		return nil
	}

	head := listHead(value)
	listed := splitNames(head)
	var offered []string
	for _, name := range names {
		if head+name != value && !slices.Contains(listed, name) {
			offered = append(offered, head+name)
		}
	}

	return offered
}

// listHead is value through its last comma and the spaces after it, "" without a comma.
func listHead(value string) string {
	comma := strings.LastIndex(value, ",")
	if comma < 0 {
		return ""
	}

	return value[:len(value)-len(strings.TrimLeft(value[comma+1:], " "))]
}

// matchesRow is the line under an open filter prompt, shaped as design/patterns.md § Screen
// sets out. With nothing typed textinput matches nothing, so the row lists names, without tab.
// Each match shows only the name after the value's last comma.
func (m Model) matchesRow() string {
	const keys = "enter apply • esc close"
	value := m.input.Value()
	if value == "" {
		return m.namesRow(m.input.AvailableSuggestions(), keys)
	}

	shown, current := m.input.MatchedSuggestions(), m.input.CurrentSuggestionIndex()
	if len(shown) == 0 {
		return keys
	}

	headLen := len(listHead(value))
	labels := make([]string, len(shown))
	for i, s := range shown {
		labels[i] = s[min(headLen, len(s)):]
	}
	labels[current] = "›" + labels[current]
	row := func(first, last int) string {
		r := "tab " + strings.Join(labels[first:last], " · ")
		if first > 0 || last < len(labels) {
			r += " · …"
		}
		return r
	}
	fits := func(first, last int) bool { return lipgloss.Width(row(first, last)) <= m.width }
	first, last := current, current+1
	for first > 0 && last-first < shownMatches && fits(first-1, last) {
		first--
	}
	for last < len(labels) && last-first < shownMatches && fits(first, last+1) {
		last++
	}

	matches := row(first, last)
	for _, tail := range []string{"   ↑/↓ cycle • " + keys, "   esc close"} {
		if lipgloss.Width(matches+tail) <= m.width {
			return matches + tail
		}
	}

	return m.fit(matches)
}

// namesRow is as many of names, joined by ·, as fit before keys, then keys.
func (m Model) namesRow(names []string, keys string) string {
	row := ""
	for _, name := range names {
		next := name
		if row != "" {
			next = row + " · " + name
		}
		if lipgloss.Width(next+"   "+keys) > m.width {
			break
		}
		row = next
	}
	if row == "" {
		return keys
	}

	return row + "   " + keys
}

// meant is the name in names equal to typed ignoring case, else the only one holding typed as a
// whole ":"- or "/"-separated part, ignoring case; "" when none or several do.
func meant(names []string, typed string) string {
	for _, name := range names {
		if strings.EqualFold(name, typed) {
			return name
		}
	}

	found := ""
	for _, name := range names {
		parts := strings.FieldsFunc(name, func(r rune) bool { return r == ':' || r == '/' })
		if !slices.ContainsFunc(parts, func(p string) bool { return strings.EqualFold(p, typed) }) {
			continue
		}
		if found != "" {
			return ""
		}
		found = name
	}

	return found
}

// grammarHint is what a source or tag may hold, said when no name is offered for one that can't
// be one.
const grammarHint = " · use a-z, 0-9 and . _ : / -"

// nameCheck is how one kind of name in a match is checked: its sources or its tags.
type nameCheck struct {
	p                prompt
	typed, carried   []string
	invalid, missing string
	validate         func(string) error
	suggest          func(string) string
}

func (m Model) nameChecks(match Match) [2]nameCheck {
	return [2]nameCheck{
		{sourcePrompt, match.Sources, m.snapshot.Sources, "%q isn't a valid source", "no event is from %q", timeline.ValidateSourceName, timeline.SuggestSourceName},
		{tagPrompt, match.Tags, m.snapshot.Tags, "%q isn't a valid tag", "no event is tagged %q", timeline.ValidateTag, timeline.SuggestTag},
	}
}

// filter loads match, unless a source or tag in it can't be one: then it says so, offering the
// timeline's name for it or for the grammar's repair of it, else stating the grammar, and loads
// nothing.
func (m Model) filter(match Match) (Model, tea.Cmd) {
	for _, c := range m.nameChecks(match) {
		for _, typed := range c.typed {
			if c.validate(typed) != nil {
				msg := statusMessage{text: fmt.Sprintf(c.invalid, typed), failed: true}
				if name := cmp.Or(meant(c.carried, typed), meant(c.carried, c.suggest(typed))); name != "" {
					msg = msg.offering(match.replacing(c.p, typed, name), name)
				} else {
					msg.text += grammarHint
				}
				return m.say(msg), nil
			}
		}
	}

	return m.load(match)
}

// offerMeant says, as a notice, that no event carries the first of match's sources or tags that
// none does and meant finds a name for, offering match with that name in its place.
func (m Model) offerMeant(match Match) Model {
	for _, c := range m.nameChecks(match) {
		for _, typed := range c.typed {
			if name := meant(c.carried, typed); !slices.Contains(c.carried, typed) && name != "" {
				msg := statusMessage{text: fmt.Sprintf(c.missing, typed)}
				return m.say(msg.offering(match.replacing(c.p, typed, name), name))
			}
		}
	}

	return m
}

// offering is s offering offer, which tab loads in place of what s turned down; its text names
// name.
func (s statusMessage) offering(offer Match, name string) statusMessage {
	s.text += " · tab → " + name
	s.offer = &offer
	return s
}

// alone is a copy of m showing only the timeline id, or every timeline when it already shows only
// that one.
func (m Match) alone(id string) Match {
	if slices.Equal(m.Timelines, []string{id}) {
		m.Timelines = nil
		return m
	}
	m.Timelines = []string{id}

	return m
}

// replacing is a copy of m with the source (sourcePrompt) or tag (tagPrompt) typed replaced by
// name, or with typed dropped when name is already listed, so no name shows twice; the rest of
// the filter as it was.
func (m Match) replacing(p prompt, typed, name string) Match {
	swap := func(names []string) []string {
		i := slices.Index(names, typed)
		if slices.Contains(names, name) {
			return slices.Delete(slices.Clone(names), i, i+1)
		}
		names = slices.Clone(names)
		names[i] = name
		return names
	}
	switch p {
	case sourcePrompt:
		m.Sources = swap(m.Sources)
	case tagPrompt:
		m.Tags = swap(m.Tags)
	case noPrompt, containsPrompt, jumpPrompt, linkPrompt, attachmentPrompt, searchPrompt:
	}

	return m
}
