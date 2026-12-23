# chartshot

A chart described in JSON or a diagram in Mermaid in; a PNG, an SVG,
text or a link out. chartshot is the command line for
[charts.littleguy.dev](https://charts.littleguy.dev),
which draws the charts with its own charting engine, written from
scratch in Zig: no browser, no JavaScript.

A CSV to a chart's JSON, the JSON to a PNG, and to a link that draws it
wherever it is opened:

```sh
chartshot csv signups.csv -o signups.json
chartshot render signups.json -o signups.png
chartshot url signups.json --markdown
```

<img src="https://charts.littleguy.dev/v1/chart.png?w=640&amp;h=320&amp;dpr=2&amp;c=%7B%22color%22%3A%5B%22%23075fc9%22%2C%22%23cf7e05%22%5D%2C%22title%22%3A%7B%22text%22%3A%22Signups%20this%20week%22%2C%22left%22%3A16%2C%22top%22%3A14%2C%22textStyle%22%3A%7B%22fontSize%22%3A16%7D%7D%2C%22legend%22%3A%7B%22top%22%3A16%2C%22right%22%3A16%7D%2C%22grid%22%3A%7B%22left%22%3A48%2C%22right%22%3A24%2C%22top%22%3A64%2C%22bottom%22%3A44%7D%2C%22xAxis%22%3A%7B%22type%22%3A%22category%22%2C%22data%22%3A%5B%22Mon%22%2C%22Tue%22%2C%22Wed%22%2C%22Thu%22%2C%22Fri%22%2C%22Sat%22%2C%22Sun%22%5D%7D%2C%22yAxis%22%3A%7B%22type%22%3A%22value%22%7D%2C%22series%22%3A%5B%7B%22name%22%3A%22This%20week%22%2C%22type%22%3A%22bar%22%2C%22barMaxWidth%22%3A34%2C%22itemStyle%22%3A%7B%22borderRadius%22%3A%5B4%2C4%2C0%2C0%5D%7D%2C%22data%22%3A%5B120%2C200%2C150%2C80%2C70%2C110%2C130%5D%7D%2C%7B%22name%22%3A%22Last%20week%22%2C%22type%22%3A%22line%22%2C%22smooth%22%3Atrue%2C%22symbolSize%22%3A7%2C%22lineStyle%22%3A%7B%22width%22%3A3%7D%2C%22data%22%3A%5B90%2C140%2C160%2C120%2C95%2C100%2C105%5D%7D%5D%7D" width="640" height="320" alt="Signups this week, bars for this week and a line for last week">

That image is a link with the chart's JSON in it: charts.littleguy.dev
draws it when the page is opened. This printed it:

```sh
chartshot examples bars-and-line > signups.json
chartshot url signups.json -w 640 -h 320 --dpr 2 --html --alt "Signups this week, bars for this week and a line for last week"
```

## Install

With Homebrew, on macOS or Linux:

```sh
brew install kmoneil/tap/chartshot
```

With Scoop, on Windows:

```powershell
scoop bucket add kmoneil https://github.com/kmoneil/scoop-bucket
scoop install kmoneil/chartshot
```

Each installs the agent skill too. Scoop writes it into
`~\.agents\skills\chartshot` and `~\.claude\skills\chartshot`. Homebrew
keeps it with the formula, since it writes nothing in your home
directory, and `brew info chartshot` prints the two lines that link it
there once; every upgrade then brings the skill with the binary.

Or download the archive for your system from the
[latest release](https://github.com/kmoneil/chartshot-cli/releases/latest):
Linux, macOS and Windows, each on amd64 and arm64. Each holds `chartshot`
(`chartshot.exe` on Windows), the licence and this README. With the
GitHub CLI, on a Mac with Apple silicon:

```sh
gh release download --repo kmoneil/chartshot-cli --pattern 'chartshot_*_darwin_arm64.tar.gz'
tar -xzf chartshot_*_darwin_arm64.tar.gz
```

That leaves `chartshot` in a directory named for the archive: move it
to one on your `PATH`. A Mac will not run a binary that a browser
downloaded until it is cleared, with `xattr -d com.apple.quarantine
chartshot`; `gh` and `curl` do not mark what they download, so the lines
above need nothing more.

`checksums.txt` in each release has the SHA-256 of every archive, and
`gh attestation verify ARCHIVE --repo kmoneil/chartshot-cli` shows that
the archive was built by this repository's release workflow.

With Go (an older Go fetches the one it needs):

```sh
go install github.com/kmoneil/chartshot-cli/cmd/chartshot@latest
```

## The loop

Start from an example, put the data in, check it, draw it:

```console
$ chartshot examples bar > option.json
$ chartshot validate option.json
ok
$ chartshot render option.json -o chart.png
chart.png
$ chartshot url option.json --markdown --alt "Sales by quarter"
![Sales by quarter](https://charts.littleguy.dev/v1/chart.png?w=600&h=400&c=%7B...
```

In a terminal, or for a reply where no image shows, `chartshot render
option.json --txt` prints the chart as text: bars as patterns, lines in
braille, ready for a code block (`--ansi` prints it in colour).

Data in a CSV, a spreadsheet's or a database's export, needs no JSON
typed out: `chartshot csv sales.csv -o sales.png` draws it in one call,
a series for each column of numbers (`--txt` prints it as text), and
`-o option.json` writes the option instead, from which the loop goes on
at `validate`. One key of the option needs no edit of the file:
`--set 'series[].smooth=true'` (quoted: zsh reads `[ ]` as a pattern), on `csv`, `render`, `validate` and `url`. `chartshot csv sales.csv --print`
prints the numbers a chart would draw as a table, with each column's
least, largest, sum and mean, to see what the data says before drawing
it. A table of a row a thing, a survey's answers or a log of
orders, needs no script first: `--count`, `--sum` and `--mean` put its
rows into one a name, `--every month` its dates into months, and
`--type likert` draws a survey's answers as shares. `--mark
2026-03-02=v1.0` draws a release on it as a line at its date, and
`--mark START/END=outage` a band. `chartshot help csv` has the rest,
a part at a time: `chartshot help csv dates`.

Several charts in one image are one more call: `chartshot panels
sales.json costs.json mix.json --title "Q3" -o q3.png` lays the charts
of the files side by side, each in a cell of a grid, whatever their
kinds (csv's, an example's, one written by hand), and `-o q3.json`
writes the figure's option, to check, edit and draw as any other.

A status page of small images is three commands. `--type sparkline -d
tiles` writes a sparkline of each column of numbers into `tiles/`,
`--type number -d tiles` a tile of each one's total, its rows added up
(or `--mean`'s, or `--last`'s, its newest), beside it, and `render`
draws them all and prints an HTML `<table>`, a row a column, its
sparkline and its number, in the CSV's order (`tiles/order.txt`), under
headings, each image's alt text its numbers in full (`--unit requests`
names their unit). Numbers that are a rate, requests a minute in rows 5
minutes apart, add up to the day's only with `--scale 5`.
`--dpr 2` draws each with twice the pixels, sharp on a high-density
screen, at the same size on the page:

```sh
chartshot csv requests.csv --type sparkline -d tiles
chartshot csv requests.csv --type number -d tiles
chartshot render tiles/*.json -d tiles --dpr 2 --html --table > tiles.html
```

For a page in light and dark, `render --dark --bg transparent` draws a
dark twin of each tile beside it, both on no ground, and the table shows
each reader the one their theme asks for.

`chartshot examples` lists an example for each type of chart, and for
forms built on them (waterfall, slope, sparkline); `--shows time`
those that show change over time, `--shows whole` the parts of one,
and so on, as the site's gallery picks them. When the
server cannot draw part of an option as it asks, it says so, a line
each, with the path in the JSON to fix (`warning
series[0].itemStyle.color: '#zz' is not a recognised colour`, or text
drawn over other text: `warning yAxis[0].name: 'days' overlaps
title[0].subtext ...; increase grid[0].top`), and the chart still draws.

| Command | What it does |
|---|---|
| `chartshot render` | an option in, a PNG or SVG file out (`-o -` for stdout), or the chart's entry played as a GIF (`--gif`) or an animated PNG (`--apng`), or `--txt` text for a terminal or a code block (`--ansi` in colour); `--frames N` beside a GIF, some of its frames as stills; `--grey` beside it, a black-and-white proof; several with `-d DIR`, paced to the limit; a diagram from a `.mmd` file |
| `chartshot validate` | what the server would warn about, nothing drawn; a diagram's errors by line and column |
| `chartshot url` | the link that draws the chart or the diagram wherever it is opened; `--markdown`, `--html`, and `--dark` for a light and dark pair; `--gif` for one that plays |
| `chartshot examples` | a working option for each type of chart, and a diagram of each type, to start from |
| `chartshot csv` | an option from a CSV file, its columns as series or its rows counted, added up or averaged by name, ready to check and draw, or drawn in the same call where `-o` names an image; with `-d`, a sparkline or a number tile for each column |
| `chartshot panels` | several charts' options side by side as one figure, each moved into a cell of a grid: one option, or drawn in the same call where `-o` names an image |
| `chartshot thin` | an option with its long lines cut to fewer points, every peak kept, to fit the 64 KB limit |
| `chartshot capabilities` | what the server draws, what it does not, each plan's limits |
| `chartshot skill` | the guide for AI agents, built in |
| `chartshot mcp` | the chart and diagram tools for an AI agent, over MCP on stdin and stdout |
| `chartshot version` | the version and the build |
| `chartshot help` | the commands, a command's options, and the exit statuses |

A file of `-` is stdin. `chartshot help render options` lists render's options.

## Diagrams

A file named `.mmd` or `.mermaid` is a diagram in
[Mermaid](https://mermaid.js.org/intro/syntax-reference.html): a
sequence, a flowchart, classes, states, a gantt and more, 25 types in
all. `render` draws it as a PNG or an SVG, and with `--txt` as text,
straight to the terminal:

```console
$ chartshot examples sequence-diagram > hello.mmd
$ chartshot render hello.mmd -o hello.png
hello.png
chartshot render: hello.mmd: its smallest text shows at 16 CSS pixels
$ chartshot render - --mermaid --txt <<'EOF'
sequenceDiagram
    Alice->>Bob: Hello
    Bob-->>Alice: Hi
EOF
╭───────╮  ╭─────╮
│ Alice │  │ Bob │
╰───┬───╯  ╰──┬──╯
    │         │
    │  Hello  │
    ├────────►│
    │   Hi    │
    │◄╌╌╌╌╌╌╌╌┤
    │         │
╭───┴───╮  ╭──┴──╮
│ Alice │  │ Bob │
╰───────╯  ╰─────╯
charts.littleguy.dev
```

An image says how large its smallest text shows, in CSS pixels as
drawn: `-w` scales it, so a diagram drawn narrower than its own width
says how far its words shrink. For the diagrams of one page,
`render *.mmd -d DIR --max-width 760 --same-text` draws all at one
scale, the one the widest takes to fit, and names it.

The text form is for where no image shows (a terminal, a commit
message, a code block), and draws sequence, flowchart and state
diagrams so far. A diagram with an error in it is not drawn: `validate` and
`render` say where, a line each as a compiler writes one
(`flow.mmd:2:13: error: expected a participant after the arrow
(E0100)`), and exit 3. `--mermaid` reads any file, or stdin, as a
diagram. `chartshot url flow.mmd --markdown` prints its link, as a
chart's.

A long chain of steps is drawn many times as wide as it is tall, which
no slide or page holds. `--shape 16:9` wraps it into rows toward that
shape (`11:8.5` for a page on its side, or one number, width over
height), and says the shape it reached:

```console
$ chartshot render - --mermaid --shape 16:9 -o steps.png <<'EOF'
flowchart LR
    a[Fetch] --> b[Parse] --> c[Check] --> d[Plan] --> e[Build] --> f[Test] --> g[Pack] --> h[Ship]
EOF
steps.png
chartshot render: stdin: wrapped into 4 rows: drawn 1.25 to 1, where 1.78 to 1 was asked
chartshot render: stdin: its smallest text shows at 16 CSS pixels
```

For print, `--page a4-landscape` (or `letter`, `slide`, `6.5x9in` and
the rest) prints it on a page at its own size or smaller, wrapped to the
page's shape first, and says the size it prints at and its smallest
text's; text under 6 pt is a warning. `--legend` draws a row under a
flowchart of each role it names, the classes `external`, `topic`,
`compute`, `store` and `broken` (`api[API]:::compute`), which need no
`classDef`.

## For AI agents

chartshot carries its guide for agents in the binary, so the guide is
always the one for the chartshot installed. `chartshot skill` prints
the short guide, `chartshot skill render` one part, and `chartshot
skill --all` the whole. To install it as a skill:

```sh
chartshot skill --install ~/.agents/skills
chartshot skill --install ~/.claude/skills
```

This writes `chartshot/SKILL.md` there: when to use chartshot, and to run
`chartshot skill`. It holds no copy of the guide, so an upgrade leaves
nothing stale. Where `chartshot` there is a link, as it is once
Homebrew's is linked in, it refuses rather than write into what the
link points to.

An agent whose client starts MCP servers, and gives it no shell, has
the same through `chartshot mcp`: `render_chart` (the PNG, played as
an animated PNG, or as text, and its warnings), `validate_chart`,
`chart_reference` (a working option or diagram for each type),
`render_diagram` (the PNG, or the diagram as text) and
`validate_diagram`, on stdin and stdout. `chartshot help mcp` has the
config for other clients.

```sh
claude mcp add chartshot -- chartshot mcp
```

With nothing installed, the server serves the same five tools itself,
by the same names and with the same answers, over HTTP at
`https://charts.littleguy.dev/mcp`. It suits a client that cannot start
a program, or a machine chartshot is not on:

```sh
claude mcp add --transport http chartshot https://charts.littleguy.dev/mcp
```

## Exit status

Each status has one meaning that never changes. 0 and 4 mean the work was
done.

| Exit | Name | When |
|---|---|---|
| 0 | ok | done, and nothing to report |
| 1 | usage | a command, option or argument chartshot does not have |
| 2 | file | a file could not be read, or the output could not be written |
| 3 | malformed_input | the option is not valid JSON, or has an error in it |
| 4 | warnings | done, and the option has warnings; an image asked for was written |
| 5 | strict_refusal | warnings under --strict; nothing was written |
| 6 | refused | the server will not draw this as asked: a wrong parameter, or past a limit of size |
| 7 | limit | too many charts too fast, or none left for now; the error says how long to wait |
| 8 | auth | a key is needed and missing, or the server refused it |
| 9 | unavailable | the server could not be reached, or failed; the same call may work later |

## The JSON report

With `--json`, every command prints one JSON object on stdout and
nothing on stderr. Seven fields are always there:

- `chartshot`: the object's version, 1. A field may be added under it; none is renamed or removed.
- `command` and `exit`.
- `outputs`: each file written, with `path`, `format`, `bytes`, `width`, `height` and `pixelRatio`; a chart as text has `columns` and `rows` too.
- `warnings`: each with `severity`, `path`, `message` and `code`, and `series`, the name of the series it is in, where that has one; a diagram's has `line` and `column` too.
- `renderMs`: how long the server took to draw, or null.
- `error`: null, or `code`, `title`, `detail`, `hint`, `status`, `retryAfter`, `docs` and `requestId`.

Branch on `error.code`: `chartshot skill errors` lists each code and
what to change.

When the server names a newer chartshot than the one that ran, the
object has `newer`, its `version` and `upgrade` (the command for the
way this one was installed, or the release page). Without `--json`, a
line on stderr says it once a day; `chartshot version` says it each
time.

## Limits

Without an account, charts carry a small mark and have limits a minute
and a day. The plans and their numbers are on the
[pricing page](https://charts.littleguy.dev/pricing);
`chartshot capabilities --limits` prints them as the server has them now. When
a limit is reached, the error says how long to wait. A link counts
once, against the address that first opens it; Cloudflare's cache
serves it after that. Opened past a limit, its image says so.

chartshot never draws a chart itself, and never draws offline. Every
chart is drawn by the server, so the limits, the plans and the mark live
in one place, and a chart is the same from the command line, a link or
the site's playground.

## What leaves the machine

`chartshot render`, `validate`, `url` and `mcp` send the chart's
option or the diagram, numbers and all, to charts.littleguy.dev; `url --no-check`
sends nothing, and `csv` and `thin` work on the machine alone.

- A link carries the whole option in its URL: anyone with the link can
  read the numbers, and the link rests in every history, log and inbox
  it passes through. Cloudflare keeps a link's image for up to 30 days,
  keyed by the whole URL.
- The server's log keeps each request's path, time, size and address,
  for 7 days (30 in its host's archive), never the option or a link's
  query. An option sent to draw or check is drawn and dropped: nothing
  stores a chart.

Numbers that must not leave the machine are not for chartshot. Round,
rename or scale them first, or draw them with a tool that runs where
they are.

## Accounts and keys

Coming, as the site says. A key will be given in `CHARTSHOT_KEY`.

## Build

Needs Go 1.26.12 or newer; an older Go fetches it by itself.

```sh
make build     # bin/chartshot
make test      # the tests, with the race detector
make test-next # the tests under the next Go minor, fetched by itself
make tools     # staticcheck, govulncheck and gocognit at the pinned versions
make complexity # no function over cognitive complexity 25 (scripts/complexity.sh)
make ci        # gofmt, go vet, staticcheck, complexity, govulncheck, the tests, the build
make examples  # rewrite the built-in examples, the fallback, from the server's; the diff is the review
make live      # the contract test against the live API (spends three renders)
make record    # rewrite the tests' recordings from the live API; the diff is the review
make warncheck # every shape csv writes, validated; scripts/warncheck/warnings.txt's diff is the review
make warndiff BASE=HEAD~1   # only the shapes csv now writes differently, validated by both: what the server says otherwise
make dist VERSION=0.1.0     # the release archives and checksums, as a release makes them
make fuzz FUZZTIME=30s      # each fuzz target in turn; their seeds run in make test
```

`make live`, `make record`, `make warncheck` and `make warndiff` talk to
the server, so they are by hand and never in `make ci`. `make warndiff`
takes more shapes from `CASES=file`, written as
`scripts/warncheck/cases` is.
`CHARTSHOT_URL=http://127.0.0.1:4000` points them at the server's dev
build, to try a server change before it ships.

## Licence

Apache-2.0. See LICENSE and NOTICE.
