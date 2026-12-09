---
title: coroner timeline view
---

## coroner timeline view

Show a timeline and its events

### Synopsis

Show a timeline and its events in the order they happened. Without a name, id, -t or
--overlay, show the timeline CORONER_TIMELINE or 'coroner timeline use' selects.

On a terminal it opens an interactive viewer, where ? lists the keys and q quits.
The detail pane beside or under the list shows the cursor's event and its attachments:
images inline in kitty, Ghostty and iTerm2 3.7 or later, outside a multiplexer such as tmux
and with color on, and elsewhere a placeholder naming each file, which
'coroner attachment export' copies out.
Pressing o opens the cursor event's attachment in the system's default app when it is one of
PNG, JPEG, GIF and WebP images, plain text, JSON, PDFs and logs, and the viewer runs on the
machine's own screen; otherwise it shows the 'coroner attachment export' command that saves
it.
--format text, piping the output, --no-input or CORONER_NO_INPUT prints plain text instead:
a summary, then the events, each with the gap since the event before it. --source, --tag and
--contains keep the events 'coroner event list' keeps with the same flags; --json prints the
timeline object alone.

Repeat -t to view several timelines as one chronology: their events merge by occurred at, then
timeline id, then seq. --overlay <name> views the timelines an overlay saved with
'coroner overlay create' holds, in place of -t, and takes neither -t nor a name beside it.
The viewer names each event's timeline by its short name, after a bar in that
timeline's color: the name without the longest prefix ending at a '-' that it shares with
another timeline in the view. Plain text prints each timeline's summary and starts each
event's row with its timeline's full name. --json prints one timeline object, so it takes
one timeline.

```
coroner timeline view [<name|id>] [flags]
```

### Examples

```
  $ coroner timeline view mongo-outage-2026-09-11
  $ coroner timeline view --tag election --source mongod
  $ coroner timeline view -t mongo-failover -t checkout-latency
  $ coroner timeline view --overlay checkout-incident
  $ coroner timeline view --json
```

### Options

```
      --contains text      Keep events whose text contains this text, ignoring case
      --overlay name       Read the timelines of the overlay called name, instead of -t
      --source source      Keep events from this source; repeat to match any of several
      --tag tag            Keep events with this tag; repeat to require all of them
  -t, --timeline name|id   Timeline name|id to view; repeat to view several as one chronology
```

### Options inherited from parent commands

```
      --config path     Config file path (env: CORONER_CONFIG)
      --db path         Database file path (env: CORONER_DB)
      --debug           Print debug detail on stderr (env: CORONER_DEBUG)
      --format format   Output format: {text | json | jsonl}, and more on timeline export (default "text")
  -h, --help            Show help for a command
      --json            Short for --format json
      --no-color        Disable color (env: NO_COLOR, CORONER_NO_COLOR)
      --no-input        Never open a form, picker or viewer (env: CORONER_NO_INPUT)
  -q, --quiet           Print only essential output
      --tz zone         Time zone for this invocation (default: config default_timezone, then UTC)
```

### SEE ALSO

* [coroner timeline](coroner_timeline.md)	 - Create, list and switch between timelines

