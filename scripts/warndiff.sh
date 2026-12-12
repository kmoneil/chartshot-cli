#!/bin/sh
# Says what a change to csv changes in what the server says of the charts
# it writes. Each shape the cases files list is drawn by chartshot built
# from the working tree and from BASE, a commit (HEAD when not given);
# where the two write different JSON, both are validated against the
# server, and each shape whose warnings differ is printed with a line
# gone as - and one new as +. A shape written alike is said alike, and
# is not validated: a run costs two validates for each shape the change
# reaches, which count toward the minute's limit and never the day's.
#
#   scripts/warndiff.sh [-b BASE] [CASES ...]
#
# A cases file is written as scripts/warncheck/cases is (shapes.sh says
# how), the files it names beside it; that one when none is given. The
# server is CHARTSHOT_URL's, else https://charts.littleguy.dev.
#
# Exit 0 when nothing new is said, 1 when a shape has a line new (a
# warning, or a refusal), 2 when it could not run.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
prog=warndiff
. "$root/scripts/shapes.sh"

base=HEAD
while getopts b: flag; do
	case $flag in
	b) base=$OPTARG ;;
	*)
		echo "usage: $prog [-b BASE] [CASES ...]" >&2
		exit 2
		;;
	esac
done
shift $((OPTIND - 1))
if [ $# -eq 0 ]; then
	set -- "$root/scripts/warncheck/cases"
fi
for cases in "$@"; do
	if [ ! -f "$cases" ]; then
		echo "$prog: $cases: no such cases file" >&2
		exit 2
	fi
done
commit=$(cd "$root" && git rev-parse --short --verify "$base^{commit}" 2>/dev/null) || {
	echo "$prog: $base is not a commit here" >&2
	exit 2
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
# A tree that does not build, or a base that does not, is no run.
mkdir "$tmp/base"
(cd "$root" && git archive "$commit") | tar -x -C "$tmp/base" || exit 2
(cd "$tmp/base" && go build -o "$tmp/old" ./cmd/chartshot) || exit 2
(cd "$root" && go build -o "$tmp/new" ./cmd/chartshot) || exit 2

shapes=0
# moved lists each shape written differently; said, each said otherwise,
# then its lines gone and new, which gone and added count.
: >"$tmp/moved"
: >"$tmp/said"
gone=0
added=0

# said_by CS DREW WHICH LABEL writes to $tmp/WHICH.said what is said of
# the shape CS drew to $tmp/WHICH.json (DREW is yes), or refused with
# $tmp/WHICH.err: the server's words, or csv's refusal, sorted so an
# order the server changed is no change.
said_by() {
	if [ "$2" = yes ]; then
		server_said "$1" "$tmp/$3.json" "$4" "$tmp/$3.raw"
	else
		{
			echo "csv refused it"
			cat "$tmp/$3.err"
		} >"$tmp/$3.raw"
	fi
	sort "$tmp/$3.raw" >"$tmp/$3.said"
}

# shape draws one shape with both, and where they differ, compares what
# the server says of each.
shape() {
	shapes=$((shapes + 1))
	label="$1 ${3:-carried}"
	drew_old=yes drew_new=yes
	draw "$tmp/old" "$2" "$3" "$tmp/old.json" || drew_old=no
	mv "$tmp/err" "$tmp/old.err"
	draw "$tmp/new" "$2" "$3" "$tmp/new.json" || drew_new=no
	mv "$tmp/err" "$tmp/new.err"
	case $drew_old$drew_new in
	yesyes) cmp -s "$tmp/old.json" "$tmp/new.json" && return ;;
	nono) cmp -s "$tmp/old.err" "$tmp/new.err" && return ;;
	esac
	echo "$1" >>"$tmp/moved"
	said_by "$tmp/old" $drew_old old "$label"
	said_by "$tmp/new" $drew_new new "$label"
	comm -23 "$tmp/old.said" "$tmp/new.said" >"$tmp/gone"
	comm -13 "$tmp/old.said" "$tmp/new.said" >"$tmp/added"
	if [ -s "$tmp/gone" ] || [ -s "$tmp/added" ]; then
		{
			echo "$label"
			sed 's/^/  - /' "$tmp/gone"
			sed 's/^/  + /' "$tmp/added"
		} >>"$tmp/said"
		gone=$((gone + $(wc -l <"$tmp/gone")))
		added=$((added + $(wc -l <"$tmp/added")))
	fi
}

for cases in "$@"; do
	each_shape "$cases"
done

cat "$tmp/said"
moved=$(wc -l <"$tmp/moved" | tr -d ' ')
if [ "$moved" -eq 0 ]; then
	echo "$shapes shapes against $commit ($base): each written as it was, so nothing was validated"
	exit 0
fi
# Each name written differently, with how many of its sizes.
names=$(uniq -c "$tmp/moved" | awk '{ printf "%s%s (%s)", (NR > 1 ? ", " : ""), $2, $1 }')
told=$(grep -c -v '^  ' "$tmp/said" || true)
[ -s "$tmp/said" ] && echo
echo "$shapes shapes against $commit ($base): $moved written differently and validated, $told of them said otherwise, $gone lines gone and $added new"
echo "written differently: $names"
if [ "$added" -gt 0 ]; then
	exit 1
fi
