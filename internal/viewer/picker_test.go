package viewer_test

import (
	"context"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/export"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/viewer"
)

// pickerRows lists three timelines, the second of them current.
func pickerRows() []viewer.TimelineRow {
	events := fixture().Events
	return []viewer.TimelineRow{
		{
			Timeline: timeline.Timeline{
				ID: "0199a1b2-0000-7000-8000-000000000010", Name: "mongo-outage", Title: "Primary election storm",
				Refs: []string{"INC-4821", "https://jira.example.com/browse/INC-4821"},
			},
			EventCount: 5, Last: &events[4],
		},
		{
			Timeline: timeline.Timeline{ID: "0199a1b2-0000-7000-8000-000000000020", Name: "db-2-disk-full"},
			Current:  true,
		},
		{
			Timeline: timeline.Timeline{
				ID: "0199a1b2-0000-7000-8000-000000000030", Name: "checkout-rollback", Title: "Checkout deploy rolled back",
				Refs: []string{"INC-4830"},
			},
			EventCount: 1, Last: &events[1],
		},
	}
}

// approximate returns a copy of e marked approximate.
func approximate(e timeline.Event) *timeline.Event {
	e.Approximate = true
	return &e
}

// pickerOverlays saves one overlay, both, over checkout-rollback then mongo-outage.
func pickerOverlays() []timeline.Overlay {
	rows := pickerRows()
	return []timeline.Overlay{{
		ID: "0199a1b2-0000-7000-8000-000000000040", Name: "both",
		TimelineIDs: []string{rows[2].Timeline.ID, rows[0].Timeline.ID},
	}}
}

// pickerFromDemo lists the demo's timelines, inc-7314-checkout current, and its two overlays.
func pickerFromDemo() ([]viewer.TimelineRow, []timeline.Overlay) {
	records := demoRecords()
	var rows []viewer.TimelineRow
	for _, r := range records {
		t, ok := r.(export.Timeline)
		if !ok {
			continue
		}
		row := viewer.TimelineRow{Timeline: t.Domain(), Current: t.Name == "inc-7314-checkout"}
		var evs []timeline.Event
		for _, r := range records {
			if e, ok := r.(export.Event); ok && e.TimelineID == t.ID {
				evs = append(evs, e.Domain())
			}
		}
		slices.SortFunc(evs, timeline.CompareEvents)
		row.EventCount = len(evs)
		if len(evs) > 0 {
			row.Last = &evs[len(evs)-1]
		}
		rows = append(rows, row)
	}

	idByName := map[string]string{}
	for _, r := range rows {
		idByName[r.Timeline.Name] = r.Timeline.ID
	}
	var allIDs []string
	for _, name := range incAll() {
		allIDs = append(allIDs, idByName[name])
	}

	return rows, []timeline.Overlay{
		{ID: "0199a1b2-0000-7000-8000-0000000000f1", Name: "inc-7314", TimelineIDs: []string{allIDs[0], allIDs[1], allIDs[2], allIDs[4]}},
		{ID: "0199a1b2-0000-7000-8000-0000000000f2", Name: "inc-7314-all", TimelineIDs: allIDs},
	}
}

func openPicker(notice string) tea.Model {
	return openPickerAt(notice, 80, 20)
}

func openPickerAt(notice string, width, height int) tea.Model {
	m, _ := viewer.NewPicker(viewer.PickOptions{Rows: pickerRows(), Overlays: pickerOverlays(), Notice: notice, Location: newYork()}).
		Update(tea.WindowSizeMsg{Width: width, Height: height})
	return m
}

// messages runs cmd and the commands of every batch or sequence it returns, and returns their messages.
func messages(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	// tea.Sequence's message type is unexported, so every slice of commands is read as a batch.
	v, batchType := reflect.ValueOf(msg), reflect.TypeFor[tea.BatchMsg]()
	if !v.IsValid() || !v.CanConvert(batchType) {
		return []tea.Msg{msg}
	}
	batch, _ := reflect.TypeAssert[tea.BatchMsg](v.Convert(batchType))
	var msgs []tea.Msg
	for _, c := range batch {
		msgs = append(msgs, messages(c)...)
	}
	return msgs
}

// names are the names of the timelines c acts on.
func names(c viewer.Choice) []string {
	var got []string
	for _, t := range c.Timelines {
		got = append(got, t.Name)
	}
	return got
}

// expectChoice fails unless m was left with action on the timelines named.
func expectChoice(m tea.Model, action viewer.PickAction, want ...string) {
	GinkgoHelper()
	p, ok := m.(viewer.Picker)
	Expect(ok).To(BeTrue())
	Expect(p.Choice().Action).To(Equal(action))
	Expect(names(p.Choice())).To(HaveExactElements(want))
}

// filtered types "/" then text into m's filter.
func filtered(m tea.Model, text string) tea.Model {
	m, cmd := press(m, "/")
	m, _ = drainMsgs(m, cmd)
	for _, r := range text {
		m, cmd = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m, _ = drainMsgs(m, cmd)
	return m
}

// pickerKeyBar is the picker's key bar, its last line.
func pickerKeyBar(m tea.Model) string {
	shown := lines(m)
	return shown[len(shown)-1]
}

// pickerStatusLine is the picker's status line, under its header.
func pickerStatusLine(m tea.Model) string {
	return strings.TrimSpace(lines(m)[1])
}

var _ = Describe("the timeline picker", func() {
	DescribeTable("a row's fields: marker, name, event count, last event, title and refs",
		func(row viewer.TimelineRow, want viewer.PickerColumns) {
			Expect(viewer.PickerFields(row, newYork())).To(Equal(want))
		},
		Entry("marks the current timeline", pickerRows()[1],
			viewer.PickerColumns{Marker: "*", Name: "db-2-disk-full", Events: "0 events", Last: "-", Title: "-", Refs: "-"}),
		Entry("joins refs and counts events", pickerRows()[0],
			viewer.PickerColumns{
				Marker: " ", Name: "mongo-outage", Events: "5 events", Last: "last 2026-09-12", Title: "Primary election storm",
				Refs: "INC-4821, https://jira.example.com/browse/INC-4821",
			}),
		Entry("dates an approximate day-precision last event with ~",
			viewer.TimelineRow{Timeline: timeline.Timeline{Name: "x"}, EventCount: 1, Last: approximate(fixture().Events[4])},
			viewer.PickerColumns{Marker: " ", Name: "x", Events: "1 event", Last: "last ~2026-09-12", Title: "-", Refs: "-"}),
		Entry("counts one event and marks an approximate last event", pickerRows()[2],
			viewer.PickerColumns{
				Marker: " ", Name: "checkout-rollback", Events: "1 event", Last: "last 2026-09-11 ~00:01 EDT", Title: "Checkout deploy rolled back",
				Refs: "INC-4830",
			}),
		Entry("spans an interval last event from its start to its end",
			viewer.TimelineRow{Timeline: timeline.Timeline{Name: "x"}, EventCount: 3, Last: &fixture().Events[2]},
			viewer.PickerColumns{Marker: " ", Name: "x", Events: "3 events", Last: "last 2026-09-11 00:10–00:40 EDT", Title: "-", Refs: "-"}),
		Entry("dates a last event whose own-offset date is not the day it falls on",
			viewer.TimelineRow{Timeline: timeline.Timeline{Name: "x"}, EventCount: 1, Last: &ownOffsetEvents()[2]},
			viewer.PickerColumns{Marker: " ", Name: "x", Events: "1 event", Last: "last 2026-09-11 Sep 12 02:-- +05:30", Title: "-", Refs: "-"}),
		Entry("keeps a title on one line with its control characters shown as text",
			viewer.TimelineRow{Timeline: timeline.Timeline{Name: "x", Title: "Primary\n\tstepped\x1b[2J down"}},
			viewer.PickerColumns{Marker: " ", Name: "x", Events: "0 events", Last: "-", Title: `Primary stepped\x1b[2J down`, Refs: "-"}),
	)

	Describe("its screen", func() {
		It("lists every timeline with the cursor on the current one", func() {
			matchGolden("picker", screen(openPicker("")))
		})

		It("says which layer selects the timeline commands act on", func() {
			matchGolden("picker-notice", screen(openPicker(`CORONER_TIMELINE="mongo-outage" selects the timeline commands act on`)))
		})

		It("marks the timelines to view together", func() {
			m, _ := press(openPicker(""), "up", " ", "down", "down", " ")
			matchGolden("picker-marked", screen(m))
		})

		It("lays the picker out at 60×20", func() {
			matchGolden("picker-60", screen(openPickerAt("", 60, 20)))
		})
	})

	It("views the timeline under the cursor with v", func() {
		m, cmd := press(openPicker(""), "v")

		Expect(cmd()).To(BeAssignableToTypeOf(tea.QuitMsg{}))
		expectChoice(m, viewer.PickView, "db-2-disk-full")
	})

	It("marks timelines with space and views the marked ones together with v, in list order", func() {
		m, cmd := press(openPicker(""), "down", " ", "up", "up", " ", "v")

		Expect(cmd()).To(BeAssignableToTypeOf(tea.QuitMsg{}))
		expectChoice(m, viewer.PickView, "mongo-outage", "checkout-rollback")
	})

	It("unmarks a marked timeline with space", func() {
		m, _ := press(openPicker(""), "down", " ", "up", " ", "down", " ", "v")

		expectChoice(m, viewer.PickView, "db-2-disk-full")
	})

	It("keeps marks through a filter", func() {
		m, _ := press(openPicker(""), " ")
		m, _ = press(filtered(m, "election"), "enter", " ", "v")

		expectChoice(m, viewer.PickView, "mongo-outage", "db-2-disk-full")
	})

	It("types v and space into the filter while filtering", func() {
		m, cmd := press(filtered(openPicker(""), ""), "v", " ")

		Expect(messages(cmd)).NotTo(ContainElement(BeAssignableToTypeOf(tea.QuitMsg{})))
		expectChoice(m, viewer.PickNone)
		Expect(screen(m)).To(ContainSubstring("Filter: v "))
	})

	It("lists saved overlays after the timelines and views one with v", func() {
		m, _ := press(openPicker(""), "G")
		Expect(cursorLine(m)).To(MatchRegexp(`both\s+overlay of checkout-rollback, mongo-outage`))

		m, cmd := press(m, "v")
		Expect(cmd()).To(BeAssignableToTypeOf(tea.QuitMsg{}))
		expectChoice(m, viewer.PickView, "checkout-rollback", "mongo-outage")
	})

	It("views the marked timelines with v even with the cursor on an overlay", func() {
		m, _ := press(openPicker(""), " ", "G", "v")

		expectChoice(m, viewer.PickView, "db-2-disk-full")
	})

	DescribeTable("lists no overlay none of whose timelines is a row",
		func(ids ...string) {
			overlay := timeline.Overlay{ID: "0199a1b2-0000-7000-8000-000000000050", Name: "hollow", TimelineIDs: ids}
			m, _ := viewer.NewPicker(viewer.PickOptions{Rows: pickerRows(), Overlays: []timeline.Overlay{overlay}, Location: newYork()}).
				Update(tea.WindowSizeMsg{Width: 80, Height: 20})

			Expect(screen(m)).NotTo(ContainSubstring("hollow"))
			Expect(pickerStatusLine(m)).To(Equal("2 of 3"))
		},
		Entry("with no timelines"),
		Entry("with timelines that are no row's", "0199a1b2-0000-7000-8000-000000000099"),
	)

	DescribeTable("says enter and space act on timelines on an overlay row",
		func(key string) {
			m, cmd := press(openPicker(""), "G", key)

			Expect(messages(cmd)).NotTo(ContainElement(BeAssignableToTypeOf(tea.QuitMsg{})))
			expectChoice(m, viewer.PickNone)
			Expect(pickerStatusLine(m)).To(Equal("enter and space act on timelines, not overlays"))
			m, _ = press(m, "k")
			Expect(pickerStatusLine(m)).To(Equal("3 of 4"))
		},
		Entry("on enter", "enter"),
		Entry("on space", " "),
	)

	It("counts the marked timelines", func() {
		m, _ := press(openPicker(""), " ", "down", " ")

		Expect(pickerStatusLine(m)).To(Equal("3 of 4 · 2 marked"))
	})

	It("fits 60×20", func() {
		s := screen(openPickerAt("", 60, 20))

		lines := strings.Split(s, "\n")
		Expect(lines).To(HaveLen(20))
		for _, line := range lines {
			Expect(lipgloss.Width(line)).To(BeNumerically("<=", 60), line)
		}
		Expect(lines[len(lines)-1]).To(SatisfyAll(
			ContainSubstring("v view"), ContainSubstring("space mark"), ContainSubstring("? keys"), HaveSuffix("q quit"),
		))
	})

	It("keeps the window's height with the full key list open at 120×36", func() {
		rows, overlays := pickerFromDemo()
		m, _ := viewer.NewPicker(viewer.PickOptions{Rows: rows, Overlays: overlays, Location: newYork()}).
			Update(tea.WindowSizeMsg{Width: 120, Height: 36})

		m, _ = press(m, "?")

		Expect(lines(m)).To(HaveLen(36))
		for _, line := range lines(m) {
			Expect(lipgloss.Width(line)).To(BeNumerically("<=", 120), line)
		}
		Expect(screen(m)).To(SatisfyAll(ContainSubstring("next page"), ContainSubstring("? close")))
	})

	It("names each filter key beside a one-word action", func() {
		typing := filtered(openPicker(""), "election")
		Expect(pickerKeyBar(typing)).To(ContainSubstring("enter apply"))

		applied, _ := press(typing, "enter")
		Expect(pickerKeyBar(applied)).To(SatisfyAll(ContainSubstring("esc clear"), HaveSuffix("q quit")))
	})

	It("draws the cursor row in reverse video across the window on both its lines", func() {
		var band []string
		for line := range strings.SplitSeq(openPicker("").View().Content, "\n") {
			if _, reversed, found := strings.Cut(line, "\x1b[7m"); found {
				run, _, _ := strings.Cut(reversed, "\x1b[m")
				band = append(band, run)
			}
		}

		Expect(band).To(HaveLen(2))
		for _, run := range band {
			Expect(ansi.StringWidth(run)).To(Equal(80), run)
		}
	})

	It("sets a mark apart from the current timeline's *", func() {
		m, _ := press(openPicker(""), " ")

		Expect(cursorLine(m)).To(HavePrefix("› ◆ * db-2-disk-full"))
	})

	It("shows every row's title, refs, event count and last event, however long a name", func() {
		long := viewer.TimelineRow{
			Timeline: timeline.Timeline{
				Name: "payments-api-latency-regression-after-connection-pool-resize-eu1", Title: "Pool resize starved checkout",
				Refs: []string{"INC-4840"},
			},
			EventCount: 2, Last: &fixture().Events[2],
		}
		m, _ := viewer.NewPicker(viewer.PickOptions{Rows: append(pickerRows(), long), Location: newYork()}).
			Update(tea.WindowSizeMsg{Width: 80, Height: 20})

		s := screen(m)
		Expect(s).To(ContainSubstring("payments-api-latency-regression-after-connection-pool-resize-eu1  Pool"))
		for _, field := range []string{
			"Primary election storm", "5 events", "last 2026-09-12", "INC-4821",
			"Checkout deploy rolled back", "1 event", "last 2026-09-11 ~00:01 EDT", "INC-4830",
			"2 events", "last 2026-09-11 00:10–00:40 EDT", "INC-4840",
		} {
			Expect(s).To(ContainSubstring(field))
		}
	})

	It("sets each timeline's details two cells in from its name", func() {
		lines := strings.Split(screen(openPicker("")), "\n")
		column := func(prefix string) int {
			for _, line := range lines {
				if before, _, found := strings.Cut(line, prefix); found {
					return lipgloss.Width(before)
				}
			}
			Fail("no line holds " + prefix)
			return 0
		}

		Expect(column("5 events")).To(Equal(column("mongo-outage") + 2))
		Expect(column("0 events")).To(Equal(column("db-2-disk-full") + 2))
	})

	It("counts the cursor's position in place of page dots", func() {
		m, _ := viewer.NewPicker(viewer.PickOptions{Rows: pickerRows(), Location: newYork()}).
			Update(tea.WindowSizeMsg{Width: 80, Height: 10})

		Expect(screen(m)).To(ContainSubstring("2 of 3"))
	})

	It("says how many rows match a filter", func() {
		// Typing filters through a command; enter on a filter matching nothing drops it.
		typeFilter := func(text string) tea.Model { return filtered(openPicker(""), text) }

		applied, _ := press(typeFilter("election"), "enter")
		Expect(screen(applied)).To(ContainSubstring("1 of 1 matching “election”"))
		Expect(screen(typeFilter("zzz"))).To(ContainSubstring("nothing matches “zzz”"))
		Expect(pickerStatusLine(typeFilter(""))).To(Equal("1 of 4"))
	})

	It("cuts a title only at the window's edge", func() {
		title := strings.Repeat("t", 60)
		row := viewer.TimelineRow{Timeline: timeline.Timeline{Name: "x", Title: title}}
		m, _ := viewer.NewPicker(viewer.PickOptions{Rows: []viewer.TimelineRow{row}, Location: newYork()}).
			Update(tea.WindowSizeMsg{Width: 120, Height: 20})

		Expect(screen(m)).To(ContainSubstring(title))
	})

	It("marks the cursor row with › on its first line only", func() {
		Expect(regexp.MustCompile(`(?m)^›`).FindAllString(screen(openPicker("")), -1)).To(HaveLen(1))
	})

	It("opens with the cursor on the current timeline", func() {
		Expect(cursorLine(openPicker(""))).To(MatchRegexp(`\*\s+db-2-disk-full`))
	})

	It("picks the timeline under the cursor on enter", func() {
		m, cmd := press(openPicker(""), "down", "enter")

		Expect(cmd()).To(BeAssignableToTypeOf(tea.QuitMsg{}))
		expectChoice(m, viewer.PickUse, "checkout-rollback")
	})

	It("narrows the rows to the name or title typed after /", func() {
		m, cmd := press(openPicker(""), "/")
		m, _ = drainMsgs(m, cmd)
		for _, r := range "election" {
			m, cmd = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		m, _ = drainMsgs(m, cmd)
		m, _ = press(m, "enter")

		Expect(screen(m)).NotTo(ContainSubstring("db-2-disk-full"))
		m, _ = press(m, "enter")
		expectChoice(m, viewer.PickUse, "mongo-outage")
	})

	It("types q into the filter rather than quitting", func() {
		m, cmd := press(openPicker(""), "/")
		m, _ = drainMsgs(m, cmd)
		_, cmd = press(m, "q")

		Expect(messages(cmd)).NotTo(ContainElement(BeAssignableToTypeOf(tea.QuitMsg{})))
	})

	DescribeTable("leaves without picking",
		func(key string, want any) {
			m, cmd := press(openPicker(""), key)

			Expect(cmd()).To(BeAssignableToTypeOf(want))
			expectChoice(m, viewer.PickNone)
		},
		Entry("on q", "q", tea.QuitMsg{}),
		Entry("on esc", "esc", tea.QuitMsg{}),
		Entry("interrupting on ctrl+c", "ctrl+c", tea.InterruptMsg{}),
	)

	Describe("running on a terminal", func() {
		pick := func(keys string) (viewer.Choice, error) {
			in, typed := io.Pipe()
			DeferCleanup(typed.Close)
			go func() { _, _ = typed.Write([]byte(keys)) }()

			return viewer.Pick(context.Background(), viewer.Terminal{In: in, Out: io.Discard},
				viewer.PickOptions{Rows: pickerRows(), Location: time.UTC})
		}

		DescribeTable("returns how the picker was left",
			func(keys string, action viewer.PickAction, want ...string) {
				c, err := pick(keys)

				Expect(err).NotTo(HaveOccurred())
				Expect(c.Action).To(Equal(action))
				Expect(names(c)).To(HaveExactElements(want))
			},
			Entry("using the timeline under the cursor on enter", "\r", viewer.PickUse, "db-2-disk-full"),
			Entry("viewing the timeline under the cursor on v", "v", viewer.PickView, "db-2-disk-full"),
			Entry("with nothing on q", "q", viewer.PickNone),
		)

		It("returns ErrInterrupted on ctrl+c", func() {
			_, err := pick("\x03")
			Expect(err).To(MatchError(viewer.ErrInterrupted))
		})
	})
})
