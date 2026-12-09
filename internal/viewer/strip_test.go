package viewer_test

import (
	"bytes"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/export"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/viewer"
)

// demo is the inc-7314-checkout timeline of the INC-7314 demo dataset, without its annotations and
// attachments, as the strip goldens draw it. Specs below pin its shape
// (the 19:50 → 20:18 silence, the days its strip labels); regenerating the dataset may update them.
func demo() viewer.Snapshot {
	GinkgoHelper()
	return demoTimeline("inc-7314-checkout")
}

// demoTimeline is the timeline named name of the INC-7314 demo dataset, with its events and
// without its annotations and attachments.
func demoTimeline(name string) viewer.Snapshot {
	GinkgoHelper()
	snapshot := demoOverlay(name)
	snapshot.Annotations, snapshot.Attachments, snapshot.Links = nil, nil, nil

	return snapshot
}

// incAll is the timelines .mise/tasks/demo saves as the inc-7314-all overlay, in its order; keep the
// two in step.
func incAll() []string {
	return []string{"inc-7314-checkout", "inc-7314-ledger-db", "ledger-v4.12-rollout", "inc-7314-edge-tls", "inc-7314-customer-impact"}
}

// demoOverlay is the named timelines of the INC-7314 demo dataset, in that order, with their
// events, annotations, attachments and the links from or to those events, each end named as the
// store reads it.
func demoOverlay(names ...string) viewer.Snapshot {
	GinkgoHelper()
	records := demoRecords()

	var snapshot viewer.Snapshot
	for _, name := range names {
		for _, r := range records {
			if t, ok := r.(export.Timeline); ok && t.Name == name {
				snapshot.Timelines = append(snapshot.Timelines, t.Domain())
			}
		}
	}
	Expect(snapshot.Timelines).To(HaveLen(len(names)))
	inView := func(timelineID string) bool {
		return slices.ContainsFunc(snapshot.Timelines, func(t timeline.Timeline) bool { return t.ID == timelineID })
	}

	owners := map[string]bool{}
	for _, r := range records {
		switch r := r.(type) {
		case export.Event:
			if inView(r.TimelineID) {
				snapshot.Events = append(snapshot.Events, r.Domain())
				owners[r.ID] = true
			}
		case export.Annotation:
			if inView(r.TimelineID) {
				snapshot.Annotations = append(snapshot.Annotations, r.Domain())
				owners[r.ID] = true
			}
		}
	}
	slices.SortFunc(snapshot.Events, timeline.CompareEvents)

	for _, r := range records {
		if a, ok := r.(export.Attachment); ok && (a.EventID != nil && owners[*a.EventID] || a.AnnotationID != nil && owners[*a.AnnotationID]) {
			snapshot.Attachments = append(snapshot.Attachments, a.Domain())
		}
	}

	snapshot.Links = demoLinks(records, inView)

	snapshot.Sources, snapshot.Tags = demoNames(snapshot.Events)

	return counted(snapshot)
}

// demoNames are the sources and tags events carry, latest event first across the timelines and
// each once, as timeline view's loader reads them.
func demoNames(events []timeline.Event) ([]string, []string) {
	var sources, tags []string
	for _, e := range slices.Backward(events) {
		if e.Source != nil && !slices.Contains(sources, *e.Source) {
			sources = append(sources, *e.Source)
		}
		for _, tag := range e.Tags {
			if !slices.Contains(tags, tag) {
				tags = append(tags, tag)
			}
		}
	}

	return sources, tags
}

// demoLinks are records' links from or to an event in a timeline inView, each end named as the
// store reads it.
func demoLinks(records []export.Record, inView func(timelineID string) bool) []timeline.LinkEnds {
	events, timelines := map[string]export.Event{}, map[string]export.Timeline{}
	for _, r := range records {
		switch r := r.(type) {
		case export.Event:
			events[r.ID] = r
		case export.Timeline:
			timelines[r.ID] = r
		}
	}
	end := func(eventID string) timeline.LinkEnd {
		e := events[eventID].Domain()
		return timeline.LinkEnd{EventID: e.ID, TimelineID: e.TimelineID, TimelineName: timelines[e.TimelineID].Name, Seq: e.Seq, Text: e.Text}
	}

	var links []timeline.LinkEnds
	for _, r := range records {
		if l, ok := r.(export.Link); ok && (inView(events[l.FromEventID].TimelineID) || inView(events[l.ToEventID].TimelineID)) {
			links = append(links, timeline.LinkEnds{Link: l.Domain(), From: end(l.FromEventID), To: end(l.ToEventID)})
		}
	}

	return links
}

// demoRecords are the records of the INC-7314 demo dataset.
func demoRecords() []export.Record {
	GinkgoHelper()
	content, err := os.ReadFile("../../testdata/demo/inc-7314/inc-7314.jsonl")
	Expect(err).NotTo(HaveOccurred())
	records, _, err := export.Decode(bytes.NewReader(content))
	Expect(err).NotTo(HaveOccurred())

	return records
}

func resize(m tea.Model, width, height int) tea.Model {
	m, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return m
}

func lines(m tea.Model) []string {
	return strings.Split(screen(m), "\n")
}

// marker is the index of the strip's ▲ row in m's screen, or -1 when the strip is hidden.
func marker(m tea.Model) int {
	return slices.IndexFunc(lines(m), func(l string) bool { return strings.Contains(l, "▲") })
}

func markerColumn(m tea.Model) int {
	before, _, _ := strings.Cut(lines(m)[marker(m)], "▲")
	return lipgloss.Width(before)
}

// stripOf is the strip m holds.
func stripOf(m tea.Model) any {
	GinkgoHelper()
	model, ok := m.(viewer.Model)
	Expect(ok).To(BeTrue())
	return viewer.StripOf(model)
}

// countLine is the strip's middle row: how many events fall in each column.
func countLine(m tea.Model) string {
	return lines(m)[marker(m)-1]
}

// laneLine is the strip's lane for the timeline short name, or "" when the strip has none.
func laneLine(m tea.Model, name string) string {
	for _, l := range lines(m) {
		if strings.HasPrefix(l, "▍"+name+" ") {
			return l
		}
	}
	return ""
}

// laneLines are the strip's lanes, in order.
func laneLines(m tea.Model) []string {
	var lanes []string
	for _, l := range lines(m) {
		if strings.HasPrefix(l, "▍") {
			lanes = append(lanes, l)
		}
	}
	return lanes
}

// jump moves m's cursor to when through @.
func jump(m tea.Model, when string) tea.Model {
	m, _ = press(m, "@")
	m, _ = press(typeText(m, when), "enter")
	return m
}

// runeAt is the rune in column c of a line of one-cell runes, or a space past its end.
func runeAt(line string, c int) rune {
	if r := []rune(line); c < len(r) {
		return r[c]
	}
	return ' '
}

// bracketStart is the column the strip's ╰ sits in.
func bracketStart(m tea.Model) int {
	if before, _, found := strings.Cut(lines(m)[marker(m)], "╰"); found {
		return lipgloss.Width(before)
	}
	return markerColumn(m)
}

// listRows is how many rows m's event list gets, for one timeline with no message line showing.
func listRows(m tea.Model) int {
	rows := len(lines(m)) - 2 - 2
	if marker(m) >= 0 {
		rows -= 3
	}
	return rows
}

// days is a timeline of three day-precision events on consecutive days.
func days() viewer.Snapshot {
	snapshot := fixture()
	snapshot.Events = nil
	for i := range 3 {
		snapshot.Events = append(snapshot.Events, timeline.Event{
			ID: "day-" + string(rune('a'+i)), Seq: int64(i + 1), OccurredAt: utc(14+i, 4, 0, 0), Precision: timeline.PrecisionDay, Text: "Day",
		})
	}
	return snapshot
}

var _ = Describe("The time strip", func() {
	var l *loader

	BeforeEach(func() {
		l = &loader{next: fixture()}
	})

	It("draws its top edge as a rule across the window with the days set into it", func() {
		labels := regexp.MustCompile(` ?[A-Z][a-z]{2} [0-9]{1,2} ?`)
		for _, size := range [][2]int{{80, 24}, {120, 36}} {
			m := resize(open(demo(), viewer.Match{}, l), size[0], size[1])
			edge := lines(m)[marker(m)-2]
			Expect(lipgloss.Width(edge)).To(Equal(size[0]), edge)
			Expect(labels.ReplaceAllString(edge, "")).To(MatchRegexp(`^─+$`), edge)
		}

		stacked := resize(open(fixture(), viewer.Match{}, l), 80, 24)
		Expect(lines(stacked)[marker(stacked)-3]).To(HavePrefix("╰"))
		Expect(lines(stacked)[marker(stacked)-2]).To(MatchRegexp(`^Sep 10 ─+ Sep 11 ─+$`))

		lanes := resize(open(overlay(), viewer.Match{}, l), 80, 24)
		edge := lines(lanes)[marker(lanes)-len(laneLines(lanes))-1]
		Expect(edge).To(MatchRegexp(`^─+ Sep 10 ─+$`))
		Expect(lipgloss.Width(edge)).To(Equal(80))
	})

	openDemo := func() tea.Model {
		l.next = demo()
		return resize(open(l.next, viewer.Match{}, l), 120, 36)
	}

	It("sits between the list and the status line at 80×24", func() {
		m := resize(open(fixture(), viewer.Match{}, l), 80, 24)

		Expect(lines(m)).To(HaveLen(24))
		Expect(marker(m)).To(Equal(21))
		Expect(listRows(m)).To(Equal(17))
		matchGolden("strip", screen(m))
	})

	It("hides below 24 rows", func() {
		for _, height := range []int{20, 23} {
			Expect(screen(resize(open(fixture(), viewer.Match{}, l), 80, height))).NotTo(ContainSubstring("▲"), height)
		}
	})

	It("hides and shows again on b, giving the list its rows", func() {
		m := resize(open(fixture(), viewer.Match{}, l), 80, 24)

		hidden, _ := press(m, "b")
		Expect(screen(hidden)).NotTo(ContainSubstring("▲"))
		Expect(listRows(hidden)).To(Equal(listRows(m) + 3))

		shown, _ := press(hidden, "b")
		Expect(marker(shown)).To(Equal(21))
	})

	It("moves ▲ and its label with j and k", func() {
		m := openDemo()
		events := l.next.Events
		before, beforeRow := markerColumn(m), lines(m)[marker(m)]
		Expect(beforeRow).To(ContainSubstring("inc-7314-checkout#" + itoa(events[0].Seq)))

		down, _ := press(m, "j")
		Expect(markerColumn(down)).To(BeNumerically(">=", before))
		Expect(lines(down)[marker(down)]).To(ContainSubstring("inc-7314-checkout#" + itoa(events[1].Seq)))

		up, _ := press(down, "k")
		Expect(lines(up)[marker(up)]).To(Equal(beforeRow))
	})

	It("keeps both ends of the bracket clear of the cursor's label", func() {
		m, _ := press(resize(open(demo(), viewer.Match{}, l), 80, 24), "j", "j", "j")
		Expect(lines(m)[marker(m)]).To(MatchRegexp(`^╰─*▲─*╯ .*#`))

		last, _ := press(m, "G")
		Expect(lines(last)[marker(last)]).To(MatchRegexp(`#[0-9]+ ╰─*▲$`))
	})

	It("labels the cursor at the right end of a full-width bracket", func() {
		m, _ := press(resize(open(fixture(), viewer.Match{}, l), 80, 24), "G")
		Expect(lines(m)[marker(m)]).To(And(ContainSubstring("mongo-outage#5"), ContainSubstring("all day"), HaveSuffix("▲")))
	})

	It("fits windows narrower than a day label", func() {
		for _, s := range []viewer.Snapshot{demo(), fixture()} {
			for width := 2; width <= 7; width++ {
				var m tea.Model
				Expect(func() { m = resize(open(s, viewer.Match{}, l), width, 24); screen(m) }).NotTo(Panic(), "width %d", width)
				if at := marker(m); at >= 2 {
					for _, row := range lines(m)[at-2 : at+1] {
						Expect(lipgloss.Width(row)).To(BeNumerically("<=", width), "width %d: %q", width, row)
					}
				}
			}
		}
	})

	It("labels the last day, dropping an earlier label it would cover", func() {
		m := resize(open(demo(), viewer.Match{}, l), 48, 24)
		Expect(lines(m)[marker(m)-2]).To(MatchRegexp(`^Nov 19 ─+ Nov 23$`))
	})

	It("moves the bracket with the page", func() {
		m := openDemo()
		paged, _ := press(m, "pgdown", "pgdown", "pgdown")
		Expect(bracketStart(paged)).To(BeNumerically(">", bracketStart(m)))
	})

	It("labels the 19:50 → 20:18 silence 28m", func() {
		Expect(countLine(openDemo())).To(ContainSubstring("28m"))
	})

	It("draws nothing for fewer than two events with a time of day, or no time between them, leaving the list those rows", func() {
		twin := fixture().Events[0]
		twin.ID, twin.Seq = "twin", 9
		for _, events := range [][]timeline.Event{nil, fixture().Events[:1], {fixture().Events[0], twin}, days().Events} {
			snapshot := fixture()
			snapshot.Events = events
			m := resize(open(snapshot, viewer.Match{}, l), 80, 24)
			Expect(screen(m)).NotTo(ContainSubstring("▲"))
			Expect(listRows(m)).To(Equal(20))
		}
	})

	It("keeps a space before the last day's label when it replaces a shorter one", func() {
		snapshot := fixture()
		snapshot.Events = nil
		times := [][3]int{
			{1, 4, 20},
			{1, 12, 9},
			{1, 15, 19},
			{1, 22, 2},
			{2, 2, 15},
			{2, 15, 54},
			{2, 17, 6},
			{3, 16, 14},
			{4, 11, 16},
			{4, 21, 26},
			{5, 15, 45},
			{5, 21, 51},
			{5, 23, 49},
			{6, 0, 3},
			{6, 8, 37},
			{6, 11, 9},
			{7, 15, 26},
			{7, 17, 30},
			{7, 20, 1},
			{7, 23, 57},
			{8, 10, 21},
			{8, 20, 28},
			{8, 20, 51},
			{9, 16, 26},
			{11, 17, 0},
		}
		for i, t := range times {
			snapshot.Events = append(snapshot.Events, timeline.Event{
				ID: "e" + strconv.Itoa(i), Seq: int64(i + 1), OccurredAt: time.Date(2026, 1, t[0], t[1], t[2], 0, 0, newYork()).UTC(),
				Precision: timeline.PrecisionMinute, Text: "E",
			})
		}

		m := resize(open(snapshot, viewer.Match{}, l), 60, 24)
		Expect(lines(m)[marker(m)-2]).To(MatchRegexp(` Jan 11$`))
	})

	It("labels a day at its first event with a time of day, after the silence leading into it", func() {
		snapshot := fixture()
		at := func(seq int64, day, hour, minute int, precision timeline.Precision) timeline.Event {
			return timeline.Event{
				ID: "e" + strconv.FormatInt(seq, 10), Seq: seq, OccurredAt: time.Date(2026, 9, day, hour, minute, 0, 0, newYork()).UTC(),
				Precision: precision, Text: "E",
			}
		}
		snapshot.Events = []timeline.Event{
			at(1, 10, 0, 0, timeline.PrecisionDay),
			at(2, 10, 23, 0, timeline.PrecisionMinute),
			at(3, 10, 23, 40, timeline.PrecisionMinute),
			at(4, 12, 0, 0, timeline.PrecisionDay),
			at(5, 12, 23, 0, timeline.PrecisionMinute),
		}

		m := resize(open(snapshot, viewer.Match{}, l), 80, 24)
		days := lines(m)[marker(m)-2]
		Expect(days).To(HavePrefix("Sep 10 "))
		Expect(days).To(HaveSuffix(" Sep 12"))
		Expect(lipgloss.Width(days)).To(Equal(80))
	})

	It("labels the cursor with the weekday of its time in the event's own offset", func() {
		snapshot := fixture()
		// #13 is Sep 12 02:-- at +05:30, which America/New_York files under Fri Sep 11.
		snapshot.Events = ownOffsetEvents()[1:3]
		m, _ := press(resize(open(snapshot, viewer.Match{}, l), 80, 24), "j")
		Expect(lines(m)[marker(m)]).To(ContainSubstring("Sat 02:-- +05:30 mongo-outage#13"))
	})

	It("ends the bracket at the last event whose row shows, not at rules below it", func() {
		m, _ := press(resize(open(demo(), viewer.Match{}, l), 80, 24), "G", "k", "k", "k", "k", "k", "k", "k", "k")
		top, _ := paneEdges(m)
		list := lines(m)[2:top]
		Expect(list[len(list)-1]).To(MatchRegexp(`^\s+──`))

		var seq string
		for _, row := range list {
			if found := regexp.MustCompile(`\s#(\d+)\s*$`).FindStringSubmatch(row); found != nil {
				seq = found[1]
			}
		}
		at := m
		for !regexp.MustCompile(`#` + seq + `\b`).MatchString(lines(at)[marker(at)]) {
			at, _ = press(at, "j")
		}

		before, _, _ := strings.Cut(lines(m)[marker(m)], "╯")
		Expect(lipgloss.Width(before)).To(Equal(markerColumn(at)))
	})

	It("marks an approximate time with ~", func() {
		m, _ := press(resize(open(fixture(), viewer.Match{}, l), 80, 24), "j")
		Expect(lines(m)[marker(m)]).To(ContainSubstring("▲ ~"))
	})

	It("keeps the cursor on screen as a resize crosses 24 rows", func() {
		m, _ := press(resize(open(demo(), viewer.Match{}, l), 80, 24), "G")
		Expect(cursorLine(m)).NotTo(BeEmpty())

		m = resize(m, 80, 23)
		Expect(cursorLine(m)).NotTo(BeEmpty())
		Expect(marker(m)).To(Equal(-1))

		m = resize(m, 80, 24)
		Expect(cursorLine(m)).NotTo(BeEmpty())
		Expect(marker(m)).To(Equal(21))
	})

	It("draws only the matches under a filter", func() {
		m := openDemo()
		marks := func(m tea.Model) int {
			return len([]rune(regexp.MustCompile(`[^▁▂▃▄▅▆▇█]`).ReplaceAllString(countLine(m), "")))
		}
		all := marks(m)

		matches := demo()
		matches.Unfiltered = demo().Events
		matches.Events = slices.DeleteFunc(matches.Events, func(e timeline.Event) bool { return !strings.Contains(e.Text, "checkout") })
		Expect(len(matches.Events)).To(BeNumerically(">=", 2))
		l.next = matches
		m, _ = press(m, "f")
		m, cmd := press(typeText(m, "checkout"), "enter")
		m = settle(m, cmd)

		Expect(marks(m)).To(BeNumerically("<", all))
		Expect(marks(m)).To(BeNumerically("<=", len(matches.Events)))
	})

	It("draws nothing in a window one column wide", func() {
		m := viewer.New(viewer.Options{Snapshot: fixture(), Load: l.load, Location: newYork(), Now: time.Now})
		Expect(func() { resize(m, 1, 24).View() }).NotTo(Panic())
		Expect(screen(resize(m, 1, 24))).NotTo(ContainSubstring("▲"))
	})

	It("gives each timeline of a two-timeline overlay a lane at 80×24", func() {
		matchGolden("strip-overlay", screen(resize(open(overlay(), viewer.Match{}, l), 80, 24)))
	})

	It("names the cursor's timeline by its short name in an overlay", func() {
		m := resize(open(demoOverlay(incAll()...), viewer.Match{}, l), 80, 24)
		pressing := func(key string) func(tea.Model) tea.Model {
			return func(m tea.Model) tea.Model { m, _ = press(m, key); return m }
		}
		jumpTo := func(when string) func(tea.Model) tea.Model {
			return func(m tea.Model) tea.Model { return jump(m, when) }
		}
		for _, step := range []func(tea.Model) tea.Model{pressing("g"), pressing("j"), pressing("G"), jumpTo("Nov 19 19:33")} {
			m = step(m)
			row := strings.Fields(cursorLine(m))
			label := lines(m)[marker(m)]
			Expect(label).To(ContainSubstring(strings.TrimPrefix(row[1], "▍")+row[len(row)-1]), cursorLine(m))
			Expect(label).NotTo(ContainSubstring("inc-7314-"))
		}
	})

	It("fits 60 columns", func() {
		m := resize(open(demo(), viewer.Match{}, l), 60, 24)
		for _, row := range lines(m)[marker(m)-2 : marker(m)+1] {
			Expect(lipgloss.Width(row)).To(BeNumerically("<=", 60), row)
		}
	})

	It("fits the window when the timeline's name is wide", func() {
		snapshot := fixture()
		snapshot.Timelines[0].Name = "障害対応障害対応障害対応障害対応障害対応障害対応"
		m := resize(open(snapshot, viewer.Match{}, l), 80, 24)
		for _, row := range lines(m)[marker(m)-2 : marker(m)+1] {
			Expect(lipgloss.Width(row)).To(BeNumerically("<=", 80), row)
		}
	})

	It("is built once per snapshot and width", func() {
		m := resize(open(fixture(), viewer.Match{}, l), 80, 24)
		built := stripOf(m)

		for _, k := range []string{"j", "k", "enter"} {
			m, _ = press(m, k)
			Expect(stripOf(m)).To(BeIdenticalTo(built), k)
		}

		Expect(stripOf(resize(m, 100, 36))).NotTo(BeIdenticalTo(built))
		reloaded, cmd := press(m, "r")
		Expect(stripOf(settle(reloaded, cmd))).NotTo(BeIdenticalTo(built))
	})

	Describe("in a combined view", func() {
		shorts := []string{"checkout", "ledger-db", "ledger-v4.12-rollout", "edge-tls", "customer-impact"}
		openAll := func(width, height int) tea.Model {
			l.next = demoOverlay(incAll()...)
			return resize(openOverlay(l.next, l), width, height)
		}
		// laneMarksBetween is the runes of name's lane strictly between the 19:50 and 20:18 columns.
		laneMarksBetween := func(m tea.Model, name string) string {
			GinkgoHelper()
			from, to := markerColumn(jump(m, "Nov 19 19:50")), markerColumn(jump(m, "Nov 19 20:18"))
			Expect(to).To(BeNumerically(">", from+1))
			lane := laneLine(m, name)
			Expect(lane).NotTo(BeEmpty())
			var between []rune
			for c := from + 1; c < to; c++ {
				between = append(between, runeAt(lane, c))
			}
			return string(between)
		}
		// withCheckoutAt2000 is the overlay with one more checkout event, at Nov 19 20:00.
		withCheckoutAt2000 := func() viewer.Snapshot {
			s := demoOverlay(incAll()...)
			i := slices.IndexFunc(s.Events, func(e timeline.Event) bool { return e.TimelineID == s.Timelines[0].ID && e.Seq == 21 })
			Expect(i).To(BeNumerically(">=", 0))
			e := s.Events[i]
			e.ID, e.Seq = "lane-new", 9999
			e.OccurredAt = time.Date(e.OccurredAt.In(newYork()).Year(), 11, 19, 20, 0, 0, 0, newYork()).UTC()
			s.Events = append(s.Events, e)
			slices.SortFunc(s.Events, timeline.CompareEvents)
			return s
		}

		It("gives each of inc-7314-all's five timelines a named lane under a 120-column list, so lanes read without colour", func() {
			m := openAll(listWide(120), 30)
			at := marker(m)
			Expect(at).To(BeNumerically(">", len(shorts)))
			for i, name := range shorts {
				Expect(laneLine(m, name)).NotTo(BeEmpty(), name)
				Expect(lines(m)[at-len(shorts)+i]).To(Equal(laneLine(m, name)), name)
			}
			Expect(lines(m)[at-len(shorts)-1]).To(ContainSubstring("Nov"))
		})

		It("leaves checkout's lane empty between 19:50 and 20:18", func() {
			m := openAll(120, 30)
			Expect(strings.TrimSpace(laneMarksBetween(m, "checkout"))).To(BeEmpty())
			Expect(laneMarksBetween(m, "customer-impact")).To(ContainSubstring("•"))
		})

		It("gives way from lanes to the single row at 120×26", func() {
			m := openAll(120, 26)
			Expect(laneLines(m)).To(BeEmpty())
			Expect(countLine(m)).To(MatchRegexp(`[▁▂▃▄▅▆▇█]`))
		})

		It("keeps the lanes while a wrapped error shows", func() {
			m := openAll(60, 27)
			Expect(laneLines(m)).NotTo(BeEmpty())
			m, _ = press(m, "@")
			m, _ = press(typeText(m, "not a time at all, not even close to one"), "enter")
			Expect(screen(m)).To(ContainSubstring("not a time"))

			Expect(laneLines(resize(m, 60, 27))).NotTo(BeEmpty())
		})

		It("draws no lanes and builds no strip again while fewer than two events have a time", func() {
			l.next = demoOverlay(incAll()...)
			l.next.Events = l.next.Events[:1]
			m := resize(openOverlay(l.next, l), 120, 30)
			Expect(screen(m)).NotTo(ContainSubstring("▲"))
			Expect(lines(m)).To(HaveLen(30))

			built := stripOf(m)
			m, _ = press(m, "b", "b")
			Expect(stripOf(m)).To(BeIdenticalTo(built))
		})

		It("marks the cursor's column in every lane", func() {
			m := jump(openAll(listWide(120), 30), "Nov 19 20:18")
			c, bars := markerColumn(m), 0
			for _, name := range shorts {
				r := runeAt(laneLine(m, name), c)
				Expect(string(r)).To(BeElementOf("│", "•", "━"), name)
				if r == '│' {
					bars++
				}
			}
			Expect(bars).To(BeNumerically(">=", 1))
		})

		It("moves the lanes' cursor column with j", func() {
			m, _ := press(jump(openAll(120, 30), "Nov 19 19:50"), "j")
			c := markerColumn(m)
			found := false
			for _, name := range shorts {
				if i := slices.Index([]rune(laneLine(m, name)), '│'); i >= 0 {
					Expect(i).To(Equal(c), name)
					found = true
				}
			}
			Expect(found).To(BeTrue())
		})

		It("follows r into new events in a lane", func() {
			m := openAll(120, 30)
			l.next = withCheckoutAt2000()
			m, cmd := press(m, "r")
			m = settle(m, cmd)
			Expect(laneMarksBetween(m, "checkout")).To(ContainSubstring("•"))
		})

		It("follows a watched refresh into new events in a lane", func() {
			m := viewer.Watched(openAll(120, 30), withCheckoutAt2000(), nil)
			Expect(laneMarksBetween(m, "checkout")).To(ContainSubstring("•"))
		})

		It("gives 8 timelines lanes and 9 the single row", func() {
			bursty := burstySnapshot()
			bursty.Events = bursty.Events[:200]

			m := resize(openOverlay(spread(bursty, 8), l), 120, 40)
			Expect(laneLines(m)).To(HaveLen(8))

			m = resize(openOverlay(spread(bursty, 9), l), 120, 40)
			Expect(laneLines(m)).To(BeEmpty())
			Expect(countLine(m)).To(MatchRegexp(`[▁▂▃▄▅▆▇█]`))
		})

		It("keeps one space between the lanes' rule and a day's label wherever the label falls", func() {
			for width := 21; width <= 45; width++ {
				m := openAll(width, 30)
				Expect(laneLines(m)).NotTo(BeEmpty(), "width %d", width)
				edge := lines(m)[marker(m)-len(laneLines(m))-1]
				Expect(lipgloss.Width(edge)).To(Equal(width), edge)
				Expect(edge).NotTo(ContainSubstring("─  "), edge)
			}
			m := openAll(26, 30)
			Expect(lines(m)[marker(m)-len(laneLines(m))-1]).To(MatchRegexp(`^─+ Nov 23$`))
		})

		It("fits lanes in 60 columns", func() {
			m := openAll(60, 30)
			Expect(laneLines(m)).NotTo(BeEmpty())
			for _, row := range lines(m)[marker(m)-len(shorts)-1 : marker(m)+1] {
				Expect(lipgloss.Width(row)).To(BeNumerically("<=", 60), row)
			}
		})

		It("builds lanes once per snapshot and axis width", func() {
			m := openAll(80, 30)
			built := stripOf(m)
			for _, k := range []string{"j", "k", "enter"} {
				m, _ = press(m, k)
				Expect(stripOf(m)).To(BeIdenticalTo(built), k)
			}

			single := resize(m, 80, 26)
			Expect(stripOf(single)).NotTo(BeIdenticalTo(built))
			Expect(stripOf(resize(single, 80, 30))).NotTo(BeIdenticalTo(stripOf(single)))

			wide := openAll(120, 30)
			narrow := resize(wide, 97, 26)
			Expect(stripOf(narrow)).NotTo(BeIdenticalTo(stripOf(wide)))
			Expect(laneLines(narrow)).To(BeEmpty())
			Expect(countLine(narrow)).To(MatchRegexp(`[▁▂▃▄▅▆▇█]`))
		})

		It("shows only its own lane for a timeline shown alone", func() {
			m := openAll(120, 30)
			at := marker(m)

			all := l.next
			l.next = alone(all, all.Timelines[0].ID)
			m, cmd := press(m, "1")
			m = settle(m, cmd)
			Expect(laneLines(m)).To(Equal([]string{laneLine(m, "checkout")}))
			Expect(marker(m)).To(Equal(at))
			Expect(lines(m)).To(HaveLen(30))
			Expect(lines(m)[marker(m)-2]).To(ContainSubstring("Nov"))

			l.next = all
			m, cmd = press(m, "0")
			m = settle(m, cmd)
			Expect(laneLines(m)).To(HaveLen(len(shorts)))
			Expect(marker(m)).To(Equal(at))
		})

		It("gives a timeline shown alone its lane where five do not fit", func() {
			m := openAll(120, 26)
			Expect(laneLines(m)).To(BeEmpty())

			all := l.next
			l.next = alone(all, all.Timelines[0].ID)
			m, cmd := press(m, "1")
			m = settle(m, cmd)
			Expect(laneLines(m)).To(Equal([]string{laneLine(m, "checkout")}))

			l.next = all
			m, cmd = press(m, "0")
			m = settle(m, cmd)
			Expect(laneLines(m)).To(BeEmpty())
			Expect(countLine(m)).To(MatchRegexp(`[▁▂▃▄▅▆▇█]`))
		})

		It("draws lanes on the INC-7314 overlay at 80×30", func() {
			matchGolden("strip-lanes", screen(jump(openAll(80, 30), "Nov 19 20:18")))
		})
	})
})

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
