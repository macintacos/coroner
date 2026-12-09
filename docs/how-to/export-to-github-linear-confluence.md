# Share a timeline in GitHub, Linear, Confluence and chat

*Audience: people who use coroner and want to paste a timeline into a ticket, a wiki page
or a chat.*

The Markdown export is written to be pasted. It uses headings, bullets, bold, italics,
inline code, a fenced code block for evidence of more than one line, and links to
attachments, with no tables and no front matter, so most destinations keep its structure.
This page lists what survives in each one.

## Copy the export

Export the current timeline as Markdown into a file:

```sh
coroner timeline export --format md > rca.md
```

Copy the file to the clipboard, then paste it where the steps below say:

```sh
pbcopy < rca.md
```

On Linux, use `wl-copy < rca.md` or `xclip -selection clipboard < rca.md`.

Times are in UTC. To show them in the zone your readers work in, add `--tz`, as in
`--tz America/New_York`.

## Overlay several timelines

When two investigations interleave, such as a database failover and the checkout latency
it caused, name each timeline with its own `-t`. The events merge into one chronology:

```sh
coroner timeline export -t mongo-failover -t checkout-latency --format md > rca.md
```

The metadata lists each timeline with its title and refs, and every event names its
timeline in inline code before its source, so readers can tell the two apart:

```markdown
- **14:02:03** · `mongo-failover` · `mongod` · Primary stepped down
- **14:02:40** · `checkout-latency` · `k8s:events` · checkout-api scaled to 12 pods
```

The Mermaid diagram of an overlay draws a section per timeline and source, such as
`mongo-failover/mongod`. Add `--diagram` to append it to the Markdown, or export it on its
own:

```sh
coroner timeline export -t mongo-failover -t checkout-latency --format mermaid > overlay.mmd
```

The HTML page of an overlay nests each timeline's sources under a row for the timeline,
which collapses to hide them, and adds a checkbox per timeline to the filters. A source
both timelines name, such as `k8s:events`, gets a row under each. The checked timelines
are kept in the page's link, as the other filters are:

```sh
coroner timeline export -t mongo-failover -t checkout-latency --format html -o overlay.html
```

The SVG export shows one timeline, and exits with an error when given more.

To read an overlay in the terminal before sharing it, view the same timelines. The viewer
starts each event's row with its timeline's
[short name](read-an-incident-in-the-viewer.md#view-several-timelines-as-one), tinted with
a color for that timeline, and its filters and time jump cover every timeline:

```sh
coroner timeline view -t mongo-failover -t checkout-latency
```

An overlay saved with
[`coroner overlay create`](../reference/cli/coroner_overlay_create.md) opens with
`--overlay <name>` in place of the `-t` flags.

## GitHub and GitLab

Paste into an issue, a pull request or a comment. Headings, bullets, bold, code and links
all render.

Both render Mermaid code blocks as diagrams, so you can append a gantt chart of the
events, one section per source:

```sh
coroner timeline export --format md --diagram > rca.md
```

## Linear

Paste into an issue description or a comment. The editor converts the Markdown as you
paste it, keeping headings, bullets, bold, code and links.

## Confluence

Paste into a page. Confluence converts the Markdown, with two limits:

- Lists nested more than three levels deep are collapsed. The export nests annotations
  only one level under their events, so it stays within the limit.
- A YAML front matter block at the top breaks the conversion. The export has none; do not
  add one before pasting.

## Google Docs

Turn on Markdown once, under **Tools › Preferences › Enable Markdown**. Then paste with
**Paste from Markdown**.

## Slack

Slack's message composer understands only part of Markdown: headings appear as literal `#`
characters, and tables are dropped. The export uses bullets rather than tables for this
reason, so the events and annotations stay readable.

Paste the export into a message. For a long timeline, upload `rca.md` as a file instead.

## Attachments

Attachments are the files added with `--attach`. Pasting Markdown uploads none of them, in
any of these destinations. The export links each attachment to a file on your machine, and
says so on stderr.

To share attachments, export into a directory. coroner writes the Markdown and every
attachment beside it, linked by relative paths:

```console
$ coroner timeline export --format md -o rca/
Wrote rca/checkout-latency.md
Wrote 1 attachment file to rca/attachments
```

For GitHub and GitLab, commit `rca/` to a repository and open `rca/checkout-latency.md`
there, where its images show. For Confluence and other destinations, attach the files from
`rca/attachments/` to the page by hand.
