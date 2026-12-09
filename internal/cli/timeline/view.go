package timeline

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/macintacos/coroner/internal/cli/clikit"
	"github.com/macintacos/coroner/internal/graphics"
	"github.com/macintacos/coroner/internal/store"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/viewer"
)

func newTimelineViewCommand(ctx context.Context, app clikit.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "view [<name|id>]",
		Short: "Show a timeline and its events",
		Long: "Show a timeline and its events in the order they happened. Without a name, id, -t or\n" +
			"--overlay, show the timeline CORONER_TIMELINE or 'coroner timeline use' selects.\n\n" +
			"On a terminal it opens an interactive viewer, where ? lists the keys and q quits.\n" +
			"The detail pane beside or under the list shows the cursor's event and its attachments:\n" +
			"images inline in kitty, Ghostty and iTerm2 3.7 or later, outside a multiplexer such as tmux\n" +
			"and with color on, and elsewhere a placeholder naming each file, which\n" +
			"'coroner attachment export' copies out.\n" +
			"Pressing o opens the cursor event's attachment in the system's default app when it is one of\n" +
			"PNG, JPEG, GIF and WebP images, plain text, JSON, PDFs and logs, and the viewer runs on the\n" +
			"machine's own screen; otherwise it shows the 'coroner attachment export' command that saves\n" +
			"it.\n" +
			"--format text, piping the output, --no-input or CORONER_NO_INPUT prints plain text instead:\n" +
			"a summary, then the events, each with the gap since the event before it. --source, --tag and\n" +
			"--contains keep the events 'coroner event list' keeps with the same flags; --json prints the\n" +
			"timeline object alone.\n\n" +
			"Repeat -t to view several timelines as one chronology: their events merge by occurred at, then\n" +
			"timeline id, then seq. --overlay <name> views the timelines an overlay saved with\n" +
			"'coroner overlay create' holds, in place of -t, and takes neither -t nor a name beside it.\n" +
			"The viewer names each event's timeline by its short name, after a bar in that\n" +
			"timeline's color: the name without the longest prefix ending at a '-' that it shares with\n" +
			"another timeline in the view. Plain text prints each timeline's summary and starts each\n" +
			"event's row with its timeline's full name. --json prints one timeline object, so it takes\n" +
			"one timeline.",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: clikit.CompleteTimelineArg(ctx, app),
		Annotations: map[string]string{
			clikit.FormatsAnnotation: "text,json", clikit.TimelinesAnnotation: "several,positional", clikit.OneTimelineFormatsAnnotation: "json",
		},
		Example: "  $ coroner timeline view mongo-outage-2026-09-11\n" +
			"  $ coroner timeline view --tag election --source mongod\n" +
			"  $ coroner timeline view -t mongo-failover -t checkout-latency\n" +
			"  $ coroner timeline view --overlay checkout-incident\n" +
			"  $ coroner timeline view --json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return viewTimelines(ctx, cmd, app)
		},
	}

	clikit.AddTimelineFlag(cmd.Flags())
	cmd.Flags().Lookup("timeline").Usage = "Timeline `name|id` to view; repeat to view several as one chronology"
	clikit.AddOverlayFlag(cmd.Flags())
	clikit.AddEventMatchFlags(cmd.Flags())

	return cmd
}

func viewTimelines(ctx context.Context, cmd *cobra.Command, app clikit.App) error {
	filter, err := clikit.ReadEventMatch(cmd.Flags())
	if err != nil {
		return err
	}
	inv, z, err := clikit.ReadInvocationInZone(cmd, app)
	if err != nil {
		return err
	}
	o, cfg := inv.Out, inv.Cfg

	var snapshot viewer.Snapshot
	err = clikit.WithStorePath(ctx, app, cfg.DBPath, func(s *store.Store) error {
		timelines, err := clikit.SelectAll(ctx, app.Logger(), s, inv.Timelines, app.LookupEnv, o.Format)
		switch {
		case err != nil:
			return err
		case o.Format == clikit.FormatJSON:
			clikit.LogRead(app.Logger(), clikit.CountOf("timelines", 1))
			return o.JSON(clikit.NewTimelineJSON(timelines[0]))
		}

		snapshot, err = readSnapshot(ctx, s, timelines, filter)
		if err != nil {
			return err
		}
		clikit.LogRead(app.Logger(), snapshot.Counts(), slog.Any("filter", clikit.FilterValue(filter)))
		return nil
	})
	switch {
	case err != nil || o.Format == clikit.FormatJSON:
		return err
	case !inv.Interactive():
		return writeTimelineView(o, z, snapshot)
	}

	return openViewer(ctx, app, inv, z, snapshot, viewer.Match{Sources: filter.Sources, Tags: filter.Tags, Contains: filter.Contains})
}

// openViewer shows snapshot, read under match, in the viewer on app's terminal, with times in z.
func openViewer(ctx context.Context, app clikit.App, inv clikit.Invocation, z clikit.Zone, snapshot viewer.Snapshot, match viewer.Match) error {
	logger, flush := ViewerDiagnostics(app.Log, app.Err)
	term := viewer.Terminal{
		In: app.In, Out: app.Out, NoColor: !inv.OutColor, Graphics: graphics.Detect(app.LookupEnv), Env: terminalEnv(app.LookupEnv),
	}
	opts := viewer.Options{
		Snapshot:  snapshot,
		Match:     match,
		Icons:     inv.Cfg.Icons,
		Load:      Loader(ctx, OpenLoggingTo(app.OpenStoreReadOnly, logger), inv.Cfg.DBPath, clikit.TimelineIDs(snapshot.Timelines)),
		Read:      BlobReader(app.ReadFile, inv.Cfg.DBPath),
		Log:       logger,
		Location:  z.Loc,
		ZoneLabel: z.Label,
		Now:       app.Now,
		// Not -shm: every read writes it, the viewer's own included, so watching it reloads forever.
		Watch: []string{inv.Cfg.DBPath, store.WALPath(inv.Cfg.DBPath)},
		Stat:  app.Stat,
	}
	if inv.Timelines.Overlay != nil {
		opts.Overlay = *inv.Timelines.Overlay
	}

	remove := func() error { return nil }
	if program, ok := Opener(runtime.GOOS, app.LookupEnv); ok {
		opts.Open, remove = AttachmentOpener(ctx, app, program)
	}

	err := errors.Join(viewer.Run(ctx, term, opts), remove(), flush())
	if errors.Is(err, viewer.ErrInterrupted) {
		return &clikit.Error{Kind: clikit.KindInterrupted, Message: "interrupted", Err: err}
	}

	return err
}

// Loader returns the viewer's Load for the timelines with timelineIDs in the database at
// path. It lists the timelines of timelineIDs that match.Timelines names, in timelineIDs' order, or
// every one when it names none. Each call checks the match as event list's flags are checked,
// then opens the database with open, which must not create it, reads and closes it again; its
// errors carry their hints in their text.
func Loader(ctx context.Context, open StoreOpener, path string, timelineIDs []string) func(viewer.Match) (viewer.Snapshot, error) {
	return func(match viewer.Match) (viewer.Snapshot, error) {
		filter := store.EventFilter{
			Sources: clikit.AppendUnique(nil, match.Sources...), Tags: clikit.AppendUnique(nil, match.Tags...), Contains: match.Contains,
		}
		for _, id := range timelineIDs {
			if slices.Contains(match.Timelines, id) {
				filter.TimelineIDs = append(filter.TimelineIDs, id)
			}
		}
		err := clikit.CheckFilterSlugs(filter)
		if err != nil {
			return viewer.Snapshot{}, hinted(err)
		}

		var snapshot viewer.Snapshot
		err = clikit.WithStoreOpenedBy(ctx, open, path, func(s *store.Store) error {
			timelines, err := clikit.TimelinesByID(ctx, s, timelineIDs)
			if err != nil {
				return err
			}

			snapshot, err = readSnapshot(ctx, s, timelines, filter)
			return err
		})

		return snapshot, hinted(err)
	}
}

// StoreOpener opens the database at path, as App.OpenStoreReadOnly does.
type StoreOpener = func(ctx context.Context, path string, opts ...store.Option) (*store.Store, error)

// OpenLoggingTo returns open, handing the store logger after any options its caller gives, so
// logger wins.
func OpenLoggingTo(open StoreOpener, logger *slog.Logger) StoreOpener {
	return func(ctx context.Context, path string, opts ...store.Option) (*store.Store, error) {
		return open(ctx, path, append(slices.Clone(opts), store.WithLogger(logger))...)
	}
}

// ViewerDiagnostics returns a logger for what the viewer logs while it holds the screen,
// logging to log as it happens, and a flush that writes the stderr text it held to errOut once the
// viewer has closed. Without debug it holds no text.
func ViewerDiagnostics(log *clikit.DiagnosticLog, errOut io.Writer) (*slog.Logger, func() error) {
	logged := &lockedBuffer{}

	return log.Logger(logged), func() error {
		_, err := logged.WriteTo(errOut)
		return err
	}
}

// lockedBuffer is a buffer a flush can drain while commands still write to it: bubbletea does not
// wait for their goroutines when the viewer closes.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.b.Write(p)
}

func (l *lockedBuffer) WriteTo(w io.Writer) (int64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.b.WriteTo(w)
}

// BlobReader returns the viewer's Read for the database at path: it reads an attachment's blob.
func BlobReader(readFile func(string) ([]byte, error), path string) func(timeline.Attachment) ([]byte, error) {
	return func(a timeline.Attachment) ([]byte, error) {
		return readFile(store.BlobPath(path, a.SHA256))
	}
}

// terminalEnv is the part of the environment lookupEnv reads that bubbletea uses to drive the
// terminal: TERM, TERM_PROGRAM, SSH_TTY and WT_SESSION.
func terminalEnv(lookupEnv func(string) (string, bool)) []string {
	var env []string
	for _, key := range []string{"TERM", "TERM_PROGRAM", "SSH_TTY", "WT_SESSION"} {
		if value, ok := lookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}

	return env
}

// hintedError shows an *Error's message and hint as its text, for a screen that shows only
// Error().
type hintedError struct {
	err *clikit.Error
}

func (e hintedError) Error() string { return e.err.Message + ". " + e.err.Hint }

func (e hintedError) Unwrap() error { return e.err }

// hinted returns err with its *Error's hint in its text, when it has one.
func hinted(err error) error {
	typed, ok := errors.AsType[*clikit.Error](err)
	if !ok || typed.Hint == "" {
		return err
	}

	return hintedError{err: typed}
}

// readSnapshot reads the events that filter keeps of the timelines filter.TimelineIDs names, or of
// every one of timelines when it names none, merged in one order; when filter narrows them, every
// event of timelines too, which the viewer sizes its columns by; how many events filter's sources,
// tags and text keep in each of timelines; and every annotation, attachment, source, tag and
// link in them, a link to another timeline included. filter.TimelineIDs, when set, is a subset
// of timelines' ids, in their order.
func readSnapshot(ctx context.Context, s *store.Store, timelines []timeline.Timeline, filter store.EventFilter) (viewer.Snapshot, error) {
	opened := clikit.TimelineIDs(timelines)
	if len(filter.TimelineIDs) == 0 {
		filter.TimelineIDs = opened
	}
	countFilter := filter
	countFilter.TimelineIDs = opened

	snapshot := viewer.Snapshot{Timelines: timelines}
	err := s.Read(ctx, func(tx *store.Tx) error {
		page, err := tx.ListEvents(ctx, filter)
		if err != nil {
			return err
		}
		snapshot.Events = page.Events

		showsAll := slices.Equal(filter.TimelineIDs, opened)
		if len(filter.Sources) > 0 || len(filter.Tags) > 0 || filter.Contains != "" || !showsAll {
			page, err = tx.ListEvents(ctx, store.EventFilter{TimelineIDs: opened})
			if err != nil {
				return err
			}
			snapshot.Unfiltered = page.Events
		}

		snapshot.EventCounts, err = tx.CountEventsByTimeline(ctx, countFilter)
		if err != nil {
			return err
		}

		snapshot.Annotations, err = clikit.ReadEach(timelines, func(id string) ([]timeline.Annotation, error) { return tx.Annotations(ctx, id) })
		if err != nil {
			return err
		}
		snapshot.Attachments, err = clikit.ReadEach(timelines, func(id string) ([]timeline.Attachment, error) { return tx.TimelineAttachments(ctx, id) })
		if err != nil {
			return err
		}

		links, err := clikit.ReadEach(timelines, func(id string) ([]timeline.LinkEnds, error) { return tx.TimelineLinkEnds(ctx, id) })
		snapshot.Links = distinctLinks(links)
		return err
	})
	if err != nil {
		return snapshot, err
	}

	allEvents := snapshot.Unfiltered
	if allEvents == nil {
		allEvents = snapshot.Events
	}
	snapshot.Sources, snapshot.Tags = sourcesAndTags(allEvents)

	return snapshot, nil
}

// sourcesAndTags are the sources and tags events carry, each once, the latest event's first;
// events are in timeline.CompareEvents order.
func sourcesAndTags(events []timeline.Event) ([]string, []string) {
	var sources, tags []string
	for _, e := range slices.Backward(events) {
		if e.Source != nil {
			sources = clikit.AppendUnique(sources, *e.Source)
		}
		for _, tag := range e.Tags {
			tags = clikit.AppendUnique(tags, tag)
		}
	}

	return sources, tags
}

// distinctLinks is links each once, oldest first: reading several timelines lists a link
// between two of them under each.
func distinctLinks(links []timeline.LinkEnds) []timeline.LinkEnds {
	slices.SortFunc(links, func(a, b timeline.LinkEnds) int {
		return cmp.Or(a.Link.CreatedAt.Compare(b.Link.CreatedAt), strings.Compare(a.Link.ID, b.Link.ID))
	})

	return slices.CompactFunc(links, func(a, b timeline.LinkEnds) bool { return a.Link.ID == b.Link.ID })
}

// keptAnnotations counts snapshot's annotations on its events or on the timeline itself.
func keptAnnotations(snapshot viewer.Snapshot) int {
	kept := make(map[string]bool, len(snapshot.Events))
	for _, e := range snapshot.Events {
		kept[e.ID] = true
	}

	count := 0
	for _, a := range snapshot.Annotations {
		if a.EventID == nil || kept[*a.EventID] {
			count++
		}
	}

	return count
}

// writeTimelineView writes the summary of each of snapshot's timelines, then of its events and
// the annotations on them or on a whole timeline, then the events, with times in z. In an overlay
// of several timelines, each event's row starts with its timeline's name, as event list's do.
func writeTimelineView(o clikit.Output, z clikit.Zone, snapshot viewer.Snapshot) error {
	events := snapshot.Events
	sources, tags := map[string]int{}, map[string]int{}
	for _, e := range events {
		if e.Source != nil {
			sources[*e.Source]++
		}
		for _, tag := range e.Tags {
			tags[tag]++
		}
	}

	overlay := len(snapshot.Timelines) > 1
	var b strings.Builder
	for _, t := range snapshot.Timelines {
		b.WriteString(timelineSummary(t, z))
		if overlay {
			b.WriteString("\n")
		}
	}
	clikit.WriteField(&b, "Events:", eventSpan(events, z))
	clikit.WriteField(&b, "Sources:", countSummary(sources))
	clikit.WriteField(&b, "Tags:", countSummary(tags))
	clikit.WriteField(&b, "Annotations:", strconv.Itoa(keptAnnotations(snapshot)))
	if len(events) > 0 {
		b.WriteString("\n")
	}

	_, err := io.WriteString(o.Out, b.String())
	if err != nil {
		return err
	}
	rows := eventRows(events, z)
	if overlay {
		rows = clikit.WithTimelineNames(rows, events, snapshot.Timelines)
	}

	return o.Rows(rows)
}

// timelineSummary describes t itself, one field per line under its name, with times in z.
func timelineSummary(t timeline.Timeline, z clikit.Zone) string {
	var b strings.Builder
	b.WriteString(t.Name + "\n")
	clikit.WriteField(&b, "ID:", t.ID)
	clikit.WriteField(&b, "Title:", cmp.Or(t.Title, "-"))
	clikit.WriteField(&b, "Refs:", cmp.Or(strings.Join(t.Refs, ", "), "-"))
	clikit.WriteField(&b, "Created:", clikit.DisplayTime(t.CreatedAt, timeline.PrecisionSecond, z))

	return b.String()
}

func eventSpan(events []timeline.Event, z clikit.Zone) string {
	if len(events) == 0 {
		return "0"
	}

	return fmt.Sprintf("%d, from %s to %s", len(events),
		clikit.OccurredText(events[0], z), clikit.OccurredText(events[len(events)-1], z))
}

// countSummary renders counts as "name count" pairs in name order.
func countSummary(counts map[string]int) string {
	if len(counts) == 0 {
		return "-"
	}

	pairs := make([]string, 0, len(counts))
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		pairs = append(pairs, fmt.Sprintf("%s %d", name, counts[name]))
	}

	return strings.Join(pairs, ", ")
}

// eventRows returns a row per event: seq, occurred at in z, the gap since the previous
// event, source and text.
func eventRows(events []timeline.Event, z clikit.Zone) [][]string {
	rows := make([][]string, 0, len(events))
	for i, e := range events {
		gap := ""
		if i > 0 {
			gap = "+" + e.OccurredAt.Sub(events[i-1].OccurredAt).String()
		}
		source := "-"
		if e.Source != nil {
			source = *e.Source
		}

		rows = append(rows, []string{"#" + strconv.FormatInt(e.Seq, 10), clikit.OccurredText(e, z), gap, source, e.Text})
	}

	return rows
}
