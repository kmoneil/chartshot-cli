# Sourced by warncheck.sh and warndiff.sh: the shapes of a cases file,
# each drawn by a chartshot and validated against the server, the same
# way for both. The caller sets tmp (an absolute directory of its own)
# and prog (its name, for messages), and defines shape.

# each_shape CASES calls shape NAME ARGS SIZE for each shape CASES lists,
# at each of its sizes, with casedir set to CASES's directory, where the
# files it names are. A line of CASES is SIZES|NAME|csv's arguments:
# "four" is the size csv carries (SIZE empty), 400x300, 1000x500 and
# --slide; "small" 200x150, 300x200, 160x160 and 600x150; "tile", a
# sparkline's or a number's, the size it carries, 160x48 and 400x120.
# Any other line (a comment) is passed over.
each_shape() {
	casefile=$1
	casedir=$(cd "$(dirname "$casefile")" && pwd)
	while IFS='|' read -r sizes name args; do
		case $sizes in
		four) set -- "" "-w 400 -h 300" "-w 1000 -h 500" "--slide" ;;
		small) set -- "-w 200 -h 150" "-w 300 -h 200" "-w 160 -h 160" "-w 600 -h 150" ;;
		tile) set -- "" "-w 160 -h 48" "-w 400 -h 120" ;;
		*) continue ;;
		esac
		for size in "$@"; do
			shape "$name" "$args" "$size"
		done
	done <"$casefile"
}

# draw CS ARGS SIZE JSON writes csv ARGS SIZE, drawn by CS, to JSON (a
# path from /), and fails as csv does; what csv says is in $tmp/err. The
# arguments are read as a shell reads them, so a name with spaces is
# quoted in the cases file, and its files are in casedir.
draw() {
	rm -f "$4"
	(cd "$casedir" && eval "\"\$1\" csv $2 $3 -o \"\$4\"") </dev/null >/dev/null 2>"$tmp/err"
}

# server_said CS JSON LABEL SAID writes to SAID what the server says of
# JSON, validated by CS: nothing when it is clean; its warnings, without
# the hint validate ends them with (exit 4); else "exit N" and all
# validate printed. Exit 7 (a limit) and 9 (the server out of reach) say
# nothing of the shape: a limit the client did not wait out is
# Cloudflare's own, which a run with an account's key is fast enough to
# meet. Asked again after a pause, and the run stops if the server still
# does not answer: one such line was once written among the warnings.
server_said() {
	tries=0
	while :; do
		code=0
		"$1" validate "$2" </dev/null >/dev/null 2>"$tmp/err" || code=$?
		if [ "$code" -ne 7 ] && [ "$code" -ne 9 ]; then
			break
		fi
		tries=$((tries + 1))
		if [ "$tries" -gt 3 ]; then
			echo "$prog: $3: the server gave no answer in 4 tries, so the run stops:" >&2
			cat "$tmp/err" >&2
			exit 2
		fi
		sleep 30
	done
	: >"$4"
	if [ "$code" -eq 4 ]; then
		grep -E '^(warning|error) ' "$tmp/err" >"$4" || true
	elif [ "$code" -ne 0 ]; then
		{
			echo "exit $code"
			cat "$tmp/err"
		} >"$4"
	fi
}
