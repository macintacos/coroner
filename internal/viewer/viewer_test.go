package viewer_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"image/color"
	"io"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/icons"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
	"github.com/macintacos/coroner/internal/viewer"
)

func utc(day, hour, minute, second int) time.Time {
	return time.Date(2026, 9, day, hour, minute, second, 0, time.UTC)
}

// fixture is a timeline whose events cross two midnights in America/New_York, with gaps above
// and below the viewer's threshold, an approximate event, an interval and a day-precision event.
func fixture() viewer.Snapshot {
	offset := -4 * 60 * 60
	ended := utc(11, 4, 40, 0)
	stepdown := "0199a1b2-0000-7000-8000-000000000002"
	return viewer.Snapshot{
		Timelines: []timeline.Timeline{
			{ID: "0199a1b2-0000-7000-8000-000000000000", Name: "mongo-outage", Title: "Primary election storm"},
		},
		Events: []timeline.Event{
			{
				ID: stepdown, Seq: 2, OccurredAt: utc(11, 3, 14, 7), Precision: timeline.PrecisionSecond,
				Source: new("mongod"), Tags: []string{"election", "phase:detect"}, Text: "Primary stepped down",
			},
			{
				ID: "0199a1b2-0000-7000-8000-000000000001", Seq: 1, OccurredAt: utc(11, 4, 1, 0), Precision: timeline.PrecisionMinute,
				Approximate: true, Source: new("slack"), Text: "Pager fires for db-2",
			},
			{
				ID: "0199a1b2-0000-7000-8000-000000000004", Seq: 4, OccurredAt: utc(11, 4, 10, 0), Precision: timeline.PrecisionMinute,
				EndedAt: &ended, Source: new("mongod"), Text: "Replica lag above 30s",
			},
			{
				ID: "0199a1b2-0000-7000-8000-000000000003", Seq: 3, OccurredAt: utc(11, 4, 42, 30), Precision: timeline.PrecisionSecond,
				Text: "Deploy rolled back",
			},
			{
				ID: "0199a1b2-0000-7000-8000-000000000005", Seq: 5, OccurredAt: utc(12, 4, 0, 0), OccurredOffset: &offset,
				Precision: timeline.PrecisionDay, Tags: []string{"phase:review"}, Text: "Postmortem drafted",
			},
		},
		Annotations: []timeline.Annotation{
			{
				ID: "a1", EventID: &stepdown, Kind: timeline.AnnotationEvidence, Body: "replSetStepDown called\nterm 12 -> 13",
				Source: new("mongod"), Author: new("julian"),
			},
			{ID: "a2", EventID: &stepdown, Kind: timeline.AnnotationComment, Body: "The heartbeat timeout looks too tight", Author: new("julian")},
			{ID: "a3", Kind: timeline.AnnotationComment, Body: "On the whole timeline, so never under an event"},
		},
	}
}

// ownOffsetEvents are E2, E3, E13 and E11 of timetext's fixture in domain order: a UTC day New
// York files under the previous day, an hour at +05:30, one whose own date is the next day, and a
// minute interval crossing midnight UTC.
func ownOffsetEvents() []timeline.Event {
	ist, zero := 5*60*60+30*60, 0
	end := utc(12, 0, 0, 0)
	crossEnd := utc(12, 0, 20, 0)
	return []timeline.Event{
		{ID: "e2", Seq: 2, OccurredAt: utc(11, 0, 0, 0), OccurredOffset: &zero, Precision: timeline.PrecisionDay, EndedAt: &end, Text: "E2"},
		{ID: "e3", Seq: 3, OccurredAt: utc(11, 4, 30, 0), OccurredOffset: &ist, Precision: timeline.PrecisionHour, Text: "E3"},
		{ID: "e13", Seq: 13, OccurredAt: utc(11, 20, 30, 0), OccurredOffset: &ist, Precision: timeline.PrecisionHour, Text: "E13"},
		{ID: "e11", Seq: 11, OccurredAt: utc(11, 23, 50, 0), OccurredOffset: &zero, Precision: timeline.PrecisionMinute, EndedAt: &crossEnd, Text: "E11"},
	}
}

// overlay is two timelines read as one chronology, in timeline.CompareEvents order: their events
// interleave, both name the source mongod, and the second timeline's name is wider than the
// timeline column.
func overlay() viewer.Snapshot {
	failover, latency := "0199a1b2-0000-7000-8000-0000000000a0", "0199a1b2-0000-7000-8000-0000000000b0"
	event := func(id, timelineID string, seq int64, at time.Time, source, text string) timeline.Event {
		return timeline.Event{
			ID: id, TimelineID: timelineID, Seq: seq, OccurredAt: at, Precision: timeline.PrecisionSecond, Source: new(source), Text: text,
		}
	}
	return counted(viewer.Snapshot{
		Timelines: []timeline.Timeline{
			{ID: failover, Name: "mongo-failover", Title: "Primary failover"},
			{ID: latency, Name: "checkout-latency-regression", Title: "Checkout latency"},
		},
		Events: []timeline.Event{
			event("0199a1b2-0000-7000-8000-0000000000b1", latency, 1, utc(11, 3, 13, 30), "grafana", "Checkout p99 at 4 s"),
			event("0199a1b2-0000-7000-8000-0000000000a1", failover, 1, utc(11, 3, 14, 7), "mongod", "Primary stepped down"),
			event("0199a1b2-0000-7000-8000-0000000000b2", latency, 2, utc(11, 3, 14, 7), "mongod", "Slow query on checkout.orders"),
			event("0199a1b2-0000-7000-8000-0000000000a2", failover, 2, utc(11, 3, 15, 0), "mongod", "New primary elected"),
		},
	})
}

// counted is s with EventCounts tallying its events by timeline, as Load counts them.
func counted(s viewer.Snapshot) viewer.Snapshot {
	s.EventCounts = map[string]int{}
	for _, e := range s.Events {
		s.EventCounts[e.TimelineID]++
	}
	return s
}

// alone is s as Load reads it showing only the timeline timelineID: every timeline and count kept,
// every event in Unfiltered, and only that timeline's in Events.
func alone(s viewer.Snapshot, timelineID string) viewer.Snapshot {
	s.Unfiltered = s.Events
	s.Events = slices.DeleteFunc(slices.Clone(s.Events), func(e timeline.Event) bool { return e.TimelineID != timelineID })
	return s
}

// badged is a timeline whose events each carry one evidence annotation, one comment and one
// attachment, with the source and text each event of events has.
func badged(events ...timeline.Event) viewer.Snapshot {
	s := viewer.Snapshot{Timelines: []timeline.Timeline{{ID: "0199a1b2-0000-7000-8000-0000000000c0", Name: "badged", Title: "Badged"}}}
	for i, e := range events {
		id := fmt.Sprintf("0199a1b2-0000-7000-8000-0000000001%02d", i)
		e.ID, e.TimelineID, e.Precision = id, s.Timelines[0].ID, timeline.PrecisionSecond
		s.Events = append(s.Events, e)
		s.Annotations = append(s.Annotations,
			timeline.Annotation{ID: id + "e", EventID: &id, Kind: timeline.AnnotationEvidence, Body: "seen"},
			timeline.Annotation{ID: id + "c", EventID: &id, Kind: timeline.AnnotationComment, Body: "noted"},
		)
		s.Attachments = append(s.Attachments, timeline.Attachment{
			ID: id + "a", Owner: timeline.AttachmentOwner{EventID: &id}, Filename: "log.txt", MIME: "text/plain", Size: 1,
		})
	}
	return s
}

// wide is a timeline of #1 and #12 a minute apart, each with 300 cells of text, a source wider than
// any cap, and one of each badge, so the badges take 8 cells and the seq 3.
func wide() viewer.Snapshot {
	text, source := strings.Repeat("x", 300), "db-ledger-2/postgres-primary"
	return badged(
		timeline.Event{Seq: 1, OccurredAt: utc(11, 3, 0, 0), Source: &source, Text: text},
		timeline.Event{Seq: 12, OccurredAt: utc(11, 3, 1, 0), Source: &source, Text: text},
	)
}

// pgStatStatements is evidence whose lines start indented and whose second is wider than 80 columns.
const pgStatStatements = ` calls  | total_exec_time | mean_exec_time | query
 48211  | 171840331.2     | 3564.4         | SELECT id, line_item_id, amount_minor, currency, reason FROM tax_adjustments WHERE order_id = $1 ...`

const (
	detailedText = "pg_stat_statements: the top query is the tax_adjustments lookup by order_id, a seq scan over 11M rows"
	detailedURL  = "https://example.slack.com/archives/C07INC7314/p1732065510112"
)

// detailed is a timeline of #22, an interval to the millisecond with a URL, an author, tags stored
// out of order, evidence, an agent's comment and an attachment, and #23, recorded at +01:00.
func detailed() viewer.Snapshot {
	timelineID := "0199a1b2-0000-7000-8000-0000000000d0"
	a, b := "0199a1b2-0000-7000-8000-0000000000d1", "0199a1b2-0000-7000-8000-0000000000d2"
	est, cet := -5*60*60, 60*60
	ended := time.Date(2026, 11, 20, 2, 54, 30, 112e6, time.UTC)
	return viewer.Snapshot{
		Timelines: []timeline.Timeline{{ID: timelineID, Name: "inc-7314-checkout", Title: "Checkout failures"}},
		Events: []timeline.Event{
			{
				ID: a, TimelineID: timelineID, Seq: 22, OccurredAt: time.Date(2026, 11, 20, 1, 18, 30, 112e6, time.UTC),
				OccurredOffset: &est, Precision: timeline.PrecisionMillisecond, EndedAt: &ended,
				Source: new("slack"), Author: new("deshawn"), URL: new(detailedURL),
				Tags: []string{"db", "phase:triage", "cause:root", "query"}, Text: detailedText,
			},
			{
				ID: b, TimelineID: timelineID, Seq: 23, OccurredAt: time.Date(2026, 11, 20, 13, 12, 0, 0, time.UTC),
				OccurredOffset: &cet, Precision: timeline.PrecisionSecond, Source: new("patroni"),
				Text: "Patroni promotes db-ledger-1; writes resume",
			},
		},
		Annotations: []timeline.Annotation{
			{
				ID: a + "e", EventID: &a, Kind: timeline.AnnotationEvidence, Body: pgStatStatements,
				Source: new("db-ledger-2/postgres"), Author: new("priya"),
			},
			{
				ID: a + "c", EventID: &a, Kind: timeline.AnnotationComment, Author: new("claude"),
				Body: "Seq-scan cost tracks the table's growth, about 1.1M rows an hour since the 10:05 promotion, " +
					"which matches the p99 slope in checkout-p99.png from 19:03.",
			},
		},
		Attachments: []timeline.Attachment{
			{ID: a + "a", Owner: timeline.AttachmentOwner{EventID: &a}, Filename: "p99.png", MIME: "image/png", Size: 184000},
		},
	}
}

// detailedLinked is detailed with #22 the same as inc-db#4, a timeline not open.
func detailedLinked() viewer.Snapshot {
	s := detailed()
	from := s.Events[0]
	s.Links = []timeline.LinkEnds{{
		Link: timeline.Link{ID: "l1", FromEventID: from.ID, ToEventID: "far", Kind: timeline.LinkSameAs, CreatedAt: from.OccurredAt},
		From: timeline.LinkEnd{EventID: from.ID, TimelineID: from.TimelineID, TimelineName: "inc-7314-checkout", Seq: from.Seq, Text: from.Text},
		To:   timeline.LinkEnd{EventID: "far", TimelineID: "far-timeline", TimelineName: "inc-db", Seq: 4, Text: "db fails over"},
	}}

	return s
}

// commented is detailed with body as #22's only annotation, a comment, and no attachment.
func commented(body string) viewer.Snapshot {
	s := detailed()
	s.Annotations = []timeline.Annotation{{ID: "c", EventID: &s.Events[0].ID, Kind: timeline.AnnotationComment, Body: body}}
	s.Attachments = nil

	return s
}

// expectShownVisibly expects each of words followed by visible on m's screen, and none of raw in
// what m sends the terminal.
func expectShownVisibly(m tea.Model, words []string, visible string, raw []string) {
	GinkgoHelper()
	for _, word := range words {
		Expect(screen(m)).To(ContainSubstring(word + visible))
	}
	for _, r := range raw {
		Expect(m.View().Content).NotTo(ContainSubstring(r))
	}
}

// resized is m in a window width columns wide.
func resized(m tea.Model, width int) tea.Model {
	m, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: 20})
	return m
}

// eventRows are the lines of m's screen holding want, right-trimmed. It fails the spec when none does.
func eventRows(m tea.Model, want string) []string {
	GinkgoHelper()
	var rows []string
	for line := range strings.SplitSeq(screen(m), "\n") {
		if strings.Contains(line, want) {
			rows = append(rows, strings.TrimRight(line, " "))
		}
	}
	Expect(rows).NotTo(BeEmpty())
	return rows
}

// sgrBefore returns the parameters of the SGR sequence that styles the last occurrence of text in
// shown, or "" when none does. It fails the spec when shown lacks text.
func sgrBefore(shown, text string) string {
	GinkgoHelper()
	Expect(shown).To(ContainSubstring(text))
	matches := regexp.MustCompile(`\x1b\[([0-9;]*)m[^\x1b\n]*`+regexp.QuoteMeta(text)).FindAllStringSubmatch(shown, -1)
	if matches == nil {
		return ""
	}
	return matches[len(matches)-1][1]
}

// expectFloors fails unless every SGR in shown keeps the contrast floors: nothing faint, bold
// only on a loud gap's line and label, and a foreground colour only on a gap's line or ┆, a strip
// silence's dots, evidence's ▌, a timeline's ▍ or ▯, or a strip lane's • and ━.
func expectFloors(shown string) {
	GinkgoHelper()
	for _, sgr := range regexp.MustCompile(`\x1b\[([0-9;]*)m([^\x1b\n]*)(\x1b\[0?m)?`).FindAllStringSubmatch(shown, -1) {
		params, text := strings.Split(sgr[1], ";"), sgr[2]
		if text == "" && sgr[3] != "" {
			continue // lipgloss.StyleRanges reopens a line's style just before its reset
		}
		Expect(params).NotTo(ContainElement("2"), "faint before %q", text)
		if slices.Contains(params, "1") {
			Expect(text).To(MatchRegexp(`^(─+|[0-9][0-9dhms]* · nothing (recorded|in \S+))$`), "bold before %q", text)
		}
		if slices.ContainsFunc(params, func(p string) bool { return regexp.MustCompile(`^(3[0-7]|9[0-7])$`).MatchString(p) }) {
			Expect(text == "▌" || text == "▍" || text == "▯" || regexp.MustCompile(`^(─+|·+|┆|[•━]+)$`).MatchString(text)).
				To(BeTrue(), "foreground %v before %q", params, text)
		}
	}
}

// profiled is m's view as a terminal with profile shows it.
func profiled(m tea.Model, profile colorprofile.Profile) string {
	var b bytes.Buffer
	w := &colorprofile.Writer{Forward: &b, Profile: profile}
	_, err := w.Write([]byte(m.View().Content))
	Expect(err).NotTo(HaveOccurred())
	return b.String()
}

func newYork() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	Expect(err).NotTo(HaveOccurred())
	return loc
}

// loader is a Load that records every match it gets and answers with the snapshot next holds.
type loader struct {
	matches []viewer.Match
	next    viewer.Snapshot
	err     error
}

func (l *loader) load(match viewer.Match) (viewer.Snapshot, error) {
	l.matches = append(l.matches, match)
	return l.next, l.err
}

func open(snapshot viewer.Snapshot, match viewer.Match, l *loader) tea.Model {
	return openOptions(viewer.Options{Snapshot: snapshot, Match: match}, l)
}

// openOverlay opens snapshot as the saved overlay inc-7314-all.
func openOverlay(snapshot viewer.Snapshot, l *loader) tea.Model {
	return openOptions(viewer.Options{Snapshot: snapshot, Overlay: "inc-7314-all"}, l)
}

// openOptions opens opts at 80×20 in America/New_York at a fixed clock, loading through l.
func openOptions(opts viewer.Options, l *loader) tea.Model {
	opts.Load = l.load
	if opts.Open == nil {
		opts.Open = func(string, []byte) error { return nil }
	}
	opts.Location = newYork()
	opts.ZoneLabel = "America/New_York"
	opts.Now = func() time.Time { return utc(12, 21, 30, 0) }
	next, _ := viewer.New(opts).Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	return next
}

// openIcons is open drawing set's icons.
func openIcons(snapshot viewer.Snapshot, l *loader, set icons.Set) tea.Model {
	return openOptions(viewer.Options{Snapshot: snapshot, Icons: set}, l)
}

func keyPress(name string) tea.KeyPressMsg {
	switch name {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "pgup":
		return tea.KeyPressMsg{Code: tea.KeyPgUp}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "ctrl+d":
		return tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	case "ctrl+u":
		return tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	}
	r := []rune(name)[0]
	return tea.KeyPressMsg{Code: r, Text: name}
}

// press sends each key, and returns the model and the command the last one gave.
func press(m tea.Model, keys ...string) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	for _, k := range keys {
		m, cmd = m.Update(keyPress(k))
	}
	return m, cmd
}

// typeText sends text one character at a time.
func typeText(m tea.Model, text string) tea.Model {
	for _, r := range text {
		m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

// settle runs cmd and hands its message back to m.
func settle(m tea.Model, cmd tea.Cmd) tea.Model {
	GinkgoHelper()
	Expect(cmd).NotTo(BeNil())
	m, _ = m.Update(cmd())
	return m
}

// screen is m's view with every escape sequence stripped, as a no-color terminal shows it.
func screen(m tea.Model) string {
	var b bytes.Buffer
	w := &colorprofile.Writer{Forward: &b, Profile: colorprofile.NoTTY}
	_, err := w.Write([]byte(m.View().Content))
	Expect(err).NotTo(HaveOccurred())
	return b.String()
}

func cursorLine(m tea.Model) string {
	return regexp.MustCompile(`(?m)^›.*$`).FindString(screen(m))
}

// cursorIndex is the screen line the cursor row is on.
func cursorIndex(m tea.Model) int {
	return slices.IndexFunc(lines(m), func(l string) bool { return strings.HasPrefix(l, "›") })
}

// detailOf is the detail lines m's cache holds for the event id.
func detailOf(m tea.Model, id string) []string {
	GinkgoHelper()
	model, ok := m.(viewer.Model)
	Expect(ok).To(BeTrue())
	return viewer.DetailLines(model, id)
}

var _ = Describe("the viewer", func() {
	var l *loader

	// controlCharacters are one of each kind of control character: the text stored, how it shows,
	// and the raw sequences that must never reach the terminal.
	controlCharacters := []TableEntry{
		Entry("CSI", "\x1b[2J", `\x1b[2J`, []string{"\x1b[2J"}),
		Entry("OSC", "\x1b]52;c;aGk=\x07", `\x1b]52;c;aGk=\x07`, []string{"\x1b]52"}),
		Entry("C0", "\b", `\x08`, []string{"\b"}),
		Entry("C1", "\u009b", `\u009b`, []string{"\u009b"}),
		Entry("DEL", "\x7f", `\x7f`, []string{"\x7f"}),
	}

	BeforeEach(func() {
		l = &loader{next: fixture()}
	})

	Describe("its styles", func() {
		It("keeps faint off every style, bold off all but the gap's, and colour on glyph styles alone", func() {
			all, fieldCount := viewer.Styles()
			glyphs := map[string]bool{"gap": true, "evidence": true} // the gap's ── line, evidence's ▌

			Expect(fieldCount).To(Equal(6), "styles has a field Styles misses: add it to Styles in export_test.go")
			for name, s := range all {
				Expect(s.GetFaint()).To(BeFalse(), name)
				Expect(s.GetBold()).To(Equal(name == "gap"), name)
				tinted := glyphs[name] || strings.HasPrefix(name, "timelineStyles[")
				if tinted {
					Expect(s.GetForeground()).NotTo(Equal(color.Color(lipgloss.NoColor{})), name)
				} else {
					Expect(s.GetForeground()).To(Equal(color.Color(lipgloss.NoColor{})), name)
				}
			}
		})

		It("colours timelines blue, magenta, cyan, green and yellow, never red or a bright slot", func() {
			all, _ := viewer.Styles()

			want := []color.Color{lipgloss.Blue, lipgloss.Magenta, lipgloss.Cyan, lipgloss.Green, lipgloss.Yellow}
			for i, c := range want {
				Expect(all[fmt.Sprintf("timelineStyles[%d]", i)].GetForeground()).To(Equal(c), "timelineStyles[%d]", i)
			}
			Expect(all).NotTo(HaveKey(fmt.Sprintf("timelineStyles[%d]", len(want))))
		})
	})

	DescribeTable("keeps every screen to the contrast floors",
		func(m func(l *loader) tea.Model) {
			expectFloors(profiled(m(l), colorprofile.ANSI))
		},
		Entry("the list", func(l *loader) tea.Model { return open(fixture(), viewer.Match{}, l) }),
		Entry("gaps of every tier", func(l *loader) tea.Model { return open(gapTiers(), viewer.Match{}, l) }),
		Entry("an expanded event", func(l *loader) tea.Model {
			m, _ := press(open(fixture(), viewer.Match{}, l), "enter")
			return m
		}),
		Entry("the whole event expanded", func(l *loader) tea.Model {
			m, _ := press(open(detailed(), viewer.Match{}, l), "enter")
			return m
		}),
		Entry("an open filter prompt's matches", func(l *loader) tea.Model {
			m, _ := press(open(demo(), viewer.Match{}, l), "t", "c", "a", "u")
			return m
		}),
		Entry("an expanded event's links", func(l *loader) tea.Model {
			return expand22(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l))
		}),
		Entry("a followed link", func(l *loader) tea.Model {
			m, _ := press(expand22(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l)), "l")
			return m
		}),
		Entry("a link into a timeline not open", func(l *loader) tea.Model {
			m, _ := press(expand22(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l)), "l")
			return m
		}),
		Entry("every event expanded", func(l *loader) tea.Model {
			m, _ := press(open(demo(), viewer.Match{}, l), "E")
			return m
		}),
		Entry("the @ prompt", func(l *loader) tea.Model {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")
			return m
		}),
		Entry("the ? keys", func(l *loader) tea.Model {
			m, _ := press(open(fixture(), viewer.Match{}, l), "?")
			return m
		}),
		Entry("the i overview", func(l *loader) tea.Model {
			m, _ := press(resize(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l), 80, 400), "i")
			return m
		}),
		Entry("an overlay's overview", func(l *loader) tea.Model {
			m, _ := press(resize(openOverlay(demoOverlay(incAll()...), l), 80, 400), "i")
			return m
		}),
		Entry("an overlay", func(l *loader) tea.Model { return open(overlay(), viewer.Match{}, l) }),
		Entry("a failed load", func(l *loader) tea.Model {
			l.err = errors.New("the database is busy")
			m, cmd := press(open(fixture(), viewer.Match{}, l), "r")
			return settle(m, cmd)
		}),
		Entry("a jump's message", func(l *loader) tea.Model {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "Sep 20"), "enter")
			return m
		}),
		Entry("a search's matches", func(l *loader) tea.Model {
			m, _ := press(open(fixture(), viewer.Match{}, l), "/")
			m, _ = press(typeText(m, "ed"), "enter", "n")
			return m
		}),
		Entry("the strip", func(l *loader) tea.Model {
			m, _ := open(fixture(), viewer.Match{}, l).Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			return m
		}),
		Entry("the strip's lanes", func(l *loader) tea.Model {
			return resize(openOverlay(demoOverlay(incAll()...), l), 80, 30)
		}),
		Entry("the picker", func(*loader) tea.Model { return openPicker("") }),
		Entry("the picker with a notice", func(*loader) tea.Model {
			return openPicker(`CORONER_TIMELINE="mongo-outage" selects the timeline commands act on`)
		}),
		Entry("the picker with marked rows", func(*loader) tea.Model {
			m, _ := press(openPicker(""), "up", " ", "down", "down", " ")
			return m
		}),
		Entry("the picker with an overlay row", func(*loader) tea.Model {
			m, _ := press(openPicker(""), "G")
			return m
		}),
	)

	Describe("its screen", func() {
		foreground := `(^|;)(3[0-7]|9[0-7])(;|$)`

		It("draws a gap's length and a day's date in the default foreground, and the gap's line in yellow", func() {
			shown := profiled(open(fixture(), viewer.Match{}, l), colorprofile.ANSI)

			Expect(sgrBefore(shown, "46m")).NotTo(MatchRegexp(foreground), shown)
			Expect(sgrBefore(shown, "Thu 2026-09-10")).NotTo(MatchRegexp(foreground), shown)
			gapLine := regexp.MustCompile(`.*46m.*`).FindString(shown)
			Expect(sgrBefore(gapLine, "───")).To(MatchRegexp(`(^|;)33(;|$)`), shown)
		})

		It("draws a row's source and tags in the default foreground", func() {
			caused := fixture()
			caused.Events[2].Tags = []string{"cause:replication"}
			shown := profiled(open(caused, viewer.Match{}, l), colorprofile.ANSI)

			row := regexp.MustCompile(".*Replica lag.*").FindString(shown)
			for _, pill := range []string{"mongod", "replication"} {
				Expect(sgrBefore(row, pill)).NotTo(MatchRegexp(foreground), shown)
				Expect(sgrBefore(row, pill)).To(MatchRegexp(`(^|;)7(;|$)`), shown)
			}
		})

		It("draws a pill in reverse video of the default colours, with a cell of padding each side", func() {
			m := open(fixture(), viewer.Match{}, l)
			row := regexp.MustCompile(".*Replica lag.*").FindString(profiled(m, colorprofile.ANSI))

			Expect(sgrBefore(row, "mongod")).To(MatchRegexp(`(^|;)7(;|$)`), row)
			Expect(sgrBefore(row, "mongod")).NotTo(MatchRegexp(`(^|;)(3[0-9]|4[0-9]|9[0-7]|10[0-7])(;|$)`), row)
			Expect(eventRows(m, "Replica lag")[0]).To(ContainSubstring("   mongod  "))
		})

		It("turns a pill on the cursor row back to normal video", func() {
			row := regexp.MustCompile(".*›.*").FindString(profiled(open(fixture(), viewer.Match{}, l), colorprofile.ANSI))

			Expect(sgrBefore(row, "mongod")).NotTo(MatchRegexp(`(^|;)7(;|$)`), row)
			Expect(sgrBefore(row, "Primary stepped down")).To(MatchRegexp(`(^|;)7(;|$)`), row)
		})

		It("keeps a pill's reverse video without color", func() {
			row := regexp.MustCompile(".*Replica lag.*").FindString(profiled(open(fixture(), viewer.Match{}, l), colorprofile.ASCII))

			Expect(sgrBefore(row, "mongod")).To(MatchRegexp(`(^|;)7(;|$)`), row)
		})

		It("shows a control character in a source or cause: tag as visible text inside its pill", func() {
			hostile := fixture()
			hostile.Events[2].Source = new("db\x1b[2J")
			hostile.Events[2].Tags = []string{"cause:x\x07"}
			m := resized(open(hostile, viewer.Match{}, l), 120)

			row := eventRows(m, "Replica lag")[0]
			Expect(row).To(ContainSubstring(` db\x1b[2J `))
			Expect(row).To(ContainSubstring(` x\x07 `))
			withoutSGR := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(profiled(m, colorprofile.ANSI), "")
			Expect(withoutSGR).NotTo(ContainSubstring("\x1b"))
			Expect(withoutSGR).NotTo(ContainSubstring("\x07"))
		})

		It("gives the badge column the width of the set in use", func() {
			Expect(eventRows(open(wide(), viewer.Match{}, l), "xxx")[1]).To(HaveSuffix("🧾1 💬1 📎1 #12"))

			glyphs := eventRows(openIcons(wide(), l, icons.Glyphs), "xxx")[1]
			evidence := icons.Glyphs.Icon(icons.Evidence)
			_, badges, _ := strings.Cut(glyphs, evidence)
			Expect(lipgloss.Width(evidence+strings.TrimSuffix(badges, " #12"))).To(Equal(8), glyphs)
		})

		iconScreens := []TableEntry{
			Entry("emoji at 80 columns", icons.Emoji, 80, 24),
			Entry("emoji at 60 columns", icons.Emoji, 60, 20),
			Entry("glyphs at 80 columns", icons.Glyphs, 80, 24),
			Entry("glyphs at 60 columns", icons.Glyphs, 60, 20),
		}

		DescribeTable("keeps rows, badges and seq aligned in either set at 60 and 80 columns",
			func(set icons.Set, w, h int) {
				m := resize(openIcons(demoOverlay("inc-7314-checkout"), l, set), w, h)

				// The strip's caption ends in timeline#seq too; a row's seq stands apart.
				seq := regexp.MustCompile(` #\d+$`)
				var widths []int
				for line := range strings.Lines(screen(m)) {
					if line = strings.TrimRight(line, " \n"); seq.MatchString(line) {
						widths = append(widths, lipgloss.Width(line))
					}
				}

				Expect(len(widths)).To(BeNumerically(">=", 5))
				Expect(widths).To(HaveEach(widths[0]))
				Expect(widths[0]).To(BeNumerically("<=", w))
			},
			iconScreens,
		)

		DescribeTable("draws the checkout incident with #22 expanded in either set",
			func(set icons.Set, w, h int) {
				m := expand22(resize(openIcons(demoOverlay("inc-7314-checkout"), l, set), w, h))

				matchGolden(fmt.Sprintf("icons-%s-%d", set, w), screen(m))
				// The contrast-floors table above already holds the emoji checkout screen.
				if set == icons.Glyphs {
					expectFloors(profiled(m, colorprofile.ANSI))
				}
			},
			iconScreens,
		)

		It("draws pills with rounded caps where glyphs draw", func() {
			row := eventRows(openIcons(fixture(), l, icons.Glyphs), "Replica lag")[0]
			left, right := icons.Glyphs.Caps()

			Expect(row).To(ContainSubstring(left + "mongod" + right))
		})

		It("shows a control character in a tag or link target as visible text inside its pill", func() {
			hostile := detailedLinked()
			hostile.Events[0].Tags = []string{"db\x1b]0;x\x07"}
			hostile.Links[0].To.TimelineName = "inc-\x1b[2J"
			m := resized(open(hostile, viewer.Match{}, l), 120)
			m, _ = press(m, "enter")

			Expect(screen(m)).To(ContainSubstring(`🔖 db\x1b]0;x\x07 `))
			Expect(screen(m)).To(ContainSubstring(`🔀 ≡ same as \x1b[2J#4 `))
			withoutSGR := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(profiled(m, colorprofile.ANSI), "")
			Expect(withoutSGR).NotTo(ContainSubstring("\x1b"))
			Expect(withoutSGR).NotTo(ContainSubstring("\x07"))
		})

		It("draws every icon from the set it is given", func() {
			kinds := []icons.Kind{icons.Source, icons.Tag, icons.Link, icons.Evidence, icons.Comment, icons.Attachment, icons.Author, icons.URL}
			for set, other := range map[icons.Set]icons.Set{icons.Emoji: icons.Glyphs, icons.Glyphs: icons.Emoji} {
				m := resize(openIcons(detailedLinked(), l, set), 120, 40)
				m, _ = press(m, "enter")
				shown := screen(m)
				for _, k := range kinds {
					Expect(shown).To(ContainSubstring(set.Icon(k)), "kind %d", k)
				}
				for _, k := range icons.Kinds() {
					Expect(shown).NotTo(ContainSubstring(other.Icon(k)), "kind %d", k)
				}
			}
		})

		It("matches the INC-7314 checkout screen with #22 expanded at 120 columns", func() {
			m := expand22(resize(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l), 120, 24))

			matchGolden("pills", screen(m))
		})

		It("gives the text at least 25, 40 and 60 cells at 60, 80 and 120 columns", func() {
			for width, least := range map[int]int{60: 25, 80: 40, 120: 60} {
				m := resized(open(wide(), viewer.Match{}, l), width)
				for _, row := range eventRows(m, "xxx") {
					Expect(lipgloss.Width(regexp.MustCompile(`x+…`).FindString(row))).To(BeNumerically(">=", least), "at %d: %q", width, row)
				}
			}
		})

		It("shows the badges and #seq in full whatever the text's length", func() {
			for _, width := range []int{60, 80, 120} {
				rows := eventRows(resized(open(wide(), viewer.Match{}, l), width), "xxx")
				Expect(rows).To(HaveExactElements(MatchRegexp(`🧾1 💬1 📎1 +#1$`), MatchRegexp(`🧾1 💬1 📎1 +#12$`)), "at %d", width)
			}
		})

		It("keeps the badges aligned under wide characters and emoji", func() {
			source := "データベース/postgres"
			s := badged(
				timeline.Event{Seq: 1, OccurredAt: utc(11, 3, 0, 0), Source: &source, Text: "⚠️ Stripe webhooks backing up"},
				timeline.Event{Seq: 2, OccurredAt: utc(11, 3, 1, 0), Source: &source, Text: "決済サービスの応答が遅延しています。原因を調査中です。"},
				timeline.Event{Seq: 3, OccurredAt: utc(11, 3, 2, 0), Source: new("api"), Text: "Plain ASCII row"},
			)
			for _, width := range []int{80, 120} {
				m := resized(open(s, viewer.Match{}, l), width)
				var starts []int
				for line := range strings.SplitSeq(screen(m), "\n") {
					before, _, ok := strings.Cut(line, "🧾1")
					if !ok {
						continue
					}
					Expect(lipgloss.Width(line)).To(Equal(width), "%q", line)
					starts = append(starts, lipgloss.Width(before))
				}
				Expect(starts).To(HaveLen(3))
				Expect(starts).To(HaveEach(starts[0]), "at %d", width)
			}
		})

		It("shows an interval's start in the time column and its length before its text", func() {
			row := eventRows(open(fixture(), viewer.Match{}, l), "Replica lag")[0]
			Expect(row).To(MatchRegexp(`00:10 +↦30m Replica lag above 30s`))
			Expect(row).NotTo(ContainSubstring("00:40"))

			brief := fixture()
			ended := brief.Events[2].OccurredAt.Add(45 * time.Second)
			brief.Events[2].EndedAt = &ended
			Expect(eventRows(open(brief, viewer.Match{}, l), "Replica lag")[0]).To(ContainSubstring("↦45s Replica lag"))
		})

		It("shows an event's cause: tag on its row and leaves its other tags off", func() {
			caused := fixture()
			caused.Events[0].Tags = []string{"cause:root", "phase:detect"}
			row := eventRows(open(caused, viewer.Match{}, l), "Primary stepped down")[0]

			Expect(row).To(MatchRegexp(`Primary stepped down +root  `))
			Expect(row).NotTo(ContainSubstring("phase:detect"))
		})

		It("draws a row's source and cause pills without an icon, and a cause pill without its key", func() {
			caused := fixture()
			caused.Events[2].Tags = []string{"cause:root"}
			row := eventRows(open(caused, viewer.Match{}, l), "Replica lag")[0]

			Expect(row).To(MatchRegexp(` root +mongod `))
			Expect(row).NotTo(MatchRegexp(`📡|🔖|cause:`))
		})

		It("draws the cause pills that fit whole in a third of the text cell, then +N for the rest", func() {
			caused := fixture()
			caused.Events[0].Text = "Primary stepped down " + strings.Repeat("x", 300)
			caused.Events[0].Tags = []string{"cause:root", "cause:contributing"}
			row := func(width int) string {
				return eventRows(resized(open(caused, viewer.Match{}, l), width), "Primary stepped down")[0]
			}

			Expect(row(160)).To(MatchRegexp(`x…  root   contributing    mongod `))
			Expect(row(80)).To(MatchRegexp(`x…  root  \+1   mongod `))
		})

		It("cuts a lone cause pill too wide for a third inside its chip", func() {
			caused := fixture()
			caused.Events[0].Tags = []string{"cause:" + strings.Repeat("y", 60)}
			row := eventRows(resized(open(caused, viewer.Match{}, l), 80), "Primary stepped down")[0]

			Expect(row).To(MatchRegexp(`Primary stepped down +y+…    mongod `))
		})

		It("cuts the first cause pill to leave room for +N when it is too wide for a third", func() {
			caused := fixture()
			caused.Events[0].Tags = []string{"cause:" + strings.Repeat("y", 60), "cause:b", "cause:c"}
			row := eventRows(resized(open(caused, viewer.Match{}, l), 80), "Primary stepped down")[0]

			Expect(row).To(MatchRegexp(`Primary stepped down +y+…  \+2   mongod `))
		})

		It("keeps +N on an overlay row whose first cause pill fits only alone", func() {
			caused := overlay()
			caused.Events[1].Tags = []string{"cause:root", "cause:contributing"}
			row := eventRows(resized(open(caused, viewer.Match{}, l), 60), "Primary stepped")[0]

			Expect(row).To(MatchRegexp(`\+1`))
		})

		It("ends a text cut after a space with … and no space before it", func() {
			for n := 20; n < 60; n++ {
				s := fixture()
				s.Events[0].Text = strings.Repeat("x", n) + " " + strings.Repeat("y", 80)
				row := eventRows(resized(open(s, viewer.Match{}, l), 80), "xxx")[0]
				Expect(row).NotTo(ContainSubstring(" …"), "at %d", n)
			}
		})

		It("keeps an overlay's source while its text keeps half the cells after the timeline column", func() {
			Expect(eventRows(open(overlay(), viewer.Match{}, l), "Checkout p99")[0]).To(ContainSubstring(" grafana "))
		})

		It("drops the source below 60 columns, then the badges before the text gets fewer than 25 cells", func() {
			Expect(eventRows(resized(open(wide(), viewer.Match{}, l), 59), "xxx")).NotTo(ContainElement(ContainSubstring("db-ledger")))

			rows := eventRows(resized(open(wide(), viewer.Match{}, l), 45), "xxx")
			Expect(rows).NotTo(ContainElement(ContainSubstring("db-ledger")))
			Expect(rows).NotTo(ContainElement(MatchRegexp(`🧾|💬|📎`)))
			Expect(rows).To(HaveExactElements(HaveSuffix(" #1"), HaveSuffix(" #12")))
		})

		It("draws a prompt's cursor in reverse video of the default colours", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "/")
			shown := profiled(m, colorprofile.ANSI)

			cursor := regexp.MustCompile(`\x1b\[([0-9;]*)m \x1b\[0?m`).FindStringSubmatch(shown)
			Expect(cursor).NotTo(BeNil(), shown)
			Expect(cursor[1]).To(MatchRegexp(`(^|;)7(;|$)`), shown)
			Expect(cursor[1]).NotTo(MatchRegexp(foreground), shown)
		})

		It("marks evidence with a green ▌ and reads a comment in italic", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "enter")
			shown := profiled(m, colorprofile.ANSI)

			Expect(sgrBefore(shown, "▌")).To(MatchRegexp(`(^|;)32(;|$)`), shown)
			for _, roman := range []string{"🧾 evidence", "replSetStepDown called"} {
				sgr := sgrBefore(shown, roman)
				Expect(sgr).NotTo(MatchRegexp(`(^|;)3(;|$)`), shown)
				Expect(sgr).NotTo(MatchRegexp(foreground), shown)
			}
			for _, italic := range []string{"💬 comment", "The heartbeat timeout looks too tight"} {
				sgr := sgrBefore(shown, italic)
				Expect(sgr).To(MatchRegexp(`(^|;)3(;|$)`), shown)
				Expect(sgr).NotTo(MatchRegexp(foreground), shown)
			}
		})

		It("lists events with gaps, day breaks and zone-labelled times", func() {
			matchGolden("list", screen(open(fixture(), viewer.Match{}, l)))
		})

		It("expands the cursor event's evidence and comments on enter", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "enter")
			matchGolden("annotations", screen(m))
		})

		It("shows how far outside the events a jump landed", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "Sep 20"), "enter")
			matchGolden("jump-past-end", screen(m))
		})

		It("lists every key on ?", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "?")
			matchGolden("help", screen(m))
		})

		It("says which events the filter keeps", func() {
			l.next.Events = l.next.Events[:3]
			m := open(fixture(), viewer.Match{}, l)
			m, _ = press(m, "s")
			m, cmd := press(typeText(m, "mongod, slack"), "enter")
			m = settle(m, cmd)
			m, _ = press(m, "t")
			m, cmd = press(typeText(m, "election"), "enter")
			shown := screen(settle(m, cmd))

			Expect(strings.Split(shown, "\n")[1]).To(HavePrefix("3 events · source: mongod or slack · tag: election · "))
			matchGolden("filtered", shown)
		})

		It("names the filters within 60 by 20", func() {
			m := resize(open(fixture(), viewer.Match{}, l), 60, 20)
			m, _ = press(m, "s")
			m, cmd := press(typeText(m, "mongod"), "enter")
			m = settle(m, cmd)
			m, _ = press(m, "t")
			m, cmd = press(typeText(m, "election"), "enter")
			lines := strings.Split(screen(settle(m, cmd)), "\n")

			Expect(lines).To(HaveLen(20))
			for _, line := range lines {
				Expect(lipgloss.Width(line)).To(BeNumerically("<=", 60))
			}
			Expect(lines[1]).To(And(ContainSubstring("source:"), ContainSubstring("tag:")))
		})

		It("says how to add the first event when the timeline has none", func() {
			empty := fixture()
			empty.Events, empty.Annotations = nil, nil
			matchGolden("empty", screen(open(empty, viewer.Match{}, l)))
		})

		It("suggests adding an event to the timeline on screen", func() {
			Expect(screen(open(demoTimeline("inc-7350-search-latency"), viewer.Match{}, l))).To(ContainSubstring("coroner event add -t 'inc-7350-search-latency' '<text>'"))
		})

		It("marks where a narrow window cuts the command it suggests", func() {
			empty := fixture()
			empty.Events, empty.Annotations = nil, nil
			empty.Timelines[0].Name = "api-gw-cert-expiry-2026-10-02"

			Expect(lines(resize(open(empty, viewer.Match{}, l), 60, 20))).To(ContainElement(SatisfyAll(ContainSubstring("coroner event add -t 'api-gw"), HaveSuffix("…"))))
		})

		It("quotes a timeline name holding ' as one POSIX word in the command it suggests", func() {
			empty := fixture()
			empty.Events, empty.Annotations = nil, nil
			empty.Timelines[0].Name = "it's"

			Expect(screen(open(empty, viewer.Match{}, l))).To(ContainSubstring(`-t 'it'\''s'`))
		})

		It("keeps the evidence mark on each line of a body with carriage returns", func() {
			crlf := fixture()
			crlf.Annotations[0].Body = "replSetStepDown called\r\nterm 12 -> 13\r"
			m, _ := press(open(crlf, viewer.Match{}, l), "enter")

			Expect(eventRows(m, "evidence")).To(HaveExactElements(HaveSuffix("🧾 evidence   📡 mongod   👤 julian")))
			Expect(eventRows(m, "replSetStepDown")).To(HaveExactElements(HaveSuffix("▌ replSetStepDown called")))
			Expect(eventRows(m, "term 12")).To(HaveExactElements(HaveSuffix(`▌ term 12 -> 13\r`)))
		})

		It("cuts a long annotation source pill to the room left on its line, keeping the author", func() {
			long := fixture()
			long.Annotations[0].Source = new(strings.Repeat("s", 80))
			m, _ := press(resized(open(long, viewer.Match{}, l), 60), "enter")

			Expect(eventRows(m, "evidence")).To(HaveExactElements(MatchRegexp(`s… +👤 julian$`)))
		})

		DescribeTable("shows a control character stored in a row as visible text, never sending it to the terminal",
			func(control, visible string, raw []string) {
				hostile := fixture()
				hostile.Events[0].Text = "text" + control
				hostile.Timelines[0].Title = "title" + control
				m, _ := open(hostile, viewer.Match{}, l).Update(tea.WindowSizeMsg{Width: 120, Height: 20})

				Expect(screen(m)).To(ContainSubstring("text" + visible))
				Expect(screen(m)).To(ContainSubstring("title" + visible))
				for _, r := range raw {
					Expect(m.View().Content).NotTo(ContainSubstring(r))
				}
			},
			controlCharacters,
		)

		It("draws its key help in the 16 ANSI colors, which the terminal's theme picks shades for", func() {
			Expect(open(fixture(), viewer.Match{}, l).View().Content).NotTo(ContainSubstring("38;2;"))
		})

		It("keeps the end of a value too long for the prompt line in view as it is typed", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "/")
			m = typeText(m, strings.Repeat("x", 100)+"END")

			Expect(screen(m)).To(ContainSubstring("xEND"))
		})

		It("shows a coarse time in its own offset when the viewer's zone would cut its window elsewhere", func() {
			tokyo, india := 9*60*60, 5*60*60+30*60
			coarse := fixture()
			coarse.Events = []timeline.Event{
				{
					ID: "0199a1b2-0000-7000-8000-000000000011", Seq: 1, OccurredAt: utc(11, 15, 0, 0), OccurredOffset: &tokyo,
					Precision: timeline.PrecisionDay, Text: "Recorded in Tokyo",
				},
				{
					ID: "0199a1b2-0000-7000-8000-000000000012", Seq: 2, OccurredAt: utc(12, 4, 30, 0), OccurredOffset: &india,
					Precision: timeline.PrecisionHour, Text: "Recorded in India",
				},
			}
			got := screen(open(coarse, viewer.Match{}, l))

			Expect(got).To(MatchRegexp(`all day +Recorded in Tokyo.*#1`))
			Expect(got).To(MatchRegexp(`10:-- +Recorded in India.*#2`))
			Expect(got).NotTo(ContainSubstring("00:30"))
		})

		It("never repeats a day heading, even for coarse times recorded in another offset", func() {
			mixed := fixture()
			mixed.Events, mixed.Annotations = ownOffsetEvents(), nil
			got := screen(open(mixed, viewer.Match{}, l))

			Expect(regexp.MustCompile(`── (\w{3} \d{4}-\d{2}-\d{2})`).FindAllStringSubmatch(got, -1)).To(HaveExactElements(
				HaveExactElements(ContainSubstring("Thu 2026-09-10"), "Thu 2026-09-10"),
				HaveExactElements(ContainSubstring("Fri 2026-09-11"), "Fri 2026-09-11"),
			))
			Expect(got).To(MatchRegexp(`02:-- +E13 .*#13`))
			matchGolden("own-offset", got)
		})

		It("files an event under timetext's day and shows its clock alone, where the picker shows a day's own date and a time's offset, each with the end's date", func() {
			for _, e := range ownOffsetEvents()[:3] {
				r := timetext.Read(e, newYork())
				one := fixture()
				one.Events, one.Annotations = []timeline.Event{e}, nil
				got := screen(open(one, viewer.Match{}, l))
				last := viewer.PickerFields(viewer.TimelineRow{Last: &e}, newYork()).Last

				day, err := time.Parse(time.DateOnly, r.Day)
				Expect(err).NotTo(HaveOccurred())
				Expect(got).To(ContainSubstring("── " + day.Format("Mon 2006-01-02")))
				Expect(got).To(MatchRegexp(regexp.QuoteMeta(cmp.Or(r.Start.Clock, "all day")) + ` +(↦\S+ )?` + e.Text + ` `))
				if r.Start.Clock == "" {
					want := "last " + r.Start.Date
					if r.End != nil && r.End.Date != r.Start.Date {
						want += "–" + r.End.Date
					}
					Expect(last).To(Equal(want))
				} else {
					Expect(last).To(HavePrefix("last " + r.Day + " "))
					Expect(last).To(ContainSubstring(r.Start.Clock + " " + r.Start.Offset))
					if r.End != nil {
						end, err := time.Parse(time.DateOnly, r.End.Date)
						Expect(err).NotTo(HaveOccurred())
						Expect(last).To(ContainSubstring("–" + end.Format("Jan 02 ")))
					}
				}
			}
		})

		It("says nothing matches when a filter keeps no event", func() {
			empty := fixture()
			empty.Events = []timeline.Event{}
			Expect(screen(open(empty, viewer.Match{Contains: "zebra"}, l))).To(ContainSubstring("No events match."))
		})
	})

	Describe("an overlay of several timelines", func() {
		It("names each event's timeline in a timeline column, in the merged order", func() {
			matchGolden("overlay", screen(open(overlay(), viewer.Match{}, l)))
		})

		It("starts each row with its timeline's ▍ in a colour of its own, the name in the default foreground", func() {
			shown := profiled(open(overlay(), viewer.Match{}, l), colorprofile.ANSI)

			// The bar's SGR resets right before the name, so the name itself is uncoloured.
			for name, code := range map[string]string{"mongo-failover": "34", "checkout-latency-re…": "35"} {
				bar := regexp.MustCompile(`\x1b\[([0-9;]*)m▍\x1b\[0?m` + regexp.QuoteMeta(name)).FindStringSubmatch(shown)
				Expect(bar).NotTo(BeNil(), shown)
				Expect(strings.Split(bar[1], ";")).To(ContainElement(code), name)
			}
		})

		It("keeps the ▍ in its timeline's colour on the cursor row", func() {
			shown := profiled(open(overlay(), viewer.Match{}, l), colorprofile.ANSI)
			line := ""
			for row := range strings.SplitSeq(shown, "\n") {
				if strings.Contains(row, "›") {
					line = row
				}
			}

			bar := strings.Split(sgrBefore(line, "▍"), ";")
			Expect(bar).To(ContainElement(MatchRegexp(`^3[0-7]$`)), line)
			Expect(bar).NotTo(ContainElement("7"), line)
			_, after, _ := strings.Cut(line, "▍")
			Expect(after).To(MatchRegexp(`^\x1b\[[0-9;]*m`))
			name := regexp.MustCompile(`\x1b\[([0-9;]*)m[^\x1b]*[a-z]`).FindStringSubmatch(after)
			Expect(name).NotTo(BeNil(), line)
			Expect(strings.Split(name[1], ";")).To(ContainElement("7"), line)
		})

		It("keeps every timeline's name and ▍ without colour", func() {
			shown := profiled(open(overlay(), viewer.Match{}, l), colorprofile.ASCII)

			Expect(ansi.Strip(shown)).To(ContainSubstring("▍mongo-failover "))
			Expect(ansi.Strip(shown)).To(ContainSubstring("▍checkout-latency-re…"))
			Expect(shown).NotTo(MatchRegexp(`\x1b\[[0-9;]*\b(3[0-9]|4[0-9]|9[0-7])m`))
		})

		It("widens the timeline column until short names that share a long prefix differ", func() {
			days := overlay()
			days.Timelines[0].Name, days.Timelines[1].Name = "incident-primaryelectionstorm0911", "incident-primaryelectionstorm0912"
			shown := screen(open(days, viewer.Match{}, l))

			Expect(shown).To(MatchRegexp(`primaryelectionstorm0911 +23:14:07 +Primary stepped down`))
			Expect(shown).To(MatchRegexp(`primaryelectionstorm0912 +23:13:30 +Checkout p99`))
		})

		It("names each timeline by its short name, in full at 80 columns, with at least 28 cells of text on rows that name no copies", func() {
			snapshot := demoOverlay(incAll()...)
			for i := range snapshot.Events {
				snapshot.Events[i].Text = strings.Repeat("x", 300)
				snapshot.Events[i].Tags = nil
				snapshot.Events[i].EndedAt = nil
			}
			snapshot.Links = nil
			shown := screen(resize(open(snapshot, viewer.Match{}, l), 80, 400))

			for _, name := range []string{"checkout", "ledger-db", "ledger-v4.12-rollout", "edge-tls", "customer-impact"} {
				Expect(shown).To(MatchRegexp(`(?m)^(  |› )▍`+regexp.QuoteMeta(name)+` +[ ~]`), name)
			}
			Expect(shown).NotTo(MatchRegexp(`(?m)^(  |› ).*inc-7314-`))
			runs := regexp.MustCompile(`xxx+…?`).FindAllString(shown, -1)
			Expect(runs).NotTo(BeEmpty())
			for _, run := range runs {
				Expect(lipgloss.Width(run)).To(BeNumerically(">=", 28))
			}
		})

		It("matches the INC-7314 overlay's screen", func() {
			m, _ := press(openOverlay(demoOverlay(incAll()...), l), "@")
			m, _ = press(typeText(m, "Nov 19 19:33"), "enter")

			matchGolden("overlay-demo", screen(m))
		})

		It("fits the INC-7314 overlay at 60×20", func() {
			m := resize(open(demoOverlay(incAll()...), viewer.Match{}, l), 60, 20)
			shown := lines(m)

			Expect(shown).To(HaveLen(20))
			for _, line := range shown {
				Expect(lipgloss.Width(line)).To(BeNumerically("<=", 60), line)
			}
			Expect(shown[len(shown)-1]).To(HaveSuffix("? keys • q quit"))
			m, _ = press(m, "G")
			Expect(screen(m)).To(ContainSubstring("ledger-v4.12-ro…"))
		})

		It("keeps the timeline column when a filter reloads the timelines", func() {
			l.next = overlay()
			l.next.Events = l.next.Events[1:2]
			m, _ := press(open(overlay(), viewer.Match{}, l), "s")
			m, cmd := press(typeText(m, "mongod"), "enter")

			Expect(screen(settle(m, cmd))).To(MatchRegexp(`mongo-failover\s+23:14:07\s+Primary stepped down`))
		})

		It("jumps to the first event at or after a time, whichever timeline holds it", func() {
			m, _ := press(open(overlay(), viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "2026-09-10 23:14:05"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("Primary stepped down"))
		})

		It("reads a time of day on the cursor's day, whichever timeline holds the cursor", func() {
			m, _ := press(open(overlay(), viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "23:14"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("Primary stepped down"))
		})
	})

	Describe("an expanded event's detail", func() {
		// opened is s's first event expanded in a window width columns wide and height lines tall.
		opened := func(s viewer.Snapshot, width, height int) tea.Model {
			m, _ := open(s, viewer.Match{}, l).Update(tea.WindowSizeMsg{Width: width, Height: height})
			m, _ = press(m, "enter")
			return m
		}

		It("shows the whole event under its row on enter: its text, meta line, tags, annotations and attachments", func() {
			matchGolden("detail", screen(opened(detailed(), 80, 20)))
		})

		It("starts the meta line with the event's timeline in full and its title when several timelines are open", func() {
			m := expand22(resize(open(demoOverlay("inc-7314-checkout", "inc-7314-ledger-db"), viewer.Match{}, l), 120, 20))

			Expect(lines(m)).To(ContainElement(HavePrefix("    inc-7314-checkout  Checkout 5xx storm during the Early Access email blast   📡 slack   👤 deshawn")))
		})

		It("breaks a timeline and title wider than the window between words", func() {
			m := resize(open(demoOverlay("ledger-v4.12-rollout", "inc-7314-checkout"), viewer.Match{}, l), 80, 60)
			m, _ = press(m, "E")

			Expect(lines(m)).To(ContainElements(
				HavePrefix("    ledger-v4.12-rollout  ledger-service v4.12.0: tax reconciliation change "),
				HavePrefix("    history "),
			))
		})

		It("wraps an expanded event once per width, not on every render", func() {
			id := detailed().Events[0].ID
			lines := func(m tea.Model) []string {
				vm, ok := m.(viewer.Model)
				Expect(ok).To(BeTrue())
				return viewer.DetailLines(vm, id)
			}
			m := opened(detailed(), 80, 20)
			before := lines(m)
			Expect(before).NotTo(BeEmpty())

			m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
			m, _ = press(m, "b", "b") // re-render at the same width
			after := lines(m)
			Expect(&after[0]).To(BeIdenticalTo(&before[0]))

			narrow := lines(resized(m, 60))
			Expect(narrow).NotTo(Equal(before))
			for _, line := range narrow {
				Expect(lipgloss.Width(line)).To(BeNumerically("<=", 60))
			}
		})

		It("shows an expanded event's edited text and annotation once a reload lands", func() {
			l.next = detailed()
			l.next.Events[0].Text = "Edited while open"
			l.next.Annotations[0].Body = "Rewritten evidence"
			m, cmd := press(opened(detailed(), 80, 40), "r")
			shown := screen(settle(m, cmd))

			Expect(shown).To(ContainSubstring("Edited while open"))
			Expect(shown).To(ContainSubstring("Rewritten evidence"))
			Expect(shown).NotTo(ContainSubstring("the top query"))
			Expect(shown).NotTo(ContainSubstring("48211"))
		})

		It("wraps the detail to a 60-column screen", func() {
			matchGolden("detail-60", screen(opened(detailed(), 60, 20)))
		})

		It("shows #22's whole text, its source and author, and every annotation's author at 80 columns", func() {
			s := detailed()
			e := &s.Events[0]
			e.URL, e.EndedAt, e.Precision = nil, nil, timeline.PrecisionSecond
			e.OccurredAt = e.OccurredAt.Truncate(time.Second)
			evidence, comment := s.Annotations[0], s.Annotations[1]
			by := func(a timeline.Annotation, author string) timeline.Annotation {
				a.ID += author
				a.Author = new(author)
				return a
			}
			copied := evidence
			copied.ID += "2"
			s.Annotations = []timeline.Annotation{evidence, copied, by(comment, "deshawn"), comment, by(comment, "priya")}
			shown := screen(opened(s, 80, 60))

			Expect(strings.Join(strings.Fields(shown), " ")).To(ContainSubstring(detailedText))
			Expect(shown).To(ContainSubstring(" 📡 slack   👤 deshawn"))
			Expect(strings.Count(shown, "🧾 evidence   📡 db-ledger-2/postgres   👤 priya")).To(Equal(2))
			for _, head := range []string{"💬 comment  👤 deshawn", "💬 comment  👤 claude", "💬 comment  👤 priya"} {
				Expect(shown).To(ContainSubstring(head))
			}
		})

		It("reads the meta line as source, author, URL, end and length, seq and the exact time", func() {
			Expect(screen(opened(detailed(), 200, 20))).To(ContainSubstring(
				" 📡 slack   👤 deshawn  🔗 " + detailedURL + "  until 21:54:30.112 EST (1h36m)  #22  2026-11-19 20:18:30.112 EST"))
		})

		DescribeTable("reads the meta line's end and time at the event's precision",
			func(edit func(e *timeline.Event), meta string) {
				s := detailed()
				edit(&s.Events[0])

				Expect(screen(opened(s, 200, 20))).To(ContainSubstring(meta))
			},
			Entry("a day", func(e *timeline.Event) {
				e.Precision, e.OccurredAt, e.EndedAt = timeline.PrecisionDay, time.Date(2026, 11, 19, 5, 0, 0, 0, time.UTC), nil
			}, detailedURL+"  #22  2026-11-19 "),
			Entry("a zero-length day interval", func(e *timeline.Event) {
				e.Precision, e.OccurredAt = timeline.PrecisionDay, time.Date(2026, 11, 19, 5, 0, 0, 0, time.UTC)
				e.EndedAt = &e.OccurredAt
			}, "  until 2026-11-19 (0s)  #22  2026-11-19"),
			Entry("an approximate time", func(e *timeline.Event) { e.Approximate = true }, "  #22  ~2026-11-19 20:18:30.112 EST"),
		)

		It("starts the next meta item on a new line after an item split across lines", func() {
			Expect(screen(opened(detailed(), 60, 20))).To(MatchRegexp(`(?m)^    5510112 *$`))
		})

		It("shows a time recorded in another offset in that offset, and milliseconds where the event has them", func() {
			Expect(screen(opened(detailed(), 80, 20))).To(ContainSubstring("20:18:30.112"))

			m, _ := press(open(detailed(), viewer.Match{}, l), "j", "enter")
			Expect(screen(m)).To(ContainSubstring("2026-11-20 14:12:00 +01:00"))
		})

		It("lists cause: tags, then phase: tags, then the rest", func() {
			Expect(screen(opened(detailed(), 80, 20))).To(ContainSubstring(" 🔖 cause:root   🔖 phase:triage   🔖 db   🔖 query "))
		})

		It("keeps evidence's lines and indentation and ends a line cut at the edge in …→", func() {
			s := detailed()
			s.Annotations[0].Body = "Seq Scan on tax_adjustments\n   Sort Key: created_at DESC\n" + strings.Repeat("filter ", 20)
			m := opened(s, 80, 20)

			Expect(screen(m)).To(ContainSubstring("▌    Sort Key: created_at DESC"))
			cut := eventRows(m, "…→")
			Expect(cut).To(HaveLen(1))
			Expect(cut[0]).To(HaveSuffix("…→"))
			Expect(lipgloss.Width(cut[0])).To(Equal(80))
		})

		DescribeTable("wraps a comment on word boundaries",
			func(width int) {
				body := "The ledger primary spent most of the hour in recovery while checkout kept retrying writes " +
					"that could never land before the deadline"
				m := opened(commented(body), width, 20)
				shown := screen(m)

				for _, line := range eventRows(m, "│") {
					Expect(lipgloss.Width(line)).To(BeNumerically("<=", width), line)
				}
				words := strings.Fields(shown)
				for word := range strings.FieldsSeq(body) {
					Expect(words).To(ContainElement(word))
				}
			},
			Entry("at 60 columns", 60),
			Entry("at 80 columns", 80),
			Entry("at 120 columns", 120),
		)

		It("packs the meta line and the tags whole, never splitting a date or a name", func() {
			shown := screen(opened(detailed(), 60, 40))

			for _, item := range []string{"2026-11-19 20:18:30.112 EST", "until 21:54:30.112 EST (1h36m)", "👤 deshawn"} {
				Expect(shown).To(ContainSubstring(item))
			}
		})

		DescribeTable("shows a control character stored in the detail as visible text, never sending it to the terminal",
			func(control, visible string, raw []string) {
				s := detailed()
				e := &s.Events[0]
				e.Text, e.URL, e.Author = "text"+control, new("https://example.com/url"+control), new("author"+control)
				s.Annotations[0].Body, s.Annotations[0].Author = "evidence"+control, new("annotator"+control)
				s.Annotations[1].Body = "comment" + control
				s.Attachments[0].Filename = "file" + control
				m := opened(s, 160, 40)

				expectShownVisibly(m, []string{"text", "https://example.com/url", "author", "evidence", "annotator", "comment", "file"}, visible, raw)
			},
			controlCharacters,
		)
	})

	Describe("moving", func() {
		It("scrolls a short window so the cursor event and the rules above it show", func() {
			m, _ := open(fixture(), viewer.Match{}, l).Update(tea.WindowSizeMsg{Width: 80, Height: 7})
			m, _ = press(m, "G")

			Expect(screen(m)).To(ContainSubstring("── Sat 2026-09-12"))
			Expect(cursorLine(m)).To(ContainSubstring("#5"))

			m, _ = press(m, "g")
			Expect(cursorLine(m)).To(ContainSubstring("#2"))
			Expect(screen(m)).To(ContainSubstring("── Thu 2026-09-10"))
		})

		Describe("through an expanded event taller than the window", func() {
			var tall viewer.Snapshot
			var lines []string

			BeforeEach(func() {
				tall = fixture()
				lines = nil
				for i := range 60 {
					lines = append(lines, fmt.Sprintf("logline-%02d", i))
				}
				tall.Annotations[0].Body = strings.Join(lines, "\n")
			})

			// seenPressing presses k times from m, and returns every screen shown along the way.
			seenPressing := func(m tea.Model, k string) (tea.Model, string) {
				seen := []string{screen(m)}
				for range 80 {
					m, _ = press(m, k)
					seen = append(seen, screen(m))
				}
				return m, strings.Join(seen, "\n")
			}

			It("scrolls down a line at a time until its last line shows, then moves on", func() {
				m, _ := press(open(tall, viewer.Match{}, l), "enter")
				m, seen := seenPressing(m, "j")

				for _, line := range lines {
					Expect(seen).To(ContainSubstring(line))
				}
				Expect(cursorLine(m)).To(ContainSubstring("#5"))
			})

			It("scrolls up a line at a time until its first line shows", func() {
				m, _ := press(open(tall, viewer.Match{}, l), "enter", "G")
				_, seen := seenPressing(m, "k")

				for _, line := range lines {
					Expect(seen).To(ContainSubstring(line))
				}
			})

			Describe("whose comment wraps to more lines than the list holds at 60 columns", func() {
				var words []string

				BeforeEach(func() {
					words = nil
					for i := range 400 {
						words = append(words, fmt.Sprintf("w%03d", i))
					}
					tall = fixture()
					tall.Annotations[1].Body = strings.Join(words, " ")
				})

				It("scrolls down a line at a time until the comment's last word shows, then moves on", func() {
					m, _ := press(resized(open(tall, viewer.Match{}, l), 60), "enter")
					m, seen := seenPressing(m, "j")

					for _, word := range words {
						Expect(seen).To(ContainSubstring(word))
					}
					Expect(cursorLine(m)).To(ContainSubstring("#5"))
				})

				It("scrolls up a line at a time until the comment's first word shows", func() {
					m, _ := press(resized(open(tall, viewer.Match{}, l), 60), "enter", "G")
					_, seen := seenPressing(m, "k")

					for _, word := range words {
						Expect(seen).To(ContainSubstring(word))
					}
				})
			})
		})

		Describe("a page at a time", func() {
			var long viewer.Snapshot

			BeforeEach(func() {
				long = fixture()
				long.Events = nil
				for i := range 40 {
					long.Events = append(long.Events, timeline.Event{
						ID: fmt.Sprintf("e%02d", i), Seq: int64(i + 1), OccurredAt: utc(11, 3, i, 0), Precision: timeline.PrecisionMinute,
						Text: fmt.Sprintf("evt-%02d", i),
					})
				}
			})

			// cursorText is the text of the event under m's cursor.
			cursorText := func(m tea.Model) string {
				return regexp.MustCompile(`evt-\d\d`).FindString(cursorLine(m))
			}
			// neighbour is the text of the event step events after the one named text.
			neighbour := func(text string, step int) string {
				var i int
				_, err := fmt.Sscanf(text, "evt-%02d", &i)
				Expect(err).NotTo(HaveOccurred())
				return fmt.Sprintf("evt-%02d", i+step)
			}

			It("moves half the list down on ctrl+d and back up on ctrl+u, keeping the cursor's place on screen", func() {
				m := open(long, viewer.Match{}, l)
				place := cursorIndex(m)

				m, _ = press(m, "ctrl+d")
				Expect(cursorText(m)).To(Equal("evt-08"))
				Expect(cursorIndex(m)).To(Equal(place))

				m, _ = press(m, "ctrl+u")
				Expect(cursorText(m)).To(Equal("evt-00"))
				Expect(cursorIndex(m)).To(Equal(place))
			})

			It("keeps the cursor's place on screen on ctrl+d across gap lines until the list ends", func() {
				m, _ := press(open(demo(), viewer.Match{}, l), "j", "j", "j", "j", "j")
				place := cursorIndex(m)
				for range 5 {
					m, _ = press(m, "ctrl+d")
					Expect(cursorIndex(m)).To(Equal(place), cursorLine(m))
				}
			})

			It("stops at the last event on ctrl+d and the first on ctrl+u", func() {
				m, _ := press(open(long, viewer.Match{}, l), "G", "ctrl+d")
				Expect(cursorText(m)).To(Equal("evt-39"))

				m, _ = press(m, "g", "ctrl+u")
				Expect(cursorText(m)).To(Equal("evt-00"))
			})

			It("keeps the cursor's row in its place on screen on E", func() {
				m, _ := press(open(long, viewer.Match{}, l), "j", "j", "j", "j", "j")
				place := cursorIndex(m)
				m, _ = press(m, "E")

				Expect(cursorText(m)).To(Equal("evt-05"))
				Expect(cursorIndex(m)).To(Equal(place))
			})

			It("moves down to the first event below the screen", func() {
				m := open(long, viewer.Match{}, l)
				before := screen(m)
				m, _ = press(m, "pgdown")

				Expect(before).NotTo(ContainSubstring(cursorText(m)))
				Expect(before).To(ContainSubstring(neighbour(cursorText(m), -1)))
			})

			It("moves up to the last event above the screen, however many lines the events shown take", func() {
				m, _ := press(open(long, viewer.Match{}, l), "G", "enter")
				before := screen(m)
				m, _ = press(m, "pgup")

				Expect(before).NotTo(ContainSubstring(cursorText(m)))
				Expect(before).To(ContainSubstring(neighbour(cursorText(m), 1)))
			})
		})
	})

	Describe("moving by loud gap and day", func() {
		// at1950 is the demo's checkout timeline with the cursor on #21, at Nov 19 19:50.
		at1950 := func(match viewer.Match) tea.Model {
			m, _ := press(open(demo(), match, l), "@")
			m, _ = press(typeText(m, "Nov 19 19:50"), "enter")
			return m
		}

		It("lands on #22, after the 28m gap, on ] from the 19:50 event", func() {
			m := at1950(viewer.Match{})
			Expect(cursorLine(m)).To(HaveSuffix("#21"))

			m, _ = press(m, "]")
			Expect(cursorLine(m)).To(HaveSuffix("#22"))
			Expect(lines(m)[cursorIndex(m)-1]).To(ContainSubstring("28m · nothing recorded"))
		})

		It("steps back to the loud gap above on [, and says when there is none further", func() {
			m, _ := press(at1950(viewer.Match{}), "]", "j", "[")
			Expect(cursorLine(m)).To(HaveSuffix("#22"))

			m, _ = press(m, "G")
			last := cursorLine(m)
			m, _ = press(m, "]")
			Expect(cursorLine(m)).To(Equal(last))
			Expect(statusLine(m)).To(ContainSubstring("no later loud gap"))

			m, _ = press(m, "g", "[")
			Expect(statusLine(m)).To(ContainSubstring("no earlier loud gap"))
		})

		It("says there are no gaps under a filter on ] and [", func() {
			m := open(demo(), viewer.Match{Tags: []string{"db"}}, l)
			before := cursorLine(m)

			for _, k := range []string{"]", "["} {
				m, _ = press(m, k)
				Expect(cursorLine(m)).To(Equal(before))
				Expect(statusLine(m)).To(ContainSubstring("no gaps under a filter"))
			}
		})

		It("moves to the first event of the next day on }, and back to the top of a day on {", func() {
			m, _ := press(at1950(viewer.Match{}), "}")
			Expect(cursorLine(m)).To(HaveSuffix("#45"))
			Expect(lines(m)[cursorIndex(m)-1]).To(ContainSubstring("── Fri 2026-11-20"))
			m, _ = press(m, "{")
			Expect(cursorLine(m)).To(HaveSuffix("#44"))

			m, _ = press(at1950(viewer.Match{}), "{")
			Expect(cursorLine(m)).To(HaveSuffix("#44"))

			m, _ = press(m, "G", "}")
			Expect(statusLine(m)).To(ContainSubstring("no later day"))
			m, _ = press(m, "g", "{")
			Expect(statusLine(m)).To(ContainSubstring("no earlier day"))
		})
	})

	Describe("expanding every event", func() {
		It("expands every event on E, and collapses them all on E again", func() {
			m := open(demo(), viewer.Match{}, l)
			before := screen(m)

			m, _ = press(m, "E")
			for _, e := range demo().Events {
				Expect(detailOf(m, e.ID)).NotTo(BeEmpty(), e.ID)
			}

			m, _ = press(m, "E")
			Expect(screen(m)).To(Equal(before))
		})

		It("keeps an event a filter hides open across E", func() {
			hidden := fixture().Events[0].ID
			m, _ := press(open(fixture(), viewer.Match{}, l), "enter", "s")
			l.next = fixture()
			l.next.Unfiltered, l.next.Events = l.next.Events, l.next.Events[1:2]
			m, cmd := press(typeText(m, "slack"), "enter")
			m = settle(m, cmd)

			m, _ = press(m, "E", "E")
			l.next = fixture()
			m, cmd = press(m, "x")
			m = settle(m, cmd)

			Expect(detailOf(m, hidden)).NotTo(BeEmpty())
		})

		It("does nothing on an empty list", func() {
			empty := fixture()
			empty.Events = []timeline.Event{}
			m := open(empty, viewer.Match{Contains: "zebra"}, l)
			before := screen(m)
			m, _ = press(m, "E", "]", "}", "ctrl+d", "ctrl+u")
			Expect(screen(m)).To(Equal(before))
		})

		It("expands every event on E when only some are open", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "enter", "E")
			for _, e := range demo().Events {
				Expect(detailOf(m, e.ID)).NotTo(BeEmpty(), e.ID)
			}
		})
	})

	Describe("its filter keys", func() {
		initial := viewer.Match{Sources: []string{"pagerduty"}, Tags: []string{"phase:detect"}, Contains: "primary"}

		It("loads events from any of the sources s is given, keeping the rest of the filter", func() {
			m, _ := press(open(fixture(), initial, l), "s")
			m, cmd := press(typeText(m, "0"), "esc")
			Expect(cmd).To(BeNil())
			m, _ = press(m, "s")
			_, cmd = press(typeText(m, ", mongod, slack"), "enter")
			settle(m, cmd)

			Expect(l.matches).To(Equal([]viewer.Match{
				{Sources: []string{"pagerduty", "mongod", "slack"}, Tags: []string{"phase:detect"}, Contains: "primary"},
			}))
		})

		It("loads events carrying every tag t is given", func() {
			m, _ := press(open(fixture(), initial, l), "t")
			_, cmd := press(typeText(m, ",election"), "enter")
			settle(m, cmd)

			Expect(l.matches).To(HaveExactElements(HaveField("Tags", []string{"phase:detect", "election"})))
		})

		It("loads events whose text contains what f is given", func() {
			m, _ := press(open(fixture(), initial, l), "f")
			_, cmd := press(typeText(m, " stepped"), "enter")
			settle(m, cmd)

			Expect(l.matches).To(HaveExactElements(HaveField("Contains", "primary stepped")))
		})

		It("matches the text f is given as typed, spaces included", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "f")
			_, cmd := press(typeText(m, " primary "), "enter")
			settle(m, cmd)

			Expect(l.matches).To(HaveExactElements(HaveField("Contains", " primary ")))
		})

		It("clears the text filter given only spaces", func() {
			m, _ := press(open(fixture(), initial, l), "f")
			for range len("primary") {
				m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			}
			_, cmd := press(typeText(m, "  "), "enter")
			settle(m, cmd)

			Expect(l.matches).To(HaveExactElements(HaveField("Contains", "")))
		})

		It("names each tag t is given once", func() {
			m, _ := press(open(fixture(), initial, l), "t")
			_, cmd := press(typeText(m, ", election, phase:detect,election"), "enter")
			settle(m, cmd)

			Expect(l.matches).To(HaveExactElements(HaveField("Tags", []string{"phase:detect", "election"})))
		})

		It("clears a filter given an empty value", func() {
			m, _ := press(open(fixture(), initial, l), "s")
			for range len("pagerduty") {
				m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			}
			_, cmd := press(m, "enter")
			settle(m, cmd)

			Expect(l.matches).To(HaveExactElements(HaveField("Sources", BeEmpty())))
		})

		Describe("keeps its columns when a filter is applied and cleared", func() {
			// columns are the display columns where #1's seq, text and source start.
			columns := func(m tea.Model) [3]int {
				GinkgoHelper()
				for line := range strings.SplitSeq(screen(m), "\n") {
					beforeText, _, ok := strings.Cut(line, "Pager fires for db-2")
					if !ok {
						continue
					}
					beforeSeq, _, _ := strings.Cut(line, "#1")
					beforeSource, _, _ := strings.Cut(line, "slack")
					return [3]int{lipgloss.Width(beforeSeq), lipgloss.Width(beforeText), lipgloss.Width(beforeSource)}
				}
				Fail("no row for #1")
				return [3]int{}
			}
			slackOnly := func() viewer.Snapshot {
				s := fixture()
				s.Unfiltered, s.Events = s.Events, s.Events[1:2]
				return s
			}
			unfilter := func(m tea.Model) tea.Model {
				GinkgoHelper()
				m, _ = press(m, "s")
				for range len("slack") {
					m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
				}
				l.next = fixture()
				_, cmd := press(m, "enter")
				return settle(m, cmd)
			}

			It("opened unfiltered", func() {
				m := open(fixture(), viewer.Match{}, l)
				want := columns(m)

				m, _ = press(m, "s")
				l.next = slackOnly()
				m, cmd := press(typeText(m, "slack"), "enter")
				m = settle(m, cmd)
				Expect(columns(m)).To(Equal(want))

				Expect(columns(unfilter(m))).To(Equal(want))
			})

			It("opened under a match", func() {
				want := columns(open(fixture(), viewer.Match{}, l))
				m := open(slackOnly(), viewer.Match{Sources: []string{"slack"}}, l)
				Expect(columns(m)).To(Equal(want))

				Expect(columns(unfilter(m))).To(Equal(want))
			})
		})
	})

	Describe("clearing filters", func() {
		filtered := viewer.Match{Sources: []string{"mongod"}, Tags: []string{"election"}}

		It("clears every filter on x, keeping the cursor on its event", func() {
			kept := fixture()
			kept.Events = kept.Events[2:4]
			m, _ := press(open(kept, filtered, l), "down")
			Expect(cursorLine(m)).To(ContainSubstring("#3"))
			m, cmd := press(m, "x")
			m = settle(m, cmd)

			Expect(l.matches).To(HaveExactElements(viewer.Match{}))
			Expect(strings.Split(screen(m), "\n")[1]).To(HavePrefix("5 events"))
			Expect(cursorLine(m)).To(ContainSubstring("#3"))
		})

		It("clears every filter on esc once no search is open", func() {
			_, cmd := press(open(fixture(), filtered, l), "esc")
			cmd()

			Expect(l.matches).To(HaveExactElements(viewer.Match{}))
		})

		It("clears the search before the filters on esc", func() {
			m, _ := press(open(fixture(), filtered, l), "/")
			m, _ = press(typeText(m, "primary"), "enter")
			m, cmd := press(m, "esc")
			Expect(cmd).To(BeNil())
			Expect(l.matches).To(BeEmpty())

			_, cmd = press(m, "esc")
			cmd()
			Expect(l.matches).To(HaveExactElements(viewer.Match{}))
		})

		It("does nothing on x with no filter", func() {
			_, cmd := press(open(fixture(), viewer.Match{}, l), "x")

			Expect(cmd).To(BeNil())
		})
	})

	Describe("loading", func() {
		It("builds a filter on the one still loading", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "s")
			m, _ = press(typeText(m, "mongod"), "enter")
			m, _ = press(m, "t")
			_, cmd := press(typeText(m, "election"), "enter")
			cmd()

			Expect(l.matches).To(Equal([]viewer.Match{{Sources: []string{"mongod"}, Tags: []string{"election"}}}))
		})

		It("shows the newest load when an older one finishes after it", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "s")
			m, first := press(typeText(m, "mongod"), "enter")
			m, _ = press(m, "t")
			m, second := press(typeText(m, "election"), "enter")
			newer, older := second(), first()
			m, _ = m.Update(newer)
			m, _ = m.Update(older)

			Expect(screen(m)).To(ContainSubstring("source: mongod · tag: election"))
		})

		It("builds the next filter on the events showing when a load fails", func() {
			l.err = errors.New("the database is busy")
			m, _ := press(open(fixture(), viewer.Match{}, l), "s")
			m, cmd := press(typeText(m, "mongod"), "enter")
			m = settle(m, cmd)
			m, _ = press(m, "t")
			_, cmd = press(typeText(m, "election"), "enter")
			cmd()

			Expect(l.matches).To(HaveExactElements(HaveField("Sources", ConsistOf("mongod")), Equal(viewer.Match{Tags: []string{"election"}})))
		})

		It("keeps the cursor where it moved while a load was running", func() {
			m, cmd := press(open(fixture(), viewer.Match{}, l), "r")
			m, _ = press(m, "down")

			Expect(cursorLine(settle(m, cmd))).To(ContainSubstring("#1"))
		})
	})

	Describe("jumping to a time", func() {
		It("moves the cursor to the first event at or after the time @ is given", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "2026-09-11 00:05"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("#4"))
		})

		It("reads a time pasted at @", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")
			m, _ = m.Update(tea.PasteMsg{Content: "2026-09-11 00:05"})
			m, _ = press(m, "enter")

			Expect(cursorLine(m)).To(ContainSubstring("#4"))
		})

		It("moves the cursor to the last event when every event is earlier", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "2026-09-12 12:00"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("#5"))
		})

		It("shows why a time it cannot read was rejected, leaving the cursor where it was", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "gibberish"), "enter")

			Expect(screen(m)).To(ContainSubstring(`time "gibberish"`))
			Expect(cursorLine(m)).To(ContainSubstring("#2"))
		})

		It("reads a time of day on the cursor's day", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "down", "@")
			m, _ = press(typeText(m, "00:40"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("#3"))
		})

		It("counts a relative time from the cursor's time", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "down", "down", "down", "@")
			m, _ = press(typeText(m, "-40m"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("#4"))
		})

		It("reads a time in the viewer's zone, not the cursor event's own offset", func() {
			mixed := fixture()
			mixed.Events, mixed.Annotations = ownOffsetEvents(), nil

			m, _ := press(open(mixed, viewer.Match{}, l), "down", "@")
			m, _ = press(typeText(m, "09:00"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("E13"))
		})

		It("says how far past the end a later time falls", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "Sep 20"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("#5"))
			Expect(screen(m)).To(ContainSubstring("Sep 20 is 8d23h past the end"))
		})

		It("says how far past the end a later time falls in a timeline of day-precision events", func() {
			m, _ := press(open(days(), viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "Sep 30"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("#3"))
			Expect(screen(m)).To(ContainSubstring("Sep 30 is 14d00h past the end"))
		})

		It("says how far before the start an earlier time falls", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "G", "@")
			m, _ = press(typeText(m, "Sep 10 20:00"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("#2"))
			Expect(screen(m)).To(ContainSubstring("Sep 10 20:00 is 3h14m before the start"))
		})

		It("says nothing of a time within the last event's interval", func() {
			s := fixture()
			s.Events = s.Events[:3]
			m, _ := press(open(s, viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "2026-09-11 00:30"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("#4"))
			Expect(screen(m)).NotTo(ContainSubstring("past the end"))
		})

		It("clears what it said at the next key", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "Sep 20"), "enter")
			m, _ = press(m, "k")

			Expect(screen(m)).NotTo(ContainSubstring("past the end"))
		})

		It("counts an hour from the cursor's exact time, not from the start of its hour", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "down", "down", "down", "@")
			m, _ = press(typeText(m, "-1h"), "enter")

			Expect(cursorLine(m)).To(ContainSubstring("#1"))
		})

		It("keeps the window's height when a wrapped message follows a jump that stays on the cursor's event", func() {
			m, _ := open(fixture(), viewer.Match{}, l).Update(tea.WindowSizeMsg{Width: 60, Height: 20})
			m, _ = press(m, "G", "@")
			m, _ = press(typeText(m, "around 2026-09-20T00:00:00.000000000-04:00"), "enter")

			Expect(screen(m)).To(ContainSubstring("is 8d23h past the"))
			Expect(strings.Split(screen(m), "\n")).To(HaveLen(20))
		})

		It("shows the forms it takes in the prompt", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")

			Expect(screen(m)).To(ContainSubstring("Jump to time: such as 20:18, -2h or Nov 19 14:05"))
		})

		It("draws those forms italic, never faint", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")

			Expect(sgrBefore(profiled(m, colorprofile.ANSI), "-2h or Nov 19 14:05")).To(Equal("3"))
		})
	})

	Describe("refreshing", func() {
		It("reloads under the same filter and keeps the cursor on the same event", func() {
			match := viewer.Match{Tags: []string{"phase:detect"}}
			earlier := timeline.Event{
				ID: "0199a1b2-0000-7000-8000-000000000006", Seq: 6, OccurredAt: utc(11, 2, 0, 0),
				Precision: timeline.PrecisionSecond, Text: "Added while open",
			}
			l.next.Events = append([]timeline.Event{earlier}, l.next.Events...)

			m, _ := press(open(fixture(), match, l), "down")
			m, cmd := press(m, "r")
			m = settle(m, cmd)

			Expect(l.matches).To(Equal([]viewer.Match{match}))
			Expect(screen(m)).To(ContainSubstring("Added while open"))
			Expect(cursorLine(m)).To(ContainSubstring("#1"))
		})

		It("moves the cursor to the event nearest in time when its event is deleted", func() {
			l.next.Events = slices.DeleteFunc(l.next.Events, func(e timeline.Event) bool { return e.Seq == 4 })

			m, _ := press(open(fixture(), viewer.Match{}, l), "down")
			m, _ = press(m, "down")
			m, cmd := press(m, "r")
			m = settle(m, cmd)

			Expect(cursorLine(m)).To(ContainSubstring("#1"))
		})

		It("moves the cursor to the new last event when the last event is deleted", func() {
			l.next.Events = l.next.Events[:len(l.next.Events)-1]

			m, _ := press(open(fixture(), viewer.Match{}, l), "G")
			m, cmd := press(m, "r")
			m = settle(m, cmd)

			Expect(cursorLine(m)).To(ContainSubstring("#3"))
		})

		It("keeps the cursor's event on its line when events arrive above it", func() {
			snapshot := demoOverlay("inc-7314-checkout")
			first := snapshot.Events[0]
			l.next = snapshot
			l.next.Events = append([]timeline.Event{{
				ID: "0199a1b2-0000-7000-8000-0000000000ff", TimelineID: first.TimelineID, Seq: 999,
				OccurredAt: first.OccurredAt.Add(-time.Hour), Precision: timeline.PrecisionMinute, Text: "Arrived above",
			}}, snapshot.Events...)
			cursorAt := func(m tea.Model) (int, string) {
				lines := strings.Split(screen(m), "\n")
				i := slices.IndexFunc(lines, func(s string) bool { return strings.Contains(s, "›") })
				Expect(i).To(BeNumerically(">=", 0))
				return i, regexp.MustCompile(`#\d+`).FindString(lines[i])
			}

			m, _ := press(open(snapshot, viewer.Match{}, l), "pgdown")
			m, _ = press(m, "up")
			m, _ = press(m, "up")
			m, _ = press(m, "up")
			line, seq := cursorAt(m)
			m, cmd := press(m, "r")
			m = settle(m, cmd)

			lineAfter, seqAfter := cursorAt(m)
			Expect(lineAfter).To(Equal(line))
			Expect(seqAfter).To(Equal(seq))
		})

		It("shows a failed load and keeps the events it had", func() {
			l.err = errors.New("the database is busy")
			m, cmd := press(open(fixture(), viewer.Match{}, l), "r")
			m = settle(m, cmd)

			Expect(screen(m)).To(ContainSubstring("the database is busy"))
			Expect(screen(m)).To(ContainSubstring("Primary stepped down"))
		})

		It("shows a failed load that lands while a prompt is open once the prompt closes", func() {
			l.err = errors.New("the database is busy")
			m, cmd := press(open(fixture(), viewer.Match{}, l), "r")
			m, _ = press(m, "@")
			m = settle(m, cmd)
			m, _ = press(typeText(m, "x"), "esc")

			Expect(screen(m)).To(ContainSubstring("the database is busy"))
		})

		It("drops a failed load's message once a later load succeeds", func() {
			l.err = errors.New("the database is busy")
			m, failed := press(open(fixture(), viewer.Match{}, l), "r")
			m, _ = press(m, "t")
			m = settle(m, failed)
			l.err = nil
			m, cmd := press(typeText(m, "phase:detect"), "enter")
			m = settle(m, cmd)

			Expect(screen(m)).NotTo(ContainSubstring("the database is busy"))
		})

		wrappedFailure := func() tea.Model {
			l.err = errors.New(`tag "Election": must be at most 64 lowercase letters, digits or "._:/-", ` +
				"starting with a letter or digit. Did you mean `election`?")
			m, cmd := press(open(fixture(), viewer.Match{}, l), "r")
			return settle(m, cmd)
		}

		It("wraps a failure too long for one line, keeping its hint and the window's height", func() {
			m := wrappedFailure()

			Expect(screen(m)).To(ContainSubstring("Did you mean `election`?"))
			Expect(strings.Split(screen(m), "\n")).To(HaveLen(20))
		})

		It("clears a wrapped failure at the next key, keeping the window's height", func() {
			m, _ := press(wrappedFailure(), "k")

			Expect(screen(m)).NotTo(ContainSubstring("Did you mean `election`?"))
			Expect(strings.Split(screen(m), "\n")).To(HaveLen(20))
		})

		withArrival := func(texts ...string) viewer.Snapshot {
			s := fixture()
			for _, text := range texts {
				s.Events = arriving(s.Events, text)
			}
			return s
		}

		It("says how many events a reload of the changed database brought", func() {
			m := viewer.Watched(open(fixture(), viewer.Match{}, l), withArrival("Watching from the viewer"), nil)

			Expect(screen(m)).To(ContainSubstring("1 new event"))
			matchGolden("arrivals", screen(m))
			expectFloors(profiled(m, colorprofile.ANSI))
		})

		It("says it on one line at 60 columns", func() {
			m := viewer.Watched(resize(open(fixture(), viewer.Match{}, l), 60, 20), withArrival("Watching from the viewer"), nil)

			Expect(strings.TrimSpace(statusLine(m))).To(Equal("1 new event"))
			Expect(lines(m)).To(HaveLen(20))
		})

		It("says how many of the new events the filter hides", func() {
			match := viewer.Match{Tags: []string{"phase:detect"}}
			before := fixture()
			before.Unfiltered = before.Events
			before.Events = before.Events[:1]
			after := before
			for _, text := range []string{"First", "Second", "Third"} {
				after.Unfiltered = arriving(after.Unfiltered, text)
			}
			after.Events = arriving(before.Events, "First")

			m := viewer.Watched(open(before, match, l), after, nil)

			Expect(statusLine(m)).To(ContainSubstring("3 new events · 2 hidden by the filter"))
		})

		It("keeps a did-you-mean across a reload", func() {
			tagged := fixture()
			tagged.Tags = []string{"election", "phase:detect", "phase:review"}
			l.next = tagged
			l.next.Events = nil
			m, _ := press(open(tagged, viewer.Match{}, l), "t")
			m, cmd := press(typeText(m, "detect"), "enter")
			m = settle(m, cmd)
			Expect(statusLine(m)).To(ContainSubstring("tab → phase:detect"))

			arrived := withArrival("Watching from the viewer")
			arrived.Tags = tagged.Tags
			m = viewer.Watched(m, arrived, nil)

			Expect(statusLine(m)).To(ContainSubstring("tab → phase:detect"))
		})

		DescribeTable("what a check finds the watched files did",
			func(sizes []int64, want []string) {
				Expect(viewer.Observe(sizes...)).To(Equal(want))
			},
			Entry("files that stay as first seen", []int64{1, 1, 1}, []string{"unchanged", "unchanged", "unchanged"}),
			Entry("a change that stops", []int64{1, 2, 2}, []string{"unchanged", "settling", "settled"}),
			Entry("a change undone before it settles", []int64{1, 2, 1}, []string{"unchanged", "settling", "unchanged"}),
			Entry("a burst that runs out of quick checks", []int64{1, 2, 3, 4, 5, 6},
				[]string{"unchanged", "settling", "settling", "settling", "settling", "settled"}),
		)

		It("keeps a jump's parse error across a reload that brings events", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "@")
			m, _ = press(typeText(m, "zzz"), "enter")
			before := statusLine(m)
			Expect(strings.TrimSpace(before)).NotTo(BeEmpty())

			m = viewer.Watched(m, withArrival("Watching from the viewer"), nil)

			Expect(statusLine(m)).To(Equal(before))
		})

		It("keeps a rejected tag's offer across a reload, and tab still takes it", func() {
			tagged := fixture()
			tagged.Tags = []string{"election", "phase:detect", "phase:review"}
			l.next = tagged
			m, _ := press(open(tagged, viewer.Match{}, l), "t")
			m, _ = press(typeText(m, "Phase:Detect"), "enter")
			before := statusLine(m)
			Expect(before).To(ContainSubstring("tab → phase:detect"))

			m = viewer.Watched(m, tagged, nil)
			Expect(statusLine(m)).To(Equal(before))

			m, cmd := press(m, "tab")
			settle(m, cmd)
			Expect(l.matches).To(Equal([]viewer.Match{{Tags: []string{"phase:detect"}}}))
		})

		It("replaces a failed r's message with what a later reload brought", func() {
			l.err = errors.New("the database is busy")
			m, cmd := press(open(fixture(), viewer.Match{}, l), "r")
			m = settle(m, cmd)

			m = viewer.Watched(m, withArrival("Watching from the viewer"), nil)

			Expect(statusLine(m)).NotTo(ContainSubstring("the database is busy"))
			Expect(statusLine(m)).To(ContainSubstring("1 new event"))
		})

		It("keeps the cursor row on its line when an arrival takes the gap above it", func() {
			s := fixture()
			template := s.Events[0]
			s.Events = nil
			for i := range 60 {
				at := utc(11, 12, i, 0)
				if i >= 30 {
					at = at.Add(3 * time.Hour)
				}
				e := template
				e.ID, e.Seq, e.OccurredAt, e.Text = fmt.Sprintf("0199a1b2-0000-7000-8000-0000000003%02d", i), int64(i+1), at, fmt.Sprintf("Event %d", i+1)
				e.Tags, e.Source = nil, nil
				s.Events = append(s.Events, e)
			}
			arrival := s.Events[30]
			arrival.ID, arrival.Seq, arrival.OccurredAt, arrival.Text = "0199a1b2-0000-7000-8000-0000000003ff", 99, arrival.OccurredAt.Add(-time.Minute), "Arrived in the gap"
			l.next = s
			l.next.Events = slices.Insert(slices.Clone(s.Events), 30, arrival)
			cursorAt := func(m tea.Model) (int, string) {
				lines := strings.Split(screen(m), "\n")
				i := slices.IndexFunc(lines, func(s string) bool { return strings.Contains(s, "›") })
				Expect(i).To(BeNumerically(">=", 0))
				return i, regexp.MustCompile(`#\d+`).FindString(lines[i])
			}

			m := open(s, viewer.Match{}, l)
			for range 30 {
				m, _ = press(m, "down")
			}
			line, seq := cursorAt(m)
			Expect(seq).To(Equal("#31"))
			m, cmd := press(m, "r")
			m = settle(m, cmd)

			lineAfter, seqAfter := cursorAt(m)
			Expect(seqAfter).To(Equal(seq))
			Expect(lineAfter).To(Equal(line))
		})

		It("counts an arrival in its timeline's legend item", func() {
			before := overlay()
			after := overlay()
			added := after.Events[3]
			added.ID, added.Seq, added.OccurredAt, added.Text = "0199a1b2-0000-7000-8000-0000000000a3", 3, added.OccurredAt.Add(time.Minute), "Arrived"
			after.Events = append(after.Events, added)
			after = counted(after)
			m := resize(open(before, viewer.Match{}, l), 120, 20)
			Expect(lines(m)[2]).To(ContainSubstring("mongo-failover 2"))

			m = viewer.Watched(m, after, nil)

			Expect(lines(m)[2]).To(ContainSubstring("mongo-failover 3"))
		})

		It("adds up the events every reload brought until a key", func() {
			m := viewer.Watched(open(fixture(), viewer.Match{}, l), withArrival("One"), nil)
			m = viewer.Watched(m, withArrival("One", "Two", "Three"), nil)

			Expect(statusLine(m)).To(ContainSubstring("3 new events"))
		})

		It("shows a failed reload, keeping the events, until a later one brings events", func() {
			m := viewer.Watched(open(fixture(), viewer.Match{}, l), viewer.Snapshot{}, errors.New("the database is busy"))

			Expect(screen(m)).To(SatisfyAll(ContainSubstring("the database is busy"), ContainSubstring("Primary stepped down")))

			m = viewer.Watched(m, withArrival("Watching from the viewer"), nil)

			Expect(screen(m)).NotTo(ContainSubstring("the database is busy"))
			Expect(statusLine(m)).To(ContainSubstring("1 new event"))
		})

		It("reads once on r pressed twice before the first read lands", func() {
			m, first := press(open(fixture(), viewer.Match{}, l), "r")
			m, second := press(m, "r")
			Expect(second).To(BeNil())

			settle(m, first)
			Expect(l.matches).To(HaveLen(1))
		})
	})

	Describe("running on a terminal", func() {
		run := func(ctx context.Context, keys string) error {
			in, typed := io.Pipe()
			DeferCleanup(typed.Close)
			go func() { _, _ = typed.Write([]byte(keys)) }()

			return viewer.Run(ctx, viewer.Terminal{In: in, Out: io.Discard}, viewer.Options{
				Snapshot: fixture(), Load: l.load, Location: newYork(), ZoneLabel: "America/New_York",
				Now: func() time.Time { return utc(12, 21, 30, 0) },
			})
		}

		It("returns ErrInterrupted on ctrl+c", func() {
			Expect(run(context.Background(), "\x03")).To(MatchError(viewer.ErrInterrupted))
		})

		// A panic takes the same path as a cancelled context, and bubbletea prints its stack
		// straight to stderr, so the context stands in for it here.
		It("returns every other end of the program as an error, never as an interruption", func() {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			err := run(ctx, "")

			Expect(err).To(MatchError(context.Canceled))
			Expect(err).NotTo(MatchError(viewer.ErrInterrupted))
		})
	})

	Describe("the overview", func() {
		checkout := func() tea.Model { return open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l) }
		trimmed := func(m tea.Model) []string {
			var out []string
			for _, line := range lines(m) {
				out = append(out, strings.TrimSpace(line))
			}
			return out
		}

		It("opens the timeline's overview on i", func() {
			m, _ := press(checkout(), "i")
			matchGolden("overview", screen(m))
		})

		It("shows every annotation on the whole timeline with its author, every ref, the tags and the sources", func() {
			m, _ := press(resize(checkout(), 80, 400), "i")
			shown := screen(m)

			for _, head := range []string{"💬 comment  👤 deshawn", "💬 comment  👤 priya", "🧾 evidence   📡 bridge-call   👤 deshawn", "💬 comment  👤 claude"} {
				Expect(regexp.MustCompile(`(?m)^ +`+regexp.QuoteMeta(head)+` *$`).FindAllString(shown, -1)).To(HaveLen(1), head)
			}
			for _, ref := range []string{"INC-7314", "PD-88412", "https://example.slack.com/archives/C07INC7314", "https://status.example.com/incidents/7314"} {
				Expect(shown).To(ContainSubstring(ref))
			}
			all := trimmed(m)
			start := slices.Index(all, "Tags") + 1
			tags := strings.Join(all[start:start+slices.Index(all[start:], "")], "  ")
			Expect(tags).To(MatchRegexp(`^(cause:\S+ \d+  )+(phase:\S+ \d+  )+[^cp]`))
			Expect(tags).To(ContainSubstring("  db 2"))
			Expect(all).To(ContainElement("Sources"))
			Expect(all).To(ContainElement(HavePrefix("▌ 📎 bridge-call-notes.md · ")))
		})

		It("says there are no tags and no sources under their headings when no event has one", func() {
			m, _ := press(open(demoOverlay("inc-7350-search-latency"), viewer.Match{}, l), "i")
			shown := lines(m)
			below := func(heading string) string {
				i := slices.IndexFunc(shown, func(line string) bool { return strings.TrimRight(line, " ") == "  "+heading })
				Expect(i).NotTo(Equal(-1), heading)
				return strings.TrimRight(shown[i+1], " ")
			}

			Expect(below("Tags")).To(Equal("    No tags."))
			Expect(below("Sources")).To(Equal("    No sources."))
		})

		It("wraps a long title past its first line at the detail's indent and full width", func() {
			s := demoOverlay("inc-7314-checkout")
			s.Timelines[0].Title = strings.Repeat("word ", 30)
			m, _ := press(resize(open(s, viewer.Match{}, l), 60, 40), "i")
			shown := lines(m)

			first := slices.IndexFunc(shown, func(line string) bool { return strings.HasPrefix(line, "  inc-7314-checkout  word") })
			continued := strings.TrimRight(shown[first+1], " ")
			Expect(continued).To(HavePrefix("    word"))
			firstText := strings.TrimPrefix(strings.TrimRight(shown[first], " "), "  inc-7314-checkout  ")
			Expect(len(strings.TrimSpace(continued))).To(BeNumerically(">", len(firstText)))
		})

		It("rewraps to the new width when the window narrows while it is open", func() {
			m, _ := press(checkout(), "i")
			m = resize(m, 60, 20)

			Expect(screen(m)).To(ContainSubstring("https://example.slack.com/archives/C07INC7314"))
			for _, line := range lines(m)[:19] {
				Expect(lipgloss.Width(line)).To(BeNumerically("<=", 60), line)
			}
		})

		It("closes on esc and on i, and quits on q", func() {
			before := screen(checkout())
			for _, closing := range []string{"esc", "i"} {
				m, _ := press(checkout(), "i", closing)
				Expect(screen(m)).To(Equal(before), closing)
			}

			_, cmd := press(checkout(), "i", "q")
			Expect(cmd()).To(BeAssignableToTypeOf(tea.QuitMsg{}))
		})

		It("scrolls to its last line on G and back to Overview on g", func() {
			tall, _ := press(resize(checkout(), 80, 400), "i")
			all := trimmed(tall)
			last := ""
			for _, line := range all[slices.Index(all, "Sources"):] {
				if line == "" {
					break
				}
				last = line
			}

			m, _ := press(checkout(), "i", "G")
			Expect(trimmed(m)).To(ContainElement(last))
			Expect(trimmed(m)[2]).NotTo(Equal("Overview"))

			m, _ = press(m, "g")
			Expect(trimmed(m)[2]).To(Equal("Overview"))
		})

		It("heads each timeline of an overlay's overview with its legend item, then its title", func() {
			s := demoOverlay(incAll()...)
			m, _ := press(resize(openOverlay(s, l), 80, 400), "i")
			shown := strings.Split(profiled(m, colorprofile.ANSI), "\n")
			bars := regexp.MustCompile(`\x1b\[([0-9;]*)m▍`)

			for i, item := range []string{"checkout 46", "ledger-db 22", "ledger-v4.12-rollout 17", "edge-tls 9", "customer-impact 16"} {
				head := fmt.Sprintf("%d▍%s  %s", i+1, item, s.Timelines[i].Title[:20])
				Expect(trimmed(m)).To(ContainElement(HavePrefix(head)), item)
				at := slices.IndexFunc(shown, func(row string) bool { return strings.HasPrefix(row, fmt.Sprintf("  %d\x1b", i+1)) })
				Expect(at).To(BeNumerically(">=", 0), item)
				bar := bars.FindStringSubmatch(shown[at])
				Expect(bar).NotTo(BeNil(), shown[at])
				Expect(bar[1]).To(Equal(bars.FindAllStringSubmatch(shown[2], -1)[i][1]), item)
			}
		})

		DescribeTable("shows a control character stored in a timeline's name or title as visible text in the overview and the meta line",
			func(control, visible string, raw []string) {
				s := demoOverlay("inc-7314-checkout", "inc-7314-ledger-db")
				s.Timelines[0].Name = "inc-7314-checkout" + control
				s.Timelines[0].Title = "Checkout" + control
				overview, _ := press(resize(open(s, viewer.Match{}, l), 120, 400), "i")
				expanded := expand22(resize(open(s, viewer.Match{}, l), 120, 20))

				expectShownVisibly(overview, []string{"checkout", "Checkout"}, visible, raw)
				expectShownVisibly(expanded, []string{"checkout", "Checkout"}, visible, raw)
			},
			controlCharacters,
		)

		DescribeTable("shows a control character in an annotation on the whole timeline, a ref or a title as visible text, never sending it",
			func(control, visible string, raw []string) {
				s := demoOverlay("inc-7314-checkout")
				s.Timelines[0].Title = "title" + control
				s.Timelines[0].Refs = []string{"ref" + control}
				i := slices.IndexFunc(s.Annotations, func(a timeline.Annotation) bool { return a.EventID == nil })
				s.Annotations[i].Body, s.Annotations[i].Author = "body"+control, new("author"+control)
				m, _ := press(resize(open(s, viewer.Match{}, l), 80, 400), "i")

				expectShownVisibly(m, []string{"title", "ref", "body", "author"}, visible, raw)
			},
			controlCharacters,
		)

		It("fits 60 by 20", func() {
			m, _ := press(resize(checkout(), 60, 20), "i")
			shown := lines(m)

			Expect(shown).To(HaveLen(20))
			for _, line := range shown {
				Expect(lipgloss.Width(line)).To(BeNumerically("<=", 60), line)
			}
		})

		It("offers i in the key bar only when the whole bar fits with it", func() {
			Expect(keyBar(resize(checkout(), 120, 20))).To(ContainSubstring("i overview • ? keys"))
			Expect(keyBar(checkout())).To(SatisfyAll(Not(ContainSubstring("i overview")), HaveSuffix("q quit")))
		})

		It("measures the search bar, not the plain one, while a search is set", func() {
			m := resize(checkout(), 87, 20)
			Expect(keyBar(m)).To(ContainSubstring("i overview"))

			m, _ = press(m, "/")
			m = typeText(m, "ledger")
			m, _ = press(m, "enter")
			Expect(keyBar(m)).To(SatisfyAll(ContainSubstring("n/N match"), Not(ContainSubstring("i overview")), HaveSuffix("q quit")))
		})
	})

	Describe("its key bar", func() {
		It("ends the key bar in ? keys • q quit at every width from 60 columns", func() {
			searched, _ := press(open(fixture(), viewer.Match{}, l), "/")
			searched, _ = press(typeText(searched, "ed"), "enter")
			for _, m := range []tea.Model{open(fixture(), viewer.Match{}, l), searched, open(demoOverlay(incAll()...), viewer.Match{}, l)} {
				for width := 60; width <= 120; width++ {
					bar := keyBar(resize(m, width, 20))
					Expect(lipgloss.Width(bar)).To(BeNumerically("<=", width), bar)
					Expect(bar).To(HaveSuffix("? keys • q quit"), bar)
				}
			}
		})

		It("drops the actions nearest ? keys first", func() {
			m := open(fixture(), viewer.Match{}, l)

			Expect(keyBar(resize(m, 60, 20))).To(Equal("enter expand • s/t/f filter • / search • ? keys • q quit"))
			Expect(keyBar(resize(m, 80, 20))).To(Equal("enter expand • s/t/f filter • / search • @ jump • l link • ? keys • q quit"))
		})

		It("lists only the jump prompt's keys while it is open", func() {
			m := open(fixture(), viewer.Match{}, l)

			jumping, _ := press(m, "@")
			Expect(keyBar(jumping)).To(Equal("enter jump • esc close"))
			searching, _ := press(m, "/")
			Expect(keyBar(searching)).To(Equal("enter search • esc close"))
		})

		It("shows the key list's keys on ? and the overview's on i", func() {
			m := open(fixture(), viewer.Match{}, l)

			keyList, _ := press(m, "?")
			Expect(keyBar(keyList)).To(Equal("esc close • q quit"))
			overview, _ := press(m, "i")
			Expect(keyBar(overview)).To(Equal("↑/↓ scroll • esc close • q quit"))
		})
	})

	Describe("its header", func() {
		It("names the timeline and cuts its title to keep the zone", func() {
			m := open(demoTimeline("inc-7314-checkout"), viewer.Match{}, l)

			Expect(lines(m)[0]).To(Equal("inc-7314-checkout  Checkout 5xx storm during the Ear…  times in America/New_York"))
		})

		DescribeTable("drops the refs, then the span, whole to keep the annotations hint",
			func(width, height int, want string) {
				m := resize(open(demoOverlay("inc-7314-checkout"), viewer.Match{}, l), width, height)
				Expect(lines(m)[1]).To(Equal(want))
			},
			Entry("every fact at 120 columns", 120, 36, "46 events · Tue Nov 17 → Tue Nov 24 · INC-7314 · PD-88412 · +2 refs · 4 timeline annotations (i)"),
			Entry("without the refs at 80 columns", 80, 24, "46 events · Tue Nov 17 → Tue Nov 24 · 4 timeline annotations (i)"),
			Entry("without the refs and span at 60 columns", 60, 20, "46 events · 4 timeline annotations (i)"),
		)

		It("keeps the span under a filter", func() {
			s := demoOverlay("inc-7314-checkout")
			l.next = s
			l.next.Unfiltered, l.next.Events = s.Events, s.Events[:3]
			m, _ := press(open(s, viewer.Match{}, l), "f")
			m = typeText(m, "x")
			m, cmd := press(m, "enter")
			m = settle(m, cmd)

			Expect(lines(m)[1]).To(SatisfyAll(HavePrefix("3 events"), ContainSubstring("Tue Nov 17 → Tue Nov 24")))
		})

		It("names an overlay and fits each header line", func() {
			m := openOverlay(demoOverlay(incAll()...), l)
			shown := lines(m)

			Expect(shown[0]).To(SatisfyAll(HavePrefix("inc-7314-all"), HaveSuffix("times in America/New_York")))
			Expect(lipgloss.Width(shown[0])).To(BeNumerically("<=", 80))
			Expect(lipgloss.Width(shown[1])).To(BeNumerically("<=", 80))
		})

		It("counts the timelines of an unnamed overlay", func() {
			m := open(demoOverlay(incAll()...), viewer.Match{}, l)

			Expect(lines(m)[0]).To(HavePrefix("5 timelines "))
		})

		DescribeTable("shows a control character in a ref as visible text, never sending it",
			func(control, visible string, raw []string) {
				s := demoOverlay("inc-7314-checkout")
				s.Timelines[0].Refs = []string{"ref" + control}
				m := resize(open(s, viewer.Match{}, l), 200, 20)

				Expect(lines(m)[1]).To(ContainSubstring("ref" + visible))
				for _, r := range raw {
					Expect(m.View().Content).NotTo(ContainSubstring(r))
				}
			},
			controlCharacters,
		)
	})

	Describe("its legend", func() {
		legend := func(m tea.Model) string {
			return strings.TrimRight(lines(m)[2], " ")
		}
		// oneEventTimelines is a timeline per name, in order, each with one event a minute after the last.
		oneEventTimelines := func(names ...string) viewer.Snapshot {
			var s viewer.Snapshot
			for i, name := range names {
				id := fmt.Sprintf("0199a1b2-0000-7000-8000-0000000002%02d", i+1)
				s.Timelines = append(s.Timelines, timeline.Timeline{ID: id, Name: name})
				s.Events = append(s.Events, timeline.Event{
					ID: id + "e", TimelineID: id, Seq: 1, OccurredAt: utc(11, 3, i+1, 0), Precision: timeline.PrecisionSecond, Text: "x",
				})
			}

			return counted(s)
		}
		// canary is inc-7314-all filtered to its three canary events, all the rollout's.
		canary := func() viewer.Snapshot {
			s := demoOverlay(incAll()...)
			s.Unfiltered = s.Events
			s.Events = slices.DeleteFunc(slices.Clone(s.Events), func(e timeline.Event) bool { return !slices.Contains(e.Tags, "canary") })
			return counted(s)
		}
		openCanary := func() tea.Model {
			return openOptions(viewer.Options{Snapshot: canary(), Overlay: "inc-7314-all", Match: viewer.Match{Tags: []string{"canary"}}}, l)
		}
		canaryLegend := "1▍checkout 0   2▍ledger-db 0   3▍ledger-v4.12-rollout 3   4▍edge-tls 0   5▍customer-impact 0"

		It("counts each timeline's events in the legend of inc-7314-all", func() {
			m := resize(openOverlay(demoOverlay(incAll()...), l), 120, 20)

			Expect(legend(m)).To(Equal("1▍checkout 46   2▍ledger-db 22   3▍ledger-v4.12-rollout 17   4▍edge-tls 9   5▍customer-impact 16"))
		})

		It("counts only the events the filter keeps in the legend, 0 where none match", func() {
			Expect(canary().Events).To(HaveLen(3))
			m := resize(openCanary(), 120, 20)

			Expect(legend(m)).To(Equal(canaryLegend))
		})

		It("lists a timeline with no events in the legend with 0", func() {
			m := resize(open(demoOverlay("inc-7314-checkout", "inc-7350-search-latency"), viewer.Match{}, l), 120, 20)

			Expect(legend(m)).To(Equal("1▍7314-checkout 46   2▍7350-search-latency 0"))
		})

		DescribeTable("fits the legend to the window, cutting names, then dropping them, then the counts",
			func(width int, want string) {
				m := resize(openOverlay(demoOverlay(incAll()...), l), width, 20)

				Expect(legend(m)).To(Equal(want))
				shown := lines(m)
				for _, line := range shown {
					Expect(lipgloss.Width(line)).To(BeNumerically("<=", width), line)
				}
			},
			Entry("at 120", 120, "1▍checkout 46   2▍ledger-db 22   3▍ledger-v4.12-rollout 17   4▍edge-tls 9   5▍customer-impact 16"),
			Entry("at 80", 80, "1▍checkout 46   2▍ledger-db 22   3▍ledger-v… 17   4▍edge-tls 9   5▍customer… 16"),
			Entry("at 60", 60, "1▍che… 46   2▍led… 22   3▍led… 17   4▍edg… 9   5▍cus… 16"),
			Entry("at 40", 40, "1▍46   2▍22   3▍17   4▍9   5▍16"),
			Entry("at 30", 30, "1▍   2▍   3▍   4▍   5▍"),
		)

		It("fits the legend on one line at 60×20 with five timelines, the list keeping at least 12 rows", func() {
			m := resize(openOverlay(demoOverlay(incAll()...), l), 60, 20)
			m, _ = press(m, "@")
			m, _ = press(typeText(m, "Nov 19 19:33"), "enter")

			shown := lines(m)
			Expect(shown).To(HaveLen(20))
			for n := 1; n <= 5; n++ {
				Expect(shown[2]).To(ContainSubstring(strconv.Itoa(n) + "▍"))
			}
			Expect(lipgloss.Width(shown[2])).To(BeNumerically("<=", 60))
			barred := 0
			for _, line := range shown {
				if strings.HasPrefix(line, "  ▍") || strings.HasPrefix(line, "› ▍") {
					barred++
				}
			}
			Expect(barred).To(BeNumerically(">=", 12))
		})

		It("numbers the first nine of twelve timelines in the legend", func() {
			var names []string
			for i := range 12 {
				names = append(names, fmt.Sprintf("t%02d-a", i+1))
			}
			m := resize(open(oneEventTimelines(names...), viewer.Match{}, l), 200, 20)

			line := legend(m)
			Expect(line).To(ContainSubstring("9▍"))
			Expect(line).NotTo(ContainSubstring("10▍"))
			Expect(strings.Count(line, "▍")).To(Equal(12))
			items := strings.Split(line, "   ")
			for _, item := range items[len(items)-3:] {
				Expect(item).To(HavePrefix("▍"))
			}
		})

		It("keeps one-letter short names in the legend", func() {
			m := resize(open(oneEventTimelines("inc-1", "inc-2"), viewer.Match{}, l), 120, 20)

			Expect(legend(m)).To(Equal("1▍1 1   2▍2 1"))
		})

		It("gives the legend the same colours each time the overlay opens, wrapping after five", func() {
			sgrs := func() []string {
				m := resize(openOverlay(demoOverlay(append(incAll(), "inc-7350-search-latency")...), l), 200, 20)
				line := strings.Split(profiled(m, colorprofile.ANSI), "\n")[2]
				var got []string
				for _, match := range regexp.MustCompile(`\x1b\[([0-9;]*)m▍`).FindAllStringSubmatch(line, -1) {
					got = append(got, match[1])
				}
				return got
			}
			want := []string{"34", "35", "36", "32", "33", "34"}

			Expect(sgrs()).To(Equal(want))
			Expect(sgrs()).To(Equal(want))
		})

		It("follows the legend's counts when r reloads", func() {
			m := resize(openOverlay(demoOverlay(incAll()...), l), 120, 20)
			l.next = canary()
			m, cmd := press(m, "r")
			m = settle(m, cmd)

			Expect(legend(m)).To(Equal(canaryLegend))
		})

		It("shows no legend for one timeline", func() {
			m := open(fixture(), viewer.Match{}, l)

			Expect(screen(m)).NotTo(ContainSubstring("▍"))
		})

		DescribeTable("shows a control character stored in a timeline's name as visible text in the legend",
			func(control, visible string, raw []string) {
				s := overlay()
				s.Timelines[0].Name = "mongo-failover" + control
				m := open(s, viewer.Match{}, l)

				Expect(lines(m)[2]).To(ContainSubstring("mongo-failover" + visible))
				expectShownVisibly(m, []string{"mongo-failover"}, visible, raw)
			},
			controlCharacters,
		)

		It("matches the filtered legend's screen", func() {
			matchGolden("overlay-filtered", screen(openCanary()))
		})
	})

	Describe("leaving", func() {
		It("quits on q", func() {
			_, cmd := press(open(fixture(), viewer.Match{}, l), "q")
			Expect(cmd()).To(BeAssignableToTypeOf(tea.QuitMsg{}))
		})

		It("interrupts on ctrl+c, even while a prompt is open", func() {
			_, cmd := press(open(fixture(), viewer.Match{}, l), "ctrl+c")
			Expect(cmd()).To(BeAssignableToTypeOf(tea.InterruptMsg{}))

			_, cmd = press(open(fixture(), viewer.Match{}, l), "/", "ctrl+c")
			Expect(cmd()).To(BeAssignableToTypeOf(tea.InterruptMsg{}))
		})

		It("types q into an open prompt rather than quitting", func() {
			m, _ := press(open(fixture(), viewer.Match{}, l), "f")
			m, _ = press(m, "q")
			_, cmd := press(m, "enter")

			settle(m, cmd)
			Expect(l.matches).To(HaveExactElements(HaveField("Contains", "q")))
		})
	})

	Describe("filter suggestions", func() {
		BeforeEach(func() { l.next = demo() })

		keyBar := func(m tea.Model) string {
			shown := lines(m)
			return shown[len(shown)-1]
		}

		// current is the suggestion the matches row marks as the one tab takes.
		current := func(m tea.Model) string {
			GinkgoHelper()
			found := regexp.MustCompile(`›(\S+)`).FindStringSubmatch(keyBar(m))
			Expect(found).NotTo(BeNil())
			return found[1]
		}

		It("suggests the timeline's tags that start with what t is given", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "t", "c", "a", "u")
			Expect(keyBar(m)).To(SatisfyAll(ContainSubstring("cause:root"), ContainSubstring("cause:contributing")))
		})

		It("takes the suggestion on tab, in its own case", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "t", "C", "A", "U")
			want := current(m)
			m, cmd := press(m, "tab", "enter")
			settle(m, cmd)
			Expect(l.matches).To(HaveExactElements(HaveField("Tags", []string{want})))
		})

		It("marks the name extending a typed name, and takes it on tab", func() {
			s := demo()
			s.Tags = append([]string{"pr"}, s.Tags...)
			m, _ := press(open(s, viewer.Match{}, l), "t", "p", "r")
			Expect(current(m)).To(Equal("process"))
			m, cmd := press(m, "tab", "enter")
			settle(m, cmd)
			Expect(l.matches).To(HaveExactElements(HaveField("Tags", []string{"process"})))
		})

		It("takes on tab the match the row marks after cycling", func() {
			s := demo()
			s.Tags = append([]string{"zq-x", "zq"}, s.Tags...)
			m, _ := press(open(s, viewer.Match{}, l), "t", "z", "q", "down")
			want := current(m)
			m, cmd := press(m, "tab", "enter")
			settle(m, cmd)
			Expect(l.matches).To(HaveExactElements(HaveField("Tags", []string{want})))
		})

		It("fits a match wider than the window in the row", func() {
			s := demo()
			s.Tags = append([]string{strings.Repeat("z", 64)}, s.Tags...)
			m, _ := press(resize(open(s, viewer.Match{}, l), 60, 20), "t", "z")
			Expect(lipgloss.Width(keyBar(m))).To(BeNumerically("<=", 60))
		})

		It("suggests after the last comma, leaving out names already listed", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "t", "c", "a", "u", "s", "e", ":", "r", "o", "o", "t", ",", " ", "c", "a", "u")
			Expect(current(m)).To(Equal("cause:contributing"))
			m, cmd := press(m, "tab", "enter")
			settle(m, cmd)
			Expect(l.matches).To(HaveExactElements(HaveField("Tags", []string{"cause:root", "cause:contributing"})))
		})

		It("suggests sources at s and sources and tags at f", func() {
			source := *demo().Events[0].Source
			m, _ := press(open(demo(), viewer.Match{}, l), "s", source[:1])
			Expect(keyBar(m)).To(ContainSubstring(source))

			m, _ = press(open(demo(), viewer.Match{}, l), "f", source[:1])
			Expect(keyBar(m)).To(ContainSubstring(source))
			m, _ = press(open(demo(), viewer.Match{}, l), "f", "c", "a", "u")
			Expect(keyBar(m)).To(ContainSubstring("cause:root"))
		})

		It("keeps the current match on the row however far it cycles", func() {
			m, _ := press(resize(open(demo(), viewer.Match{}, l), 60, 20), "t")
			m = typeText(m, "phase:")
			for range 6 {
				m, _ = press(m, "down")
				Expect(lines(m)[len(lines(m))-2]).To(ContainSubstring(current(m)))
			}
		})

		It("lists names without tab, keeping the prompt's keys, while nothing is typed", func() {
			for _, width := range []int{80, 60} {
				m, _ := press(resize(open(demo(), viewer.Match{}, l), width, 20), "t")
				Expect(keyBar(m)).To(SatisfyAll(
					Not(HavePrefix("tab")), Not(ContainSubstring("›")),
					HaveSuffix("enter apply • esc close"), ContainSubstring(" · ")), "at %d columns", width)
			}
		})

		It("keeps esc close on the row where the cycle keys don't fit", func() {
			m, _ := press(resize(open(demo(), viewer.Match{}, l), 60, 20), "t", "c", "a", "u")
			Expect(keyBar(m)).To(SatisfyAll(ContainSubstring("›"), HaveSuffix("esc close")))
		})

		It("marks matches that lie past the row", func() {
			m, _ := press(resize(open(demo(), viewer.Match{}, l), 80, 24), "t")
			m = typeText(m, "db, ph")
			Expect(keyBar(m)).To(ContainSubstring("…"))
		})

		It("shows the matches under the prompt", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "t", "c", "a", "u")
			matchGolden("filter-prompt", screen(m))
		})
	})

	Describe("did-you-mean", func() {
		BeforeEach(func() { l.next = demo() })

		// statusLine is the line above the key bar.
		statusLine := func(m tea.Model) string {
			shown := lines(m)
			return shown[len(shown)-2]
		}

		tagRoot := func(m tea.Model) tea.Model {
			GinkgoHelper()
			m, _ = press(m, "t")
			m, cmd := press(typeText(m, "root"), "enter")
			return settle(m, cmd)
		}

		It("offers the timeline's tag a missing one is part of, and loads it on tab", func() {
			m := tagRoot(open(demo(), viewer.Match{}, l))
			Expect(statusLine(m)).To(SatisfyAll(ContainSubstring("tab"), ContainSubstring("cause:root")))

			m, cmd := press(m, "tab")
			settle(m, cmd)
			Expect(l.matches[len(l.matches)-1].Tags).To(Equal([]string{"cause:root"}))
		})

		It("offers the timeline's tag for the repair of one that can't be a tag", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "t")
			m, _ = press(typeText(m, "root!"), "enter")
			Expect(statusLine(m)).To(SatisfyAll(ContainSubstring(`"root!"`), ContainSubstring("tab → cause:root")))
		})

		It("states the grammar for a tag it can't be and has no name to offer for, on one line at 80 columns", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "t")
			m, _ = press(typeText(m, "!!"), "enter")
			shown := lines(m)
			Expect(shown).To(HaveLen(20))
			Expect(statusLine(m)).To(SatisfyAll(HavePrefix(`"!!" isn't a valid tag · `), ContainSubstring("a-z")))
		})

		It("offers the timeline's source for one that can't be a source", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "s")
			m, _ = press(typeText(m, "Slack"), "enter")
			Expect(statusLine(m)).To(SatisfyAll(ContainSubstring(`"Slack" isn't a valid source`), ContainSubstring("tab → slack")))
		})

		It("offers the timeline's source a missing one is part of", func() {
			s := demo()
			s.Sources = append(s.Sources, "db-2/mongod")
			m := open(s, viewer.Match{Sources: []string{"mongod"}}, l)
			Expect(statusLine(m)).To(ContainSubstring(`no event is from "mongod" · tab → db-2/mongod`))
		})

		It("offers the did-you-mean for the filter it opens with", func() {
			m := open(demo(), viewer.Match{Tags: []string{"root"}}, l)
			Expect(statusLine(m)).To(ContainSubstring("tab → cause:root"))
		})

		It("drops the missing name when the one it offers is already listed", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "t")
			m, cmd := press(typeText(m, "root, cause:root"), "enter")
			m = settle(m, cmd)
			m, cmd = press(m, "tab")
			settle(m, cmd)
			Expect(l.matches[len(l.matches)-1].Tags).To(Equal([]string{"cause:root"}))
		})

		It("drops the did-you-mean once a filter submitted behind it starts loading", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "t")
			m, first := press(typeText(m, "root"), "enter")
			m, _ = press(m, "s")
			m = settle(m, first)
			m, second := press(typeText(m, "slack"), "enter")
			Expect(second).NotTo(BeNil())
			Expect(statusLine(m)).NotTo(ContainSubstring("cause:root"))

			_, cmd := press(m, "tab")
			Expect(cmd).To(BeNil())
		})

		It("offers the timeline's name for one in the wrong case, on one line at 80 columns, without loading", func() {
			s := fixture()
			s.Tags = append(s.Tags, "election")
			m, _ := press(open(s, viewer.Match{}, l), "t")
			m, cmd := press(typeText(m, "Election"), "enter")
			Expect(cmd).To(BeNil())
			Expect(l.matches).To(BeEmpty())

			shown := lines(m)
			Expect(shown).To(HaveLen(20))
			Expect(statusLine(m)).To(SatisfyAll(ContainSubstring(`"Election"`), ContainSubstring("election")))
			Expect(shown[len(shown)-1]).To(ContainSubstring("q quit"))

			m, cmd = press(m, "tab")
			settle(m, cmd)
			Expect(l.matches).To(HaveExactElements(viewer.Match{Tags: []string{"election"}}))
		})

		It("offers no repair the timeline doesn't carry", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "t")
			m, _ = press(typeText(m, "Election"), "enter")
			Expect(statusLine(m)).To(SatisfyAll(ContainSubstring(`"Election"`), Not(ContainSubstring("tab"))))

			_, cmd := press(m, "tab")
			Expect(cmd).To(BeNil())
			Expect(l.matches).To(BeEmpty())
		})

		It("keeps the rest of the filter when tab loads the did-you-mean", func() {
			m := tagRoot(open(demo(), viewer.Match{Contains: "checkout"}, l))
			m, cmd := press(m, "tab")
			settle(m, cmd)
			Expect(l.matches[len(l.matches)-1]).To(Equal(viewer.Match{Tags: []string{"cause:root"}, Contains: "checkout"}))
		})

		It("drops the did-you-mean at the next key", func() {
			m := tagRoot(open(demo(), viewer.Match{}, l))
			loads := len(l.matches)
			_, cmd := press(m, "k", "tab")
			Expect(cmd).To(BeNil())
			Expect(l.matches).To(HaveLen(loads))
		})

		It("offers nothing for a name several of the timeline's names share a part with", func() {
			m, _ := press(open(demo(), viewer.Match{}, l), "t")
			m, cmd := press(typeText(m, "phase"), "enter")
			m = settle(m, cmd)
			loads := len(l.matches)
			_, cmd = press(m, "tab")
			Expect(cmd).To(BeNil())
			Expect(l.matches).To(HaveLen(loads))
		})

		It("fits a did-you-mean in one line at 60 columns", func() {
			m := tagRoot(resize(open(demo(), viewer.Match{}, l), 60, 20))
			shown := lines(m)
			Expect(shown).To(HaveLen(20))
			Expect(statusLine(m)).To(ContainSubstring("cause:root"))
			for _, line := range shown {
				Expect(lipgloss.Width(line)).To(BeNumerically("<=", 60))
			}
		})

		DescribeTable("the name meant by one typed",
			func(typed, want string) {
				names := []string{"cause:root", "cause:contributing", "phase:detect", "phase:mitigate", "db-ledger-2/postgres"}
				Expect(viewer.Meant(names, typed)).To(Equal(want))
			},
			Entry("the same name in another case", "CAUSE:Root", "cause:root"),
			Entry("the one name with it as a part", "root", "cause:root"),
			Entry("a part after a slash", "postgres", "db-ledger-2/postgres"),
			Entry("a part several names share", "phase", ""),
			Entry("no name with it as a part", "roo", ""),
		)
	})
})

var _ = Describe("showing one timeline", func() {
	var (
		l   *loader
		all viewer.Snapshot
	)

	BeforeEach(func() {
		all = demoOverlay(incAll()...)
		l = &loader{}
	})

	id := func(i int) string { return all.Timelines[i].ID }

	// solo is m after pressing digit with the loader answering with timeline i alone.
	solo := func(m tea.Model, digit string, i int) tea.Model {
		l.next = alone(all, id(i))
		m, cmd := press(m, digit)
		return settle(m, cmd)
	}

	// every is m after pressing k with the loader answering with every timeline.
	every := func(m tea.Model, k string) tea.Model {
		l.next = all
		m, cmd := press(m, k)
		return settle(m, cmd)
	}

	// jump is m after jumping with @ to checkout #22, at Nov 19 20:18.
	jump := func(m tea.Model) tea.Model {
		m, _ = press(m, "@")
		m, _ = press(typeText(m, "Nov 19 20:18"), "enter")
		return m
	}

	at22 := func() tea.Model { return jump(solo(openOverlay(all, l), "1", 0)) }

	It("shows the 28m rule before checkout #22 on 1, then @ Nov 19 20:18", func() {
		m := at22()

		Expect(l.matches[len(l.matches)-1].Timelines).To(Equal([]string{id(0)}))
		Expect(cursorLine(m)).To(HaveSuffix("#22"))
		Expect(lines(m)[cursorIndex(m)-1]).To(ContainSubstring("28m · nothing in checkout"))
	})

	DescribeTable("shows every timeline again, keeping the cursor on checkout #22",
		func(k string) {
			m := every(at22(), k)

			Expect(l.matches[len(l.matches)-1].Timelines).To(BeEmpty())
			Expect(cursorLine(m)).To(HaveSuffix("#22"))
		},
		Entry("on 0", "0"),
		Entry("on x", "x"),
		Entry("on esc", "esc"),
		Entry("on 1 pressed again", "1"),
	)

	It("loads nothing on 0 with every timeline shown, leaving the cursor where it was", func() {
		m := jump(openOverlay(all, l))
		before := cursorLine(m)

		m, cmd := press(m, "0")

		Expect(cmd).To(BeNil())
		Expect(l.matches).To(BeEmpty())
		Expect(cursorLine(m)).To(Equal(before))
	})

	It("shows another timeline alone on its number", func() {
		solo(solo(openOverlay(all, l), "1", 0), "2", 1)

		Expect(l.matches[len(l.matches)-1].Timelines).To(Equal([]string{id(1)}))
	})

	It("counts every opened timeline in the legend while one shows alone", func() {
		legend := lines(solo(openOverlay(all, l), "1", 0))[2]

		for _, item := range []string{`1▍\S* 46`, `2▯\S* 22`, `3▯\S* 17`, `4▯\S* 9`, `5▯\S* 16`} {
			Expect(legend).To(MatchRegexp(item))
		}
	})

	It("names the timeline with the other filters in the header", func() {
		m := solo(openOverlay(all, l), "1", 0)
		Expect(lines(m)[1]).To(ContainSubstring("timeline: checkout"))

		tag := alone(all, id(0)).Events[0].Tags[0]
		m, _ = press(m, "t")
		m, cmd := press(typeText(m, tag), "enter")
		m = settle(m, cmd)

		Expect(l.matches[len(l.matches)-1].Timelines).To(Equal([]string{id(0)}))
		Expect(lines(m)[1]).To(ContainSubstring("timeline: checkout · tag: " + tag))
	})

	It("keeps the timeline alone on r", func() {
		m, cmd := press(solo(openOverlay(all, l), "1", 0), "r")
		settle(m, cmd)

		Expect(l.matches[len(l.matches)-1].Timelines).To(Equal([]string{id(0)}))
	})

	It("carries the search and the expanded events over", func() {
		m := jump(openOverlay(all, l))
		m, _ = press(m, "enter")
		detail := lines(m)[cursorIndex(m)+1]
		m, _ = press(m, "/")
		m, _ = press(typeText(m, "checkout"), "enter")
		m = jump(m)

		m = solo(m, "1", 0)

		Expect(cursorLine(m)).To(HaveSuffix("#22"))
		Expect(lines(m)[cursorIndex(m)+1]).To(Equal(detail))
		m, _ = press(m, "n")
		Expect(statusLine(m)).To(HavePrefix("match "))
	})

	It("keeps / search and n/N match in the 80-column key bar", func() {
		m := openOverlay(all, l)
		Expect(keyBar(m)).To(Equal("enter expand • 1–5 solo • = unfold • s/t/f filter • / search • ? keys • q quit"))

		m = solo(m, "1", 0)
		Expect(keyBar(m)).To(Equal("enter expand • 1–5 solo • 0 all • s/t/f filter • / search • ? keys • q quit"))

		m, _ = press(m, "/")
		m, _ = press(typeText(m, "checkout"), "enter")
		Expect(keyBar(m)).To(Equal("enter expand • 1–5 solo • 0 all • s/t/f filter • n/N match • ? keys • q quit"))
	})

	It("offers = in the combined view, and not with one timeline alone, where it leaves the fold as it was", func() {
		m := openOverlay(all, l)
		Expect(keyBar(m)).To(ContainSubstring("= unfold"))

		m = solo(m, "1", 0)
		Expect(keyBar(m)).NotTo(ContainSubstring("="))

		m, _ = press(m, "=")
		m = every(m, "0")
		Expect(lines(m)[1]).To(HavePrefix("98 events · 12 copies folded"))
	})

	It("shows a timeline alone on a keypad digit, with or without its text", func() {
		m := openOverlay(all, l)
		l.next = alone(all, id(1))
		_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyKp2, Text: "2"})
		settle(m, cmd)
		Expect(l.matches[len(l.matches)-1].Timelines).To(Equal([]string{id(1)}))

		_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyKp2})
		settle(m, cmd)
		Expect(l.matches[len(l.matches)-1].Timelines).To(Equal([]string{id(1)}))
	})

	It("names the timeline shown alone in the command that adds to it", func() {
		empty := demoOverlay("inc-7314-checkout", "inc-7350-search-latency")
		m := openOverlay(empty, l)
		l.next = alone(empty, empty.Timelines[1].ID)
		m, cmd := press(m, "2")
		m = settle(m, cmd)

		Expect(screen(m)).To(ContainSubstring("coroner event add -t 'inc-7350-search-latency' '<text>'"))
	})

	It("moves the cursor to the nearest checkout event when its event is hidden", func() {
		m := openOverlay(all, l)
		for !strings.Contains(cursorLine(m), "ledger") {
			m, _ = press(m, "j")
		}

		m = solo(m, "1", 0)

		Expect(cursorLine(m)).To(ContainSubstring("checkout"))
	})

	It("does nothing on 1 to 9 or 0 with one timeline open, and leaves them out of the key list", func() {
		m := open(demo(), viewer.Match{}, l)
		for _, k := range []string{"1", "9", "0"} {
			_, cmd := press(m, k)
			Expect(cmd).To(BeNil())
		}
		Expect(l.matches).To(BeEmpty())

		m, _ = press(m, "?")
		Expect(screen(m)).NotTo(ContainSubstring("show one timeline"))
	})

	It("lists 1–5 solo and 0 all in the key bar, and both in the key list", func() {
		m := solo(openOverlay(all, l), "1", 0)
		Expect(keyBar(m)).To(HavePrefix("enter expand • 1–5 solo • 0 all • "))

		m = every(m, "0")
		m, _ = press(m, "?")
		Expect(screen(m)).To(ContainSubstring("show one timeline"))
		Expect(screen(m)).To(ContainSubstring("show every timeline"))
	})

	It("fits at 60×20", func() {
		m := resize(solo(openOverlay(all, l), "1", 0), 60, 20)

		expectFloors(profiled(m, colorprofile.ANSI))
		Expect(listRows(m)).To(BeNumerically(">=", 12))
	})

	It("draws checkout alone at the 28m silence", func() {
		matchGolden("solo", screen(at22()))
	})
})

var _ = Describe("Match", func() {
	It("logs the timelines it shows alone", func() {
		attrs := viewer.Match{Timelines: []string{"tl-1"}}.LogValue().Group()

		Expect(attrs).To(ContainElement(slog.Any("timeline_ids", []string{"tl-1"})))
	})

	It("logs no timelines when it shows every timeline", func() {
		attrs := viewer.Match{Tags: []string{"db"}}.LogValue().Group()

		Expect(attrs).NotTo(ContainElement(HaveField("Key", "timeline_ids")))
	})
})
