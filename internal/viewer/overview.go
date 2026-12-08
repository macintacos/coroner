package viewer

import (
	"maps"
	"slices"
	"strconv"

	"charm.land/lipgloss/v2"
)

// overviewLines are what i shows: each timeline with its title, refs and timeline-wide
// annotations, then the tags and the sources of every event with their counts.
func (m Model) overviewLines() []string {
	lines := []string{"Overview", ""}
	for i := range m.snapshot.Timelines {
		lines = append(lines, m.timelineBlock(i)...)
		lines = append(lines, "")
	}

	var tags, sources []string
	for _, e := range m.snapshot.measured() {
		tags = append(tags, e.Tags...)
		if e.Source != nil {
			sources = append(sources, *e.Source)
		}
	}
	lines = append(lines, m.countsBlock("Tags", tagItems(slices.Sorted(maps.Keys(counted(tags)))), counted(tags))...)
	lines = append(lines, "")

	return append(lines, m.countsBlock("Sources", slices.Sorted(maps.Keys(counted(sources))), counted(sources))...)
}

// timelineBlock is timeline i's short name and title, its refs, then its timeline-wide annotations
// as the detail shows annotations.
func (m Model) timelineBlock(i int) []string {
	t := m.snapshot.Timelines[i]
	name := indent + m.shortNames[i] + "  "
	lines := m.wrapped(name, oneLine(t.Title), lipgloss.NewStyle())
	for j := 1; j < len(lines); j++ {
		lines[j] = expandedIndent + lines[j][len(name):]
	}

	refs := make([]string, len(t.Refs))
	for j, r := range t.Refs {
		refs[j] = oneLine(r)
	}
	lines = append(lines, m.packed(refs, " · ")...)

	for _, a := range m.timelineAnnotations[t.ID] {
		lines = append(lines, m.details.of(a.ID, func() []string { return m.annotationBlock(a) })...)
		lines = append(lines, m.attachmentLines(m.attachments[a.ID], m.annotationPrefix(a))...)
	}

	return lines
}

// countsBlock is heading, then each of names with its count, packed two spaces apart.
func (m Model) countsBlock(heading string, names []string, counts map[string]int) []string {
	items := make([]string, len(names))
	for i, n := range names {
		items[i] = n + " " + strconv.Itoa(counts[n])
	}

	return append([]string{indent + heading}, m.packed(items, "  ")...)
}

func counted(names []string) map[string]int {
	counts := map[string]int{}
	for _, n := range names {
		counts[n]++
	}

	return counts
}
