package timeline_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/cli"
	"github.com/macintacos/coroner/internal/cli/clikit"
	"github.com/macintacos/coroner/internal/cli/clitest"
	timelinecmd "github.com/macintacos/coroner/internal/cli/timeline"
	"github.com/macintacos/coroner/internal/config"
	"github.com/macintacos/coroner/internal/store"
)

// unreadable is a terminal no spec expects a command to read keys from. It records a read
// rather than failing, since the read happens on bubbletea's input goroutine.
type unreadable struct {
	read atomic.Bool
}

func (u *unreadable) Read([]byte) (int, error) {
	u.read.Store(true)
	return 0, io.EOF
}

var _ = Describe("timeline list on a terminal", func() {
	var (
		out, errOut bytes.Buffer
		app         clikit.App
		env         map[string]string
		terminal    *unreadable
	)

	run := func(ctx SpecContext, a clikit.App, args ...string) int {
		GinkgoHelper()
		out.Reset()
		errOut.Reset()
		a.Args = args
		return cli.Run(ctx, a)
	}

	// pick runs timeline list on a terminal that types keys.
	pick := func(ctx SpecContext, keys string, args ...string) int {
		GinkgoHelper()
		in, typed := io.Pipe()
		DeferCleanup(typed.Close)
		go func() { _, _ = typed.Write([]byte(keys)) }()
		a := app
		a.In, a.InIsTTY, a.OutIsTTY = in, true, true
		return run(ctx, a, append([]string{"timeline", "list"}, args...)...)
	}

	// pickThenRepeat runs timeline list under --debug on a terminal that types keys, then types again
	// every 20 ms until the command returns: the picker's input goroutine may swallow the first byte
	// typed after it quits, so the viewer that opens next is sent its key until it reads one. A pipe
	// sends no window size, so the viewer draws nothing; the diagnostic log says what it read.
	pickThenRepeat := func(ctx SpecContext, keys, again string, args ...string) int {
		GinkgoHelper()
		in, typed := io.Pipe()
		DeferCleanup(typed.Close)
		done := make(chan struct{})
		go func() {
			_, err := typed.Write([]byte(keys))
			if err != nil {
				return
			}
			for {
				select {
				case <-done:
					return
				case <-time.After(20 * time.Millisecond):
					_, err = typed.Write([]byte(again))
					if err != nil {
						return
					}
				}
			}
		}()
		a := app
		a.In, a.InIsTTY, a.OutIsTTY = in, true, true

		code := run(ctx, a, append([]string{"timeline", "list", "--debug"}, args...)...)
		close(done)
		return code
	}

	current := func(ctx SpecContext) string {
		GinkgoHelper()
		Expect(run(ctx, app, "timeline", "list", "--json")).To(Equal(0), errOut.String())
		var listed struct {
			Timelines []struct {
				Name    string `json:"name"`
				Current bool   `json:"current"`
			} `json:"timelines"`
		}
		Expect(json.Unmarshal(out.Bytes(), &listed)).To(Succeed())
		for _, t := range listed.Timelines {
			if t.Current {
				return t.Name
			}
		}
		return ""
	}

	BeforeEach(func(ctx SpecContext) {
		ids := 0
		home := GinkgoT().TempDir()
		env = map[string]string{"HOME": home, "CORONER_DB": filepath.Join(home, "coroner.db")}
		terminal = &unreadable{}
		app = clitest.ScratchApp(home, &out, &errOut, clitest.SequentialIDs(&ids))
		app.In, app.LookupEnv = terminal, clitest.EnvOf(env)
		clitest.WriteMigratedDatabase(filepath.Join(home, "coroner.db"))

		for _, args := range [][]string{
			{"timeline", "create", "mongo-outage"},
			{"timeline", "create", "db-2-disk-full"},
			{"timeline", "use", "mongo-outage"},
			{"event", "add", "Primary stepped down", "--at", "2026-09-11T03:14:07Z", "-t", "db-2-disk-full"},
		} {
			Expect(run(ctx, app, args...)).To(Equal(0), errOut.String())
		}
	})

	It("makes the timeline picked with enter current, as timeline use does", func(ctx SpecContext) {
		Expect(pick(ctx, "j\r")).To(Equal(0), errOut.String())

		Expect(run(ctx, app, "status", "--json")).To(Equal(0), errOut.String())
		Expect(out.String()).To(MatchRegexp(`"name":\s*"db-2-disk-full"`))
		Expect(out.String()).To(MatchRegexp(`"selected_by":\s*"use"`))
	})

	It("stores the pick and warns that CORONER_TIMELINE still selects its timeline", func(ctx SpecContext) {
		env["CORONER_TIMELINE"] = "mongo-outage"

		Expect(pick(ctx, "j\r")).To(Equal(0), errOut.String())

		Expect(errOut.String()).To(ContainSubstring(`CORONER_TIMELINE="mongo-outage"`))
		Expect(current(ctx)).To(Equal("db-2-disk-full"))
	})

	It("makes the timeline picked current when it is renamed while the picker waits", func(ctx SpecContext) {
		in, typed := io.Pipe()
		DeferCleanup(typed.Close)
		renamer := app
		var renameErr bytes.Buffer
		renamer.Out, renamer.Err = io.Discard, &renameErr
		renamer.Args = []string{"timeline", "edit", "db-2-disk-full", "--name", "db-2-disk-full-renamed"}
		renamed := make(chan int, 1)
		go func() {
			_, _ = typed.Write([]byte("j"))
			renamed <- cli.Run(ctx, renamer)
			_, _ = typed.Write([]byte("\r"))
		}()
		a := app
		a.In, a.InIsTTY, a.OutIsTTY = in, true, true

		Expect(run(ctx, a, "timeline", "list")).To(Equal(0), errOut.String())
		Expect(<-renamed).To(Equal(0), renameErr.String())
		Expect(current(ctx)).To(Equal("db-2-disk-full-renamed"))
	})

	It("logs the timelines it read and the one picked under --debug", func(ctx SpecContext) {
		Expect(run(ctx, app, "timeline", "edit", "db-2-disk-full", "--title", "PICKED-TITLE-q7v2")).To(Equal(0), errOut.String())

		Expect(pick(ctx, "j\r", "--debug")).To(Equal(0), errOut.String())

		logged, err := os.ReadFile(config.DiagnosticLogPath(env["CORONER_DB"]))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(logged)).To(SatisfyAll(
			ContainSubstring(`"msg":"records read"`),
			ContainSubstring(`"msg":"timeline picked","command":"coroner timeline list","timeline":"db-2-disk-full"`),
			Not(ContainSubstring("PICKED-TITLE-q7v2")),
		))
	})

	It("logs the timeline picked as the current timeline set, as timeline use does", func(ctx SpecContext) {
		Expect(pick(ctx, "j\r")).To(Equal(0), errOut.String())

		logged, err := os.ReadFile(config.DiagnosticLogPath(env["CORONER_DB"]))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(logged)).To(MatchRegexp(`"msg":"current timeline set","command":"coroner timeline list","timeline_id":"[^"]+"`))
	})

	It("changes nothing when q leaves", func(ctx SpecContext) {
		Expect(pick(ctx, "jq")).To(Equal(0), errOut.String())
		Expect(current(ctx)).To(Equal("mongo-outage"))
	})

	It("exits 130 and changes nothing on ctrl+c", func(ctx SpecContext) {
		Expect(pick(ctx, "j\x03")).To(Equal(130))
		Expect(current(ctx)).To(Equal("mongo-outage"))
	})

	Describe("viewing with v", func() {
		BeforeEach(func(ctx SpecContext) {
			Expect(run(ctx, app, "event", "add", "Election storm began", "--at", "2026-09-11T03:10:00Z", "-t", "mongo-outage")).
				To(Equal(0), errOut.String())
		})

		// viewed is the counts of the records read logged after the picker's v: the viewer's snapshot.
		viewed := func() string {
			GinkgoHelper()
			logged, err := os.ReadFile(config.DiagnosticLogPath(env["CORONER_DB"]))
			Expect(err).NotTo(HaveOccurred())
			_, afterPick, found := strings.Cut(string(logged), `"msg":"timelines picked to view"`)
			Expect(found).To(BeTrue())
			return regexp.MustCompile(`"counts":\{"timelines":\d+,"events":\d+`).FindString(afterPick)
		}

		It("opens the viewer on the timeline under the cursor with v and changes nothing", func(ctx SpecContext) {
			Expect(pickThenRepeat(ctx, "jv", "q")).To(Equal(0), errOut.String())

			Expect(viewed()).To(HaveSuffix(`"timelines":1,"events":1`))
			Expect(current(ctx)).To(Equal("mongo-outage"))
		}, NodeTimeout(10*time.Second))

		It("opens the marked timelines as one view with v", func(ctx SpecContext) {
			Expect(pickThenRepeat(ctx, " j v", "q")).To(Equal(0), errOut.String())

			Expect(viewed()).To(HaveSuffix(`"timelines":2,"events":2`))
		}, NodeTimeout(10*time.Second))

		It("opens a saved overlay with v", func(ctx SpecContext) {
			Expect(run(ctx, app, "overlay", "create", "both", "-t", "mongo-outage", "-t", "db-2-disk-full")).To(Equal(0), errOut.String())

			Expect(pickThenRepeat(ctx, "Gv", "q")).To(Equal(0), errOut.String())

			Expect(viewed()).To(HaveSuffix(`"timelines":2,"events":2`))
		}, NodeTimeout(10*time.Second))

		It("fails before the viewer opens when the timeline picked is deleted while the picker waits", func(ctx SpecContext) {
			in, typed := io.Pipe()
			DeferCleanup(typed.Close)
			deleter := app
			var deleteErr bytes.Buffer
			deleter.Out, deleter.Err = io.Discard, &deleteErr
			deleter.Args = []string{"timeline", "delete", "db-2-disk-full", "--yes"}
			deleted := make(chan int, 1)
			go func() {
				_, _ = typed.Write([]byte("j"))
				deleted <- cli.Run(ctx, deleter)
				_, _ = typed.Write([]byte("v"))
			}()
			a := app
			a.In, a.InIsTTY, a.OutIsTTY = in, true, true

			Expect(run(ctx, a, "timeline", "list")).To(Equal(3), errOut.String())
			Expect(<-deleted).To(Equal(0), deleteErr.String())
			Expect(errOut.String()).To(ContainSubstring("deleted"))
		}, NodeTimeout(10*time.Second))

		It("exits 130 on ctrl+c in the viewer it opened", func(ctx SpecContext) {
			Expect(pickThenRepeat(ctx, "jv", "\x03")).To(Equal(130))
		}, NodeTimeout(10*time.Second))

		It("logs the timelines picked to view under --debug", func(ctx SpecContext) {
			Expect(pickThenRepeat(ctx, " j v", "q")).To(Equal(0), errOut.String())

			logged, err := os.ReadFile(config.DiagnosticLogPath(env["CORONER_DB"]))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(logged)).To(MatchRegexp(`"msg":"timelines picked to view","command":"coroner timeline list","timeline_ids":\["[^"]+","[^"]+"\]`))
		}, NodeTimeout(10*time.Second))
	})

	DescribeTable("prints the plain list without reading keys when a format is asked for or input is turned off",
		func(ctx SpecContext, noInputEnv string, args ...string) {
			env["CORONER_NO_INPUT"] = noInputEnv
			a := app
			a.InIsTTY, a.OutIsTTY = true, true

			Expect(run(ctx, a, append([]string{"timeline", "list"}, args...)...)).To(Equal(0), errOut.String())
			Expect(out.String()).To(ContainSubstring("db-2-disk-full"))
			Expect(terminal.read.Load()).To(BeFalse())
		},
		Entry("--json", "", "--json"),
		Entry("--format text", "", "--format", "text"),
		Entry("--no-input", "", "--no-input"),
		Entry("CORONER_NO_INPUT", "1"),
	)

	It("prints the plain hint without reading keys when there are no timelines", func(ctx SpecContext) {
		env["CORONER_DB"] = filepath.Join(GinkgoT().TempDir(), "empty.db")
		a := app
		a.InIsTTY, a.OutIsTTY = true, true

		Expect(run(ctx, a, "timeline", "list")).To(Equal(0), errOut.String())
		Expect(errOut.String()).To(ContainSubstring("No timelines yet"))
		Expect(terminal.read.Load()).To(BeFalse())
	})

	It("reads each timeline's event count and last event for the picker", func(ctx SpecContext) {
		for _, args := range [][]string{
			{"timeline", "create", "api-latency"},
			{"event", "add", "p99 latency alert", "--at", "2026-09-11T10:05:00Z", "-t", "api-latency"},
			{"event", "add", "Deploy rolled back", "--at", "2026-09-11T10:30:00Z", "-t", "api-latency"},
			{"event", "add", "Deploy started", "--at", "2026-09-11T09:55:00Z", "-t", "api-latency"},
		} {
			Expect(run(ctx, app, args...)).To(Equal(0), errOut.String())
		}
		s, err := store.Open(ctx, env["CORONER_DB"])
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(s.Close)

		rows, err := timelinecmd.ReadRows(ctx, s)

		Expect(err).NotTo(HaveOccurred())
		type summary struct {
			name   string
			events int
			last   string
		}
		summaries := make([]summary, 0, len(rows))
		for _, row := range rows {
			last := ""
			if row.Last != nil {
				last = row.Last.Text
			}
			summaries = append(summaries, summary{row.Timeline.Name, row.EventCount, last})
		}
		Expect(summaries).To(Equal([]summary{
			{"mongo-outage", 0, ""},
			{"db-2-disk-full", 1, "Primary stepped down"},
			{"api-latency", 3, "Deploy rolled back"},
		}))
	})
})
