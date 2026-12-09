package viewer

import (
	"reflect"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/macintacos/coroner/internal/timeline"
)

// Styles returns the styles newStyles and the list, help and prompt style builders set, keyed by
// where each is set, and how many fields styles has, so a spec can tell when Styles misses one.
func Styles() (map[string]lipgloss.Style, int) {
	s := newStyles()
	all := map[string]lipgloss.Style{
		"gap": s.gap, "evidence": s.evidence, "comment": s.comment,
		"plain.words": s.plain.words, "plain.chip": s.plain.chip, "plain.match": s.plain.match,
		"cursor.words": s.cursor.words, "cursor.chip": s.cursor.chip, "cursor.match": s.cursor.match,
	}
	for i, t := range s.timelineStyles {
		all["timelineStyles["+strconv.Itoa(i)+"]"] = t
	}
	addStyles(all, "list.Styles", reflect.ValueOf(listStyles()))
	addStyles(all, "help.Styles", reflect.ValueOf(helpStyles()))
	addStyles(all, "textinput.Styles", reflect.ValueOf(promptStyles()))

	return all, reflect.TypeFor[styles]().NumField()
}

// addStyles adds v to all under path when it is a lipgloss.Style, or else each style among its
// exported fields, nested structs included.
func addStyles(all map[string]lipgloss.Style, path string, v reflect.Value) {
	if s, ok := reflect.TypeAssert[lipgloss.Style](v); ok {
		all[path] = s
		return
	}
	if v.Kind() != reflect.Struct {
		return
	}
	for i := range v.NumField() {
		if f := v.Type().Field(i); f.IsExported() {
			addStyles(all, path+"."+f.Name, v.Field(i))
		}
	}
}

// PickerColumns is pickerColumns with its fields exported, for specs to compare.
type PickerColumns struct {
	Marker, Name, Events, Last, Title, Refs string
}

func PickerFields(row TimelineRow, loc *time.Location) PickerColumns {
	c := pickerFields(row, loc)
	return PickerColumns{Marker: c.marker, Name: c.name, Events: c.events, Last: c.last, Title: c.title, Refs: c.refs}
}

// OnTerminal is onTerminal, for specs to build the viewer Run shows on term.
func OnTerminal(term Terminal, m Model) Model {
	return onTerminal(term, m)
}

// ColorProfile is colorProfile, for specs to check the profile Run pins.
func ColorProfile(term Terminal) colorprofile.Profile {
	return colorProfile(term)
}

// ShortNames is shortNames, for specs to pin the rule on names alone.
func ShortNames(names []string) []string {
	return shortNames(names)
}

// Fold is the rows the list shows for s, folded, for specs and the benchmark to read.
func Fold(s Snapshot) []timeline.Event {
	timelineIndex := make(map[string]int, len(s.Timelines))
	for i, t := range s.Timelines {
		timelineIndex[t.ID] = i
	}
	return findCopies(s.allEvents(), s.Links, timelineIndex).fold(s.Events).rows
}

// StripOf is the strip m holds, for specs to tell a rebuilt one from a kept one.
func StripOf(m Model) any { return m.strip }

// DetailsOf is the detail cache m holds, for specs to tell a rebuilt one from a kept one.
func DetailsOf(m tea.Model) any {
	v, ok := m.(Model)
	if !ok {
		panic("DetailsOf takes the viewer's Model")
	}

	return v.details
}

// DetailLines are the wrapped lines m's detail cache holds for id, or nil when it holds none.
func DetailLines(m Model, id string) []string {
	if m.details == nil {
		return nil
	}

	return m.details.lines[id]
}

// DetailCacheLen is how many events and annotations m's detail cache holds lines for.
func DetailCacheLen(m Model) int { return len(m.details.lines) }

// PaneBesideWidth is the narrowest window that puts the pane beside the list.
const PaneBesideWidth = paneBesideWidth

// Split is split with its fields exported, for specs to compare.
type Split struct {
	Beside              bool
	ListWidth, ListRows int
	PaneWidth, PaneRows int
}

// SplitFor is splitFor, for specs to pin the layout on sizes alone.
func SplitFor(width, region int) Split {
	s := splitFor(width, region)
	return Split{Beside: s.beside, ListWidth: s.listWidth, ListRows: s.listRows, PaneWidth: s.paneWidth, PaneRows: s.paneRows}
}

// PaneEdge is paneEdge, for specs to pin its packing.
func PaneEdge(corner string, pieces []string, more bool, width int, end string) string {
	return paneEdge(corner, pieces, more, width, end)
}

// ImageMsg is the message a read of an image attachment gives.
type ImageMsg = imageMsg

// Meant is meant, for specs to pin the rule on names alone.
func Meant(names []string, typed string) string {
	return meant(names, typed)
}

// Observe is what each check finds, from the first, when the watched file has each of sizes in
// turn: "unchanged", "settling" or "settled".
func Observe(sizes ...int64) []string {
	names := map[change]string{unchanged: "unchanged", settling: "settling", settled: "settled"}
	var w watch
	var found []string
	for _, size := range sizes {
		var c change
		w, c = w.observe([]fileState{{size: size, exists: true}})
		found = append(found, names[c])
	}

	return found
}

// Watched is m after a reload of the watched files lands, having read snapshot or failed with err.
func Watched(m tea.Model, snapshot Snapshot, err error) tea.Model {
	v, ok := m.(Model)
	if !ok {
		panic("Watched takes the viewer's Model")
	}

	next, _ := v.loaded(loadedMsg{snapshot: snapshot, match: v.pending, err: err, seq: v.seq, cause: watchedLoad})
	return next
}

// FileName is fileName, for specs to pin the rule on names alone.
func FileName(filename string) string { return fileName(filename) }

// Openable is openable, for specs to pin the allowlist on names and types alone.
func Openable(name, mediaType string) bool { return openable(name, mediaType) }
