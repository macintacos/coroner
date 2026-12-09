package viewer

import (
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/graphics"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timeparse"
)

// reportCellSize is the XTWINOPS operation asking the terminal for its cell size in pixels.
const reportCellSize = 16

// screen is what shows between the header and the footer.
type screen int

const (
	listScreen screen = iota
	keysScreen
	overviewScreen
)

type prompt int

const (
	noPrompt prompt = iota
	sourcePrompt
	tagPrompt
	containsPrompt
	jumpPrompt
	linkPrompt
	attachmentPrompt
	searchPrompt
)

func (p prompt) label() string {
	switch p {
	case sourcePrompt:
		return "Sources, any of: "
	case tagPrompt:
		return "Tags, all of: "
	case containsPrompt:
		return "Text contains: "
	case jumpPrompt:
		return "Jump to time: "
	case linkPrompt:
		return "Follow link: "
	case attachmentPrompt:
		return "Open attachment: "
	case searchPrompt:
		return "Search: "
	case noPrompt:
	}

	return ""
}

// filters reports whether p sets a filter, and so suggests the timeline's names.
func (p prompt) filters() bool {
	return p == sourcePrompt || p == tagPrompt || p == containsPrompt
}

// placeholder shows the forms a prompt takes; "" when its label says enough.
func (p prompt) placeholder() string {
	switch p {
	case jumpPrompt:
		return "such as 20:18, -2h or Nov 19 14:05"
	case linkPrompt, attachmentPrompt:
		return "its number in the detail"
	case noPrompt, sourcePrompt, tagPrompt, containsPrompt, searchPrompt:
	}

	return ""
}

// action is what enter does in p, for its key bar; "" for the prompts that draw no key bar.
func (p prompt) action() string {
	switch p {
	case jumpPrompt:
		return "jump"
	case linkPrompt:
		return "follow"
	case searchPrompt:
		return "search"
	case attachmentPrompt:
		return "open"
	case noPrompt, sourcePrompt, tagPrompt, containsPrompt:
	}

	return ""
}

// statusMessage is the status line's newest message, which the next key clears.
type statusMessage struct {
	text string
	// failed marks a failure, which the next successful load a key started clears.
	failed bool
	// offer is the filter tab loads in place of the one the message turned down, nil for none.
	offer *Match
	// arrived counts the events reloads brought while this message shows; zero for any other message.
	arrived arrivals
	// fromLoad marks a load's own message, a failure or arrivals, which a reload may replace.
	fromLoad bool
}

// loadCause is what started a load.
type loadCause int

const (
	// askedLoad is a key: r, a filter or an offer taken.
	askedLoad loadCause = iota
	// watchedLoad is a change to the watched files.
	watchedLoad
)

// loadedMsg is the result of the load numbered seq, read under match, and the watched files as
// they were just before it read.
type loadedMsg struct {
	snapshot Snapshot
	match    Match
	err      error
	seq      int
	cause    loadCause
	files    []fileState
}

// imageMsg is the image attachmentID holds, or why it could not be read.
type imageMsg struct {
	attachmentID string
	img          graphics.Image
	err          error
}

// Model is the viewer's state; build it with New.
type Model struct {
	opts     Options
	snapshot Snapshot
	// match is what snapshot was read under. pending is what the newest load reads under, and
	// what the next filter builds on.
	match, pending Match
	// seq numbers the newest load; a result from an older one is dropped.
	seq int
	// loading is true while the newest load is in flight.
	loading bool
	// watch is what the viewer knows of the database's files, to reload once they change.
	watch watch
	// timelineIndex holds where each of the snapshot's timelines is in its Timelines, by id.
	timelineIndex map[string]int
	// shortNames holds each of the snapshot's timelines' short name, in its Timelines' order.
	shortNames []string
	// legendText is header line 3 with several timelines open, fitted to width in render.
	legendText string
	// annotations holds the snapshot's annotations by event id.
	annotations map[string][]timeline.Annotation
	// timelineAnnotations holds the snapshot's annotations on no event by timeline id.
	timelineAnnotations map[string][]timeline.Annotation
	// links holds the snapshot's links by the id of each event they join, oldest first, each read
	// from that event's end.
	links map[string][]linkView
	// attachments holds the snapshot's attachments by the id of their event or annotation.
	attachments map[string][]timeline.Attachment
	// attachmentNumbers holds the number each row's event's attachment shows by attachment id, ""
	// for an event's only one; an overview line's attachment and a folded copy's attachment are
	// absent.
	attachmentNumbers map[string]string
	// expanded holds the ids of the events whose detail shows.
	expanded map[string]bool
	// back holds the ids of the events l left, newest last.
	back []string
	// gaps holds the silence the event list shows before each event, by the id of the event that
	// ends it; empty under a source, tag or text filter.
	gaps   map[string]time.Duration
	images inlineImages
	// copies are the sets of copies among the loaded events, and list the rows the event list shows,
	// each set folded into one row unless unfolded.
	copies   copies
	list     listing
	unfolded bool
	// foldable reports whether = changes the list: some set has two or more listed members.
	foldable bool
	// lines are the event list's lines and blocks[i] where row i's sit in them, rebuilt only
	// when the snapshot, width or expanded events change, or = folds or unfolds.
	lines   []string
	blocks  []block
	widths  widths
	columns columns
	// listWidth is the event list's width, in cells.
	listWidth int
	// strip is the time strip for the snapshot on its axis, rebuilt only when the snapshot or its
	// axis width changes, when lanes come or go, or when = changes the rows.
	strip *strip
	// details holds expanded events' and their annotations' wrapped lines at the window's width;
	// Model copies share it, and bodyLines and overviewLines fill it, so render replaces it on a new
	// width and show drops it with the snapshot.
	details     *detailCache
	stripHidden bool
	search      search
	cursor      int
	prompt      prompt
	input       textinput.Model
	screen      screen
	// overview holds the overview's lines, rebuilt by render only while it shows.
	overview      viewport.Model
	status        statusMessage
	keys          keyMap
	help          help.Model
	body          viewport.Model
	width, height int
	styles        styles
}

// New returns the viewer showing opts.Snapshot, sized for an 80 by 24 terminal until the first
// window size arrives.
func New(opts Options) Model {
	s := newStyles()
	h := help.New()
	h.Styles = helpStyles()
	input := textinput.New()
	input.SetStyles(promptStyles())
	input.ShowSuggestions = true
	m := Model{
		opts:     opts,
		expanded: map[string]bool{},
		images:   inlineImages{shown: map[string]shownImage{}},
		input:    input,
		keys:     newKeyMap(),
		help:     h,
		body:     viewport.New(),
		overview: viewport.New(),
		width:    80,
		height:   24,
		styles:   s,
	}

	return m.show(opts.Snapshot, opts.Match).offerMeant(opts.Match)
}

// Init checks the watched files and asks a terminal that shows images for its cell size and
// then its attributes, which every terminal answers; the first snapshot arrives through Options.
func (m Model) Init() tea.Cmd {
	if m.images.protocol != graphics.Kitty {
		return m.check()
	}

	return tea.Batch(m.check(), tea.Raw(ansi.WindowOp(reportCellSize)+ansi.RequestPrimaryDeviceAttributes))
}

// Update applies msg.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m.placeImages()
	case uv.CellSizeEvent:
		m.images.cell = graphics.Pixels{Width: msg.Width, Height: msg.Height}
		return m.placeImages()
	case uv.PrimaryDeviceAttributesEvent:
		m.images.answered = true
		return m.sendImages()
	case loadedMsg:
		return m.loaded(msg)
	case tickMsg:
		return m, m.check()
	case checkedMsg:
		return m.checked(msg)
	case imageMsg:
		return m.imageRead(msg)
	case openedMsg:
		return m.opened(msg), nil
	case tea.KeyPressMsg:
		return m.keyPressed(msg)
	}

	if m.prompt != noPrompt {
		return m.edit(msg)
	}

	return m, nil
}

func (m Model) keyPressed(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Tab takes the offer of the message this key dismisses.
	offer := m.status.offer
	// A message behind an open prompt has not been seen yet.
	if m.prompt == noPrompt && m.status != (statusMessage{}) {
		m = m.say(statusMessage{})
	}

	switch {
	case key.Matches(msg, m.keys.interrupt):
		return m, tea.Interrupt
	case m.prompt != noPrompt:
		return m.promptKey(msg)
	}

	switch m.screen {
	case keysScreen:
		return m.helpKey(msg)
	case overviewScreen:
		return m.overviewKey(msg)
	case listScreen:
	}

	if key.Matches(msg, m.keys.accept) && offer != nil {
		return m.filter(*offer)
	}

	return m.listKey(msg)
}

func (m Model) helpKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.help, m.keys.cancel):
		m.screen = listScreen
	}

	return m, nil
}

func (m Model) overviewKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.overview, m.keys.cancel):
		m.screen = listScreen
		return m, nil
	case key.Matches(msg, m.keys.top):
		m.overview.GotoTop()
	case key.Matches(msg, m.keys.bottom):
		m.overview.GotoBottom()
	case key.Matches(msg, m.keys.up):
		m.overview.ScrollUp(1)
	case key.Matches(msg, m.keys.down):
		m.overview.ScrollDown(1)
	case key.Matches(msg, m.keys.pageUp):
		m.overview.PageUp()
	case key.Matches(msg, m.keys.pageDown):
		m.overview.PageDown()
	}

	return m, nil
}

func (m Model) listKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.refresh):
		// The load in flight already reads the database as it is.
		if m.loading {
			return m, nil
		}
		return m.load(m.pending)
	case key.Matches(msg, m.keys.source):
		return m.openPrompt(sourcePrompt, strings.Join(m.pending.Sources, ", "))
	case key.Matches(msg, m.keys.tag):
		return m.openPrompt(tagPrompt, strings.Join(m.pending.Tags, ", "))
	case key.Matches(msg, m.keys.contains):
		return m.openPrompt(containsPrompt, m.pending.Contains)
	case key.Matches(msg, m.keys.search):
		return m.openPrompt(searchPrompt, m.search.query)
	case key.Matches(msg, m.keys.nextMatch):
		return m.nextMatch()
	case key.Matches(msg, m.keys.previousMatch):
		return m.previousMatch()
	case key.Matches(msg, m.keys.clear) && m.search.open():
		return m.endSearch(), nil
	case key.Matches(msg, m.keys.clearFilters, m.keys.clear) && m.pending.filtered():
		return m.load(Match{})
	case key.Matches(msg, m.keys.solo):
		return m.load(m.pending.alone(m.snapshot.Timelines[slices.Index(m.keys.solo.Keys(), msg.String())].ID))
	case key.Matches(msg, m.keys.all) && len(m.pending.Timelines) > 0:
		match := m.pending
		match.Timelines = nil
		return m.load(match)
	case key.Matches(msg, m.keys.jump):
		return m.openPrompt(jumpPrompt, "")
	case key.Matches(msg, m.keys.link):
		return m.followCursor()
	case key.Matches(msg, m.keys.back):
		return m.goBack(), nil
	case key.Matches(msg, m.keys.open):
		return m.openCursor()
	case key.Matches(msg, m.keys.help):
		m.screen = keysScreen
		return m, nil
	case key.Matches(msg, m.keys.overview):
		m.screen = overviewScreen
		m.overview.GotoTop()
		return m.render(), nil
	case key.Matches(msg, m.keys.strip):
		m.stripHidden = !m.stripHidden
		return m.placeImages()
	case key.Matches(msg, m.keys.expand):
		if len(m.list.rows) > 0 {
			id := m.list.rows[m.cursor].ID
			m.expanded[id] = !m.expanded[id]
		}
		return m.render().readImages()
	case key.Matches(msg, m.keys.expandAll):
		return m.toggleAll().readImages()
	case key.Matches(msg, m.keys.fold) && m.foldable:
		return m.toggleFold().readImages()
	case key.Matches(msg, m.keys.nextGap, m.keys.previousGap) && m.match.narrows():
		return m.say(statusMessage{text: "no gaps under a filter"}), nil
	case key.Matches(msg, m.keys.nextGap):
		return m.landOrSay(m.nextWhere(m.loudGapEndsAt), "no later loud gap"), nil
	case key.Matches(msg, m.keys.previousGap):
		return m.landOrSay(m.previousWhere(m.loudGapEndsAt), "no earlier loud gap"), nil
	case key.Matches(msg, m.keys.nextDay):
		return m.landOrSay(m.nextWhere(func(i int) bool { return m.blocks[i].newDay }), "no later day"), nil
	case key.Matches(msg, m.keys.previousDay):
		return m.landOrSay(m.previousWhere(func(i int) bool { return m.blocks[i].newDay }), "no earlier day"), nil
	}

	return m.move(msg), nil
}

// move scrolls a line through the cursor event's lines while ↑ or ↓ leaves some of them off
// screen, and otherwise moves the cursor to the event msg names. ctrl+d and ctrl+u also scroll
// the list by as far as the cursor moves, so it keeps its place on screen.
func (m Model) move(msg tea.KeyPressMsg) Model {
	if len(m.blocks) == 0 {
		return m
	}

	cursor, offset := m.blocks[m.cursor], m.body.YOffset()
	switch {
	case key.Matches(msg, m.keys.up) && cursor.top < offset:
		m.body.SetYOffset(offset - 1)
		return m
	case key.Matches(msg, m.keys.down) && cursor.bottom >= offset+m.body.Height():
		m.body.SetYOffset(offset + 1)
		return m
	case key.Matches(msg, m.keys.halfPageDown, m.keys.halfPageUp):
		i := m.target(msg)
		m.body.SetYOffset(offset + m.blocks[i].row - cursor.row)
		return m.moveTo(i).scroll()
	}

	return m.moveTo(m.target(msg))
}

// halfPage is half the event list's height, and at least a line.
func (m Model) halfPage() int { return max(m.body.Height()/2, 1) }

// target is the row msg moves the cursor to: pgup and pgdn to the nearest row wholly off screen
// above or below; ctrl+d to the first row at least half the list below the cursor's row, or the
// last row; ctrl+u to the last at least half above, or the first.
func (m Model) target(msg tea.KeyPressMsg) int {
	offset := m.body.YOffset()
	switch {
	case key.Matches(msg, m.keys.up):
		return m.cursor - 1
	case key.Matches(msg, m.keys.down):
		return m.cursor + 1
	case key.Matches(msg, m.keys.pageUp):
		above := slices.IndexFunc(m.blocks, func(b block) bool { return b.row >= offset })
		return max(above-1, 0)
	case key.Matches(msg, m.keys.pageDown):
		below := slices.IndexFunc(m.blocks, func(b block) bool { return b.row >= offset+m.body.Height() })
		if below < 0 {
			return len(m.blocks) - 1
		}
		return below
	case key.Matches(msg, m.keys.halfPageDown):
		row := m.blocks[m.cursor].row + m.halfPage()
		below := slices.IndexFunc(m.blocks, func(b block) bool { return b.row >= row })
		if below < 0 {
			return len(m.blocks) - 1
		}
		return below
	case key.Matches(msg, m.keys.halfPageUp):
		row := m.blocks[m.cursor].row - m.halfPage()
		above := slices.IndexFunc(m.blocks, func(b block) bool { return b.row > row })
		return max(above-1, 0)
	case key.Matches(msg, m.keys.top):
		return 0
	case key.Matches(msg, m.keys.bottom):
		return len(m.blocks) - 1
	}

	return m.cursor
}

// nextWhere is the first row after the cursor that at holds for, or -1.
func (m Model) nextWhere(at func(int) bool) int {
	for i := m.cursor + 1; i < len(m.list.rows); i++ {
		if at(i) {
			return i
		}
	}

	return -1
}

// previousWhere is the last row before the cursor that at holds for, or -1.
func (m Model) previousWhere(at func(int) bool) int {
	for i := m.cursor - 1; i >= 0; i-- {
		if at(i) {
			return i
		}
	}

	return -1
}

// landOrSay lands on row i, or says none when i is -1.
func (m Model) landOrSay(i int, none string) Model {
	if i < 0 {
		return m.say(statusMessage{text: none})
	}

	return m.landOn(i)
}

// toggleAll expands every event, folded copies included, or collapses them all when every row is
// open, keeping the cursor's row where it was on screen.
func (m Model) toggleAll() Model {
	if len(m.list.rows) == 0 {
		return m
	}

	anyClosed := slices.ContainsFunc(m.list.rows, func(e timeline.Event) bool { return !m.expanded[e.ID] })
	m.expanded = maps.Clone(m.expanded)
	for _, e := range m.snapshot.Events {
		m.expanded[e.ID] = anyClosed
	}

	place := m.blocks[m.cursor].row - m.body.YOffset()
	m = m.render()
	m.body.SetYOffset(m.blocks[m.cursor].row - place)

	return m.scroll()
}

// toggleFold folds the copies into one row each, or unfolds them, keeping the cursor on its event,
// or on the row its event folds into, where it was on screen.
func (m Model) toggleFold() Model {
	if len(m.list.rows) == 0 {
		return m
	}

	id := m.list.rows[m.cursor].ID
	place := m.blocks[m.cursor].row - m.body.YOffset()
	m.unfolded = !m.unfolded
	m = m.relist()
	m.cursor = m.list.row[id]
	m = m.render()
	m.body.SetYOffset(m.blocks[m.cursor].row - place)

	return m.scroll()
}

// relist lists the snapshot's events, folded unless = unfolded them, and rebuilds what indexes
// the list's rows: the attachments' numbers, the gaps, the search's matches and the strip. It
// reads the match, copies, annotations and attachments show builds.
func (m Model) relist() Model {
	m.list = m.copies.fold(m.snapshot.Events)
	m.foldable = len(m.list.folded) > 0
	if m.unfolded {
		m.list = unfolded(m.snapshot.Events)
	}
	m.attachmentNumbers = m.eventAttachmentNumbers()
	m.gaps = listGaps(m.list.rows, m.match)
	if m.search.open() {
		m.search = find(m.search.query, m.list, m.annotations)
	}
	m.strip = nil

	return m
}

func (m Model) openPrompt(p prompt, value string) (tea.Model, tea.Cmd) {
	m.prompt = p
	m.input.Prompt = p.label()
	m.input.Placeholder = p.placeholder()
	m = m.sizeInput()
	m.input.SetValue(value)
	m.input.SetSuggestions(suggestions(p, value, m.snapshot))
	m.input.CursorEnd()
	focus := m.input.Focus()

	return m.scroll(), focus
}

func (m Model) promptKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.cancel):
		m.prompt = noPrompt
		m.input.Blur()
		return m.catchUp()
	case key.Matches(msg, m.keys.submit):
		p := m.prompt
		m.prompt = noPrompt
		m.input.Blur()
		next, cmd := m.submit(p, m.input.Value())
		next, catchUp := next.catchUp()
		return next, tea.Batch(cmd, catchUp)
	case key.Matches(msg, m.keys.accept) && m.prompt.filters():
		if current := m.input.CurrentSuggestion(); current != "" {
			m.input.SetValue(current)
			m.input.CursorEnd()
			m.input.SetSuggestions(suggestions(m.prompt, current, m.snapshot))
		}
		return m, nil
	}

	return m.edit(msg)
}

// edit hands msg, such as a key, a paste or a cursor blink, to the open prompt.
func (m Model) edit(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m = m.sizeInput()
	before := m.input.Value()
	m.input, cmd = m.input.Update(msg)
	if m.prompt.filters() && m.input.Value() != before {
		m.input.SetSuggestions(suggestions(m.prompt, m.input.Value(), m.snapshot))
	}

	return m, cmd
}

// sizeInput fits the prompt's value, and its cursor's cell, to the window beside its label, so a
// long value scrolls rather than being cut.
func (m Model) sizeInput() Model {
	m.input.SetWidth(max(m.width-lipgloss.Width(m.input.Prompt)-1, 1))
	return m
}

func (m Model) submit(p prompt, value string) (Model, tea.Cmd) {
	match := m.pending
	switch p {
	case sourcePrompt:
		match.Sources = splitNames(value)
	case tagPrompt:
		match.Tags = splitNames(value)
	case containsPrompt:
		match.Contains = value
		if strings.TrimSpace(value) == "" {
			match.Contains = ""
		}
	case jumpPrompt:
		return m.jump(strings.TrimSpace(value)), nil
	case linkPrompt:
		return m.followNumber(strings.TrimSpace(value))
	case attachmentPrompt:
		return m.openNumber(strings.TrimSpace(value))
	case searchPrompt:
		return m.searchFor(value)
	case noPrompt:
	}

	return m.filter(match)
}

// splitNames returns the comma-separated names in value, trimmed and each once, leaving out
// empty ones.
func splitNames(value string) []string {
	var names []string
	for name := range strings.SplitSeq(value, ",") {
		if name = strings.TrimSpace(name); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	return names
}

// jump moves the cursor to the first event at or after the time value names, read against the
// cursor's event, or to the last event when every one is earlier, and says how far outside the
// events a time falls.
func (m Model) jump(value string) Model {
	if value == "" || len(m.list.rows) == 0 {
		return m
	}

	rows := m.list.rows
	target, err := timeparse.ParseAround(value, rows[m.cursor].OccurredAt, m.opts.Location)
	if err != nil {
		return m.say(statusMessage{text: failure(err), failed: true})
	}

	i := slices.IndexFunc(rows, func(e timeline.Event) bool { return !e.OccurredAt.Before(target.Instant) })
	if i < 0 {
		i = len(rows) - 1
	}

	m = m.moveTo(i)
	if far, ok := outside(m.snapshot.Events, target.Instant); ok {
		m = m.say(statusMessage{text: value + " is " + far})
	}

	return m
}

// outside says how far t falls outside events, which are in timeline.CompareEvents order and not
// empty: before the first event's stored time, or past the latest time a timed event covers, as
// timeline.Gaps measures it, or past the last event's stored time when none has a time of day. It
// is false for a time among the events or under a minute outside them.
func outside(events []timeline.Event, t time.Time) (string, bool) {
	if d := events[0].OccurredAt.Sub(t); d >= time.Minute {
		return formatGap(d) + " before the start", true
	}

	if !t.After(events[len(events)-1].OccurredAt) {
		return "", false
	}

	timed := func(e timeline.Event) bool { return e.Precision != timeline.PrecisionDay }
	if !slices.ContainsFunc(events, timed) {
		if d := t.Sub(events[len(events)-1].OccurredAt); d >= time.Minute {
			return formatGap(d) + " past the end", true
		}
		return "", false
	}

	// t as a last event: Gaps measures from the latest time any event covers; Clip keeps the append off the snapshot.
	gaps := timeline.Gaps(append(slices.Clip(events), timeline.Event{OccurredAt: t}), time.Minute)
	if last := len(gaps) - 1; last >= 0 && gaps[last].Before == len(events) {
		return formatGap(gaps[last].Duration) + " past the end", true
	}

	return "", false
}

// say puts s on the status line, re-fitting the event list to the footer's new height.
func (m Model) say(s statusMessage) Model {
	m.status = s
	return m.scroll()
}

func failure(err error) string {
	text := err.Error()
	rejected, ok := errors.AsType[*timeparse.ParseError](err)
	if ok && rejected.Hint != "" {
		text += ". " + rejected.Hint
	}

	return text
}

// load starts reading the timeline again under match. A load still running is superseded, and so
// is a message's offer, which it names.
func (m Model) load(match Match) (Model, tea.Cmd) {
	if m.status.offer != nil {
		m = m.say(statusMessage{})
	}

	return m.read(match, askedLoad)
}

// reload starts reading the timeline again under the pending match because the watched files
// changed, leaving the status line alone.
func (m Model) reload() (Model, tea.Cmd) {
	m.watch = m.watch.reading()
	return m.read(m.pending, watchedLoad)
}

// read starts reading the timeline under match, describing the watched files first, so the files
// the result records are never newer than what it read.
func (m Model) read(match Match, cause loadCause) (Model, tea.Cmd) {
	m.pending = match
	m.seq++
	m.loading = true
	load, seq, now, log := m.opts.Load, m.seq, m.opts.Now, m.opts.Log
	stat, paths := m.opts.Stat, m.opts.Watch

	return m, func() tea.Msg {
		files := statFiles(stat, paths)
		start := now()
		snapshot, err := load(match)
		msg := loadedMsg{snapshot: snapshot, match: match, err: err, seq: seq, cause: cause, files: files}
		if log != nil {
			logLoad(log, msg, now().Sub(start))
		}
		return msg
	}
}

// logLoad logs at debug how a load went: what narrowed it, what it read or why it failed, and
// how long it took.
func logLoad(log *slog.Logger, msg loadedMsg, took time.Duration) {
	if msg.err != nil {
		log.Debug("timelines not reloaded", "filter", msg.match, "duration", took, "error", msg.err)
		return
	}
	log.Debug("timelines reloaded", "filter", msg.match, "counts", msg.snapshot.Counts(), "duration", took)
}

// loaded shows the snapshot the newest load read, and reads the images it gained on expanded
// events. A reload of the watched files that lands behind a prompt is dropped, to run again once
// the prompt closes.
func (m Model) loaded(msg loadedMsg) (Model, tea.Cmd) {
	if msg.seq != m.seq {
		return m, nil
	}

	m.loading = false
	if msg.cause == watchedLoad && m.prompt != noPrompt {
		return m, nil
	}
	if len(msg.files) > 0 {
		m.watch = m.watch.showing(msg.files)
	}

	if msg.cause == watchedLoad {
		return m.watchedLoaded(msg)
	}

	return m.askedLoaded(msg)
}

// watchedLoaded shows what a reload of the watched files read, offering no did-you-mean, and says
// on a free status line how many events arrived, or why it failed.
func (m Model) watchedLoaded(msg loadedMsg) (Model, tea.Cmd) {
	free := m.status == (statusMessage{}) || m.status.fromLoad
	if msg.err != nil {
		if free {
			m = m.say(statusMessage{text: failure(msg.err), failed: true, fromLoad: true})
		}
		return m, nil
	}

	arrived := countArrivals(m.snapshot, msg.snapshot)
	arrived.total += m.status.arrived.total
	arrived.shown += m.status.arrived.shown
	m = m.show(msg.snapshot, msg.match)
	switch {
	case !free:
	case arrived.total > 0:
		m = m.say(statusMessage{text: arrived.String(), arrived: arrived, fromLoad: true})
	default:
		m = m.say(statusMessage{})
	}

	return m.readImages()
}

// askedLoaded shows the snapshot a load a key started read, or says why it failed.
func (m Model) askedLoaded(msg loadedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.pending = m.match
		return m.say(statusMessage{text: failure(msg.err), failed: true, fromLoad: true}), nil
	}

	if m.status.failed {
		m.status = statusMessage{}
	}

	return m.show(msg.snapshot, msg.match).offerMeant(msg.match).readImages()
}

// show replaces what the viewer shows, keeping the cursor on its event when the snapshot still
// has it, else on the event nearest it in time, and on the same line of the screen; and keeping
// the search, its matches found again.
func (m Model) show(snapshot Snapshot, match Match) Model {
	var cursorEvent *timeline.Event
	cursorLine := 0
	if len(m.list.rows) > 0 {
		cursorEvent = &m.list.rows[m.cursor]
		cursorLine = m.blocks[m.cursor].row - m.body.YOffset()
	}

	m.snapshot, m.match, m.pending = snapshot, match, match
	m.timelineIndex = map[string]int{}
	names := make([]string, len(snapshot.Timelines))
	for i, t := range snapshot.Timelines {
		m.timelineIndex[t.ID] = i
		names[i] = oneLine(t.Name)
	}
	m.copies = findCopies(snapshot.allEvents(), snapshot.Links, m.timelineIndex)
	m.shortNames = shortNames(names)
	m.keys = m.keys.numbered(min(len(snapshot.Timelines), numberedTimelines))
	m.annotations = map[string][]timeline.Annotation{}
	m.timelineAnnotations = map[string][]timeline.Annotation{}
	for _, a := range snapshot.Annotations {
		if a.EventID == nil {
			m.timelineAnnotations[a.TimelineID] = append(m.timelineAnnotations[a.TimelineID], a)
			continue
		}
		m.annotations[*a.EventID] = append(m.annotations[*a.EventID], a)
	}
	m.links = map[string][]linkView{}
	for _, l := range snapshot.Links {
		m.links[l.Link.FromEventID] = append(m.links[l.Link.FromEventID], linkView{kind: l.Link.Kind, outgoing: true, far: l.To})
		m.links[l.Link.ToEventID] = append(m.links[l.Link.ToEventID], linkView{kind: l.Link.Kind, far: l.From})
	}
	m.attachments = map[string][]timeline.Attachment{}
	for _, a := range snapshot.Attachments {
		owner := a.Owner.EventID
		if owner == nil {
			owner = a.Owner.AnnotationID
		}
		m.attachments[*owner] = append(m.attachments[*owner], a)
	}
	m.details = nil
	m = m.relist()
	if cursorEvent != nil && len(m.list.rows) > 0 {
		i, ok := m.list.row[cursorEvent.ID]
		if !ok {
			i = nearest(m.list.rows, *cursorEvent)
		}
		m.cursor = i
	}

	m = m.render()
	if cursorEvent == nil || len(m.blocks) == 0 {
		return m
	}

	// Events arriving above the cursor leave the reader's place where it was on screen.
	m.body.SetYOffset(m.blocks[m.cursor].row - cursorLine)

	return m.scroll()
}

// nearest is the index in events, which are in timeline.CompareEvents order and not empty, of the
// event nearest e in time, the later one on a tie.
func nearest(events []timeline.Event, e timeline.Event) int {
	i, _ := slices.BinarySearchFunc(events, e, timeline.CompareEvents)
	switch {
	case i == len(events):
		return i - 1
	case i == 0:
		return 0
	case e.OccurredAt.Sub(events[i-1].OccurredAt) < events[i].OccurredAt.Sub(e.OccurredAt):
		return i - 1
	}

	return i
}

// render keeps the cursor on an event, rebuilds the event list's columns and lines and, while it is
// open, the overview's; rebuilds the strip only when the snapshot or its axis width changed or
// lanes came or went, and the detail cache only when the snapshot or the width changed.
func (m Model) render() Model {
	m.cursor = max(min(m.cursor, len(m.list.rows)-1), 0)
	m.widths = m.measure(m.snapshot.allEvents())
	m.listWidth = m.width
	m.widths.timeline = timelineWidth(m.shortNames, m.listWidth)
	m.columns = m.widths.fit(m.listWidth)
	if len(m.snapshot.Timelines) > 1 {
		m.legendText = m.legend()
	}
	if m.details == nil || m.details.width != m.width {
		m.details = newDetailCache(m.width)
	}
	m.lines, m.blocks = m.bodyLines()
	if m.screen == overviewScreen {
		m.overview.SetContentLines(m.overviewLines())
	}
	laned, gutter := m.lanesFit(), 0
	if laned {
		gutter = m.columns.timelineCells()
	}
	if m.strip == nil || m.strip.width != m.width-gutter || m.strip.laned != laned {
		if laned {
			m.strip = newLaneStrip(m.list.rows, m.opts.Location, m.width-gutter, m.timelineIndex)
		} else {
			m.strip = newStrip(m.list.rows, m.opts.Location, m.width, m.styles.gap.UnsetBold())
		}
	}

	return m.scroll()
}

// moveTo puts the cursor on row i of the list, or the nearest row there is, redrawing only the
// two rows that change.
func (m Model) moveTo(i int) Model {
	i = max(min(i, len(m.list.rows)-1), 0)
	if i == m.cursor {
		return m
	}

	// Cloned, because an earlier Model and the viewport still hold the old lines.
	m.lines = slices.Clone(m.lines)
	m.lines[m.blocks[m.cursor].row] = m.row(m.list.rows[m.cursor], false)
	m.cursor = i
	m.lines[m.blocks[i].row] = m.row(m.list.rows[i], true)

	return m.scroll()
}

// scroll sizes the event list to the window and scrolls it so the cursor event, the lines above
// it and its detail show, or, for an event taller than the list, so the list shows nothing but its
// lines; and sizes the overview to the same height.
func (m Model) scroll() Model {
	m.body.SetWidth(m.listWidth)
	m.body.SetHeight(m.bodyHeight())
	m.body.SetContentLines(m.lines)
	m.overview.SetWidth(m.width)
	m.overview.SetHeight(m.body.Height())

	var cursor block
	if len(m.blocks) > 0 {
		cursor = m.blocks[m.cursor]
	}
	showsBottom := cursor.bottom - m.body.Height() + 1
	m.body.SetYOffset(max(min(m.body.YOffset(), max(showsBottom, cursor.top)), min(showsBottom, cursor.top)))

	return m
}

// bodyHeight is how many lines the event list gets in the window.
func (m Model) bodyHeight() int {
	stripHeight := 0
	if m.stripShows() {
		stripHeight = m.stripHeight()
	}

	return max(m.listRows(stripHeight), 1)
}

// listRows is how many lines the event list gets above a strip of stripLines lines.
func (m Model) listRows(stripLines int) int {
	return m.height - lipgloss.Height(m.header()) - lipgloss.Height(m.footer()) - stripLines
}

// readImages queues each image attachment on an expanded event or its annotations that has not
// been read yet, and starts reading the first unless a read is in flight.
func (m Model) readImages() (Model, tea.Cmd) {
	images, a, ok := m.images.toRead(m.expandedAttachments())
	m.images = images
	if !ok {
		return m, nil
	}

	return m, m.readImage(a)
}

// expandedAttachments are the attachments on each expanded row's events, the row's own then each
// copy folded into it, in the order they show; keep in sync with bodyLines.
func (m Model) expandedAttachments() []timeline.Attachment {
	var owned []timeline.Attachment
	for _, row := range m.list.rows {
		if !m.expanded[row.ID] {
			continue
		}
		for _, e := range append([]timeline.Event{row}, m.list.folded[row.ID]...) {
			owned = append(owned, m.eventAttachments(e.ID)...)
		}
	}

	return owned
}

// readImage is the command reading a's image: decoded when protocol shows images, or only its size
// in pixels otherwise.
func (m Model) readImage(a timeline.Attachment) tea.Cmd {
	read, protocol, log := m.opts.Read, m.images.protocol, m.opts.Log
	return func() tea.Msg {
		img, err := decodeImage(read, protocol, a)
		if err != nil && log != nil {
			log.Debug("attachment image not shown", "attachment", a.ID, "sha256", a.SHA256, "error", err)
		}
		return imageMsg{attachmentID: a.ID, img: img, err: err}
	}
}

func decodeImage(read func(timeline.Attachment) ([]byte, error), protocol graphics.Protocol, a timeline.Attachment) (graphics.Image, error) {
	content, err := read(a)
	switch {
	case err != nil:
		return graphics.Image{}, err
	case protocol == graphics.Kitty:
		return graphics.Decode(content)
	}

	size, err := graphics.DecodeSize(content)
	return graphics.Image{Width: size.Width, Height: size.Height}, err
}

// imageRead keeps the image msg read, or that it failed, sends it and starts the next read.
func (m Model) imageRead(msg imageMsg) (Model, tea.Cmd) {
	m.images = m.images.read(msg.attachmentID, msg.img, msg.err)
	m, sends := m.sendImages()
	images, a, ok := m.images.next()
	m.images = images
	if !ok {
		return m, sends
	}

	return m, tea.Batch(sends, m.readImage(a))
}

// sendImages rebuilds the event list and, once a terminal that shows images has answered, sends
// it each image read and not sent yet, in snapshot order, so ids are assigned deterministically.
func (m Model) sendImages() (Model, tea.Cmd) {
	var sends string
	m.images, sends = m.images.send(m.snapshot.Attachments, m.gridFor)
	return m.render(), raw(sends)
}

// raw is the command writing sequence to the terminal, or nil for an empty sequence.
func raw(sequence string) tea.Cmd {
	if sequence == "" {
		return nil
	}

	return tea.Raw(sequence)
}

// placeImages rebuilds the event list and places each image sent to the terminal again whose
// grid changed, as a resize or the strip's rows change it.
func (m Model) placeImages() (Model, tea.Cmd) {
	var places string
	m.images, places = m.images.place(m.snapshot.Attachments, m.gridFor)
	return m.render(), raw(places)
}

// gridFor is the grid attachment a shows img in: as wide as the window leaves beside its lines'
// indent, and no taller than half the event list, so it shows whole beside its event's row.
func (m Model) gridFor(a timeline.Attachment, img graphics.Image) graphics.Grid {
	bounds := graphics.Grid{Cols: m.width - attachmentIndentWidth(a), Rows: max(m.bodyHeight()/2, 1)}
	return graphics.Fit(img, bounds, m.images.cell)
}

// View draws the header, the event list, the key help or the overview, the time strip when it
// shows, the message line and the short help.
func (m Model) View() tea.View {
	var body string
	switch m.screen {
	case listScreen:
		body = m.body.View()
	case keysScreen:
		body = m.keyHelp()
	case overviewScreen:
		body = m.overview.View()
	}

	parts := []string{m.header(), body}
	if m.stripShows() {
		parts = append(parts, m.stripView())
	}

	v := tea.NewView(strings.Join(append(parts, m.footer()), "\n"))
	v.AltScreen = true
	return v
}
