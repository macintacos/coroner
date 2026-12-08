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

	return counted(viewer.Snapshot{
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
	})
}

// chained is linked(same_as) plus event C (inc-api#2) a minute after B, and a later link B led_to C.
func chained() viewer.Snapshot {
	s := linked(timeline.LinkSameAs)
	b, c := s.Events[1], "0199a1b2-0000-7000-8000-0000000000a2"
	at := b.OccurredAt.Add(time.Minute)
	s.Events = append(s.Events, timeline.Event{ID: c, TimelineID: s.Timelines[0].ID, Seq: 2, OccurredAt: at, Precision: timeline.PrecisionSecond, Text: "api recovers"})
	s.Links = append(s.Links, timeline.LinkEnds{
		Link: timeline.Link{ID: "l2", FromEventID: b.ID, ToEventID: c, Kind: timeline.LinkLedTo, CreatedAt: at},
		From: s.Links[0].To,
		To:   timeline.LinkEnd{EventID: c, TimelineID: s.Timelines[0].ID, TimelineName: "inc-api", Seq: 2, Text: "api recovers"},
	})
	return counted(s)
}

// at40 is m after jumping with @ to checkout #40, at Nov 19 19:03, which has two links.
func at40(m tea.Model) tea.Model {
	m, _ = press(m, "@")
	m, _ = press(typeText(m, "Nov 19 19:03"), "enter")
	Expect(cursorLine(m)).To(ContainSubstring("#40"))
	return m
}

// statusLine is the line of m's screen above the key bar.
func statusLine(m tea.Model) string {
	shown := lines(m)
	return shown[len(shown)-2]
}

func keyBar(m tea.Model) string {
	shown := lines(m)
	return strings.TrimRight(shown[len(shown)-1], " ")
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

	It("shows #22's link as ≡ same as ledger-db#16 with its text, under its tags, and counts it 🔀1 on its row", func() {
		m := expand22(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l))

		matchGolden("links", screen(m))
		Expect(cursorLine(m)).To(ContainSubstring("🔀1"))
		lines := strings.Split(screen(m), "\n")
		i := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, "🔖 cause:root   🔖 phase:triage") })
		Expect(i).To(BeNumerically(">=", 0))
		Expect(lines[i+1]).To(ContainSubstring(" 🔀 ≡ same as ledger-db#16   pg_stat_statements on db-ledger-2"))
	})

	It("reads #22's link the same with ledger-db open beside it", func() {
		m := expand22(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l))

		Expect(screen(m)).To(ContainSubstring(" 🔀 ≡ same as ledger-db#16   pg_stat_statements on db-ledger-2"))
		Expect(cursorLine(m)).To(ContainSubstring("#22"))
		Expect(cursorLine(m)).To(ContainSubstring("🔀1"))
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
		Entry("led_to from A", timeline.LinkLedTo, false, " 🔀 ⇢ led to db#1   db fails over"),
		Entry("led_to from B", timeline.LinkLedTo, true, " 🔀 ⇠ led from api#1   api times out"),
		Entry("same_as from A", timeline.LinkSameAs, false, " 🔀 ≡ same as db#1   db fails over"),
		Entry("same_as from B", timeline.LinkSameAs, true, " 🔀 ≡ same as api#1   api times out"),
		Entry("copied_from from A", timeline.LinkCopiedFrom, false, " 🔀 ⇠ copied from db#1   db fails over"),
		Entry("copied_from from B", timeline.LinkCopiedFrom, true, " 🔀 ⇢ copied to api#1   api times out"),
	)

	It("numbers the links of an event with several", func() {
		m, _ := press(at40(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l)), "enter")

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

	It("follows #22's link to its unfolded copy ledger-db #16 with l, expanding it, and comes back with backspace", func() {
		m, _ := press(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l), "=")
		m, _ = press(expand22(m), "l")

		matchGolden("links-followed", screen(m))
		Expect(cursorLine(m)).To(And(ContainSubstring("ledger-db"), ContainSubstring("#16")))
		shown := lines(m)
		i := slices.IndexFunc(shown, func(line string) bool { return strings.HasPrefix(line, "›") })
		Expect(shown[i+1]).To(ContainSubstring("pg_stat_statements"))

		m, _ = press(m, "backspace")
		Expect(cursorLine(m)).To(And(ContainSubstring("checkout"), ContainSubstring("#22")))
	})

	It("follows a link up to an event taller than the list, landing on its row", func() {
		m, _ := press(expand22(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l)), "l")
		m, _ = press(m, "l")

		Expect(cursorLine(m)).To(And(ContainSubstring("checkout"), ContainSubstring("#22")))
	})

	It("goes back as many steps as l went, then stays", func() {
		m, _ := press(open(chained(), viewer.Match{}, l), "l")
		Expect(cursorLine(m)).To(ContainSubstring("db fails over"))
		m, _ = press(m, "l")
		m, _ = press(typeText(m, "2"), "enter")
		Expect(cursorLine(m)).To(ContainSubstring("api recovers"))

		m, _ = press(m, "backspace")
		Expect(cursorLine(m)).To(ContainSubstring("db fails over"))
		m, _ = press(m, "backspace")
		Expect(cursorLine(m)).To(ContainSubstring("api times out"))
		m, _ = press(m, "backspace")
		Expect(cursorLine(m)).To(ContainSubstring("api times out"))
	})

	It("asks which link to follow when the event has several, and follows the one typed", func() {
		m, _ := press(at40(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l)), "l")

		matchGolden("links-choice", screen(m))
		Expect(keyBar(m)).To(Equal("enter follow • esc close"))
		Expect(screen(m)).To(ContainSubstring("ledger-db#4"))
		Expect(statusLine(m)).To(ContainSubstring("Follow link: "))

		var number string
		for _, line := range lines(m) {
			if strings.Contains(line, "ledger-db#4") {
				number = strings.Fields(line)[0]
			}
		}
		m, _ = press(typeText(m, number), "enter")
		Expect(cursorLine(m)).To(And(ContainSubstring("ledger-db"), ContainSubstring("#4")))
	})

	It("refuses a number no link has", func() {
		m, _ := press(at40(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l)), "l")
		m, _ = press(typeText(m, "9"), "enter")

		Expect(statusLine(m)).To(ContainSubstring("Type a link's number, 1 to 2."))
		Expect(cursorLine(m)).To(ContainSubstring("#40"))
	})

	It("names a target in a timeline not open and the command that opens both, changing nothing else", func() {
		m := expand22(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l))
		before, cursor := lines(m), cursorLine(m)
		m, _ = press(m, "l")

		matchGolden("links-unopened", screen(m))
		Expect(strings.Join(strings.Fields(screen(m)), " ")).To(ContainSubstring(
			"inc-7314-ledger-db#16 isn't open here. To see it too, run: coroner timeline view -t 'inc-7314-checkout' -t 'inc-7314-ledger-db'"))
		after := lines(m)
		status := slices.IndexFunc(after, func(line string) bool { return strings.Contains(line, "isn't open here") })
		Expect(after[:status]).To(Equal(before[:status]))
		Expect(cursorLine(m)).To(Equal(cursor))

		m, _ = press(m, "backspace")
		Expect(cursorLine(m)).To(Equal(cursor))
	})

	It("quotes a timeline name holding ' as one POSIX word in the command that opens it", func() {
		s := linked(timeline.LinkLedTo)
		s.Links[0].To.TimelineID, s.Links[0].To.TimelineName = "elsewhere", "it's"
		m, _ := press(open(s, viewer.Match{}, l), "l")

		Expect(strings.Join(strings.Fields(screen(m)), " ")).To(ContainSubstring(`-t 'it'\''s'`))
	})

	It("says when the filter hides the target", func() {
		s := demoOverlay("inc-7314-checkout", "inc-7314-ledger-db")
		s.Unfiltered = s.Events
		s.Events = slices.DeleteFunc(slices.Clone(s.Events), func(e timeline.Event) bool {
			return e.Seq == 16 && e.TimelineID == s.Timelines[1].ID
		})
		m, _ := press(expand22(open(s, viewer.Match{Sources: []string{"pagerduty"}}, l)), "l")

		Expect(statusLine(m)).To(ContainSubstring("ledger-db#16 is hidden by the filter."))
		Expect(cursorLine(m)).To(ContainSubstring("#22"))
	})

	It("says when the event has no links", func() {
		m, _ := press(open(fixture(), viewer.Match{}, l), "l")

		Expect(statusLine(m)).To(ContainSubstring("No links on this event."))
	})

	It("offers l in the key bar, and backspace in its place while there is a way back", func() {
		m, _ := press(resize(expand22(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l)), 120, 20), "=")
		Expect(keyBar(m)).To(Equal("enter expand • 1–2 solo • 0 all • = fold • s/t/f filter • / search • @ jump • l link • i overview • ? keys • q quit"))

		m, _ = press(m, "l")
		Expect(keyBar(m)).To(Equal("enter expand • 1–2 solo • 0 all • = fold • s/t/f filter • / search • @ jump • bksp back • i overview • ? keys • q quit"))

		m, _ = press(m, "backspace")
		Expect(keyBar(m)).To(Equal("enter expand • 1–2 solo • 0 all • = fold • s/t/f filter • / search • @ jump • l link • i overview • ? keys • q quit"))
	})

	It("says when the event l left is no longer shown", func() {
		m, _ := press(expand22(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l)), "=", "l")
		l.next = demoOverlay("inc-7314-checkout", "inc-7314-ledger-db")
		l.next.Events = slices.DeleteFunc(l.next.Events, func(e timeline.Event) bool {
			return e.Seq == 22 && e.TimelineID == l.next.Timelines[0].ID
		})
		m, cmd := press(m, "r")
		m, _ = press(settle(m, cmd), "backspace")

		Expect(statusLine(m)).To(ContainSubstring("The event l left isn't shown now."))
	})

	It("cuts a link line to a 60-column screen with …", func() {
		m := resized(expand22(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l)), 60)

		shown := lines(m)
		var linkLine string
		for _, line := range shown {
			Expect(ansi.StringWidth(line)).To(BeNumerically("<=", 60), line)
			if strings.Contains(line, "≡ same as") {
				linkLine = line
			}
		}
		Expect(strings.TrimRight(linkLine, " ")).To(HaveSuffix("…"))
	})
})
