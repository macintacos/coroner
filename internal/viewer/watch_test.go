package viewer_test

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/viewer"
)

// arriving is events with one more event, text, just after the first: each arrival is earlier
// than the one before it, so the newest shows right under the first event's row.
func arriving(events []timeline.Event, text string) []timeline.Event {
	arrived := 0
	for _, e := range events {
		if e.Seq >= 100 {
			arrived++
		}
	}
	e := timeline.Event{
		ID: fmt.Sprintf("0199a1b2-0000-7000-8000-1%011d", arrived), Seq: int64(100 + arrived),
		OccurredAt: events[0].OccurredAt.Add(time.Duration(100-arrived) * time.Second), Precision: timeline.PrecisionSecond,
		Text: text,
	}

	return slices.Insert(slices.Clone(events), 1, e)
}

// fakeFiles are files whose size and modification time a test sets, counting every stat.
type fakeFiles struct {
	mu    sync.Mutex
	fsys  fstest.MapFS
	stats int
}

func newFakeFiles(names ...string) *fakeFiles {
	f := &fakeFiles{fsys: fstest.MapFS{}}
	for _, name := range names {
		f.fsys[name] = &fstest.MapFile{ModTime: time.Now()}
	}
	return f
}

func (f *fakeFiles) stat(name string) (fs.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stats++
	return fs.Stat(f.fsys, name)
}

// write grows name, creating it when missing, and stamps it with the bubble's clock.
func (f *fakeFiles) write(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var data []byte
	if file, ok := f.fsys[name]; ok {
		data = slices.Clone(file.Data)
	}
	f.fsys[name] = &fstest.MapFile{Data: append(data, 'x'), ModTime: time.Now()}
}

// create makes name empty, stamped with the bubble's clock, unless it exists.
func (f *fakeFiles) create(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.fsys[name]; !ok {
		f.fsys[name] = &fstest.MapFile{ModTime: time.Now()}
	}
}

func (f *fakeFiles) remove(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.fsys, name)
}

func (f *fakeFiles) statCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stats
}

// gatedLoader answers with next, blocking while gate is open, and counts its loads.
type gatedLoader struct {
	mu    sync.Mutex
	next  viewer.Snapshot
	gate  chan struct{}
	loads loadCounts
}

// loadCounts are how many loads started, how many are in flight and the most ever in flight.
type loadCounts struct {
	calls, inFlight, most int
}

func (l *gatedLoader) load(viewer.Match) (viewer.Snapshot, error) {
	l.mu.Lock()
	l.loads.calls++
	l.loads.inFlight++
	l.loads.most = max(l.loads.most, l.loads.inFlight)
	gate := l.gate
	l.mu.Unlock()

	if gate != nil {
		<-gate
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.loads.inFlight--
	return l.next, nil
}

func (l *gatedLoader) counts() loadCounts {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.loads
}

// arrive adds an event, text, to what the loader answers with next.
func (l *gatedLoader) arrive(text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next.Events = arriving(l.next.Events, text)
}

// watchDriver runs the viewer as bubbletea would: each command in a goroutine, its message fed
// back. It must run inside a synctest bubble.
type watchDriver struct {
	model   tea.Model
	pending chan tea.Msg
	// done ends every command still waiting to deliver its message.
	done chan struct{}
}

func (d *watchDriver) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		select {
		case d.pending <- cmd():
		case <-d.done:
		}
	}()
}

func (d *watchDriver) update(msg tea.Msg) {
	var cmd tea.Cmd
	d.model, cmd = d.model.Update(msg)
	d.run(cmd)
}

// settle feeds the viewer the messages its commands produce, until only commands waiting on time
// or on a gate remain.
func (d *watchDriver) settle() {
	for {
		synctest.Wait()
		select {
		case msg := <-d.pending:
			d.handle(msg)
		default:
			return
		}
	}
}

func (d *watchDriver) handle(msg tea.Msg) {
	if msg == nil {
		return
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, cmd := range batch {
			d.run(cmd)
		}
		return
	}
	if cmds, ok := sequenced(msg); ok {
		go d.runInOrder(cmds)
		return
	}
	d.update(msg)
}

// runInOrder runs cmds one at a time, delivering each message before running the next.
func (d *watchDriver) runInOrder(cmds []tea.Cmd) {
	for _, cmd := range cmds {
		if cmd == nil {
			continue
		}
		select {
		case d.pending <- cmd():
		case <-d.done:
			return
		}
	}
}

// sequenced returns the commands of bubbletea's unexported sequence message.
func sequenced(msg tea.Msg) ([]tea.Cmd, bool) {
	v := reflect.ValueOf(msg)
	if v.Kind() != reflect.Slice || v.Type().Elem() != reflect.TypeFor[tea.Cmd]() {
		return nil, false
	}
	cmds := make([]tea.Cmd, v.Len())
	for i := range cmds {
		cmds[i], _ = reflect.TypeAssert[tea.Cmd](v.Index(i))
	}
	return cmds, true
}

func (d *watchDriver) press(keys ...string) {
	for _, k := range keys {
		d.update(keyPress(k))
		d.settle()
	}
}

// advance lets dur pass in steps, so each tick reaches the viewer when it fires.
func (d *watchDriver) advance(dur time.Duration) {
	const step = 50 * time.Millisecond
	for elapsed := time.Duration(0); elapsed < dur; elapsed += step {
		time.Sleep(step)
		d.settle()
	}
}

// quit ends every command still pending and lets every pending tick fire.
func (d *watchDriver) quit() {
	close(d.done)
	time.Sleep(time.Minute)
}

func (d *watchDriver) screen() string {
	var b bytes.Buffer
	w := &colorprofile.Writer{Forward: &b, Profile: colorprofile.NoTTY}
	_, _ = w.Write([]byte(d.model.View().Content))
	return b.String()
}

const watchedDB, watchedWAL = "coroner.db", "coroner.db-wal"

func watchOptions(t *testing.T, files *fakeFiles, loader *gatedLoader) viewer.Options {
	t.Helper()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	return viewer.Options{
		Snapshot: fixture(), Load: loader.load,
		Watch: []string{watchedDB, watchedWAL}, Stat: files.stat,
		Now: time.Now, Location: loc, ZoneLabel: "America/New_York",
	}
}

// watching opens opts at 80×20 and runs its Init.
func watching(opts viewer.Options) *watchDriver {
	d := &watchDriver{pending: make(chan tea.Msg), done: make(chan struct{})}
	m := viewer.New(opts)
	d.model = m
	d.update(tea.WindowSizeMsg{Width: 80, Height: 20})
	d.run(m.Init())
	d.settle()
	return d
}

func watchFixture() (*fakeFiles, *gatedLoader) {
	return newFakeFiles(watchedDB, watchedWAL), &gatedLoader{next: fixture()}
}

// inBubble runs test inside a synctest bubble.
func inBubble(test func(t *testing.T)) func(t *testing.T) {
	return func(t *testing.T) { synctest.Test(t, test) }
}

func TestViewerWatch(t *testing.T) {
	t.Run("idle", inBubble(testWatchIdle))
	t.Run("interval", inBubble(testWatchInterval))
	t.Run("arrives", inBubble(testWatchArrives))
	t.Run("burst", inBubble(testWatchBurst))
	t.Run("prompt", inBubble(testWatchPrompt))
	t.Run("prompt-lands", inBubble(testWatchPromptLands))
	t.Run("one-load", inBubble(testWatchOneLoad))
	t.Run("quit", inBubble(testWatchQuit))
	t.Run("empty-wal", inBubble(testWatchEmptyWAL))
	t.Run("solo", inBubble(testWatchSolo))
}

// testWatchSolo refreshes while one of two timelines shows alone.
func testWatchSolo(t *testing.T) {
	files := newFakeFiles(watchedDB, watchedWAL)
	all := overlay()
	failover := all.Timelines[0].ID
	loader := &gatedLoader{next: alone(all, failover)}
	opts := watchOptions(t, files, loader)
	opts.Snapshot = all
	var (
		mu   sync.Mutex
		last viewer.Match
	)
	opts.Load = func(m viewer.Match) (viewer.Snapshot, error) {
		mu.Lock()
		last = m
		mu.Unlock()
		return loader.load(m)
	}
	d := watching(opts)
	defer d.quit()
	d.press("1")

	loader.mu.Lock()
	loader.next.EventCounts = map[string]int{failover: 2, all.Timelines[1].ID: 7}
	loader.mu.Unlock()
	files.write(watchedWAL)
	d.advance(3 * time.Second)

	if calls := loader.counts().calls; calls != 2 {
		t.Errorf("loads = %d; want 2", calls)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(last.Timelines, []string{failover}) {
		t.Errorf("refresh loaded timelines %v; want [%s]", last.Timelines, failover)
	}
	expectShows(t, d.screen(), "▯checkout-latency-regression 7")
}

// testWatchEmptyWAL writes as SQLite does: the writer's close checkpoints and deletes the -wal,
// and the viewer's read-only open leaves an empty one behind.
func testWatchEmptyWAL(t *testing.T) {
	files, loader := newFakeFiles(watchedDB), &gatedLoader{next: fixture()}
	opts := watchOptions(t, files, loader)
	opts.Load = func(m viewer.Match) (viewer.Snapshot, error) {
		files.create(watchedWAL)
		return loader.load(m)
	}
	d := watching(opts)
	defer d.quit()

	files.write(watchedWAL)
	loader.arrive("Watching from the viewer")
	files.remove(watchedWAL)
	files.write(watchedDB)
	d.advance(10 * time.Second)

	if calls := loader.counts().calls; calls != 1 {
		t.Errorf("loads = %d; want 1", calls)
	}
	expectShows(t, d.screen(), "1 new event", "Watching from the viewer")
}

func testWatchIdle(t *testing.T) {
	files, loader := watchFixture()
	d := watching(watchOptions(t, files, loader))
	defer d.quit()

	d.advance(10 * time.Second)

	if calls := loader.counts().calls; calls != 0 {
		t.Errorf("loads = %d; want 0", calls)
	}
	if stats := files.statCount(); stats < 10 {
		t.Errorf("stats = %d; want at least 10", stats)
	}
}

func testWatchInterval(t *testing.T) {
	files, loader := watchFixture()
	opts := watchOptions(t, files, loader)
	opts.WatchEvery = 10 * time.Second
	d := watching(opts)
	defer d.quit()

	d.advance(9 * time.Second)
	if stats := files.statCount(); stats != 2 {
		t.Errorf("stats after 9s = %d; want 2", stats)
	}

	d.advance(2 * time.Second)
	if stats := files.statCount(); stats != 4 {
		t.Errorf("stats after 11s = %d; want 4", stats)
	}
}

func testWatchArrives(t *testing.T) {
	files, loader := watchFixture()
	d := watching(watchOptions(t, files, loader))
	defer d.quit()

	files.write(watchedWAL)
	loader.arrive("Watching from the viewer")
	d.advance(3 * time.Second)

	if calls := loader.counts().calls; calls != 1 {
		t.Errorf("loads = %d; want 1", calls)
	}
	expectShows(t, d.screen(), "1 new event", "Watching from the viewer")
}

func testWatchBurst(t *testing.T) {
	files, loader := watchFixture()
	d := watching(watchOptions(t, files, loader))
	defer d.quit()

	for i := range 50 {
		files.write([]string{watchedDB, watchedWAL}[i%2])
		loader.arrive(fmt.Sprintf("Arrival %d", i+1))
		d.advance(100 * time.Millisecond)
	}
	d.advance(5 * time.Second)

	if calls := loader.counts().calls; calls < 1 || calls > 4 {
		t.Errorf("loads = %d; want 1 to 4", calls)
	}
	expectShows(t, d.screen(), "Arrival 50", "50 new events")
}

func testWatchPrompt(t *testing.T) {
	files, loader := watchFixture()
	d := watching(watchOptions(t, files, loader))
	defer d.quit()

	d.press("@")
	files.write(watchedWAL)
	loader.arrive("Watching from the viewer")
	d.advance(5 * time.Second)

	if calls := loader.counts().calls; calls != 0 {
		t.Errorf("loads behind the prompt = %d; want 0", calls)
	}
	expectShows(t, d.screen(), "Jump to time:")

	d.press("esc")
	if calls := loader.counts().calls; calls != 1 {
		t.Errorf("loads once the prompt closes = %d; want 1", calls)
	}
	expectShows(t, d.screen(), "Watching from the viewer")
}

func testWatchPromptLands(t *testing.T) {
	files, loader := watchFixture()
	loader.gate = make(chan struct{})
	d := watching(watchOptions(t, files, loader))
	defer d.quit()

	files.write(watchedWAL)
	loader.arrive("Watching from the viewer")
	for range 100 {
		if loader.counts().inFlight > 0 {
			break
		}
		d.advance(50 * time.Millisecond)
	}
	d.press("@")
	before := d.screen()
	close(loader.gate)
	d.settle()

	if after := d.screen(); after != before {
		t.Errorf("the screen behind the prompt changed:\n%s\nwant:\n%s", after, before)
	}

	d.press("esc")
	if calls := loader.counts().calls; calls != 2 {
		t.Errorf("loads = %d; want 2", calls)
	}
	expectShows(t, d.screen(), "Watching from the viewer")
}

func testWatchOneLoad(t *testing.T) {
	files, loader := watchFixture()
	loader.gate = make(chan struct{})
	d := watching(watchOptions(t, files, loader))
	defer d.quit()

	d.press("r")
	files.write(watchedWAL)
	d.advance(5 * time.Second)
	d.press("r")
	if calls := loader.counts().calls; calls != 1 {
		t.Errorf("loads while one is in flight = %d; want 1", calls)
	}

	close(loader.gate)
	d.advance(5 * time.Second)
	if most := loader.counts().most; most != 1 {
		t.Errorf("most loads in flight = %d; want 1", most)
	}
}

func testWatchQuit(t *testing.T) {
	files, loader := watchFixture()
	opts := watchOptions(t, files, loader)
	in, typed := io.Pipe()
	defer func() { _ = typed.Close() }()
	go func() {
		time.Sleep(5 * time.Second)
		_, _ = typed.Write([]byte("q"))
	}()

	err := viewer.Run(t.Context(), viewer.Terminal{In: in, Out: io.Discard}, opts)
	if err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}

	stats := files.statCount()
	time.Sleep(10 * 2 * time.Second)
	if after := files.statCount(); after != stats {
		t.Errorf("stats after quitting = %d; want %d", after, stats)
	}
}

func expectShows(t *testing.T, shown string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(shown, text) {
			t.Errorf("the screen lacks %q:\n%s", text, shown)
		}
	}
}
