package store_test

import (
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/store"
	"github.com/macintacos/coroner/internal/timeline"
)

var _ = Describe("buildEventQuery", func() {
	It("passes hostile input only as args, one per placeholder", func() {
		const hostile = "'); DROP TABLE event; --"
		since := time.Date(2026, 9, 12, 14, 0, 0, 0, time.UTC)
		f := store.EventFilter{
			TimelineIDs: []string{hostile, hostile + "1"},
			Since:       &since,
			Until:       new(since.Add(time.Hour)),
			Sources:     []string{hostile, hostile + "2"},
			Tags:        []string{hostile, hostile + "3"},
			Contains:    hostile,
			Order:       store.OrderDesc,
			Limit:       5,
		}

		query, args := store.BuildEventQuery(f)

		Expect(query).NotTo(ContainSubstring("DROP"))
		Expect(args).To(ContainElements(hostile, hostile+"1", hostile+"2", hostile+"3"))
		Expect(strings.Count(query, "?")).To(Equal(len(args)))
	})
})

var _ = Describe("ListEvents", func() {
	created := time.Date(2026, 9, 13, 9, 0, 0, 0, time.UTC)
	at := func(minute int) time.Time { return time.Date(2026, 9, 12, 14, minute, 0, 0, time.UTC) }
	incident := timeline.Timeline{ID: uuid(1), Name: "inc-465", Refs: []string{}, CreatedAt: created, UpdatedAt: created}
	other := timeline.Timeline{ID: uuid(2), Name: "inc-466", Refs: []string{}, CreatedAt: created, UpdatedAt: created}

	newEvent := func(n int, timelineID string, occurred time.Time, text string) timeline.Event {
		return timeline.Event{
			ID:         uuid(n),
			TimelineID: timelineID,
			OccurredAt: occurred,
			Precision:  timeline.PrecisionMinute,
			Tags:       []string{},
			Text:       text,
			CreatedAt:  created,
			UpdatedAt:  created,
		}
	}
	seqs := func(events []timeline.Event) []int64 {
		out := []int64{}
		for _, e := range events {
			out = append(out, e.Seq)
		}
		return out
	}

	var s *store.Store

	// Seqs 1–4 in incident, plus one event in another timeline that no filter may return.
	BeforeEach(func(ctx SpecContext) {
		s = openStore(ctx)
		Expect(s.CreateTimeline(ctx, incident)).To(Succeed())
		Expect(s.CreateTimeline(ctx, other)).To(Succeed())

		pager := newEvent(10, incident.ID, at(0), "Pager fires for DB-2")
		pager.OccurredOffset = new(-4 * 3600)
		pager.Approximate = true
		pager.OccurredRaw = new("around 10:00")
		pager.EndedAt = new(at(20))
		pager.Source = new("pagerduty")
		pager.Tags = []string{"team:db", "phase:detect"}
		pager.URL = new("https://example.com/incidents/465")
		pager.Author = new("julian")
		pager.UpdatedAt = created.Add(time.Hour)
		writes := newEvent(11, incident.ID, at(15), "50% of writes fail")
		writes.Source = new("slack")
		writes.Tags = []string{"team:db"}
		rollback := newEvent(12, incident.ID, at(15), "a_b rollback")
		rollback.Tags = []string{"phase:detect"}
		dashboards := newEvent(13, incident.ID, at(30), "abc dashboards red")
		dashboards.Source = new("grafana")
		elsewhere := newEvent(14, other.ID, at(15), "Pager fires for DB-2")
		elsewhere.Source = new("slack")
		elsewhere.Tags = []string{"team:db"}

		for n, e := range []timeline.Event{pager, writes, rollback, dashboards, elsewhere} {
			Expect(s.AddEvent(ctx, e, uuid(20+n))).Error().NotTo(HaveOccurred())
		}
	})

	It("returns an empty page for a timeline with no events", func(ctx SpecContext) {
		Expect(s.ListEvents(ctx, store.EventFilter{TimelineIDs: []string{uuid(9)}})).To(Equal(store.EventPage{Events: []timeline.Event{}}))
	})

	It("fails when the filter names no timeline", func(ctx SpecContext) {
		Expect(s.ListEvents(ctx, store.EventFilter{})).Error().To(HaveOccurred())
	})

	Describe("CountEventsByTimeline", func() {
		count := func(ctx SpecContext, f store.EventFilter) (map[string]int, error) {
			var counts map[string]int
			err := s.Read(ctx, func(tx *store.Tx) error {
				var err error
				counts, err = tx.CountEventsByTimeline(ctx, f)
				return err
			})
			return counts, err
		}

		DescribeTable("counts each timeline's events the filter keeps",
			func(ctx SpecContext, f store.EventFilter, want map[string]int) {
				f.TimelineIDs = []string{incident.ID, other.ID}
				Expect(count(ctx, f)).To(Equal(want))
			},
			Entry("every event", store.EventFilter{}, map[string]int{incident.ID: 4, other.ID: 1}),
			Entry("by source", store.EventFilter{Sources: []string{"slack"}}, map[string]int{incident.ID: 1, other.ID: 1}),
			Entry("by tag", store.EventFilter{Tags: []string{"phase:detect"}}, map[string]int{incident.ID: 2}),
			Entry("by text", store.EventFilter{Contains: "PAGER"}, map[string]int{incident.ID: 1, other.ID: 1}),
			Entry("ignoring the limit", store.EventFilter{Limit: 1}, map[string]int{incident.ID: 4, other.ID: 1}),
		)

		It("fails when the filter names no timeline", func(ctx SpecContext) {
			Expect(count(ctx, store.EventFilter{})).Error().To(HaveOccurred())
		})

		It("passes hostile input only as args, one per placeholder", func() {
			const hostile = "'); DROP TABLE event; --"
			query, args := store.BuildEventCountsByTimeline(store.EventFilter{
				TimelineIDs: []string{hostile},
				Sources:     []string{hostile + "1"},
				Tags:        []string{hostile + "2"},
				Contains:    hostile,
			})

			Expect(query).NotTo(ContainSubstring("DROP"))
			Expect(args).To(ContainElements(hostile, hostile+"1", hostile+"2"))
			Expect(strings.Count(query, "?")).To(Equal(len(args)))
		})
	})

	DescribeTable("merges the events of several timelines by occurred at, then timeline id, then seq",
		func(ctx SpecContext, f store.EventFilter, want []string, total int) {
			f.TimelineIDs = []string{other.ID, incident.ID}
			page, err := s.ListEvents(ctx, f)

			Expect(err).NotTo(HaveOccurred())
			Expect(ids(page.Events)).To(Equal(want))
			Expect(page.Total).To(Equal(total))
		},
		// At 14:15, incident's seqs 2 and 3 come before other's seq 1: incident's id is smaller.
		Entry("ascending", store.EventFilter{}, []string{uuid(10), uuid(11), uuid(12), uuid(14), uuid(13)}, 5),
		Entry("descending, the exact reverse", store.EventFilter{Order: store.OrderDesc},
			[]string{uuid(13), uuid(14), uuid(12), uuid(11), uuid(10)}, 5),
		Entry("limited, counting every timeline's matches", store.EventFilter{Sources: []string{"slack"}, Limit: 1},
			[]string{uuid(11)}, 2),
	)

	DescribeTable("rejects a bound outside years 0000–9999",
		func(ctx SpecContext, f store.EventFilter) {
			f.TimelineIDs = []string{incident.ID}
			Expect(s.ListEvents(ctx, f)).Error().To(HaveOccurred())
		},
		Entry("Since", store.EventFilter{Since: new(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC))}),
		Entry("Until", store.EventFilter{Until: new(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC))}),
	)

	DescribeTable("keeps the events the filter selects, in order, up to its limit",
		func(ctx SpecContext, f store.EventFilter, want []int64, total int, truncated bool) {
			f.TimelineIDs = []string{incident.ID}
			page, err := s.ListEvents(ctx, f)

			Expect(err).NotTo(HaveOccurred())
			Expect(seqs(page.Events)).To(Equal(want))
			Expect(page.Total).To(Equal(total))
			Expect(page.Truncated).To(Equal(truncated))
		},
		Entry("includes an event exactly at Since", store.EventFilter{Since: new(at(15))}, []int64{2, 3, 4}, 3, false),
		Entry("excludes an event exactly at Until", store.EventFilter{Until: new(at(15))}, []int64{1}, 1, false),
		Entry("keeps events carrying every tag", store.EventFilter{Tags: []string{"phase:detect", "team:db"}}, []int64{1}, 1, false),
		Entry("keeps events from any source", store.EventFilter{Sources: []string{"pagerduty", "slack"}}, []int64{1, 2}, 2, false),
		Entry("matches % in Contains literally", store.EventFilter{Contains: "%"}, []int64{2}, 1, false),
		Entry("matches _ in Contains literally", store.EventFilter{Contains: "_"}, []int64{3}, 1, false),
		Entry("matches Contains ignoring ASCII case", store.EventFilter{Contains: "db-2"}, []int64{1}, 1, false),
		Entry("orders descending by occurred at, then seq", store.EventFilter{Order: store.OrderDesc}, []int64{4, 3, 2, 1}, 4, false),
		Entry("truncates to Limit, counting every match", store.EventFilter{Limit: 2}, []int64{1, 2}, 4, true),
		Entry("limits after filtering and ordering",
			store.EventFilter{Tags: []string{"team:db"}, Order: store.OrderDesc, Limit: 1}, []int64{2}, 2, true),
		Entry("does not truncate at a Limit equal to the matches", store.EventFilter{Limit: 4}, []int64{1, 2, 3, 4}, 4, false),
		Entry("returns nothing for an unknown source", store.EventFilter{Sources: []string{"absent"}}, []int64{}, 0, false),
	)
})
