# Changelog

What changed in each release, for someone deciding whether to take it.
The release workflow publishes a version's section as that release's
notes, and will not publish a version without one (RELEASING.md).

## [Unreleased]

Nothing yet.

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
