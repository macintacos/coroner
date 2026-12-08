package viewer_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/cursor"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/graphics"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/viewer"
)

const (
	pngSHA     = "1111111111111111111111111111111111111111111111111111111111111111"
	logSHA     = "2222222222222222222222222222222222222222222222222222222222222222"
	grafanaSHA = "3333333333333333333333333333333333333333333333333333333333333333"
	onlySHA    = "4444444444444444444444444444444444444444444444444444444444444444"
)

// withAttachments is fixture() with a PNG and a log file on the first event, and an image on
// that event's evidence.
func withAttachments() viewer.Snapshot {
	s := fixture()
	stepdown := s.Events[0].ID
	evidence := "0199a1b2-0000-7000-8000-000000000021"
	s.Annotations[0].ID = evidence
	s.Attachments = []timeline.Attachment{
		{
			ID: "0199a1b2-0000-7000-8000-000000000031", Owner: timeline.AttachmentOwner{EventID: &stepdown},
			Filename: "p99.png", MIME: "image/png", SHA256: pngSHA, Size: 184_000,
		},
		{
			ID: "0199a1b2-0000-7000-8000-000000000032", Owner: timeline.AttachmentOwner{EventID: &stepdown},
			Filename: "mongod.log", MIME: "text/plain; charset=utf-8", SHA256: logSHA, Size: 2_140_000,
		},
		{
			ID: "0199a1b2-0000-7000-8000-000000000033", Owner: timeline.AttachmentOwner{AnnotationID: &evidence},
			Filename: "grafana.png", MIME: "image/png", SHA256: grafanaSHA, Size: 9_000,
		},
	}

	return s
}

func pngOf(width, height int) []byte {
	GinkgoHelper()
	var b bytes.Buffer
	Expect(png.Encode(&b, image.NewRGBA(image.Rect(0, 0, width, height)))).To(Succeed())
	return b.Bytes()
}

// blobs is a Read that records the hash of every attachment it reads.
type blobs struct {
	mu      sync.Mutex
	read    []string
	content map[string][]byte
}

func (b *blobs) image(a timeline.Attachment) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.read = append(b.read, a.SHA256)
	content, ok := b.content[a.SHA256]
	if !ok {
		return nil, errors.New("blob " + a.SHA256 + ": no such file")
	}

	return content, nil
}

func (b *blobs) reads() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.read)
}

// openedFile is a file Open was handed.
type openedFile struct {
	name    string
	content string
}

// opener is an Open that records each file it is handed and fails with err.
type opener struct {
	mu     sync.Mutex
	opened []openedFile
	err    error
}

func (o *opener) open(name string, content []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.opened = append(o.opened, openedFile{name: name, content: string(content)})
	return o.err
}

func (o *opener) files() []openedFile {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.opened)
}

// optionsFor shows snapshot, reads it again unchanged, reads attachments from b and opens them
// into a fresh opener.
func optionsFor(snapshot viewer.Snapshot, b *blobs) viewer.Options {
	return viewer.Options{
		Snapshot:  snapshot,
		Load:      (&loader{next: snapshot}).load,
		Read:      b.image,
		Open:      (&opener{}).open,
		Location:  newYork(),
		ZoneLabel: "America/New_York",
		Now:       func() time.Time { return utc(12, 21, 30, 0) },
	}
}

func newOn(term viewer.Terminal, snapshot viewer.Snapshot, b *blobs) viewer.Model {
	return viewer.OnTerminal(term, viewer.New(optionsFor(snapshot, b)))
}

// answered is m sized 80 by 20, once the terminal has answered the queries Init sends.
func answered(m tea.Model) tea.Model {
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	m, _ = m.Update(uv.PrimaryDeviceAttributesEvent{62, 22})
	return m
}

// openWith is the viewer on a terminal showing images through protocol, once answered.
func openWith(snapshot viewer.Snapshot, b *blobs, protocol graphics.Protocol) tea.Model {
	return answered(newOn(viewer.Terminal{Graphics: protocol}, snapshot, b))
}

// drainMsgs hands m every message cmd produces, and then those of the commands m returns, and
// returns every message m was handed, in order. It stops at a cursor's blink, which re-arms
// forever.
func drainMsgs(m tea.Model, cmd tea.Cmd) (tea.Model, []tea.Msg) {
	var all []tea.Msg
	for _, msg := range messages(cmd) {
		if reflect.TypeOf(msg).PkgPath() == reflect.TypeFor[cursor.BlinkMsg]().PkgPath() {
			continue
		}
		var next tea.Cmd
		m, next = m.Update(msg)
		var more []tea.Msg
		m, more = drainMsgs(m, next)
		all = append(append(all, msg), more...)
	}

	return m, all
}

func raws(msgs []tea.Msg) string {
	var b strings.Builder
	for _, msg := range msgs {
		if raw, ok := msg.(tea.RawMsg); ok {
			fmt.Fprint(&b, raw.Msg)
		}
	}

	return b.String()
}

var _ = Describe("the viewer's attachments", func() {
	var b *blobs

	BeforeEach(func() {
		b = &blobs{content: map[string][]byte{pngSHA: pngOf(40, 30), grafanaSHA: pngOf(16, 16), logSHA: []byte("log")}}
	})

	It("counts an event's attachments beside its annotations", func() {
		m, _ := openWith(withAttachments(), b, graphics.None).Update(tea.WindowSizeMsg{Width: 120, Height: 20})
		Expect(cursorLine(m)).To(ContainSubstring("🧾1 💬1 📎2"))
	})

	It("shows a placeholder for each attachment, with an image's size in pixels once read", func() {
		m, cmd := press(openWith(withAttachments(), b, graphics.None), "enter")
		m, _ = drainMsgs(m, cmd)

		matchGolden("attachments", screen(m))
	})

	It("names an image's size in bytes alone while it is being read", func() {
		m, _ := press(openWith(withAttachments(), b, graphics.None), "enter")

		Expect(screen(m)).To(ContainSubstring("📎 p99.png · 184 KB"))
	})

	It("reads each image once, and never a file that is not an image", func() {
		m, cmd := press(openWith(withAttachments(), b, graphics.None), "enter")
		m, _ = drainMsgs(m, cmd)
		m, cmd = press(m, "enter", "enter")
		drainMsgs(m, cmd)

		Expect(b.reads()).To(ConsistOf(pngSHA, grafanaSHA))
	})

	It("reads the images of an event l expands to ask which of its links to follow", func() {
		s := withAttachments()
		from := s.Events[0]
		for i, to := range s.Events[1:3] {
			s.Links = append(s.Links, timeline.LinkEnds{
				Link: timeline.Link{ID: "l" + strconv.Itoa(i), FromEventID: from.ID, ToEventID: to.ID, Kind: timeline.LinkLedTo},
				From: timeline.LinkEnd{EventID: from.ID, TimelineID: from.TimelineID, TimelineName: s.Timelines[0].Name, Seq: from.Seq},
				To:   timeline.LinkEnd{EventID: to.ID, TimelineID: to.TimelineID, TimelineName: s.Timelines[0].Name, Seq: to.Seq},
			})
		}
		m, cmd := press(openWith(s, b, graphics.None), "l")
		m, _ = drainMsgs(m, cmd)
		m, cmd = press(m, "esc")
		drainMsgs(m, cmd)

		Expect(b.reads()).To(ConsistOf(pngSHA, grafanaSHA))
	})

	It("never reads an image in a format it cannot decode", func() {
		webp := withAttachments()
		webp.Attachments[0].MIME = "image/webp"
		m, cmd := press(openWith(webp, b, graphics.None), "enter")
		drainMsgs(m, cmd)

		Expect(b.reads()).To(ConsistOf(grafanaSHA))
	})

	It("reads an expanded event's images one at a time", func() {
		_, cmd := press(openWith(withAttachments(), b, graphics.None), "enter")
		Expect(cmd()).To(BeAssignableToTypeOf(viewer.ImageMsg{}))
	})

	It("reads the images of an event expanded while another's are read only after them", func() {
		s := withAttachments()
		pager := s.Events[1].ID
		s.Attachments[1] = timeline.Attachment{
			ID: "0199a1b2-0000-7000-8000-000000000034", Owner: timeline.AttachmentOwner{EventID: &pager},
			Filename: "pager.png", MIME: "image/png", SHA256: logSHA, Size: 3_000,
		}
		b.content[logSHA] = pngOf(8, 8)
		m, first := press(openWith(s, b, graphics.None), "enter")
		m, second := press(m, "j", "enter")
		Expect(second).To(BeNil())

		m, _ = drainMsgs(m, first)
		Expect(b.reads()).To(Equal([]string{grafanaSHA, pngSHA, logSHA}))
		Expect(screen(m)).To(ContainSubstring("📎 pager.png · 8×8 · 3 KB"))
	})

	It("logs why an image cannot be shown", func() {
		b.content[pngSHA] = []byte("GIF89a not really")
		var logged bytes.Buffer
		opts := optionsFor(withAttachments(), b)
		opts.Log = slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
		m, cmd := press(answered(viewer.New(opts)), "enter")
		drainMsgs(m, cmd)

		Expect(logged.String()).To(SatisfyAll(ContainSubstring("attachment image not shown"), ContainSubstring(pngSHA)))
	})

	DescribeTable("logs how it shows images on a terminal",
		func(term viewer.Terminal, want string) {
			var logged bytes.Buffer
			opts := optionsFor(withAttachments(), b)
			opts.Log = slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
			viewer.OnTerminal(term, viewer.New(opts))

			Expect(logged.String()).To(SatisfyAll(ContainSubstring(`msg="inline images decided"`), ContainSubstring("protocol="+want)))
		},
		Entry("with Kitty graphics", viewer.Terminal{Graphics: graphics.Kitty}, "kitty"),
		Entry("with Kitty graphics but no color", viewer.Terminal{Graphics: graphics.Kitty, NoColor: true}, "none"),
	)

	It("logs each load, with what it read and how long it took", func() {
		var logged bytes.Buffer
		opts := optionsFor(withAttachments(), b)
		opts.Log = slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
		clock := utc(12, 21, 30, 0)
		opts.Now = func() time.Time {
			clock = clock.Add(time.Second)
			return clock
		}
		m, cmd := press(answered(viewer.New(opts)), "r")
		drainMsgs(m, cmd)

		Expect(logged.String()).To(SatisfyAll(
			ContainSubstring(`msg="timelines reloaded"`),
			ContainSubstring(fmt.Sprintf("counts.events=%d", len(withAttachments().Events))),
			ContainSubstring("duration=1s"),
			Not(ContainSubstring("filter")),
		))
	})

	It("logs what narrowed a load, never the text it matched", func() {
		var logged bytes.Buffer
		opts := optionsFor(withAttachments(), b)
		opts.Log = slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
		opts.Match = viewer.Match{Sources: []string{"pagerduty"}, Tags: []string{"db"}, Contains: "needle-q7v2"}
		m, cmd := press(answered(viewer.New(opts)), "r")
		drainMsgs(m, cmd)

		Expect(logged.String()).To(SatisfyAll(
			ContainSubstring("filter.sources=[pagerduty]"),
			ContainSubstring("filter.tags=[db]"),
			ContainSubstring("filter.contains=true"),
			Not(ContainSubstring("needle-q7v2")),
		))
	})

	It("logs a load that fails", func() {
		var logged bytes.Buffer
		opts := optionsFor(withAttachments(), b)
		opts.Log = slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
		opts.Load = (&loader{err: errors.New("database is locked")}).load
		opts.Match = viewer.Match{Sources: []string{"pagerduty"}, Tags: []string{"db"}, Contains: "needle-q7v2"}
		m, cmd := press(answered(viewer.New(opts)), "r")
		drainMsgs(m, cmd)

		Expect(logged.String()).To(SatisfyAll(
			ContainSubstring(`msg="timelines not reloaded"`),
			ContainSubstring("filter.contains=true"),
			ContainSubstring("duration="),
			ContainSubstring("error="),
			Not(ContainSubstring("needle-q7v2")),
		))
	})

	It("reads the images an expanded event gains when the timeline is read again", func() {
		logOnly := withAttachments()
		logOnly.Attachments = logOnly.Attachments[1:2]
		opts := optionsFor(logOnly, b)
		opts.Load = (&loader{next: withAttachments()}).load
		m, cmd := press(answered(viewer.New(opts)), "enter")
		m, _ = drainMsgs(m, cmd)
		m, cmd = press(m, "r")
		drainMsgs(m, cmd)

		Expect(b.reads()).To(ConsistOf(pngSHA, grafanaSHA))
	})

	It("shows the placeholder for an image it cannot read, and keeps running", func() {
		delete(b.content, pngSHA)
		m, cmd := press(openWith(withAttachments(), b, graphics.None), "enter")
		m, msgs := drainMsgs(m, cmd)

		Expect(screen(m)).To(ContainSubstring("📎 p99.png · 184 KB"))
		Expect(msgs).NotTo(ContainElement(BeAssignableToTypeOf(tea.QuitMsg{})))
	})

	It("sends nothing to the terminal but its screen when it cannot show images", func() {
		m, cmd := press(openWith(withAttachments(), b, graphics.None), "enter")
		_, msgs := drainMsgs(m, cmd)

		Expect(raws(msgs)).To(BeEmpty())
	})

	Describe("on a terminal with Kitty graphics", func() {
		It("asks the terminal for its cell size in pixels, then for its attributes", func() {
			m := newOn(viewer.Terminal{Graphics: graphics.Kitty}, withAttachments(), b)
			Expect(m.Init()()).To(Equal(tea.RawMsg{Msg: "\x1b[16t\x1b[c"}))
		})

		It("holds every image until the terminal has answered its attributes", func() {
			m, _ := newOn(viewer.Terminal{Graphics: graphics.Kitty}, withAttachments(), b).
				Update(tea.WindowSizeMsg{Width: 80, Height: 20})
			m, cmd := press(m, "enter")
			m, msgs := drainMsgs(m, cmd)
			Expect(raws(msgs)).To(BeEmpty())

			m, cmd = m.Update(uv.PrimaryDeviceAttributesEvent{62, 22})
			_, msgs = drainMsgs(m, cmd)
			Expect(raws(msgs)).To(ContainSubstring("\x1b_Ga=t,f=100,t=d,i=1,q=2;"))
		})

		It("sends each image it reads, then draws it through placeholder cells with its caption", func() {
			m, cmd := press(openWith(withAttachments(), b, graphics.Kitty), "enter")
			m, msgs := drainMsgs(m, cmd)

			Expect(raws(msgs)).To(ContainSubstring("\x1b_Ga=t,f=100,t=d,i=1,q=2;"))
			Expect(raws(msgs)).To(ContainSubstring("\x1b_Ga=t,f=100,t=d,i=2,q=2;"))
			matchGolden("attachments-kitty", screen(m))
		})

		It("sizes an event's image to the window: as wide as it fits, or half as tall as the list", func() {
			m, cmd := press(openWith(withAttachments(), b, graphics.Kitty), "enter")
			_, msgs := drainMsgs(m, cmd)

			Expect(raws(msgs)).To(ContainSubstring("a=p,U=1,i=2,p=1,c=22,r=8,q=2"))
		})

		It("sends nothing for an image it cannot read, and shows its placeholder", func() {
			delete(b.content, pngSHA)
			delete(b.content, grafanaSHA)
			m, cmd := press(openWith(withAttachments(), b, graphics.Kitty), "enter")
			m, msgs := drainMsgs(m, cmd)

			Expect(raws(msgs)).To(BeEmpty())
			Expect(screen(m)).To(ContainSubstring("📎 p99.png · 184 KB"))
		})

		It("keeps every line of an expanded event within reach of the movement keys", func() {
			m, cmd := press(openWith(withAttachments(), b, graphics.Kitty), "enter")
			m, _ = drainMsgs(m, cmd)
			seen := []string{screen(m)}
			for _, k := range []string{"j", "k", "G", "g"} {
				m, _ = press(m, k)
				seen = append(seen, screen(m))
			}

			Expect(strings.Join(seen, "\n")).To(SatisfyAll(
				ContainSubstring("p99.png ·"), ContainSubstring("mongod.log"), ContainSubstring("replSetStepDown"),
				ContainSubstring("grafana.png ·"), ContainSubstring("heartbeat"),
			))
		})

		It("places the images again at the new size when the window resizes", func() {
			m, cmd := press(openWith(withAttachments(), b, graphics.Kitty), "enter")
			m, _ = drainMsgs(m, cmd)
			m, cmd = m.Update(tea.WindowSizeMsg{Width: 20, Height: 20})
			_, msgs := drainMsgs(m, cmd)

			Expect(raws(msgs)).To(ContainSubstring("a=p,U=1,i=2,p=1,c=16,r=6,q=2"))
		})

		It("sizes the images for the strip the new size draws when a resize brings lanes", func() {
			s := withAttachments()
			for i := range 4 {
				id := "lane-" + strconv.Itoa(i)
				s.Timelines = append(s.Timelines, timeline.Timeline{ID: id, Name: id, Title: "Lane"})
				s.Events = append(s.Events, timeline.Event{
					ID: id, TimelineID: id, Seq: 1, OccurredAt: utc(11, 5, i*10, 0), Precision: timeline.PrecisionMinute, Text: "Lane event",
				})
			}
			slices.SortFunc(s.Events, timeline.CompareEvents)
			m, cmd := press(openWith(s, b, graphics.Kitty), "enter")
			m, _ = drainMsgs(m, cmd)
			m, cmd = m.Update(tea.WindowSizeMsg{Width: 80, Height: 26})
			m, _ = drainMsgs(m, cmd)

			m, cmd = m.Update(tea.WindowSizeMsg{Width: 80, Height: 27})
			_, msgs := drainMsgs(m, cmd)

			Expect(raws(msgs)).To(ContainSubstring(",r=7,"))
		})

		It("places the images again when the terminal reports its cell size", func() {
			m, cmd := press(openWith(withAttachments(), b, graphics.Kitty), "enter")
			m, _ = drainMsgs(m, cmd)
			m, cmd = m.Update(uv.CellSizeEvent{Width: 19, Height: 39})
			_, msgs := drainMsgs(m, cmd)

			Expect(raws(msgs)).To(ContainSubstring("a=p,U=1,i=2,p=1,c=3,r=1,q=2"))
		})
	})

	It("shows placeholders and sends nothing on a terminal with Kitty graphics but no color", func() {
		m := newOn(viewer.Terminal{Graphics: graphics.Kitty, NoColor: true}, withAttachments(), b)
		Expect(m.Init()).To(BeNil())

		next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
		next, _ = next.Update(uv.PrimaryDeviceAttributesEvent{62, 22})
		next, cmd := press(next, "enter")
		next, msgs := drainMsgs(next, cmd)

		Expect(raws(msgs)).To(BeEmpty())
		Expect(screen(next)).To(ContainSubstring("📎 p99.png · 40×30 · 184 KB"))
	})

	DescribeTable("the color profile it pins on a terminal",
		func(term viewer.Terminal, want colorprofile.Profile) {
			Expect(viewer.ColorProfile(term)).To(Equal(want))
		},
		Entry("16 colors, which the terminal's theme picks shades for", viewer.Terminal{}, colorprofile.ANSI),
		Entry("24-bit color for Kitty graphics, whose image ids travel as colors", viewer.Terminal{Graphics: graphics.Kitty}, colorprofile.TrueColor),
		Entry("no color when asked, even with Kitty graphics", viewer.Terminal{Graphics: graphics.Kitty, NoColor: true}, colorprofile.ASCII),
	)
})

// said is m's screen with each run of white space made one space, so a wrapped status line reads
// whole.
func said(m tea.Model) string {
	return strings.Join(strings.Fields(screen(m)), " ")
}

// attachmentLine is the first line of m's screen showing an attachment.
func attachmentLine(m tea.Model) string {
	for line := range strings.Lines(screen(m)) {
		if strings.Contains(line, "📎 ") {
			return strings.TrimRight(line, " \n")
		}
	}

	return ""
}

// onlyAttachment is withAttachments() with one attachment, on the first event's evidence, as
// explain-analyze.txt hangs off #22's in the INC-7314 demo.
func onlyAttachment(filename, mediaType string) viewer.Snapshot {
	s := withAttachments()
	s.Attachments = s.Attachments[2:]
	s.Attachments[0].Filename, s.Attachments[0].MIME, s.Attachments[0].SHA256 = filename, mediaType, onlySHA
	return s
}

var _ = Describe("opening an attachment", func() {
	var (
		b      *blobs
		o      *opener
		logged bytes.Buffer
	)

	BeforeEach(func() {
		b = &blobs{content: map[string][]byte{pngSHA: pngOf(40, 30), grafanaSHA: pngOf(16, 16), logSHA: []byte("log"), onlySHA: []byte("Seq Scan on orders")}}
		o = &opener{}
		logged.Reset()
	})

	viewOf := func(s viewer.Snapshot) viewer.Options {
		opts := optionsFor(s, b)
		opts.Open = o.open
		opts.Log = slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
		return opts
	}

	sized := func(opts viewer.Options, width int) tea.Model {
		m, _ := answered(viewer.New(opts)).Update(tea.WindowSizeMsg{Width: width, Height: 20})
		return m
	}

	It("does no I/O on the key, and reads then opens the file in the command it returns", func() {
		m, cmd := press(sized(viewOf(onlyAttachment("explain-analyze.txt", "text/plain")), 80), "o")
		Expect(b.reads()).To(BeEmpty())
		Expect(o.files()).To(BeEmpty())

		drainMsgs(m, cmd)
		Expect(b.reads()).To(Equal([]string{onlySHA}))
		Expect(o.files()).To(Equal([]openedFile{{name: "explain-analyze.txt", content: "Seq Scan on orders"}}))
	})

	It("opens an event's only attachment, on its annotation, and says so", func() {
		m, cmd := press(sized(viewOf(onlyAttachment("explain-analyze.txt", "text/plain")), 80), "o")
		m, _ = drainMsgs(m, cmd)

		Expect(said(m)).To(ContainSubstring("Opened explain-analyze.txt."))
		expectFloors(m.View().Content)
	})

	It("says when the cursor event has no attachments", func() {
		m, _ := press(sized(viewOf(withAttachments()), 80), "j", "o")
		Expect(said(m)).To(ContainSubstring("No attachments on this event."))
	})

	Describe("on an event with several attachments", func() {
		It("expands the event and asks which, numbering its attachment lines", func() {
			m, cmd := press(sized(viewOf(withAttachments()), 80), "o")
			m, _ = drainMsgs(m, cmd)

			matchGolden("attachments-choice", screen(m))
			expectFloors(m.View().Content)
		})

		It("asks which at 60 columns too", func() {
			m, cmd := press(sized(viewOf(withAttachments()), 60), "o")
			m, _ = drainMsgs(m, cmd)

			matchGolden("attachments-choice-60", screen(m))
			expectFloors(m.View().Content)
		})

		It("opens the attachment numbered in the order the detail shows them", func() {
			m, cmd := press(sized(viewOf(withAttachments()), 80), "o")
			m, _ = drainMsgs(m, cmd)
			m, cmd = press(typeText(m, "2"), "enter")
			drainMsgs(m, cmd)

			Expect(o.files()).To(HaveExactElements(openedFile{name: "p99.png", content: string(pngOf(40, 30))}))
		})

		It("names the numbers there are for one it has not", func() {
			m, cmd := press(sized(viewOf(withAttachments()), 80), "o")
			m, _ = drainMsgs(m, cmd)
			m, _ = press(typeText(m, "9"), "enter")

			Expect(said(m)).To(ContainSubstring("Type an attachment's number, 1 to 3."))
			Expect(o.files()).To(BeEmpty())
		})
	})

	DescribeTable("the kinds it opens",
		func(name, mediaType string, want bool) {
			Expect(viewer.Openable(name, mediaType)).To(Equal(want))
		},
		Entry("a PNG", "p99.png", "image/png", true),
		Entry("a JPEG, its extension in capitals", "a.JPG", "image/jpeg", true),
		Entry("text with a charset", "x.txt", "text/plain; charset=utf-8", true),
		Entry("a log", "x.log", "text/plain", true),
		Entry("JSON", "x.json", "application/json", true),
		Entry("a PDF", "x.pdf", "application/pdf", true),
		Entry("a macOS command file", "run.command", "text/plain", false),
		Entry("a desktop entry", "x.desktop", "text/plain", false),
		Entry("a shell script", "fix.sh", "text/x-shellscript", false),
		Entry("a name with no extension", "README", "text/plain", false),
		Entry("an SVG, which can hold scripts", "x.svg", "image/svg+xml", false),
		Entry("HTML", "x.html", "text/html", false),
		Entry("an extension its type disagrees with", "x.png", "text/html", false),
		Entry("a type that does not parse", "x.txt", "not a type", false),
	)

	DescribeTable("the file name it opens a filename under",
		func(filename, want string) {
			Expect(viewer.FileName(filename)).To(Equal(want))
		},
		Entry("past a parent directory", "../x", "x"),
		Entry("past a directory", "a/b.png", "b.png"),
		Entry("past a Windows directory", `a\b.png`, "b.png"),
		Entry("never an option", "-rf.txt", "rf.txt"),
		Entry("nothing for the parent directory", "..", ""),
		Entry("never hidden", ".hidden.txt", "hidden.txt"),
		Entry("with a control character as _", "a\x1bb.txt", "a_b.txt"),
	)

	DescribeTable("shows the command that exports a kind it does not open, and never opens it",
		func(filename string) {
			s := onlyAttachment(filename, "text/plain")
			m, cmd := press(sized(viewOf(s), 120), "o")
			m, _ = drainMsgs(m, cmd)

			Expect(o.files()).To(BeEmpty())
			Expect(said(m)).To(ContainSubstring("coroner attachment export '" + s.Attachments[0].ID + "' -o '" + filename + "'"))
		},
		Entry("a macOS command file", "run.command"),
		Entry("a desktop entry", "x.desktop"),
		Entry("a shell script", "fix.sh"),
		Entry("a name with no extension", "README"),
	)

	It("never opens a file whose content is not the kind its name and type say", func() {
		s := onlyAttachment("x.txt", "text/plain")
		b.content[onlySHA] = []byte("<html><script>alert(1)</script></html>")
		m, cmd := press(sized(viewOf(s), 80), "o")
		m, _ = drainMsgs(m, cmd)

		Expect(o.files()).To(BeEmpty())
		Expect(said(m)).To(ContainSubstring("Couldn't open x.txt: its content is not what its name and type say. To save it, run: coroner attachment export"))
	})

	It("opens JSON, whose content reads as plain text", func() {
		s := onlyAttachment("plan.json", "application/json")
		b.content[onlySHA] = []byte(`{"plan": "Seq Scan"}`)
		m, cmd := press(sized(viewOf(s), 80), "o")
		drainMsgs(m, cmd)

		Expect(o.files()).To(HaveLen(1))
	})

	It("quotes a filename holding ' as one POSIX word in the export command", func() {
		s := onlyAttachment("'; rm -rf ~'.png", "image/png")
		o.err = errors.New("no app")
		m, cmd := press(sized(viewOf(s), 80), "o")
		m, _ = drainMsgs(m, cmd)

		Expect(said(m)).To(ContainSubstring(`-o ''\''; rm -rf ~'\''.png'`))
	})

	It("hints and shows the export command where no app can open files", func() {
		opts := viewOf(onlyAttachment("explain-analyze.txt", "text/plain"))
		opts.Open = nil
		m, _ := press(sized(opts, 80), "enter")
		Expect(attachmentLine(m)).To(HaveSuffix("o export"))

		m, cmd := press(m, "o")
		m, _ = drainMsgs(m, cmd)
		Expect(said(m)).To(ContainSubstring("No app can open files from this terminal. To save explain-analyze.txt, run: coroner attachment export"))
	})

	It("keeps the hint whole at 60 columns, cutting a long caption before it", func() {
		s := onlyAttachment("checkout-api-latency-p99-by-region-2026-11-19.png", "image/png")
		b.content[onlySHA] = pngOf(1280, 720)
		m, cmd := press(sized(viewOf(s), 60), "enter")
		m, _ = drainMsgs(m, cmd)

		line := attachmentLine(m)
		Expect(line).To(SatisfyAll(HaveSuffix("…  o open"), ContainSubstring("checkout-api-latency")))
		expectFloors(m.View().Content)
	})

	It("says it could not open a file, with the export command, and logs it", func() {
		o.err = errors.New("xdg-open exited 4")
		m, cmd := press(sized(viewOf(onlyAttachment("explain-analyze.txt", "text/plain")), 80), "o")
		m, _ = drainMsgs(m, cmd)

		Expect(said(m)).To(ContainSubstring("Couldn't open explain-analyze.txt: xdg-open exited 4. To save it, run: coroner attachment export"))
		Expect(logged.String()).To(ContainSubstring(`msg="attachment not opened"`))
		expectFloors(m.View().Content)
	})

	It("keeps saying it could not open a file when the timeline is read again", func() {
		o.err = errors.New("xdg-open exited 4")
		s := onlyAttachment("explain-analyze.txt", "text/plain")
		m, cmd := press(sized(viewOf(s), 80), "o")
		m, _ = drainMsgs(m, cmd)

		m = viewer.Watched(m, s, nil)
		Expect(said(m)).To(ContainSubstring("Couldn't open explain-analyze.txt"))
	})

	DescribeTable("logs an opened attachment by its id, never its filename",
		func(err error, msg string) {
			s := onlyAttachment("SENTINEL-name.txt", "text/plain")
			o.err = err
			m, cmd := press(sized(viewOf(s), 80), "o")
			drainMsgs(m, cmd)

			Expect(logged.String()).To(SatisfyAll(ContainSubstring(`msg="`+msg+`"`), ContainSubstring(s.Attachments[0].ID), Not(ContainSubstring("SENTINEL"))))
		},
		Entry("when it opens", nil, "attachment opened"),
		Entry("when it does not", errors.New("xdg-open exited 4"), "attachment not opened"),
	)
})
