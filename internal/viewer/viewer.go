// Package viewer is the full-screen viewer 'coroner timeline view' opens and the picker
// 'coroner timeline list' opens on a terminal.
package viewer

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/macintacos/coroner/internal/graphics"
	"github.com/macintacos/coroner/internal/icons"
	"github.com/macintacos/coroner/internal/timeline"
)

// ErrInterrupted is what Run and Pick return when Ctrl-C stops them.
var ErrInterrupted = errors.New("interrupted")

// Snapshot is one read of a timeline, or of several read together as an overlay.
type Snapshot struct {
	// Timelines are in the order they were selected, which picks each one's color, never empty.
	Timelines []timeline.Timeline
	// Events are in timeline.CompareEvents order.
	Events []timeline.Event
	// Unfiltered is every event of the timelines, whatever the match kept, which the event list sizes
	// its columns by so a filter never moves them; empty when the match kept every event.
	Unfiltered []timeline.Event
	// Sources and Tags are every name the timelines' events carry, whatever the match kept, each
	// once, the one on the latest event first; the filter prompts suggest them in this order, and
	// the did-you-mean takes a name missing from them as carried by no event.
	Sources, Tags []string
	// Annotations are every annotation in the timelines, each timeline's oldest first.
	Annotations []timeline.Annotation
	// Attachments are every attachment on the timelines' events and annotations.
	Attachments []timeline.Attachment
	// Links are every link from or to the timelines' events, each once, oldest first, with the
	// events at both its ends, in these timelines or others.
	Links []timeline.LinkEnds
	// EventCounts is how many events each timeline holds under the match's sources, tags and
	// text, whichever timelines it shows, by timeline id; a timeline with none is absent.
	EventCounts map[string]int
}

// allEvents are every event of the timelines, whatever the filter keeps.
func (s Snapshot) allEvents() []timeline.Event {
	if len(s.Unfiltered) == 0 {
		return s.Events
	}

	return s.Unfiltered
}

// Counts is the log group of how many records of each kind s holds.
func (s Snapshot) Counts() slog.Value {
	return slog.GroupValue(
		slog.Int("timelines", len(s.Timelines)), slog.Int("events", len(s.Events)),
		slog.Int("annotations", len(s.Annotations)), slog.Int("attachments", len(s.Attachments)), slog.Int("links", len(s.Links)),
	)
}

// Match picks events by timeline, source (any of), tag (all of) and text, as event list's -t and
// filter flags do.
type Match struct {
	Sources, Tags []string
	Contains      string
	// Timelines are the ids of the timelines to show, a subset of Snapshot.Timelines; empty
	// shows every timeline.
	Timelines []string
}

// narrows reports whether m names a source, tag or text to match.
func (m Match) narrows() bool {
	return len(m.Sources) > 0 || len(m.Tags) > 0 || m.Contains != ""
}

// filtered reports whether m hides any event: it shows some of the timelines, or names a source,
// tag or text.
func (m Match) filtered() bool {
	return len(m.Timelines) > 0 || m.narrows()
}

// LogValue is what narrowed a load, as the diagnostic log's filter: the sources and tags matched,
// and contains, true when text was matched, never the text; and timeline_ids, the timelines shown
// alone.
func (m Match) LogValue() slog.Value {
	var attrs []slog.Attr
	if len(m.Sources) > 0 {
		attrs = append(attrs, slog.Any("sources", m.Sources))
	}
	if len(m.Tags) > 0 {
		attrs = append(attrs, slog.Any("tags", m.Tags))
	}
	if m.Contains != "" {
		attrs = append(attrs, slog.Bool("contains", true))
	}
	if len(m.Timelines) > 0 {
		attrs = append(attrs, slog.Any("timeline_ids", m.Timelines))
	}

	return slog.GroupValue(attrs...)
}

// Options is what the viewer shows and how it reads the timeline again.
type Options struct {
	Snapshot Snapshot
	// Match is the match Snapshot's events were read under.
	Match Match
	// Load reads the timeline again under a match. It validates the match, opens and closes
	// the database itself, and returns errors whose text is ready to show.
	Load func(Match) (Snapshot, error)
	// Read reads an attachment's content, an image's to show it or any attachment's to open it.
	// The viewer calls it in a command, never while rendering, and shows an image it cannot read
	// or decode as its placeholder.
	Read func(timeline.Attachment) ([]byte, error)
	// Open writes content to a new file called name, a single file name, in a directory only this
	// user can read, and opens it in the system's default app. The viewer calls it in a command,
	// never while rendering. nil where no app can open a file from this terminal: o then shows
	// the command that exports the attachment. The viewer may call it again before an earlier
	// call returns.
	Open func(name string, content []byte) error
	// Log takes each attachment o opens, at info, and at debug each load, with what it read and
	// how long it took, why an image attachment is not shown and why one did not open; nil logs
	// nothing.
	Log *slog.Logger
	// Location is the zone times show in, and typed times are read in.
	Location  *time.Location
	ZoneLabel string // shown verbatim in the header, e.g. "America/New_York" or "local"
	// Overlay is the saved overlay's name the header shows in place of the timelines' count; empty
	// when the timelines were not opened as a saved overlay.
	Overlay string
	// Now is the clock loads are timed by.
	Now func() time.Time
	// Icons are the icons the viewer draws; the zero value draws emoji.
	Icons icons.Set
	// Watch are the database's files, whose size and modification time the viewer checks through
	// Stat every WatchEvery, opening nothing; once a change settles it reads the timelines again
	// through Load. Empty watches nothing.
	Watch []string
	// Stat describes a file as os.Stat does. The viewer calls it in a command, never while rendering;
	// nil watches nothing.
	Stat func(name string) (fs.FileInfo, error)
	// WatchEvery is how often the viewer checks Watch; zero checks every 2 seconds. A change settles
	// through quick checks a quarter of this apart.
	WatchEvery time.Duration
}

// Terminal is where the viewer draws and reads keys.
type Terminal struct {
	// In must be the terminal: the viewer reads raw keys from it.
	In  io.Reader
	Out io.Writer
	// NoColor drops colors but keeps bold, italic and reverse, so the cursor still shows.
	NoColor bool
	// Graphics is how the terminal shows images. NoColor shows none: Kitty graphics name an image
	// by the color of the cells it shows through.
	Graphics graphics.Protocol
	// Env is the terminal's environment, as KEY=value entries, which bubbletea reads in place of
	// the process's.
	Env []string
}

// Run shows the viewer on term until q, which returns nil, Ctrl-C, which returns ErrInterrupted,
// or the end of ctx.
func Run(ctx context.Context, term Terminal, opts Options) error {
	_, err := program(ctx, term, onTerminal(term, New(opts)))
	return err
}

// images is how the viewer shows images on t.
func (t Terminal) images() graphics.Protocol {
	if t.NoColor {
		return graphics.None
	}

	return t.Graphics
}

// onTerminal is m showing images the way term can.
func onTerminal(term Terminal, m Model) Model {
	m.images.protocol = term.images()
	if m.opts.Log != nil {
		m.opts.Log.Debug("inline images decided", "protocol", m.images.protocol.String())
	}
	return m
}

// program runs model on term until it quits, returning its final state, or ErrInterrupted on
// Ctrl-C.
func program(ctx context.Context, term Terminal, model tea.Model) (tea.Model, error) {
	// The caller's context already ends on a signal. A nil environment would make bubbletea read
	// the process's.
	final, err := tea.NewProgram(model, tea.WithContext(ctx), tea.WithInput(term.In), tea.WithOutput(term.Out),
		tea.WithColorProfile(colorProfile(term)), tea.WithEnvironment(append([]string{}, term.Env...)),
		tea.WithoutSignalHandler()).Run()
	if errors.Is(err, tea.ErrInterrupted) {
		return final, ErrInterrupted
	}

	return final, err
}

// colorProfile is the color profile the viewer draws in on term.
func colorProfile(term Terminal) colorprofile.Profile {
	switch {
	case term.NoColor:
		return colorprofile.ASCII
	case term.images() == graphics.Kitty:
		// An image's id travels as a 24-bit color, which ANSI would round to one of 16.
		return colorprofile.TrueColor
	}

	return colorprofile.ANSI
}
