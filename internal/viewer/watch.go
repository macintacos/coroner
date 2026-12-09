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
	// watchEvery is used when Options.WatchEvery is zero.
	watchEvery = 2 * time.Second
	// settleChecks is how many quick checks, every/settleChecks apart, a change gets to settle.
	settleChecks = 4
)

// fileState is one watched file at one check; the zero value is a file Stat could not describe.
type fileState struct {
	size    int64
	modTime time.Time
	exists  bool
}

// watch is what the viewer knows of the watched files.
type watch struct {
	shown    []fileState // the files when the snapshot shown was read, or at the first check; empty until then
	seen     []fileState // the files at the last check
	settling int         // quick checks since the files were first seen to differ from shown
}

// tickMsg is from tea.Tick: time to check.
type tickMsg struct{}

// checkedMsg is what a check found.
type checkedMsg struct{ files []fileState }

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
		// A read-only open leaves an empty -wal where a writer's close deleted it, and an empty
		// -wal holds no commit, so it counts as missing.
		if err == nil && info.Size() > 0 {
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

// change is what a check found the watched files did since the snapshot shown was read.
type change int

const (
	// unchanged is files as they were when the snapshot shown was read, or the first check.
	unchanged change = iota
	// settling is a change still given quick checks to stop changing.
	settling
	// settled is a change ready to reload.
	settled
)

// observe records files, found by a check, and says what they did: a change settles once a quick
// check finds the files as the one before did, or once settleChecks quick checks have passed.
func (w watch) observe(files []fileState) (watch, change) {
	previous := w.seen
	w.seen = files

	switch {
	case len(w.shown) == 0:
		w.shown = files
		return w, unchanged
	case sameFiles(files, w.shown):
		w.settling = 0
		return w, unchanged
	case w.settling == 0 || (!sameFiles(files, previous) && w.settling < settleChecks):
		w.settling++
		return w, settling
	}

	return w, settled
}

// behind is whether the last check found files the snapshot shown was not read from.
func (w watch) behind() bool {
	return len(w.shown) > 0 && !sameFiles(w.seen, w.shown)
}

// reading starts a reload, ending any settling.
func (w watch) reading() watch {
	w.settling = 0
	return w
}

// showing records files as those the snapshot shown was read from.
func (w watch) showing(files []fileState) watch {
	w.shown = files
	return w
}

// checked decides what a check's files call for: a reload once a change has settled, and when to
// check next.
func (m Model) checked(msg checkedMsg) (Model, tea.Cmd) {
	var found change
	m.watch, found = m.watch.observe(msg.files)
	every := cmp.Or(m.opts.WatchEvery, watchEvery)

	switch {
	case found == unchanged:
		return m, tick(every)
	case found == settling || m.loading:
		return m, tick(every / settleChecks)
	case m.prompt != noPrompt:
		return m, tick(every)
	}

	m, load := m.reload()
	return m, tea.Batch(load, tick(every))
}

// catchUp reloads, once a prompt closes, a change the prompt held back.
func (m Model) catchUp() (Model, tea.Cmd) {
	if !m.watch.behind() || m.loading {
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
