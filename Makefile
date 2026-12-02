# chartshot: build, test and the gate every change passes.
#
#   make build   bin/chartshot, with the version and commit linked in
#   make test    the tests, with the race detector
#   make ci      the gate: gofmt, go vet, staticcheck, govulncheck, the tests
#   make tools   install the two tools the gate needs, at the versions below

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

.PHONY: build test ci fmt fmt-check vet lint vuln tools clean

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

vet:
	go vet ./...

lint:
	staticcheck ./...

vuln:
	govulncheck ./...

tools:
	@set -e; for t in $(TOOLS); do echo "go install $$t"; go install "$$t"; done

# Named outright, never through a variable: an empty one must not be able to
# widen what this removes.
clean:
	rm -rf bin dist coverage.out coverage.html
