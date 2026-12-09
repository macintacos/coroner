# Patterns

*Audience: coding agents changing how coroner looks or reads to people, and the maintainer
who sets its design direction.*

How coroner builds things. Values live where [`tokens.md`](tokens.md) says. The rules for
the code behind each surface live in [`docs/rules/export.md`](../docs/rules/export.md) and
[`docs/rules/viewer.md`](../docs/rules/viewer.md), and command wording follows
[the command checklist](../docs/contributing/command-checklist.md).

## HTML export

### Colour and emphasis

- Hue belongs to the evidence. Each source keeps its colour, and its name always shows
  beside it.
- The accent is used verbatim and never lightened. It fails the 4.5:1 text floor, so it
  goes only on non-text marks: the focus ring, the selected event's outline and the now
  line.
- Links are ink, with an accent underline.
- The selected event sits on the `selected` band. A source colour never marks selection or
  focus.
- Secondary text is `muted`, in both themes.

### Surfaces, type and shape

- A surface sets itself apart by a shift in background, a `rule` hairline and a whisper of
  depth. The timeline frame and the event detail panel take depth; controls take a very
  subtle depth gradient and nothing louder.
- Radii nest by size: 12px panels (`--radius-md`), 6px controls (`--radius-sm`), 3px
  swatches and marks (`--radius-xs`).
- The system sans carries prose. Berkeley Mono leads the code stack, and readers without
  it get their platform's mono.
- Page structure is left-aligned.
- An empty state is one plain sentence, as the SVG's "No events." is.

### Motion

- Every state change takes 240 ms ease-out (`--dur-state`): hover, focus, selection, and
  the detail panel arriving.
- Reduced motion stops every transition and animation.

### Keyboard

- Keyboard first. Platform conventions always work, and vim keys sit on top where they
  don't collide with typing: `j`/`k` between events, `/` to search, `?` for every key,
  `esc` to clear the selection.
- Each control shows the key that activates it on the control itself. The hints are on by
  default, a setting hides them, and touch screens never show them.

### Themes, print and sound

- A light and a dark theme, following the system, with the page's own toggle remembered
  per reader.
- Print is always light.
- No sound ([`exceptions.md`](exceptions.md#no-sound-on-the-export-page)).

## SVG export

- A still picture on a white card, so it reads on any page it is pasted into. It takes the
  light tokens and labels each lane in its source's colour.

## Terminal

### Colour and emphasis

- The 16 ANSI slots only, so the user's theme picks every shade.
- Colour never carries meaning alone: evidence and comments, gaps, day breaks, the current
  timeline, an overlay's timelines and the cursor each have a glyph or word as well.
- The viewer spends bold on one element: the loud gaps, silences of 20 minutes or more,
  which a plain log can't show.
- No text in the viewer that carries information is faint.
- Words in the viewer take the terminal's default foreground, the one colour every theme
  draws at its own contrast; colour marks only glyphs and rules.
- The cursor row is reverse video, but for a timeline's `▍` and its pills, which turn back
  to normal video.
- Without colour (`--no-color`, `NO_COLOR`, `TERM=dumb`, or output that is not a terminal)
  output is plain text.

### Frames and icons

- Forms sit in a rounded box-drawing frame: the title set into the top edge, the timeline
  and its key at the top right, the running count at the bottom right.
- A Nerd Font glyph sits beside each field's title, the frame's timeline and the
  suggestions. Where coroner can't tell that the terminal draws Nerd Font glyphs, they
  fall back to the emoji, which every terminal draws two cells wide.
- Full-width box-drawing rules divide the viewer's days and its loud gaps, and set the
  time strip apart from what sits above it.
- The viewer's detail pane takes the forms' frame shape: rounded, with its head set into
  the top edge and its counts into the bottom edge.
- Each key hint names its key beside a one-word action, as `J/K detail`.

### Command output

- Say what changed, then suggest the next command.
- On a colour terminal, ✓ marks each change, → marks the next command, and an error sits
  in a rounded red frame, headed `✗ Error`, with its hint inside on a → line.
- Piped output, `NO_COLOR` and the JSON error envelope stay plain: no symbols and no
  frame.

## Terminal viewer

`timeline view` and its picker, `timeline list`. The terminal rules above hold here too.
Pills and icons are `timeline view`'s, not the picker's.
[The 2026-12-07 decision](decisions.md#2026-12-07-viewer-redesign) says why the rows, the
strip, the pills, the timeline colours, the emphasis, the icons and the several-timelines
view were picked.

### Screen

- Top to bottom: the header, the list, the strip, the status line and the key bar.
- The header takes 2 lines, or 3 when several timelines are open: the third holds the
  legend.
- Header line 1: one timeline's name, its title cut with `…` so the zone always shows, and
  `times in <zone>`; with several timelines, the overlay's name or `<n> timelines`, and
  the zone.
- Header line 2, joined by ` · `: the event count, then `n copies folded` while copies
  fold, then each filter as
  `timeline: checkout · source: a or b · tag: x and y · text: "…"`, the timeline shown
  alone first; the span, as `Tue Nov 17 → Tue Nov 24`, from the days the list files the
  first and last events under, over every event; the first two distinct refs and
  `+n refs`; and `n timeline annotations (i)` when there are any. When it does not fit, it
  drops the refs, then the span, whole; the count, the filters and the `(i)` hint never
  drop, and a line still too wide is cut from the right, the hint first.
- Header line 3, with several timelines: the legend, an item per timeline, as
  `1▍checkout 46`, three spaces apart; the first nine numbered, each count under the
  filter. A timeline hidden while another shows alone reads `2▯ledger-db 22`: `▯` in its
  colour in place of `▍`, with its count. Where it does not fit, the names cut to one
  shared width, then drop, then the counts drop.
- The strip takes 3 lines, or 2 and a line per lane, shown when the terminal has at least
  24 rows. With several timelines open it gives each shown timeline a lane only while at
  most 8 timelines are shown and the list and the pane together keep at least 15 rows, so
  a timeline shown alone always gets its lane; otherwise all timelines share one strip (§
  Strip).
- While a source, tag or text prompt is open, the key bar's line lists its matches,
  `tab ›current · other · …`, the current one marked `›` and `…` ending them while more
  lie past the row. Its keys fall back to `esc close` where they do not fit. With nothing
  typed it lists names without `tab`, then `enter apply • esc close`.
- A did-you-mean offers only a name the timeline carries. With none to offer, a name that
  can't be a source or tag gets the grammar: `· use a-z, 0-9 and . _ : / -`.
- The status line holds the open prompt. Otherwise it holds the newest message, which the
  next key clears.
- When a change to the database rereads the timelines, the status line says how many
  events arrived, `3 new events`, and `· 2 hidden by the filter` when the filter hides
  some. The count adds up until the next key, and it never replaces another message. A
  change waits while a prompt is open.
- The key bar shows the keys of what has the keyboard: the list's; an open jump, link,
  attachment or search prompt's `enter <action> • esc close`; the key list's
  `esc close • q quit`; the overview's `↑/↓ scroll • esc close • q quit`. The list's
  source, tag and text filter keys share one `s/t/f filter` hint. With several timelines
  open, `1–5 solo` comes first, after `J/K detail` when it shows, the range reaching the
  last numbered timeline, with `0 all` after it while a timeline is hidden. `=` comes
  next, named for what it will do, `= unfold` or `= fold`, and shows only when folding
  changes the rows. From a submitted search until esc or a blank search clears it,
  `n/N match` stands in for `/ search`. After `@ jump` the bar shows `l link`, or
  `bksp back` in its place while there is a way back. At 80 columns `@ jump`, `l link`,
  `bksp back` and `i overview` yield as needed, while `/ search` or `n/N match` keeps its
  place. At 60 columns with several timelines open, `s/t/f filter` and `/ search` yield to
  `1–5 solo` and `0 all`, and `= unfold` where copies fold, while `?` lists every key.
- A bar too wide for the window drops the hint before its last two until it fits, so
  `i overview` goes first and the list's `? keys • q quit` last.
- The time zone shows once, in the header.
- The screen works down to 60×20, where the list keeps at least 8 rows over the pane.

### Strip

- Row 1: the strip's top edge, a `─` rule across the window, with day labels set into it a
  space either side, each where its day's first event falls. The last day's is placed
  first, ending at the right edge if it would run past it. An earlier day's shows only
  where it clears the label before it and ends at least one space before the last day's; a
  label wider than the window never shows.
- Row 2: how many events fall in each column, on an axis where each silence takes width in
  proportion to log(1 + its minutes), so a burst spreads out while a silence of days still
  reads longer than one of minutes. Silences of 20 minutes or more are labelled with their
  length (`28m`, `3d`). A day-precision event takes the column of the event before it and
  labels no day of its own, so a timeline of them alone shows no strip.
- Row 3: a bracket under the events whose row shows in the list, and `▲` under the cursor
  with its time and the timeline's short name and `#seq`. The cursor label goes after the
  bracket's right end, else before its left end, so both ends stay readable; only when
  neither side has room does it go over the bracket, after `▲`, else before it, else cut
  to the axis.
- The strip shows the events loaded, so under a filter it shows the matches
  ([EXC-2546](https://linear.app/macintacos/issue/EXC-2546/add-a-time-strip-along-the-bottom-edge)).
- Lanes show only while the list and the pane together keep at least 15 rows and there are
  at most 8 timelines shown; otherwise the strip is EXC-2546's single row
  ([EXC-2566](https://linear.app/macintacos/issue/EXC-2566/give-each-timeline-a-lane-in-the-time-strip)).
- Lanes: the day row's labels and the marker row shift right by the rows' timeline column,
  and the day row's rule runs across that column too; a lane per timeline takes the count
  row's place, headed by its `▍` and short name cut to that column. `•` marks a column
  holding its events and `━` runs across an interval, in the timeline's colour; `│` marks
  the cursor's column in a lane with no mark there. With no count row there are no silence
  labels. A timeline shown alone always gets its own lane, even where every timeline's
  lanes did not fit.
- The lanes share one axis, which spaces events by the time between their starts and
  reserves no label room, so time one timeline's interval covers still shows another's
  quiet.

### Rows

- Each event takes one line: the gutter, the time, the text, its `cause:` tags as pills,
  then the source pill and the badges, then the event's `#seq`.
- A badge is an icon and a count, `🧾n` evidence, `💬n` comment, `📎n` attachment and
  `🔀n` link, a kind with none left out. Badges take no colour.
- The time takes at most 9 cells. `~` marks an approximate time, and a day-precision event
  reads `all day`. Milliseconds and an event's own offset move to the detail's meta line.
- A row's source pill has no icon, since its column already says what it holds: a cell of
  padding each side, 2 cells of chrome. The detail keeps the `📡`.
- The source column is as wide as the widest source pill, up to a quarter of the width
  less 8 cells plus the pill's 2, and never so wide that the text gets fewer than half the
  cells left after the timeline column. It drops below 60 columns, or when it would hold
  fewer than 5 cells of name. With a 28-cell source and three badge kinds, the source
  drops at 60 columns, holds 8 cells of name at 80 and takes its 24-cell cap at 120, and
  the text gets 31, 40 and 66 cells.
- Columns are measured over every event of the timelines, whatever a filter keeps, so a
  filter never moves them.
- A row whose text would get fewer than 25 cells drops its badges before its text shrinks.
- An interval's length reads `↦1h36m`, before its text.
- An event's `cause:` tags show after its text as pills of their values alone, `root`,
  with no key or icon, in at most a third of the text cell: the pills that fit whole, then
  `+N` for the N left out. A pill is cut inside its chip only when not even the first fits
  with its `+N`, and then leaves room for it, as `r… +1`. Its other tags show in the
  detail.
- A row names its copies before its `cause:` pills, in at most half the text cell:
  `≡ <short name>` for each other member on a folded row, and `≡ ledger-db#16` or
  `⇠ checkout#19` for each direct twin on a copy shown alone.
- A text cut that lands after a space drops the space before its `…`.
- The gutter's second cell holds `◆` on a row the search matches, and is blank otherwise.

### Detail

- From 110 columns the pane sits beside the list, taking half the width, with one blank
  column between them. Below 110 it sits under the list at a fixed height: half the region
  the list and pane share, at least 3 rows, and always leaving the list a row. Where that
  leaves the pane fewer than its two edge rows, no pane is drawn and the list takes the
  whole region.
- The frame's top edge holds `#seq · time`; its bottom edge holds the non-zero annotation,
  link and file counts, then `↓ more` while lines remain below. `↓ more` is never dropped:
  on a narrow edge the counts make room for it, the last count dropping first, then the
  first cut with `…`.
- The pane returns to its top whenever its event changes. Before the `l` or `o` prompt
  opens, the pane scrolls to the numbered link or attachment lines, as many as fit, from
  the first.
- The detail pane shows the event under the cursor and follows the cursor: the full text
  wrapped, a meta line, the tags with `cause:` and `phase:` first, as pills, the links,
  then each annotation under its own head, `🧾 evidence  [📡 source]  👤 author`, then
  each attachment as `📎 name · size`, numbered when the event has several, and ending in
  the hint `o open`, or `o export` where `o` shows the export command instead.
- A folded row's detail then shows each folded copy under its own head, the timeline's
  `▍`, its short name and `#seq` at the detail indent, with its own annotations, tags and
  attachments; a copy's attachments carry no `o` hint.
- The meta line holds, with several timelines open, the event's timeline in full and its
  title first; then the source pill, `👤 author`, `🔗 URL`, the end time and length, the
  seq and the exact time with milliseconds and own offset, where the event has them,
  separated by two spaces.
- The meta line and the tags pack whole items to the width. An item wider than the line
  splits on its own and ends its line. It breaks between words, a word wider than the line
  breaks at the edge, and an icon stays with its text.
- A comment wraps. Evidence keeps its lines and indentation, and a line cut at the edge
  ends in `…→`, so nothing is lost silently.
- Each link takes one line after the tags: one pill holding its relation and the far event
  as its timeline's [short name](#several-timelines) and `#seq`, as
  `🔀 ≡ same as ledger-db#16`, padded to the widest of the event's link pills, then two
  spaces and that event's text, cut with `…` at the edge. When the event has several
  links, each line starts with its number.
- A comment's head and text read in italic; evidence stays roman.

### Overview

- `i` replaces the list with the overview, under the header: `Overview`, a blank line,
  then a block per timeline: its short name, or with several timelines its legend item and
  count under the filter, and title, its refs packed at the detail's indent with ` · `,
  and its annotations on the whole timeline drawn as in the detail, attachments as
  `📎 name · size` lines.
- Then `Tags`, each as `tag n`, `cause:` and `phase:` first, and `Sources`, each as
  `source n` by name, packed with two spaces and counted over every event. With none,
  `No tags.` or `No sources.` sits under the heading.
- No colour or bold beyond what the detail's annotations use and a head's `▍`.
- `↑`/`↓`, `pgup`/`pgdn` and `g`/`G` scroll it; `esc` or `i` closes it and `q` quits.

### Gaps

- 20 minutes or more is a loud gap: a rule, `── 28m · nothing recorded ───`, its line in
  the gap colour and its label bold in the default foreground.
- A loud gap and a day break before the same event merge into one rule, the day first:
  `── Fri 2026-09-11 · 46m · nothing recorded ───`.
- With one of several timelines shown alone, the rule names it:
  `── 28m · nothing in checkout ───`.
- 10 to 20 minutes is a quiet `┆  13m` line, under the day's rule when a day starts at the
  same event.
- 5 to 10 minutes is a `┆` in the next row's gutter, distinct from the `│` that marks a
  comment's lines in the detail. On the cursor row `›` takes the gutter.
- Both `┆` sit in the gutter's first cell, in the gap colour without bold.
- Each tier includes its lower bound and stops short of the next.
- A day-precision event neither starts nor ends a gap. A gap's line stays right above the
  event that ends it, even when an all-day row falls inside the silence.
- Under a source, tag or text filter the list shows no gaps; the strip keeps the matches'
  silences.
- `]`, `[`, `}` and `{` never wrap: at an end the status line says `no later loud gap`,
  `no earlier loud gap`, `no later day` or `no earlier day`, and under a source, tag or
  text filter `]` and `[` say `no gaps under a filter`.

### Search

- A match is a row whose event, or a copy folded into it, holds the query in its text or
  the body of one of its annotations, ASCII letters folded. Search reads the events listed
  and never hides or reorders one.
- A matched row carries `◆` in the gutter's second cell. In the pane, every line the query
  shows on carries `◆` in the same cell, so matches line up in one lane.
- Each place the query shows, on an unselected row or a detail line, is underlined. The
  cursor row keeps its `◆` but no underline, since it is in reverse video. With `NO_COLOR`
  the underline goes, and the `◆` lane alone says where the query shows.
- When enter, `n` or `N` lands on a row whose annotation or folded copy holds the query,
  the pane scrolls so the first marked detail line shows.
- The status line says `match 2 of 5`, adding `, wrapped to the first` or
  `, wrapped to the last` on a wrap. A query nothing matches says `no match for "…"`, and
  `n` or `N` with no search says `press / to search`.
- Esc clears the search and its marks.

### Glyphs and icons

- Rules, bars and marks each measure one cell in `lipgloss.Width`, and come from the
  blocks the viewer already draws: box drawing, block elements, geometric shapes and
  arrows. The punctuation and symbols `·`, `•`, `›` and `≡` qualify too.
- Icons come from the one table in `internal/icons` the forms read too
  ([`tokens.md`](tokens.md#icons)): a Nerd Font glyph where coroner can tell the terminal
  draws it, otherwise the emoji.
- A column of icons takes its width from the set in use: the badge column is as wide as
  the badges it renders.

### Pills

- On a row, the source and the `cause:` tag's value are pills without an icon; in the
  detail, every source, tag and link is a pill with its icon.
- On a folded row, each other copy is a pill naming its timeline, as `≡ customer-impact`
  ([EXC-2564](https://linear.app/macintacos/issue/EXC-2564/fold-copies-across-timelines-into-one-row)).
- Tags, sources and links sit in chips drawn in reverse video of the default colours, with
  a cell of padding on each side, or a rounded cap in its place where glyphs draw.
- On the cursor row, a pill turns back to normal video.

### Several timelines

- Each row starts with a `▍` in its timeline's colour, then the timeline's short name.
- A short name is the timeline's name less the longest prefix, ending at a `-`, that it
  shares with another timeline in the view, so `inc-7314-checkout` reads `checkout` and
  `ledger-v4.12-rollout`, which shares none, stays whole. Names whose short forms would
  match stay whole.
- The timeline column is as wide as the widest short name, up to a quarter of the width
  but at least 16 cells (16 at 60 columns, 20 at 80, 30 at 120), widened up to 32 while
  two cut names match. A longer name is cut with `…`.
- The header's third line is a legend of `1▍checkout 46` items: each timeline's number,
  `▍`, short name and count under the filter (§ [Screen](#screen)).
- On the cursor row the `▍` keeps its colour; the cells either side reverse.
- `1` to `9` show the timeline with that number alone, as a filter with its own gaps; the
  same number or `0` shows every timeline. The legend keeps every timeline, a hidden one
  marked `▯` with its count. With one timeline open the keys do nothing.
- Colours go to timelines in legend order: blue, magenta, cyan, green, yellow, then round
  again. Never red, and never a bright slot.
- Copies at the same instant fold into one row
  ([EXC-2564](https://linear.app/macintacos/issue/EXC-2564/fold-copies-across-timelines-into-one-row)).

### Untrusted text

- Event text, evidence, URLs, refs, names and attachment names never reach the terminal
  raw: control characters and escape sequences show as visible text, in the form
  `event list` prints them: `\t`, `\n`, `\r`, `\xNN` for other C0 controls and DEL, and
  `\uNNNN` for C1. Line breaks and tabs are the exception, since the detail keeps
  evidence's line breaks and indentation.
- A pill shows its source, tag or link target the same way, inside the chip.

### Keys

Today's keys are the viewer's in `newKeyMap()` in `internal/viewer/keys.go` and the
picker's bubbles list keys that `Pick()` sets in `internal/viewer/picker.go`; the list's
`/` searches and the picker's `/` filters. `x` clears every filter, and tab takes a
prompt's current match or the status line's did-you-mean. On the list, ctrl+d and ctrl+u
move half a page, `]` and `[` go to the next and previous loud gap, `}` and `{` to the
next and previous day, and `J` and `K` scroll the detail pane. With several timelines
open, `1`–`9` show that timeline alone, `0` shows every timeline again, and `=` folds or
unfolds copies. `?` describes every key in whole words and lists esc once, described as
`clear`. `o` opens the cursor event's attachment; it stays out of the short key bar and
`?` lists it as `o  open attachment`.

Esc on the list clears the search first, then, with no search open, every filter
(EXC-2551, EXC-2552).

With several timelines open, the list also takes these:

| Key | Where | Does | Issue |
| -- | -- | -- | -- |
| `1`–`9` | list | show that timeline alone | [EXC-2565](https://linear.app/macintacos/issue/EXC-2565/show-one-timeline-alone-in-a-combined-view) |
| `0` | list | show every timeline | [EXC-2565](https://linear.app/macintacos/issue/EXC-2565/show-one-timeline-alone-in-a-combined-view) |

### Picker

- The picker draws its own header, `Timelines`, and under it a status line: the cursor's
  position, `2 of 4`, then `matching “<text>”` under a filter, or
  `nothing matches “<text>”` alone, then `· <k> marked` while any row is marked. A message
  such as `enter and space act on timelines, not overlays` replaces it until the next key.
- The header, the status line and the key bar sit flush left, as the viewer's do; rows
  keep a two-cell gutter.
- Each row takes two lines. The first holds the mark cell, the `*` cell for the current
  timeline, the name and the title, cut only at the window's edge; the second sets the
  details two cells in from the name. A day-precision last event reads `last <date>`, its
  own date rather than the day the zone files it under, then `–<end date>` when it spans
  days, with `~` before the date when approximate.
- The cursor row starts with `›` on its first line only, and both lines are reverse video.
- A marked row shows `◆`, plain, in its own cell, a space before `*`.
- Overlay rows follow the timelines in name order, with an empty mark cell and
  `overlay of` and their members' short names as the title; the word `overlay` tells them
  apart.
- The key bar reads actions, then `?`, then `q`:
  `enter use • v view • space mark • / filter • ? keys • q quit`. Under an applied filter
  it adds `esc clear`.

## Docs site

- Zensical's stock layout, with its palette taken from the export's: warm paper and
  near-black grounds and the violet accent.
