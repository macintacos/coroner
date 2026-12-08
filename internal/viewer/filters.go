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
// that comma; at f, the sources then the tags, whole; nil at any other prompt.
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
			if !slices.Contains(both, name) {
				both = append(both, name)
			}
		}
		return both
	case noPrompt, jumpPrompt, linkPrompt, searchPrompt:
		return nil
	}

	head := listHead(value)
	listed := splitNames(head)
	var offered []string
	for _, name := range names {
		if !slices.Contains(listed, name) {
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

	return value[:comma+1] + strings.Repeat(" ", len(value[comma+1:])-len(strings.TrimLeft(value[comma+1:], " ")))
}

// matchesRow is the line under an open filter prompt: tab, then up to shownMatches matches in a
// window as wide as fits around the one tab takes, marked ›, ending in … while more lie past it,
// then the prompt's keys, or esc close alone where they don't fit; only the keys when nothing
// but what is typed matches. With nothing typed, textinput matches nothing, so the row lists as
// many names as fit before the keys, without tab. Each match shows only the name after the
// value's last comma.
func (m Model) matchesRow() string {
	const keys = "enter apply • esc close"
	value := m.input.Value()
	if value == "" {
		return m.namesRow(m.input.AvailableSuggestions(), keys)
	}

	shown, current := withoutTyped(m.input.MatchedSuggestions(), m.input.CurrentSuggestionIndex(), value)
	if len(shown) == 0 {
		return keys
	}

	current = min(max(current, 0), len(shown)-1)
	head := len(listHead(value))
	labels := make([]string, len(shown))
	for i, s := range shown {
		labels[i] = s[min(head, len(s)):]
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

	return matches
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

// filter loads match, unless a source or tag in it can't be one: then it says so, offering the
// timeline's name for it or for the grammar's repair of it, and loads nothing.
func (m Model) filter(match Match) (Model, tea.Cmd) {
	checks := []struct {
		p        prompt
		typed    []string
		names    []string
		noun     string
		validate func(string) error
		suggest  func(string) string
	}{
		{sourcePrompt, match.Sources, m.snapshot.Sources, "source", timeline.ValidateSourceName, timeline.SuggestSourceName},
		{tagPrompt, match.Tags, m.snapshot.Tags, "tag", timeline.ValidateTag, timeline.SuggestTag},
	}
	for _, c := range checks {
		for _, typed := range c.typed {
			if c.validate(typed) != nil {
				name := cmp.Or(meant(c.names, typed), meant(c.names, c.suggest(typed)))
				return m.say(offering(fmt.Sprintf("%q isn't a valid %s", typed, c.noun), match, c.p, typed, name, true)), nil
			}
		}
	}

	return m.load(match)
}

// offerMeant offers, as a notice, match with its first source or tag the snapshot's events don't
// carry replaced by the name meant finds for it, when it finds one.
func (m Model) offerMeant(match Match) Model {
	for _, typed := range match.Sources {
		if name := meant(m.snapshot.Sources, typed); !slices.Contains(m.snapshot.Sources, typed) && name != "" {
			return m.say(offering(fmt.Sprintf("no event is from %q", typed), match, sourcePrompt, typed, name, false))
		}
	}
	for _, typed := range match.Tags {
		if name := meant(m.snapshot.Tags, typed); !slices.Contains(m.snapshot.Tags, typed) && name != "" {
			return m.say(offering(fmt.Sprintf("no event is tagged %q", typed), match, tagPrompt, typed, name, false))
		}
	}

	return m
}

// offering is the message saying why, offering match with typed replaced by name at p, or
// offering nothing when name is "".
func offering(why string, match Match, p prompt, typed, name string, failed bool) statusMessage {
	if name == "" {
		return statusMessage{text: why, failed: failed}
	}

	offer := match.replacing(p, typed, name)
	return statusMessage{text: why + " · tab → " + name, failed: failed, offer: &offer}
}

// replacing is a copy of m with the source (sourcePrompt) or tag (tagPrompt) typed replaced by
// name, the rest of the filter as it was.
func (m Match) replacing(p prompt, typed, name string) Match {
	swap := func(names []string) []string {
		i := slices.Index(names, typed)
		switch {
		case i < 0:
			return names
		case slices.Contains(names, name):
			return slices.Delete(slices.Clone(names), i, i+1)
		}
		names = slices.Clone(names)
		names[i] = name
		return names
	}
	if p == sourcePrompt {
		m.Sources = swap(m.Sources)
	} else {
		m.Tags = swap(m.Tags)
	}

	return m
}

// withoutTyped leaves out of matches the one equal to value, keeping current on its match.
func withoutTyped(matches []string, current int, value string) ([]string, int) {
	i := slices.Index(matches, value)
	if i < 0 {
		return matches, current
	}
	if i < current {
		current--
	}

	return slices.Delete(slices.Clone(matches), i, i+1), current
}
