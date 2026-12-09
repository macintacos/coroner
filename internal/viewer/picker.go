package viewer

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/timetext"
)

// TimelineRow is one timeline the picker lists.
type TimelineRow struct {
	Timeline   timeline.Timeline
	EventCount int
	// Last is the timeline's last event in timeline.CompareEvents order, nil when it has none.
	Last *timeline.Event
	// Current marks the timeline 'coroner timeline use' stored.
	Current bool
}

// PickOptions is what the picker lists and says, and the zone its times show in.
type PickOptions struct {
	Rows []TimelineRow
	// Overlays are listed after Rows, each with its TimelineIDs that are rows'; an overlay with
	// none is left out.
	Overlays []timeline.Overlay
	// Notice is shown above the rows; "" shows none.
	Notice string
	// Location is the zone last event times show in.
	Location *time.Location
}

// PickAction is what leaving the picker asks its command to do.
type PickAction int

const (
	// PickNone is q, or esc with no filter applied.
	PickNone PickAction = iota
	// PickUse is enter, to make Choice.Timelines[0] current.
	PickUse
	// PickView is v, to view Choice.Timelines as one view.
	PickView
)

// Choice is how the picker was left: its action and the timelines it acts on, in view order.
type Choice struct {
	Action    PickAction
	Timelines []timeline.Timeline
}

// Pick shows the picker on term until it is left, and returns how: enter uses the timeline under
// the cursor; v views the marked timelines, or else the timeline or overlay under the cursor; q, or
// esc with no filter applied, chooses nothing. Ctrl-C returns ErrInterrupted, as does the end of
// ctx.
func Pick(ctx context.Context, term Terminal, opts PickOptions) (Choice, error) {
	final, err := program(ctx, term, NewPicker(opts))
	if err != nil {
		return Choice{}, err
	}

	p, _ := final.(Picker)
	return p.Choice(), nil
}

// Picker is the timeline picker's state; build it with NewPicker.
type Picker struct {
	list   list.Model
	notice string
	// say is the status line's message until the next key; "" shows the position.
	say           string
	choice        Choice
	delegate      pickerDelegate
	width, height int
	keys          pickerKeyMap
}

type pickerKeyMap struct {
	interrupt, use, view, mark key.Binding
}

// overlayKeysMessage is what enter and space say on an overlay row.
const overlayKeysMessage = "enter and space act on timelines, not overlays"

// NewPicker returns the picker listing opts.Rows, then opts.Overlays, with the cursor on the
// current timeline, sized for an 80 by 24 terminal until the first window size arrives.
func NewPicker(opts PickOptions) Picker {
	items := make([]list.Item, 0, len(opts.Rows)+len(opts.Overlays))
	columns := make([]pickerColumns, 0, cap(items))
	for _, row := range opts.Rows {
		c := pickerFields(row, opts.Location)
		items = append(items, pickerItem{timeline: row.Timeline, columns: c})
		columns = append(columns, c)
	}
	for _, o := range opts.Overlays {
		it := overlayItem(o, opts.Rows, opts.Location)
		if len(it.members) == 0 {
			continue
		}
		items = append(items, it)
		columns = append(columns, it.columns)
	}

	delegate := pickerDelegate{widths: measureColumns(columns), selected: newStyles().cursor.words}
	l := list.New(items, delegate, 0, 0)
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetShowPagination(false)
	l.SetShowHelp(false)
	l.Styles = listStyles()
	l.Help.Styles = helpStyles()
	l.FilterInput.SetStyles(promptStyles())
	l.KeyMap.Quit = key.NewBinding(key.WithKeys("q", "esc"), key.WithHelp("q", "quit"))
	l.KeyMap.ClearFilter.SetHelp("esc", "clear")
	l.KeyMap.AcceptWhileFiltering.SetHelp("enter", "apply")
	l.KeyMap.ShowFullHelp.SetHelp("?", "keys")
	l.KeyMap.CloseFullHelp.SetHelp("?", "close")
	keys := pickerKeyMap{
		interrupt: newKeyMap().interrupt,
		use:       key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "use")),
		view:      key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "view")),
		mark:      key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "mark")),
	}
	l.AdditionalFullHelpKeys = func() []key.Binding { return []key.Binding{keys.use, keys.view, keys.mark} }
	if i := slices.IndexFunc(opts.Rows, func(r TimelineRow) bool { return r.Current }); i >= 0 {
		l.Select(i)
	}

	return Picker{list: l, notice: opts.Notice, delegate: delegate, keys: keys}.resize(80, 24)
}

// overlayItem is o's row: its members, resolved from rows in o's order, and its fields.
func overlayItem(o timeline.Overlay, rows []TimelineRow, loc *time.Location) pickerItem {
	var members []timeline.Timeline
	var names []string
	var last *timeline.Event
	events := 0
	for _, id := range o.TimelineIDs {
		i := slices.IndexFunc(rows, func(r TimelineRow) bool { return r.Timeline.ID == id })
		if i < 0 {
			continue
		}
		row := rows[i]
		members = append(members, row.Timeline)
		names = append(names, row.Timeline.Name)
		events += row.EventCount
		if row.Last != nil && (last == nil || timeline.CompareEvents(*row.Last, *last) > 0) {
			last = row.Last
		}
	}

	c := pickerFields(TimelineRow{Timeline: timeline.Timeline{Name: o.Name}, EventCount: events, Last: last}, loc)
	c.title, c.refs = "overlay of "+strings.Join(shortNames(names), ", "), ""
	return pickerItem{overlay: o.Name, members: members, columns: c}
}

// Choice returns how the picker was left.
func (p Picker) Choice() Choice {
	return p.choice
}

// Init starts nothing: the rows arrive through PickOptions.
func (p Picker) Init() tea.Cmd {
	return nil
}

// Update applies msg.
func (p Picker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return p.resize(msg.Width, msg.Height), nil
	case tea.KeyPressMsg:
		p.say = ""
		// Before the list, whose ForceQuit quits rather than interrupts.
		if key.Matches(msg, p.keys.interrupt) {
			return p, tea.Interrupt
		}
		if p.list.FilterState() != list.Filtering {
			if next, cmd, ok := p.press(msg); ok {
				return next, cmd
			}
		}
	}

	var cmd tea.Cmd
	p.list, cmd = p.list.Update(msg)
	// ? changes the key bar's height.
	return p.resize(p.width, p.height), cmd
}

// press applies the picker's own keys, outside a filter being typed; ok false leaves msg to the
// list.
func (p Picker) press(msg tea.KeyPressMsg) (Picker, tea.Cmd, bool) {
	item, selected := p.list.SelectedItem().(pickerItem)
	switch {
	case key.Matches(msg, p.keys.view):
		viewed := p.viewed(item, selected)
		if len(viewed) == 0 {
			return p, nil, false
		}
		p.choice = Choice{Action: PickView, Timelines: viewed}
		return p, tea.Quit, true
	case (key.Matches(msg, p.keys.use) || key.Matches(msg, p.keys.mark)) && item.overlay != "":
		p.say = overlayKeysMessage
		return p, nil, true
	case key.Matches(msg, p.keys.use) && selected:
		p.choice = Choice{Action: PickUse, Timelines: []timeline.Timeline{item.timeline}}
		return p, tea.Quit, true
	case key.Matches(msg, p.keys.mark) && selected:
		// Clone: a Picker is a value, and an earlier one keeps its marks.
		marked := maps.Clone(p.delegate.marked)
		if marked == nil {
			marked = map[string]bool{}
		}
		if marked[item.timeline.ID] {
			delete(marked, item.timeline.ID)
		} else {
			marked[item.timeline.ID] = true
		}
		p.delegate.marked = marked
		p.list.SetDelegate(p.delegate)
		return p, nil, true
	}

	return p, nil, false
}

// viewed is what v views: the marked timelines in list order, or else the selected item's timeline
// or members.
func (p Picker) viewed(item pickerItem, selected bool) []timeline.Timeline {
	var marked []timeline.Timeline
	for _, it := range p.list.Items() {
		if row, ok := it.(pickerItem); ok && row.overlay == "" && p.delegate.marked[row.timeline.ID] {
			marked = append(marked, row.timeline)
		}
	}
	switch {
	case len(marked) > 0:
		return marked
	case item.overlay != "":
		return item.members
	case selected:
		return []timeline.Timeline{item.timeline}
	}

	return nil
}

// headerView is what View draws above the list: the header and the status line.
func (p Picker) headerView() string {
	return "Timelines\n" + p.statusView()
}

// View draws the notice, the header, the status line, the list, then the key bar.
func (p Picker) View() tea.View {
	content := p.headerView() + "\n" + p.list.View() + "\n" + p.keyBarView()
	if notice := p.noticeView(); notice != "" {
		content = notice + "\n" + content
	}

	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

func (p Picker) resize(width, height int) Picker {
	p.width, p.height = width, height
	p.list.SetWidth(width)
	height -= lipgloss.Height(p.headerView())
	if notice := p.noticeView(); notice != "" {
		height -= lipgloss.Height(notice)
	}

	// The full key list gains the page keys once the list's height splits it into pages, so the
	// height is set again from the key list measured at it; the second pass holds, since a shorter
	// list only adds pages.
	p.list.SetHeight(max(height-lipgloss.Height(p.keyBarView()), 1))
	p.list.SetHeight(max(height-lipgloss.Height(p.keyBarView()), 1))

	return p
}

// statusView is the status line: the message, or else the cursor's position among the rows shown,
// the filter they match and how many timelines are marked, cut to the window.
func (p Picker) statusView() string {
	if p.say != "" {
		return ansi.Truncate(p.say, p.list.Width(), "…")
	}

	shown := len(p.list.VisibleItems())
	filter := p.list.FilterValue()
	status := fmt.Sprintf("%d of %d", p.list.Index()+1, shown)
	if p.list.FilterState() != list.Unfiltered && filter != "" {
		if shown == 0 {
			status = "nothing matches “" + oneLine(filter) + "”"
		} else {
			status += " matching “" + oneLine(filter) + "”"
		}
	}
	if marked := len(p.delegate.marked); marked > 0 {
		status += fmt.Sprintf(" · %d marked", marked)
	}

	return ansi.Truncate(status, p.list.Width(), "…")
}

// keyBarView is the key bar under a blank line: the picker's keys, the list's while a filter is
// typed, or every key after ?.
func (p Picker) keyBarView() string {
	h := p.list.Help
	h.SetWidth(max(p.width, 1))
	return p.list.Styles.HelpStyle.Render(h.View(keyBarHelp{p}))
}

// keyBarHelp is the key bar's help.KeyMap.
type keyBarHelp struct {
	p Picker
}

func (k keyBarHelp) ShortHelp() []key.Binding {
	l := k.p.list
	if l.FilterState() == list.Filtering {
		return l.ShortHelp()
	}

	return []key.Binding{k.p.keys.use, k.p.keys.view, k.p.keys.mark, l.KeyMap.Filter, l.KeyMap.ClearFilter, l.KeyMap.ShowFullHelp, l.KeyMap.Quit}
}

func (k keyBarHelp) FullHelp() [][]key.Binding {
	return k.p.list.FullHelp()
}

// noticeView is the notice, wrapped to the window; "" when there is none.
func (p Picker) noticeView() string {
	if p.notice == "" {
		return ""
	}

	return lipgloss.NewStyle().Width(p.list.Width()).Render(oneLine(p.notice))
}

// pickerColumns are the fields of a timeline's row.
type pickerColumns struct {
	marker, name, events, last, title, refs string
}

// pickerFields returns row's fields: its marker, "*" on the current timeline, name, event count,
// last event time in loc, title and refs.
func pickerFields(row TimelineRow, loc *time.Location) pickerColumns {
	t := row.Timeline
	c := pickerColumns{
		marker: " ", name: t.Name, events: fmt.Sprintf("%d %s", row.EventCount, plural(row.EventCount, "event")),
		last: "-", title: "-", refs: "-",
	}
	if row.Current {
		c.marker = "*"
	}
	if t.Title != "" {
		c.title = oneLine(t.Title)
	}
	if len(t.Refs) > 0 {
		c.refs = oneLine(strings.Join(t.Refs, ", "))
	}
	if row.Last != nil {
		c.last = "last " + lastTime(*row.Last, loc)
	}

	return c
}

// lastTime reads e as the picker's last event: a timed one as its day and time in loc, a day as its
// own date, to its end's date when that differs, with ~ first when approximate.
func lastTime(e timeline.Event, loc *time.Location) string {
	r := timetext.Read(e, loc)
	if r.Start.Clock != "" {
		return r.Day + " " + strings.TrimSpace(eventTime(e, loc))
	}

	text := r.Start.Date
	if r.End != nil && r.End.Date != r.Start.Date {
		text += "–" + r.End.Date
	}
	if r.Approximate {
		text = "~" + text
	}

	return text
}

// pickerWidths are the picker's column widths.
type pickerWidths struct {
	name, events, last int
}

// measureColumns returns the widest of each column, capping the name: a longer name is never cut,
// and pushes only its own title.
func measureColumns(rows []pickerColumns) pickerWidths {
	var w pickerWidths
	for _, c := range rows {
		w.name = max(w.name, min(lipgloss.Width(c.name), maxNameWidth))
		w.events = max(w.events, lipgloss.Width(c.events))
		w.last = max(w.last, lipgloss.Width(c.last))
	}

	return w
}

// pickerItem is a timeline's row, or, when overlay is set, an overlay's, with its members in the
// overlay's order.
type pickerItem struct {
	timeline timeline.Timeline
	// overlay is the overlay's name; "" on a timeline's row.
	overlay string
	members []timeline.Timeline
	columns pickerColumns
}

// FilterValue is what typing after / matches: a timeline's name and title, or an overlay's name
// and its timelines' names.
func (i pickerItem) FilterValue() string {
	if i.overlay == "" {
		return i.timeline.Name + " " + i.timeline.Title
	}

	names := []string{i.overlay}
	for _, t := range i.members {
		names = append(names, t.Name)
	}
	return strings.Join(names, " ")
}

// markGlyph marks a timeline that v views with the others marked.
const markGlyph = "◆"

// pickerDelegate draws each row on two lines, in aligned columns: its mark, marker, name and title,
// then, two cells in from the name, its event count, last event and refs.
type pickerDelegate struct {
	widths   pickerWidths
	selected lipgloss.Style
	// marked holds the ids of the timelines marked.
	marked map[string]bool
}

func (d pickerDelegate) Height() int { return 2 }

func (d pickerDelegate) Spacing() int { return 1 }

func (d pickerDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (d pickerDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	it, ok := item.(pickerItem)
	if !ok {
		return
	}

	c := it.columns
	name := pad(c.name, d.widths.name)
	details := pad(c.events, d.widths.events) + "  " + pad(c.last, d.widths.last) + "  " + c.refs
	fit := func(line string) string { return ansi.Truncate(line, m.Width(), "…") }
	mark := " "
	if it.overlay == "" && d.marked[it.timeline.ID] {
		mark = markGlyph
	}
	prefix := mark + " " + c.marker + " "
	row := prefix + name + "  " + c.title
	bottom := fit(indent + strings.Repeat(" ", lipgloss.Width(prefix)+2) + details)
	if index == m.Index() {
		band := func(line string) string { return d.selected.Render(pad(fit(line), m.Width())) }
		_, _ = io.WriteString(w, band("› "+row)+"\n"+band(bottom))
		return
	}

	top := fit(indent + row)
	_, _ = io.WriteString(w, top+"\n"+bottom)
}

// listStyles are the list's styles: words in the default foreground.
func listStyles() list.Styles {
	plain := lipgloss.NewStyle()
	return list.Styles{
		TitleBar:                    plain,
		Title:                       plain,
		Spinner:                     plain,
		DefaultFilterCharacterMatch: plain.Underline(true),
		NoItems:                     plain,
		HelpStyle:                   plain.PaddingTop(1),
		DividerDot:                  plain.SetString(" • "),
	}
}

// helpStyles are the help line's styles, all in the default foreground.
func helpStyles() help.Styles {
	plain := lipgloss.NewStyle()
	return help.Styles{
		Ellipsis:       plain,
		ShortKey:       plain,
		ShortDesc:      plain,
		ShortSeparator: plain,
		FullKey:        plain,
		FullDesc:       plain,
		FullSeparator:  plain,
	}
}

// promptStyles styles the picker's filter and the viewer's prompts: the prompt in the default
// foreground, a placeholder or suggestion in italic, and the cursor in reverse video of the default
// colours, which every theme shows.
func promptStyles() textinput.Styles {
	italic := lipgloss.NewStyle().Italic(true)
	state := textinput.StyleState{Placeholder: italic, Suggestion: italic}

	return textinput.Styles{
		Focused: state,
		Blurred: state,
		Cursor:  textinput.CursorStyle{Color: lipgloss.NoColor{}, Shape: tea.CursorBlock, Blink: true},
	}
}

// eventTime lays out e's reading in loc; a space stands in for ~ so times align.
func eventTime(e timeline.Event, loc *time.Location) string {
	r := timetext.Read(e, loc)
	text := " "
	if r.Approximate {
		text = "~"
	}
	text += partTime(r.Start, r.Day)
	if r.End != nil {
		text += "–" + partTime(*r.End, r.Start.Date)
	}

	if r.Start.OwnOffset {
		return text + " " + r.Start.Offset
	}

	return text + " " + r.Start.Abbreviation
}

// partTime is p's clock, dashes for a day, after its date when that is not after.
func partTime(p timetext.Part, after string) string {
	text := cmp.Or(p.Clock, "--:--")
	if p.Date != after {
		return date(p.Date).Format("Jan 02 ") + text
	}

	return text
}
