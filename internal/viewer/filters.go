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
// window holding the one tab takes, marked ›, then the prompt's keys; only the keys when nothing
// but what is typed matches. Each match shows only the name after the value's last comma, and the
// row is cut whole at the window's width.
func (m Model) matchesRow() string {
	keys := "enter apply • esc close"
	value := m.input.Value()
	shown, current := m.input.AvailableSuggestions(), -1
	if value != "" {
		shown, current = m.input.MatchedSuggestions(), m.input.CurrentSuggestionIndex()
	}
	shown, current = withoutTyped(shown, current, value)
	if len(shown) == 0 {
		return keys
	}

	first := max(0, current-shownMatches+1)
	shown = shown[first:min(first+shownMatches, len(shown))]
	head := len(listHead(value))
	row := "tab"
	for i, s := range shown {
		label := s[min(head, len(s)):]
		if first+i == current {
			label = "›" + label
		}
		label = " · " + label
		if i == 0 {
			label = " " + strings.TrimPrefix(label, " · ")
		}
		if lipgloss.Width(row+label) > m.width {
			break
		}
		row += label
	}

	if lipgloss.Width(row+"   ↑/↓ cycle • "+keys) <= m.width {
		row += "   ↑/↓ cycle • " + keys
	}

	return row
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
// timeline's name or the grammar's repair for it, and loads nothing.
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
				name := cmp.Or(meant(c.names, typed), c.suggest(typed))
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
