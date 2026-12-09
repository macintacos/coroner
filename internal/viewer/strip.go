package viewer

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

const (
	// stripMinHeight is the shortest window the strip shows in.
	stripMinHeight = 24
	// stripRows is the lines the single-row strip takes.
	stripRows   = 3
	countLevels = "▁▂▃▄▅▆▇█"
	// maxLanes is the most timelines the strip gives a lane each.
	maxLanes = 8
	// minLaneRegionRows is the fewest rows the region the list and the pane share keeps under lanes.
	minLaneRegionRows = 15
)

// strip is the time strip for one snapshot on an axis width columns wide: its top edge with the
// days set in, then its count row or, in a combined view with room, a lane per timeline, drawn
// once; and the column each event falls in. With no columns it draws nothing.
type strip struct {
	width        int
	days, counts string
	cols         []int
	// laned says the strip was built as a lane per timeline, even when it has nothing to draw.
	laned bool
	// lanes holds a row per timeline, in Snapshot.Timelines order, when the strip draws lanes.
	lanes [][]rune
}

// newStrip is the single row: events in timeline.CompareEvents order on an axis width columns wide,
// where each silence takes width in proportion to log(1 + its minutes) after room for its label
// when it is loud, and a count row under the days.
func newStrip(events []timeline.Event, zone *time.Location, width int, silenceStyle lipgloss.Style) *strip {
	gaps := timeline.Gaps(events, 0)
	s := layOut(events, zone, width, gaps, labelRoom(len(events), gaps, width))
	if s.cols != nil {
		s.counts = s.countRow(gaps, silenceStyle)
	}

	return s
}

// newLaneStrip is a lane per timeline, lanes giving each timeline ID its lane. Lanes space events
// by the time between their starts, so time one timeline's interval covers still shows another's
// quiet, and draw no labels, so nothing is reserved.
func newLaneStrip(events []timeline.Event, zone *time.Location, width int, lanes map[string]int) *strip {
	s := layOut(events, zone, width, timeline.Gaps(starts(events), 0), nil)
	s.laned = true
	if s.cols != nil {
		s.lanes = s.laneMarks(events, lanes)
	}

	return s
}

// layOut lays events on an axis width columns wide by gaps, after reserves[i] columns before event
// i, and draws the day row; it has no columns when there is nothing to draw.
func layOut(events []timeline.Event, zone *time.Location, width int, gaps []timeline.Gap, reserves []int) *strip {
	s := &strip{width: width}
	if len(events) < 2 || width < 2 {
		return s
	}

	s.cols = eventColumns(len(events), gaps, width, reserves)
	if s.cols != nil {
		s.days = s.dayRow(events, zone)
	}

	return s
}

// labelRoom is the columns reserved before each of n events for the label of the loud silence
// ending at it, +1 for the column of the event before it, so countRow always has room for it; or
// nil when the labels would take more than width-1 columns, so every column is shared in proportion.
func labelRoom(n int, gaps []timeline.Gap, width int) []int {
	reserves, reserved := make([]int, n), 0
	for _, g := range gaps {
		if g.Duration >= loudGap {
			reserves[g.Before] = len(silenceLabel(g.Duration)) + 1
			reserved += reserves[g.Before]
		}
	}
	if reserved > width-1 {
		return nil
	}

	return reserves
}

// starts clones events with every EndedAt dropped, so the gaps between them run start to start
// and time an interval covers keeps its width.
func starts(events []timeline.Event) []timeline.Event {
	out := slices.Clone(events)
	for i := range out {
		out[i].EndedAt = nil
	}

	return out
}

// eventColumns is the column of each of n events, after reserves[i] columns before event i (nil:
// none), or nil when no gap between them is longer than zero. reserves must fit in width-1 columns.
func eventColumns(n int, gaps []timeline.Gap, width int, reserves []int) []int {
	weights := make([]float64, n)
	var total float64
	for _, g := range gaps {
		weights[g.Before] = math.Log1p(g.Duration.Minutes())
		total += weights[g.Before]
	}
	if total == 0 {
		return nil
	}

	reserved := 0
	for _, r := range reserves {
		reserved += r
	}

	spare, x := float64(width-1-reserved), 0.0
	cols := make([]int, n)
	for i := range n {
		if reserves != nil {
			x += float64(reserves[i])
		}
		x += spare * weights[i] / total
		cols[i] = int(math.Round(x))
	}

	return cols
}

// dayRow is the strip's top edge: a rule across the axis with each day's label set into it, a space
// either side, at the column of its first event with a time of day, where the label fits. The last
// day always shows, and an earlier label shows only where it leaves a space before it.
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

	cells := []rune(strings.Repeat("─", s.width))
	set := func(l dayLabel) {
		if l.at > 0 {
			cells[l.at-1] = ' '
		}
		copy(cells[l.at:], l.label)
		if end := l.at + len(l.label); end < s.width {
			cells[end] = ' '
		}
	}
	// A label wider than the window starts left of it and never shows.
	fits := func(l dayLabel) bool { return l.at >= 0 }
	last, free := labels[len(labels)-1], 0
	for _, l := range labels[:len(labels)-1] {
		if fits(l) && l.at >= free && l.at+len(l.label) < last.at {
			set(l)
			free = l.at + len(l.label) + 1
		}
	}
	if fits(last) && last.at >= free {
		set(last)
	}

	return string(cells)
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

// laneMarks is a row per lane, lanes giving each timeline ID its lane: ━ from each interval's
// column to that of the last event starting by its end, then • in each column the lane's events
// fall in. events are the ones the strip was laid out from.
func (s *strip) laneMarks(events []timeline.Event, lanes map[string]int) [][]rune {
	rows := make([][]rune, len(lanes))
	for l := range rows {
		rows[l] = []rune(strings.Repeat(" ", s.width))
	}

	for i, e := range events {
		if e.EndedAt == nil {
			continue
		}
		lastCovered := sort.Search(len(events), func(j int) bool { return events[j].OccurredAt.After(*e.EndedAt) }) - 1
		row := rows[lanes[e.TimelineID]]
		for c := s.cols[i]; c <= s.cols[max(lastCovered, i)]; c++ {
			row[c] = '━'
		}
	}

	for i, e := range events {
		rows[lanes[e.TimelineID]][s.cols[i]] = '•'
	}

	return rows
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

// lanesFit says whether the strip gives each shown timeline a lane: several timelines open, at
// most maxLanes shown, the region the list and the pane share keeping minLaneRegionRows rows above
// them, and the axis 2 columns beside the lanes' heads. Counting only the timelines shown means a
// timeline shown alone always gets its lane. It measures the footer at rest, so a passing status
// message never switches the mode.
func (m Model) lanesFit() bool {
	shown := m.shownCount()
	rest := m
	rest.status = statusMessage{}

	return len(m.snapshot.Timelines) >= 2 && shown <= maxLanes && rest.regionRows(shown+2) >= minLaneRegionRows && m.width-m.columns.timelineCells() >= 2
}

// shownCount is how many of the snapshot's timelines are shown.
func (m Model) shownCount() int {
	n := 0
	for i := range m.snapshot.Timelines {
		if m.shown(i) {
			n++
		}
	}

	return n
}

// stripHeight is the lines the strip takes in the window as it is: a line per shown timeline's
// lane and two while lanes fit, else stripRows.
func (m Model) stripHeight() int {
	if m.lanesFit() {
		return m.shownCount() + 2
	}

	return stripRows
}

// stripView is the strip's rows: the top edge with the days in it; the counts, or a lane per shown
// timeline after a gutter as wide as the lanes' heads; and the bracket under the events on screen
// with ▲ under the cursor and its label.
func (m Model) stripView() string {
	if m.strip.lanes == nil {
		return strings.Join([]string{m.strip.days, m.strip.counts, m.markerRow()}, "\n")
	}

	gutterWidth := m.columns.timelineCells()
	edge := strings.Repeat("─", gutterWidth)
	// A label at the axis's first column takes its leading space from the gutter.
	if strings.IndexFunc(m.strip.days, unicode.IsLetter) == 0 {
		edge = strings.Repeat("─", gutterWidth-1) + " "
	}
	rows := []string{m.fit(edge + m.strip.days)}
	for i := range m.strip.lanes {
		if m.shown(i) {
			rows = append(rows, m.laneRow(i))
		}
	}

	gutter := strings.Repeat(" ", gutterWidth)

	return strings.Join(append(rows, gutter+m.markerRow()), "\n")
}

// laneRow is timeline i's lane: its head, then its marks in its colour, │ in the cursor's column
// where it has none, trimmed and fitted to the window.
func (m Model) laneRow(i int) string {
	cells := slices.Clone(m.strip.lanes[i])
	if cursorCol := m.strip.cols[m.cursor]; cells[cursorCol] == ' ' {
		cells[cursorCol] = '│'
	}

	var marked []int
	for c, r := range cells {
		if r == '•' || r == '━' {
			marked = append(marked, c)
		}
	}
	style := m.styles.timelineStyles[i%len(m.styles.timelineStyles)]
	marks := lipgloss.StyleRunes(strings.TrimRight(string(cells), " "), marked, style, lipgloss.NewStyle())

	return m.fit(m.timelineHead(i, m.styles.plain) + marks)
}

// markerRow is the strip's last row: ╰─╯ under the events on screen, ▲ under the cursor, and
// the cursor's label after the bracket, else before it, else over it beside ▲, else cut to the
// axis.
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
		return ansi.Truncate(string(cells[:cursorCol+1])+" "+string(label), width, "…")
	}

	// A wide character in the label takes two cells but one rune.
	return ansi.Truncate(strings.TrimRight(string(cells), " "), width, "…")
}

// onScreen is the first and last event whose row is in the event list's window.
func (m Model) onScreen() (int, int) {
	top, bottom := m.body.YOffset(), m.body.YOffset()+m.body.Height()
	shows := func(b block) bool { return b.row < bottom && b.row >= top }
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
	e := m.list.rows[m.cursor]
	r := timetext.Read(e, m.opts.Location)
	when := ""
	if r.Approximate {
		when = "~"
	}
	when += date(r.Start.Date).Format("Mon") + " " + cmp.Or(r.Start.Clock, "all day")
	if r.Start.OwnOffset {
		when += " " + r.Start.Offset
	}

	return when + " " + m.shortNames[m.timelineIndex[e.TimelineID]] + seqText(e)
}
