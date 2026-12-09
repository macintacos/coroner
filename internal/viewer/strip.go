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
	countLevels    = "▁▂▃▄▅▆▇█"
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
func newStrip(events []timeline.Event, zone *time.Location, width int, silenceStyle lipgloss.Style) *strip {
	s := &strip{width: width}
	if len(events) < 2 || width < 2 {
		return s
	}

	gaps := timeline.Gaps(events, 0)
	s.cols = eventColumns(len(events), gaps, width)
	if len(s.cols) == 0 {
		return s
	}

	s.days = s.dayRow(events, zone)
	s.counts = s.countRow(gaps, silenceStyle)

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
			// +1 for the column of the event before it, so countRow always has room for the label.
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

// dayRow labels each day at the column of its first event with a time of day, where the label fits.
// The last day always shows, and an earlier label shows only where it leaves a space before it.
func (s *strip) dayRow(events []timeline.Event, zone *time.Location) string {
	type dayLabel struct {
		at    int
		label []rune
	}
	var labels []dayLabel
	day := ""
	for i, e := range events {
		r := timetext.Read(e, zone)
		if e.Precision == timeline.PrecisionDay || r.Day == day {
			continue
		}
		day = r.Day
		label := []rune(date(day).Format("Jan 2"))
		// A label that would pass the edge ends at it; the last day's always would, since the last
		// event sits in the last column.
		labels = append(labels, dayLabel{at: min(s.cols[i], s.width-len(label)), label: label})
	}

	cells := []rune(strings.Repeat(" ", s.width))
	// A label wider than the window starts left of it and never shows.
	fits := func(l dayLabel) bool { return l.at >= 0 }
	last, free := labels[len(labels)-1], 0
	for _, l := range labels[:len(labels)-1] {
		if fits(l) && l.at >= free && l.at+len(l.label) < last.at {
			copy(cells[l.at:], l.label)
			free = l.at + len(l.label) + 1
		}
	}
	if fits(last) && last.at >= free {
		copy(cells[last.at:], last.label)
	}

	return strings.TrimRight(string(cells), " ")
}

// countRow draws a block in each column holding events, as tall as its share of the fullest
// column, and dots across each loud silence with its length over them.
func (s *strip) countRow(gaps []timeline.Gap, silenceStyle lipgloss.Style) string {
	cells := []rune(strings.Repeat(" ", s.width))
	for _, g := range gaps {
		if g.Duration < loudGap {
			continue
		}
		from, to := s.cols[g.Before-1]+1, s.cols[g.Before]
		for c := from; c < to; c++ {
			cells[c] = '·'
		}
		if label := []rune(silenceLabel(g.Duration)); len(label) <= to-from {
			copy(cells[from+(to-from-len(label))/2:], label)
		}
	}

	counts := make([]int, s.width)
	for _, c := range s.cols {
		counts[c]++
	}
	fullest := slices.Max(counts)
	marks := []rune(countLevels)
	for c, n := range counts {
		if n > 0 {
			cells[c] = marks[(len(marks)*n+fullest-1)/fullest-1]
		}
	}

	var dots []int
	for c, r := range cells {
		if r == '·' {
			dots = append(dots, c)
		}
	}

	return strings.TrimRight(lipgloss.StyleRunes(string(cells), dots, silenceStyle, lipgloss.NewStyle()), " ")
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

// markerRow is the strip's third row: ╰─╯ under the events on screen, ▲ under the cursor, and
// the cursor's label after the bracket, else before it, else over it beside ▲, else cut to the
// window.
func (m Model) markerRow() string {
	cols, width := m.strip.cols, m.strip.width
	first, last := m.onScreen()
	cells := []rune(strings.Repeat(" ", width))
	for c := cols[first]; c <= cols[last]; c++ {
		cells[c] = '─'
	}
	cells[cols[first]], cells[cols[last]] = '╰', '╯'

	cursorCol := cols[m.cursor]
	cells[cursorCol] = '▲'
	label := []rune(m.cursorLabel())
	// Beside the bracket where there is room, so both ends stay readable; over it only when neither
	// side has room.
	right, left := max(cursorCol, cols[last]), min(cursorCol, cols[first])
	switch {
	case right+2+len(label) <= width:
		copy(cells[right+2:], label)
	case left-1-len(label) >= 0:
		copy(cells[left-1-len(label):], label)
	case cursorCol+2+len(label) <= width:
		cells[cursorCol+1] = ' '
		copy(cells[cursorCol+2:], label)
	case cursorCol-1-len(label) >= 0:
		cells[cursorCol-1] = ' '
		copy(cells[cursorCol-1-len(label):], label)
	default:
		return m.fit(string(cells[:cursorCol+1]) + " " + string(label))
	}

	// A wide character in the label takes two cells but one rune.
	return m.fit(strings.TrimRight(string(cells), " "))
}

// onScreen is the first and last event whose row is not below the event list's window and some
// line of whose block is in it.
func (m Model) onScreen() (int, int) {
	top, bottom := m.body.YOffset(), m.body.YOffset()+m.body.Height()
	shows := func(b block) bool { return b.row < bottom && b.bottom >= top }
	first, last := slices.IndexFunc(m.blocks, shows), m.cursor
	for i, b := range slices.Backward(m.blocks) {
		if shows(b) {
			last = i
			break
		}
	}

	return max(first, 0), last
}

// cursorLabel is the cursor event's day and time, then its timeline's short name#seq.
func (m Model) cursorLabel() string {
	e := m.snapshot.Events[m.cursor]
	r := timetext.Read(e, m.opts.Location)
	when := ""
	if r.Approximate {
		when = "~"
	}
	when += date(r.Start.Date).Format("Mon") + " " + cmp.Or(r.Start.Clock, "all day")
	if r.Start.OwnOffset {
		when += " " + r.Start.Offset
	}

	name := oneLine(m.shortNames[m.timelineIndex[e.TimelineID]])

	return when + " " + name + seqText(e)
}
