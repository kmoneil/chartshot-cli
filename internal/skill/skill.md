---
name: chartshot
description: Draw a chart as a PNG or SVG file, as text for a terminal or a reply, or as a link that draws it wherever it is opened, from the chart described in JSON, and a diagram (sequence, flowchart, class, state, gantt and more) from its Mermaid, as an image or as text, with the chartshot command. charts.littleguy.dev draws them with its own charting engine, written from scratch in Zig: no browser or JavaScript. Use it whenever a chart, graph, plot or diagram is wanted as an image or a link (in a README, a report, an email, a slide, a chat or a web page); to check a chart's JSON or a diagram's Mermaid for mistakes before drawing it; to start from a working chart of a type (bar, line, pie, scatter, heatmap, sankey, treemap and more); or to choose which chart suits some data. No account is needed.
---

# chartshot: a chart described in JSON or a diagram in Mermaid in, a PNG, SVG, text or a link out

chartshot is the command line for charts.littleguy.dev. A chart is
described by its option, JSON holding its series, axes, title, legend
and colours; chartshot sends the option to the server, which draws it
with its own charting engine, written from scratch in Zig: no browser,
no JavaScript. Keys that look familiar are read as this engine reads
them: `validate` says what it did not read, and `chartshot
capabilities` lists what it does not draw. It never draws offline, so
it needs the network.

Topics, each `chartshot skill TOPIC`: render, validate, url, examples,
diagram, csv, choose, option, errors, json, skill (each told of at the end).

`chartshot render option.json --txt` prints the chart as text: for a
terminal, or to paste in a code block where no image shows.

It draws diagrams too, from Mermaid: a file named `.mmd` is one, and
`chartshot render flow.mmd --txt` draws it as text in the terminal.
`chartshot skill diagram` is their part of this guide.

What leaves the machine: `render`, `validate`, `url` and `mcp` send
the option or the diagram, numbers and all (`csv` and `thin` send
nothing). A link
carries it in its URL, for anyone with the link to read, and Cloudflare
keeps its image up to 30 days. The server logs a request's path, time,
size and address, never the option, and stores no chart. Numbers that
must not leave the machine are not for chartshot: round, rename or
scale them first.

## The loop

Start from an example that draws, change it, check it, then draw it:

```console
$ chartshot examples bar > option.json
$ chartshot validate option.json
ok
$ chartshot render option.json -o chart.png
chart.png
```

Numbers in hand, or a CSV, take one call, with no JSON and no script:

```console
$ chartshot csv - --title "Signups rose each month" -o signups.png <<'EOF'
month,free,pro
Jan,1210,184
Feb,1342,201
Mar,1503,233
EOF
signups.png
chartshot csv: line of free, pro by month (labels), 3 rows
```

In place of a script (`chartshot skill csv` has each):

- what a table says, its counts, means and largest: `csv FILE --print`,
  with `--count`, `--mean`, `--by` or `--every`;
- a key of an option changed: `--set 'series[].smooth=true'`;
- charts side by side in one image: `chartshot panels a.json b.json -o
  figure.png`;
- rows put into months, a share of a column, the top 5: `--every`,
  `--ratio`, `--top`.

1. `chartshot examples` lists the examples, one a line with the type of
   chart it draws; `--shows time` those that show what yours must
   (comparison, time, whole, relationship, flow, structure,
   distribution). `chartshot examples NAME` prints one option. Start
   from the nearest one rather than from memory: its keys are ones the
   server reads. When the data is a CSV, `chartshot csv data.csv -o
   data.png` draws it in one call, its columns as the series (`-o
   data.json` writes the option, to edit), so no table is typed out
   as JSON.
2. Put the data in the option: the `data` of each series, the axis
   labels, the title. Keep it in a file beside the image it draws,
   `signups.json` for `signups.png`, so the chart can be drawn again
   when the data changes; and write the file with your file-writing
   tool, since a shell heredoc of JSON is what an agent's command
   checks often stop.
3. `chartshot validate option.json` until it prints `ok`; it draws
   nothing.
4. `chartshot render option.json -o chart.png` (or `.svg`). It is laid
   out at 600 by 400 unless `-w` and `-h` say otherwise: give the size
   it will be shown at. `--dpr 2` draws twice the pixels each way, sharp
   on a high-density screen or a slide; `chartshot skill render` says
   how each kind of page shows it. Print: `-w 89mm` (cm, in, pt) is
   96 px an inch, 12 px text 9 pt; `--dpi 600` (768 the most) is in the PNG. Then look at the image: open the PNG
   and read it, to see that the chart says what it should (`--crop
   300,0,300,120 --dpr 3` writes one region large, to read small
   text; no script is needed to cut a PNG). An SVG is
   text, which can be read for its labels; to see it, draw it once more
   as a PNG.
5. For a page that should draw the chart itself:
   `chartshot url option.json --markdown` prints a Markdown image whose
   link draws the chart each time it is opened.

`-` in place of the file reads the option from stdin, for an option
another command prints:
`jq .chart report.json | chartshot render - -o chart.png`.

## Warnings

The server reads the whole option and says what is wrong, one warning
a line on stderr, `severity path: message`. The path is where in the
JSON to look: `series[0].itemStyle.color` is the `color` in the
`itemStyle` of the first series, whose name, if any, follows: `(Rent)`.

```console
$ chartshot validate - <<'EOF'
{"xAxis": {"type": "category", "data": ["a", "b"]}, "yAxis": {},
 "series": [{"type": "bar", "data": [1, 2], "itemStyle": {"color": "#zz"}}],
 "bogus": 1}
EOF
ok, 2 warnings
warning series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)
warning bogus: unknown key ignored (W1001)
the chart draws, but not as asked where each warning points; fix each there
$ echo $?
4
```

A warning is a part of the option not drawn as asked: a key or value
left out (W1001 an unknown key, a slip; W1006 one known, not drawn
here, and what to write if any), text over text, on a series' line or
under a mark, labels cut short or left out for want of room (a pie's, a treemap's), a mark's
label wider than its pin, text or a shape (a pie, a
radar) past an edge, a bar or an error bar its axis's `min` or `max`
cuts short,
category names a crowded axis leaves out (not those of a run, Q1 to Q4,
whose drawn names tell the rest), 0 or less on a log axis, a
placeholder drawn as written (`{d}` on a bar, `{MMM}` on an axis of
names), a layout cut short, a
series that draws nothing (`"data": []`, an `encode` naming no column). The chart still draws. Overlap
and edges depend on the size: validate at the `-w` and `-h` to draw. A warning of severity `error` means the chart cannot
draw as meant (a bar series with no axes to stand on): `validate` says
`not ok` and exits 3, and `render` writes what could be drawn and
exits 4.
`--strict`, on render, validate and url, makes any warning a failure
(exit 5) and writes nothing. Each line ends with its code: `--accept
W1001@bogus` (or a code alone, anywhere) takes that warning as known.
It still prints, begun `accepted`, and does not count for exit 4 or
`--strict`, so `--strict --accept ...` stops on anything new. Every chart warns of text under 3:1
on its ground. `--check-colors`, on render, validate, csv and
panels, adds text under 4.5:1 and series colours that look alike, as
drawn, or a palette come round again (an eighth series on seven), and
a grid line through a label: ask before shipping.

## Exit status

Each status has one meaning, and none changes. 0 and 4 mean the work
was done: the image written, the link printed, the option checked.

| Exit | Name | When |
|---|---|---|
| 0 | ok | done, nothing to report |
| 1 | usage | a command, option or argument chartshot does not have; the near misses are named |
| 2 | file | a file could not be read, or the output could not be written |
| 3 | malformed_input | the option is not JSON (its line and column are given), or it or a diagram has an error in it |
| 4 | warnings | done, and the option has warnings, on stderr |
| 5 | strict_refusal | `--strict` and there were warnings; nothing written |
| 6 | refused | the server will not draw it as asked: a wrong parameter, too large, too slow |
| 7 | limit | too many charts too fast, or none left today; the error says how long to wait |
| 8 | auth | a key is missing where one is needed, or was refused |
| 9 | unavailable | the server could not be reached, or failed; the same call may work later |

An error is a line on stderr, `chartshot COMMAND: what: detail (code)`,
then a line each for the wait, what to do next, the page that explains
the code, and the request's id. `chartshot skill errors` says what each
code means and what to change.

## Limits

Without an account, each address may draw 30 charts a minute (10 of
them in a burst) and 100 a day, from an option of up to 64 KB, at up to
4 million pixels, with `charts.littleguy.dev` in small grey letters in
a corner clear of its text. A diagram counts as a chart, and may be
50,000 bytes of Mermaid. An option past 64 KB:
`chartshot thin FILE -o small.json` cuts its lines to fit, and says
what it cut; `csv` cuts them itself to draw. A chart refused or
failed counts nothing; a validate
counts toward the minute only. When a limit is reached the
error says how long to wait (exit 7); a wait of up to 10 seconds
chartshot sits through itself, twice at most. Past 150 requests in 10
seconds from one address, whatever the plan, the edge in front of the
server refuses each for 10 seconds (`rate_limited`): send fewer at once.
`chartshot capabilities --limits` gives every plan's limits as the
server has them now, yours marked. Accounts, and keys to raise the limits, are coming: there is
no key to give yet. When there is, it goes in `CHARTSHOT_KEY` (in CI, a
secret of that name), never on the command line, and an error never
prints it.

## Every command

Every command takes `--json`, for one JSON object on stdout and nothing
on stderr (`chartshot skill json`). Options may stand before or after
the file. `chartshot help COMMAND options` lists a command's options.
When a newer chartshot is out, a line on stderr says so once a day, and
how to upgrade: do, since this guide is the installed one's.

- `chartshot render FILE -o chart.png`: draw it to a file, PNG or SVG,
  or played as a GIF (`--gif`); `--txt` prints it as text; `render
  FILE... -d DIR` draws several. A FILE named `.mmd` is a diagram.
- `chartshot validate FILE`: what is wrong with it, nothing drawn.
- `chartshot url FILE`: the link that draws it, `--markdown`, `--html`.
- `chartshot examples [NAME]`: the examples, or one's option or diagram.
- `chartshot csv FILE`: a CSV's columns as a chart: `-o` its `.png`, or
  its option, `.json`.
- `chartshot panels FILE FILE...`: the files' charts side by side as
  one figure: its option, or `-o` its `.png`.
- `chartshot thin FILE`: its long lines cut to fit 64 KB, peaks kept.
- `chartshot capabilities`: what the server draws and its limits.
- `chartshot skill [TOPIC]`: this guide; `--install DIR` makes it a skill.
- `chartshot mcp`: `render_chart`, `validate_chart`, `chart_reference`,
  `render_diagram` and `validate_diagram` over MCP on stdio, for an
  agent with no shell.
  The same, with nothing installed: `https://charts.littleguy.dev/mcp`.
- `chartshot version`, `chartshot help [COMMAND]`.

Each has a part of this guide, to read before using it beyond the
calls above:

- `chartshot skill render`: sizes, formats, stdin and stdout, files.
- `chartshot skill validate`: the check, and what its answer means.
- `chartshot skill url`: links, Markdown and HTML, and their limits.
- `chartshot skill examples`: the examples and how to find one.
- `chartshot skill diagram`: a diagram from Mermaid, as an image or as
  text, and when to draw one and not a chart.
- `chartshot skill csv`: a CSV's columns as an option, and what it
  guesses.
- `chartshot skill choose`: which chart suits the data, and how to make
  it read well.
- `chartshot skill option`: the keys most charts need, themes, and what
  does not draw.
- `chartshot skill errors`: each error code, and what to change.
- `chartshot skill json`: the `--json` object, field by field.
- `chartshot skill skill`: this guide, and installing it.

`chartshot skill --all` prints the whole guide.

## Draw an image: chartshot render

```
chartshot render FILE [-o OUT] [--svg | --gif | --apng | --txt | --ansi] [-w PIXELS] [-h PIXELS] [--dpr RATIO]
                      [--theme NAME] [--bg COLOUR] [--strict] [--check-colors] [--grey] [--plays N] [--frames N]
                      [--cols COLUMNS] [--rows ROWS] [--ascii]
chartshot render FILE... [-d DIR] [--changed] [--sheet] [--fail-fast] [--jobs 2] [...]
```

FILE is the option, or `-` for stdin. The image goes to `-o`'s file,
and the file's extension, `.png`, `.svg`, `.gif` or `.apng`, is its
format; any other is a usage error. With no `-o`, `option.json` is
drawn to `option.png` in the working directory (`option.svg` with
`--svg`), and an option from stdin needs `-o`. stdout is the path
written, one line. `-o -` writes the image's bytes to stdout instead,
for a pipe:

```console
$ chartshot render option.json -o - > copy.png
```

- `-w` and `-h` are the size the chart is laid out at, in pixels as it
  is shown: 600 by 400 when not given. The text keeps its size, so a
  larger chart has smaller text in proportion. `-h` is the height, so
  help is `--help`.
- `--dpr 2` draws a PNG with twice the pixels each way, laid out the
  same: sharp on a high-density screen. Any number from 1 to 8,
  fractions too (1.5, 2.88). The image is `-w` times `--dpr` pixels
  wide.
- The image may have up to 4 million pixels without an account, width
  times height times the ratio squared: 2000 by 2000, or 1000 by 1000
  at `--dpr 2`. `chartshot capabilities` has each plan's limit.
- For print, give the size on paper and the dpi: `-w 174mm --dpi 300`
  lays it out at 96 px an inch, so 12 px text prints at 9 pt, and
  draws it at the ratio 300/96. Or draw an SVG, sharp at any size: a
  chart's or a diagram's draws in a slide or print importer, Preview
  and `sips` as in a browser, but for `--theme auto`'s (one SVG that
  follows a page's dark mode), whose text a browser alone places.
  Either carries the mark.
  `--grey` writes `NAME-grey.png` beside a PNG, its greys made here: a
  black-and-white proof that no colour carries a meaning alone.
- In Markdown an image is shown at its width in pixels (or the page's,
  if that is less), so a PNG drawn at `--dpr 2` shows twice as large.
  An HTML `<img>` with a width and height shows it at its size:
  `chartshot url --html` writes one.
- `--theme NAME` picks one of the server's themes (`chartshot
  capabilities` lists them); `--bg` is the background, a CSS colour or
  `transparent`: it wins over a theme's ground (as `dark`'s), and
  the option's `backgroundColor` over both. With none, a PNG is on
  white and an SVG on nothing.
- A file may carry its settings as the server's body: `{"option":
  {...}, "width": 960, "height": 540, "locale": "de"}`. render,
  validate and url take each from it, and a flag wins.
- A README in light and dark: `chartshot url --html --dark --dark-bg
  "#0d1117"` prints both links in a `<picture>` (GitHub's dark page is
  #0d1117, and the dark theme's own #100c2a a box on it). As files,
  `render chart.json -d img --dark --dark-bg "#0d1117" --html` draws
  both and prints their `<picture>`; `csv data.csv -o chart.png` does too.

`--txt` draws the chart as text, to stdout with no `-o` or to `-o`'s
`.txt`: to paste in a reply, a commit message or a code block where no
image shows, and it reads back. Bars fill with a pattern a series and
lines draw in braille, told apart in the legend; the last line is the
mark. `--cols` is its width, 40 to 200 (80); `--rows` its height (kept
to `-w` by `-h` when not given); `--ascii` keeps to ASCII. `--ansi` is
it in colour, for a terminal (`.ansi`). Text leaves out turned labels,
and those that fall past its rows (more `--rows`, or `grid.bottom`),
with a warning, so a chart clean as a PNG may exit 4: `validate --txt`
says so first.

`--gif` draws the chart's entry played, as its own `animation` runs:
bars grow and lines draw in, in a README, a chat or an email, where no
script runs. `--apng` is an animated PNG, full colour, which browsers
play. `--plays 1` stops it on the finished chart. `--frames 4` writes
four of a GIF's frames to `NAME-frames.png`, to look at it where only
a still shows. A frame may have a
quarter of a still's pixels. A diagram does not play. A chart that
plays through steps, a race, is a `timeline` (`skill option`).

The file is written whole or not at all: a failure never leaves half
an image or replaces a good one. The file is opened before the server
is asked, so an output that cannot be written costs no chart.

Several options are drawn in one call, each named as its input, into
`-d`'s directory (made if it is not there) or the working directory:

```console
$ chartshot examples bar > sales.json
$ chartshot examples line > visits.json
$ chartshot render sales.json visits.json -d charts
charts/sales.png
charts/visits.png
```

- They are paced to the plan's limit and what the server says is left,
  so none is refused for coming too fast (one at most after another
  run): without an account, 10 at once, then one each 2 seconds.
- One that fails does not stop the rest; `--fail-fast` does. A failure
  every other would meet too (the day's charts spent, a key refused,
  the server out of reach) stops the run, and the rest are `not_asked`.
- `--changed` skips an input whose image was drawn from what would be
  sent now, by `.chartshot-drawn.json` beside the images (commit it
  with them): a fresh checkout redraws only what changed.
- `--style FILE` (validate and url too) lays one look under every
  chart: an option's part, `{"color": [...], "textStyle": {"fontSize":
  13}, "title": {"left": 24}, "legend": {"show": false}}`. It fills in
  what a chart leaves out, and a key the chart sets stays the chart's
  (stderr names each that differs). Colours, background, `textStyle`
  and `graphic` go to every chart, the rest where the chart has that
  part. A `series` entry with a `name` is that series' anywhere, one
  with a `type` alone every series' of it, one with neither every
  series'.
- `--sheet` also writes `DIR/index.html`: every image on one page, with
  its input and warnings, to check them as a set (one palette, one
  title style); a transparent one on light and dark.
- `--dark` also draws `NAME-dark.png` under the dark theme (`--dark-bg
  COLOUR`; `--bg transparent` leaves both clear), and `--html` prints
  the `<img>`, or the `<picture>` of both, none if one failed (`--src
  DIR`: where the page finds them, `.` for one in `-d`);
  `--table`, a `<table>` a row a name (csv -d's `NAME`, `NAME-number`).
  `--narrow 360` draws `NAME-narrow` too, the `<picture>`'s for a phone;
  `--narrow-set` edits its option alone.
- Each warning names its input, `warning sales.json bogus: unknown key
  ignored`, and when not all drew clean the last line on stderr counts
  them: `drew 18 of 20, 1 with warnings; 2 failed: a.json, b.json`.
- The exit is the worst failure, else 4 if any drew with warnings, so 0
  and 4 still mean every image was written.
- `--jobs 2` draws two at once, as many as the server does.

The option is checked to be JSON first: one that is not is exit 3,
with its line and column, and nothing is sent.

## Check an option: chartshot validate

```
chartshot validate FILE... [--svg | --gif | --apng | --txt | --ansi] [-w PIXELS] [-h PIXELS] [--dpr RATIO] [--theme NAME] [--bg COLOUR]
                        [--cols COLUMNS] [--rows ROWS] [--strict] [--check-colors]
```

The server reads the option as it would to draw it, and draws nothing.
It counts toward the minute's limit only, so it is the loop to run while
an option is written. The size options are checked too: a size the plan
will not draw is refused now, as it would be by render.

stdout is one line, so a caller that reads only stdout has the answer:
`ok`; `ok, 2 warnings`; or `not ok, 1 error, 2 warnings`. Each warning
is a line on stderr. Exit 0 for nothing to say, 4 for warnings, 3 for an
error in the option or a file that is not JSON, and 5 for any warning
with `--strict` (an error is still 3). Several files: a line each,
`a.json: ok`, and the worst exit.

```console
$ chartshot validate - <<'EOF'
{"series": [{"type": "bar", "data": [1]}]}
EOF
not ok, 2 errors, 1 warning
error series[0].xAxisIndex: bar series needs xAxis[0], but there are 0 x axes (E1113)
error series[0].yAxisIndex: bar series needs yAxis[0], but there are 0 y axes (E1113)
warning option: draws nothing: its only series has an error (W1206)
chartshot validate: The option has an error in it: the server found 2 errors and 1 warning (invalid_option)
fix the option where each error points
```

A bar, line or scatter series stands on an `xAxis` and a `yAxis`; give
it both.

## Print a link: chartshot url

```
chartshot url FILE [--markdown | --html [--dark [--dark-bg COLOUR]]] [--alt TEXT] [--svg | --gif | --apng | --txt | --ansi] [-o FILE]
                   [-w PIXELS] [-h PIXELS] [--dpr RATIO] [--theme NAME] [--bg COLOUR]
                   [--strict] [--no-check]
```

The link holds the whole option, so the image is drawn each time the
link is opened, by anyone, with no account: for a README, an email, a
chat or a page. The size is always in the link, so an image on a page
never changes shape.

```console
$ chartshot url option.json
https://charts.littleguy.dev/v1/chart.png?w=600&h=400&c=%7B%22color%22...
$ chartshot url option.json --markdown --alt "Sales by quarter"
![Sales by quarter](https://charts.littleguy.dev/v1/chart.png?w=600&h=400&c=%7B...
```

- `--markdown` prints `![alt](link)`; `--html` prints an `<img>` with
  its width and height. The alt text is `--alt`, or the option's
  `aria.label.description` (csv writes one, its numbers said), or
  `title.text` and the server's words for what it draws (`Sales.
  Bar chart, 4 bars: highest Q4 ...`), or `Chart`. Give one that says what the chart shows
  ("Sales by quarter: Q4 highest"), for a reader who cannot see it.
- With `--html --dpr 2` the image has twice the pixels and is shown at
  the width and height given: sharp on a high-density screen.
- `--gif` links to the chart played (`--plays N`); `--txt` to it as
  text, `--ansi` in colour: for `curl`.
- The option is validated first, as `validate` does, so a link printed
  is one that draws: warnings on stderr and exit 4, an error exit 3 and
  no link. `--no-check` asks the server nothing.
- A link past 8000 characters would not reach the server whole. The
  option is then sent as base64url, which is shorter; past that too it
  is refused (exit 6, `link_too_long`), and `chartshot render` draws it
  instead.
- A link is drawn when first opened, counted against the opener's
  address; then a cache serves it, counting nothing, so a chart in a
  busy README costs one. Past a limit, its image says so. `-o FILE`
  writes what it draws, opened with no key as a reader opens it.

For a README, a file or a link? A file (`chartshot render`, committed
beside it) shows whether or not charts.littleguy.dev is up, and can be
looked at first; a link puts no image in the repository. With no reason
to prefer one, commit the file. An email that shows the chart without
loading it carries the PNG, attached or inline (`cid:`); many mail
readers, Gmail's too, show no `data:` image.

## Start from an example: chartshot examples

`chartshot examples` lists them, a line each: the name, the type of
chart it draws, and what the type is for (a variant is listed under its
type with its own name). `chartshot examples NAME` prints one option on
stdout, indented as a person would write it.

```console
$ chartshot examples effectScatter > ringed.json
$ chartshot examples bars
chartshot examples: no example, chart type or diagram type is called `bars`; did you mean `bars-and-line` or `bar`?
run `chartshot examples` for the list
```

NAME is an example's (`line-steps`); a chart type's, for that type's
own example (`effectScatter`); or a form's (`waterfall`, `slope`). Every
example draws with nothing to warn about. They are the server's, and
copies built in stand in when it cannot be reached. One drawn at another
size than 600 by 400 says so on stderr, with the `-w` and `-h` to draw
it at. `--json` lists them with their family, variants, sizes and
`shows`. `--shows JOB` lists those that show it.
After the charts come the diagrams, `--kind diagram` for those alone.

## A diagram from Mermaid: chartshot skill diagram

A diagram is its source in Mermaid, text whose first word names its
type: `sequenceDiagram`, `flowchart LR`, `classDiagram`,
`stateDiagram-v2`, `erDiagram`, `gantt` and more (`chartshot
capabilities` lists each type, with the formats it draws as). `render`
and `validate` read a FILE named `.mmd` or `.mermaid` as one, and any
FILE, stdin too, with `--mermaid`.

```
chartshot render FILE.mmd... [-o OUT | -d DIR] [--svg | --txt] [-w PIXELS | --max-width PIXELS] [--dpr RATIO] [--theme NAME] [--bg COLOUR]
                          [--wrap] [--shape W:H] [--dark [--dark-bg COLOUR]] [--cols COLUMNS] [--ascii] [--comment PREFIX]
                          [--strict]
chartshot validate FILE.mmd [-w PIXELS [--wrap]] [--dpr RATIO] [--shape W:H]
chartshot url FILE.mmd [--markdown | --html] [--alt TEXT] [--svg | --txt] [-w PIXELS [--wrap]] [--shape W:H]
```

```console
$ chartshot examples sequence-diagram > start.mmd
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
$ chartshot render start.mmd -o hello.png
hello.png
chartshot render: start.mmd: its smallest text shows at 16 CSS pixels
```

- `chartshot url start.mmd --markdown` prints its link, checked
  first, as a chart's.
- `chartshot examples` lists a diagram of each type after the charts
  (`sequence-diagram`, `flowchart-diagram`); its name, or a type no
  chart has (`flowchart`), prints its source. Start from one.
- A PNG or an SVG is drawn at the layout's own size: `-w` scales it to
  a width, and its height follows (`-h` is a usage error), and its
  text with it: stderr says the smallest's size. `--theme` is
  `default`, `neutral`, `dark`, `forest`, `base`, or one of Mermaid's
  newer: `neo`, `redux`, `redux-color`, and for a dark page `neo-dark`,
  `redux-dark`, `redux-dark-color`; not a chart's.
- To place a flowchart's boxes yourself, each in a row and a column,
  start from `chartshot examples flowchart-grid-diagram`.
- For a README's diagrams, `--max-width 900` draws each at its own size
  up to 900, a wider one scaled down to it, where `-w` scales each;
  `--same-text` with it draws all at the one scale the widest takes, so
  their text is one size, and names the one to wrap, turn or split.
- For a narrow column or a phone, `-w 360 --wrap` lays a long chain
  out again to the width, in rows, where `-w` alone scales it down
  whole until its text is a few pixels: text shown under 8 px is a
  warning (W0135). stderr says the rows and the width reached.
- For a slide or a page, `--shape 16:9` (`11:8.5`, or one number, width
  over height): a flowchart, class, state, ER or requirement diagram
  whose chain runs long, 9 to 1 left to right, is cut into rows toward
  it, where a source rewritten by hand takes several tries. stderr says
  the shape reached, with exit 0; one left whole is a warning that
  says why. An image's: not with `--txt`.
- `--page a4-landscape` (a3 to a5, letter, legal, tabloid, each
  `-portrait` too; `slide`; or `6.5x9in`) prints it at its own size or
  smaller, wrapped to the page first: stderr says the size, and text
  under 6 pt is a warning. `--legend` adds a row naming the roles a
  flowchart uses, classes with no `classDef`: `api[API]:::compute`
  (`external`, `topic`, `store`, `broken`). Images only.
- `--txt` draws it in box-drawing characters, to stdout, or to `-o`'s
  `.txt`: a picture for a terminal or a code block, read back as text,
  in a monospace font.
  Its last line is the mark, `charts.littleguy.dev`: keep it with the
  picture. `--cols` is the width to fit, 20 to 200 (80), and
  `--ascii` keeps to `+-|<>`. `--comment //` (`#`, `' *'`) begins each
  line with it, to paste into source code. Sequence, flowchart and state
  draw as text so far: another type is refused (`bad_parameter`, exit 6).
- Mermaid's own syntax and config carry: a `%%{init: {...}}%%` line or
  front matter's `config:`, a gantt's `excludes`, `todayMarker`, `crit`
  and `milestone`. A warning names a config key with no effect, and
  `themeVariables` under a theme other than `base`; a `click`'s link is
  not written.
- A diagram with an error in it is not drawn at all, where a chart with
  a warning still is. Each error is a line on stderr as a compiler
  writes one, `file:line:column: error: message (code)`, and the exit
  is 3. `validate` says the same and counts toward the minute only.
- An edge that passes behind a node (W0126) or a label (W0136): `validate`
  names the line to move, if one move clears it; `render` does not.

```console
$ chartshot validate - --mermaid <<'EOF'
sequenceDiagram
    Alice->>: Hello
EOF
not ok, 1 error
stdin:2:13: error: expected a participant after the arrow (E0100)
chartshot validate: The diagram has an error in it: the server found 1 error (invalid_diagram)
fix the diagram where each error points; it is not drawn while it has one
$ echo $?
3
```

A chart or a diagram: numbers to compare are a chart; steps, messages,
states, tables or structure, with no number to plot, are a diagram.
Mermaid has charts of its own (`pie`, `xychart-beta`, `sankey-beta`),
plainer than an option's: use them when the source must stay Mermaid.
A report may want both, what was measured and how it works: draw
each from its own file.

A source is read and laid out as one release of Mermaid would, and
drawn otherwise only on purpose: `chartshot capabilities` names the
release and each difference (under `diagrams`), and `chartshot skill
diagram` ends with them. What that release does is no bug here: a
subgraph's `direction` is passed over when a node in it links outside
it, in Mermaid too. Anything else drawn otherwise is one to report.

## A CSV's columns as an option: chartshot csv

```
chartshot csv FILE [-x COLUMN] [-y COLUMN,...] [--by COLUMN] [--type TYPE] [--title TEXT] [--split]
              [--every PERIOD [--mean]] [--decimal MARK] [--gaps] [-o FILE]
```

`chartshot csv data.csv -o data.json` writes an option with the
CSV's columns as its series, styled as its type's example, with
no network. FILE `-` is stdin, and may be JSON rows (`[{"month":
"Jan", "users": 120}, ...]`, or an object a line), a Markdown table or
columns lined up with spaces: no script to make a CSV of them. Without `-o` it goes to stdout; `-o`
needs no shell redirect, which command checks may stop. `-o data.png`,
`.svg` or `.txt` (`--txt` alone: stdout) draws it in the same call, as
render does; the option is then not kept.

- `--columns` draws nothing: each column as csv reads it (dates,
  numbers and unit, labels, answers on a scale, blanks), to look first.
- `--print` draws nothing: the table the chart would draw (after
  `--count`, `--mean`, `--by`, `--every`), then each column's least
  and largest and where, sum, mean, first, last. No script is needed
  to find what the data says. Both leave out a row of another length
  and name it (exit 4), where a chart is refused.
- The header row names the columns. `-x` is the column along the x
  axis, the first when not given. `-y` is the columns drawn,
  comma-separated: when not given, every one but x that holds numbers.
  A column of numbers left out for a cell that is not one (`1O`) is a
  warning, and exit 4; `--gaps` draws such cells as gaps, and
  `--missing -999` a logger's fault values, `--missing COL=START/END`
  the rows within two dates (a stuck sensor, which stderr names).
- `--type` is `line`, `bar`, `stacked-bars`, `line-stacked`,
  `bar-horizontal`, `scatter`, `pie`, `sankey`, `dependencies`, `roc`, `pr`, `parallel`, `range`, `likert`, `waterfall`, `candlestick`, `treemap`, `sparkline` or `number`: `line` along
  dates, months, years, quarters or times of day; else `bar`. A scatter
  needs numbers along x, and a pie draws one column. A sankey reads a
  row a flow: from, to, value (`-x`, `--to`, `-y`); a colour is a
  branch's, and a tree is drawn in its order. `dependencies` reads a
  row an edge (`-x`, `--to`): a square matrix, cycles red. `roc` and
  `pr` read a label (`-x`) and a score a model (`-y`), AUC or AP by
  each; `--positive NAME` where labels are not 0/1 or true/false.
  `parallel` draws a row a line across `-y`'s columns, coloured by the
  last; `--log lr,decay` names its log axes, and `--highlight 'acc >= 0.9'`
  colours those rows over the rest in grey. `range` draws each row
  from one column to another: a table of tasks, starts and ends is a
  plan's bars along the dates, with no `--type` too; `-y before,after`
  of numbers is dots joined. `--labels` writes both ends.
- A row a thing (an answer, an order): `--count` draws how many rows
  each name along x has (`--by COLUMN`, a series for each name in a
  second column); `--sum` adds up each name's rows, `--mean` averages,
  `--spread sd` (`se`, `ci`) whiskers, `--points` each row a dot;
  `--low-high` alone a bar from each one's lowest row to its highest.
  `--ranges 3,6,11` puts numbers along x in ranges; `--share` draws
  counts as percents.
  `--order Low,Medium,High` orders the names; a survey's scale orders
  itself.
- A series is drawn as its column is named, `p50_ms` as `p50 ms`;
  `--name COLUMN=NAME,...` names it otherwise; `--subtitle TEXT`;
  `--footnote TEXT` a source line at the bottom (by hand, a `graphic`
  text a line, the last at `bottom` 8, the grid raised); `--unit
  ms`, the unit where the cells have none (`COLUMN=UNIT,...`, each its own).
- `--highlight NAME` draws a series, or one series' bar, in colour and
  the rest grey, in each panel too; `--labels` writes numbers on bars and at a line's end
  (a miss's and how far), `--labels all` at every
  point; `--slide`, larger text for `-w 800 -h 450` (taller for
  panels), the size the file carries.
- `--mark 2026-03-02=v1.0` draws a line at a date or name along x,
  `START/END=outage` a band; `--mark-from COLUMN`, comments.
- `--type likert` draws a survey (a row a person, a column a
  question) as bars of shares about the middle answer; `-y Q --by
  role`, one question with a bar a role.
- `--type waterfall` floats a row a step, up or down, from the first
  row to a total.
- `--type candlestick` draws a broker's export (Open, High, Low, Close,
  Volume) as candles, the volume under them; `--rolling 20,50`, means.
- `--type treemap` draws paths split at / (du's, a header line added)
  as boxes in boxes; a row others are under is their total.
- `--type heatmap` colours a grid's cells (a matrix as the file lays it
  out, or `--count -x hour --by weekday`); `--labels`, `--share` a row's,
  `--colors red,green` gains in green. `--type calendar --count` a year
  of times a day (commits).
- `--target COLUMN|NUMBER` holds one column against what it should
  reach, `--limit` stay under (`2,8` within): misses in red; a log of
  dates is a line, stretches named; a NUMBER's in each `--split` panel,
  `temp_c=2,8` in that one's.
- `--low lo95 --high hi95`: each row's interval, whiskers on bars or a
  band about a line; with `--type bar-horizontal --target 0` (1 for a
  ratio), an A/B result's forest plot, red where all of one misses.
- A line far from 0 is drawn about its numbers; `--from-zero` keeps 0,
  `--log y` (x, xy) a log scale.
- A decimal comma's file: `--locale de` (es, fr, pt-br) writes the
  locale into the file, for 80.000 on the axis; `-w`, `-h`, `--dpr`
  and `--slide`'s size go there too, and make it the server's body:
  its series at `.option.series`.
- `--ratio errors/requests` draws a percent of another column (of the
  sums, with `--sum`); `/signups` each column of it (a cohort's weeks,
  `--type heatmap`), `/previous` each row of the one before (a funnel's
  steps); `--sort desc` orders rows by the first series.
- Dates (`2026-01-05`, `2026-01-05 08:30`, `2026-01`, `2026`, with dots
  day first, `05.01.2026`, `01.2026`, with slashes as a day past 12 says
  or `--dates month-first`; zoned times in UTC or `--tz Europe/Berlin`) put a
  line or bars on a time axis, in date order. Past 100 numbers in order
  (a training's steps) are a line on an axis of numbers, as with `--type
  line`. Else x is labels, in the file's order. `-x when:hour` (`weekday`, `month`, `year`; `--by`
  too) is a part of each time: when people work, `--count --type heatmap`;
  months' returns by year, of columns date and close, `-x date:month --by
  date:year -y close --every month --last --change --type heatmap`.
- A long table, a row for each x and name, draws a series for each
  name: `--by` names that column (found by itself when one fits), `-y`
  the column drawn, or 2 to 4 in a panel for each name, on one scale
  (`--same-scale=false`: each its own). Rows above the
  header, and a total or source under it, are left out and named.
- `--join FILE` (again for more) puts a second file's columns of numbers
  beside the first's, rows matched on x, each file read by its own date
  and number forms: `csv shares.csv --join market.csv -y Close,close
  --rebase 100`. A name both have is each's (`-y val_loss` draws all);
  stderr counts the matches.
- Cells part at commas, semicolons or tabs; a number may be
  written `1.234,5`, `$1,234.50`, `(12)` or `45%`. Its decimal mark is
  the file's (a comma between semicolons, else a point), or `--decimal
  comma` or `point`. An empty cell, `NA`, `-` or `#N/A` is a gap.
- One series is titled for its column: `--title` says what to see.
- stderr says what was read and drawn as what, first what may keep the
  chart from the file's numbers (a total that does not match, a gap),
  and when series on one axis differ in unit (%, $), or one under a
  tenth of another reads flat. `--split` then puts each in its own panel, with its own axis
  (line, bar or bar-horizontal, 2 to 12), stacked as tall as they need (the file carries
  it), or side by side if csv's `-w` and `-h` (or `--slide`) are wide;
  past four in rows, `--across N` to a row, small multiples if narrow
  (one scale; `--same-scale=false` keeps each its own); `--same-scale`
  gives them one scale.
- `--every week` (`hour`, `day`, `month`, `quarter`, `year`) sums each column
  over each period, a part one at either end left out;
  `--mean` averages. `--rolling 7` draws a 7-day mean, the numbers
  faint behind it (`15:train_loss` that column alone; in panels too;
  `ema:15` an exponential moving average).
  `--since 2026-10` and `--until` draw a window of
  the dates, the means taken over the whole file. An option past 64
  KB is refused without an account: stderr says so.

```console
$ chartshot csv - --title "Signups rose each month" -o signups.json <<'EOF'
month,free,pro
Jan,1210,184
Feb,1342,201
Mar,1503,233
EOF
signups.json
chartshot csv: line of free, pro by month (labels), 3 rows
$ chartshot validate signups.json
ok
```

Then add what a table cannot say (a band over an outage, a note on
one point) and render it. One key needs no edit of the file, nor a
script: `--set 'series[].smooth=true'` (each), `--set 'grid[0].top=118'`,
`--set 'series[pro].lineStyle.width=4'` (by name; quoted, for zsh),
on csv, render, validate and url; the value is JSON, else text. `csv new.csv --over chart.json -o
chart.json` draws new rows and keeps those edits: objects merged,
series by name, the numbers csv's.

## Which chart for the data: chartshot skill choose

Decide what the reader must see; that picks the chart. Then name the
example to start from.

| The reader must see | Draw | Start from |
|---|---|---|
| how something changed over time | a line; steps for a value that jumps; a bump chart for ranks | `line`, `line-steps`, `line-bump` |
| two times compared, item by item | a slope, or dumbbells (`csv --type range`); arrows for the change alone | `line-slope`, `range-dumbbell`, `range-arrows` |
| a plan's tasks, each from a day to a day | bars along a time axis (`csv plan.csv`) | `range` |
| the same measure for each of several groups | small multiples on one scale (`csv --split`) | `line-multiples` |
| a trend in a table cell or a line of text | a sparkline (`csv --type sparkline -d DIR`: one a column); its total as a tile, `--type number` (200 wide to its 240: `-w 240` on both) | `sparkline` |
| amounts compared | bars, sorted largest first unless the order means something (sideways, `inverse: true` on the category axis puts the first on top) | `bar`, `bar-horizontal` for long names |
| above or below zero, or a target | bars both ways from the line; a bullet for one value | `bar-diverging`, `bar-bullet` |
| how a total is reached | a waterfall | `bar-waterfall`, csv's |
| parts of one whole | a pie or donut for up to five parts read at a glance; half a donut for seats; sideways bars past five, or to compare the parts | `pie` (a donut), `pie-whole`, `pie-half`, `bar` |
| parts of several wholes, or of a whole over time | stacked bars, or stacked areas; a Marimekko when the wholes differ in size | `stacked-bars`, `line-stacked`, `marimekko` |
| answers on a scale, agree to disagree | bars stacked both ways from the middle | `bar-likert` |
| how two measures go together | a scatter; bubbles for a third | `scatter`, `scatter-groups`, `scatter-bubbles` |
| how values spread | a histogram for one set; boxplots or violins to compare sets; a beeswarm to show every point | `bar-histogram`, `boxplot`, `violin`, `scatter-beeswarm` |
| a value and the range around it | bars with error bars; a forest plot; from the low to the high alone | `bar-error`, csv's --low, `range-columns` |
| a value for each cell of a grid, or each day | a heatmap with its scale, or a calendar (`csv --type calendar`) | `heatmap-scale`, `calendar` |
| a value for each country or state | a shaded map (world, USA, europe; `itemStyle.areaColor` grey for no figure, with a `graphic` key); a tile map, a square each | `map`, `heatmap-tiles` |
| routes between places | lines, on a map or not | `map-routes`, `lines` |
| stages that narrow | a funnel | `funnel` |
| one number against its scale | a gauge; rings for a few goals side by side | `gauge`, `bar-rings` |
| where an amount goes | a sankey (`csv --type sankey` from a table) | `sankey` |
| a tree, or what takes the most room in one | a tree, a treemap, a sunburst | `tree`, `treemap`, `sunburst` |
| things and the links between them | a graph | `graph`, `graph-force` |
| many links, or their cycles (imports) | a matrix (`csv --type dependencies`) | `heatmap` |
| how well scores tell two labels apart | ROC or PR curves (`csv --type roc`, `pr`) | `line` |
| many measures of each row (a sweep's settings) | parallel lines (`csv --type parallel`) | `parallel` |
| several scores to compare as shapes | a radar | `radar` |

When it is steps, messages, states or structure, not numbers, it is a
diagram: `chartshot skill diagram`.

When it is one number, it is not a chart: write the number. A chart of
one bar, or a pie of two slices, says less than the sentence would.

Make the point. A chart is read for one thing: say it, draw it
strongest, let the rest fall back (`chartshot examples line-annotated`
does each of these):

- The title says what it shows, not what it is: "READMEs now bring
  the most signups", not "Signups by source"; the measure and its unit
  in `subtext`. The alt text says it too.
- The series the title is about in colour, the rest grey
  (`lineStyle.color` and `itemStyle.color` on each; `csv
  --highlight`). Past four lines in colour is a tangle: grey all but
  one, or a small chart each (`csv --split`).
- Name series on the chart, not in a legend: a line at its end
  (`endLabel`, `"formatter": "{a}"`), a bar by its value (`label`).
  A legend only where they cannot be (a stack, a scatter's groups);
  none for one series. Label a few points (the last, the largest).
- A goal, a limit or a trend is a `markLine` (on a scatter, `coord` to
  `coord`), a stretch of time a `markArea`, the one point worth naming
  a `markPoint`, each labelled (`csv --target`, `--mark`).
- One chart, one point: a second point is a second chart.

Make it read well:

- One y axis. Two measures on different scales are two charts, not one
  chart with an axis on each side, which makes the lines seem to agree
  or cross where the scales alone decide.
- One series is one colour. Colour every bar of a series the same,
  and do not shade bars by their size: their length already says it.
- Up to about seven series. Past that, fold the smallest into "Other"
  (`csv --top 6`), or draw several small charts.
- For series colours, leave the option's `color` out. The server draws
  the site's palette, checked to stay apart for colour-blind readers,
  and the dark theme the same hues lifted for its ground; a `color`
  list wins over a theme. Its order, on light: `#075fc9`, `#cf7e05`,
  `#189772`, `#8865f3`, `#e759a5`, `#3496d4`, `#d8312e`. To grey the
  rest, give them `itemStyle.color` and the one picked out none. To
  name one, write `palette(0)` (from 0) where a colour goes: the theme
  draws its own there, so dark still lifts it.
- A scale of values (a heatmap, a calendar) is one colour from light to
  dark. Above and below a middle is two colours with a grey middle.

## Writing an option: chartshot skill option

An option is a JSON object. Most charts need only these keys:

- `series`: a list, each with its `type` (`bar`, `line`, `pie`, ...),
  its `data`, and a `name` for the legend.
- `xAxis` and `yAxis`, for a chart on two axes: `{"type": "category",
  "data": [...labels]}` for labels, `{"type": "value"}` for numbers,
  `{"type": "time"}` for dates; its `"axisLabel": {"firstLabelContext":
  true}` names the first label's month (19 Oct, where it says 19).
- `title`: `{"text": "...", "left": 16, "top": 14}`. A title needs room
  above the plot: `grid.top` of about 64, or 80 with a `subtext`. The
  `bars-and-line` example has a title.
- `legend`: `{}` to show one, with `top`, `right` or `left` to place it;
  `"iconAsDrawn": true` draws each entry as its line is, dashes, marker
  and all.
- `grid`: the space around the plot, `{"left": 48, "right": 20, "top":
  52, "bottom": 44}`, when labels are cut off.
- `color`: the series colours, in order; one series' own is its
  `itemStyle.color`, or its own `color` on a line, bar, pie or scatter.
- `visualMap`: the colour scale of a heatmap, a calendar or a map; a
  map's region by `name` takes its own `itemStyle.areaColor` and `label`.
- `errorBar` on a bar, line or scatter series: `{"data": [[low, high],
  ...]}`, a pair a point, along the value axis (`bar-error`). `--txt`
  leaves them out.
- A label on one point: write that point's value as an object,
  `{"value": 872, "label": {"show": true}}`, among the plain numbers.
- A number or a date in a label takes a format after a colon:
  `"formatter": "{c:$,.0f}"` writes 1240.5 as $1,241, `{c:.1%}` 0.125
  as 12.5%, `{c:.2s}` 1.2k, `{b:MMM d}` a date as Jan 5, and an axis's
  `{value:$,.2s}` $1.2k. Or an object: `{"style": "currency",
  "currency": "EUR"}`. `--locale de` writes them its way, 1.240,50 €.
  The label then follows its value, where text written out does not.
- `"type": "range"` draws spans, each item `[from, to]` on a category
  axis: `"shape"` `bar` (a plan's tasks, the other axis a time axis),
  `dot` (before and after) or `arrow`. A label's `{@from:MMM d}` and
  `{@to:MMM d}` are its ends.
- `"facet": {"by": "region"}` beside a `dataset` draws the chart once
  for each of that column's values, on one scale: write one x axis, one
  y axis and the series as for one panel. `"columns": 3` is the most
  side by side, `"scales": "free"` a scale each.
- Text of two lines (`"North\nregion"` in a name, label or title) sets
  them as close as its size, 12 px apart at 12 px type, tight in CJK:
  `"lineHeight": 17` beside it (an `axisLabel`, a `label`, a title's
  `textStyle`) spaces them.
- The unit on the top number alone: `"showMaxLabel": false` in the
  value axis's `axisLabel` leaves its last number out (`showMinLabel`
  the first; `margin` sets them off the line), and on a series
  `"markLine": {"symbol": "none", "lineStyle": {"opacity": 0}, "label":
  {"position": "start", "distance": 8, "formatter": "45%"}, "data":
  [{"yAxis": 45}]}` writes it, where `max` 45 is a tick.
- Labels at values you choose: `"customValues": [0, 37, 100]` in
  `axisLabel`, and in `axisTick` for the ticks and grid lines. All draw,
  even over each other, unless `axisLabel.hideOverlap` is true.
- A release or an outage (`csv --mark`): on the series,
  `"markLine": {"data": [{"name": "v1.0", "xAxis": X}]}` a line,
  `"markArea": {"data": [[{"name": "outage", "xAxis": X1}, {"xAxis":
  X2}]]}` a band. X is a label, or a date on a time axis.
  `"label": {"formatter": "{b}"}` names a line. Along labels a line's
  band runs from point to point: on a bar series added for it, with
  `"data": []`, it covers each label's whole width.
- On a series: `"areaStyle": {}` fills under a line, `"stack": "t"`
  stacks those of one name, `"markPoint": {"data": [{"type": "max"}]}`
  marks the highest. A window of the x axis is `"dataZoom": [{"type":
  "inside", "start": 20, "end": 80}]`, in percent.
- A scatter's points draw at 0.8 opacity, and their labels with them:
  `"itemStyle": {"opacity": 1}` where a label's colour must be exact.
- Several charts in one image, a dashboard, are one option, and
  `chartshot panels a.json b.json c.json --title T -o figure.json`
  writes it from a file a chart (csv's, an example's, your own), each
  moved into a cell of a grid (`--across 3`; `-w`, `-h` the figure's
  size), with no arithmetic. By hand: `grid` is
  a list of boxes (`left`, `top`, `width`, `height`, pixels or `"50%"`);
  an axis names its box by `gridIndex`, a series its axes by
  `xAxisIndex` and `yAxisIndex`. A pie or a gauge is placed by `center`
  and `radius`; a heatmap's `visualMap` names it by `seriesIndex`;
  `title` is a list, a heading a box; and a big number is `graphic`
  text, `{"type": "text", "left": 150, "top": 300, "style": {"text":
  "1,204", "fontSize": 44}}`. Draw it at the screen's size; the
  `dashboard` example is one.

A chart that plays through steps (`--gif`: a bar race, a season round
by round) is `{"timeline": {"show": false, "axisType": "category",
"autoPlay": true, "loop": false, "playInterval": 650, "data": [...]},
"baseOption": {...}, "options": [{...}, ...]}`: the chart in
`baseOption`, and what changes at each step (a series' `data`, a
`graphic`'s text) in `options`, one a name in `data`. Without
`autoPlay` the first step alone plays; the last option given again
holds the end longer. Start from `chartshot examples bar-race`.

A theme is not a key of the option: it is `--theme NAME` on render,
validate and url (`dark` among ten; `chartshot capabilities` lists
them). An option's own colours win over its theme's, so to take a
theme's colours leave out the ones the option sets: `color`,
`backgroundColor`, a series' `itemStyle` colours, a `visualMap`'s. The
examples set their own, but for `themes`, which is one chart to draw
with each `--theme`.

`chartshot capabilities` lists the keys the server reads at the top of
an option (`--keys PATH` those of any object in it, `--keys
'series[type=bar].label'`), its themes, and what does not
draw here, which is current. Among them: what shows
only on hover, click or drag (tooltips, emphasis, brushing); a formatter that is a
function (a template string such as `"{b}: {c}"` works, and in a label
`{@column}` prints a dataset column by its name); a map not among its `maps`; and in a
PNG, characters its fonts lack (emoji, Arabic; CJK in a diagram): boxes, and a
warning (an SVG draws them in its viewer's fonts, a chart's alike in a
browser, Preview or a slide; `validate --svg` checks as for one).

An option written as JavaScript for the reference: make it JSON
(`JSON.stringify(option)`: quoted keys, no comments, trailing commas or
functions), and its keys carry as they are. `validate` names each key
not read by its path, which is also how to learn what a series, a
label or a `markPoint` takes. A formatter function becomes a template
(`"{b}: {c:,}"`; an axis's `"${value}"`, a time axis's `"{d} {MMM}"`), or
on one point its text: `{"value": 1200, "label": {"show": true,
"formatter": "1,200"}}`. A custom series becomes `graphic` shapes
(`rect`, `circle`, `line`, `polygon`) or a `markArea`; a map of its
own outline becomes `world`, `USA` or `europe` (as `map`), or a tile
map (`heatmap-tiles`).

Without an account an option holds up to 40,000 values, more than 600
pixels can show: sum or sample them first.

## When it fails: chartshot skill errors

Each error has a `code` that never changes meaning; branch on it, and
read the `detail`, which says what was wrong in the server's words.

| Code | Exit | What to change |
|---|---|---|
| `invalid_json` | 3 | the option is not JSON; the CLI gives the line and column |
| `invalid_csv` | 3 | the CSV is not a table, or a column drawn holds a cell that is not a number; the CLI gives the line |
| `invalid_option` | 3 | a warning of severity `error`: fix the option where it points |
| `invalid_diagram` | 3 | the diagram has an error, and is not drawn: fix it at each line and column given; or it is empty, or not text |
| `bad_parameter` | 6 | a size, ratio, theme, format or background is wrong; the detail names it and what it may be |
| `option_too_large` | 6 | the option is larger than the plan takes: `chartshot thin` cuts its lines; sum bars into fewer |
| `option_too_complex` | 6 | more values, or deeper nesting, than the plan takes |
| `canvas_too_large` | 6 | width times height times the ratio squared is past the plan's pixels: draw smaller, or as an SVG for print |
| `too_many_nodes` | 6 | a force graph with more nodes than the plan draws |
| `render_too_large` | 6 | the chart needs more memory than a render has: draw it smaller |
| `render_timeout` | 6 | the chart took too long to draw: fewer points, or a simpler type |
| `link_too_long` | 6 | the option is too large for a link: `chartshot render` it instead |
| `rate_limited` | 7 | too many too fast: wait `retryAfter` seconds |
| `quota_exhausted` | 7 | none left for now: wait `retryAfter` seconds (it may be minutes) |
| `overloaded` | 9 | the server is busy: try again in a moment |
| `render_failed` | 9 | the server could not draw it, its own fault: try again, and give the request id with a bug |
| `network` | 9 | no answer: the network, or the server, is down |
| `bad_answer` | 9 | what came back was not the server's: a proxy's page, a redirect |
| `usage` | 1 | the call was wrong; the error names the near misses |
| `unreadable_input` | 2 | the option's or the diagram's file could not be read |
| `unwritable_output` | 2 | the image's or the skill's file could not be written: the directory, its permissions, or a link where the skill goes; or stdout: a full disk |
| `strict_refusal` | 5 | warnings under `--strict`: fix them, or drop `--strict` |
| `not_asked` | the stop's | a render of several stopped before this input: fix what stopped it, and run again with `--changed` |
| `unauthorized` | 8 | a key the server does not hold: correct it, or send none |
| `key_over_http` | 8 | a key would go over plain http to another machine: use https, or unset the key |
| `credentials_unsafe` | 8 | the credentials file is open to other users: the error gives the command that fixes it |
| `credentials_unreadable` | 8 | the credentials file is not chartshot's JSON: fix it, or remove it |

```console
$ chartshot render option.json -w 99999 -o big.png
chartshot render: A parameter is wrong: width is a whole number of pixels, from 16 to 8192 (bad_parameter)
see https://charts.littleguy.dev/docs/errors#bad_parameter
request ...
$ echo $?
6
```

A code this chartshot has never heard of is placed by its HTTP
status: 401 and 403 are exit 8, 429 is 7, another 4xx 6, the rest 9;
its code is the server's, or `http_` and the status (`http_404`)
when it gave none. `CHARTSHOT_URL` points chartshot at
another server (a dev server); a failure to reach it says it is set.

## The JSON report: chartshot skill json

With `--json` a command prints one JSON object on one line of stdout,
and nothing on stderr; the warnings and the error are in the object.

```console
$ chartshot validate --json - <<'EOF'
{"xAxis": {"type": "category", "data": ["a", "b"]}, "yAxis": {},
 "series": [{"type": "bar", "data": [1, 2], "itemStyle": {"color": "#zz"}}],
 "bogus": 1}
EOF
{"chartshot":1,"command":"validate","exit":4,"outputs":[],"warnings":[{"severity":"warning","path":"series[0].itemStyle.color","message":"'#zz' is not a recognised colour","code":"W1003"},{"severity":"warning","path":"bogus","message":"unknown key ignored","code":"W1001"}],"renderMs":null,"error":null,"description":"Bar chart, 2 bars: highest b 2, lowest a 1."}
```

Seven fields are always there:

- `chartshot`: the object's version, 1. A field is added, and never
  renamed or removed, without it changing.
- `command`, and `exit`: the process's exit status.
- `outputs`: each file written, with its `path`, `format`, `bytes`,
  `width`, `height` and `pixelRatio`; as text, `columns` and `rows`;
  `description`, the server's words for what was drawn.
  Empty when none was. The option `csv -o` writes has the format
  `json`, and 0 for its size.
- `warnings`: each with `severity`, `path`, `message` and `code`, and
  `series`, the name of the one it is in; a diagram's has `line` and
  `column`, and an empty `path`.
- `renderMs`: how long the server took to draw, or null.
- `error`: null, or `code`, `title`, `detail`, `hint` (what to do next),
  `status` (the HTTP status, 0 when no answer came), `retryAfter`
  (seconds, 0 for none), `docs` (the page on the code) and `requestId`.

Some commands add their own: `validate` adds `description`, what it
draws; `url` adds `url`, `description`, and `markdown` or `html` (and `darkUrl`);
`examples` adds `examples`, and with a name `option`, or a diagram's
`source`; `render --txt` with no `-o` adds `chart` (a diagram's
`diagram`), the text, and writes no file; `capabilities`
adds `capabilities`, the server's answer as it came; `skill` adds
`guide`, the text printed, or with `--install` `installed`, the path;
`version` adds `build`; `help` adds `commands` and `exits`; `csv`
adds `notes`, what its stderr says (`--style` too), and its warnings'
`path` is a column it left out; `csv --columns` adds `columns`. Any
command adds `newer`, its `version` and `upgrade`, when a newer
chartshot is out.

A `render` or `validate` of several adds `inputs`, a row for each in
the order given: `input`, `result` (`drawn`, `checked`, `unchanged`,
`failed` or `not_asked`),
`exit` (its own), `output` (the image's file, or ""), `why` (if
unchanged), `warnings` and
`error`. Each of `outputs` and `warnings` has its `input` too, and
`error` is the worst input's, its detail led by the input's name.
`--sheet` adds `sheet`, the page's path.

## This guide: chartshot skill

`chartshot skill` prints the guide up to its first part: what holds for
every command. `chartshot skill TOPIC` prints one part, and several
names several (`chartshot skill render url`); `--all` prints it all.
Built into chartshot, it is always the guide to the one installed.

`chartshot skill --install DIR` writes `DIR/chartshot/SKILL.md` for an
agent's skills directory (`~/.claude/skills`, `~/.agents/skills`): a
stub that has the agent run `chartshot skill`, never a copy, so an
upgrade leaves no old guide behind. When `DIR/chartshot` is a link
(Homebrew's caveats make one), it writes nothing and exits 2, naming
where it points, which already reaches the install's own copy.

```console
$ chartshot skill --install skills
skills/chartshot/SKILL.md
```
