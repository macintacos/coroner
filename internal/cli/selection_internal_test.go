package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"regexp"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	"github.com/macintacos/coroner/internal/cli/clikit"
	"github.com/macintacos/coroner/internal/cli/clitest"
	"github.com/macintacos/coroner/internal/store"
	"github.com/macintacos/coroner/internal/timeline"
)

var _ = Describe("timeline selection", func() {
	const alphaID = "0199a1b2-0000-7000-8000-000000000001"

	var (
		app clikit.App
		db  string
		s   *store.Store
	)

	run := func(ctx SpecContext, args ...string) {
		GinkgoHelper()
		a := app
		a.Args = append([]string{"--db", db}, args...)
		Expect(Run(ctx, a)).To(Equal(0), strings.Join(args, " "))
	}

	nameEach := func(timelines []timeline.Timeline) []string {
		var named []string
		for _, t := range timelines {
			named = append(named, t.Name)
		}
		return named
	}

	// selected returns the names of the timelines in, env or the current timeline select, and
	// the layer that selected them.
	selected := func(ctx context.Context, in clikit.TimelineInput, env map[string]string) ([]string, clikit.SelectedBy, error) {
		sel, err := clikit.SelectTimelines(ctx, slog.New(slog.DiscardHandler), s, in, clitest.EnvOf(env))
		if err != nil || sel.By == "" {
			return nil, sel.By, err
		}
		timelines, err := sel.All(ctx, s)
		return nameEach(timelines), sel.By, err
	}

	// required returns the error a command that needs a timeline fails with when no layer
	// selects one.
	required := func(ctx context.Context, env map[string]string) error {
		sel, err := clikit.SelectTimelines(ctx, slog.New(slog.DiscardHandler), s, clikit.TimelineInput{}, clitest.EnvOf(env))
		if err != nil {
			return err
		}
		_, err = sel.One(ctx, s)
		return err
	}

	deleteTimelines := func(ctx SpecContext) {
		for _, name := range []string{"alpha", "beta", "gamma"} {
			run(ctx, "timeline", "delete", name, "--yes")
		}
	}

	var (
		seeded    clitest.SeededHome
		seededIDs int
	)

	BeforeEach(func(ctx SpecContext) {
		ids := 0
		home := GinkgoT().TempDir()
		db = filepath.Join(home, "coroner.db")
		app = clitest.ScratchApp(home, io.Discard, io.Discard, clitest.SequentialIDs(&ids))
		app.In = strings.NewReader("")
		seeded.Into(home, func() {
			clitest.WriteMigratedDatabase(db)
			for _, args := range [][]string{
				{"timeline", "create", "alpha"},
				{"timeline", "create", "beta"},
				{"timeline", "create", "gamma"},
				{"timeline", "use", "gamma"},
				{"overlay", "create", "o", "-t", "beta", "-t", "alpha"},
			} {
				run(ctx, args...)
			}
			seededIDs = ids
		})
		ids = seededIDs

		var err error
		s, err = store.Open(ctx, db)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(s.Close)
	})

	Describe("against the store", func() {
		DescribeTable("selects by the first layer that names a timeline",
			func(ctx SpecContext, in clikit.TimelineInput, env map[string]string, noCurrent bool, want []string, wantBy clikit.SelectedBy) {
				if noCurrent {
					run(ctx, "timeline", "use", "--clear")
				}

				got, by, err := selected(ctx, in, env)

				Expect(err).NotTo(HaveOccurred())
				Expect(got).To(Equal(want))
				Expect(by).To(Equal(wantBy))
			},
			Entry("the flag over the variable and the stored timeline", clikit.TimelineInput{Names: []string{"alpha"}},
				map[string]string{"CORONER_TIMELINE": "beta"}, false, []string{"alpha"}, clikit.SelectedByFlag),
			Entry("the variable over the stored timeline",
				clikit.TimelineInput{}, map[string]string{"CORONER_TIMELINE": "beta"}, false, []string{"beta"}, clikit.SelectedByEnv),
			Entry("the stored timeline under an empty variable",
				clikit.TimelineInput{}, map[string]string{"CORONER_TIMELINE": ""}, false, []string{"gamma"}, clikit.SelectedByUse),
			Entry("nothing when no layer names one", clikit.TimelineInput{}, nil, true, []string(nil), clikit.SelectedBy("")),
			Entry("nothing under guard, past the variable and the stored timeline",
				clikit.TimelineInput{Rule: clikit.TimelineRule{Guard: true}}, map[string]string{"CORONER_TIMELINE": "beta"}, false,
				[]string(nil), clikit.SelectedBy("")),
		)

		DescribeTable("never falls through a layer naming a missing timeline",
			func(ctx SpecContext, flag []string, env map[string]string, message string) {
				_, _, err := selected(ctx, clikit.TimelineInput{Names: flag}, env)

				Expect(err).To(HaveField("Kind", clikit.KindTimelineNotFound))
				Expect(err).To(HaveField("Message", message))
			},
			Entry("-t", []string{"missing"}, map[string]string{"CORONER_TIMELINE": "beta"}, `-t "missing": no such timeline`),
			Entry("CORONER_TIMELINE", nil, map[string]string{"CORONER_TIMELINE": "missing"},
				`CORONER_TIMELINE="missing": no such timeline`),
		)

		It("reads one timeline for a name and its id given together on a command that reads several",
			func(ctx SpecContext) {
				got, _, err := selected(ctx, clikit.TimelineInput{Names: []string{"alpha", alphaID}}, nil)

				Expect(err).NotTo(HaveOccurred())
				Expect(got).To(Equal([]string{"alpha"}))
			})

		It("reads an overlay's timelines in its order", func(ctx SpecContext) {
			got, _, err := selected(ctx, clikit.TimelineInput{Overlay: new("o")}, nil)

			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(Equal([]string{"beta", "alpha"}))
		})

		It("fails timeline_not_found on an overlay whose timelines were all deleted", func(ctx SpecContext) {
			run(ctx, "timeline", "create", "delta")
			run(ctx, "overlay", "create", "gone", "-t", "delta")
			run(ctx, "timeline", "delete", "delta", "--yes")

			_, _, err := selected(ctx, clikit.TimelineInput{Overlay: new("gone")}, nil)

			Expect(err).To(HaveField("Kind", clikit.KindTimelineNotFound))
			Expect(err).To(HaveField("Message", "overlay `gone` reads no timelines: each one was deleted"))
		})

		It("fails overlay_not_found", func(ctx SpecContext) {
			_, _, err := selected(ctx, clikit.TimelineInput{Overlay: new("missing")}, nil)

			Expect(err).To(HaveField("Kind", clikit.KindOverlayNotFound))
			Expect(err).To(HaveField("Message", `no overlay is named "missing"`))
		})

		DescribeTable("timeline_required hints",
			func(ctx SpecContext, empty bool, more int, want string) {
				run(ctx, "timeline", "use", "--clear")
				if empty {
					deleteTimelines(ctx)
				}
				for i := range more {
					run(ctx, "timeline", "create", fmt.Sprintf("t%02d", i))
				}

				err := required(ctx, nil)

				failure, ok := errors.AsType[*clikit.Error](err)
				Expect(ok).To(BeTrue(), "%v", err)
				Expect(failure.Kind).To(Equal(clikit.KindTimelineRequired))
				Expect(failure.Message).To(Equal("no timeline selected"))
				first, _, _ := strings.Cut(failure.Hint, "\n")
				Expect(first).To(Equal(want))
			},
			Entry("lists up to 10 timelines", false, 0, "Timelines: alpha, beta, gamma"),
			Entry("counts the rest past 10", false, 9,
				"Timelines: alpha, beta, gamma, t00, t01, t02, t03, t04, t05, t06, and 2 more"),
			Entry("names coroner timeline create when there are none", true, 0,
				"Run 'coroner timeline create <name>' to create one."),
		)

		DescribeTable("names coroner timeline create on an empty database",
			func(ctx SpecContext, args ...string) {
				deleteTimelines(ctx)

				failure := executeError(ctx, app, append([]string{"--db", db}, args...)...)

				Expect(failure.Kind).To(Equal(clikit.KindTimelineRequired))
				Expect(failure.Hint).To(Equal("Run 'coroner timeline create <name>' to create one."))
			},
			Entry("event add", "event", "add", "x", "--at", "2026-09-10T14:02:00Z"),
			Entry("annotation add", "annotation", "add", "hi", "--kind", "comment"),
			Entry("event list", "event", "list"),
		)
	})

	DescribeTable("refuses before the store opens",
		func(ctx SpecContext, args []string, message string) {
			failure := flagError(ctx, args)

			Expect(failure.Kind).To(Equal(clikit.KindUsage))
			Expect(failure.Message).To(Equal(message))
		},
		Entry("an empty -t", []string{"event", "view", "1", "-t", ""}, "-t must not be empty"),
		Entry("an empty --overlay", []string{"event", "list", "--overlay", ""}, "--overlay must not be empty"),
		Entry("--overlay with -t", []string{"event", "list", "--overlay", "o", "-t", "alpha"},
			"--overlay and -t both select timelines"),
		Entry("a timeline argument with -t", []string{"timeline", "view", "alpha", "-t", "beta"},
			"pass either a timeline name or id, or -t"),
		Entry("--overlay with -t on timeline view", []string{"timeline", "view", "--overlay", "o", "-t", "alpha"},
			"--overlay and -t both select timelines"),
		Entry("a timeline argument with --overlay", []string{"timeline", "view", "alpha", "--overlay", "o"},
			"pass either a timeline name or id, or --overlay"),
		Entry("two timelines on a command that reads one", []string{"event", "view", "1", "-t", "alpha", "-t", "beta"},
			"-t is given 2 different values, and coroner event view acts on one timeline"),
	)

	It("counts a name and its id as two values on a command that reads one, before the store opens",
		func(ctx SpecContext) {
			failure := flagError(ctx, []string{"event", "view", "1", "-t", "alpha", "-t", alphaID})

			Expect(failure.Kind).To(Equal(clikit.KindUsage))
		})

	DescribeTable("refuses several timelines for a format that prints one",
		func(ctx SpecContext, args []string, writes bool) {
			file := filepath.Join(filepath.Dir(db), "x.svg")
			if writes {
				args = append(args, "-o", file)
			}

			failure := executeError(ctx, app, append([]string{"--db", db, "-t", "alpha", "-t", "beta"}, args...)...)

			Expect(failure.Kind).To(Equal(clikit.KindUsage))
			Expect(file).NotTo(BeAnExistingFile())
		},
		Entry("timeline view --json", []string{"timeline", "view", "--json"}, false),
		Entry("timeline export --format svg", []string{"timeline", "export", "--format", "svg"}, true),
	)

	It("names --overlay when an overlay selects several timelines for a format that prints one", func(ctx SpecContext) {
		file := filepath.Join(filepath.Dir(db), "x.svg")

		failure := executeError(ctx, app, "--db", db, "timeline", "export", "--overlay", "o", "--format", "svg", "-o", file)

		Expect(failure.Kind).To(Equal(clikit.KindUsage))
		Expect(failure.Message).To(ContainSubstring("--overlay selects 2"))
		Expect(file).NotTo(BeAnExistingFile())
	})

	It("names --overlay when an overlay selects several timelines for timeline view --json", func(ctx SpecContext) {
		failure := executeError(ctx, app, "--db", db, "timeline", "view", "--overlay", "o", "--json")

		Expect(failure.Kind).To(Equal(clikit.KindUsage))
		Expect(failure.Message).To(ContainSubstring("--overlay selects 2"))
		Expect(failure.Hint).To(ContainSubstring("'coroner event list --overlay <name> --json'"))
	})

	It("names in the count hint exactly the commands that read several timelines", func(ctx SpecContext) {
		var several []string
		walkCommands(NewRoot(ctx, app), func(cmd *cobra.Command) {
			if clikit.RuleOf(cmd).Several {
				several = append(several, "'"+cmd.CommandPath()+"'")
			}
		})
		Expect(several).NotTo(BeEmpty())

		failure := flagError(ctx, []string{"event", "view", "1", "-t", "alpha", "-t", "beta"})

		Expect(regexp.MustCompile(`'coroner [^']+'`).FindAllString(failure.Hint, -1)).To(ConsistOf(several))
	})

	It("refuses svg for several timelines before reading events", func(ctx SpecContext) {
		run(ctx, "event", "add", "deploy", "-t", "alpha")
		run(ctx, "event", "add", "rollback", "-t", "beta")
		raw, err := sql.Open("sqlite", db)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(raw.Close)
		_, err = raw.ExecContext(ctx, "DROP TABLE event")
		Expect(err).NotTo(HaveOccurred())

		failure := executeError(ctx, app, "--db", db, "timeline", "export", "-t", "alpha", "-t", "beta",
			"--format", "svg", "-o", filepath.Join(filepath.Dir(db), "x.svg"))

		Expect(failure.Kind).To(Equal(clikit.KindUsage))
	})

	DescribeTable("reads each command's timeline rule from its annotations",
		func(ctx SpecContext, path string, want clikit.TimelineRule) {
			cmd, _, err := NewRoot(ctx, app).Find(strings.Fields(path))
			Expect(err).NotTo(HaveOccurred())

			want.Command = "coroner " + path
			Expect(clikit.RuleOf(cmd)).To(Equal(want))
		},
		Entry("event list", "event list", clikit.TimelineRule{Several: true}),
		Entry("timeline export", "timeline export", clikit.TimelineRule{Several: true, OneFormats: []clikit.Format{clikit.FormatSVG}}),
		Entry("timeline view", "timeline view",
			clikit.TimelineRule{Several: true, Positional: true, OneFormats: []clikit.Format{clikit.FormatJSON}}),
		Entry("import", "import", clikit.TimelineRule{Guard: true}),
		Entry("overlay create", "overlay create", clikit.TimelineRule{Several: true}),
		Entry("event view", "event view", clikit.TimelineRule{}),
	)

	It("reads a write command's timeline field as -t's values, each once", func() {
		Expect(clikit.TimelineInputOf(clikit.FieldValues{"timeline": {"alpha", "beta", "alpha"}})).
			To(Equal(clikit.TimelineInput{Names: []string{"alpha", "beta"}}))
	})
})
