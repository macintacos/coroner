package viewer

import (
	"slices"
	"strings"
)

// shortNames returns each of names without the longest prefix, ending at a '-' and shorter than
// the name, that another of names starts with. Names whose short forms would match stay whole,
// since without colour only the name tells rows apart.
func shortNames(names []string) []string {
	short := make([]string, len(names))
	for i, name := range names {
		short[i] = shortName(name, slices.Delete(slices.Clone(names), i, i+1))
	}

	// Names are unique, so each pass reverts at least one shortened name until none match.
	for {
		seen := map[string]int{}
		for _, s := range short {
			seen[s]++
		}
		reverted := false
		for i, s := range short {
			if seen[s] > 1 && s != names[i] {
				short[i], reverted = names[i], true
			}
		}
		if !reverted {
			return short
		}
	}
}

// shortName is name without its longest prefix, ending at a '-' and shorter than name, that one of
// others starts with, or name when none does.
func shortName(name string, others []string) string {
	for dash := strings.LastIndexByte(name[:len(name)-1], '-'); dash >= 0; dash = strings.LastIndexByte(name[:dash], '-') {
		prefix := name[:dash+1]
		if slices.ContainsFunc(others, func(o string) bool { return strings.HasPrefix(o, prefix) }) {
			return name[dash+1:]
		}
	}

	return name
}
