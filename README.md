# chartshot

The command line for [charts.littleguy.dev](https://charts.littleguy.dev): a
chart described in JSON in, a PNG or SVG out. It is a client of that API and
never draws a chart itself, so the limits and the plans live in one place.

It is being built. Today it has eight commands:

    chartshot render     a chart's option in, a PNG or SVG file out
    chartshot validate   what is wrong with an option, nothing drawn
    chartshot url        the link that draws a chart wherever it is opened
    chartshot examples   a working option for each type of chart, to start from
    chartshot capabilities
                         what the server draws, what it does not, each plan's limits
    chartshot skill      the guide for AI agents, built in; --install DIR for a skill
    chartshot version    the version and the build
    chartshot help       the commands, what one does, and the exit statuses

For example:

    chartshot examples bar > option.json
    chartshot render option.json -o chart.png
    chartshot render - -o chart.svg < option.json
    chartshot render option.json -o - > chart.png
    chartshot validate option.json
    chartshot url option.json --markdown

Every command takes `--json`, for one JSON object on stdout in place of text,
and each exit status has one meaning that never changes (`chartshot help`
lists them).

Coming: `skill`, the guide for AI agents that is compiled into the binary.

## Build

Needs Go 1.26.11 or newer; an older Go fetches it by itself.

    make build    bin/chartshot
    make test     the tests, with the race detector
    make tools    install staticcheck and govulncheck at the pinned versions
    make ci       gofmt, go vet, staticcheck, govulncheck, the tests, the build
    make examples SITE=<path>
                  rewrite the built-in examples from the site's repo (needs Zig)

## Licence

Apache-2.0. See LICENSE and NOTICE.
