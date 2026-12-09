# Logging rules

*Audience: coding agents whose change `AGENTS.md` routes here.*

coroner logs through `log/slog` to the diagnostic log beside the database, which
[the diagnostic log reference](../reference/diagnostic-log.md) describes for users. These
rules say what a line holds; a new or changed line also updates that page.

1. **Each level has one job:** debug is internal state, the steps a command took and the
   values it decided on; info is what a command did; warn is a problem coroner recovered
   from and carried on past; error is what needs someone's attention. A failure the user
   already sees on stderr is not an error line: `command finished` records its kind at
   info, and `command failed` its detail at debug.
2. **A line carries only these:** ids, kinds, counts, sizes, durations, flag names, the
   value of a flag or setting that takes one of a fixed set of choices or a number, such
   as `--format`, `--order` and `--limit`, typed time input, the instant and precision
   typed time input resolves to, timeline, tag and source names, time zone names, the
   setting that supplied a value or selected the timelines, and the paths of files coroner
   opens. Everything else stays out, including titles, event text, annotation bodies,
   attachment content and filenames, and error text that quotes any of these. Name a
   record by its id, or by its name when it has one. Overlay names and an event's
   `<timeline>#<seq>` ref, such as `inc#3`, are allowed too.
3. **A path is logged only when coroner opens it and it holds no record content:** the
   database, the backup `Open` makes before migrating, the config file (the path coroner
   reads it from, or looks at when no file is there), the diagnostic log, the blob
   directory, and a file the user named with `-o` or as an `import` file are logged in
   full. A stored attachment's filename is record content, so neither it, a path coroner
   builds from it, nor the `--attach` path whose base name it is, is logged; name the
   attachment by its `attachment` id, with its `size` and `sha256`. Only the error for an
   `--attach` file coroner cannot read quotes that path, since nothing was stored.
4. **Error text never quotes record content:** `message` and `error` carry an error's text
   as it is, so a `*clikit.Error`'s message, and any error it wraps, names a record by its
   id, name or `<timeline>#<seq>` ref, never by its title, text, body or filename.
5. **Attributes use the shared names:** a line uses the name below for what it carries,
   never a synonym. A change that adds an attribute name adds it to this list in the same
   change. sloglint's `key-naming-case: snake` in [`.golangci.yml`](../../.golangci.yml)
   fails a name that is not snake_case.
   - `command`: the command path, such as `coroner event add`; every line carries it.
   - `kind`: an exit kind, or `ok`, on `command finished` and `command failed`; elsewhere
     the kind of the record the line names, such as an annotation's or a link's.
   - `exit_code`: the process exit code.
   - `duration`: how long a command or step took, as a `time.Duration`.
   - `flags`: the names of the flags given, never their values.
   - `message`: a `*clikit.Error`'s message (rule 4).
   - `error`: the error a `*clikit.Error` wraps, or a recovered problem's error (rule 4).
   - `event`: an event's id.
   - `annotation`: an annotation's id.
   - `timeline`: the name of the timeline the line is about.
   - `timeline_id`: a timeline's id.
   - `source_id`: a source's id.
   - `link`: a link's id.
   - `overlay_id`: an overlay's id.
   - `from_event`: the id of the event a link leaves.
   - `to_event`: the id of the event a link reaches.
   - `fields`: the names of the fields an edit changed, as the export format spells them,
     such as `title`; never their values.
   - `count`: how many records a step changed or read, or how many blobs garbage
     collection deleted.
   - `counts`: how many records of each kind a read returned or an export holds, as a
     group keyed by kind: `timelines`, `events`, `annotations`, `attachments`, `links`,
     `sources` or `tags`.
   - `filter`: what narrowed a read of events, as a group: `sources` and `tags`, the names
     given; `contains`, true when `--contains` was given, never its text; `order`, `desc`
     when `--order desc` reversed the events; `limit`; and, from the viewer,
     `timeline_ids`, the timelines the viewer shows alone. A read nothing narrowed has no
     `filter`.
   - `format`: an export's format, such as `jsonl`.
   - `dry_run`: true when `--dry-run` kept the command from changing anything.
   - `path`: the path of a file coroner opens or writes (rule 3).
   - `size`: a file's or blob's size in bytes.
   - `created`: true when opening created the database file.
   - `schema_version`: a database's schema version, or the one a migration brings it to.
   - `read_only`: true for a database transaction that only reads.
   - `attachment`: an attachment's id.
   - `sha256`: an attachment's or a blob's SHA-256.
   - `by`: which setting supplied a value or selected the timelines: `flag`, `env`, `file`
     (the config file), `default`, `use` (`coroner timeline use`), `name` (a timeline
     argument) or `overlay`.
   - `timeline_ids`: the ids of the timelines a command selected, in the order it selected
     them.
   - `zone`: a time zone's name: `local`, `UTC` or an IANA name such as
     `America/New_York`.
   - `icons`: the icon set the forms and the viewer draw, `glyphs` or `emoji`.
   - `flag`: the name of the one flag a line is about, spelled as `flags` spells it, such
     as `at`.
   - `input`: the text typed into a time flag.
   - `instant`: the instant typed time input resolved to.
   - `precision`: the precision typed time input resolved to, such as `minute`.
   - `lines`: how many lines a file coroner read held.
   - `format_versions`: the `format_version` of each header in an export coroner read, in
     order.
   - `protocol`: how a form or the viewer shows images on the terminal: `kitty`, or `none`
     without color, in a multiplexer, or on a terminal that cannot.
6. **A command logs the records it names, and counts the ones it sweeps:** it logs one
   info line per record it names, under that record's key from rule 5, so a line about an
   annotation carries both its `annotation` and its `event`. Records it changes as a side
   effect, such as an import's records or a deleted timeline's events, get one info line
   with their `count`, and their ids at debug. A command that only reads names its records
   at debug instead, in its `records read` line, which `LogRead` writes.
7. **A file written outside the database is logged at info:** an export, an exported
   attachment, the backup made before migrating, or any other file a command writes, with
   its `path` and `size`. A blob is not logged as a file: the store logs one it stores at
   debug and one it deletes at info, by `sha256` and `size`. A blob is not a record, so
   rule 6 does not count it: deleting one removes content for good, which is what a
   command did, while storing one is a step of adding its attachment.
8. **The pure packages never log:** `internal/timeline`, `internal/timeparse`,
   `internal/timetext`, `internal/graphics` and `internal/icons` import no logger. Their
   callers log the inputs they pass and the results they get back. A pure function returns
   a decision as data, such as which rule matched, only when a caller logs it. The
   `pure-no-log` depguard rule in [`.golangci.yml`](../../.golangci.yml) fails any of them
   that imports `log` or `log/slog`.
9. **`internal/store` takes a logger; `internal/config` returns data:** one store call
   does I/O its caller cannot see, such as migrating, backing up and committing, so
   `store.Open`, `store.OpenReadOnly` and `store.OpenWithoutBlobSync` take a
   `store.WithLogger` and a `store.WithClock` option, which `internal/cli` builds from the
   command's logger and clock. The store keeps both on the `Store` it returns, logs those
   steps itself, and times its transactions with the clock. It does not log staging a blob
   or retrying a busy write. `internal/config` does its I/O through the functions its
   caller passes and decides little beyond which path and which source won, so it returns
   those decisions in its result and `internal/cli` logs them. Code that logs takes its
   `*slog.Logger` as a parameter, or, in `internal/store`, from the `Store` it was opened
   with; never `slog.Default()` or the package-level `slog` functions. sloglint's
   `no-global: all` fails a package-level `slog` function, such as `slog.Info`, and
   forbidigo fails `slog.Default` and `slog.SetDefault`.
10. **The content guard enforces rule 2:**
    [`log_content_test.go`](../../internal/cli/log_content_test.go) runs a table of
    commands under `--debug`, failing ones included, against records whose titles, event
    text, annotation bodies, attachment content and filenames hold sentinel strings, and
    fails when a sentinel reaches the log. A change that adds a log line adds a row naming
    the message its run reaches, and a failing row when the line is reached by a command
    that fails after it opens the database. A line only a form, the viewer or the picker
    reaches, which the table cannot drive, is pinned instead by a spec of the code that
    writes it, which finds the line and, when the line can carry anything a record holds,
    finds none of it. A command that only reads joins `readCommands` instead; a spec walks
    the command tree and fails when one is missing, and another runs each under `--debug`
    against the sentinels.

## Which packages log

Every package under `internal/` except `internal/tools/`, what it logs, and why a package
that logs nothing does not. A new package adds its row.

| Package | Logs | Why |
| --- | --- | --- |
| `internal/cli` | Every command's `command finished`, and `command failed` when it fails; where its database path, config file, time zones and the icon set came from; the timelines it selected and each time typed; what it read, changed and imported; each file it wrote; and how a form shows images | It knows the command: it builds the logger from the diagnostic log and hands it to the store and the viewer |
| `internal/config` | Nothing | Rule 9: it reads through the functions its caller passes and returns which path and setting won (`Config.Layers`), which `internal/cli` logs |
| `internal/export` | Nothing | Its encoders and renderers return bytes and `Decode` returns `DecodeStats`; `internal/cli` logs what they return and the files it writes |
| `internal/graphics` | Nothing | Rule 8: pure; `Detect` returns a `Protocol`, which `internal/cli` logs for a form and `internal/viewer` for itself |
| `internal/icons` | Nothing | Rule 8: pure; one table of each kind's emoji and Nerd Font glyph, which the forms and the viewer draw; `Detect` returns a `Set`, which `internal/cli` logs |
| `internal/store` | Each database open, backup and migration; each transaction's outcome and duration; blobs stored and deleted, and each garbage collection | Rule 9: it does I/O its caller cannot see, with the logger and clock `store.WithLogger` and `store.WithClock` give it; staging a blob and retrying a busy write are not logged |
| `internal/store/sqlcgen` | Nothing | Generated by `sqlc generate`; `internal/store` logs around its queries |
| `internal/timeline` | Nothing | Rule 8: pure domain types and validation; callers log ids and outcomes |
| `internal/timeparse` | Nothing | Rule 8: pure; `internal/cli` logs each typed time and what it resolved to |
| `internal/timetext` | Nothing | Rule 8: pure formatting of times for people |
| `internal/viewer` | How it shows images; each reload, with what narrowed it, what it read and how long it took; an image attachment it cannot show; and each attachment `o` opens, and one it cannot | It takes its logger as `Options.Log`, which `internal/cli` builds; the picker logs nothing, and its caller logs the timeline picked |
