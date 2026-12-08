package viewer

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// overviewLines are what i shows: each timeline with its title, refs and annotations on the whole
// timeline, then the tags and the sources of every event with their counts.
func (m Model) overviewLines() []string {
	lines := []string{"Overview", ""}
	for i := range m.snapshot.Timelines {
		lines = append(lines, m.timelineBlock(i)...)
		lines = append(lines, "")
	}

	tagCounts, sourceCounts := map[string]int{}, map[string]int{}
	for _, e := range m.snapshot.allEvents() {
		for _, t := range e.Tags {
			tagCounts[t]++
		}
		if e.Source != nil {
			sourceCounts[*e.Source]++
		}
	}
	lines = append(lines, m.countsBlock("Tags", "No tags.", tagItems(slices.Sorted(maps.Keys(tagCounts))), tagCounts)...)
	lines = append(lines, "")

	return append(lines, m.countsBlock("Sources", "No sources.", slices.Sorted(maps.Keys(sourceCounts)), sourceCounts)...)
}

// timelineBlock is timeline i's head, its legend item with several timelines open or else its short
// name, then its title, its refs, then its annotations on the whole timeline as the detail shows
// them.
func (m Model) timelineBlock(i int) []string {
	t := m.snapshot.Timelines[i]
	head := indent + m.shortNames[i] + "  "
	if len(m.snapshot.Timelines) > 1 {
		head = indent + m.legendItem(i, m.shortNames[i], strconv.Itoa(m.eventCounts[i])) + "  "
	}
	title := oneLine(t.Title)
	first, _, _ := strings.Cut(ansi.Wrap(title, max(m.width-lipgloss.Width(head), 1), ""), "\n")
	lines := []string{head + first}
	if rest := strings.TrimSpace(strings.TrimPrefix(title, first)); rest != "" {
		lines = append(lines, m.wrapped(expandedIndent, rest, lipgloss.NewStyle())...)
	}

	refs := make([]string, len(t.Refs))
	for j, r := range t.Refs {
		refs[j] = oneLine(r)
	}
	lines = append(lines, m.packed(refs, " · ")...)

	return append(lines, m.annotationLines(m.timelineAnnotations[t.ID])...)
}

// countsBlock is heading, then each of names with its count, packed two spaces apart, or empty
// when there are no names.
func (m Model) countsBlock(heading, empty string, names []string, counts map[string]int) []string {
	if len(names) == 0 {
		return []string{indent + heading, expandedIndent + empty}
	}
	items := make([]string, len(names))
	for i, name := range names {
		items[i] = name + " " + strconv.Itoa(counts[name])
	}

	return append([]string{indent + heading}, m.packed(items, "  ")...)
}
