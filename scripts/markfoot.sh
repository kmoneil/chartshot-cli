#!/bin/sh
# Measures the least foot (grid.bottom) that keeps the server's mark at
# the bottom right of a sparkline, at each size and pixel ratio, and says
# it beside the foot chartshot csv writes for that size (markFoot, in
# internal/cli/sparkline.go). The line falls to the bottom right with
# its dot there, the most room the mark needs. A size where csv keeps
# less than the server needs fails the run: the mark of that tile alone,
# in a row of them, moves to another corner.
#
#   scripts/markfoot.sh [BASE_URL]
#
# BASE_URL defaults to CHARTSHOT_URL, then to https://charts.littleguy.dev.
# SIZES (WIDTHxHEIGHT, spaced) and RATIOS choose what is measured; PAUSE
# is the seconds between requests (2.5, under the minute's 30 without an
# account; 0.1 for a server run locally).
#
# Each is a keyless link (chartshot url), as only a chart drawn without
# an account carries the mark, and each counts toward the day's 100 for
# this address on the live server: the whole of the defaults is about
# 200, so there give SIZES and RATIOS a few. The mark is found by its
# grey pixels, on a line drawn blue; an answer of another size (the
# picture a refusal draws) stops the run. Needs curl, jq and magick
# (ImageMagick).
#
# Exit 0: csv's foot is enough at every size. 1: short at one or more.
# 2: a tool missing. 3: an answer that is not the tile asked for.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
if [ $# -gt 0 ]; then
	CHARTSHOT_URL=$1
	export CHARTSHOT_URL
fi
sizes=${SIZES:-120x60 200x60 240x60 269x60 270x60 300x60 329x60 330x60 600x60 1200x600}
ratios=${RATIOS:-1 2 3}
pause=${PAUSE:-2.5}
for tool in curl jq magick; do
	command -v "$tool" >/dev/null || {
		echo "markfoot: needs $tool" >&2
		exit 2
	}
done

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
cs=$tmp/chartshot
(cd "$root" && go build -o "$cs" ./cmd/chartshot)
printf 'day,visits\n1,199\n2,175\n3,182\n4,170\n5,155\n6,160\n7,150\n8,128\n9,135\n10,120\n' >"$tmp/falling.csv"
echo 0 >"$tmp/asked"

# where W H FOOT RATIO: br where the mark is at the bottom right of the
# tile drawn with that foot, other where it is elsewhere, and bad (with
# what came, on stderr) where the answer is not that tile.
where() {
	jq --argjson w "$1" --argjson h "$2" --argjson b "$3" '.width=$w | .height=$h | .option.grid.bottom=$b' \
		"$tmp/spark.json" >"$tmp/q.json"
	link=$("$cs" url "$tmp/q.json" 2>/dev/null)
	[ "$4" = 1 ] || link="$link&dpr=$4"
	sleep "$pause"
	echo $(($(cat "$tmp/asked") + 1)) >"$tmp/asked"
	curl -s -o "$tmp/q.png" "$link"
	got=$(magick "$tmp/q.png" -format '%wx%h' info: 2>/dev/null || echo "no image")
	if [ "$got" != "$(($1 * $4))x$(($2 * $4))" ]; then
		kept=${TMPDIR:-/tmp}/markfoot-answer.png
		cp "$tmp/q.png" "$kept" 2>/dev/null || kept="nothing kept"
		echo "markfoot: ${1}x$2 at $4 with foot $3: the answer is $got, not the tile ($kept)" >&2
		echo bad
		return
	fi
	box=$(magick "$tmp/q.png" -fx 'abs(r-b)<0.03 && abs(r-g)<0.03 && r<0.9 ? 1 : 0' -format '%@' info:)
	at=${box#*+}
	x=${at%%+*}
	y=${at#*+}
	case $box in
	0x0*) echo other ;;
	*) if [ "$x" -gt $(($1 * $4 / 3)) ] && [ "$y" -gt $(($2 * $4 / 2)) ]; then echo br; else echo other; fi ;;
	esac
}

short=0
for size in $sizes; do
	w=${size%x*}
	h=${size#*x}
	"$cs" csv "$tmp/falling.csv" --type sparkline -w "$w" -h "$h" -o "$tmp/spark.json" 2>/dev/null >/dev/null
	csvs=$(jq .option.grid.bottom "$tmp/spark.json")
	for d in $ratios; do
		# The least foot is in (lo, hi]: hi is csv's when the mark keeps
		# its corner there, else past it until it does.
		lo=0 hi=$csvs
		while :; do
			s=$(where "$w" "$h" "$hi" "$d")
			[ "$s" = bad ] && exit 3
			[ "$s" = br ] && break
			lo=$hi hi=$((hi * 2))
			if [ "$hi" -ge "$h" ]; then
				echo "${w}x$h at $d: the mark leaves the corner at any foot under the height; csv keeps $csvs"
				short=1
				continue 2
			fi
		done
		while [ $((hi - lo)) -gt 1 ]; do
			mid=$(((lo + hi) / 2))
			s=$(where "$w" "$h" "$mid" "$d")
			[ "$s" = bad ] && exit 3
			if [ "$s" = br ]; then hi=$mid; else lo=$mid; fi
		done
		verdict="enough"
		if [ "$csvs" -lt "$hi" ]; then
			verdict="SHORT"
			short=1
		fi
		echo "${w}x$h at $d: least foot $hi, csv keeps $csvs: $verdict"
	done
done
echo "markfoot: $(cat "$tmp/asked") tiles drawn by ${CHARTSHOT_URL:-https://charts.littleguy.dev}" >&2
exit $short
