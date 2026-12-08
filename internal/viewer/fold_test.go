package viewer_test

import (
	"regexp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/viewer"
)

// twins is chained with B moved to A's instant, so A (inc-api#1) and B (inc-db#1) are copies, B's
// text alone holding "fails", and C (inc-api#2) linked to B.
func twins() viewer.Snapshot {
	s := chained()
	s.Events[1].OccurredAt = s.Events[0].OccurredAt
	return s
}

// statuspage is the INC-7314 overlay with its events cut to those from statuspage.
func statuspage() viewer.Snapshot {
	s := demoOverlay(incAll()...)
	s.Unfiltered = s.Events
	s.Events = slices.DeleteFunc(slices.Clone(s.Events), func(e timeline.Event) bool {
		return e.Source == nil || *e.Source != "statuspage"
	})
	return s
}

func rowTexts(rows []timeline.Event) []string {
	var texts []string
	for _, e := range rows {
		texts = append(texts, e.Text)
	}
	return texts
}

// rowCount is how many event rows m's screen shows, each the line whose third cell is ▍.
func rowCount(m tea.Model) int {
	n := 0
	for _, l := range lines(m) {
		if r := []rune(l); len(r) > 2 && r[2] == '▍' {
			n++
		}
	}
	return n
}

var _ = Describe("folding copies", func() {
	var l *loader

	BeforeEach(func() {
		l = &loader{}
	})

	Describe("the rows", func() {
		It("folds the INC-7314 overlay's 110 events to 98 rows, each copied set led by its checkout original", func() {
			s := demoOverlay(incAll()...)
			rows := viewer.Fold(s)

			Expect(s.Events).To(HaveLen(110))
			Expect(rows).To(HaveLen(98))
			checkout := s.Timelines[0].ID
			var originals []int64
			for _, link := range s.Links {
				if link.Link.Kind != timeline.LinkCopiedFrom {
					continue
				}
				Expect(rows).NotTo(ContainElement(HaveField("ID", link.Link.FromEventID)))
				Expect(rows).To(ContainElement(HaveField("ID", link.Link.ToEventID)))
				Expect(link.To.TimelineID).To(Equal(checkout))
				originals = append(originals, link.To.Seq)
			}
			Expect(originals).To(ConsistOf(int64(7), int64(19), int64(30), int64(36)))
		})

		It("folds the 8 statuspage events to 4 rows", func() {
			s := statuspage()

			Expect(s.Events).To(HaveLen(8))
			Expect(viewer.Fold(s)).To(HaveLen(4))
		})

		It("keeps two same_as events at different instants on two rows", func() {
			Expect(viewer.Fold(linked(timeline.LinkSameAs))).To(HaveLen(2))
		})

		It("keeps two linked events on one timeline at one instant on two rows", func() {
			s := linked(timeline.LinkSameAs)
			s.Events[1].TimelineID = s.Timelines[0].ID
			s.Events[1].OccurredAt = s.Events[0].OccurredAt
			s.Links[0].To.TimelineID = s.Timelines[0].ID

			Expect(viewer.Fold(s)).To(HaveLen(2))
		})

		It("folds a chain of three copies on three timelines into one row led by the original", func() {
			s := twins()
			ops := "0199a1b2-0000-7000-8000-0000000000c0"
			a, b, c := s.Events[0], s.Events[1], s.Events[2]
			a.Text = "the original"
			c.TimelineID, c.Seq, c.OccurredAt = ops, 1, a.OccurredAt
			s.Timelines = append(s.Timelines, timeline.Timeline{ID: ops, Name: "inc-ops"})
			s.Events = []timeline.Event{a, b, c}
			s.Links = []timeline.LinkEnds{
				{Link: timeline.Link{ID: "l1", FromEventID: b.ID, ToEventID: c.ID, Kind: timeline.LinkSameAs}},
				{Link: timeline.Link{ID: "l2", FromEventID: c.ID, ToEventID: a.ID, Kind: timeline.LinkCopiedFrom}},
			}

			Expect(rowTexts(viewer.Fold(s))).To(Equal([]string{"the original"}))
		})

		It("keeps a copy whose twin the filter hides on its own row", func() {
			s := twins()
			s.Unfiltered = s.Events
			s.Events = []timeline.Event{s.Events[1]}

			Expect(rowTexts(viewer.Fold(s))).To(Equal([]string{"db fails over"}))
		})
	})

	Describe("the list", func() {
		It("counts the rows and the copies folded in the header, and each timeline's own in the legend", func() {
			m := openOverlay(demoOverlay(incAll()...), l)
			legend := lines(m)[2]

			Expect(lines(m)[1]).To(HavePrefix("98 events · 12 copies folded · Tue Nov 10 → Tue Nov 24"))
			Expect(rowCount(resize(m, 120, 400))).To(Equal(98))

			m, _ = press(m, "=")

			Expect(lines(m)[1]).To(HavePrefix("110 events · Tue Nov 10"))
			Expect(lines(m)[2]).To(Equal(legend))
			for _, n := range []string{"46", "22", "17", "9", "16"} {
				Expect(legend).To(ContainSubstring(n))
			}
			Expect(rowCount(resize(m, 120, 400))).To(Equal(110))
		})

		It("counts the copies folded under a filter", func() {
			m := openOptions(viewer.Options{Snapshot: statuspage(), Overlay: "inc-7314-all", Match: viewer.Match{Sources: []string{"statuspage"}}}, l)

			Expect(lines(m)[1]).To(HavePrefix("4 events · 4 copies folded · source: statuspage"))
		})

		It("lands a search on a folded copy's row, opened on its matching line", func() {
			m, _ := press(openOverlay(twins(), l), "/")
			m, _ = press(typeText(m, "fails"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("api times out"))
			Expect(screen(m)).To(ContainSubstring("match 1 of 1"))
			Expect(lines(m)).To(ContainElement(And(ContainSubstring("◆"), ContainSubstring("db fails over"))))
		})

		It("lands a jump on the row its copies share", func() {
			m, _ := press(openOverlay(twins(), l), "G", "@")
			m, _ = press(typeText(m, "Nov 19 20:00"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("api times out"))
		})

		It("follows a link to a folded copy onto its row, opened", func() {
			m, _ := press(openOverlay(twins(), l), "G", "l")

			Expect(cursorLine(m)).To(ContainSubstring("api times out"))
			Expect(screen(m)).To(ContainSubstring("db fails over"))
		})

		It("keeps the rows folded or unfolded across a refresh", func() {
			m := openOverlay(twins(), l)
			l.next = twins()
			m, cmd := press(m, "r")
			m = settle(m, cmd)
			Expect(lines(m)[1]).To(HavePrefix("2 events · 1 copy folded"))

			m, cmd = press(m, "=", "r")
			m = settle(m, cmd)
			Expect(lines(m)[1]).To(HavePrefix("3 events ·"))
		})

		It("refolds when a watched refresh adds or drops a copy", func() {
			apart := twins()
			apart.Links = apart.Links[1:]
			m := openOverlay(apart, l)
			Expect(rowCount(m)).To(Equal(3))

			m = viewer.Watched(m, twins(), nil)
			Expect(rowCount(m)).To(Equal(2))

			m = viewer.Watched(m, apart, nil)
			Expect(rowCount(m)).To(Equal(3))
		})

		It("keeps the cursor's event across =", func() {
			m, _ := press(openOverlay(twins(), l), "=")
			Expect(cursorLine(m)).To(ContainSubstring("api times out"))

			m, _ = press(m, "j")
			Expect(cursorLine(m)).To(ContainSubstring("db fails over"))

			m, _ = press(m, "=")
			Expect(cursorLine(m)).To(ContainSubstring("api times out"))
		})

		It("keeps the detail cache across =", func() {
			m, _ := press(openOverlay(twins(), l), "enter")
			before := viewer.DetailsOf(m)

			m, _ = press(m, "=")

			Expect(viewer.DetailsOf(m)).To(BeIdenticalTo(before))
		})

		It("shows copies a watched refresh brings folded after = on a list with none", func() {
			apart := twins()
			apart.Links = apart.Links[1:]
			m, _ := press(openOverlay(apart, l), "=")

			m = viewer.Watched(m, twins(), nil)

			Expect(rowCount(m)).To(Equal(2))
		})

		It("expands every event, folded copies included, and collapses them all again across =", func() {
			collapsed, _ := press(openOverlay(twins(), l), "=")
			m, _ := press(openOverlay(twins(), l), "E", "=")
			Expect(screen(m)).To(ContainSubstring("fails over"))
			Expect(screen(m)).NotTo(Equal(screen(collapsed)))

			m, _ = press(m, "E")

			Expect(screen(m)).To(Equal(screen(collapsed)))
		})

		It("counts a set of copies once in the strip's lanes", func() {
			m := resize(openOverlay(twins(), l), 80, 24)
			markAtCursor := func(m tea.Model, name string) string {
				return string(runeAt(laneLine(m, name), markerColumn(m)))
			}

			Expect(markAtCursor(m, "api")).To(Equal("•"))
			Expect(markAtCursor(m, "db")).To(Equal("│"), "the folded copy marks only its representative's lane")
			m, _ = press(m, "=")
			Expect(markAtCursor(m, "api")).To(Equal("•"))
			Expect(markAtCursor(m, "db")).To(Equal("•"))
		})
	})

	Describe("the screen", func() {
		// demo is the INC-7314 overlay at 120×24, jumped to Nov 19 19:33 as overlay-demo is.
		demo := func() tea.Model {
			m, _ := press(resize(openOverlay(demoOverlay(incAll()...), l), 120, 24), "@")
			m, _ = press(typeText(m, "Nov 19 19:33"), "enter")
			return m
		}
		// rowOf is the row of the event at 19:14:40 on the timeline short names.
		rowOf := func(m tea.Model, short string) string {
			GinkgoHelper()
			row := regexp.MustCompile(`(?m)^..▍` + short + ` +19:14:40 .*$`).FindString(screen(m))
			Expect(row).NotTo(BeEmpty(), "no %s row at 19:14:40", short)
			return row
		}

		It("names the timelines a folded row's copies sit on, and offers = unfold", func() {
			m := demo()

			Expect(rowOf(m, "checkout")).To(ContainSubstring("≡ customer-impact"))
			Expect(keyBar(m)).To(ContainSubstring("= unfold"))
			matchGolden("overlay-folded", screen(m))
		})

		It("marks each copy with its twin once unfolded, and offers = fold", func() {
			m, _ := press(demo(), "=")

			Expect(rowOf(m, "customer-impact")).To(ContainSubstring("⇠ checkout#7"))
			Expect(rowOf(m, "checkout")).To(ContainSubstring("⇢ customer-impact#4"))
			Expect(keyBar(m)).To(ContainSubstring("= fold"))
			matchGolden("overlay-unfolded", screen(m))
		})

		It("expands a folded row whose link leads to its own copy, leaving nothing to go back to", func() {
			m, _ := press(resize(demo(), 200, 24), "@")
			m, _ = press(typeText(m, "Nov 19 19:14:40"), "enter")
			row := cursorLine(m)

			m, _ = press(m, "l")

			Expect(cursorLine(m)).To(Equal(row))
			Expect(screen(m)).To(ContainSubstring("Status page: Investigating"))
			Expect(keyBar(m)).NotTo(ContainSubstring("back"))
		})

		It("marks a copy whose twin the filter hides with its twin", func() {
			s := demoOverlay(incAll()...)
			ledger := s.Timelines[slices.IndexFunc(s.Timelines, func(t timeline.Timeline) bool { return t.Name == "inc-7314-ledger-db" })].ID
			s.Unfiltered = s.Events
			s.Events = slices.DeleteFunc(slices.Clone(s.Events), func(e timeline.Event) bool {
				return e.TimelineID == ledger && e.Seq == 16
			})
			m := resize(openOverlay(s, l), 120, 400)

			Expect(lines(m)).To(ContainElement(ContainSubstring("≡ ledger-db#16")))
		})

		It("shows each folded copy's own detail under its timeline when the row is expanded", func() {
			m, _ := press(resize(openOverlay(demoOverlay(incAll()...), l), 120, 60), "@")
			m, _ = press(typeText(m, "Nov 19 19:14:40"), "enter")
			Expect(cursorLine(m)).To(ContainSubstring("Investigating,"))
			m, _ = press(m, "enter")

			shown := strings.Join(lines(m)[cursorIndex(m):], "\n")
			head := strings.Index(shown, "▍customer-impact #4")
			Expect(head).To(BeNumerically(">", strings.Index(shown, "status.example.com")), "the row event's detail comes first")
			Expect(shown[head:]).To(ContainSubstring("Status page: Investigating"))
		})

		It("keeps the contrast floors folded and unfolded, and its marks without colour", func() {
			m := demo()
			expectFloors(profiled(m, colorprofile.ANSI))
			Expect(profiled(m, colorprofile.ASCII)).To(ContainSubstring("≡"))

			m, _ = press(m, "=")
			expectFloors(profiled(m, colorprofile.ANSI))
			Expect(profiled(m, colorprofile.ASCII)).To(SatisfyAll(ContainSubstring("⇠"), ContainSubstring("⇢")))
		})

		Describe("opening attachments", func() {
			var (
				b *blobs
				o *opener
			)

			BeforeEach(func() {
				b = &blobs{content: map[string][]byte{pngSHA: []byte("timeout"), logSHA: []byte("failover"), onlySHA: []byte("recovery")}}
				o = &opener{}
			})

			// open is twins() with a log on each of A, its copy B and C, opened at 80×40.
			open := func() tea.Model {
				s := twins()
				attach := func(event, id, name, sha string) timeline.Attachment {
					return timeline.Attachment{ID: id, Owner: timeline.AttachmentOwner{EventID: &event}, Filename: name, MIME: "text/plain", SHA256: sha, Size: 10}
				}
				s.Attachments = []timeline.Attachment{
					attach(s.Events[0].ID, "0199a1b2-0000-7000-8000-0000000000c1", "timeout.log", pngSHA),
					attach(s.Events[1].ID, "0199a1b2-0000-7000-8000-0000000000c2", "failover.log", logSHA),
					attach(s.Events[2].ID, "0199a1b2-0000-7000-8000-0000000000c3", "recovery.log", onlySHA),
				}
				m := openOptions(viewer.Options{Snapshot: s, Read: b.image, Open: o.open}, l)
				return resize(m, 80, 40)
			}
			// lineOf is the line of m's screen naming filename.
			lineOf := func(m tea.Model, filename string) string {
				GinkgoHelper()
				for _, line := range lines(m) {
					if strings.Contains(line, filename) {
						return strings.TrimRight(line, " ")
					}
				}
				Fail("no line names " + filename)
				return ""
			}

			It("opens the row event's own attachment on a folded list", func() {
				m, cmd := press(open(), "j", "o")
				drainMsgs(m, cmd)

				Expect(o.files()).To(Equal([]openedFile{{name: "recovery.log", content: "recovery"}}))
			})

			It("draws a folded copy's attachment without o's hint, and the row event's with it", func() {
				m, _ := press(open(), "enter")

				Expect(lineOf(m, "timeout.log")).To(HaveSuffix("o open"))
				Expect(lineOf(m, "failover.log")).NotTo(ContainSubstring("o open"))
			})

			It("opens a copy's attachment from its own row once unfolded", func() {
				m, _ := press(open(), "=", "j", "enter")
				Expect(lineOf(m, "failover.log")).To(HaveSuffix("o open"))

				m, cmd := press(m, "o")
				drainMsgs(m, cmd)
				Expect(o.files()).To(Equal([]openedFile{{name: "failover.log", content: "failover"}}))
			})
		})

		It("fits the folded overlay at 60×20", func() {
			shown := lines(resize(openOverlay(demoOverlay(incAll()...), l), 60, 20))

			Expect(shown).To(HaveLen(20))
			for _, line := range shown {
				Expect(lipgloss.Width(line)).To(BeNumerically("<=", 60), line)
			}
		})
	})
})
