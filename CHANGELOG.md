# Changelog

What changed in each release, for someone deciding whether to take it.
The release workflow publishes a version's section as that release's
notes, and will not publish a version without one (RELEASING.md).

## [Unreleased]

Nothing yet.

## [0.2.2] - 2026-12-02

One fix, found by fuzzing: a `Retry-After` past 2^31 seconds, as a date
or a number, no longer overflows the wait.

### Fixed

- A `Retry-After` from the server, or a proxy in front of it, that named
  a date centuries out or more than about 9.2 billion seconds overflowed
  the wait: the `--json` report's `retryAfter` came out negative, and on
  a 429 or a 503 a large enough number was taken for a wait of under a
  second and asked again. A wait is read as at most 2^31 seconds (about
  68 years) now, as a cache's max-age already was. Found by fuzzing.

## [0.2.1] - 2026-12-02

Fixes only. `csv --every` summed or averaged values under a millionth
wrongly, to 0 at worst; `chartshot mcp` ran a tool sent to it as a
notification, spending a chart, and held a signal while it waited for
a message; and built with Go 1.27, chartshot placed some JSON errors in
the wrong column. Two calls that did nothing useful are usage errors
now (exit 1): `csv -y` naming a column twice, and
`url --strict --no-check`.

### Fixed

- Built with Go 1.27, chartshot placed a stray character that is not
  ASCII in an option one to three columns past it (`{"a": é}` said
  column 8, not 7): 1.27's JSON decoder reports such an error after the
  character's last byte, where 1.26 reported it after its first. It is
  placed at its own column under either. A bad escape in a string,
  which 1.27 reports after the whole `\uXXXX` (sometimes partway into
  a character) and quotes, is placed at its backslash. The release
  builds use Go 1.26 and were never affected; `go install` with 1.27
  was. Found by fuzzing under 1.27.
- `chartshot mcp` stopped on Ctrl-C or SIGTERM only once its client sent
  another message or closed stdin: a signal while it waited for one was
  held until then. It ends the session at once now.
- A CSV whose header held control characters, such as a terminal's
  escape sequences, had them written raw to stderr in the hint that
  lists its columns and in the lines on what was drawn. They are written
  out (`\x1b`) there now, as everywhere else chartshot quotes a file's
  text.
- `csv --every` rounded each period to six decimal places at most, so
  values under a millionth came out wrong or as 0: a week of 1e-7 a day
  summed to 1e-6, not 7e-7, and averaged to 0. A sum keeps the places of
  its cells now, and an average four figures however small.
- `csv -y` naming a column twice (`-y pro,free,pro`) drew it twice, as
  two series of one name. It is a usage error now.
- `url --strict --no-check` printed the link and exited 0: --strict
  refuses a link the server warns about, and --no-check asks the server
  nothing, so --strict did nothing. The pair is a usage error now.
- `chartshot mcp` ran a `tools/call` sent as a notification, with no
  id: `render_chart` drew the chart, one of the day's, and no one was
  answered. A notification runs nothing now.

## [0.2.0] - 2026-12-02

`chartshot csv` makes the option from a CSV's columns, so a table is
never typed out as JSON: in panels for series of far-apart sizes, and
summed by week or month for a long file.

- `chartshot csv FILE` prints an option with a CSV's columns as
  its series, ready for `validate` and `render`: `-x` and `-y` pick the
  columns, `--type` the form (line, bar, stacked bars or areas,
  horizontal bars, scatter, pie), and dates go on a time axis. Every
  "chart this CSV" task had an agent type the table out as JSON; a long
  one cost it the whole file twice. `-o FILE` writes the option with
  no shell redirect. A column left out for a cell that is not a number
  is named on stderr, and a column asked for with one is an error at
  its line (`invalid_csv`, exit 3). stderr says, too, when one series
  is under a tenth of another and would read flat on their one axis,
  and when the option is past the 16 KB the server takes without an
  account.
- `chartshot csv --split` puts each series in its own panel, one above
  the next, each with its own axis, for columns whose sizes are far
  apart (visits and signups), and stderr gives the height to render it
  at. An agent given a year of daily visits and signups built the two
  panels by hand, retyping the 365 rows twice.
- `chartshot csv --every week` (or `day`, `month`, `quarter`, `year`)
  sums each column over each period of the dates along x, and leaves
  out a part period at either end, whose sum would read as a dip;
  `--mean` averages each period instead, and keeps them. Agents given
  a year of days reached first for awk or python to sum them by week,
  and their command checks refused both; a long file is also past the
  16 KB the server takes without an account until it is summed.
- A CSV not in UTF-8 is refused at its line, with how to save it as
  UTF-8: Excel's plain "CSV" is in the Windows code page, and a column
  named Città would have been drawn as Citt�. The fuzz tests found it.

Fixed, found while writing the fuzz tests new in this release (`make
fuzz`), whose targets now check both:

- An HTML page in place of the server's answer, as a proxy sends, with
  letters such as İ or Ⱥ before its `<title>` was quoted from the wrong
  place, or with enough of them stopped chartshot with a panic. Only
  A to Z are lowercased to find the title now, so nothing moves.
- A Cache-Control max-age too large for a duration overflowed into a
  nonsense time to keep the server's capabilities. Past 2^31 seconds
  it is taken as 2^31, as RFC 9111 has a cache do.

## [0.1.1] - 2026-12-02

Homebrew and Scoop install chartshot, and an `--install` of the skill
no longer writes into Homebrew's copy.

- Homebrew, on macOS and Linux: `brew install kmoneil/tap/chartshot`.
  Scoop, on Windows: `scoop bucket add kmoneil
  https://github.com/kmoneil/scoop-bucket`, then `scoop install
  kmoneil/chartshot`. Each installs the agent skill too, and each
  release moves both, after checking every archive's checksum and build
  provenance.
- `chartshot skill --install DIR` refuses `DIR/chartshot` when it is a
  link (a junction on Windows), and names what it points to, rather
  than write into it. Homebrew's caveats link `~/.claude/skills/chartshot`
  and `~/.agents/skills/chartshot` to the skill in its keg, and an
  `--install` there replaced the keg's file with this binary's. Exit 2,
  `unwritable_output`, as before for a skill that cannot be written.
- The guide for agents (`chartshot skill`) says to keep the option in a
  file beside its image, written with the agent's file-writing tool:
  each agent tested first wrote it as a shell heredoc, which its own
  command checks stopped. Its loop now gives the size flags, `-w`, `-h`
  and `--dpr`, which agents otherwise looked up in `chartshot help
  render` or left at 600 by 400.

## [0.1.0] - 2026-12-02

The first release. chartshot draws a chart described in JSON (its option:
the series, the axes, the title) through charts.littleguy.dev, and says
what the server would leave out of it, and where, before anything is
drawn.

- `chartshot render`: a PNG or SVG file from an option. Several at once
  into a directory with `-d DIR`, paced to the plan's limit so that none
  is refused for going too fast; `--changed` draws only those whose image
  is older than its option.
- `chartshot validate`: what the server would leave out, at its path in
  the option, with nothing drawn.
- `chartshot url`: the chart as a link that draws it wherever it is
  opened, for a README, an issue or a page (`--markdown`, `--html`).
- `chartshot examples`: a working option for each kind of chart, built
  in, to start from.
- `chartshot capabilities`: what the server draws, what it does not, and
  each plan's limits.
- `chartshot skill`: the guide for AI agents, built in; `--install DIR`
  writes it as a skill.
- `chartshot mcp`: the same work as tools for an agent whose client starts
  MCP servers: `render_chart`, `validate_chart` and `chart_reference`.
- Every command takes `--json`, for one JSON object of a fixed shape, and
  exits with a status that has one meaning: 0 drawn, 4 drawn with
  warnings, and 1 to 9 apart from 4 for what went wrong (`chartshot help`
  lists them).
- A key, once accounts open, is `CHARTSHOT_KEY` or a credentials file.
