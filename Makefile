# chartshot: build, test and the gate every change passes.
#
#   make build   bin/chartshot, with the version and commit linked in
#   make test    the tests, with the race detector
#   make test-next
#                the tests under the next Go minor (GO_NEXT, below)
#   make ci      the gate: gofmt, go vet, staticcheck, the complexity check,
#                govulncheck, the tests
#   make complexity
#                no function over cognitive complexity 25 but the baseline's
#                (scripts/complexity.sh)
#   make tools   install the three tools the gate needs, at the versions below
#   make live    the contract test against the live API (by hand: renders)
#   make record  rewrite internal/api/testdata from the live API (ONLY=
#                mcp_tools,capabilities: those answers alone)
#   make dist VERSION=0.1.0
#                the six release archives and checksums.txt in dist/, as
#                the release workflow makes them (RELEASING.md)
#   make examples
#                rewrite internal/examples/data from the live server's
#                examples (by hand, never in CI)
#   make markfoot
#                the foot that keeps the server's mark at a sparkline's
#                bottom right, beside csv's, at each size (by hand)
#   make fuzz [FUZZTIME=30s]
#                each fuzz target in turn for FUZZTIME (their seeds run in
#                make test, as every test does)

INFO := github.com/kmoneil/chartshot-cli/internal/buildinfo

# The version is the nearest tag, as `git describe` puts it; the commit is
# HEAD's. Outside a git checkout, or before the first commit, both are empty
# and the binary says what the Go toolchain recorded instead (`chartshot dev`).
# `make build VERSION=1.2.3` sets one by hand.
VERSION ?= $(shell git describe --tags --match 'v*' --dirty 2>/dev/null)
COMMIT  ?= $(shell git rev-parse --short=7 HEAD 2>/dev/null)

LDFLAGS := -s -w -X '$(INFO).version=$(VERSION)' -X '$(INFO).commit=$(COMMIT)'

# Pinned, so the gate does not change under a commit that changed nothing.
STATICCHECK_VERSION := v0.7.0
GOVULNCHECK_VERSION := v1.6.0
GOCOGNIT_VERSION    := v1.2.1

TOOLS := \
	honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION) \
	golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) \
	github.com/uudashr/gocognit/cmd/gocognit@$(GOCOGNIT_VERSION)

.PHONY: build test test-next ci fmt fmt-check vet lint complexity vuln unnamed tools clean examples live record warncheck warndiff markfoot dist fuzz

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/chartshot ./cmd/chartshot

test:
	go test -race ./...

# The tests under the next Go minor too. go.mod's Go is the floor, and a
# `go install` with a newer one builds with that: 1.27 moved where
# encoding/json reports a syntax error, which broke chartshot built with
# it and not the gate. GOTOOLCHAIN fetches it once, checksummed, into the
# module cache. Pinned to a release, as the tools are; CI's "next" job
# runs this target, so this line is the one to move when a minor ships.
GO_NEXT := go1.27.4

test-next:
	GOTOOLCHAIN=$(GO_NEXT) go test -race ./...

ci: fmt-check vet lint complexity vuln unnamed test build

# go test -fuzz takes one target at a time, so each package's FuzzX are
# found and run in turn. A failing input lands in the package's
# testdata/fuzz/FuzzX/, which go test then runs: fix the code, and keep
# the input as a seed (f.Add) or a test of its own.
FUZZTIME ?= 30s

fuzz:
	@set -e; for pkg in $$(go list ./...); do \
		for target in $$(go test -list '^Fuzz' $$pkg | grep '^Fuzz' || true); do \
			echo "== $$pkg $$target"; \
			go test $$pkg -run '^$$' -fuzz "^$$target\$$" -fuzztime $(FUZZTIME); \
		done; \
	done

# gofmt is the one of the Go that builds here, the toolchain go.mod asks
# for, not whichever is first on PATH: an older gofmt aligns a map's
# values otherwise, so a file passed here and failed CI's check.
GOFMT = "$$(go env GOROOT)/bin/gofmt"

fmt:
	$(GOFMT) -w .

# gofmt -l exits 0 whatever it finds, so the list itself is the check.
fmt-check:
	@out="$$($(GOFMT) -l .)"; if [ -n "$$out" ]; then \
		echo "not gofmt'd (run make fmt):"; echo "$$out"; exit 1; fi

# The name of the library whose options the server reads is in no file,
# file name or commit message: chartshot calls it the reference.
unnamed:
	sh scripts/unnamed.sh

# Windows too: its code (the credentials file's ACL) and its tests are
# compiled and checked here, though they run only on Windows. And 32-bit
# Linux (386, arm), which `go install` builds for and no release does:
# an int there is 32 bits, and a constant past it stopped the build (t93).
vet:
	go vet ./...
	GOOS=windows go vet ./...
	GOOS=linux GOARCH=386 go vet ./...
	GOOS=linux GOARCH=arm go vet ./...
	go vet -tags live ./internal/live

lint:
	staticcheck ./...
	GOOS=windows staticcheck ./...
	staticcheck -tags live ./internal/live

# Cognitive complexity (gocognit) over 25, outside the tests, fails it but
# for the functions scripts/complexity.baseline names; the script says how.
complexity:
	sh scripts/complexity.sh

vuln:
	govulncheck ./...

tools:
	@set -e; for t in $(TOOLS); do echo "go install $$t"; go install "$$t"; done

# The built-in examples, which stand in when the server cannot be asked,
# are the server's (GET /v1/examples), written out as files that are
# committed; the diff is the review. CHARTSHOT_URL names another server.
examples:
	go run ./tools/genexamples

# Named outright, never through a variable: an empty one must not be able to
# widen what this removes.
clean:
	rm -rf bin dist coverage.out coverage.html

# The contract test against the live API, or CHARTSHOT_URL's server: by
# hand, never in ci. It records a fresh set of answers beside the
# committed ones, compares their shapes, and validates every example.
# A field gone or changed fails it; a new one is logged (-v shows it).
# It costs eleven renders of the day's hundred; the rest are validates and
# refusals, which count toward the minute only. About three minutes.
live:
	@dir="$$(mktemp -d)" && trap 'rm -rf "$$dir"' EXIT && \
	CHARTSHOT_RECORD_OUT="$$dir" sh scripts/record.sh && \
	CHARTSHOT_RECORDED="$$dir" go test -tags live -count=1 -v -timeout 10m ./internal/live

# Rewrites internal/api/testdata from the live API, for when the server
# changed on purpose; the diff is the review. Eleven renders.
record:
	sh scripts/record.sh $(if $(ONLY),--only $(ONLY))

# Every shape csv writes, from scripts/warncheck's files and at four
# sizes, validated against the live server or CHARTSHOT_URL's: by hand,
# never in ci. All the server says of them goes to
# scripts/warncheck/warnings.txt, which is committed; the diff is the
# review. About 280 validates, which count toward the minute only: ten
# minutes against the live server, a minute against one run locally.
warncheck:
	sh scripts/warncheck.sh

# What a change to csv does to what the server says of the charts it
# writes: each shape of scripts/warncheck/cases, and of CASES's files
# (written as that one is), drawn by the working tree and by BASE, a
# commit (HEAD when not given). Those written differently are validated
# by both, and only what the server says otherwise is printed, a line
# gone as - and one new as +. By hand, never in ci; it fails (Error 1)
# when a line is new, and Error 2 is a run that could not be made.
warndiff:
	sh scripts/warndiff.sh -b "$(or $(BASE),HEAD)" scripts/warncheck/cases $(CASES)

# The least foot that keeps the server's mark at a sparkline's bottom
# right, at each size and ratio, beside the foot csv keeps (markFoot): by
# hand, never in ci, after the server changes its mark. It fails where
# csv keeps less. Keyless, so each tile counts toward the day's hundred
# on the live server: there, give SIZES and RATIOS a few.
markfoot:
	sh scripts/markfoot.sh

# The release archives, as the release workflow makes them. VERSION is the
# nearest tag unless given; RELEASING.md says what to check in them.
dist:
	@test -n "$(VERSION)" || { echo "usage: make dist VERSION=0.1.0"; exit 2; }
	sh scripts/dist.sh "$(patsubst v%,%,$(VERSION))"
