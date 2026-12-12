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
while IFS='|' read -r sizes name args; do
	case $sizes in
	four) set -- "" "-w 400 -h 300" "-w 1000 -h 500" "--slide" ;;
	small) set -- "-w 200 -h 150" "-w 300 -h 200" "-w 160 -h 160" "-w 600 -h 150" ;;
	tile) set -- "" "-w 160 -h 48" "-w 400 -h 120" ;;
	*) continue ;;
	esac
	for size in "$@"; do
		shapes=$((shapes + 1))
		label="$name ${size:-carried}"
		json=$tmp/shape.json
		rm -f "$json"
		# The case's arguments are read as a shell reads them, so a
		# name with spaces is quoted there; its file is here.
		if ! (cd "$here" && eval "\"\$cs\" csv $args $size -o \"\$json\"") </dev/null >/dev/null 2>"$tmp/err"; then
			echo "$label: csv refused it" >>"$results"
			say "$label" "$tmp/err"
			spoken=$((spoken + 1))
			continue
		fi
		# Exit 7 (a limit) and 9 (the server out of reach) say nothing of
		# the shape: a limit the client did not wait out is Cloudflare's
		# own, which a run with an account's key is fast enough to meet.
		# Asked again after a pause, and the run stops without writing
		# the file if the server still does not answer: one such line
		# was once written among the warnings.
		tries=0
		while :; do
			code=0
			"$cs" validate "$json" </dev/null >/dev/null 2>"$tmp/err" || code=$?
			if [ "$code" -ne 7 ] && [ "$code" -ne 9 ]; then
				break
			fi
			tries=$((tries + 1))
			if [ "$tries" -gt 3 ]; then
				echo "warncheck: $label: the server gave no answer in 4 tries, so nothing is written:" >&2
				cat "$tmp/err" >&2
				exit 1
			fi
			sleep 30
		done
		if [ "$code" -eq 4 ]; then
			# Its warnings, without the hint validate ends them with.
			grep -E '^(warning|error) ' "$tmp/err" >"$tmp/said" || true
			say "$label" "$tmp/said"
			spoken=$((spoken + 1))
		elif [ "$code" -ne 0 ]; then
			echo "$label: exit $code" >>"$results"
			say "$label" "$tmp/err"
			spoken=$((spoken + 1))
		fi
	done
done <"$here/cases"

mv "$results" "$out"
echo "$shapes shapes validated, $spoken with something said of them: scripts/warncheck/warnings.txt (git diff shows what changed)"
