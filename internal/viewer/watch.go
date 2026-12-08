package viewer

import (
	"cmp"
	"fmt"
	"io/fs"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	watchEvery   = 2 * time.Second // used when Options.WatchEvery is zero
	settleChecks = 4               // quick checks, every/settleChecks apart, a change gets to settle
)

// fileState is one watched file at one check; the zero value is a file Stat could not describe.
type fileState struct {
	size    int64
	modTime time.Time
	exists  bool
}

// watch is what the viewer knows of the watched files.
type watch struct {
	shown    []fileState // the files just before the snapshot shown was read; nil until the first check
	seen     []fileState // the files at the last check
	settling int         // quick checks since the files were first seen to differ from shown
}

type (
	tickMsg    struct{}                    // from tea.Tick: time to check
	checkedMsg struct{ files []fileState } // what a check found
)

// check is the command describing the watched files, nil when the viewer watches nothing.
func (m Model) check() tea.Cmd {
	stat, paths := m.opts.Stat, m.opts.Watch
	if stat == nil || len(paths) == 0 {
		return nil
	}

	return func() tea.Msg { return checkedMsg{files: statFiles(stat, paths)} }
}

// statFiles describes each of paths through stat; nil when stat is nil or there are no paths.
func statFiles(stat func(string) (fs.FileInfo, error), paths []string) []fileState {
	if stat == nil || len(paths) == 0 {
		return nil
	}

	files := make([]fileState, len(paths))
	for i, path := range paths {
		info, err := stat(path)
		if err == nil {
			files[i] = fileState{size: info.Size(), modTime: info.ModTime(), exists: true}
		}
	}

	return files
}

func sameFiles(a, b []fileState) bool {
	return slices.EqualFunc(a, b, func(x, y fileState) bool {
		return x.size == y.size && x.exists == y.exists && x.modTime.Equal(y.modTime)
	})
}

func tick(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return tickMsg{} })
}

// checked decides what a check's files call for: a reload once a change has settled, and when to
// check next.
func (m Model) checked(msg checkedMsg) (Model, tea.Cmd) {
	previous := m.watch.seen
	m.watch.seen = msg.files
	every := cmp.Or(m.opts.WatchEvery, watchEvery)
	later, quick := tick(every), tick(every/settleChecks)

	switch {
	case m.watch.shown == nil:
		m.watch.shown = msg.files
		return m, later
	case sameFiles(msg.files, m.watch.shown):
		m.watch.settling = 0
		return m, later
	case m.watch.settling == 0 || (!sameFiles(msg.files, previous) && m.watch.settling < settleChecks):
		m.watch.settling++
		return m, quick
	case m.loading:
		return m, quick
	case m.prompt != noPrompt:
		return m, later
	}

	m, load := m.reload()
	return m, tea.Batch(load, later)
}

// catchUp reloads, once a prompt closes, a change the prompt held back.
func (m Model) catchUp() (Model, tea.Cmd) {
	if m.watch.shown == nil || m.loading || sameFiles(m.watch.seen, m.watch.shown) {
		return m, nil
	}

	return m.reload()
}

// arrivals counts the events reloads brought: total, and how many of them the filter keeps.
type arrivals struct {
	total, shown int
}

// countArrivals counts the events after has that before lacks.
func countArrivals(before, after Snapshot) arrivals {
	known := map[string]bool{}
	for _, e := range before.allEvents() {
		known[e.ID] = true
	}

	var a arrivals
	for _, e := range after.allEvents() {
		if !known[e.ID] {
			a.total++
		}
	}
	for _, e := range after.Events {
		if !known[e.ID] {
			a.shown++
		}
	}

	return a
}

func (a arrivals) String() string {
	text := fmt.Sprintf("%d new events", a.total)
	if a.total == 1 {
		text = "1 new event"
	}
	if hidden := a.total - a.shown; hidden > 0 {
		text += fmt.Sprintf(" · %d hidden by the filter", hidden)
	}

	return text
}
