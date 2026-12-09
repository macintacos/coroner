package viewer

import (
	"strconv"

	"charm.land/bubbles/v2/key"
)

type keyMap struct {
	up, down, pageUp, pageDown, top, bottom key.Binding
	halfPageUp, halfPageDown                key.Binding
	nextGap, previousGap, nextDay           key.Binding
	previousDay, fold                       key.Binding
	detailDown, detailUp                    key.Binding
	source, tag, contains, jump             key.Binding
	search, nextMatch, previousMatch, clear key.Binding
	clearFilters, solo, all                 key.Binding
	link, back, open, accept                key.Binding
	strip                                   key.Binding
	overview                                key.Binding
	refresh, help, submit, cancel, quit     key.Binding
	interrupt                               key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		up:            key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		down:          key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		pageUp:        key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup", "page up")),
		pageDown:      key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgdn", "page down")),
		top:           key.NewBinding(key.WithKeys("home", "g"), key.WithHelp("g/home", "first")),
		bottom:        key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("G/end", "last")),
		halfPageUp:    key.NewBinding(key.WithKeys("ctrl+u"), key.WithHelp("ctrl+u", "half page up")),
		halfPageDown:  key.NewBinding(key.WithKeys("ctrl+d"), key.WithHelp("ctrl+d", "half page down")),
		nextGap:       key.NewBinding(key.WithKeys("]"), key.WithHelp("]", "next loud gap")),
		previousGap:   key.NewBinding(key.WithKeys("["), key.WithHelp("[", "previous loud gap")),
		nextDay:       key.NewBinding(key.WithKeys("}"), key.WithHelp("}", "next day")),
		previousDay:   key.NewBinding(key.WithKeys("{"), key.WithHelp("{", "previous day")),
		fold:          key.NewBinding(key.WithKeys("="), key.WithHelp("=", "unfold")),
		detailDown:    key.NewBinding(key.WithKeys("J"), key.WithHelp("J", "detail down")),
		detailUp:      key.NewBinding(key.WithKeys("K"), key.WithHelp("K", "detail up")),
		source:        key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "source")),
		tag:           key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "tag")),
		contains:      key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "text")),
		jump:          key.NewBinding(key.WithKeys("@"), key.WithHelp("@", "jump")),
		search:        key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
		nextMatch:     key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "next match")),
		previousMatch: key.NewBinding(key.WithKeys("N"), key.WithHelp("N", "previous match")),
		clear:         key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear")),
		clearFilters:  key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "clear filters")),
		solo:          key.NewBinding(key.WithHelp("", "solo")),
		all:           key.NewBinding(key.WithKeys("0"), key.WithHelp("0", "all")),
		link:          key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "link")),
		back:          key.NewBinding(key.WithKeys("backspace"), key.WithHelp("bksp", "back")),
		open:          key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open")),
		accept:        key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "accept")),
		strip:         key.NewBinding(key.WithKeys("b"), key.WithHelp("b", "strip")),
		overview:      key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "overview")),
		refresh:       key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		help:          key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "keys")),
		submit:        key.NewBinding(key.WithKeys("enter")),
		cancel:        key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close")),
		quit:          key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit")),
		interrupt:     key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "interrupt")),
	}
}

// ShortHelp names the three filters in one hint, which no key press is matched against.
func (k keyMap) ShortHelp() []key.Binding { return k.bar(k.search) }

// SearchHelp is ShortHelp while a search is open, with n and N in place of /.
func (k keyMap) SearchHelp() []key.Binding {
	return k.bar(key.NewBinding(key.WithKeys("n", "N"), key.WithHelp("n/N", "match")))
}

// PromptHelp is the key bar while p is open: enter with what p does, and esc.
func (k keyMap) PromptHelp(p prompt) []key.Binding {
	submit := k.submit
	submit.SetHelp("enter", p.action())
	return []key.Binding{submit, k.cancel}
}

// KeysHelp is the key bar under the key list.
func (k keyMap) KeysHelp() []key.Binding { return []key.Binding{k.cancel, k.quit} }

// OverviewHelp is the key bar under the overview.
func (k keyMap) OverviewHelp() []key.Binding {
	scroll := key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑/↓", "scroll"))
	return []key.Binding{scroll, k.cancel, k.quit}
}

// bar is the key bar, with searchHint as its search hint. numbered, called from show, enables 1–n
// and 0 only with several timelines open; modeKeys enables one of l and backspace, 0 only while a
// timeline is hidden, = only when folding changes the rows, and J/K only while the pane's lines do
// not fit; keyBar drops i first where the bar does not fit.
func (k keyMap) bar(searchHint key.Binding) []key.Binding {
	filters := key.NewBinding(key.WithKeys("s", "t", "f"), key.WithHelp("s/t/f", "filter"))
	return []key.Binding{k.detail(), k.solo, k.all, k.fold, filters, searchHint, k.jump, k.link, k.back, k.overview, k.help, k.quit}
}

// detail is J and K as one hint, on while J is.
func (k keyMap) detail() key.Binding {
	b := key.NewBinding(key.WithKeys("J", "K"), key.WithHelp("J/K", "detail"))
	b.SetEnabled(k.detailDown.Enabled())
	return b
}

// numbered is k with the timeline keys taking 1 to n, and on only when n > 1.
func (k keyMap) numbered(n int) keyMap {
	digits := make([]string, n)
	for i := range n {
		digits[i] = strconv.Itoa(i + 1)
	}
	k.solo.SetKeys(digits...)
	k.solo.SetHelp("1–"+strconv.Itoa(n), k.solo.Help().Desc)
	k.solo.SetEnabled(n > 1)
	k.all.SetEnabled(n > 1)

	return k
}

// FullHelp spells out the descriptions ShortHelp keeps to one word so the line fits 80 columns.
// Its three columns, moving, acting, then filters and global keys, each stay at most 14 rows so
// the key list fits 80×20.
func (k keyMap) FullHelp() [][]key.Binding {
	source, tag, contains, jump := k.source, k.tag, k.contains, k.jump
	source.SetHelp(source.Help().Key, "filter by source")
	tag.SetHelp(tag.Help().Key, "filter by tag")
	contains.SetHelp(contains.Help().Key, "filter by text")
	jump.SetHelp(jump.Help().Key, "jump to time")
	link, back, open := k.link, k.back, k.open
	link.SetHelp(link.Help().Key, "follow link")
	back.SetHelp(back.Help().Key, "go back")
	open.SetHelp(open.Help().Key, "open attachment")
	fold := k.fold
	fold.SetHelp(fold.Help().Key, "fold copies")
	solo, all := k.solo, k.all
	solo.SetHelp(solo.Help().Key, "show one timeline")
	all.SetHelp(all.Help().Key, "show every timeline")
	detail := k.detail()
	detail.SetHelp(detail.Help().Key, "scroll detail")
	detail.SetEnabled(true)

	return [][]key.Binding{
		{k.up, k.down, k.pageUp, k.pageDown, k.halfPageUp, k.halfPageDown, k.top, k.bottom, k.previousGap, k.nextGap, k.previousDay, k.nextDay},
		{detail, fold, k.overview, jump, k.search, k.nextMatch, k.previousMatch, k.clear, link, back, open, k.strip, k.refresh},
		{source, tag, contains, solo, all, k.clearFilters, k.accept, k.help, k.quit, k.interrupt},
	}
}
