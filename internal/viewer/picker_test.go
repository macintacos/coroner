package viewer_test

import (
	"context"
	"io"
	"reflect"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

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

func openPicker(notice string) tea.Model {
	m, _ := viewer.NewPicker(viewer.PickOptions{Rows: pickerRows(), Notice: notice, Location: newYork()}).
		Update(tea.WindowSizeMsg{Width: 80, Height: 20})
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

// pickedName is the name of the timeline m picked, or "" when it picked none.
func pickedName(m tea.Model) string {
	GinkgoHelper()
	p, ok := m.(viewer.Picker)
	Expect(ok).To(BeTrue())
	t, _ := p.Picked()
	return t.Name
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
		typeFilter := func(text string) tea.Model {
			m, cmd := press(openPicker(""), "/")
			m, _ = drainMsgs(m, cmd)
			for _, r := range text {
				m, cmd = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
			m, _ = drainMsgs(m, cmd)
			return m
		}

		applied, _ := press(typeFilter("election"), "enter")
		Expect(screen(applied)).To(ContainSubstring("1 of 1 matching “election”"))
		Expect(screen(typeFilter("zzz"))).To(ContainSubstring("nothing matches “zzz”"))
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
		Expect(pickedName(m)).To(Equal("checkout-rollback"))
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
		Expect(pickedName(m)).To(Equal("mongo-outage"))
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
			Expect(pickedName(m)).To(BeEmpty())
		},
		Entry("on q", "q", tea.QuitMsg{}),
		Entry("on esc", "esc", tea.QuitMsg{}),
		Entry("interrupting on ctrl+c", "ctrl+c", tea.InterruptMsg{}),
	)

	Describe("running on a terminal", func() {
		pick := func(keys string) (timeline.Timeline, bool, error) {
			in, typed := io.Pipe()
			DeferCleanup(typed.Close)
			go func() { _, _ = typed.Write([]byte(keys)) }()

			return viewer.Pick(context.Background(), viewer.Terminal{In: in, Out: io.Discard},
				viewer.PickOptions{Rows: pickerRows(), Location: time.UTC})
		}

		It("returns the timeline picked with enter", func() {
			t, ok, err := pick("\r")

			Expect(err).NotTo(HaveOccurred())
			Expect(ok).To(BeTrue())
			Expect(t.Name).To(Equal("db-2-disk-full"))
		})

		It("returns nothing picked on q", func() {
			_, ok, err := pick("q")

			Expect(err).NotTo(HaveOccurred())
			Expect(ok).To(BeFalse())
		})

		It("returns ErrInterrupted on ctrl+c", func() {
			_, _, err := pick("\x03")
			Expect(err).To(MatchError(viewer.ErrInterrupted))
		})
	})
})
