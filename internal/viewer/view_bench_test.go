package viewer_test

import (
	"strconv"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/onsi/gomega"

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

// BenchmarkPane moves the cursor through every row of the INC-7314 overlay at 120×40, from a new
// viewer with an empty detail cache, drawing the list and the pane at each. Run it alone with
// `go test -run '^$' -bench Pane ./internal/viewer`.
func BenchmarkPane(b *testing.B) {
	// demoOverlay asserts with Gomega, which needs a fail handler outside a spec.
	gomega.RegisterTestingT(b)
	snapshot := demoOverlay(incAll()...)

	for b.Loop() {
		var m tea.Model = viewer.New(viewer.Options{
			Snapshot: snapshot,
			Load:     func(viewer.Match) (viewer.Snapshot, error) { return viewer.Snapshot{}, nil },
			Location: time.UTC,
			Now:      func() time.Time { return utc(12, 21, 30, 0) },
		})
		m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		for range snapshot.Events {
			m, _ = m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
			_ = m.View()
		}
	}
}

// copiedSnapshot is two timelines: 4,500 events a minute apart on the first, and on the second 500
// copies at the instants of every ninth, each joined to its original by a link, same_as and
// copied_from in turn; 5,000 events, the copies included, and 500 links.
func copiedSnapshot() viewer.Snapshot {
	const first, second = "0199a1b2-0000-7000-8000-0000000000d1", "0199a1b2-0000-7000-8000-0000000000d2"
	start := utc(11, 3, 0, 0)
	s := viewer.Snapshot{Timelines: []timeline.Timeline{{ID: first, Name: "bench"}, {ID: second, Name: "bench-copies"}}}
	for seq := 1; seq <= 4500; seq++ {
		at := start.Add(time.Duration(seq) * time.Minute)
		original := timeline.Event{ID: "bench-" + strconv.Itoa(seq), TimelineID: first, Seq: int64(seq), OccurredAt: at, Text: "Event " + strconv.Itoa(seq)}
		s.Events = append(s.Events, original)
		if seq%9 != 0 {
			continue
		}

		n := seq / 9
		copied := timeline.Event{ID: "copy-" + strconv.Itoa(n), TimelineID: second, Seq: int64(n), OccurredAt: at, Text: original.Text}
		s.Events = append(s.Events, copied)
		kind := timeline.LinkSameAs
		if n%2 == 0 {
			kind = timeline.LinkCopiedFrom
		}
		s.Links = append(s.Links, timeline.LinkEnds{Link: timeline.Link{ID: "link-" + strconv.Itoa(n), FromEventID: copied.ID, ToEventID: original.ID, Kind: kind}})
	}
	return s
}

// BenchmarkFold folds the copies of a 5,000-event snapshot with 500 links, as each load does. Run
// it alone with `go test -run '^$' -bench Fold ./internal/viewer`.
func BenchmarkFold(b *testing.B) {
	s := copiedSnapshot()
	b.ReportAllocs()

	for b.Loop() {
		viewer.Fold(s)
	}
}
