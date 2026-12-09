package viewer_test

import (
	"strconv"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/viewer"
)

// benchSnapshot is one timeline of 5,000 events a minute apart, with a source on every 10th, an
// interval on every 25th, an approximate time on every 50th, a cause:root tag on every 40th and an
// evidence annotation on every 20th.
func benchSnapshot() viewer.Snapshot {
	const timelineID = "0199a1b2-0000-7000-8000-0000000000d0"
	source := "db-ledger-2/postgres"
	start := utc(11, 3, 0, 0)
	s := viewer.Snapshot{Timelines: []timeline.Timeline{{ID: timelineID, Name: "bench", Title: "Bench"}}}
	for seq := 1; seq <= 5000; seq++ {
		id := "bench-" + strconv.Itoa(seq)
		at := start.Add(time.Duration(seq) * time.Minute)
		e := timeline.Event{
			ID: id, TimelineID: timelineID, Seq: int64(seq), OccurredAt: at, Precision: timeline.PrecisionMinute,
			Approximate: seq%50 == 0, Text: "Event " + strconv.Itoa(seq) + " on the checkout path",
		}
		if seq%10 == 0 {
			e.Source = &source
		}
		if seq%25 == 0 {
			end := at.Add(30 * time.Second)
			e.EndedAt = &end
		}
		if seq%40 == 0 {
			e.Tags = []string{"cause:root"}
		}
		s.Events = append(s.Events, e)
		if seq%20 == 0 {
			s.Annotations = append(s.Annotations, timeline.Annotation{
				ID: id + "e", EventID: &id, Kind: timeline.AnnotationEvidence, Body: "seen",
			})
		}
	}
	return s
}

// BenchmarkView lays out and draws a 5,000-event timeline as a resize does. Run it alone with
// `go test -run '^$' -bench View ./internal/viewer`.
func BenchmarkView(b *testing.B) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		b.Fatal(err)
	}
	var m tea.Model = viewer.New(viewer.Options{
		Snapshot:  benchSnapshot(),
		Load:      func(viewer.Match) (viewer.Snapshot, error) { return viewer.Snapshot{}, nil },
		Location:  loc,
		ZoneLabel: "America/New_York",
		Now:       func() time.Time { return utc(12, 21, 30, 0) },
	})

	for b.Loop() {
		next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		_ = next.View()
	}
}

// BenchmarkExpandAll expands every one of 46 events, inc-7314-checkout's count, from an empty
// detail cache and draws the list, from a new viewer, so it bounds what E costs from above. Run
// it alone with
// `go test -run '^$' -bench ExpandAll ./internal/viewer`.
func BenchmarkExpandAll(b *testing.B) {
	snapshot := benchSnapshot()
	snapshot.Events = snapshot.Events[:46]

	for b.Loop() {
		var m tea.Model = viewer.New(viewer.Options{
			Snapshot: snapshot,
			Load:     func(viewer.Match) (viewer.Snapshot, error) { return viewer.Snapshot{}, nil },
			Location: time.UTC,
			Now:      func() time.Time { return utc(12, 21, 30, 0) },
		})
		m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		m, _ = m.Update(tea.KeyPressMsg{Code: 'E', Text: "E"})
		_ = m.View()
	}
}
