package viewer_test

import (
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/viewer"
)

var _ = Describe("searching", func() {
	var l *loader

	BeforeEach(func() {
		l = &loader{next: fixture()}
	})

	// search opens the search prompt on m, types query and presses enter.
	search := func(m tea.Model, query string) (tea.Model, tea.Cmd) {
		m, _ = press(m, "/")
		return press(typeText(m, query), "enter")
	}

	// status is the status line: the line above the key bar.
	status := func(m tea.Model) string {
		shown := lines(m)
		return strings.TrimSpace(shown[len(shown)-2])
	}

	It("lands on the first match on enter, keeping every event listed and loading nothing", func() {
		m, cmd := search(open(fixture(), viewer.Match{}, l), "ed")

		Expect(cmd).To(BeNil())
		Expect(l.matches).To(BeEmpty())
		Expect(cursorLine(m)).To(HaveSuffix("#2"))
		Expect(status(m)).To(Equal("match 1 of 3"))
		Expect(screen(m)).To(ContainSubstring("5 events"))
	})

	It("steps through the matches with n and N, wrapping and saying so", func() {
		m, _ := search(open(fixture(), viewer.Match{}, l), "ed")

		for _, step := range []struct{ key, seq, says string }{
			{"n", "#3", "match 2 of 3"},
			{"n", "#5", "match 3 of 3"},
			{"n", "#2", "match 1 of 3, wrapped to the first"},
			{"N", "#5", "match 3 of 3, wrapped to the last"},
		} {
			m, _ = press(m, step.key)
			Expect(cursorLine(m)).To(HaveSuffix(step.seq), step.key)
			Expect(status(m)).To(Equal(step.says), step.key)
		}
	})

	It("folds case", func() {
		m, _ := search(open(fixture(), viewer.Match{}, l), "DEPLOY")
		Expect(cursorLine(m)).To(HaveSuffix("#3"))
	})

	It("searches only on enter", func() {
		m, _ := press(open(fixture(), viewer.Match{}, l), "/")
		m = typeText(m, "rolled")

		Expect(cursorLine(m)).To(HaveSuffix("#2"))
		Expect(screen(m)).NotTo(ContainSubstring("match"))
	})

	It("opens an event whose annotation holds the query", func() {
		m, _ := search(open(fixture(), viewer.Match{}, l), "timeout")

		Expect(cursorLine(m)).To(HaveSuffix("#2"))
		Expect(screen(m)).To(ContainSubstring("The heartbeat timeout looks too tight"))
	})

	It("leaves closed an event whose own text holds the query", func() {
		m, _ := search(open(fixture(), viewer.Match{}, l), "rolled")

		Expect(cursorLine(m)).To(HaveSuffix("#3"))
		Expect(strings.Count(screen(m), "Deploy rolled back")).To(Equal(1))
	})

	It("never matches an annotation on the whole timeline", func() {
		m, _ := search(open(fixture(), viewer.Match{}, l), "whole timeline")

		Expect(status(m)).To(Equal(`no match for "whole timeline"`))
		Expect(cursorLine(m)).To(HaveSuffix("#2"))
	})

	It("reads q in the search prompt as text", func() {
		m, cmd := search(open(fixture(), viewer.Match{}, l), "q")

		Expect(cmd).To(BeNil())
		Expect(status(m)).To(Equal(`no match for "q"`))
	})

	It("clears the search on esc", func() {
		m, _ := search(open(fixture(), viewer.Match{}, l), "ed")
		m, _ = press(m, "esc", "n")

		Expect(status(m)).To(Equal("press / to search"))
	})

	It("opens the prompt holding the query, and clears the search given a blank one", func() {
		m, _ := search(open(fixture(), viewer.Match{}, l), "ed")
		m, _ = press(m, "/")
		Expect(screen(m)).To(ContainSubstring("Search: ed"))

		for range len("ed") {
			m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
		}
		m, _ = press(m, "enter", "n")

		Expect(status(m)).To(Equal("press / to search"))
	})

	It("shows n/N in the key bar while a search is open", func() {
		m := open(fixture(), viewer.Match{}, l)
		shown := lines(m)
		Expect(shown[len(shown)-1]).To(HavePrefix("enter expand • s/t/f filter • / search • @ jump • l link • ? keys • q quit"))

		m, _ = search(m, "ed")
		shown = lines(m)
		Expect(shown[len(shown)-1]).To(HavePrefix("enter expand • s/t/f filter • n/N match • @ jump • l link • ? keys • q quit"))
	})

	It("shows n/N and backspace in the key bar while a search is open after following a link", func() {
		m, _ := press(resize(open(chained(), viewer.Match{}, l), 120, 20), "l")
		m, _ = search(m, "e")
		shown := lines(m)
		Expect(shown[len(shown)-1]).To(HavePrefix("enter expand • 1–2 solo • 0 all • s/t/f filter • n/N match • @ jump • bksp back • i overview • ? keys • q quit"))
	})

	It("keeps the search across a reload", func() {
		m, _ := search(open(fixture(), viewer.Match{}, l), "ed")
		m, cmd := press(m, "r")
		m = settle(m, cmd)
		m, _ = press(m, "n")

		Expect(status(m)).To(Equal("match 2 of 3"))
	})

	It("finds the matches again when a filter narrows the list", func() {
		m, _ := search(open(fixture(), viewer.Match{}, l), "ed")
		narrowed := fixture()
		narrowed.Events = narrowed.Events[:1]
		l.next = narrowed
		m, _ = press(m, "f")
		m, cmd := press(typeText(m, "primary"), "enter")
		m = settle(m, cmd)

		m, _ = press(m, "n")
		Expect(status(m)).To(Equal("match 1 of 1, wrapped to the first"))
	})

	It("opens the search empty and the text filter holding its value", func() {
		m := open(fixture(), viewer.Match{Contains: "primary"}, l)

		searching, _ := press(m, "/")
		Expect(screen(searching)).To(MatchRegexp(`(?m)^Search: *$`))

		filtering, _ := press(m, "f")
		Expect(screen(filtering)).To(ContainSubstring("Text contains: primary"))
	})

	It("finds rows removed in #22's evidence on inc-7314-checkout", func() {
		m := open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l)
		count := lines(m)[1]

		m, _ = search(m, "rows removed")

		// #22 is taller than the list, so its row scrolls off to show the matched line.
		Expect(status(m)).To(Equal("match 1 of 1"))
		Expect(screen(m)).To(MatchRegexp(`(?m)^ ◆  ▌ +Rows Removed by Filter: 11048213`))
		matchGolden("search", screen(m))
		Expect(lines(m)[1]).To(Equal(count))
		Expect(lines(m)[1]).To(ContainSubstring("46 events"))
		Expect(l.matches).To(BeEmpty())

		m, _ = press(m, "n")
		Expect(status(m)).To(Equal("match 1 of 1, wrapped to the first"))
		Expect(screen(m)).To(MatchRegexp(`(?m)^ ◆  ▌ +Rows Removed by Filter: 11048213`))
	})

	It("lands on #22 for rows removed on inc-7314-checkout, with its row and match both on screen", func() {
		m, _ := search(resize(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l), 80, 40), "rows removed")

		Expect(cursorLine(m)).To(HaveSuffix("#22"))
		Expect(screen(m)).To(MatchRegexp(`(?m)^ ◆  ▌ +Rows Removed by Filter: 11048213`))

		m, _ = press(m, "n")
		Expect(cursorLine(m)).To(HaveSuffix("#22"))
	})

	It("shows #22's row when landing on it from below for text past a cut evidence line", func() {
		m, _ := press(resize(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l), 80, 20), "G")
		m, _ = search(m, "1802.551")

		Expect(cursorLine(m)).To(HaveSuffix("#22"))
	})

	Describe("its marks", func() {
		// row is the screen line holding seq's row.
		row := func(m tea.Model, seq string) string {
			GinkgoHelper()
			for _, line := range lines(m) {
				if strings.HasSuffix(strings.TrimRight(line, " "), seq) {
					return line
				}
			}
			Fail("no row ends " + seq)
			return ""
		}

		It("puts ◆ in the gutter of each matched row and on each detail line the query shows on", func() {
			m, _ := search(open(fixture(), viewer.Match{}, l), "ed")
			m, _ = press(m, "n")

			Expect(row(m, "#5")).To(HavePrefix(" ◆"))
			Expect(row(m, "#3")).To(HavePrefix("›◆"))
			Expect(row(m, "#1")).To(MatchRegexp(`^. [^◆]`))
			Expect(row(m, "#4")).To(MatchRegexp(`^. [^◆]`))
			Expect(screen(m)).To(MatchRegexp(`(?m)^ ◆  ▌ replSetStepDown called`))
		})

		It("underlines the query on unselected rows and detail lines, but not on the cursor row", func() {
			m, _ := search(open(fixture(), viewer.Match{}, l), "ed")
			m, _ = press(m, "n")
			shown := profiled(m, colorprofile.ANSI)
			underlined := "\x1b[4;4me\x1b[m\x1b[4;4md\x1b[m"

			Expect(shown).To(ContainSubstring("Postmortem draft" + underlined))
			Expect(shown).To(ContainSubstring("replSetStepDown call" + underlined))
			Expect(regexp.MustCompile(`.*#3.*`).FindString(shown)).NotTo(MatchRegexp(`\x1b\[([0-9;]*;)?4(;[0-9;]*)?m`))
		})

		// buried is fixture with a1's match 30 lines down its body.
		buried := func() viewer.Snapshot {
			s := fixture()
			s.Annotations[0].Body = strings.Repeat("filler\n", 30) + "the needle"
			return s
		}

		It("scrolls an annotation's match into view", func() {
			m, _ := search(resize(open(buried(), viewer.Match{}, l), 80, 20), "needle")
			Expect(screen(m)).To(MatchRegexp(`(?m)^ ◆  ▌ the needle`))
		})

		It("keeps to the window at 60 columns", func() {
			m, _ := search(resize(open(buried(), viewer.Match{}, l), 60, 20), "needle")
			shown := lines(m)

			Expect(screen(m)).To(MatchRegexp(`(?m)^ ◆  ▌ the needle`))
			for _, line := range shown {
				Expect(lipgloss.Width(line)).To(BeNumerically("<=", 60), line)
			}
		})

		It("goes with the search on esc", func() {
			m, _ := search(open(fixture(), viewer.Match{}, l), "ed")
			m, _ = press(m, "esc")
			Expect(screen(m)).NotTo(ContainSubstring("◆"))
		})

		It("goes with a search that matches nothing", func() {
			m, _ := search(open(fixture(), viewer.Match{}, l), "ed")
			m, _ = press(m, "/")
			for range len("ed") {
				m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			}
			m, _ = press(typeText(m, "zzz"), "enter")
			Expect(screen(m)).NotTo(ContainSubstring("◆"))

			m, _ = press(m, "j")
			Expect(screen(m)).NotTo(ContainSubstring("◆"))
		})
	})
})
