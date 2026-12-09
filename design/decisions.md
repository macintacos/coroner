# Decisions

*Audience: coding agents changing how coroner looks or reads to people, and the maintainer
who sets its design direction.*

Open items first, then the log, newest first.

## Open: where the code still differs

- **Control boundaries miss the 3:1 floor.** Inputs and buttons on the HTML export draw
  their edge in `rule`, which sits at 1.2 to 1.5:1 on `paper` and `surface` in both
  themes, under the 3:1 that non-text UI needs. Grid lines can stay at `rule`; control
  edges need a role of their own that clears 3:1, held there by
  `internal/export/theme_internal_test.go`.
- **Export palette.** `viewerTokens()` in `internal/export/theme.go` takes the chosen
  values, then `accent` becomes a non-text role held to 3:1 rather than 4.5:1, and
  `viewer.css` draws links in `ink` with an `accent` underline.

  | Token | Light | Dark |
  | --- | --- | --- |
  | `paper` | `#fbf8f2` | `#0c0a08` |
  | `surface` | `#f1ece2` | `#17130f` |
  | `selected` | `#f8e7f5` | `#261428` |
  | `ink` | `#1d1915` | `#f4efe7` |
  | `muted` | `#5c544a` | `#ab9f90` |
  | `rule` | `#e0d8cb` | `#2d2720` |
  | `accent` | `#d21afd` | `#d21afd` |

  In the previews these held `ink` at 14.7:1 or more, `muted` at 6.2:1 or more, and every
  source colour at 3.9:1 or more on every background, with `accent` at 3.3:1 in light and
  4.3:1 in dark.
- **Shape, depth and motion.** `viewer.css` moves its radii to 3, 6 and 12px, gives the
  timeline frame and the event detail panel depth, puts Berkeley Mono first in
  `--font-mono`, and adds `--dur-state` (240 ms) with ease-out to every state change, off
  under reduced motion.
- **Keys on the export page.** `viewer.js` gains `j`/`k`, `/`, `?` and `esc`, shows each
  control's key on the control, hides the hints behind a setting and on touch screens.
- **Strip under a filter.** The strip under a filter still labels the matches' silences,
  which the list no longer shows; whether it should follow the list is undecided. Filed as
  [EXC-2574](https://linear.app/macintacos/issue/EXC-2574/decide-whether-the-strip-follows-the-list-under-a-filter).
- **Key list at 60 columns.** The full help takes 76 columns; at 60 bubbles' help cuts its
  third column (filters, tab, `?`, `q`, ctrl+c) with `…`. Whether it scrolls, as the
  overview does, or stacks its columns is undecided. Filed as
  [EXC-2573](https://linear.app/macintacos/issue/EXC-2573/fit-the-full-key-list-at-60-columns).
- **Command output.** On a colour terminal, `Output.Notify()` in
  `internal/cli/clikit/output.go` marks each change with ✓ and each next command with →,
  and `WriteError()` in `internal/cli/clikit/errors.go` frames the error. The change goes
  through [the command checklist](../docs/contributing/command-checklist.md), and docs
  pages that show this output under a `console` prompt change with it.
- **Docs site.** `zensical.toml` takes its palette from the export's tokens.

## 2026-12-08: the strip's top edge

Settled while setting the time strip apart from the event list
([EXC-2580](https://linear.app/macintacos/issue/EXC-2580/separate-the-time-strip-from-the-event-list)).
The conventions are in `patterns.md` § [Strip](patterns.md#strip).

- **Edge:** the strip's day row is its top edge: a `─` rule across the window in the
  default foreground, each day's label set into it a space either side, where the label
  already sat. With lanes the rule runs across the lanes' gutter too. The strip keeps its
  rows, so the list and the pane lose none, and two timelines keep their lanes at 80×24.
  Chosen over a rule of its own above the day row, plain or titled `── time ──`, which
  takes a row at every size, drops two timelines' lanes at 80×24 under the 15 rows of
  [strip lanes](#2026-12-08-strip-lanes), and under a stacked pane's bottom edge draws two
  bare lines back to back; over a rounded frame around the strip, as the pane has, which
  takes two rows and two columns and whose bottom edge meets the marker row's `╰─╯`
  bracket; over a blank row, which parts the strip from a stacked pane but not from the
  list's rows beside a pane; and over colour or bold: the viewer spends bold on the loud
  gaps alone, and the only coloured `─` rules are theirs, so a coloured or bold edge would
  read as a silence.
- **Pane:** under a stacked pane the strip's edge sits right under the pane's `╰─ … ─╯`.
  The pane's corners close its frame and the strip's rule runs the window's width with the
  days in it, so the pane's bottom edge and the strip's edge read as separate lines.

## 2026-12-08: the detail pane

Settled while giving the viewer a detail pane for the event under the cursor
([EXC-2579](https://linear.app/macintacos/issue/EXC-2579/show-the-selected-event-in-a-detail-pane)).
The conventions are in `patterns.md` § [Detail](patterns.md#detail).

- **Layout:**
  [layout C](https://claude.ai/artifact/CJRAK3r5eW3AyyXCh48AC8#artboard-layout-c) replaces
  A's inline detail: a pane, always shown, that follows the cursor. From 110 columns it
  sits beside the list, the two halves of the window with one blank column between them;
  below 110 it sits under the list, taking half the region. Chosen over the canvas's own
  fallback, which kept the inline detail below 110 columns, since the pane shows at every
  width; and over a stacked pane sized to its content, which would make the list jump on
  every cursor move. Supersedes the 2026-12-07 viewer redesign's layout A pick and its
  110-column fallback to inline detail.
- **Frame:** the forms' rounded frame in the default foreground, with `#seq · time` in the
  top edge, the non-zero annotation, link and file counts and `↓ more` in the bottom edge,
  no blank row under the top edge, since rows matter in a stacked split, and the detail's
  4-cell indent kept inside it. Chosen over the forms' `BrightBlack` frame with a bold
  title, since the viewer's contrast floors allow colour only on gap rules, `▌`, `▍`, `▯`
  and lane marks and bold only on loud gaps, so a plain frame needs no change to them; and
  over the canvas's flush `│` body, since the indent holds the search mark `◆` and the
  folded-copy heads, and the overview shares the detail's builders.
- **Keys:** `J`/`K` scroll the pane a line, and the key bar shows `J/K detail` only while
  the pane's lines do not fit; `enter` and `E` are retired on the list. Chosen over a
  focus mode, where `enter` moves focus into the pane and `↑`/`↓` scroll it, which adds a
  mode to every key handler for what `J`/`K` do.
- **Lanes:** the strip's lane rule measures the region the list and pane share, not the
  list alone. Chosen over measuring the list, which a pane under it would always shrink
  below the lanes' floor.

## 2026-12-08: the finished viewer, reviewed end to end

Settled while reviewing the finished viewer and picker as a whole
([EXC-2560](https://linear.app/macintacos/issue/EXC-2560/review-the-finished-viewer-end-to-end)).
The conventions are in `patterns.md` § [Screen](patterns.md#screen) and §
[Detail](patterns.md#detail).

- **Reviewed:** the viewer on inc-7314-checkout alone and on `--overlay inc-7314-all`,
  with emoji and with Nerd Font glyphs, at 60×20, 80×24 and 120×36: the list, an expanded
  event, the full key list, the overview, the filter prompt, a search and the strip
  hidden; and the picker's list, filter and key list at each size. Every ANSI slot the
  screens paint clears the 4.5:1 floor of
  [contrast floors in the viewer](#2026-12-08-contrast-floors-in-the-viewer) on Catppuccin
  Mocha and GitHub Light, and the cursor carries `›` as well as reverse video. The real
  binary at 80×24 matched the in-process screens line for line. The tutorial and the
  how-to matched the viewer as it ships.
- **Fixed:**
  - The picker's full key list now keeps the window's height once the list splits into
    pages (seen at 120×36).
  - Header line 2 drops whole facts, the refs as one and then the span, instead of cutting
    the line from the right, so the `(i)` hint stays unless the count and the filters
    alone fill the line; such a line is cut from the right, the hint first. Chosen over
    dropping refs one at a time, as the key bar drops its hints, which leaves a lone
    `INC-7314` reading as the only ref, and over cutting the filters to keep the hint,
    since the filters say why the list is short. This replaces the "cut from the right"
    sentence of [overview and header](#2026-12-08-overview-and-header) and the 80-column
    header note of [copies folded](#2026-12-08-copies-folded).
  - An expanded event's over-wide meta item, such as a combined view's timeline and title,
    breaks between words, and each icon stays with its text.
- **Kept: no strip at 60×20,** since [`patterns.md`](patterns.md#strip) shows the strip
  only at 24 rows or more.
- **Kept: no lanes at 80×24,** since lanes draw only while the list keeps 15 rows.
- **Kept: a break after a hyphen** in the overview and an expanded event (`db-` /
  `ledger-1`), standard line breaking that keeps the hyphen and loses nothing.
- **Kept: badges pack left,** as [icons and pills](#2026-12-08-icons-and-pills) decided.
- **Kept: the picker's last-event date (`last 2026-11-24`)** for a day-precision event
  where rows read `all day`, since the picker has no day header to file the date under.
- **Kept: header line 1 cuts the title** at 60 columns, as
  [overview and header](#2026-12-08-overview-and-header) decided.
- **Filed:**
  [EXC-2573](https://linear.app/macintacos/issue/EXC-2573/fit-the-full-key-list-at-60-columns)
  (the full key list at 60 columns),
  [EXC-2574](https://linear.app/macintacos/issue/EXC-2574/decide-whether-the-strip-follows-the-list-under-a-filter)
  (the strip under a filter),
  [EXC-2575](https://linear.app/macintacos/issue/EXC-2575/tell-timelines-apart-in-the-legend-at-60-columns)
  (`led…` twice in the legend at 60 columns),
  [EXC-2576](https://linear.app/macintacos/issue/EXC-2576/complete-overlay-names-for-overlay)
  (shell completion for `--overlay`),
  [EXC-2577](https://linear.app/macintacos/issue/EXC-2577/tidy-the-viewer-internals-the-redesign-deferred)
  (viewer internals) and
  [EXC-2578](https://linear.app/macintacos/issue/EXC-2578/line-up-an-expanded-events-meta-lines)
  (a wrapped meta line starts one cell off the line above).

## 2026-12-08: strip lanes

Settled while giving each timeline a lane in the time strip
([EXC-2566](https://linear.app/macintacos/issue/EXC-2566/give-each-timeline-a-lane-in-the-time-strip)).
The conventions are in `patterns.md` § [Screen](patterns.md#screen) and §
[Strip](patterns.md#strip).

- **Gutter:** the lanes' gutter is the rows' timeline cell, so a lane's name sits under
  the rows' names. Chosen over always reserving the gutter, which narrows the single row
  for nothing.
- **Head:** `▍` in the timeline's colour, the name in the default foreground, so with
  `NO_COLOR` the name still tells lanes apart. Lanes 6 to 8 reuse colours, and their names
  tell them apart.
- **No count row:** lane mode drops the count row and its silence labels; `•` and `━`
  carry the events.
- **Cursor:** `│` marks the cursor's column in each lane with nothing there; the marker
  row keeps EXC-2546's bracket and `▲` label.
- **When:** two timelines always get lanes wherever the strip shows: at 24 rows the list
  keeps 15, so `strip-overlay.golden` draws two lanes.
- **Shown alone:** lanes count and fit only the timelines shown, and the mode needs only
  several open, so `1` always gives the one lane, even where five did not fit. It gives up
  the count levels and the strip's silence labels; the list's `28m · nothing in checkout`
  still names the silence. The issue asks that a timeline shown alone show only its own
  lane, and the lone lane shows its `━` intervals and name, which the count row cannot;
  chosen over deciding the mode on the opened count.
- **Day precision:** a day-precision event marks its lane at the axis's column for it.
- **One axis, no label room:** the lane axis reserves no room for silence labels, since
  lanes draw none; on inc-7314-all at 120 columns the single row's reservation would take
  86 of the 97 columns.
- **One axis, spaced by starts:** the lane axis spaces events by the time between their
  starts. Spaced by the time no event covers, ledger-db's 19:08:30–20:41 interval gives
  19:50–20:18 no width, so checkout's silence cannot show and ledger-db's `━` cannot span
  its interval.
- **Rejected:** two cached axes, since the strip already rebuilds its one axis when lanes
  come or go, so a second would cost memory and a cache key for a switch only a resize or
  reload makes; a per-timeline axis, since a column would mean a different time in each
  lane and the shared day row and cursor column could not line up; reweighting the single
  row, which would move EXC-2546's settled layout and goldens for a mode it does not draw;
  and a parameter on `timeline.Gaps`, since a gap stays the time no event covers, which
  the list's gaps and the jump rely on, so spacing by starts stays the viewer's choice. It
  stays one axis per snapshot, width and mode, laid out by the same `timeline.Gaps` and
  `eventColumns`.

## 2026-12-08: one timeline alone

Settled while letting a combined view show one timeline alone
([EXC-2565](https://linear.app/macintacos/issue/EXC-2565/show-one-timeline-alone-in-a-combined-view)).

- **A filter, not a new view:** `1` to `9` set `Match.Timelines` and reload through
  `Options.Load`, so the cursor, the search, the expanded events, `r` and the watched
  refresh carry it as they carry the tag filter. Chosen over masking hidden timelines over
  a full snapshot, which filters events in memory and would re-derive gaps in the view.
- **`Match.Timelines` holds ids**, empty for every timeline, and the loader intersects it
  with the timelines opened, in opened order. Chosen over names, since
  `store.EventFilter.TimelineIDs` takes ids, and over an error for an unopened id, which
  the viewer never builds.
- **Every opened timeline stays in the snapshot:** `Snapshot.Timelines` and
  `Snapshot.Unfiltered` keep every one, so numbers, colours, the legend, the header and
  the columns hold still, and the rows keep the timeline column. Chosen over narrowing
  them, which would renumber and recolour the timelines on each key.
- **Legend counts:** `Snapshot.EventCounts`, one grouped store count in `Load`'s
  transaction under the match's sources, tags and text over every opened timeline. Chosen
  over tallying the loaded events, which no longer hold a hidden timeline's, and over
  tallying `Snapshot.Unfiltered`, which ignores the filter. This supersedes the "Legend
  counts" call of [timeline colours and legend](#2026-12-08-timeline-colours-and-legend).
- **Hidden in the legend:** `2▯ledger-db 22`, `▯` in the timeline's colour in place of
  `▍`. Chosen over dimming the item, since the glyph alone says hidden under `NO_COLOR`
  while the colour still maps the number.
- **Header:** `timeline: checkout` first among the filters, several names joined with
  ` or `. Chosen over a separate marker, since showing one timeline is a filter and `x`
  clears it with the rest.
- **Gaps:** a timeline shown alone of several keeps its gaps, and a loud one reads
  `28m · nothing in checkout`; one timeline opened alone and the combined view keep
  `nothing recorded`. Chosen over hiding gaps as a source, tag or text filter does, since
  one timeline's silences are what this view is for. This narrows the "Filter" call of
  [gap tiers](#2026-12-08-gap-tiers) and the "Gaps and days" call of
  [movement keys and key bars](#2026-12-08-movement-keys-and-key-bars) to a source, tag or
  text filter.
- **Keys:** one `solo` binding over `1` to the last numbered timeline and `all` on `0`,
  both off with one timeline open, so they do nothing and the key list leaves them out.
  The bar reads `1–5 solo` after `enter expand`; `0 all` shows only while a timeline is
  hidden, as `bksp back` does only while there is a way back, so at 80 columns `/ search`
  keeps its place. `?` lists both. Chosen over a key per timeline in the bar, which would
  crowd out the other hints. At 60 columns the timeline hints keep their place and
  `s/t/f filter` and `/ search` yield, chosen over ranking the bar's hints to drop in an
  order other than their position, which would change the shared drop rule of
  [movement keys and key bars](#2026-12-08-movement-keys-and-key-bars).
- **Fold key:** `=` is offered only when folding changes the rows, so a solo view, or a
  filter that hides every copy's twin, does not offer it. Chosen over offering `=`
  whenever copies are loaded, under which `=` did nothing visible but flipped the next
  view to unfolded. This narrows the "Key bar" call of
  [copies folded](#2026-12-08-copies-folded).
- **Toggle:** the shown timeline's number again, or `0`, shows every timeline; `0` with
  none hidden does nothing. Chosen over a number that only ever narrows, which needs a
  second key to undo.
- **Empty and links:** a shown timeline with no events reads `No events yet` with the
  `event add` command for it, and a link into a hidden timeline says it is hidden by the
  filter. Chosen over new messages, since both already say what is true.

## 2026-12-08: copies folded

Settled while folding copies across timelines into one row
([EXC-2564](https://linear.app/macintacos/issue/EXC-2564/fold-copies-across-timelines-into-one-row)).
The conventions are in `patterns.md` § [Screen](patterns.md#screen), §
[Rows](patterns.md#rows), § [Detail](patterns.md#detail), § [Keys](patterns.md#keys) and §
[Search](patterns.md#search).

- **Folded by default:** events at the same instant joined by `same_as` or `copied_from`
  across timelines, chains included, show as one row; `=` unfolds them. Chosen over
  unfolded by default, which lists 12 of inc-7314-all's 110 rows twice.
- **Representative:** the row shows the original of a `copied_from`, else the member whose
  timeline comes first in the legend, and its pills name the others. Folding presents the
  loaded snapshot and never drops an event. A set can hold two events of one timeline when
  a chain runs through a third, since each link joins two timelines; the fold keeps such a
  set whole, and its row's pill may name its own timeline, accepted as rare.
- **Header:** `98 events · 12 copies folded`, joined by ` · ` as the rest of the line is.
  Chosen over the mockup's `98 events, 12 copies folded`. At 80 columns the line cuts
  `+6 refs`, which shows again unfolded and at 120.
- **Row pills:** through `label`, without an icon, in half the text cell on a row that
  names copies. At 120 columns `≡ customer-impact` reads whole; at 80 the text keeps about
  12–14 cells and the pill is cut inside its chip, `≡ customer…`. Chosen over a third of
  the cell, which cut it to `≡ cus…` even at 120, and over keeping the text's minimum,
  which left no room at 80. `enter` shows both in full.
- **Marks:** a copy shown alone, unfolded or with its twin filtered out, names its direct
  twins only, as `≡ ledger-db#16` or `⇠ checkout#19`, not every member of a chain.
- **Key bar:** `=` sits after `enter`, so in an overlay with copies `l link`, and
  `bksp back` after a follow, yield at 80 columns; they return at 120. Views with no
  copies are unchanged.
- **Expanded folded row:** each member shows under its own head, the timeline's `▍`, its
  short name and `#seq` at the detail indent, with its own annotations and tags; `▍` is
  its only colour.
- **`l` on a folded row:** follows the row event's own links, and a link to its own folded
  copy lands back on the row, leaving no back step; unfold to follow a copy's. `o` opens
  the row event's own attachments, and a folded copy's show without the `o` hint; unfold
  to open a copy's. A folded row's badges are its own event's.

## 2026-12-08: Nerd Font glyphs

Settled while switching the forms and the viewer to Nerd Font glyphs where the terminal
draws them
([EXC-2562](https://linear.app/macintacos/issue/EXC-2562/show-nerd-font-glyphs-where-the-terminal-has-them)).
The departure it narrows is in
[`exceptions.md`](exceptions.md#emoji-where-nerd-font-glyphs-cant-be-confirmed).

- **Detection:** `icons.Detect` picks glyphs only where `TERM_PROGRAM` is `ghostty` or
  `WezTerm` and neither `TMUX`, `STY` nor `ZELLIJ` is set and `TERM` names no tmux or
  screen; emoji everywhere else. Chosen over trusting `TERM`'s terminal name, such as
  `xterm-ghostty`, which ssh passes on to a host whose terminal may differ, and over
  terminals such as iTerm2 whose symbols depend on a font the user installs, since a wrong
  guess draws every glyph as an empty box.
- **Override:** the config key `icons` and the variable `CORONER_ICONS`, each `glyphs` or
  `emoji`, force the choice; the variable wins over the key, and the key over detection.
  Any other value fails as an unknown config key does, quoting the value with its control
  characters escaped.
- **Stability:** the key and the variable are on the stable track, not experimental.
- **Form marks:** five kinds of their own in the table: Suggestion (`💡`,
  `nf-fa-lightbulb_o` U+F0EB), More (`🔧`, `nf-fa-wrench` U+F0AD), Another (`➕`,
  `nf-fa-plus` U+F067), New (`✨`, `nf-fa-magic` U+F0D0) and Existing (`✅`,
  `nf-fa-check_circle` U+F058).
- **Form titles:** take the Text icon (new event), the Comment icon (new annotation) and
  the Timeline icon (creating or editing a timeline). Chosen over a title kind per form.
- **EXC-2561's glyph picks:** kept as they are. The `icons-*` goldens in
  `internal/viewer/testdata/` pin width and alignment at 60 and 80 columns, and that each
  kind draws its own table glyph; whether each glyph reads as its kind in a real Nerd Font
  is a reviewer's hand check in Ghostty and WezTerm.

## 2026-12-08: opening attachments

Settled while adding `o`, which opens the cursor event's attachment
([EXC-2557](https://linear.app/macintacos/issue/EXC-2557)). The conventions are in
[`patterns.md`](patterns.md#detail).

- **Allowlist:** PNG, JPEG, GIF and WebP images, plain text, JSON, PDFs and logs, each
  checked by its extension, its stored type and the type sniffed from its content
  together, since the extension picks the app, an opener that reads the type may follow
  it, and an import stores whatever type its file claims. Anything else, or a terminal
  where no app opens files (SSH, or Linux with no graphical display), gets the
  `coroner attachment export` command. Chosen over a denylist of executable kinds, which a
  new kind slips past.
- **Hint:** each attachment line on an event ends in `o open` or `o export`, and `o` stays
  out of the short key bar. Chosen over a key bar slot, since at 80 columns the bar is
  full and the hint shows `o` exactly where it applies.
- **Private directory:** the opened copy goes into a directory only the user can read,
  removed when the viewer closes. Chosen over keeping files until each app exits; an app
  that reads the file after quit finds it gone.
- **Prompt bar:** the number prompt reads `enter open • esc close`, as the link prompt's
  does.

## 2026-12-08: movement keys and key bars

Settled while building the viewer's movement keys and per-mode key bars
([EXC-2554](https://linear.app/macintacos/issue/EXC-2554/add-keys-for-gaps-days-and-half-pages)).
The conventions are in `patterns.md` § [Screen](patterns.md#screen) and §
[Keys](patterns.md#keys).

- **Half page:** ctrl+d moves the cursor to the first event at least half the list below,
  ctrl+u to the last at least half above, and the list scrolls by as much, so the cursor
  keeps its place on screen. Chosen over moving the cursor alone, as pgdn does.
- **Gaps and days:** `]`/`[` and `}`/`{` land as `l` does, with the gap's or day's rule on
  screen above the cursor; previous is the nearest boundary above the cursor. They never
  wrap, and say so at the end; under a filter `]` and `[` say `no gaps under a filter`.
  Chosen over wrapping as `n` does, which reads as a jump back in time, and over `{`
  always going to the day before, which skips a long day's top.
- **A day's first event:** the first row under its rule, an all-day event included. Chosen
  over the strip's first event with a time of day, so `}` lands under the rule it crosses.
- **Expand all:** `E` opens every listed event, or closes them all when every one is open,
  keeping the cursor row's place on screen. Chosen over a separate collapse key.
- **Key bar per mode:** the list's keys; a jump, link or search prompt's
  `enter <action> • esc close`; the key list's `esc close • q quit`; the overview's
  `↑/↓ scroll • esc close • q quit`. Tab shows only where it accepts, on the filter
  prompts' matches row. Chosen over the list's keys, which read as working while a prompt
  types every key as text. Chosen also over a `tab` hint on the jump, link and search
  prompts, where tab does nothing.
- **Fitting:** drop the hint before the last two, one at a time; once only those two
  remain, drop `? keys`, then `q quit`. `i overview` still goes first; at 60 columns the
  list's bar reads `enter expand • s/t/f filter • / search • ? keys • q quit`. Chosen over
  bubbles' cut from the right, which dropped `q quit` first and overran 60 columns.
- **Full help:** three columns, whole-word descriptions, esc once as `clear`, and
  `esc close` on the bars of the modes it closes; it fits 80 columns. Supersedes the
  filters entry's `tab accept` beside `esc close`.

## 2026-12-08: live refresh

Settled while building the viewer's live refresh
([EXC-2559](https://linear.app/macintacos/issue/EXC-2559)). The conventions are in
[`patterns.md`](patterns.md#screen).

- **Cadence:** a check of the database's files every 2 s, then up to 4 quick checks 0.5 s
  apart until the files stop changing, then one reread. Chosen over two equal 2 s checks,
  which put a new event 4 s away and never reread while a burst kept writing.
- **Arrivals:** `1 new event`, `3 new events`, and `· 2 hidden by the filter` when the
  filter hides some, adding up until the next key and never replacing another message.
  Chosen over a fresh count per reread, which an agent's burst would flash past, and over
  taking the status line from an error or a did-you-mean.
- **Prompts:** a change waits while a prompt is open and rereads once it closes. Chosen
  over rereading under the prompt, which would move the list it is filtering.
- **Cursor fallback:** when the cursor's event is gone after any load, the cursor moves to
  the event nearest it in time. Chosen over keeping the same index, which lands on an
  unrelated event once rows above it change.
- **Screen line:** the cursor row keeps its line on the screen across a load. Chosen over
  keeping the scroll offset, which pushes the cursor's row down as events arrive above it.
- **`r` in flight:** `r` does nothing while a load runs. Chosen over a second load, which
  reads the database again while the first is already reading it, and could run beside an
  automatic reload.

## 2026-12-08: timeline colours and legend

Settled while building the bars, legend and meta line of a view of several timelines
([EXC-2563](https://linear.app/macintacos/issue/EXC-2563)). The conventions are in
[`patterns.md`](patterns.md#several-timelines).

- **Bar:** each row starts with a `▍` in its timeline's colour and the short name in the
  default foreground. Chosen over a tinted name, which loses its colour on the cursor row
  and reads words in colour.
- **Cursor row:** the `▍` stays in its colour, unreversed, and the cells either side
  reverse. Chosen over reversing the whole row, which hides which timeline the cursor is
  on.
- **Legend shrink order:** names cut to one shared width, then dropped, then counts
  dropped; numbers and bars show while the bare marks fit (past about 13 timelines at 60
  columns the line is cut from the right). Chosen over cutting from the right, which loses
  the last timelines' numbers.
- **Legend counts:** the events the filter kept, tallied from the loaded snapshot. Chosen
  over counting every event, which would hide that `--tag canary` leaves four timelines
  empty, and over a store query, which the snapshot makes needless.
- **Numbers:** the first nine timelines only. Chosen over numbering all, since a number is
  one digit, as the solo keys `1` to `9` will be.
- **Overview head:** with several timelines, each block starts with the legend item and
  its count under the filter, while Tags and Sources count every event. Chosen over a bare
  short name, which leaves the overview's timelines without their colour and number, and
  over every event's count, which would make the head disagree with the legend above it.
- **Meta line:** the event's timeline in full and its title lead the meta line only with
  several timelines open. Chosen over always, since one timeline's header names it. The
  timeline item carries no icon, since "📒 drawn nowhere in the viewer: the timeline icon
  stays in the table for the forms."
- **The overlay's 28 cells:** the `▍` takes one more cell, and at 80 columns
  `inc-7314-all` has no source column to give it, so its text drops from 29 to 28. Chosen
  over narrowing the name column.
- **Floors spec:** `expectFloors` allows a foreground on `▍` and no longer on names.
  Chosen over keeping a list of allowed names, which the plain names no longer need.

## 2026-12-08: overview and header

Settled while building the viewer's overview and header
([EXC-2556](https://linear.app/macintacos/issue/EXC-2556/show-a-timelines-overview-and-refs)).
The conventions are in `patterns.md` § [Screen](patterns.md#screen) and §
[Overview](patterns.md#overview).

- **Header line 1:** one timeline reads its name, its title cut with `…`, and
  `times in <zone>`; several read the overlay's name, or `<n> timelines`, and the zone.
  Chosen over joining every name with ` + `, which ran off the screen and pushed the zone
  off with it.
- **Span:** the first and last event's day, as the list files them (`Reading.Day`), over
  every event whatever the filter keeps. Chosen over `ReadWindow`'s reach, which reads a
  day-precision last event as the next day, and over the filtered events, which would move
  the span under a filter.
- **Refs:** every timeline's refs in view order, duplicates dropped, the first two shown
  and the rest counted as `+n refs`. Chosen over every ref, which runs off the line, and
  over per-timeline refs, which repeat an overlay's shared incident key.
- **The `(i)` hint:** the annotation count ends `(i)`, naming the key that shows them, as
  the mockup does. Chosen over leaving the key to the bar, which has no room for it at 80
  columns. The line is cut from the right, so at 80 columns a long line can lose it.
- **Overview content and order:** `Overview`, then each timeline's short name and title,
  its refs and its annotations on the whole timeline drawn as in the detail, then `Tags`,
  then `Sources`. Chosen to read top-down from what the incident is to what it touched. It
  scrolls in its own viewport, chosen over swapping the list's lines, which the cursor
  reads.
- **Counts:** tags and sources counted over every event, tags `cause:` and `phase:` first,
  then each in name order. Chosen over counting the filtered events, which would change
  the overview under a filter.
- **Key bar:** `i overview` shows only when the bar fits with it: 87 cells plain, 88 under
  a search, 3 more with `bksp back`. Chosen over dropping another hint or a shorter label,
  both regressions at 80 columns, where `?` lists `i`.
- **Empty state:** two lines, `No events yet. Add one with:` and the command at the
  detail's indent. Chosen over one line, which at 80 columns runs past the edge for a long
  name.
- **Quoting:** the command names the timeline with `-t`, always single-quoted as
  `openCommand` quotes, and quotes the placeholder as `'<text>'`. Chosen over a bare
  `<text>`, which a shell reads as a redirection, and over the current timeline, which may
  not be the one on screen.

## 2026-12-08: filters

Settled while making the viewer's filters visible and easy to clear
([EXC-2552](https://linear.app/macintacos/issue/EXC-2552/make-filters-visible-and-easy-to-clear)).
The conventions are in [`patterns.md`](patterns.md#terminal-viewer).

- **Did-you-mean:** on the status line, one line within 60 columns, as
  `no event is tagged "root" · tab → cause:root` or
  `"Election" isn't a valid tag · tab → election`, and tab on the list applies it. Chosen
  over keeping the prompt open, which would check the name against events loaded before
  the filter changed. It offers only a name the timeline carries, so a grammar repair no
  event carries, such as `election` on a timeline without it, is not offered. Chosen over
  offering every grammar repair, whose tab loads an empty list. With no name to offer, a
  rejected name states the grammar, as
  `"!!" isn't a valid tag · use a-z, 0-9 and . _ : / -`, leaving out that a source may not
  be `none`. Chosen over the bare rejection, which named no fix, and over the CLI's full
  sentence, which does not fit 60 columns. Starting another load drops an offer still
  showing, since its tab would undo the filter just applied.
- **Header:** `3 events · source: a or b · tag: x and y · text: "…"`. Chosen over the
  prose `3 events from … tagged …`.
- **Matches row:** on the key bar's line while a filter prompt is open,
  `tab ›current · other · …   ↑/↓ cycle • enter apply • esc close`. It shows at most 5
  matches in a window as wide as fits around the current one, so cycling never pushes the
  current one off. The matches end in `· …` while more lie past the window. Chosen over
  silently cutting the list. When the keys do not fit, the row ends in `esc close` alone,
  and drops that only when even it does not fit. Chosen over dropping the keys whole,
  which left an open prompt with no way out at 60 columns. With nothing typed, textinput
  matches nothing, so the row lists as many names as fit before `enter apply • esc close`,
  without `tab` or `↑/↓ cycle`. Chosen over offering tab and cycling that do nothing, and
  over matching every name ourselves around textinput. The current match is marked `›`
  with no colour. Chosen over an extra footer line, which moves the list as you type; over
  the event form's `💡 Suggestions:` label, which costs 16 cells at 60 columns; and over
  colour or reverse video, which `NO_COLOR` would lose. A match never repeats the name
  typed, so the one marked is the one tab takes. The row is cut with `…` to the window.
- **No `x` hint in the key bar:** the 80-column bar has no room; `?` and the empty state,
  `No events match. x clears the filter; s, t or f change it.`, name it. The empty state
  is chosen over `Press s, t or f to change the filter.`, which hid `x`.
- **esc's help reads `clear`:** chosen over `clear search, then filters`, which pushed the
  full help past 80 columns.
- **tab in the full help:** `tab accept` sits in the fourth column, beside `esc close`,
  the other prompt key. Chosen over leaving it to the matches row and the status line,
  since the column had empty rows and the full help fits 80 columns with it.
- **Suggestions:** the timeline's own names only, the latest first, and `f` suggests both
  sources and tags. Chosen over names from every timeline in the database. The names come
  from the events the load already read, the latest first across an overlay's timelines.
  Chosen over reading each timeline's sources and the tag counts again, which ordered an
  overlay's sources timeline by timeline.
- **Errors:** a filter error fits one line; other failures still wrap.

## 2026-12-08: icons and pills

Picked while giving the viewer icons and solid pills, after the mockup Pills · solid
([EXC-2561](https://linear.app/macintacos/issue/EXC-2561/give-the-viewer-icons-and-pills)).
The conventions are in [`patterns.md`](patterns.md#rows) and the table's home in
[`tokens.md`](tokens.md#icons).

- **Source column:** as wide as the widest source pill, capped at a quarter of the window
  less 8 plus the pill's 2 cells, and never so wide that the text gets fewer than half the
  cells left after the timeline column; it drops when it would hold fewer than 5 cells of
  name. Chosen over the old fixed cap, which with wider badges broke the text floors of
  25, 40 and 60 cells at 60, 80 and 120 columns, and over half the whole window, which
  took the source from every overlay at 80 columns.
- **No icon in a row's source pill:** the column already says it holds a source, and a
  repeated `📡` took 3 of a 10-cell pill's cells. The detail's meta line and annotation
  heads keep it.
- **`cause:` pills after the text:** so every row's text starts in the same column, as the
  mockup draws them, each its value alone, `root`, in at most a third of the text cell:
  the pills that fit whole, then `+N`. Chosen over keeping the tag before the text, which
  pushed each caused event's text to the right, and over `🔖 cause:root` cut to half the
  cell, which left `cause:ro…` and 14 cells of text on an overlay at 80 columns.
- **Badges without colour:** an icon and a count in the default foreground. Chosen over
  tinting them, since an emoji ignores the foreground and colour never carries meaning
  alone.
- **Two-space separators:** the detail's meta line and annotation heads separate items by
  two spaces, as the mockup does. Chosen over ` · `, which crowded the pills.
- **Link pill:** one pill holds the relation and the target, `🔀 ≡ same as ledger-db#16`.
  Chosen over a pill for the target alone beside a padded relation, which split one fact
  in two.
- **Glyph picks:** the mockup's own codepoints for source, tag, link, evidence, comment,
  attachment, author and the caps; the rest from the same Font Awesome range of Nerd Fonts
  v3, for
  [EXC-2562](https://linear.app/macintacos/issue/EXC-2562/show-nerd-font-glyphs-where-the-terminal-has-them)
  to review when it first draws them. Chosen over picking from other ranges, which would
  mix styles.
- **📒 drawn nowhere in the viewer:** the timeline icon stays in the table for the forms.
  Chosen over adding it to the header or rows, which the mockup does not draw; the header
  is EXC-2556's and the legend EXC-2563's.
- **Search inside a pill:** a match inside a detail pill is underlined in normal video,
  since `lipgloss.StyleRanges` draws a matched range in the match style alone, as on an
  italic comment head. Accepted over a second highlight path for pills; on a row, search
  highlights the event's text only, never a pill.
- **The overlay's 29 cells:** `inc-7314-all` at 80 columns keeps its names in full and its
  badges, so its text drops from 30 cells to 29, the emoji badges' extra cells. Chosen
  over cutting names or dropping badges there.
- **Contrast:** a pill is reverse video of the default colours, so its text meets the same
  ratio as the words: Catppuccin Latte `#4c4f69` on `#eff1f5` 7.06:1, GitHub Light Default
  `#1f2328` on `#ffffff` 15.80:1 and Catppuccin Mocha `#cdd6f4` on `#1e1e2e` 11.34:1, each
  above 4.5:1. Chosen over a colour slot as the chip's ground, whose ratio the theme
  decides.

## 2026-12-08: picker

Settled while building `v` and marks in the picker
([EXC-2558](https://linear.app/macintacos/issue/EXC-2558/view-timelines-from-the-picker)).
The conventions are in [`patterns.md`](patterns.md#picker).

- **Position:** the status line counts the cursor's row, `2 of 4`. Chosen over bubbles'
  page dots, which said nothing about where the cursor was.
- **Status wording:** `2 of 4 matching “mongo”`, or `nothing matches “mongo”`. Chosen over
  bubbles' `4 timelines • 4 filtered`, which read as a count of rows dropped and showed
  even with no filter.
- **Mark glyph:** `◆`, plain, in its own cell, a space before `*` so the two never touch.
  Chosen from the geometric shapes over a colour or a faint row, which `NO_COLOR` would
  lose, and over reusing `›` or `*`.
- **Overlay rows:** after the timelines, in name order, told apart by the word `overlay`
  in the title column. Chosen over a colour or a separate list.
- **Marks win over the cursor:** with any row marked, `v` views the marks, as in file
  managers. Chosen over viewing the marks plus the cursor's row.
- **Marked view order:** list order, oldest first, so a timeline's colour does not depend
  on the order the marks were made. Chosen over mark order.
- **Enter and space on an overlay row:** say
  `enter and space act on timelines, not overlays` until the next key and change nothing.
  Chosen over enter viewing an overlay, which would overload enter's "make current".
- **Key bar:** the picker draws its own,
  `enter use • v view • space mark • / filter • ? keys • q quit`, actions first, drawn
  flush left like the viewer's so it fits 60 columns whole. Chosen over bubbles' short
  help, which cannot drop the movement keys and cut `v view` at 60 columns, and its
  one-word hints, `esc clear` and `? keys`, over bubbles' longer wordings.

## 2026-12-08: links

Picked while building and reviewing the viewer's links between events as layout A
([EXC-2549](https://linear.app/macintacos/issue/EXC-2549/show-and-follow-links-between-events)).
The conventions are in [`patterns.md`](patterns.md#detail).

- **Relations:** an event reads each link from its own end, so the original of a copy
  reads `⇢ copied to`, mirroring `⇢ led to` and `⇠ led from`. Chosen over showing a link
  only from the end it leaves, which hid half of each link.
- **Target colour:** the target takes the default foreground. Chosen over the mock's
  source tint, which the contrast floors forbid for words.
- **Target name:** the detail names the far timeline by its short name among the open
  timelines, as `ledger-db#16`. The status line and the command name it in full, because
  `-t` takes the full name.
- **Several links:** the detail numbers them, and `l` opens a `Follow link:` prompt that
  takes a number. Chosen over cycling with repeated `l`, which must follow the first link
  to reach the second, and over a list overlay, a new widget for a rare case.
- **Key bar:** one slot, `l link`, or `bksp back` while there is a step to go back to, so
  the bar fits 80 columns. Chosen over showing both hints at once, which takes 88 cells
  and cuts `q quit`.
- **Backspace hint:** `bksp`. Chosen over `⌫`, which the glyph rule leaves out.
- **A target the viewer can't land on:** when the filter hides the target, or its timeline
  is not open, the status line names it. The viewer never loads it, and the cursor stays
  where it was.
- **Command:** the status line's `coroner timeline view` command single-quotes every
  timeline name, escaping any `'` in one. Chosen over quoting only names that need it, so
  a pasted line stays safe whatever a name holds.

## 2026-12-08: search

Settled while building the viewer's search
([EXC-2551](https://linear.app/macintacos/issue/EXC-2551/search-events-and-annotations-with-nn)).
The conventions are in [`patterns.md`](patterns.md#search).

- **What a match is:** an event, whose text or one of whose annotations holds the query.
  `n` and `N` step from event to event. Chosen over stepping per occurrence, which would
  need a cursor inside an event's block.
- **Folding:** ASCII letters only, as the text filter's SQLite `lower()` folds them, so
  `/` and `f` agree on which text holds a query. Chosen over Unicode folding, which would
  match text `f` does not. Unicode folding can also change byte lengths and so break the
  underline's offsets.
- **Mark:** `◆` in the gutter's second cell, on a matched row and on each detail line the
  query shows on, so matches line up in one lane and survive `NO_COLOR`. Chosen over a
  coloured glyph: the floors spec lets colour mark only gaps, evidence and timeline names,
  and the mark must carry its meaning under `NO_COLOR`, where the underline goes too.
- **Style:** an underline on each place the query shows, as the picker's filter marks its
  matched characters. Chosen over colour, for the same reason, and over reverse video,
  which is the cursor's. The cursor row keeps the `◆` but drops the underline.
- **Marks and the detail cache:** marks are laid over the cached detail lines on each
  render, never written into the cache. Chosen over marks in the cache, which would need a
  reset on every search.
- **Key bar:** `n/N match` stands in for `/ search` only from a submitted search until esc
  or a blank search clears it. Chosen over a bar that always lists `n/N`, which leaves no
  room for the links hint.
- **Filter keys:** `s`, `t` and `f` share one `s/t/f filter` hint. Chosen over each filter
  spelled out in the bar, where, beside `/ search` and `l link`, the whole bar would take
  87 cells and cut `q quit`.

## 2026-12-08: gap tiers

Settled while building the viewer's gap tiers
([EXC-2550](https://linear.app/macintacos/issue/EXC-2550/make-long-gaps-stand-out-from-short-ones)).
The conventions are in [`patterns.md`](patterns.md#gaps).

- **Rule shape:** a loud gap's rule keeps the day rule's leading `──`, so days and loud
  gaps share one shape. Chosen over layout A's label at the line's start.
- **Loud label:** bold in the default foreground, on a line in the gap colour at full
  strength. Chosen over layout A's yellow label on a half-opacity line, which the contrast
  floors rule out.
- **Merged rule:** the day first, then the gap, so dates stay in one column down the list.
  Chosen over the gap first.
- **Gutter glyph:** `┆` for both the 5–10 minute mark and the quiet line, in the gutter's
  first cell, with `›` winning on the cursor row. Chosen over a glyph per tier, and apart
  from the comment badge's `│`.
- **Quiet line:** `┆  13m`, its length starting in the clock's column. Chosen over the
  `┆ 13m` patterns.md recorded before.
- **A silence across an all-day row:** the gap's line stays right above the event that
  ends it, below the all-day row. Chosen over a line above the day's rule, which would put
  a quiet line directly above a day rule or merge a loud one into it.
- **Day-precision events:** a silence passes over them. Chosen over their stored midnight,
  which drew silences that never happened. In the strip such an event takes the column of
  the event before it and labels no day of its own, so a timeline of them alone shows no
  strip, and a jump past the end is measured from the last event with a time of day or,
  when no event has one, from the last event's day.
- **Filter:** the list shows no gaps under a filter, and the strip keeps the matches'
  silences. Chosen over gaps measured between the matches, which say nothing of the
  timeline. Whether the strip follows the list is an open item.

## 2026-12-08: event detail

Picked while building and reviewing the viewer's expanded event as layout A
([EXC-2548](https://linear.app/macintacos/issue/EXC-2548)). The conventions are in
[`patterns.md`](patterns.md#detail). The detail now shows what the row-columns entry below
left for it: milliseconds, own offsets, a part's date, an interval's end and every tag.

- **Controls:** shown as the Go escapes `event list` already prints (`\x1b`, `\u009b`),
  through `graphics.Visible`. Chosen over dropping them, which hid that anything was
  there, and over Unicode control pictures, which not every font draws and C1 lacks.
- **Line breaks:** only `\n` and `\r\n` break a line; a lone CR shows as `\r`, as
  `event list` prints it.
- **Meta line and tags:** packed whole items at a time, and an item wider than the line,
  split on its own, ends its line. Chosen over word-wrapping them, which split a date or
  `added by deshawn`, and over packing the next item onto a split item's tail, where a
  URL's last digits read as part of the next item.
- **Cut evidence line:** ends in `…→`, as layout A draws it.
- **Indent:** the detail sits 4 cells in, layout A's.
- **Colour:** sources and tags take the default foreground. Chosen over the mock's
  colours, which the contrast floors forbid for words.
- **Exact time:** always with its date, in the event's recorded offset where the zone's
  differs at that instant.
- **Order:** the event's attachments follow its annotations.

## 2026-12-08: overlay short names

Settled while building `--overlay` and short names
([EXC-2555](https://linear.app/macintacos/issue/EXC-2555)). The conventions are in
[`patterns.md`](patterns.md#several-timelines).

- **Short names:** the name less the longest prefix, ending at a `-`, that it shares with
  another open timeline, so `ledger-v4.12-rollout` stays whole. Chosen over the mockup's
  hand-picked `rollout` and `customer`, which no rule over the names gives.
- **Timeline column:** up to a quarter of the width, at least 16 cells. Chosen over a
  fixed 16, which cut `ledger-v4.12-rollout` at every width. At 80 columns this drops the
  source column from a five-timeline overlay with badges, which the row-columns decision
  below chose against for a single timeline: names in full and 30 cells of text outrank
  the source there.
- **Colliding short names stay whole:** without colour, only the name tells rows apart.

## 2026-12-08: time strip

Picked in a `/taste review` of the viewer's time strip
([EXC-2546](https://linear.app/macintacos/issue/EXC-2546/add-a-time-strip-along-the-bottom-edge)).
The conventions are in [`patterns.md`](patterns.md#strip).

- **Cursor label:** after the bracket's right end, else before its left end, and over the
  bracket only when neither side has room. Chosen over the label always written after `▲`,
  over the bracket, which hid the bracket's end on a full-width bracket.
- **Last day:** its label is placed first, ending at the right edge, and an earlier day's
  label shows only where it fits before it. Chosen over day labels placed first come first
  served, which dropped the incident's last day whenever an earlier label sat in its way.

## 2026-12-08: row columns

Settled while laying out the viewer's rows as layout A
([EXC-2547](https://linear.app/macintacos/issue/EXC-2547)). The conventions are in
[`patterns.md`](patterns.md#rows).

- **Source:** as wide as the widest source, capped at a quarter of the width less 8 cells.
  Chosen over the mockup's dropping the source below 90 columns, which left 80 columns
  with no source against the cap the issue and the patterns record.
- **Badges:** packed left in a field as wide as the widest set, measured over every event,
  so a filter never moves them.
- **Left for the detail:** milliseconds, own offsets, a part's date, an interval's end and
  tags other than `cause:` wait for the detail
  ([EXC-2548](https://linear.app/macintacos/issue/EXC-2548)).

## 2026-12-08: contrast floors in the viewer

Measured on `rex capture --format=vt` captures of the INC-7314 demo against Catppuccin
Latte, GitHub Light Default and Catppuccin Mocha: words in the default foreground read at
7.06:1, 15.80:1 and 11.34:1. The conventions are in
[`patterns.md`](patterns.md#terminal).

- **Words:** the terminal's default foreground, and colour marks only glyphs and rules.
  Chosen over coloured sources, tags and labels, which read at whatever shade the theme
  gives the slot: on Catppuccin Latte's `#eff1f5`, cyan at 3.31:1, magenta at 2.34:1 and
  yellow at 2.31:1 ([EXC-2545](https://linear.app/macintacos/issue/EXC-2545)).
- **Comments:** head and text in italic; evidence stays roman. Chosen over a faint italic
  head.
- **Picker:** the page shown `•` and the others `·`; details two cells in from the name.
  Chosen over bold and faint, which the floors rule out.
- **Prompt cursor:** reverse video of the default colours, which reads at the theme's own
  foreground contrast. Chosen over the slot-7 block, 1.79–1.92:1 in light themes such as
  Dayfox, Atom One Light, Ayu Light, Everforest Light Med, iTerm2 Solarized Light and
  Tango Light.

## 2026-12-07: viewer redesign

Chosen through mockups of the terminal viewer on the INC-7314 demo data, beside today's
viewer captured live ([the canvas](https://claude.ai/artifact/CJRAK3r5eW3AyyXCh48AC8)).
The conventions these picks set are in [`patterns.md`](patterns.md#terminal-viewer).

- **Rows:**
  [layout A](https://claude.ai/artifact/CJRAK3r5eW3AyyXCh48AC8#artboard-layout-a),
  text-first rows with the detail inline: one line per event, the text taking every column
  the time, source and badges leave. Chosen over two-line rows (B), which cut nothing at
  80 columns but show half the events per screen, and over a list with a detail pane (C),
  which needs 110 columns and falls back to A's inline detail below that.
- **Time strip:**
  [strip 1](https://claude.ai/artifact/CJRAK3r5eW3AyyXCh48AC8#artboard-strip-a), a
  log-time overview of the whole investigation in three rows near the bottom edge, just
  above the status line. The canvas cut every silence over 2 hours to a labelled break;
  EXC-2546 builds the refined axis that [`patterns.md`](patterns.md#strip) records. Chosen
  over a linear strip, where days of silence take most of the width and squeeze the
  incident night into a few cells (35 of inc-7314-checkout's 46 events fall within 4 hours
  of a 7-day span); over a strip of event positions, one mark per event in order, which
  shows no silences at all, these two weighed without a mockup; over lanes, one per phase
  tag, which took seven rows on INC-7314 and which
  [EXC-2566](https://linear.app/macintacos/issue/EXC-2566) keeps only for several
  timelines, a lane each; and over a local ruler at a minute a column around the cursor,
  which places the cursor in the whole investigation only as a position on one line, with
  none of its bursts or silences.
- **Pills:**
  [solid](https://claude.ai/artifact/CJRAK3r5eW3AyyXCh48AC8#artboard-pills-solid) chips in
  the terminal's own foreground and background, reversed, which cleared 4.5:1 in every
  theme measured, at 6.6:1 to 14.7:1. Chosen over tinted chips on ANSI slot 0 or 15, which
  measured 6.2:1 in Catppuccin Mocha and 4.7:1 in GitHub Light but 4.4:1 in Catppuccin
  Latte, under the 4.5:1 floor, and vanish in One Dark, whose slot 0 is its background;
  and over coloured caps, whose text keeps the terminal's own contrast but which draw no
  chip at all without Nerd Font glyphs.
- **Several timelines:**
  [combined view A](https://claude.ai/artifact/CJRAK3r5eW3AyyXCh48AC8#artboard-overlay-a),
  one chronology in which each row carries its timeline's colour bar and short name, under
  a numbered legend with counts, with copies folded into one row and a lane per timeline
  in the strip. Chosen over side-by-side columns, where three timelines fill 120 columns
  at about 38 cells each and the rest scroll off, and over one timeline in focus with the
  others as meanwhile lines, which shows the other timelines only as counts, each reached
  one line at a time: on the canvas, enter on a meanwhile line opens what it holds.
- **Viewer emphasis:** bold on the loud gaps alone, now that gaps come in three tiers, and
  nothing that carries information faint. It narrows 2026-10-24's bold on every gap; faint
  text reads at 1.6–3.9:1 in most terminal themes
  ([EXC-2545](https://linear.app/macintacos/issue/EXC-2545)).
- **Timeline colours:** blue, magenta, cyan, green, yellow. Chosen over today's list,
  which gives a timeline red, the failure colour, and bright slots many themes draw as
  their normal twins: in Catppuccin Mocha slots 4 and 12 are both `#89b4fa`
  ([EXC-2563](https://linear.app/macintacos/issue/EXC-2563)).
- **Viewer icons:** the forms' Nerd Font glyphs with the emoji fallback. See
  [`exceptions.md`](exceptions.md#emoji-where-nerd-font-glyphs-cant-be-confirmed).

## 2026-10-24: direction set

Chosen through side-by-side previews of the real export page and captured terminal output
([the previews](https://claude.ai/artifact/36BG8e2PbyLBQoDLXufByE)).

- **Export palette:** warm paper and a warm near-black, with one vivid violet accent used
  verbatim on non-text marks only. Chosen over the cool slate grounds, whose blue accent
  was almost the first source's blue (ΔE 5), and over ink chrome with no accent.
- **Shape and motion:** radii nested at 12, 6 and 3px, a hairline plus a whisper of depth,
  and 240 ms ease-out on every state change. Chosen over the flat 5, 3 and 2px page with
  no transitions.
- **Keyboard:** the export page shows each control's key and takes vim keys between
  events. Chosen over the mouse-first page.
- **Viewer emphasis:** bold only on the gaps. Chosen over bold on the name, day breaks,
  times and gaps together, and over bold on the times alone.
- **Form icons:** Nerd Font glyphs, falling back to emoji. Chosen over emoji alone and
  over no icons. See
  [`exceptions.md`](exceptions.md#emoji-where-nerd-font-glyphs-cant-be-confirmed).
- **Command output:** ✓ for each change, → for the next command, and an error in a rounded
  frame, on a colour terminal only. Chosen over plain sentences and a red `Error:` label.
- **Docs site:** in scope, with its palette aligned to the export's. Chosen over the stock
  blue grey and amber.
- **Kept from the defaults:** a light and a dark theme following the system, the ANSI
  slots only in the terminal, and no sound
  ([`exceptions.md`](exceptions.md#no-sound-on-the-export-page)).
