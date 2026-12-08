package viewer

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

const (
	// stripMinHeight is the shortest window the strip shows in.
	stripMinHeight = 24
	stripRows      = 3
	levels         = "▁▂▃▄▅▆▇█"
)

// strip is the time strip for one snapshot at one width: its day and count rows, drawn once,
// and the column each event falls in. With no columns it draws nothing.
type strip struct {
	width        int
	days, counts string
	cols         []int
}

// newStrip lays events, in timeline.CompareEvents order, on an axis width columns wide where
// each silence takes width in proportion to log(1 + its minutes), after each loud silence
// reserves room for its label.
func newStrip(events []timeline.Event, zone *time.Location, width int, silence lipgloss.Style) *strip {
	s := &strip{width: width}
	if len(events) < 2 || width < 2 {
		return s
	}

	gaps := timeline.Gaps(events, 0)
	s.cols = eventColumns(len(events), gaps, width)
	if s.cols == nil {
		return s
	}

	s.days = dayRow(events, zone, s.cols, width)
	s.counts = countRow(gaps, s.cols, width, silence)

	return s
}

// eventColumns is the column of each of n events, or nil when no gap between them is longer than
// zero.
func eventColumns(n int, gaps []timeline.Gap, width int) []int {
	weights, reserves := make([]float64, n), make([]int, n)
	var total float64
	reserved := 0
	for _, g := range gaps {
		weights[g.Before] = math.Log1p(g.Duration.Minutes())
		total += weights[g.Before]
		if g.Duration >= loudGap {
			reserves[g.Before] = len(silenceLabel(g.Duration)) + 1
			reserved += reserves[g.Before]
		}
	}
	if total == 0 {
		return nil
	}

	// Too many loud silences to label them all: share every column in proportion instead.
	if reserved > width-1 {
		clear(reserves)
		reserved = 0
	}

	spare, x := float64(width-1-reserved), 0.0
	cols := make([]int, n)
	for i := range n {
		x += float64(reserves[i]) + spare*weights[i]/total
		cols[i] = int(math.Round(x))
	}

	return cols
}

// dayRow labels the column of each day's first event with the day, where the label fits. The
// last day always shows, in place of an earlier label it would cover.
func dayRow(events []timeline.Event, zone *time.Location, cols []int, width int) string {
	cells := []rune(strings.Repeat(" ", width))
	lastDay := timetext.Read(events[len(events)-1], zone).Day
	day, start, end := "", 0, -1
	for i, e := range events {
		r := timetext.Read(e, zone)
		if r.Day == day {
			continue
		}
		day = r.Day
		label := []rune(date(day).Format("Jan 2"))
		// The last column always holds an event, so a label there ends at the edge instead.
		at := min(cols[i], width-len(label))
		if end >= 0 && at <= end && day == lastDay {
			copy(cells[start:end], []rune(strings.Repeat(" ", end-start)))
			end = -1
		}
		if at > end {
			copy(cells[at:], label)
			start, end = at, at+len(label)
		}
	}

	return strings.TrimRight(string(cells), " ")
}

// countRow draws a block in each column holding events, as tall as its share of the fullest
// column, and dots across each loud silence with its length over them.
func countRow(gaps []timeline.Gap, cols []int, width int, silence lipgloss.Style) string {
	cells := []rune(strings.Repeat(" ", width))
	dots := make([]bool, width)
	for _, g := range gaps {
		if g.Duration < loudGap {
			continue
		}
		from, to := cols[g.Before-1]+1, cols[g.Before]
		for c := from; c < to; c++ {
			cells[c], dots[c] = '·', true
		}
		if label := []rune(silenceLabel(g.Duration)); len(label) <= to-from {
			start := from + (to-from-len(label))/2
			copy(cells[start:], label)
			clear(dots[start : start+len(label)])
		}
	}

	counts := make([]int, width)
	for _, c := range cols {
		counts[c]++
	}
	most := slices.Max(counts)
	marks := []rune(levels)
	for c, n := range counts {
		if n > 0 {
			cells[c] = marks[(len(marks)*n+most-1)/most-1]
		}
	}

	return styleRuns(cells, dots, silence)
}

// styleRuns is cells with each run of dotted cells in style.
func styleRuns(cells []rune, dotted []bool, style lipgloss.Style) string {
	var b strings.Builder
	for start := 0; start < len(cells); {
		end := start + 1
		for end < len(cells) && dotted[end] == dotted[start] {
			end++
		}
		run := string(cells[start:end])
		if dotted[start] {
			run = style.Render(run)
		}
		b.WriteString(run)
		start = end
	}

	return strings.TrimRight(b.String(), " ")
}

// silenceLabel is d in its largest whole unit, cut down: 2d, 8h or 28m.
func silenceLabel(d time.Duration) string {
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf("%dd", d/(24*time.Hour))
	case d >= time.Hour:
		return fmt.Sprintf("%dh", d/time.Hour)
	}

	return fmt.Sprintf("%dm", d/time.Minute)
}

// stripShows says whether the window draws the strip.
func (m Model) stripShows() bool {
	return !m.stripHidden && m.height >= stripMinHeight && m.strip != nil && len(m.strip.cols) > 0
}

// stripView is the strip's three rows: the days, the counts, and the bracket under the events
// on screen with ▲ under the cursor and its label.
func (m Model) stripView() string {
	return strings.Join([]string{m.strip.days, m.strip.counts, m.markerRow()}, "\n")
}

func (m Model) markerRow() string {
	cols, width := m.strip.cols, m.strip.width
	first, last := m.onScreen()
	cells := []rune(strings.Repeat(" ", width))
	for c := cols[first]; c <= cols[last]; c++ {
		cells[c] = '─'
	}
	cells[cols[first]], cells[cols[last]] = '╰', '╯'

	at := cols[m.cursor]
	cells[at] = '▲'
	label := []rune(m.cursorLabel())
	// The label goes beside the bracket, never over it, so both ends stay readable.
	right, left := max(at, cols[last]), min(at, cols[first])
	switch {
	case right+2+len(label) <= width:
		copy(cells[right+2:], label)
	case left-1-len(label) >= 0:
		copy(cells[left-1-len(label):], label)
	case at+2+len(label) <= width:
		cells[at+1] = ' '
		copy(cells[at+2:], label)
	case at-1-len(label) >= 0:
		cells[at-1] = ' '
		copy(cells[at-1-len(label):], label)
	default:
		return m.fit(string(cells[:at+1]) + " " + string(label))
	}

	// A wide character in the label takes two cells but one rune.
	return m.fit(strings.TrimRight(string(cells), " "))
}

// onScreen is the first and last event with a line in the event list's window.
func (m Model) onScreen() (int, int) {
	top, bottom := m.body.YOffset(), m.body.YOffset()+m.body.Height()
	shows := func(b block) bool { return b.bottom >= top && b.top < bottom }
	first, last := slices.IndexFunc(m.blocks, shows), m.cursor
	for i, b := range slices.Backward(m.blocks) {
		if shows(b) {
			last = i
			break
		}
	}

	return max(first, 0), last
}

// cursorLabel is the cursor event's day and time, then its timeline#seq.
func (m Model) cursorLabel() string {
	e := m.snapshot.Events[m.cursor]
	r := timetext.Read(e, m.opts.Location)
	text := ""
	if r.Approximate {
		text = "~"
	}
	text += date(r.Day).Format("Mon") + " " + cmp.Or(r.Start.Clock, "all day")
	if r.Start.OwnOffset {
		text += " " + r.Start.Offset
	}
	name := oneLine(m.snapshot.Timelines[m.timelineIndex[e.TimelineID]].Name)

	return text + " " + name + seqText(e)
}
