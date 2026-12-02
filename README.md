# chartshot

The command line for [charts.littleguy.dev](https://charts.littleguy.dev): a
chart described in JSON in, a PNG or SVG out. It is a client of that API and
never draws a chart itself, so the limits and the plans live in one place.

It is being built. Today it has two commands:

    chartshot version    the version and the build
    chartshot help       the commands, or what one does

Coming: `render`, `validate`, `url`, `examples`, and `skill`, the guide for AI
agents that is compiled into the binary.

## Build

Needs Go 1.26.11 or newer; an older Go fetches it by itself.

    make build    bin/chartshot
    make test     the tests, with the race detector
    make tools    install staticcheck and govulncheck at the pinned versions
    make ci       gofmt, go vet, staticcheck, govulncheck, the tests, the build

## Licence

Apache-2.0. See LICENSE and NOTICE.
