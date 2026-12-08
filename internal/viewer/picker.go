package viewer

import (
	"cmp"
	"context"
	"fmt"
	"io"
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
	// Notice is shown above the rows; "" shows none.
	Notice string
	// Location is the zone last event times show in.
	Location *time.Location
}

// Pick shows the picker on term until enter, which returns the timeline under the cursor, q, or
// esc when no filter is applied, which return ok false, Ctrl-C, which returns ErrInterrupted, or
// the end of ctx.
func Pick(ctx context.Context, term Terminal, opts PickOptions) (timeline.Timeline, bool, error) {
	final, err := program(ctx, term, NewPicker(opts))
	if err != nil {
		return timeline.Timeline{}, false, err
	}

	p, _ := final.(Picker)
	t, ok := p.Picked()
	return t, ok, nil
}

// Picker is the timeline picker's state; build it with NewPicker.
type Picker struct {
	list           list.Model
	notice         string
	picked         *timeline.Timeline
	interrupt, use key.Binding
}

// NewPicker returns the picker listing opts.Rows with the cursor on the current timeline, sized
// for an 80 by 24 terminal until the first window size arrives.
func NewPicker(opts PickOptions) Picker {
	items := make([]list.Item, 0, len(opts.Rows))
	columns := make([]pickerColumns, 0, len(opts.Rows))
	for _, row := range opts.Rows {
		c := pickerFields(row, opts.Location)
		items = append(items, pickerItem{timeline: row.Timeline, columns: c})
		columns = append(columns, c)
	}

	l := list.New(items, pickerDelegate{widths: measureColumns(columns), selected: newStyles().selected}, 0, 0)
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetShowPagination(false)
	l.Styles = listStyles()
	l.Help.Styles = helpStyles()
	l.FilterInput.SetStyles(promptStyles())
	// bubbles v2.2.1's default Quit is bound to v.
	l.KeyMap.Quit = key.NewBinding(key.WithKeys("q", "esc"), key.WithHelp("q", "quit"))
	use := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "use"))
	l.AdditionalShortHelpKeys = func() []key.Binding { return []key.Binding{use} }
	l.AdditionalFullHelpKeys = l.AdditionalShortHelpKeys
	if i := slices.IndexFunc(opts.Rows, func(r TimelineRow) bool { return r.Current }); i >= 0 {
		l.Select(i)
	}

	return Picker{list: l, notice: opts.Notice, interrupt: newKeyMap().interrupt, use: use}.resize(80, 24)
}

// Picked returns the timeline enter picked, and false when none was.
func (p Picker) Picked() (timeline.Timeline, bool) {
	if p.picked == nil {
		return timeline.Timeline{}, false
	}

	return *p.picked, true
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
		switch {
		// Before the list, whose ForceQuit quits rather than interrupts.
		case key.Matches(msg, p.interrupt):
			return p, tea.Interrupt
		case key.Matches(msg, p.use) && p.list.FilterState() != list.Filtering:
			if item, ok := p.list.SelectedItem().(pickerItem); ok {
				p.picked = &item.timeline
				return p, tea.Quit
			}
		}
	}

	var cmd tea.Cmd
	p.list, cmd = p.list.Update(msg)
	return p, cmd
}

// View draws the notice, the header, the status line, then the list.
func (p Picker) View() tea.View {
	content := indent + "Timelines\n" + p.statusView() + "\n" + p.list.View()
	if notice := p.noticeView(); notice != "" {
		content = notice + "\n" + content
	}

	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

func (p Picker) resize(width, height int) Picker {
	p.list.SetWidth(width)
	height -= pickerHeaderHeight
	if notice := p.noticeView(); notice != "" {
		height -= lipgloss.Height(notice)
	}
	p.list.SetHeight(max(height, 1))
	return p
}

// pickerHeaderHeight is the lines View draws above the list: the header and the status line.
const pickerHeaderHeight = 2

// statusView is the status line: the cursor's position among the rows shown, and the filter they
// match, cut to the window.
func (p Picker) statusView() string {
	shown := len(p.list.VisibleItems())
	filter := p.list.FilterValue()
	status := fmt.Sprintf("%d of %d", p.list.Index()+1, shown)
	switch {
	case p.list.FilterState() == list.Unfiltered:
	case shown == 0:
		status = "nothing matches “" + oneLine(filter) + "”"
	default:
		status += " matching “" + oneLine(filter) + "”"
	}

	return ansi.Truncate(indent+status, p.list.Width(), "…")
}

// noticeView is the notice, wrapped to the window; "" when there is none.
func (p Picker) noticeView() string {
	if p.notice == "" {
		return ""
	}

	return lipgloss.NewStyle().PaddingLeft(len(indent)).Width(p.list.Width()).Render(oneLine(p.notice))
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

// lastTime reads e as the picker's last event: its date alone at day precision, ~ first when
// approximate, else its date and time.
func lastTime(e timeline.Event, loc *time.Location) string {
	r := timetext.Read(e, loc)
	if e.Precision != timeline.PrecisionDay {
		return r.Day + " " + strings.TrimSpace(eventTime(e, loc))
	}
	if r.Approximate {
		return "~" + r.Day
	}

	return r.Day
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

type pickerItem struct {
	timeline timeline.Timeline
	columns  pickerColumns
}

// FilterValue is what typing after / matches: the name and title.
func (i pickerItem) FilterValue() string {
	return i.timeline.Name + " " + i.timeline.Title
}

// pickerDelegate draws each timeline on two lines, in aligned columns: its marker, name and title,
// then, under the name, its event count, last event and refs.
type pickerDelegate struct {
	widths   pickerWidths
	selected lipgloss.Style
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
	if index == m.Index() {
		top, bottom := fit("› "+c.marker+"  "+name+"  "+c.title), fit(indent+"     "+details)
		_, _ = io.WriteString(w, d.selected.Render(top)+"\n"+d.selected.Render(bottom))
		return
	}

	top, bottom := fit(indent+c.marker+"  "+name+"  "+c.title), fit(indent+"     "+details)
	_, _ = io.WriteString(w, top+"\n"+bottom)
}

// listStyles are the list's styles: words in the default foreground.
func listStyles() list.Styles {
	plain := lipgloss.NewStyle()
	return list.Styles{
		TitleBar:                    plain.PaddingLeft(len(indent)),
		Title:                       plain,
		Spinner:                     plain,
		DefaultFilterCharacterMatch: plain.Underline(true),
		NoItems:                     plain,
		HelpStyle:                   plain.Padding(1, 0, 0, len(indent)),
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
