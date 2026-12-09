package viewer_test

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/viewer"
)

// paneEdges are the screen lines of m's pane frame's top and bottom edges. It fails the spec when
// either is missing.
func paneEdges(m tea.Model) (int, int) {
	GinkgoHelper()
	shown := lines(m)
	top := slices.IndexFunc(shown, func(l string) bool { return strings.Contains(l, "╭") })
	bottom := slices.IndexFunc(shown, func(l string) bool { return strings.Contains(l, "╰") })
	Expect(top).To(BeNumerically(">=", 0), "no pane top edge")
	Expect(bottom).To(BeNumerically(">", top), "no pane bottom edge")
	return top, bottom
}

// pane is the pane's lines on m's screen, its edges included, cut from the list beside it.
func pane(m tea.Model) []string {
	GinkgoHelper()
	top, bottom := paneEdges(m)
	shown := lines(m)[top : bottom+1]
	from := lipgloss.Width(strings.SplitN(shown[0], "╭", 2)[0])
	out := make([]string, len(shown))
	for i, l := range shown {
		out[i] = ansi.Cut(l, from, lipgloss.Width(l))
	}
	return out
}

// paneBody is the lines inside the pane's frame, right-trimmed.
func paneBody(m tea.Model) []string {
	GinkgoHelper()
	framed := pane(m)
	body := make([]string, 0, len(framed)-2)
	for _, l := range framed[1 : len(framed)-1] {
		body = append(body, strings.TrimRight(strings.TrimSuffix(strings.TrimPrefix(l, "│"), "│"), " "))
	}
	return body
}

// paneText is the pane's lines joined, its words single-spaced.
func paneText(m tea.Model) string {
	return strings.Join(strings.Fields(strings.Join(paneBody(m), "\n")), " ")
}

// listLines are m's screen lines without the pane: the lines above and below it when it sits
// under the list, or each line cut before it when it sits beside.
func listLines(m tea.Model) []string {
	GinkgoHelper()
	shown := lines(m)
	top, bottom := paneEdges(m)
	from := lipgloss.Width(strings.SplitN(shown[top], "╭", 2)[0])
	if from == 0 {
		return append(slices.Clone(shown[:top]), shown[bottom+1:]...)
	}
	out := slices.Clone(shown)
	for i := top; i <= bottom; i++ {
		out[i] = ansi.Cut(shown[i], 0, from)
	}
	return out
}

// listRowsWith are the list's lines holding want, right-trimmed.
func listRowsWith(m tea.Model, want string) []string {
	GinkgoHelper()
	var rows []string
	for _, line := range listLines(m) {
		if strings.Contains(line, want) {
			rows = append(rows, strings.TrimRight(line, " "))
		}
	}
	Expect(rows).NotTo(BeEmpty())
	return rows
}

// paneRows are the pane's lines holding want, inside its frame.
func paneRows(m tea.Model, want string) []string {
	GinkgoHelper()
	return slices.DeleteFunc(paneBody(m), func(line string) bool { return !strings.Contains(line, want) })
}

// listWide is the window width that gives the list width columns.
func listWide(width int) int {
	if width < viewer.PaneBesideWidth {
		return width
	}
	return 2*width + 1
}

// cellAt is the cell in column c of line.
func cellAt(line string, c int) string { return ansi.Cut(line, c, c+1) }

// tall is detailed with #22's evidence 40 lines long.
func tall() viewer.Snapshot {
	s := detailed()
	var body []string
	for i := range 40 {
		body = append(body, fmt.Sprintf("logline-%02d", i))
	}
	s.Annotations[0].Body = strings.Join(body, "\n")
	return s
}

// tallBoth is tall with #23 carrying a 40-line evidence too.
func tallBoth() viewer.Snapshot {
	s := tall()
	evidence := s.Annotations[0]
	evidence.ID = s.Events[1].ID + "e"
	evidence.EventID = &s.Events[1].ID
	s.Annotations = append(s.Annotations, evidence)
	return s
}

var _ = Describe("the detail pane", func() {
	var l *loader

	BeforeEach(func() {
		l = &loader{}
	})

	It("sits beside the list from 110 columns", func() {
		for _, width := range []int{110, 120} {
			m := resize(open(detailed(), viewer.Match{}, l), width, 24)
			list := width - width/2 - 1
			top, bottom := paneEdges(m)
			shown := lines(m)

			for i := top; i <= bottom; i++ {
				Expect([]string{"╭", "│", "╰"}).To(ContainElement(cellAt(shown[i], list+1)), "line %d at %d columns", i, width)
				Expect(cellAt(shown[i], list)).To(Equal(" "), "line %d at %d columns", i, width)
			}
			text := paneText(m)
			Expect(text).To(ContainSubstring("pg_stat_statements: the top query"))
			Expect(text).To(ContainSubstring("👤 deshawn"))
			Expect(text).To(ContainSubstring("Seq-scan cost"))
		}
	})

	It("sits under the list below 110 columns", func() {
		for _, size := range [][2]int{{109, 24}, {80, 20}, {60, 20}} {
			m := resize(open(detailed(), viewer.Match{}, l), size[0], size[1])
			top, _ := paneEdges(m)
			shown := lines(m)

			Expect(shown[top]).To(HavePrefix("╭"), "at %d columns", size[0])
			Expect(cursorIndex(m)).To(BeNumerically("<", top))
			for _, line := range shown {
				Expect(lipgloss.Width(line)).To(BeNumerically("<=", size[0]))
			}
		}
	})

	It("shows the cursor's event without a key", func() {
		m := open(detailed(), viewer.Match{}, l)

		Expect(pane(m)[0]).To(ContainSubstring("#22"))
	})

	It("follows the cursor", func() {
		m, _ := press(open(detailed(), viewer.Match{}, l), "j")

		Expect(pane(m)[0]).To(ContainSubstring("#23"))
		Expect(paneText(m)).To(ContainSubstring("Patroni promotes db-ledger-1"))
		Expect(paneText(m)).NotTo(ContainSubstring("pg_stat_statements"))
	})

	It("shows each folded copy under its own head", func() {
		m, _ := press(resize(openOverlay(demoOverlay(incAll()...), l), 120, 60), "@")
		m, _ = press(typeText(m, "Nov 19 19:14:40"), "enter")
		Expect(cursorLine(m)).To(ContainSubstring("Status page"))

		shown := strings.Join(pane(m), "\n")
		head := strings.Index(shown, "▍customer-impact #4")
		Expect(head).To(BeNumerically(">", strings.Index(shown, "status.example.com")), "the row event's detail comes first")
		Expect(shown[head:]).To(ContainSubstring("Status page: Investigating"))
	})

	It("scrolls with J and K while the event is taller than it", func() {
		m := open(tall(), viewer.Match{}, l)
		first := pane(m)[1]

		Expect(pane(m)[len(pane(m))-1]).To(ContainSubstring("↓ more"))
		Expect(keyBar(m)).To(ContainSubstring("J/K detail"))

		m, _ = press(m, "J")
		Expect(pane(m)[1]).NotTo(Equal(first))
		m, _ = press(m, "K")
		Expect(pane(m)[1]).To(Equal(first))

		fits := resize(open(detailed(), viewer.Match{}, l), 120, 40)
		Expect(pane(fits)[len(pane(fits))-1]).NotTo(ContainSubstring("↓ more"))
		Expect(keyBar(fits)).NotTo(ContainSubstring("J/K"))
	})

	It("keeps the contrast floors", func() {
		for _, width := range []int{80, 120} {
			m := resize(open(detailedLinked(), viewer.Match{}, l), width, 40)
			expectFloors(profiled(m, colorprofile.ANSI))
		}
	})

	It("wraps an event once per pane width", func() {
		m := resize(open(detailed(), viewer.Match{}, l), 80, 20)
		id := detailed().Events[0].ID
		before := detailOf(m, id)

		m, _ = press(m, "j", "k", "b", "b")
		m = resize(m, 80, 20)
		kept := detailOf(m, id)
		Expect(&kept[0]).To(BeIdenticalTo(&before[0]))

		wide := resize(m, 120, 20)
		after := detailOf(wide, id)
		Expect(after).NotTo(Equal(before))
		for _, line := range after {
			Expect(lipgloss.Width(line)).To(BeNumerically("<=", 120/2-3))
		}
	})

	It("shows a new event from its top after J scrolled the last", func() {
		m, _ := press(open(tallBoth(), viewer.Match{}, l), "J", "J", "J", "j")

		Expect(paneBody(m)[0]).To(ContainSubstring("Patroni promotes"))
	})

	It("shows the event a reload moves the cursor to from its top", func() {
		m, _ := press(open(tallBoth(), viewer.Match{}, l), "J", "J", "J", "J", "J", "J")
		s := tallBoth()
		s.Events = s.Events[1:]
		s.Annotations = s.Annotations[2:]
		s.Attachments = nil

		m = viewer.Watched(m, s, nil)

		Expect(pane(m)[0]).To(ContainSubstring("#23"))
		Expect(paneBody(m)[0]).To(ContainSubstring("Patroni promotes"))
	})

	It("shows the event's top once a taller window has room for all of it", func() {
		s := detailed()
		var body []string
		for i := range 15 {
			body = append(body, fmt.Sprintf("logline-%02d", i))
		}
		s.Annotations[0].Body = strings.Join(body, "\n")
		m := resize(open(s, viewer.Match{}, l), 80, 20)
		for range 40 {
			m, _ = press(m, "J")
		}

		m = resize(m, 120, 60)

		Expect(paneBody(m)[0]).To(ContainSubstring("pg_stat_statements"))
		Expect(paneText(m)).To(ContainSubstring("logline-00"))
	})

	It("draws no taller than a tiny window", func() {
		for _, size := range [][2]int{{80, 6}, {120, 5}} {
			m := resize(open(detailed(), viewer.Match{}, l), size[0], size[1])

			Expect(len(lines(m))).To(BeNumerically("<=", size[1]), "at %d×%d", size[0], size[1])
		}
	})

	It("scrolls each numbered link into the pane when l asks which", func() {
		m, _ := press(at40(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l)), "l")

		var numbers []string
		for _, line := range paneBody(m) {
			if f := strings.Fields(line); len(f) > 0 && (f[0] == "1" || f[0] == "2") {
				numbers = append(numbers, f[0])
			}
		}
		Expect(numbers).To(ContainElements("1", "2"))
	})

	It("keeps the cursor's event across the split width", func() {
		m, _ := press(resize(open(detailed(), viewer.Match{}, l), 120, 24), "j")

		m = resize(resize(m, 80, 24), 120, 24)

		Expect(cursorLine(m)).To(ContainSubstring("Patroni"))
		Expect(pane(m)[0]).To(ContainSubstring("#23"))
	})

	DescribeTable("splits the region between the list and the pane",
		func(width, region int, want viewer.Split) {
			Expect(viewer.SplitFor(width, region)).To(Equal(want))
		},
		Entry("under the list at 60 columns", 60, 20, viewer.Split{ListWidth: 60, ListRows: 10, PaneWidth: 60, PaneRows: 10}),
		Entry("under the list at 80 columns", 80, 17, viewer.Split{ListWidth: 80, ListRows: 9, PaneWidth: 80, PaneRows: 8}),
		Entry("under the list at 109 columns", 109, 20, viewer.Split{ListWidth: 109, ListRows: 10, PaneWidth: 109, PaneRows: 10}),
		Entry("beside the list at 110 columns", 110, 20, viewer.Split{Beside: true, ListWidth: 54, ListRows: 20, PaneWidth: 55, PaneRows: 20}),
		Entry("beside the list at 120 columns", 120, 20, viewer.Split{Beside: true, ListWidth: 59, ListRows: 20, PaneWidth: 60, PaneRows: 20}),
		Entry("under a one-row list when only the edges fit", 80, 3, viewer.Split{ListWidth: 80, ListRows: 1, PaneWidth: 80, PaneRows: 2}),
		Entry("no pane under a list with no room for its edges", 80, 2, viewer.Split{ListWidth: 80, ListRows: 2}),
		Entry("beside the list when only the edges fit", 120, 2, viewer.Split{Beside: true, ListWidth: 59, ListRows: 2, PaneWidth: 60, PaneRows: 2}),
		Entry("no pane beside a list with no room for its edges", 120, 1, viewer.Split{ListWidth: 120, ListRows: 1}),
	)

	DescribeTable("packs the frame's edge",
		func(pieces []string, more bool, width int, want string) {
			edge := viewer.PaneEdge("╰", pieces, more, width, "╯")

			Expect(lipgloss.Width(edge)).To(Equal(width))
			Expect(edge).To(ContainSubstring(want))
		},
		Entry("with every piece where they fit", []string{"2 annotations", "1 link"}, false, 40, "─ 2 annotations · 1 link ─"),
		Entry("dropping the last piece where they do not", []string{"2 annotations", "1 link", "3 files"}, false, 30, "─ 2 annotations · 1 link ─"),
		Entry("cutting the first piece short", []string{"2 annotations"}, false, 14, "─ 2 annot… ─"),
		Entry("as a plain rule where no text fits", []string{"2 annotations"}, false, 5, "╰───╯"),
		Entry("keeping ↓ more, cutting the counts before it", []string{"2 annotations", "1 link"}, true, 24, "─ 2 annota… · ↓ more ─"),
		Entry("keeping ↓ more alone where no count fits", []string{"2 annotations"}, true, 12, "─ ↓ more ─"),
	)

	It("draws the annotated event beside the list at 120 columns", func() {
		matchGolden("detail-120", screen(resize(open(detailed(), viewer.Match{}, l), 120, 24)))
	})
})
