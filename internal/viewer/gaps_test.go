package viewer_test

import (
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/viewer"
)

// gapTiers is an evening modelled on inc-7314-checkout, in America/New_York, with a silence of each
// tier before some event: short (5–10m), quiet (10–20m) and loud (20m or more), and an all-day event
// inside a quiet silence.
func gapTiers() viewer.Snapshot {
	offset := -4 * 60 * 60
	event := func(id string, seq int64, at timeline.Event, text string) timeline.Event {
		at.ID, at.Seq, at.Text = "0199a1b2-0000-7000-8000-0000000000"+id, seq, text
		if at.Precision == "" {
			at.Precision = timeline.PrecisionSecond
		}
		return at
	}
	return viewer.Snapshot{
		Timelines: []timeline.Timeline{{ID: "0199a1b2-0000-7000-8000-0000000000d0", Name: "inc-7314-checkout", Title: "Checkout errors"}},
		Events: []timeline.Event{
			event("d1", 1, timeline.Event{OccurredAt: utc(10, 23, 36, 0)}, "Checkout errors climb"),
			event("d2", 2, timeline.Event{OccurredAt: utc(10, 23, 41, 9)}, "5xx jumps to 31%"),
			event("d3", 3, timeline.Event{OccurredAt: utc(10, 23, 50, 0)}, "Zendesk tickets spike"),
			event("d4", 4, timeline.Event{OccurredAt: utc(11, 0, 18, 30)}, "pg_stat_statements top query"),
			event("d5", 5, timeline.Event{OccurredAt: utc(11, 0, 24, 0)}, "Hypothesis: index from 0194"),
			event("d6", 6, timeline.Event{OccurredAt: utc(11, 0, 41, 0)}, "Index rebuilt"),
			event("d7", 7, timeline.Event{OccurredAt: utc(11, 3, 58, 30)}, "Flag ramp to 50%"),
			event("d8", 8, timeline.Event{OccurredAt: utc(11, 4, 0, 0), OccurredOffset: &offset, Precision: timeline.PrecisionDay}, "Finance: 3,412 failed checkouts"),
			event("d9", 9, timeline.Event{OccurredAt: utc(11, 4, 15, 0)}, "Flag ramp to 100%"),
		},
	}
}

// quietLine matches a quiet gap's line, which a row marked by a short gap never does.
const quietLine = `┆  [0-9][0-9dhm]* *`

var _ = Describe("The gap rows", func() {
	var l *loader

	BeforeEach(func() {
		l = &loader{next: gapTiers()}
	})

	It("tiers each gap by its length", func() {
		shown := screen(open(gapTiers(), viewer.Match{}, l))
		matchGolden("gaps", shown)
		Expect(shown).To(ContainSubstring("── 28m · nothing recorded ─"))
		Expect(shown).To(ContainSubstring("── 3h17m · nothing recorded ─"))
		Expect(shown).To(MatchRegexp(`(?m)^┆  17m *$`))
		Expect(shown).To(MatchRegexp(`(?m)^┆  19:41:09 `))
		Expect(shown).To(MatchRegexp(`all day +Finance.*\n┆  16m *\n`))
	})

	It("fits every tier in 60×20", func() {
		m := resize(open(gapTiers(), viewer.Match{}, l), 60, 20)
		all := lines(m)
		for _, line := range all[:len(all)-1] {
			Expect(lipgloss.Width(line)).To(BeNumerically("<=", 60), line)
		}
		shown := screen(m)
		Expect(shown).To(ContainSubstring("28m · nothing recorded"))
		Expect(shown).To(MatchRegexp(`(?m)^┆  17m`))
		Expect(shown).To(MatchRegexp(`(?m)^┆  19:41:09 `))
	})

	It("never stacks a gap above a day rule", func() {
		ownOffset := fixture()
		ownOffset.Events, ownOffset.Annotations = ownOffsetEvents(), nil
		for _, snapshot := range []viewer.Snapshot{fixture(), gapTiers(), ownOffset, demo()} {
			shown := screen(resize(open(snapshot, viewer.Match{}, l), 80, 120))
			Expect(shown).NotTo(MatchRegexp(`(?m)^(.*nothing recorded.*|` + quietLine + `)\n  ── \w{3} \d{4}-\d{2}-\d{2}`))
		}
	})

	It("puts the cursor's › over a short gap's mark, and the mark back when it leaves", func() {
		m, _ := press(open(gapTiers(), viewer.Match{}, l), "j")
		Expect(cursorLine(m)).To(HavePrefix("›  19:41:09"))
		Expect(screen(m)).NotTo(MatchRegexp(`(?m)^┆  19:41:09`))

		m, _ = press(m, "j")
		Expect(screen(m)).To(MatchRegexp(`(?m)^┆  19:41:09`))
	})

	It("shows no gaps under a filter", func() {
		shown := screen(open(gapTiers(), viewer.Match{Contains: "a"}, l))
		Expect(shown).NotTo(ContainSubstring("nothing recorded"))
		Expect(shown).NotTo(ContainSubstring("┆"))
	})

	It("draws the 19:50 → 20:18 silence as the evening's only rule", func() {
		all := lines(resize(open(demo(), viewer.Match{}, l), 80, 120))
		clock := regexp.MustCompile(`^.{3}(\d\d:\d\d)`)
		start := -1
		for i, line := range all {
			if strings.Contains(line, "── Thu 2026-11-19") {
				start = i
				break
			}
		}
		Expect(start).NotTo(Equal(-1))

		first, last := -1, -1
		for i := start + 1; i < len(all); i++ {
			if strings.Contains(all[i], "── ") && !strings.Contains(all[i], "nothing recorded") {
				break
			}
			c := clock.FindStringSubmatch(all[i])
			if c == nil {
				continue
			}
			if c[1] >= "21:00" {
				break
			}
			if first == -1 && c[1] >= "19:30" {
				first = i
			}
			if first != -1 {
				last = i
			}
		}
		Expect(first).NotTo(Equal(-1))

		var rules []int
		for i := first; i <= last; i++ {
			if strings.Contains(all[i], "nothing recorded") {
				rules = append(rules, i)
			}
		}
		Expect(rules).To(HaveLen(1))
		Expect(all[rules[0]+1]).To(ContainSubstring("20:18:30"))
	})

	It("starts and ends no gap at a day-precision event in either demo timeline", func() {
		allDay := regexp.MustCompile(`^.{2}[ ~]all day `)
		quiet := regexp.MustCompile(`^` + quietLine + `$`)
		for _, name := range []string{"inc-7314-checkout", "ledger-v4.12-rollout"} {
			all := lines(resize(open(demoTimeline(name), viewer.Match{}, l), 80, 200))
			found := false
			for i, line := range all {
				if !allDay.MatchString(line) {
					continue
				}
				found = true
				Expect(line).NotTo(HavePrefix("┆"), name)
				if i > 0 {
					Expect(all[i-1]).NotTo(ContainSubstring("nothing recorded"), name)
					Expect(all[i-1]).NotTo(MatchRegexp(quiet.String()), name)
				}
			}
			Expect(found).To(BeTrue(), name)
		}
	})
})
