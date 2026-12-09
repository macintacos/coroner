package timeline_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/types"

	"github.com/macintacos/coroner/internal/cli"
	"github.com/macintacos/coroner/internal/cli/clikit"
	"github.com/macintacos/coroner/internal/cli/clitest"
	timelinecmd "github.com/macintacos/coroner/internal/cli/timeline"
	"github.com/macintacos/coroner/internal/store"
	"github.com/macintacos/coroner/internal/timeline"
	"github.com/macintacos/coroner/internal/viewer"
)

func loggedAtDebug(hash string) types.GomegaMatcher {
	return And(ContainSubstring("level=DEBUG"), ContainSubstring(hash))
}

var _ = Describe("timelineLoader", func() {
	const timelineID = "0199a1b2-0000-7000-8000-000000000001"

	var (
		out, errOut bytes.Buffer
		app         clikit.App
		db          string
		ids         int
	)

	run := func(ctx SpecContext, args ...string) int {
		GinkgoHelper()
		out.Reset()
		errOut.Reset()
		a := app
		a.Args = append([]string{"--db", db}, args...)
		return cli.Run(ctx, a)
	}

	// open returns the viewer on the fixture timeline, reading through timelineLoader.
	open := func(ctx SpecContext) tea.Model {
		GinkgoHelper()
		load := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID})
		snapshot, err := load(viewer.Match{})
		Expect(err).NotTo(HaveOccurred())
		m, _ := viewer.New(viewer.Options{Snapshot: snapshot, Load: load, Location: time.UTC, ZoneLabel: "UTC", Now: app.Now}).Update(tea.WindowSizeMsg{Width: 80, Height: 40})
		return m
	}

	// submit opens the prompt key names, types text into it and applies what it loads.
	submit := func(m tea.Model, key, text string) tea.Model {
		GinkgoHelper()
		m, _ = m.Update(tea.KeyPressMsg{Code: rune(key[0]), Text: key})
		for _, r := range text {
			m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		Expect(cmd).NotTo(BeNil())
		m, _ = m.Update(cmd())
		return m
	}

	var (
		seeded    clitest.SeededHome
		seededIDs int
	)

	shownSeqs := func(m tea.Model) []int64 {
		GinkgoHelper()
		var seqs []int64
		// A list row ends in its #seq; the pane and the strip name the event elsewhere on their lines.
		for _, match := range regexp.MustCompile(`(?m)\s#(\d+) *$`).FindAllStringSubmatch(regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(m.View().Content, ""), -1) {
			seq, err := strconv.ParseInt(match[1], 10, 64)
			Expect(err).NotTo(HaveOccurred())
			seqs = append(seqs, seq)
		}
		return seqs
	}

	listedSeqs := func(ctx SpecContext, flags ...string) []int64 {
		GinkgoHelper()
		Expect(run(ctx, append([]string{"event", "list", "--json"}, flags...)...)).To(Equal(0), errOut.String())
		var page struct {
			Events []struct {
				Seq int64 `json:"seq"`
			} `json:"events"`
		}
		Expect(json.Unmarshal(out.Bytes(), &page)).To(Succeed())
		var seqs []int64
		for _, e := range page.Events {
			seqs = append(seqs, e.Seq)
		}
		return seqs
	}

	BeforeEach(func(ctx SpecContext) {
		ids = 0
		home := GinkgoT().TempDir()
		db = filepath.Join(home, "coroner.db")
		app = clitest.ScratchApp(home, &out, &errOut, clitest.SequentialIDs(&ids))

		seeded.Into(home, func() {
			clitest.WriteMigratedDatabase(db)
			for _, args := range [][]string{
				{"timeline", "create", "mongo-outage"},
				{"timeline", "use", "mongo-outage"},
				{"event", "add", "Pager fires for db-2", "--at", "2026-09-11T03:00:00Z", "--source", "pagerduty", "--tag", "phase:detect"},
				{
					"event", "add", "Primary stepped down", "--at", "2026-09-11T03:14:07Z", "--source", "mongod",
					"--tag", "election", "--tag", "phase:detect",
				},
				{"event", "add", "New primary elected", "--at", "2026-09-11T03:14:07Z", "--source", "mongod", "--tag", "election"},
				{"event", "add", "Deploy rolled back", "--at", "2026-09-11T04:00:00Z", "--source", "slack"},
			} {
				Expect(run(ctx, args...)).To(Equal(0), errOut.String())
			}
			seededIDs = ids
		})
		ids = seededIDs
	})

	It("leaves the files the viewer watches as a check sees them, so its own load starts no reload", func(ctx SpecContext) {
		Expect(run(ctx, "event", "add", "Replica caught up", "--at", "2026-09-11T03:30:00Z")).To(Equal(0), errOut.String())
		before, err := os.Stat(db)
		Expect(err).NotTo(HaveOccurred())
		walMissingOrEmpty := func() bool {
			info, err := os.Stat(store.WALPath(db))
			return errors.Is(err, fs.ErrNotExist) || (err == nil && info.Size() == 0)
		}
		Expect(walMissingOrEmpty()).To(BeTrue(), "a writer that closes last checkpoints the -wal away")

		_, err = timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID})(viewer.Match{})
		Expect(err).NotTo(HaveOccurred())

		after, err := os.Stat(db)
		Expect(err).NotTo(HaveOccurred())
		Expect(after.Size()).To(Equal(before.Size()))
		Expect(after.ModTime()).To(Equal(before.ModTime()))
		Expect(walMissingOrEmpty()).To(BeTrue(), "a read-only load may leave an empty -wal, which counts as missing")
	})

	It("reads every event of the timelines beside the ones a match keeps, so the viewer's columns hold still", func(ctx SpecContext) {
		load := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID})

		filtered, err := load(viewer.Match{Sources: []string{"slack"}})
		Expect(err).NotTo(HaveOccurred())
		Expect(filtered.Events).To(HaveExactElements(HaveField("Text", "Deploy rolled back")))
		Expect(filtered.Unfiltered).To(HaveLen(4))

		all, err := load(viewer.Match{})
		Expect(err).NotTo(HaveOccurred())
		Expect(all.Unfiltered).To(BeEmpty())
	})

	Context("with a second timeline open", func() {
		var otherID string

		BeforeEach(func(ctx SpecContext) {
			Expect(run(ctx, "timeline", "create", "edge-tls", "-q")).To(Equal(0), errOut.String())
			otherID = strings.TrimSpace(out.String())
			Expect(run(ctx, "event", "add", "Cert expired", "-t", "edge-tls", "--at", "2026-09-11T03:30:00Z", "--tag", "election")).
				To(Equal(0), errOut.String())
		})

		It("lists only the events of the timelines a match shows, and reads and counts every opened one", func(ctx SpecContext) {
			load := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID, otherID})

			snapshot, err := load(viewer.Match{Timelines: []string{otherID}})
			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.Events).To(HaveExactElements(HaveField("Text", "Cert expired")))
			Expect(snapshot.Unfiltered).To(HaveLen(5))
			Expect(snapshot.EventCounts).To(Equal(map[string]int{timelineID: 4, otherID: 1}))
		})

		It("lists every opened timeline when a match shows none of them", func(ctx SpecContext) {
			load := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID, otherID})

			snapshot, err := load(viewer.Match{Timelines: []string{"0199a1b2-0000-7000-8000-0000000000ff"}})
			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.Events).To(HaveLen(5))
		})

		It("counts only the events a tag keeps, in every opened timeline", func(ctx SpecContext) {
			load := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID, otherID})

			snapshot, err := load(viewer.Match{Tags: []string{"election"}, Timelines: []string{timelineID}})
			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.EventCounts).To(Equal(map[string]int{timelineID: 2, otherID: 1}))
		})
	})

	It("reads the timelines' sources and tags whatever the match keeps, the latest event's first", func(ctx SpecContext) {
		load := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID})

		snapshot, err := load(viewer.Match{Sources: []string{"slack"}})
		Expect(err).NotTo(HaveOccurred())
		Expect(snapshot.Sources).To(Equal([]string{"slack", "mongod", "pagerduty"}))
		Expect(snapshot.Tags).To(Equal([]string{"election", "phase:detect"}))
	})

	DescribeTable("keeps the events event list keeps with the equivalent flags",
		func(ctx SpecContext, flags []string, prompts [][2]string) {
			m := open(ctx)
			for _, p := range prompts {
				m = submit(m, p[0], p[1])
			}

			Expect(shownSeqs(m)).To(Equal(listedSeqs(ctx, flags...)))
		},
		Entry("any of several sources", []string{"--source", "pagerduty", "--source", "slack"},
			[][2]string{{"s", "pagerduty, slack"}}),
		Entry("every one of several tags", []string{"--tag", "election", "--tag", "phase:detect"},
			[][2]string{{"t", "election, phase:detect"}}),
		Entry("text, ignoring case", []string{"--contains", "PRIMARY"}, [][2]string{{"f", "PRIMARY"}}),
		Entry("text with a leading space", []string{"--contains", " primary"}, [][2]string{{"f", " primary"}}),
		Entry("a source, a tag and text together", []string{"--source", "mongod", "--tag", "election", "--contains", "elected"},
			[][2]string{{"s", "mongod"}, {"t", "election"}, {"f", "elected"}}),
	)

	It("keeps the events event list keeps from several timelines, merged in one order", func(ctx SpecContext) {
		Expect(run(ctx, "timeline", "create", "checkout-latency", "--json")).To(Equal(0), errOut.String())
		var created struct {
			ID string `json:"id"`
		}
		Expect(json.Unmarshal(out.Bytes(), &created)).To(Succeed())
		for _, args := range [][]string{
			{"event", "add", "Checkout p99 at 4 s", "--at", "2026-09-11T03:14:07Z", "-t", "checkout-latency", "--source", "grafana"},
			{"event", "add", "Slow query on checkout.orders", "--at", "2026-09-11T03:20:00Z", "-t", "checkout-latency", "--source", "mongod", "--tag", "latency"},
		} {
			Expect(run(ctx, args...)).To(Equal(0), errOut.String())
		}
		load := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID, created.ID})
		snapshot, err := load(viewer.Match{})
		Expect(err).NotTo(HaveOccurred())
		m, _ := viewer.New(viewer.Options{Snapshot: snapshot, Load: load, Location: time.UTC, ZoneLabel: "UTC", Now: app.Now}).Update(tea.WindowSizeMsg{Width: 80, Height: 40})
		overlayFlags := []string{"-t", "mongo-outage", "-t", "checkout-latency"}

		Expect(snapshot.Timelines).To(HaveExactElements(HaveField("Name", "mongo-outage"), HaveField("Name", "checkout-latency")))
		Expect(snapshot.Sources).To(Equal([]string{"slack", "mongod", "grafana", "pagerduty"}))
		Expect(snapshot.Tags).To(Equal([]string{"latency", "election", "phase:detect"}))
		Expect(shownSeqs(m)).To(Equal(listedSeqs(ctx, overlayFlags...)))
		Expect(shownSeqs(submit(m, "s", "mongod"))).To(Equal(listedSeqs(ctx, append(overlayFlags, "--source", "mongod")...)))
	})

	It("turns down a tag that can't be one and loads its did-you-mean on tab", func(ctx SpecContext) {
		m := open(ctx)
		shown := shownSeqs(m)

		m, _ = m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
		for _, r := range "Election" {
			m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		Expect(cmd).To(BeNil())
		Expect(shownSeqs(m)).To(Equal(shown))
		Expect(m.View().Content).To(ContainSubstring("election"))

		m, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		Expect(cmd).NotTo(BeNil())
		m, _ = m.Update(cmd())

		Expect(shownSeqs(m)).To(Equal(listedSeqs(ctx, "--tag", "election")))
	})

	Describe("attachments", func() {
		var picture []byte

		BeforeEach(func(ctx SpecContext) {
			app.ReadFile = os.ReadFile
			var b bytes.Buffer
			Expect(png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 3)))).To(Succeed())
			picture = b.Bytes()
			path := filepath.Join(GinkgoT().TempDir(), "p99.png")
			Expect(os.WriteFile(path, picture, 0o600)).To(Succeed())
			Expect(run(ctx, "event", "add", "Latency spike", "--at", "2026-09-11T03:20:00Z", "--attach", path)).
				To(Equal(0), errOut.String())
		})

		It("reads every attachment on the timeline into what the viewer shows", func(ctx SpecContext) {
			snapshot, err := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID})(viewer.Match{})

			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.Attachments).To(HaveExactElements(HaveField("Filename", "p99.png")))
		})

		It("reads an attachment's image from its blob", func(ctx SpecContext) {
			snapshot, err := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID})(viewer.Match{})
			Expect(err).NotTo(HaveOccurred())

			content, err := timelinecmd.BlobReader(app.ReadFile, db)(snapshot.Attachments[0])

			Expect(err).NotTo(HaveOccurred())
			Expect(content).To(Equal(picture))
		})

		It("holds the store's debug text off stderr until the viewer has closed, under --debug", func(ctx SpecContext) {
			errOut.Reset()
			log := &clikit.DiagnosticLog{Debug: true, Now: clitest.TestNow, Stat: func(string) (fs.FileInfo, error) { return nil, fs.ErrNotExist }}
			logger, flush := timelinecmd.ViewerDiagnostics(log, &errOut)
			open := timelinecmd.OpenLoggingTo(clikit.Watching(app.OpenStoreReadOnly, log, &errOut), logger)

			_, err := timelinecmd.Loader(ctx, open, db, []string{timelineID})(viewer.Match{})

			Expect(err).NotTo(HaveOccurred())
			Expect(errOut.String()).To(BeEmpty(), "nothing reaches stderr while the viewer holds the screen")
			Expect(flush()).To(Succeed())
			Expect(errOut.String()).To(ContainSubstring("database opened"))
			Expect(log.Lines()).To(ContainElement(ContainSubstring(`"msg":"database opened"`)), "the diagnostic log takes the line as JSON")
		})

		DescribeTable("an image it cannot show",
			func(ctx SpecContext, readFile func(string) ([]byte, error), debug bool, logged func(hash string) types.GomegaMatcher) {
				snapshot, err := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID})(viewer.Match{})
				Expect(err).NotTo(HaveOccurred())
				a := snapshot.Attachments[0]
				errOut.Reset()
				log := &clikit.DiagnosticLog{Debug: debug, Now: clitest.TestNow}
				logger, flush := timelinecmd.ViewerDiagnostics(log, &errOut)
				m := tea.Model(viewer.New(viewer.Options{
					Snapshot: snapshot, Read: timelinecmd.BlobReader(readFile, db), Log: logger, Location: time.UTC, ZoneLabel: "UTC", Now: app.Now,
				}))

				m, read := m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
				for range snapshot.Events {
					if read != nil {
						break
					}
					m, read = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
				}
				Expect(read).NotTo(BeNil())
				read()
				Expect(errOut.String()).To(BeEmpty(), "nothing reaches stderr while the viewer holds the screen")

				Expect(flush()).To(Succeed())
				Expect(errOut.String()).To(logged(a.SHA256))
				if debug {
					Expect(log.Lines()).To(ContainElement(WithTransform(func(line []byte) string {
						var entry struct {
							Msg string `json:"msg"`
						}
						Expect(json.Unmarshal(line, &entry)).To(Succeed())
						return entry.Msg
					}, Equal("attachment image not shown"))), "the diagnostic log takes the line as JSON")
				}
			},
			Entry("is logged with its hash once the viewer has closed, under --debug, when its blob is unreadable",
				func(string) ([]byte, error) { return nil, fs.ErrNotExist }, true, loggedAtDebug),
			Entry("is logged with its hash under --debug when its blob does not decode",
				func(string) ([]byte, error) { return []byte("GIF89a not really"), nil }, true, loggedAtDebug),
			Entry("is kept off stderr without --debug",
				func(string) ([]byte, error) { return nil, fs.ErrNotExist }, false,
				func(string) types.GomegaMatcher { return BeEmpty() }),
		)
	})

	Describe("links", func() {
		var timelineIDs map[string]string

		BeforeEach(func(ctx SpecContext) {
			timelineIDs = map[string]string{}
			for _, name := range []string{"a", "b", "c"} {
				Expect(run(ctx, "timeline", "create", name, "--json")).To(Equal(0), errOut.String())
				var created struct {
					ID string `json:"id"`
				}
				Expect(json.Unmarshal(out.Bytes(), &created)).To(Succeed())
				timelineIDs[name] = created.ID
				Expect(run(ctx, "event", "add", "event in "+name, "--at", "2026-09-11T03:14:07Z", "-t", name)).To(Equal(0), errOut.String())
			}
			Expect(run(ctx, "event", "link", "a#1", "b#1", "--kind", "same_as")).To(Equal(0), errOut.String())
			Expect(run(ctx, "event", "link", "c#1", "a#1", "--kind", "led_to")).To(Equal(0), errOut.String())
		})

		end := func(name string) types.GomegaMatcher {
			return SatisfyAll(HaveField("TimelineName", name), HaveField("Seq", int64(1)), HaveField("Text", "event in "+name))
		}

		It("reads each link between two open timelines once, with both its ends", func(ctx SpecContext) {
			snapshot, err := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineIDs["a"], timelineIDs["b"]})(viewer.Match{})

			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.Links).To(HaveExactElements(
				HaveField("Link.Kind", timeline.LinkSameAs), HaveField("Link.Kind", timeline.LinkLedTo),
			))
			Expect(snapshot.Links).To(ContainElement(SatisfyAll(
				HaveField("Link.Kind", timeline.LinkSameAs), HaveField("From", end("a")), HaveField("To", end("b")),
			)))
		})

		It("reads the links into an open timeline from one that is not open", func(ctx SpecContext) {
			snapshot, err := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineIDs["a"]})(viewer.Match{})

			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.Links).To(HaveLen(2))
			Expect(snapshot.Links).To(ContainElement(SatisfyAll(HaveField("Link.Kind", timeline.LinkLedTo), HaveField("From", end("c")))))
		})
	})

	// Only the race detector catches a missing lock here; without -race this catches a deadlock.
	It("lets a read still running log while the viewer's diagnostics flush", func(ctx SpecContext) {
		logger, flush := timelinecmd.ViewerDiagnostics(&clikit.DiagnosticLog{Debug: true, Now: clitest.TestNow}, &errOut)
		done := make(chan struct{})
		go func() {
			defer close(done)
			for range 100 {
				logger.DebugContext(ctx, "attachment image not shown")
			}
		}()

		Expect(flush()).To(Succeed())
		<-done
	})

	It("never creates the database when it is gone before a refresh", func(ctx SpecContext) {
		load := timelinecmd.Loader(ctx, app.OpenStoreReadOnly, db, []string{timelineID})
		Expect(os.Remove(db)).To(Succeed())

		_, err := load(viewer.Match{})

		Expect(err).To(HaveOccurred())
		Expect(db).NotTo(BeAnExistingFile())
	})

	It("lets another coroner add an event while it is open, and shows it on refresh", func(ctx SpecContext) {
		m := open(ctx)

		Expect(run(ctx, "event", "add", "Replica lag alarm", "--at", "2026-09-11T03:30:00Z")).To(Equal(0), errOut.String())
		Expect(errOut.String()).NotTo(ContainSubstring("busy"))

		m, cmd := m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
		Expect(cmd).NotTo(BeNil())
		m, _ = m.Update(cmd())

		Expect(m.View().Content).To(ContainSubstring("Replica lag alarm"))
	})
})

var _ = DescribeTable("the viewer's match logs under the filter keys event list logs",
	func(f store.EventFilter) {
		m := viewer.Match{Sources: f.Sources, Tags: f.Tags, Contains: f.Contains}
		Expect(m.LogValue().Group()).To(Equal(clikit.FilterValue(f).Group()))
	},
	Entry("nothing narrowed", store.EventFilter{}),
	Entry("text only", store.EventFilter{Contains: "x"}),
	Entry("sources, tags and text", store.EventFilter{Sources: []string{"pagerduty"}, Tags: []string{"db"}, Contains: "x"}),
)

var _ = Describe("the attachment opener", func() {
	type opened struct {
		program, path string
		content       []byte
		modes         []fs.FileMode
	}

	var (
		parent string
		app    clikit.App
		calls  []opened
		open   func(string, []byte) error
		remove func() error
	)

	BeforeEach(func() {
		parent = GinkgoT().TempDir()
		calls = nil
		app = clikit.App{
			MkdirTemp: func(_, pattern string) (string, error) { return os.MkdirTemp(parent, pattern) },
			MkdirAll:  os.MkdirAll,
			WriteFile: os.WriteFile,
			RemoveAll: os.RemoveAll,
			OpenWith: func(_ context.Context, program, path string) error {
				content, err := os.ReadFile(filepath.Clean(path))
				Expect(err).NotTo(HaveOccurred())
				var modes []fs.FileMode
				for _, p := range []string{filepath.Dir(filepath.Dir(path)), filepath.Dir(path), path} {
					info, err := os.Stat(p)
					Expect(err).NotTo(HaveOccurred())
					modes = append(modes, info.Mode().Perm())
				}
				calls = append(calls, opened{program: program, path: path, content: content, modes: modes})

				return nil
			},
		}
		open, remove = timelinecmd.AttachmentOpener(GinkgoT().Context(), app, "xdg-open")
	})

	It("writes the file privately and opens it by its absolute path", func() {
		Expect(open("explain-analyze.txt", []byte("Seq Scan"))).To(Succeed())

		Expect(calls).To(HaveLen(1))
		c := calls[0]
		Expect(c.program).To(Equal("xdg-open"))
		Expect(filepath.IsAbs(c.path)).To(BeTrue())
		Expect(filepath.Base(c.path)).To(Equal("explain-analyze.txt"))
		Expect(filepath.Base(filepath.Dir(filepath.Dir(c.path)))).To(HavePrefix("coroner-"))
		Expect(c.modes).To(Equal([]fs.FileMode{0o700, 0o700, 0o600}))
		Expect(string(c.content)).To(Equal("Seq Scan"))
	})

	It("writes two opens of one name to two files", func() {
		Expect(open("a.txt", []byte("1"))).To(Succeed())
		Expect(open("a.txt", []byte("2"))).To(Succeed())

		Expect(calls).To(HaveLen(2))
		Expect(calls[0].path).NotTo(Equal(calls[1].path))
	})

	It("leaves nothing behind once removed, and opens nothing after", func() {
		Expect(open("a.txt", []byte("1"))).To(Succeed())
		dir := filepath.Dir(filepath.Dir(calls[0].path))

		Expect(remove()).To(Succeed())
		_, err := os.Stat(dir)
		Expect(err).To(MatchError(fs.ErrNotExist))

		Expect(open("b.txt", []byte("2"))).NotTo(Succeed())
		Expect(os.ReadDir(parent)).To(BeEmpty())
	})

	DescribeTable("refuses a name that is not one local file name",
		func(name string) {
			Expect(open(name, []byte("x"))).NotTo(Succeed())
			Expect(calls).To(BeEmpty())
			Expect(os.ReadDir(parent)).To(BeEmpty())
		},
		Entry("parent", "../x.txt"),
		Entry("nested", "a/b.txt"),
		Entry("the parent itself", ".."),
		Entry("empty", ""),
	)

	DescribeTable("fails without quoting the name or the directory",
		func(fail func(*clikit.App)) {
			fail(&app)
			open, remove = timelinecmd.AttachmentOpener(GinkgoT().Context(), app, "xdg-open")

			err := open("secret-name.txt", []byte("x"))
			if err == nil {
				err = remove()
			}

			Expect(err).To(MatchError(ContainSubstring("permission denied")))
			Expect(err.Error()).NotTo(ContainSubstring("secret-name"))
			Expect(err.Error()).NotTo(ContainSubstring(parent))
		},
		Entry("making the directory", func(a *clikit.App) {
			a.MkdirTemp = func(string, string) (string, error) { return "", permissionDenied(filepath.Join(parent, "coroner-1")) }
		}),
		Entry("making the file's directory", func(a *clikit.App) {
			a.MkdirAll = func(path string, _ fs.FileMode) error { return permissionDenied(path) }
		}),
		Entry("writing the file", func(a *clikit.App) {
			a.WriteFile = func(path string, _ []byte, _ fs.FileMode) error { return permissionDenied(path) }
		}),
		Entry("removing the directory", func(a *clikit.App) {
			a.RemoveAll = permissionDenied
		}),
	)

	It("fails an open by naming the program that failed", func() {
		app.OpenWith = func(context.Context, string, string) error { return errors.New("exit status 1") }
		open, _ = timelinecmd.AttachmentOpener(GinkgoT().Context(), app, "xdg-open")

		Expect(open("a.txt", []byte("x"))).To(MatchError("couldn't run xdg-open: exit status 1"))
	})

	DescribeTable("Opener picks the program that opens a file on this machine",
		func(goos string, env map[string]string, want string, wantOK bool) {
			program, ok := timelinecmd.Opener(goos, func(k string) (string, bool) { v, ok := env[k]; return v, ok })
			Expect(ok).To(Equal(wantOK))
			Expect(program).To(Equal(want))
		},
		Entry("macOS", "darwin", nil, "open", true),
		Entry("Linux on X11", "linux", map[string]string{"DISPLAY": ":0"}, "xdg-open", true),
		Entry("Linux on Wayland", "linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "xdg-open", true),
		Entry("Linux with no display", "linux", nil, "", false),
		Entry("Windows", "windows", nil, "", false),
		Entry("Plan 9", "plan9", nil, "", false),
		Entry("macOS over SSH", "darwin", map[string]string{"SSH_CONNECTION": "1 2 3 4"}, "", false),
		Entry("Linux over SSH", "linux", map[string]string{"SSH_TTY": "/dev/pts/1", "DISPLAY": ":0"}, "", false),
	)
})

func permissionDenied(path string) error {
	return &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
}
