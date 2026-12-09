# Read an incident in the viewer

*Audience: people who use coroner and want to read a timeline's events at a terminal.*

On a terminal, `coroner timeline view` opens an interactive viewer of a timeline's events
in the order they happened. Press `?` to list the keys and `q` to quit.

## Open a timeline

```sh
coroner timeline view
coroner timeline view mongo-outage
```

Without a name, an id or `-t`, the viewer shows the timeline that `CORONER_TIMELINE` or
[`coroner timeline use`](../reference/cli/coroner_timeline_use.md) selects. Times read in
the zone `--tz` names, by default the config file's `default_timezone`, then UTC. The
header's right side names the zone, as `times in America/New_York`.
[Timestamps and time zones](../explanation/timestamps-and-timezones.md) explains how
coroner reads and shows times.

A timeline with no events says `No events yet. Add one with:` above the command that adds
one to the timeline on screen, its name quoted for the shell:

```sh
coroner event add -t 'mongo-outage' '<text>'
```

## View several timelines as one

```sh
coroner timeline view --overlay inc-7314-all
coroner timeline view -t mongo-failover -t checkout-latency-regression
```

`--overlay` opens an overlay saved with
[`coroner overlay create`](../reference/cli/coroner_overlay_create.md) in place of a `-t`
for each of its timelines, and takes neither `-t` nor a timeline name beside it.

The viewer merges their events in the order they happened; events at the same instant
order by timeline ID, not the order `-t` or the overlay names them, then by seq. The
header's first line names the overlay opened with `--overlay`, or counts the timelines, as
`2 timelines`, and shows no title; the overview (`i`) lists each timeline with its title.
An overlay viewed from the picker reads as a count too. Each row starts with a `▍` in its
timeline's color, then a column naming the timeline by its short name. A short name drops
the longest prefix, ending at a `-`, that the name shares with another timeline in the
view, so `inc-7314-checkout` reads `checkout` and `inc-7314-ledger-db` reads `ledger-db`,
while `ledger-v4.12-rollout`, which shares no prefix, stays whole. Names whose short forms
would match stay whole. The column is as wide as the widest short name, up to a quarter of
the window but at least 16 cells. The viewer cuts a longer name with `…`.

The header's third line is the legend: each timeline's number, its `▍` and short name, and
how many of its events the source, tag and text filters keep, 0 when none match. It
numbers the timelines in the order `-t` or the overlay gives them, the first nine only.
Where the legend does not fit, the names shrink to one shared width, then drop, then the
counts drop. Colors go blue, magenta, cyan, green and yellow in legend order, then start
again, so the same timelines get the same colors each time. The cursor row's highlight
leaves the `▍` in its color. A timeline hidden while another shows alone keeps its place,
color and count, with `▯` in place of its `▍`.

Here is `inc-7314-all` after `@ Nov 19 19:33`; at 80 columns this overlay has no room for
its source column:

```text
inc-7314-all                                           times in America/New_York
98 events · 12 copies folded · 7 timeline annotations (i)
1▍checkout 46   2▍ledger-db 22   3▍ledger-v… 17   4▍edge-tls 9   5▍customer… 16
  ▍ledger-db              19:19:42 Checkpoint took 48 s (wrote…  🧾1 💬1      #8
  ▍customer-impact        19:20    ↦30m 140 tickets tagged che…  💬1 📎1      #5
  ▍checkout               19:22    Decision: roll the edge cer…              #10
  ▍edge-tls               19:24:50 ↦6m Cert rollback propagati…  🔀1          #6
  ▍checkout              ~19:25    Someone on the bridge menti…  💬1         #11
  ▍ledger-db             ~19:26:00 Replication lag on db-ledge…  📎1          #9
  ▍checkout               19:31:05 Edge cert rollback complete…  🔀1         #12
› ▍checkout               19:33    checkout-api pods healthy,…               #13
╭─ #13 · 2026-11-19 19:33 EST ─────────────────────────────────────────────────╮
│    checkout-api pods healthy, but ledger calls time out at the 3 s deadline  │
│    inc-7314-checkout  Checkout 5xx storm during the Early Access email blast │
│     📡 slack   👤 priya  #13  2026-11-19 19:33 EST                           │
│     🔖 phase:triage   🔖 hypothesis   🔖 ledger                              │
│                                                                              │
╰──────────────────────────────────────────────────────────────────────────────╯

1–5 solo • = unfold • s/t/f filter • / search • @ jump • ? keys • q quit
```

Copies on two timelines share one row ([Fold copies](#fold-copies)).

A view of several timelines measures gaps across all of them, so one timeline's own
silences vanish under the others' events. `1` to `9` show the timeline with that number in
the legend alone, with its own gaps; the same number again, or `0`, shows every timeline.
Showing one timeline is a filter: the header names it, `x` and `esc` clear it with the
other filters, and a refresh keeps it. The cursor stays on its event, or moves to the
nearest one in time, the search carries over, and the pane follows the cursor. With one
timeline open the keys do nothing. Here is `inc-7314-all` after `1`, then
`@ Nov 19 20:18`; rows still name their copies in the hidden timelines:

```text
inc-7314-all                                           times in America/New_York
46 events · timeline: checkout · 7 timeline annotations (i)
1▍checkout 46   2▯ledger-db 22   3▯ledger-v… 17   4▯edge-tls 9   5▯customer… 16
┆ ▍checkout               19:41:09 5xx jumps to 31%: ledger wr…  🧾1 💬1 🔀1 #16
  ▍checkout               19:42    Upgraded to SEV-1 and paged…              #17
  ▍checkout               19:44    DeShawn takes incident comm…  💬1         #18
  ▍checkout               19:47:30 Status page:…   ⇢ customer…   🔀1         #19
  ▍checkout               19:49    ⚠️ Stripe webhooks backing…               #20
  ▍checkout               19:50    Zendesk: 140 tickets tagged…              #21
  ── 28m · nothing in checkout ─────────────────────────────────────────────────
› ▍checkout               20:18:30 pg_stat_state…  ≡ ledge…  +1  🧾2 💬3 🔀1 #22
╭─ #22 · 2026-11-19 20:18:30 EST ──────────────────────────────────────────────╮
│    pg_stat_statements: the top query is the tax_adjustments lookup by        │
│    order_id, a seq scan over 11M rows                                        │
│    inc-7314-checkout  Checkout 5xx storm during the Early Access email blast │
│     📡 slack   👤 deshawn  #22  2026-11-19 20:18:30 EST                      │
│     🔖 cause:root   🔖 phase:triage   🔖 db   🔖 query                       │
╰─ 5 annotations · 1 link · 1 file · ↓ more ───────────────────────────────────╯

J/K detail • 1–5 solo • 0 all • s/t/f filter • / search • ? keys • q quit
```

The picker opens several too: mark them with space and press `v`
([Pick or view timelines](#pick-or-view-timelines)).

## Fold copies

The same event is often recorded on two timelines: a status-page update on both `checkout`
and `customer-impact`, or a finding copied from one to another. Events at the same instant
on different timelines, joined by a `same_as` or `copied_from` link, are a set of copies,
and a chain of them, such as three timelines each linked to the next, is one set. With
several timelines open, each set shows as one row, whose pills, after the text, name the
other copies' timelines by short name, as `≡ customer-impact`. The header counts the
copies folded away after the event count, as `98 events · 12 copies folded`; the legend
still counts each timeline's own events.

Here is `inc-7314-all` at 120 columns:

```text
inc-7314-all                                                                                   times in America/New_York
98 events · 12 copies folded · Tue Nov 10 → Tue Nov 24 · INC-7314 · PD-88412 · +6 refs · 7 timeline annotations (i)
1▍checkout 46   2▍ledger-db 22   3▍ledger-v4.12-rollout 17   4▍edge-tls 9   5▍customer-impact 16
  ▍checkout          ~19:10    #support-escalations:…    #6 ╭─ #13 · 2026-11-19 19:33 EST ─────────────────────────────╮
  ▍checkout           19:11:02 Priya acked PD-88412      #3 │    checkout-api pods healthy, but ledger calls time out  │
  ▍checkout           19:12    Opened #inc-7314 and d…   #5 │    at the 3 s deadline                                   │
  ▍ledger-db          19:12:15 autovacuum on tax_adju…   #7 │    inc-7314-checkout  Checkout 5xx storm during the      │
  ▍checkout           19:14:40 Status page…  ≡ custo…    #7 │    Early Access email blast                              │
  ▍checkout           19:16    Marcus susp…  ≡ edge-…    #8 │     📡 slack   👤 priya  #13  2026-11-19 19:33 EST       │
  ▍checkout           19:18:20 Cloudflare:…  ≡ edge-…    #9 │     🔖 phase:triage   🔖 hypothesis   🔖 ledger          │
  ▍edge-tls           19:19    No handshake errors in…   #5 │                                                          │
  ▍ledger-db          19:19:42 Checkpoint took 48 s (…   #8 │                                                          │
  ▍customer-impact    19:20    ↦30m 140 tickets tagge…   #5 │                                                          │
  ▍checkout           19:22    Decision: roll the edg…  #10 │                                                          │
  ▍edge-tls           19:24:50 ↦6m Cert rollback prop…   #6 │                                                          │
  ▍checkout          ~19:25    Someone on the bridge…   #11 │                                                          │
  ▍ledger-db         ~19:26:00 Replication lag on db-…   #9 │                                                          │
  ▍checkout           19:31:05 Edge cert rollback com…  #12 │                                                          │
› ▍checkout           19:33    checkout-api pods heal…  #13 ╰──────────────────────────────────────────────────────────╯
Nov 10 Nov 11  Nov 12  Nov 13 ───── Nov 17 Nov 18 Nov 19 ───────── Nov 20 ─────────────────────────────────────── Nov 23
▁·22h··▁··20h··▁··21h··▁·3d··▁··1d··▁·22h··▁·15h··▁▁▁█▁▁▁▁ ▁21m·▁▁ ▁·3h·▁·4h··▁48m·▁·30m·▁·30m·▁▁20m·▁·32m·▁·5h·▁··2d··▁
                                                     ▲ Thu 19:33 checkout#13

1–5 solo • = unfold • s/t/f filter • / search • @ jump • l link • i overview • ? keys • q quit
```

`=` unfolds every set, so each copy takes its own row, and `=` again folds them. Unfolded,
a copy's row names its direct twins, as `≡ ledger-db#16` for a `same_as` link or
`⇠ checkout#19` for an event copied from checkout #19, and the key bar shows `= fold`. A
copy whose twins the filter hides shows alone with its mark, folded or not.

The detail pane shows every copy of a folded row, each under a head of its timeline's `▍`,
short name and `#seq`, with its own annotations and tags. The row's badges are its own
event's. `l` follows the row event's own links and `o` opens its own attachments; a copy's
attachments show without the `o` hint, so unfold with `=` to follow a copy's links or open
its attachments. Search, `@` and `l` that land on a folded copy land on its row. The strip
counts each set once.

## Open it filtered

```sh
coroner timeline view --source mongod --source slack --tag election
coroner timeline view --contains stepped
```

- `--source` keeps events from that source; repeated, it keeps events from any of them.
- `--tag` keeps events with that tag; repeated, it keeps events with all of them.
- `--contains` keeps events whose text contains the text, ignoring case.

They keep the events `coroner event list` keeps with the same flags. The header's second
line names each filter, and the `s`, `t` and `f` prompts open holding these values:

```text
mongo-outage  Primary election storm                   times in America/New_York
3 events · source: mongod or slack · tag: election · 1 timeline annotation (i)
```

With several timelines open, the legend counts what the filter keeps, so a 0 says that
timeline has no matching event. `inc-7314-all` opened with `--tag canary`:

```text
1▍checkout 0   2▍ledger-db 0   3▍ledger-v4.… 3   4▍edge-tls 0   5▍customer-i… 0
```

## Read the rows

```text
mongo-outage  Primary election storm                   times in America/New_York
5 events · Thu Sep 10 → Sat Sep 12 · 1 timeline annotation (i)
  ── Thu 2026-09-10 ────────────────────────────────────────────────────────────
›  23:14:07 Primary stepped down                              mongod  🧾1 💬1 #2
  ── Fri 2026-09-11 · 46m · nothing recorded ───────────────────────────────────
  ~00:01    Pager fires for db-2                              slack           #1
┆  00:10    ↦30m Replica lag above 30s                        mongod          #4
   00:42:30 Deploy rolled back                                                #3
  ── Sat 2026-09-12 ────────────────────────────────────────────────────────────
   all day  Postmortem drafted                                                #5
╭─ #2 · 2026-09-10 23:14:07 EDT ───────────────────────────────────────────────╮
│    Primary stepped down                                                      │
│     📡 mongod   #2  2026-09-10 23:14:07 EDT                                  │
│     🔖 phase:detect   🔖 election                                            │
│    🧾 evidence   📡 mongod   👤 julian                                       │
│    ▌ replSetStepDown called                                                  │
│    ▌ term 12 -> 13                                                           │
╰─ 2 annotations · ↓ more ─────────────────────────────────────────────────────╯

J/K detail • s/t/f filter • / search • @ jump • l link • ? keys • q quit
```

The header's first line holds the timeline's name, its title and `times in <zone>`; a long
title is cut with `…` so the zone always shows. The second line holds, joined by ` · `:

- the count of rows (`1 event`, `5 events`), then `N copies folded` while copies fold,
  then each filter, as `timeline: checkout`, `source: slack`, `tag: db` and `text: "lag"`;
- the days the timeline spans, as `Thu Sep 10 → Sat Sep 12`, counted over every event
  whatever the filter keeps;
- the first two refs of the timelines on screen, then how many more, as `+2 refs`;
- how many annotations sit on the whole timeline rather than an event, as
  `1 timeline annotation (i)`, where `(i)` names the key that shows them
  ([Read the overview](#read-the-overview)).

A second line too wide for the window drops the refs, then the span, so the count, the
filters and the annotation count stay; at 80 columns the demo timeline reads
`46 events · Tue Nov 17 → Tue Nov 24 · 4 timeline annotations (i)`. When the count and the
filters alone are wider than the window, the line is cut from the right, and the
annotation count goes first.

Each row reads, left to right:

- when several timelines are shown, the timeline's `▍` in its color and its short name;
- the time;
- the text on one line, led by an interval's length, as `↦30m`;
- the event's `cause:` tags, each a pill of its value, as `root`, in up to a third of the
  text's room, with `+N` for any that don't fit;
- the source, a pill, as `slack`;
- the badges: `🧾n` evidence, `💬n` comments, `📎n` attachments and `🔀n` links, where the
  event has any;
- `#seq`, the event's seq: a counter its timeline gives each event as it is added, so seqs
  can run out of order.

A pill is its text in reverse video, so it reads as a chip even with `NO_COLOR`; in the
detail it also carries its icon. The source column narrows, and drops below 60 columns or
when it would hold too little of the name, to keep the text at least half the room the
timeline column leaves. A row whose text would get fewer than 25 cells drops its badges
before its text shrinks. The viewer cuts text too long for its row with `…`. The cursor
row starts with `›` and is highlighted in reverse video, and its pills turn back to normal
video. A row after a short silence starts with `┆`
([Spot the gaps and the days](#spot-the-gaps-and-the-days)).

The time column holds at most 9 cells, and the zone is named only in the header:

- A leading `~` marks an approximate time.
- A row shows the clock to the second, as `23:14:07`, or to the minute or hour the event
  was recorded to, as `00:10` or `10:--`; an event recorded to the day reads `all day`.
- An event recorded to the hour in another offset shows that offset's clock, as `10:--`,
  without the offset, so its time is not in the header's zone.
- An event recorded to the day in another offset reads `all day` under the day its instant
  falls on in the header's zone, which can differ from its own date.
- An interval shows its start, and its length starts its text, as `↦30m`.

Milliseconds, an event's own offset, a part's date, its end time and its tags other than
`cause:` are not on the row; the detail pane shows them, as does
`coroner event view <seq>`.
[Timestamps and time zones](../explanation/timestamps-and-timezones.md) explains how an
event's time is kept.

## Spot the gaps and the days

Gaps are the stretches the timeline does not explain yet. A silence starts where the
earlier events end: at the latest end time, or the latest start for an event with no end.
It stops at the next event's start. An event recorded to the day says nothing about the
time of day, so a silence passes over it and neither starts nor ends at it. Lengths read
`46m`, `3h17m` or `2d03h`, and the longer the silence, the louder the viewer marks it,
always at the event that ends it:

- 20 minutes or more: a rule reading `── 28m · nothing recorded ───`, its line in yellow
  and the screen's only bold. When a day starts at the same event, the day's rule carries
  it: `── Fri 2026-09-11 · 46m · nothing recorded ───`.
- 10 to 20 minutes: a `┆  13m` line above the event.
- 5 to 10 minutes: a `┆` at the start of the event's row, which the cursor's `›` covers.

In the rows screen above, #4 starts at 00:10 and runs 30 minutes (`↦30m`), to 00:40; #3
starts at 00:42:30, so no gap separates them. This screen shows every tier:

```text
inc-7314-checkout  Checkout errors                     times in America/New_York
9 events · Thu Sep 10 → Fri Sep 11
  ── Thu 2026-09-10 ────────────────────────────────────────────────────────────
›  19:36:00 Checkout errors climb                                             #1
┆  19:41:09 5xx jumps to 31%                                                  #2
┆  19:50:00 Zendesk tickets spike                                             #3
  ── 28m · nothing recorded ────────────────────────────────────────────────────
   20:18:30 pg_stat_statements top query                                      #4
┆  20:24:00 Hypothesis: index from 0194                                       #5
┆  17m                                                                          
╭─ #1 · 2026-09-10 19:36:00 EDT ───────────────────────────────────────────────╮
│    Checkout errors climb                                                     │
│    #1  2026-09-10 19:36:00 EDT                                               │
│                                                                              │
│                                                                              │
│                                                                              │
│                                                                              │
╰──────────────────────────────────────────────────────────────────────────────╯

s/t/f filter • / search • @ jump • l link • i overview • ? keys • q quit
```

Under a source, tag or text filter the list shows no gaps: a silence between the events a
filter keeps says nothing about the timeline. A timeline shown alone of several is not
such a filter: it gets its own gaps, and its loud ones read `28m · nothing in checkout`.

A day row, such as `── Thu 2026-09-10 ───`, starts each day in the viewer's zone.

A loud gap is a silence of 20 minutes or more, drawn as a rule. `]` moves the cursor to
the event after the next loud gap, and `[` to the event after the loud gap above it. `}`
moves to the first event of the next day, and `{` to the first event of the cursor's day,
or, from there, of the day before. None wraps: at either end the status line says so, as
`no later loud gap` or `no earlier day`. Under a source, tag or text filter, `]` and `[`
say `no gaps under a filter`.

## Find your place in the incident

When the terminal has at least 24 rows, a time strip sits between the events and the
status line. It draws every event the viewer has loaded on one axis that gives a long
silence more room than a short one, without scaling to it, so a week-long incident and its
busiest hour both fit:

```text
Sep 10 ─────────────────────────────────── Sep 11 ──────────────────────────────
▄···················46m····················▄                      ▄            █
▲ Thu 23:14:07 mongo-outage#2──────────────────────────────────────────────────╯

J/K detail • s/t/f filter • / search • @ jump • l link • ? keys • q quit
```

- The first row is the strip's top edge: a rule across the window, with each day's label
  set into it where the day's first event with a time of day falls. A label that would run
  past the right edge ends at the edge. The last day's always shows, and an earlier one is
  left out where it would run into the label before it or into the last day's.
- The second row counts the events in each column, with a taller block for more. A silence
  of 20 minutes or more draws as a dotted run carrying its length in one unit, `28m`, `8h`
  or `3d`, where it fits.
- The third row brackets, `╰──╯`, the events on screen, and `▲` marks the cursor's event.
  Its time and the timeline and `#seq` follow the bracket, or, near the right edge,
  precede it. When the bracket leaves room on neither side, they follow `▲` over the
  bracket. With several timelines open, the label names the timeline by its short name, as
  the rows do.

With several timelines open, while the list and the pane together keep at least 15 rows
and at most 8 timelines are shown, the count row gives way to a lane per timeline shown,
starting with its `▍` and short name, and the top edge runs above the lanes' names too.
`•` marks a column holding its events and `━` runs across an interval; `│` marks the
cursor's column in each lane with nothing there. Lanes draw no silence lengths: a blank
stretch in a lane is that timeline's quiet. Otherwise the timelines share the single row.
A timeline shown alone (`1`–`9`) always gets its own lane, since one lane takes no more
lines than the single row.

```text
────────────────────── Nov 10 Nov 13 Nov 18 ───────────────────── Nov 20  Nov 23
▍checkout                       •       •  •••••••••• ••••••━•••••••           •
▍ledger-db                      •       •━━ •••••━••━━━━••   •       • •
▍ledger-v4.12-rollout  • • •• •    • •  •             │                  •••   •
▍edge-tls                                ••    •••    │                 •      •
▍customer-impact                •            • •━━━━•••     •         •      •
                                                   ╰──▲ Thu 20:18:30 checkout#22

J/K detail • 1–5 solo • = unfold • s/t/f filter • / search • ? keys • q quit
```

Under a filter the strip shows the matching events. An event recorded to the day takes the
column of the event before it and labels no day of its own. A timeline shows no strip when
fewer than two of its events have a time of day, or when no time passes between them. `b`
hides or shows it.

## Read an event in the detail pane

A framed detail pane always shows the event under the cursor, and follows the cursor as it
moves. From 110 columns it sits beside the list, taking half the window, with one blank
column between them; below 110 it sits under the list, taking half the room the events
have. In a window too short for the pane's frame, no pane shows and the list takes the
room. Each new event shows from its top. Its top edge names the event's `#seq` and exact
time, and its bottom edge counts its annotations, links and files. The pane shows, in
order:

- its whole text, wrapped on word boundaries;
- a meta line: with several timelines open, the event's timeline in full and its title,
  first; then its source pill, `👤` its author, `🔗` its URL, `until` its end time and its
  length, its `#seq`, and its exact time with the date, milliseconds and the offset it was
  recorded in, where it has them, two spaces apart;
- its tags, each a pill, `cause:` and `phase:` first;
- its links, each a pill holding how it relates (`⇢ led to`, `⇠ led from`, `≡ same as`,
  `⇠ copied from`, `⇢ copied to`) and the other event's timeline and seq, then that
  event's text;
- its annotations, oldest first, each under a head of its kind's icon and kind, its source
  pill and `👤` its author: a comment, marked `│`, wrapped and in italic, and evidence,
  marked `▌`, keeping its lines and indentation, a line too wide for the screen cut and
  ending in `…→`, then its attachments;
- its own attachments, each as `📎 name · size`, numbered across the event's and its
  annotations' when there are several, and ending in `o open` when `o` can open it or
  `o export` when `o` shows the command that saves it instead
  ([Open an attachment](#open-an-attachment)).

On a folded row the pane shows every copy, each under a head of its timeline's `▍`, short
name and `#seq` ([Fold copies](#fold-copies)).

At 120 columns:

```text
inc-7314-checkout  Checkout failures                                                           times in America/New_York
2 events · Thu Nov 19 → Fri Nov 20
  ── Thu 2026-11-19 ─────────────────────────────────────── ╭─ #22 · 2026-11-19 20:18:30.112 EST ──────────────────────╮
›  20:18:30 ↦1h36m pg_stat_stateme…  root   🧾1 💬1 📎1 #22 │    pg_stat_statements: the top query is the              │
  ── Fri 2026-11-20 · 10h17m · nothing recorded ─────────── │    tax_adjustments lookup by order_id, a seq scan over   │
   08:12:00 Patroni promotes db-ledger-1;…              #23 │    11M rows                                              │
                                                            │     📡 slack   👤 deshawn                                │
                                                            │    🔗 https://example.slack.com/archives/C07INC7314/p173 │
                                                            │    2065510112                                            │
                                                            │    until 21:54:30.112 EST (1h36m)  #22                   │
                                                            │    2026-11-19 20:18:30.112 EST                           │
                                                            │     🔖 cause:root   🔖 phase:triage   🔖 db   🔖 query   │
                                                            │    🧾 evidence   📡 db-ledger-2/postgres   👤 priya      │
                                                            │    ▌  calls  | total_exec_time | mean_exec_time | query  │
                                                            │    ▌  48211  | 171840331.2     | 3564.4         | SELE…→ │
                                                            │    💬 comment  👤 claude                                 │
                                                            │    │ Seq-scan cost tracks the table's growth, about 1.1M │
                                                            │    │ rows an hour since the 10:05 promotion, which       │
                                                            ╰─ 2 annotations · 1 file · ↓ more ────────────────────────╯
Nov 19 ────────────────────────────────────────────────────────────────────────────────────────────────────────── Nov 20
█·························································10h··························································█
▲ Thu 20:18:30.112 inc-7314-checkout#22────────────────────────────────────────────────────────────────────────────────╯

J/K detail • s/t/f filter • / search • @ jump • l link • i overview • ? keys • q quit
```

At 80 columns:

```text
inc-7314-checkout  Checkout failures                   times in America/New_York
2 events · Thu Nov 19 → Fri Nov 20
  ── Thu 2026-11-19 ────────────────────────────────────────────────────────────
›  20:18:30 ↦1h36m pg_stat_statements: the to…  root    slack    🧾1 💬1 📎1 #22
  ── Fri 2026-11-20 · 10h17m · nothing recorded ────────────────────────────────
   08:12:00 Patroni promotes db-ledger-1; writes res…   patroni              #23
                                                                                
                                                                                
                                                                                
                                                                                
╭─ #22 · 2026-11-19 20:18:30.112 EST ──────────────────────────────────────────╮
│    pg_stat_statements: the top query is the tax_adjustments lookup by        │
│    order_id, a seq scan over 11M rows                                        │
│     📡 slack   👤 deshawn                                                    │
│    🔗 https://example.slack.com/archives/C07INC7314/p1732065510112           │
│    until 21:54:30.112 EST (1h36m)  #22  2026-11-19 20:18:30.112 EST          │
│     🔖 cause:root   🔖 phase:triage   🔖 db   🔖 query                       │
╰─ 2 annotations · 1 file · ↓ more ────────────────────────────────────────────╯

J/K detail • s/t/f filter • / search • @ jump • l link • ? keys • q quit
```

When the event's lines do not fit, the bottom edge ends in `↓ more` while lines remain
below, the key bar shows `J/K detail`, and `J` and `K` scroll the pane a line at a time.
`↑` and `↓` always move the cursor. Annotations on the whole timeline show in the overview
([Read the overview](#read-the-overview)).

A control character or escape sequence stored in text, a URL or a name shows as text, such
as `\x1b`, and never reaches the terminal.

Image attachments show inside the pane in kitty, Ghostty and iTerm2 3.7 or later, outside
a multiplexer such as tmux, with color on, at most the pane's width and half its height.
Elsewhere its `📎 name · size` line names the file, and
[`coroner attachment export`](../reference/cli/coroner_attachment_export.md) copies it
out.

## Open an attachment

`o` opens the cursor event's attachment in your system's default app, with `open` on macOS
and `xdg-open` on Linux. The event's attachments include those on its annotations. When it
has several, the pane scrolls to the numbered attachment lines, as many as fit, from the
first, and `o` asks for the number its line in the detail pane shows:

```text
╭─ #2 · 2026-09-10 23:14:07 EDT ───────────────────────────────────────────────╮
│    Primary stepped down                                                      │
│     📡 mongod   #2  2026-09-10 23:14:07 EDT                                  │
│     🔖 phase:detect   🔖 election                                            │
│    🧾 evidence   📡 mongod   👤 julian                                       │
│    ▌ replSetStepDown called                                                  │
│    ▌ term 12 -> 13                                                           │
│    ▌ 1 📎 grafana.png · 9 KB  o open                                         │
│    💬 comment  👤 julian                                                     │
│    │ The heartbeat timeout looks too tight                                   │
│    2 📎 p99.png · 184 KB  o open                                             │
│    3 📎 mongod.log · 2 MB  o open                                            │
│                                                                              │
│                                                                              │
│                                                                              │
╰─ 2 annotations · 3 files ────────────────────────────────────────────────────╯
Sep 10 ─────────────────────────────────── Sep 11 ──────────────────────────────
▄···················46m····················▄                      ▄            █
▲ Thu 23:14:07 mongo-outage#2──────────────────────────────────────────────────╯
Open attachment: its number in the detail                                       
enter open • esc close
```

`o` opens only PNG, JPEG, GIF and WebP images, plain text, JSON, PDFs and logs, whose
name, recorded file type and content agree, since other kinds may run code when opened.
The viewer writes the copy it opens into a directory only you can read, and removes it
when you quit. An app still reading the file then finds it gone.

For any other kind, and where no app can open a file from the terminal, as on Windows,
over SSH or on Linux with no graphical display, `o` opens nothing, and the attachment's
line ends in `o export`. The status line gives the
[`coroner attachment export`](../reference/cli/coroner_attachment_export.md) command that
saves the attachment instead, ready to copy. On an event with no attachments, the status
line says so.

## Read the overview

`i` opens the overview of the timelines on screen: each timeline's short name and title,
its refs, and its annotations on the whole timeline, as the detail pane shows them; then
`Tags`, each tag with how many events carry it, `cause:` and `phase:` first; then
`Sources`, each source with its event count, by name. The counts cover every event,
whatever the filter keeps. With several timelines open, each timeline's block starts with
its legend item, whose count is what the filter keeps. The header's `(i)` points here. The
top of `inc-7314-checkout`'s overview:

```text
Overview

  inc-7314-checkout  Checkout 5xx storm during the Early Access email blast
    INC-7314 · PD-88412 · https://example.slack.com/archives/C07INC7314
    https://status.example.com/incidents/7314
    💬 comment  👤 deshawn
    │ Root cause: ledger-service v4.12.0 (PR #4471) added a tax_adjustments
    │ lookup by order_id to every checkout, and the index it needed (migration
    │ 0194, PR #4502) never shipped.
```

`↑`/`↓`, `pgup`/`pgdn` and `g`/`G` scroll it, `esc` or `i` closes it, and `q` quits from
it. While the overview shows, the key bar reads `↑/↓ scroll • esc close • q quit`. On the
list, the key bar shows `i overview` only where the window is wide enough for it beside
every other hint; `?` always lists it.

## Follow a link

`l` follows the cursor event's link: the cursor lands on the event at its other end, and
the detail pane shows it. In the demo, checkout #22 is the same finding as ledger-db #16,
so its row counts `🔀1` and its detail names the other event:

```text
inc-7314-checkout  Checkout 5xx storm during the Ear…  times in America/New_York
46 events · Tue Nov 17 → Tue Nov 24 · 4 timeline annotations (i)
┆  19:41:09 5xx jumps to 31%: ledger writes fail wi…   checkou…  🧾1 💬1 🔀1 #16
   19:42    Upgraded to SEV-1 and paged DB on-call…    slack                 #17
   19:44    DeShawn takes incident command; Priya m…   slack     💬1         #18
   19:47:30 Status page: checkout failing for most…    statusp…  🔀1         #19
   19:49    ⚠️ Stripe webhooks backing up — 2,100 r…   stripe                #20
   19:50    Zendesk: 140 tickets tagged checkout-fa…   zendesk               #21
  ── 28m · nothing recorded ────────────────────────────────────────────────────
›  20:18:30 pg_stat_statements: the top quer…  root    slack     🧾2 💬3 🔀1 #22
╭─ #22 · 2026-11-19 20:18:30 EST ──────────────────────────────────────────────╮
│    pg_stat_statements: the top query is the tax_adjustments lookup by        │
│    order_id, a seq scan over 11M rows                                        │
│     📡 slack   👤 deshawn  #22  2026-11-19 20:18:30 EST                      │
│     🔖 cause:root   🔖 phase:triage   🔖 db   🔖 query                       │
│     🔀 ≡ same as ledger-db#16   pg_stat_statements on db-ledger-2: the tax_… │
│    🧾 evidence   📡 db-ledger-2/postgres   👤 priya                          │
╰─ 5 annotations · 1 link · 1 file · ↓ more ───────────────────────────────────╯

J/K detail • s/t/f filter • / search • @ jump • l link • ? keys • q quit
```

With `inc-7314-ledger-db` open beside it, ledger-db #16 folds into #22's row, since the
two are copies ([Fold copies](#fold-copies)). Press `=` to unfold them, and `l` lands on
ledger-db #16, whose detail links back:

```text
2 timelines                                            times in America/New_York
68 events · Mon Nov 16 → Tue Nov 24 · 5 timeline annotations (i)
1▍checkout 46   2▍ledger-db 22
  ▍ledger-db   19:43:30 db-ledger-2 CPU at 94% within 2 minute…              #14
  ▍checkout    19:44    DeShawn takes incident command; Priya…   💬1         #18
  ▍ledger-db   19:46:40 db-ledger-1 rejoins as a replica after…              #15
  ▍checkout    19:47:30 Status page: checkout failing for most…  🔀1         #19
  ▍checkout    19:49    ⚠️ Stripe webhooks backing up — 2,100…               #20
  ▍checkout    19:50    Zendesk: 140 tickets tagged checkout-f…              #21
  ▍checkout    20:18:30 pg_stat_statements:…  ≡ ledger-db#…  +1  🧾2 💬3 🔀1 #22
› ▍ledger-db   20:18:30 pg_stat_statements…   ≡ checkout#22  +1  🧾1 🔀1     #16
╭─ #16 · 2026-11-19 20:18:30 EST ──────────────────────────────────────────────╮
│    pg_stat_statements on db-ledger-2: the tax_adjustments lookup is 71% of   │
│    total time                                                                │
│    inc-7314-ledger-db  ledger Postgres saturation and Patroni failover       │
│     📡 db-ledger-2/postgres   👤 deshawn  #16  2026-11-19 20:18:30 EST       │
│     🔖 cause:root   🔖 query                                                 │
╰─ 1 annotation · 1 link · ↓ more ─────────────────────────────────────────────╯

J/K detail • 1–2 solo • = fold • s/t/f filter • / search • ? keys • q quit
```

Unfolded, ledger-db #16 names its twin, `≡ checkout#22`, with its `root` cause behind
`+1`.

When the event has several links, the detail numbers them, scrolls the pane to the
numbered links, as many as fit, from the first, and `l` asks `Follow link:` for a number.
While the prompt is open, the key bar reads `enter follow • esc close`. Backspace goes
back, as many steps as you followed, and the key bar shows `bksp back` in place of
`l link` while it can. With several timelines open, `1–n solo`, `0 all` while a timeline
is hidden, and `=` with copies to fold take their room at 80 columns, so neither shows
there; both return at 120 columns, and `?` lists every key.

A link into a timeline that is not open moves nothing: the status line names the other
event and the command that opens both timelines, such as:

```sh
coroner timeline view -t 'inc-7314-checkout' -t 'inc-7314-ledger-db'
```

A link to an event the filter hides says so on the status line, as
`ledger-db#16 is hidden by the filter.`

## Search the events

`/` opens `Search:`, holding the current search. Type some text and press `enter`: the
viewer searches the listed events' text and their annotations' bodies, not their sources,
tags, authors or attachments, and, under a filter, only the filtered events. Matching
ignores case for ASCII letters, as the text filter does. The cursor lands on the first
matching event at or after it, and every event stays listed in its place. While the prompt
is open, the key bar reads `enter search • esc close`.

A matching event's row carries `◆` in its gutter, and in the pane every line the text
shows on carries `◆` in the same lane. The text is underlined wherever it shows, except on
the cursor row. With `NO_COLOR` the underline goes and the `◆` stays. When a match lies
inside the detail, landing on its event scrolls the pane so the first marked line shows.

`n` moves to the next matching event and `N` to the previous one, wrapping at either end.
The status line says which match the cursor is on, as `match 2 of 5`, adding
`, wrapped to the first` or `, wrapped to the last` when the search wraps, or
`no match for "<text>"` when nothing matches. While a search is open the footer shows
`n/N match` in place of `/ search`. `esc` clears the search and its marks, as does an
empty search. A refresh or a new filter keeps the search and finds its matches again.

Search filters nothing; `f` filters the list by text instead.

On `inc-7314-checkout`, `/` `rows removed` lands on #22, whose EXPLAIN evidence holds the
text, and scrolls the pane to its line:

```text
inc-7314-checkout  Checkout 5xx storm during the Ear…  times in America/New_York
46 events · Tue Nov 17 → Tue Nov 24 · 4 timeline annotations (i)
┆  19:41:09 5xx jumps to 31%: ledger writes fail wi…   checkou…  🧾1 💬1 🔀1 #16
   19:42    Upgraded to SEV-1 and paged DB on-call…    slack                 #17
   19:44    DeShawn takes incident command; Priya m…   slack     💬1         #18
   19:47:30 Status page: checkout failing for most…    statusp…  🔀1         #19
   19:49    ⚠️ Stripe webhooks backing up — 2,100 r…   stripe                #20
   19:50    Zendesk: 140 tickets tagged checkout-fa…   zendesk               #21
  ── 28m · nothing recorded ────────────────────────────────────────────────────
›◆ 20:18:30 pg_stat_statements: the top quer…  root    slack     🧾2 💬3 🔀1 #22
╭─ #22 · 2026-11-19 20:18:30 EST ──────────────────────────────────────────────╮
│    ▌          Sort Method: quicksort  Memory: 25kB                           │
│    ▌          ->  Seq Scan on tax_adjustments  (cost=0.00..412881.50 rows=…→ │
│    ▌                Filter: (order_id = 'ord_01JD4X9K2M7Q'::text)            │
│ ◆  ▌                Rows Removed by Filter: 11048213                         │
│    ▌                Buffers: shared hit=18233 read=171044                    │
│    ▌  Planning Time: 0.211 ms                                                │
╰─ 5 annotations · 1 link · 1 file · ↓ more ───────────────────────────────────╯
match 1 of 1                                                                    
J/K detail • s/t/f filter • n/N match • @ jump • l link • ? keys • q quit
```

## Filter the events

| Key | Prompt               | Takes                                  |
| --- | -------------------- | -------------------------------------- |
| `s` | `Sources, any of:`  | A comma-separated list of sources.     |
| `t` | `Tags, all of:`     | A comma-separated list of tags.        |
| `f` | `Text contains:`    | Text, ignoring case.                   |

Each prompt opens holding the current value. `enter` applies it and `esc` closes it
unchanged; an empty value clears that filter. Filters combine, so each prompt builds on
the others. The viewer rereads the database, and the cursor stays on its event when the
event still matches, and otherwise moves to the matching event nearest it in time. With no
event left, the viewer says `No events match. x clears the filter; s, t or f change it.`

The prompts suggest the timeline's own sources and tags, the latest first; `f` suggests
both. The matches show on the key bar's line, under the prompt, the current one marked
`›`: `tab` takes it, and `↑` and `↓` cycle through the others. In the `s` and `t` prompts,
the matches complete the name you are typing.

```text
Tags, all of: cause:contributing
tab ›cause:contributing · cause:root   ↑/↓ cycle • enter apply • esc close
```

A name that can't be a source or tag keeps the filter before it; a name no event carries
applies as typed; when one of the timeline's names holds it, as `cause:root` holds `root`,
the status line offers that name. Once the prompt closes, `tab` on the event list applies
the offer:

```text
no event is tagged "root" · tab → cause:root
```

With several timelines open, a timeline shown alone with `1` to `9` is a filter too, and
the header names it first, as `timeline: checkout`.

`x` clears every filter and keeps the cursor on its event. `esc` on the list does the same
once no search is open.

## Jump to a time

`@` opens `Jump to time:`, which shows `such as 20:18, -2h or Nov 19 14:05` until you
type. Type any time [`coroner help time`](../reference/cli/coroner_help_time.md)
describes, read in the viewer's zone and against the event under the cursor: a time of day
falls on the cursor's day, a date with no year in the cursor's year, and a relative time
such as `-2h` or `+2h` counts from the cursor's time, so, unlike a command's time, it may
name a later time. `enter` moves the cursor to the first event at or after it, or to the
last event when every event is earlier. It moves only the cursor and filters nothing.
While the prompt is open, the key bar reads `enter jump • esc close`.

When the time falls before the first event, or past the latest time the events cover, the
status line also says how far outside it falls, as `Sep 20 is 8d23h past the end`,
measured as a gap is, so from the last event with a time of day or, when no event has one,
from the last event's day. A time coroner cannot read shows its error and hint under the
events. Either message clears at the next key.

## Refresh

The viewer rereads the database on its own when it changes, for instance while an agent
runs `coroner event add` in another terminal. It checks the size and modification time of
the database's files every 2 seconds, opening nothing, and once a burst of writes settles
it rereads the timelines under the current filter, so a new event shows within about 3
seconds. The status line then says how many events arrived, as `3 new events`, adding
`· 2 hidden by the filter` when the filter hides some; the count adds up until the next
key. When a reread fails, the status line says why and the events shown stay. While a
prompt is open the viewer waits, and rereads once the prompt closes.

The cursor stays on its event, on the same line of the screen where the list allows. When
its event was deleted, the cursor moves to the event nearest it in time. The search and
its matches, and the way back from `l`, stay as they were.

`r` rereads at once. The footer leaves `r` out; `?` lists it.

## Keys

| Key            | What it does                                                         |
| -------------- | -------------------------------------------------------------------- |
| `↑` / `k`      | Previous event.                                                      |
| `↓` / `j`      | Next event.                                                          |
| `pgup`         | The nearest event wholly off screen above.                           |
| `pgdn`         | The nearest event wholly off screen below.                           |
| `ctrl+d`       | Half a page down, keeping the cursor's place on screen.              |
| `ctrl+u`       | Half a page up, keeping the cursor's place on screen.                |
| `]`            | The event after the next loud gap.                                   |
| `[`            | The event after the loud gap above.                                  |
| `}`            | The first event of the next day.                                     |
| `{`            | The first event of the cursor's day, or of the day before.           |
| `g` / `home`   | First event.                                                         |
| `G` / `end`    | Last event.                                                          |
| `J` / `K`      | Scroll the detail pane down or up a line.                            |
| `enter`        | In a prompt, apply it.                                               |
| `=`            | Fold or unfold copies across timelines.                              |
| `s`            | Filter by source.                                                    |
| `t`            | Filter by tag.                                                       |
| `f`            | Filter by text.                                                      |
| `1`–`9`        | Show that timeline alone; its number again shows them all. |
| `0`            | Show every timeline again.                                           |
| `x`            | Clear every filter.                                                  |
| `tab`          | Take a prompt's match, or the list's did-you-mean.                   |
| `/`            | Search the events and their annotations.                             |
| `n`            | Next match.                                                          |
| `N`            | Previous match.                                                      |
| `@`            | Jump to a time.                                                      |
| `l`            | Follow the cursor event's link; asks which when there are several.   |
| `backspace`    | Go back to where `l` left.                                           |
| `o`            | Open the cursor event's attachment; asks which when it has several.  |
| `i`            | Show the overview; `i` or `esc` closes it, and `q` quits from it.    |
| `b`            | Show or hide the time strip.                                         |
| `r`            | Refresh.                                                             |
| `?`            | Show every key; `?` or `esc` closes the list, and `q` quits from it. |
| `esc`          | Close prompt, key list or overview; else clear search, then filters. |
| `q`            | Quit.                                                                |
| `ctrl+c`       | Stop coroner, which exits with code 130.                             |

`?` shows them in the viewer:

```text
Keys

↑/k    up                   J/K  scroll detail      s      filter by source
↓/j    down                 =    fold copies        t      filter by tag   
pgup   page up              i    overview           f      filter by text  
pgdn   page down            @    jump to time       x      clear filters   
ctrl+u half page up         /    search             tab    accept          
ctrl+d half page down       n    next match         ?      keys            
g/home first                N    previous match     q      quit            
G/end  last                 esc  clear              ctrl+c interrupt       
[      previous loud gap    l    follow link                               
]      next loud gap        bksp go back                                   
{      previous day         o    open attachment                           
}      next day             b    strip                                     
                            r    refresh                                   
```

The footer lists the most used, with `J/K detail` only while the pane's lines do not fit:

```text
J/K detail • s/t/f filter • / search • @ jump • l link • ? keys • q quit
```

While something else has the keyboard, the bar shows its keys instead: the jump, link,
attachment and search prompts `enter jump`, `enter follow`, `enter open` or
`enter search`, then `esc close`, the key list `esc close • q quit`, and the overview
`↑/↓ scroll • esc close • q quit`. The source, tag and text filter prompts show their
matches in its place.

A window too narrow for every hint drops the hint just before `? keys`, one at a time, so
the bar always ends `? keys • q quit`. At 60 columns it reads:

```text
J/K detail • s/t/f filter • / search • ? keys • q quit
```

## Pick or view timelines

```sh
coroner timeline list
```

On a terminal, `coroner timeline list` opens a picker, titled `Timelines`, that lists the
timelines, then the saved overlays that hold at least one timeline. With no timelines it
prints how to create one instead.

```text
Timelines
2 of 4

      mongo-outage       Primary election storm
        5 events  last 2026-09-12             INC-4821, https://jira.example.co…

›   * db-2-disk-full     -
        0 events  -                           -

      checkout-rollback  Checkout deploy rolled back
        1 event   last 2026-09-11 ~00:01 EDT  INC-4830

      both               overlay of checkout-rollback, mongo-outage
        6 events  last 2026-09-12

enter use • v view • space mark • / filter • ? keys • q quit
```

Each timeline takes two lines: `◆` when marked, `*` on the current one, its name and its
title or `-`, then its event count, its last event or `-`, and its refs, such as issue
keys or URLs, or `-`. A last event recorded to the day reads as its date alone. The cursor
row starts with `›` and is highlighted. An overlay row reads `overlay of` and its
timelines' short names, then their summed event count and the latest last event among
them.

The line under the title counts the cursor's row among the rows shown, as `2 of 4`. Under
a filter it adds `matching “<text>”`, or reads `nothing matches “<text>”`, and with rows
marked it ends `· 2 marked`.

The cursor starts on the current timeline, and `↑`/`k` and `↓`/`j` move it.

- `enter` makes the timeline under the cursor current, as `coroner timeline use` does, and
  prints its result. Unless `CORONER_TIMELINE` is set, `coroner timeline view` then opens
  it.
- `v` opens the viewer on the marked timelines as one view, in list order, or, with none
  marked, on the timeline or overlay under the cursor. Quitting the viewer exits to the
  shell.
- space marks the timeline under the cursor, or unmarks it.
- `/` filters by name, title and, for an overlay, its timelines' names. While you type,
  `v`, space and `q` go into the filter.
- `q` quits without changing anything, as does `esc`, which first clears a filter.
- `?` shows every key.

`enter` and space act on timelines only: on an overlay row they change nothing and say so.
When `CORONER_TIMELINE` is set, a notice above the list says it selects the timeline
commands act on, and choosing another warns that the variable still wins.

## Glyphs or emoji

coroner draws its icons as Nerd Font glyphs in Ghostty and WezTerm, which bundle the
symbols, and as emoji everywhere else, including inside tmux, screen and Zellij and over
SSH. The screens on this page show the emoji. The viewer and the forms both follow the
choice, and a column of icons sizes itself to the set in use.

To force either set, set `icons = "glyphs"` or `icons = "emoji"` in the
[config file](../reference/configuration.md), or `CORONER_ICONS` for one run, which wins
over the file:

```sh
CORONER_ICONS=glyphs coroner timeline view
```

Any other value fails with an error naming it.

## Read without a terminal

The viewer and the picker open only when stdin and stdout are a terminal, `TERM` is not
`dumb`, and neither `--no-input` nor `CORONER_NO_INPUT` is set to a true value. Otherwise,
or with `--format text`, `coroner timeline view` prints plain text: a summary, then the
events. Each event shows the gap since the event before it, and starts with its timeline's
full name when several are shown. `--json` prints the timeline object, so it takes one
timeline. `coroner timeline list` prints the list.

```sh
coroner timeline view --format text
coroner timeline view --no-input
```

[`coroner timeline view`](../reference/cli/coroner_timeline_view.md) and
[`coroner timeline list`](../reference/cli/coroner_timeline_list.md) list every flag.
