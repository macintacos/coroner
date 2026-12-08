package viewer_test

import (
	"slices"
	"strconv"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/viewer"
)

// BenchmarkStrip is the per-frame cost of the viewer with the strip shown on a 5,000-event
// timeline: one cursor move and one View, never a rebuilt axis.
func BenchmarkStrip(b *testing.B) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		b.Fatal(err)
	}
	snapshot := burstySnapshot()
	var m tea.Model = viewer.New(viewer.Options{
		Snapshot: snapshot,
		Load:     func(viewer.Match) (viewer.Snapshot, error) { return snapshot, nil },
		Location: zone,
		Now:      time.Now,
	})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	b.ReportAllocs()

	for i := 0; b.Loop(); i++ {
		key := keyPress("j")
		if i%len(snapshot.Events) == len(snapshot.Events)-1 {
			key = keyPress("g")
		}
		m, _ = m.Update(key)
		_ = m.View()
	}
}

// spread deals s's events round-robin into n timelines, bench-1 to bench-n.
func spread(s viewer.Snapshot, n int) viewer.Snapshot {
	s.Timelines = nil
	for i := range n {
		name := "bench-" + strconv.Itoa(i+1)
		s.Timelines = append(s.Timelines, timeline.Timeline{ID: name, Name: name, Title: "Bench"})
	}
	s.Events = slices.Clone(s.Events)
	for i := range s.Events {
		s.Events[i].TimelineID = s.Timelines[i%n].ID
	}

	return s
}

// burstySnapshot is 5,000 events in one timeline: bursts of 50 a minute apart, each followed in
// turn by a 25-minute, a 3-hour and a 2-day silence.
func burstySnapshot() viewer.Snapshot {
	silences := []time.Duration{25 * time.Minute, 3 * time.Hour, 48 * time.Hour}
	at := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	snapshot := viewer.Snapshot{Timelines: []timeline.Timeline{{ID: "bench", Name: "bench", Title: "Bench"}}}
	for i := range 5000 {
		if i > 0 && i%50 == 0 {
			at = at.Add(silences[(i/50-1)%len(silences)])
		}
		snapshot.Events = append(snapshot.Events, timeline.Event{
			ID: "e" + strconv.Itoa(i), Seq: int64(i + 1), OccurredAt: at, Precision: timeline.PrecisionMinute, Text: "Event",
		})
		at = at.Add(time.Minute)
	}

	return snapshot
}
