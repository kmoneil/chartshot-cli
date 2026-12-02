# chartshot: build, test and the gate every change passes.
#
#   make build   bin/chartshot, with the version and commit linked in
#   make test    the tests, with the race detector
#   make ci      the gate: gofmt, go vet, staticcheck, govulncheck, the tests
#   make tools   install the two tools the gate needs, at the versions below
#   make examples SITE=path
#                rewrite internal/examples/data from the site's repo (needs
#                Zig and the site; by hand, never in CI)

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

TOOLS := \
	honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION) \
	golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

.PHONY: build test ci fmt fmt-check vet lint vuln tools clean examples

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/chartshot ./cmd/chartshot

test:
	go test -race ./...

ci: fmt-check vet lint vuln test build

fmt:
	gofmt -w .

# gofmt -l exits 0 whatever it finds, so the list itself is the check.
fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then \
		echo "not gofmt'd (run make fmt):"; echo "$$out"; exit 1; fi

# Windows too: its code (the credentials file's ACL) and its tests are
# compiled and checked here, though they run only on Windows.
vet:
	go vet ./...
	GOOS=windows go vet ./...

lint:
	staticcheck ./...
	GOOS=windows staticcheck ./...

vuln:
	govulncheck ./...

tools:
	@set -e; for t in $(TOOLS); do echo "go install $$t"; go install "$$t"; done

# The examples are the site's (its app/examples.zig), read by Zig and
# written out as files that are committed; the diff is the review.
examples:
	@test -n "$(SITE)" || { echo "usage: make examples SITE=<the site's repo>"; exit 2; }
	go run ./tools/genexamples -site "$(SITE)"

# Named outright, never through a variable: an empty one must not be able to
# widen what this removes.
clean:
	rm -rf bin dist coverage.out coverage.html
