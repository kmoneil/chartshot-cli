#!/bin/sh
# unnamed.sh: fails when the name of the charting library whose options
# the server reads is in this repository. chartshot calls it "the
# reference" and names it nowhere: not in a file git tracks or a new one
# it does not ignore, a file's name, or a commit message. `make ci` runs
# it; `make unnamed` runs it alone. In CI's shallow checkout the history
# is one commit, the newest.
#
# The name is written here as octal escapes, so this file does not hold
# it. It is matched as its makers write it, anywhere, and in any case
# where no letter comes before it, so a test named ValidateChartSays...
# is not it.
set -eu
cd "$(dirname "$0")/.."

name=$(printf '\105\103\150\141\162\164\163')
# Each letter in either case: [Ee][Cc]...
anycase=$(printf '%s' "$name" | awk '{ for (i = 1; i <= length($0); i++) { c = substr($0, i, 1); printf "[%s%s]", toupper(c), tolower(c) } }')
pattern="(^|[^A-Za-z])$anycase|$name"

if ! git rev-parse --git-dir >/dev/null 2>&1; then
	echo "unnamed: not a git checkout, so nothing was checked"
	exit 0
fi

bad=0
# The text of every file git tracks, and of new ones it does not ignore.
if git grep --untracked -nIE -e "$pattern" -- . >&2; then bad=1; fi
# Their names.
if git ls-files --cached --others --exclude-standard | grep -nE -e "$pattern" >&2; then bad=1; fi
# Every commit's message.
if git log --format='commit %h: %s%n%b' | grep -E -e "$pattern" >&2; then bad=1; fi

if [ "$bad" != 0 ]; then
	echo "unnamed: each line above names the library chartshot never names." >&2
	echo "unnamed: say \"a chart described in JSON\", \"the chart's option\" or \"the reference\"." >&2
	exit 1
fi
