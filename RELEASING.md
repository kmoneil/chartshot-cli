# Releasing

A tag is the release. Pushing `v0.1.0` runs `.github/workflows/release.yml`:

1. the gate again, on the tagged commit: `make ci` on Linux, the tests on
   Windows (and on macOS, once GitHub has macOS arm64 runners to spare
   again: see `ci.yml`); and the check that the binary says the tag, and
   that CHANGELOG.md has a section for it;
2. the six archives, from `scripts/dist.sh`, with `checksums.txt`;
3. build provenance for each archive, and the GitHub release, with the
   tag's section of CHANGELOG.md as its notes.

None of that can be withdrawn once someone has fetched it, which is why
the steps below are in this order.

## Before you tag

1. **`main` is green.** The release checks the tagged commit again rather
   than trusting an earlier run, but a red there is a tag already public.
2. **CHANGELOG.md has a section for the version**, `## [0.1.0] - <the day
   you tag>`, saying what changed for someone deciding whether to take it.
   The release publishes it as the notes and stops without it.
   `sh scripts/notes.sh 0.1.0` prints what it will publish.
3. **The archives build here:** `make dist VERSION=0.1.0` writes them and
   `checksums.txt` to `dist/`, and runs the one for this machine, which must
   say the version.
4. **Nothing else names the version.** The README's install lines carry
   none (`--pattern`, `@latest`), so CHANGELOG.md is the only file a release
   changes.
5. **The built-in examples are the server's.** `make examples` rewrites
   them from it; commit any change first, so the fallback a release
   carries for when the server cannot be asked is the server's of that day.

To try a change to the workflow before a tag depends on it,
`gh workflow run release.yml` runs it on `main` as version 0.0.0-dryrun:
everything but the provenance and the release, with the archives kept as
the run's artifact for a week.

## Cutting it

```console
$ git switch main && git pull
$ $EDITOR CHANGELOG.md        # Unreleased becomes the new version, dated today
$ git commit -am "CHANGELOG: 0.1.0" && git push
$ git tag v0.1.0
$ git push origin v0.1.0
```

The workflow reads CHANGELOG.md from the tagged commit, so the tag goes on
after the changelog's commit, not before it.

A tag with a pre-release part, as `v0.2.0-rc.1`, is published as a
prerelease, which `releases/latest` and `@latest` pass over.

## After

`.github/workflows/release-check.yml` runs when the release ends well. On
each of the six systems (five for now: darwin/arm64 is checked by hand,
below) it downloads the archive as a user would, checks
its checksum and `gh attestation verify`, unpacks it, checks that
`chartshot version` says the tag, and draws a chart on the live API: six
renders. A second job runs `go install ...@v0.1.0` with the runner's own Go
and checks its version too. For any release, by hand:

```console
$ gh workflow run release-check.yml -f tag=v0.1.0
```

And on this machine, which for now is the only check of darwin/arm64:
`release-check.yml` leaves it out while GitHub is short of macOS arm64
runners (`ci.yml` says when it goes back):

```console
$ gh release download v0.1.0 --repo kmoneil/chartshot-cli --pattern 'chartshot_*_darwin_arm64.tar.gz' --pattern checksums.txt
$ shasum -a 256 -c --ignore-missing checksums.txt
$ gh attestation verify chartshot_0.1.0_darwin_arm64.tar.gz --repo kmoneil/chartshot-cli
$ tar -xzf chartshot_0.1.0_darwin_arm64.tar.gz
$ chartshot_0.1.0_darwin_arm64/chartshot version
```

A red release check does not unpublish anything: the release is out, and
the red says what someone on that system meets. Fix it in a patch release.

## Homebrew and Scoop

Once the release is published, its `announce` job (`announce.yml`) sends
`chartshot-released` to kmoneil/homebrew-tap and kmoneil/scoop-bucket. Each
runs its `bump-chartshot.yml`: it rewrites `chartshot.rb` or
`bucket/chartshot.json`, re-derives every digest from the archive it
downloads, checks each archive's build provenance against this repository's
`release.yml`, installs the result (brew on macOS, Scoop on Windows) and
checks that it says the tag, and only then moves its `main`. A pre-release
is not announced, and a bump never moves either one back to an older tag.

The dispatch needs the `TAP_CHART_SHOT` secret here: a fine-grained token
for the tap and the bucket alone, with Contents: read and write. Without it,
or if it is refused, `announce` goes red with the command that does the same
by hand:

```console
$ gh workflow run announce.yml -f tag=v0.1.0
$ gh workflow run bump-chartshot.yml --repo kmoneil/homebrew-tap -f tag=v0.1.0
```

A red `announce` does not mean the release is bad. It means `brew install`
or `scoop install` still gets the previous one.

## The server's number

The server names the current release in a `Chartshot-Cli-Release` header
on each answer. A release of chartshot older than that says so on stderr,
once a day, with the upgrade for the way it was installed (`brew upgrade
chartshot`, `scoop update chartshot`, `go install ...@latest` or the
release page). The server's number is set by hand, in the server, and no
step here moves it.

Once Homebrew and Scoop have the release (both bumps green, or run by hand
as above), ask for the server's number to move to it, and for the server
to be deployed. Not before: until the tap has it, `brew upgrade chartshot`
upgrades nothing, and the line that tells users to run it sends them
nowhere. A pre-release is never the server's number, as it is never
announced.

Then check that the server says it:

```console
$ curl -s -o /dev/null -D - https://charts.littleguy.dev/v1/capabilities | grep -i chartshot-cli-release
Chartshot-Cli-Release: 0.1.0
```

And that the release before says it is behind, once it has heard from the
server (any command that asks it, as `capabilities --fresh`):

```console
$ chartshot_0.0.9_darwin_arm64/chartshot capabilities --fresh > /dev/null
$ chartshot_0.0.9_darwin_arm64/chartshot version
```

## What ships

| Archive | Holds |
| --- | --- |
| `chartshot_<version>_linux_amd64.tar.gz`, `..._linux_arm64.tar.gz` | `chartshot`, LICENSE, NOTICE, README.md |
| `chartshot_<version>_darwin_amd64.tar.gz`, `..._darwin_arm64.tar.gz` | the same |
| `chartshot_<version>_windows_amd64.zip`, `..._windows_arm64.zip` | `chartshot.exe` and the same three |
| `checksums.txt` | the SHA-256 of each archive |

Each archive holds one directory named for itself, so unpacking one
scatters nothing. Each binary is built with no cgo and `-trimpath`, with
the version and the commit linked in (`make build`).

## Which number

While the version starts with 0: a change that breaks a script that uses
chartshot moves the minor number, and anything else the patch. A script
reads the exit status, the `--json` report and the flags; a change to the
meaning of an exit status, a field gone from the report or of another
kind, or a flag removed, breaks it. A new command, flag or field does not.
