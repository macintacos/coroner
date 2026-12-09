# Viewer rules

*Audience: coding agents whose change `AGENTS.md` routes here.*

1. **The viewer never holds the database open:** it reads only through `Options.Load`,
   which opens the store, reads in deferred transactions and closes it on every call.
   Never keep a `*store.Store`, a connection or a transaction in the model, and never read
   while rendering: an agent keeps running `coroner event add` while a person watches. It
   notices a change by checking the size and modification time of the files
   `Options.Watch` names, the database and its `-wal`, never its `-shm`, which every read
   writes, through `Options.Stat` in a command; a check opens nothing, and only a change
   calls `Load`. Never watch through `PRAGMA data_version`, which needs a held connection.
   The `viewer-no-store` depguard rule in [`.golangci.yml`](../../.golangci.yml) fails any
   non-test viewer file that imports `internal/store`. The timeline picker reads nothing
   itself: its rows arrive in `PickOptions`, read from a store the command closes before
   the picker opens.
2. **Filtering re-queries the store; search reads the snapshot:** a filter key changes the
   viewer's `Match` and calls `Load`, so the viewer keeps exactly the events
   `coroner event list` keeps with the same flags. The timeline keys (`1`–`9`, `0`) change
   `Match.Timelines`, always a subset of the opened timelines' ids, and call `Load` too.
   Never filter or sort events in memory. The filter prompts' suggestions and did-you-mean
   read `Snapshot.Sources` and `Snapshot.Tags`, the timelines' names every `Load` reads
   whole, never the events. A source or tag the domain grammar rejects is turned down
   before `Load`, by the same `timeline` rule `Load` checks; a valid one no event carries
   loads, and the did-you-mean then checks it against the new snapshot's names. Search
   looks through the loaded snapshot, the listed events' text and their annotations'
   bodies, with no store query, and never hides or reorders events. Folding copies
   presents the loaded events and never drops one, unlike a filter: `=` changes only how
   many rows show them; search, jump and `l` land a folded copy on its row; and a folded
   copy still counts in the legend. The picker's `/` narrows its timeline rows in memory,
   which filters no events. The legend's counts are `Snapshot.EventCounts`, which `Load`
   reads with one grouped count in its transaction under the match's sources, tags and
   text over every opened timeline, so a hidden timeline keeps its count.
3. **Order and gaps come from the domain:** events arrive in `timeline.CompareEvents`
   order, and the list's gaps and the strip's silences come from `timeline.Gaps`. Never
   compute either in the view. The strip's lanes share one axis, which spaces events by
   the time between their starts and reserves no label room; each strip lays out one axis.
   Day headings come from `timetext`'s `Reading.Day`, the day an event's instant falls on,
   so they follow domain order.
4. **Color never carries meaning alone:** evidence and comments, gaps, day breaks, the
   current timeline, an overlay's timelines and the cursor each have a glyph or word as
   well, so `NO_COLOR` and `--no-color` lose nothing. Use the 16 ANSI colors, which the
   terminal's theme picks shades for.
5. **The screen is pinned by goldens:** `testdata/*.golden` hold `View()` in
   America/New_York, with a fixed clock and escape sequences stripped, at 80×20, or at
   80×24 for the strip's `strip*.golden`, but at 80×30 for `strip-lanes.golden`, or at
   120×24 for `pills.golden`, `overlay-folded.golden`, `overlay-unfolded.golden` and
   `detail-120.golden`, or at 60×20 and 80×24 for `icons-*.golden`, the INC-7314 checkout
   screen in each set. Rewrite them only with `go test ./internal/viewer -update`, and
   read the diff before committing it.
6. **Images leave only through `tea.Raw`, and only once the terminal has answered:** the
   renderer drops escape sequences in `View()`. `graphics.Transmit` and `graphics.Place`
   go out through `tea.Raw`, and the image then shows through `graphics.Cells`,
   placeholder text the renderer redraws like any other. Send nothing before the reply to
   the attributes query `Init` sends: until the terminal reads the first frame it is on
   its main screen, and an image sent there never shows on the alternate one. An image
   attachment's bytes are read through `Options.Read` in a command, one at a time across
   the pane's event, the cursor row's event with its annotations and its folded copies,
   never while rendering, and the viewer decodes them for its own protocol in that
   command. A queued read for an event the cursor has left is dropped, and a revisit
   queues it again. An attachment that cannot be read or shown is its line, the attachment
   icon and `name · size`, never an error. Only `internal/graphics` decides which
   terminals and which attachments show images; `Terminal` turns them off without color,
   so a caller never repeats that rule.
7. **Stored text is shown, never sent:** every stored free-text string — event and
   annotation text, URLs, authors, timeline titles, refs, attachment filenames — reaches
   the screen through `printable`, `oneLine` or `graphics.Caption.String()`, which show
   controls and escape sequences as Go escapes (`\x1b`, `\u009b`) through
   `graphics.Visible`, the mapping `clikit.WriteEscaped` uses too. Never write one
   unescaped. Timeline, source and tag names are grammar-checked
   (`timeline.ValidateTimelineName`, `ValidateSourceName`, `ValidateTag`), and a command
   the viewer shows for copying quotes a name with `shellQuote` and nothing else. Names
   are shown escaped anyway, and a new place that shows one does the same: a pill shows
   its text through `oneLine`, so sources, tags and link targets reach the screen escaped;
   `Model.show` builds the short names from `oneLine` names, which the rows, strip, legend
   and overview show; and the meta line escapes the full name.
8. **The detail wraps once per width:** `detailCache` holds the pane's events' and
   annotations' wrapped lines at the pane's inner width, or the overview's at the
   window's, rebuilt when the snapshot or that width changes. Each event wraps at most
   once per detail width, the first time the pane or the overview shows it, and later
   cursor moves read the cache. Never wrap in `View()`, and never pre-wrap every event.
   The overview's lines are rebuilt in `render()` only, and its annotations on the whole
   timeline wrap through the same `detailCache`. Search marks are laid over the cached
   lines when the pane's or the overview's lines are built, never written into the cache.
9. **A link reads through `linkLabel`:** `Snapshot.Links` holds each link once with both
   its ends, read in `Load`'s transaction, and `linkLabel` in `internal/viewer/links.go`
   is the only place a link's relation and its target's short name become text. The detail
   and the status line name a link through it, except the status line for a target whose
   timeline is not open, which names it in full, as `-t` takes it. A copy's mark on its
   row reads through `linkLabel` too; a folded row's pills name the other members'
   timelines by short name, as the timeline column does.
10. **Icons come from `internal/icons`:** the viewer draws every icon through
    `Options.Icons`, the `icons.Set` its caller picks, never a literal emoji or glyph. It
    draws a pill only through `pill`, or `label` for a row's pills without an icon, in
    `internal/viewer/render.go`, in reverse video of the default colours, never a colour
    slot as its ground.
11. **An attachment leaves the viewer only through `Options.Open`:** `o` reads it through
    `Options.Read` and hands it to `Options.Open` in a command, never while rendering.
    `openable` in `internal/viewer/attachments.go` is the one allowlist of kinds `o`
    opens, checked by extension and stored type together, and again against the type
    sniffed from the content once read, since an import records whatever type its file
    claims; `openName` is the one place a stored filename becomes a file's name. Any other
    kind, or a nil `Open`, as over SSH or on Linux with no graphical display, gets the
    `coroner attachment export` command, quoted with `shellQuote`. The `Open` that
    `timeline view` builds writes into a directory only the user can read, opens the
    file's absolute path with `open` or `xdg-open`, never through a shell, and removes the
    directory when the viewer closes.
