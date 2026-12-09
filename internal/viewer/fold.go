package viewer

import (
	"cmp"
	"slices"

	"github.com/macintacos/coroner/internal/timeline"
)

// copies are the sets of copies among the loaded events: events at one instant on different
// timelines that same_as or copied_from links join, directly or through another copy. Each link
// joins two timelines, but a chain through a third can hold two events of one timeline.
type copies struct {
	set     map[string]int     // each copy's set, an index into members, by event id
	members [][]timeline.Event // each set's events, its representative first
}

// findCopies joins loaded's events that links make copies (union-find). A set's members sort
// originals first, then by timeline in timelineIndex order, then by timeline.CompareEvents.
func findCopies(loaded []timeline.Event, links []timeline.LinkEnds, timelineIndex map[string]int) copies {
	byID := make(map[string]int, len(loaded))
	for i, e := range loaded {
		byID[e.ID] = i
	}

	parent := map[string]string{}
	var root func(id string) string
	root = func(id string) string {
		p, ok := parent[id]
		if !ok || p == id {
			return id
		}
		parent[id] = root(p)
		return parent[id]
	}
	copied := map[string]bool{}
	for _, l := range links {
		fromAt, okFrom := byID[l.Link.FromEventID]
		toAt, okTo := byID[l.Link.ToEventID]
		if !okFrom || !okTo {
			continue
		}
		from, to := &loaded[fromAt], &loaded[toAt]
		if !copyKind(l.Link.Kind) || !from.OccurredAt.Equal(to.OccurredAt) || from.TimelineID == to.TimelineID {
			continue
		}
		fromRoot, toRoot := root(from.ID), root(to.ID)
		parent[fromRoot], parent[toRoot] = toRoot, toRoot
		if l.Link.Kind == timeline.LinkCopiedFrom {
			copied[from.ID] = true
		}
	}

	c := copies{set: map[string]int{}}
	setByRoot := map[string]int{}
	for _, e := range loaded {
		if _, ok := parent[e.ID]; !ok {
			continue
		}
		r := root(e.ID)
		s, ok := setByRoot[r]
		if !ok {
			s = len(c.members)
			setByRoot[r] = s
			c.members = append(c.members, nil)
		}
		c.set[e.ID] = s
		c.members[s] = append(c.members[s], e)
	}
	for _, members := range c.members {
		slices.SortFunc(members, func(a, b timeline.Event) int {
			return cmp.Or(
				compareBool(copied[a.ID], copied[b.ID]),
				cmp.Compare(timelineIndex[a.TimelineID], timelineIndex[b.TimelineID]),
				timeline.CompareEvents(a, b),
			)
		})
	}

	return c
}

func copyKind(k timeline.LinkKind) bool {
	return k == timeline.LinkSameAs || k == timeline.LinkCopiedFrom
}

// compareBool orders false before true.
func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}

	return -1
}

// listing is the event list's rows: the events it draws, where every listed event shows, and the
// copies folded into each row besides its own event.
type listing struct {
	rows   []timeline.Event
	row    map[string]int              // by event id; a folded copy maps to its set's row
	folded map[string][]timeline.Event // by the row event's id, in members order
}

// unfolded lists every event on its own row.
func unfolded(events []timeline.Event) listing {
	l := listing{rows: events, row: make(map[string]int, len(events))}
	for i, e := range events {
		l.row[e.ID] = i
	}

	return l
}

// fold lists events with each set's listed copies folded into the row of its first listed member,
// which keeps its own place, so the rows stay in timeline.CompareEvents order.
func (c copies) fold(events []timeline.Event) listing {
	if len(c.members) == 0 {
		return unfolded(events)
	}

	listed := make(map[string]bool, len(c.set))
	for _, e := range events {
		if _, ok := c.set[e.ID]; ok {
			listed[e.ID] = true
		}
	}
	leadID := make([]string, len(c.members))
	for s, members := range c.members {
		if i := slices.IndexFunc(members, func(e timeline.Event) bool { return listed[e.ID] }); i >= 0 {
			leadID[s] = members[i].ID
		}
	}

	l := listing{rows: make([]timeline.Event, 0, len(events)), row: make(map[string]int, len(events)), folded: map[string][]timeline.Event{}}
	for _, e := range events {
		if s, ok := c.set[e.ID]; ok && leadID[s] != e.ID {
			continue
		}
		l.row[e.ID] = len(l.rows)
		l.rows = append(l.rows, e)
	}
	for s, members := range c.members {
		for _, e := range members {
			if listed[e.ID] && e.ID != leadID[s] {
				l.row[e.ID] = l.row[leadID[s]]
				l.folded[leadID[s]] = append(l.folded[leadID[s]], e)
			}
		}
	}

	return l
}
