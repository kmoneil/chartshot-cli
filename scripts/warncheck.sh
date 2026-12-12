#!/bin/sh
# Draws every shape chartshot csv writes, from the files in
# scripts/warncheck (its cases file lists them), validates each against
# the server, and writes all the server says of them to
# scripts/warncheck/warnings.txt, which is committed: the diff is the
# review. A line new there is a chart csv writes that the server now says
# is not drawn as asked, from a change to csv or to the server; a line
# gone is one that draws clean now.
#
#   scripts/warncheck.sh [BASE_URL]
#
# BASE_URL defaults to CHARTSHOT_URL, then to https://charts.littleguy.dev.
#
# Every request is a validate, which counts toward the minute's limit and
# never the day's. About 280 of them: without an account, ten minutes
# against the live server, the client waiting out each refusal; a minute
# against one run locally. The file's second line names the server's
# renderer, so a change there reads beside the lines it moved.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
here=$root/scripts/warncheck
prog=warncheck
. "$root/scripts/shapes.sh"
out=$here/warnings.txt
if [ $# -gt 0 ]; then
	CHARTSHOT_URL=$1
	export CHARTSHOT_URL
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
cs=$tmp/chartshot
(cd "$root" && go build -o "$cs" ./cmd/chartshot)

renderer=$("$cs" capabilities --json </dev/null 2>"$tmp/err" | grep -o '"renderer":"[0-9a-f]*"' | head -1 | cut -d'"' -f4)
if [ -z "$renderer" ]; then
	echo "warncheck: the server did not say what it draws with:" >&2
	cat "$tmp/err" >&2
	exit 1
fi

results=$tmp/warnings.txt
{
	echo "# make warncheck: what the server says of each shape csv writes (scripts/warncheck/cases)"
	echo "renderer $renderer"
} >"$results"

shapes=0
spoken=0
# say writes each line of FILE, after LABEL.
say() {
	awk -v p="$1: " '{ print p $0 }' "$2" >>"$results"
}
# shape writes to the results all the server says of one shape, or what
# csv said in refusing it; the file is not written if the server stops
# answering (shapes.sh).
shape() {
	shapes=$((shapes + 1))
	label="$1 ${3:-carried}"
	if ! draw "$cs" "$2" "$3" "$tmp/shape.json"; then
		echo "$label: csv refused it" >>"$results"
		say "$label" "$tmp/err"
		spoken=$((spoken + 1))
		return
	fi
	server_said "$cs" "$tmp/shape.json" "$label" "$tmp/said"
	if [ -s "$tmp/said" ]; then
		say "$label" "$tmp/said"
		spoken=$((spoken + 1))
	fi
}
each_shape "$here/cases"

mv "$results" "$out"
echo "$shapes shapes validated, $spoken with something said of them: scripts/warncheck/warnings.txt (git diff shows what changed)"
