package viewer_test

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/viewer"
)

// linked is timelines inc-api and inc-db, event A (inc-api#1) and B (inc-db#1), and one link of
// kind from A to B.
func linked(kind timeline.LinkKind) viewer.Snapshot {
	api, db := "0199a1b2-0000-7000-8000-0000000000a0", "0199a1b2-0000-7000-8000-0000000000b0"
	a, b := "0199a1b2-0000-7000-8000-0000000000a1", "0199a1b2-0000-7000-8000-0000000000b1"
	at := time.Date(2026, 11, 20, 1, 0, 0, 0, time.UTC)

	return viewer.Snapshot{
		Timelines: []timeline.Timeline{{ID: api, Name: "inc-api"}, {ID: db, Name: "inc-db"}},
		Events: []timeline.Event{
			{ID: a, TimelineID: api, Seq: 1, OccurredAt: at, Precision: timeline.PrecisionSecond, Text: "api times out"},
			{ID: b, TimelineID: db, Seq: 1, OccurredAt: at.Add(time.Minute), Precision: timeline.PrecisionSecond, Text: "db fails over"},
		},
		Links: []timeline.LinkEnds{{
			Link: timeline.Link{ID: "l1", FromEventID: a, ToEventID: b, Kind: kind, CreatedAt: at},
			From: timeline.LinkEnd{EventID: a, TimelineID: api, TimelineName: "inc-api", Seq: 1, Text: "api times out"},
			To:   timeline.LinkEnd{EventID: b, TimelineID: db, TimelineName: "inc-db", Seq: 1, Text: "db fails over"},
		}},
	}
}

// expand22 is m after jumping with @ to checkout #22, at Nov 19 20:18, and expanding it.
func expand22(m tea.Model) tea.Model {
	m, _ = press(m, "@")
	m, _ = press(typeText(m, "Nov 19 20:18"), "enter")
	m, _ = press(m, "enter")
	return m
}

var _ = Describe("links between events", func() {
	var l *loader

	BeforeEach(func() {
		l = &loader{next: fixture()}
	})

	It("shows #22's link as ≡ same as ledger-db#16 with its text, under its tags, and counts it ⇄1 on its row", func() {
		m := expand22(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l))

		matchGolden("links", screen(m))
		Expect(cursorLine(m)).To(ContainSubstring("⇄1"))
		lines := strings.Split(screen(m), "\n")
		i := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, "cause:root  phase:triage  db  query") })
		Expect(i).To(BeNumerically(">=", 0))
		Expect(lines[i+1]).To(ContainSubstring("≡ same as     ledger-db#16  pg_stat_statements on db-ledger-2"))
	})

	It("reads #22's link the same with ledger-db open beside it", func() {
		m := expand22(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l))

		Expect(screen(m)).To(ContainSubstring("≡ same as     ledger-db#16  pg_stat_statements on db-ledger-2"))
		Expect(cursorLine(m)).To(ContainSubstring("#22"))
		Expect(cursorLine(m)).To(ContainSubstring("⇄1"))
	})

	DescribeTable("reads each kind of link from either end",
		func(kind timeline.LinkKind, fromB bool, want string) {
			m := open(linked(kind), viewer.Match{}, l)
			if fromB {
				m, _ = press(m, "j")
			}
			m, _ = press(m, "enter")

			Expect(screen(m)).To(ContainSubstring(want))
		},
		Entry("led_to from A", timeline.LinkLedTo, false, "⇢ led to      db#1  db fails over"),
		Entry("led_to from B", timeline.LinkLedTo, true, "⇠ led from    api#1  api times out"),
		Entry("same_as from A", timeline.LinkSameAs, false, "≡ same as     db#1  db fails over"),
		Entry("same_as from B", timeline.LinkSameAs, true, "≡ same as     api#1  api times out"),
		Entry("copied_from from A", timeline.LinkCopiedFrom, false, "⇠ copied from db#1  db fails over"),
		Entry("copied_from from B", timeline.LinkCopiedFrom, true, "⇢ copied to   api#1  api times out"),
	)

	It("numbers the links of an event with several", func() {
		m, _ := press(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l), "@")
		m, _ = press(typeText(m, "Nov 19 19:03"), "enter")
		Expect(cursorLine(m)).To(ContainSubstring("#40"))
		m, _ = press(m, "enter")

		var numbered []string
		for line := range strings.SplitSeq(screen(m), "\n") {
			if strings.HasPrefix(line, "    1 ") || strings.HasPrefix(line, "    2 ") {
				numbered = append(numbered, line)
			}
		}
		Expect(numbered).To(HaveLen(2))
		Expect(strings.Join(numbered, "\n")).To(And(ContainSubstring("customer-impact#2"), ContainSubstring("ledger-db#4")))
	})

	It("shows a control character in a linked event's text as visible text", func() {
		s := linked(timeline.LinkLedTo)
		s.Links[0].To.Text = "db\x1b[2J fails over"
		m, _ := press(open(s, viewer.Match{}, l), "enter")

		Expect(screen(m)).To(ContainSubstring(`db\x1b[2J fails over`))
		Expect(m.View().Content).NotTo(ContainSubstring("\x1b[2J"))
	})

	It("cuts a link line to a 60-column screen with …", func() {
		m := resized(expand22(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l)), 60)

		shown := lines(m)
		var linkLine string
		// The key bar is left out, as in "fits the INC-7314 overlay at 60×20".
		for _, line := range shown[:len(shown)-1] {
			Expect(ansi.StringWidth(line)).To(BeNumerically("<=", 60), line)
			if strings.Contains(line, "≡ same as") {
				linkLine = line
			}
		}
		Expect(strings.TrimRight(linkLine, " ")).To(HaveSuffix("…"))
	})
})
