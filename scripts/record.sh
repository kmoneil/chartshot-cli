#!/bin/sh
# Records the live API's answers into internal/api/testdata, which is what
# the fake server in the tests answers with.
#
#   scripts/record.sh [--only NAME,...] [BASE_URL]
#
# BASE_URL defaults to CHARTSHOT_URL, then to https://charts.littleguy.dev.
# --only records the answers named (mcp_tools,capabilities), as their
# files are named, and leaves the rest as they are; a name no case has is
# refused once the rest are recorded. (make record ONLY=mcp_tools.)
# Recording one answer took this script's keep copied by hand, where the
# whole costs the renders below and spends the minute's burst (t441).
#
# Each answer is kept as its status, the three headers the client reads,
# a blank line and the body:
#
#   HTTP 400
#   content-type: application/problem+json
#
#   {"type":"https://charts.littleguy.dev/docs/errors#bad_parameter",...}
#
# The request id in a body is replaced by a fixed one; a wait (the
# Retry-After header, and the "try again in N s" of the detail) by 2 s,
# which depends on where in the minute the burst ran; and a render's time
# (renderMs) by 2 ms, which depends on the server's load. 2, not 0, so a
# test can tell the value came through from a field lost, which reads as
# 0. Recording again then shows a difference only where the API's answer
# changed.
#
# What it costs in whole, without an account: fourteen renders of the
# day's hundred, five of them diagrams, two charts as text and two played.
# The rest are refusals and validates, which count toward the minute only.
# The requests are paced under the minute's limit, and the last case then
# spends the burst on purpose, with validates, to record the 429.
#
# The files named *.byhand.http are not written here: nothing safe makes
# the server answer with them (a timeout, a spent day), so they are written
# by hand from the server's source, and say so on their first line.
set -eu

# only is --only's names between commas, ",a,b,", "" for every one; and
# found those a case has had, to name the rest.
only= found=
if [ "${1:-}" = --only ]; then
    if [ $# -lt 2 ] || [ -z "$2" ]; then
        echo "usage: scripts/record.sh [--only NAME,...] [BASE_URL]" >&2
        exit 2
    fi
    only=",$2," && shift 2
fi

# wanted NAME: whether the case NAME is to be recorded, every one where
# --only names none.
wanted() {
    [ -z "$only" ] && return 0
    case $only in
    *",$1,"*) found="$found,$1," && return 0 ;;
    esac
    return 1
}

base=${1:-${CHARTSHOT_URL:-https://charts.littleguy.dev}}
# CHARTSHOT_RECORD_OUT writes them elsewhere: make live records a fresh set
# to compare with these.
out=${CHARTSHOT_RECORD_OUT:-$(dirname "$0")/../internal/api/testdata}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
mkdir -p "$out"

# kept is the answers written so far, which a 429 names.
kept=

# keep NAME STATUS: writes the answer in $tmp/head and $tmp/answer to
# $out/NAME.http. A 429 where none was asked for (all but rate_limited)
# is the limit spent, not the case's answer: it stops the run, the file
# and those after it left as they were. Written over them, a spent day
# turned fourteen good answers into 429s, sorted out by hand.
keep() {
    if [ "$2" = 429 ] && [ "$1" != rate_limited ]; then
        printf 'record: %s was answered 429, the limit spent: it and the answers after it are left as they were; record again when the limit allows
' "$1" >&2
        printf 'record: written before it:%s
' "${kept:- none}" >&2
        exit 1
    fi
    kept="$kept $1"
    {
        printf 'HTTP %s\n' "$2"
        tr -d '\r' < "$tmp/head" | tr '[:upper:]' '[:lower:]' | grep -E '^(content-type|retry-after|cache-control):' |
            sed -E 's/^retry-after: [0-9]+$/retry-after: 2/' | sort || true
        printf '\n'
        sed -E -e 's/"request_id":"[^"]*"/"request_id":"recorded0request"/' \
            -e 's/try again in [0-9]+ s/try again in 2 s/' \
            -e 's/"renderMs":[0-9]+/"renderMs":2/' "$tmp/answer"
    } > "$out/$1.http"
    printf '%s %s\n' "$2" "$1"
}

# ask PATH [CURL_ARG...]: sends $tmp/body, with any further arguments
# given to curl (a header); its answer is in $tmp, and status is its
# status.
ask() {
    path=$1
    shift
    status=$(curl -sS -m 30 -o "$tmp/answer" -D "$tmp/head" -w '%{http_code}' \
        -X POST "$base$path" -H 'Content-Type: application/json' -H 'Accept: application/json' \
        -H 'User-Agent: chartshot-cli/record' "$@" --data-binary "@$tmp/body")
}

# get NAME PATH: asks with a GET and writes $out/NAME.http.
get() {
    wanted "$1" || return 0
    status=$(curl -sS -m 30 -o "$tmp/answer" -D "$tmp/head" -w '%{http_code}' \
        "$base$2" -H 'Accept: application/json' -H 'User-Agent: chartshot-cli/record')
    keep "$1" "$status"
}

# record NAME PATH BODY [CURL_ARG...], then a pause that keeps the run
# under 30 a minute; nothing where --only leaves NAME out.
record() {
    wanted "$1" || return 0
    printf '%s' "$3" > "$tmp/body"
    name=$1 path=$2
    shift 3
    ask "$path" "$@"
    keep "$name" "$status"
    sleep 2.2
}

# Both are drawn at 160 by 100, where the default grid (60 pixels above
# and below the plot) leaves the y labels on top of each other, and the
# server warns of it: the grid and splitNumber give them room, so that the
# clean chart is clean and the flawed one has its two warnings only. The
# 30 above the plot is the clear corner the mark of a plan without an
# account wants, which the server warns of too when a chart leaves none.
bars='{"grid":{"top":30,"bottom":20},"xAxis":{"type":"category","data":["a","b","c"]},"yAxis":{"splitNumber":2},"series":[{"type":"bar","data":[3,1,2]}]}'
flawed='{"grid":{"top":30,"bottom":20},"xAxis":{"type":"category","data":["a","b"]},"yAxis":{"splitNumber":2},"series":[{"type":"bar","data":[1,2],"itemStyle":{"color":"#zz"}}],"bogus":1}'

record render_clean    /v1/chart    "{\"option\":$bars,\"width\":160,\"height\":100}"
record render_warnings /v1/chart    "{\"option\":$flawed,\"width\":160,\"height\":100}"
record render_svg      /v1/chart    "{\"option\":$bars,\"width\":160,\"height\":100,\"format\":\"svg\",\"pixelRatio\":2,\"theme\":\"dark\",\"background\":\"transparent\"}"
# The chart as text, plain and in colour, at the default size: 40
# columns, and the rows that keep 600 by 400's aspect, or 10 asked.
# A row is 30 pixels or more there, so the grid leaves 60 under the plot:
# in 20 the labels under the bars fell past the last row, which the
# server warns of (W1308).
printed='{"grid":{"top":30,"bottom":60},"xAxis":{"type":"category","data":["a","b","c"]},"yAxis":{"splitNumber":2},"series":[{"type":"bar","data":[3,1,2]}]}'
record render_txt      /v1/chart    "{\"option\":$printed,\"format\":\"txt\",\"columns\":40}"
record render_ansi     /v1/chart    "{\"option\":$printed,\"format\":\"ansi\",\"columns\":40,\"rows\":10}"
# The chart's entry played, as a GIF that plays once and as an animated
# PNG; and checked as a GIF on a transparent ground, which warns that
# its soft edges are cut hard.
record render_gif      /v1/chart    "{\"option\":$bars,\"width\":160,\"height\":100,\"format\":\"gif\",\"plays\":1}"
record render_apng     /v1/chart    "{\"option\":$bars,\"width\":160,\"height\":100,\"format\":\"apng\"}"
record validate_gif    /v1/validate "{\"option\":$bars,\"width\":160,\"height\":100,\"format\":\"gif\",\"background\":\"transparent\"}"
record validate_clean    /v1/validate "{\"option\":$bars}"
# Labels turned 45 degrees: clean as an image, and as text left out,
# which validate says when asked of text.
turned='{"xAxis":{"type":"category","data":["January","February","March"],"axisLabel":{"rotate":45}},"yAxis":{},"series":[{"type":"bar","data":[3,1,2]}]}'
record validate_txt      /v1/validate "{\"option\":$turned,\"format\":\"txt\"}"
record validate_warnings /v1/validate "{\"option\":$flawed}"
# A bar series with no axes to stand on: a warning of severity error, and ok false.
record validate_error    /v1/validate '{"option":{"series":[{"type":"bar","data":[1]}]}}'
# The same drawn, which the server does with its errors; and an option
# that draws nothing, drawn blank with a warning at the option.
record render_error      /v1/chart    '{"option":{"series":[{"type":"bar","data":[1]}]},"width":160,"height":100}'
record render_nothing    /v1/chart    '{"option":{},"width":160,"height":100}'
# What the server draws and each plan's limits; counts toward no limit.
get capabilities /v1/capabilities
# The keys an object of an option reads (t440): a series' mark line's,
# and a path with a key misspelt, refused with the near miss.
get capabilities_keys '/v1/capabilities/keys?path=series%5Btype%3Dline%5D.markLine'
get capabilities_keys_bad '/v1/capabilities/keys?path=xAxis.axisLable'
# The server's own MCP tools, which chartshot mcp's are kept beside
# (t213): their names, schemas and words.
record mcp_tools /mcp '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'

# A diagram in Mermaid, as a PNG, an SVG scaled to a width and as text;
# one with an error in it, which is refused with where it is and costs
# nothing; and each checked. The clean one is what the guide draws.
hello='sequenceDiagram\n    Alice->>Bob: Hello\n    Bob-->>Alice: Hi\n'
broken='sequenceDiagram\n    Alice->>: Hello\n'
record diagram_png     /v1/diagram  "{\"source\":\"$hello\",\"format\":\"png\"}"
record diagram_svg     /v1/diagram  "{\"source\":\"$hello\",\"format\":\"svg\",\"theme\":\"dark\",\"width\":300}"
record diagram_txt     /v1/diagram  "{\"source\":\"$hello\",\"format\":\"txt\"}"
record diagram_invalid /v1/diagram  "{\"source\":\"$broken\",\"format\":\"png\"}"
record validate_diagram_clean /v1/validate "{\"source\":\"$hello\"}"
record validate_diagram_error /v1/validate "{\"source\":\"$broken\"}"
# Four participants as text in 40 columns, which it cannot fit: checked
# as text, the server lays it out and warns of the width it is drawn at.
four='sequenceDiagram\n    Client->>Gateway: request\n    Gateway->>Service: forward\n    Service->>Database: query\n'
record validate_diagram_narrow /v1/validate "{\"source\":\"$four\",\"format\":\"txt\",\"columns\":40}"
# A chain of eight steps asked for a slide's shape: cut into rows, with
# the shape it reached said in a note (W0132), drawn and checked; and
# a shape the server does not read, refused in its words and costing
# nothing.
chain='flowchart LR\n    a[Fetch] --> b[Parse] --> c[Check] --> d[Plan] --> e[Build] --> f[Test] --> g[Pack] --> h[Ship]\n'
record diagram_wrapped          /v1/diagram  "{\"source\":\"$chain\",\"format\":\"png\",\"shape\":\"16:9\"}"
record validate_diagram_wrapped /v1/validate "{\"source\":\"$chain\",\"shape\":\"16:9\"}"
record diagram_bad_shape        /v1/validate "{\"source\":\"$chain\",\"shape\":\"wide\"}"
# The chain shown 300 pixels wide: scaled down whole, its text shown
# under 8 px, a warning (W0135); and wrapped to the width, in rows, with
# the width reached said in a note (W0132).
record validate_diagram_shown_small /v1/validate "{\"source\":\"$chain\",\"width\":300}"
record validate_diagram_wrap_width  /v1/validate "{\"source\":\"$chain\",\"width\":300,\"wrap\":true}"
# Two steps top down, nearer the shape as they are than wrapped: left
# whole, with why in a warning (W0133).
record validate_diagram_whole   /v1/validate '{"source":"flowchart TD\n    a[Fetch the feed] --> b[Parse it]\n","shape":"16:9"}'
# The chain printed on a page turned on its side: wrapped to the page's
# shape first (a note), and the answer says the size it prints at and its
# smallest text's; on a page two inches by one, its text printed under
# 6 pt, a warning at the label that is smallest (W0134); and a page the
# server does not read, refused in its words and costing nothing. Its
# legend (legend=1) is drawn, and said nothing of: no answer records it.
record diagram_page             /v1/diagram  "{\"source\":\"$chain\",\"format\":\"png\",\"page\":\"a4-landscape\"}"
record validate_diagram_small   /v1/validate "{\"source\":\"$chain\",\"page\":\"2x1in\"}"
record diagram_bad_page         /v1/validate "{\"source\":\"$chain\",\"page\":\"huge\"}"
# A diagram that lays out past the canvas, refused and drawn nothing:
# thirty messages at a pixel ratio of 3, where a lower ratio fits, and two
# hundred at 1, where only a narrower width does.
long() {
    s='sequenceDiagram\n' i=1
    while [ "$i" -le "$1" ]; do s="$s    Alice->>Bob: message $i\n" i=$((i + 1)); done
    printf '%s' "$s"
}
record diagram_too_large_ratio /v1/diagram "{\"source\":\"$(long 30)\",\"format\":\"png\",\"pixelRatio\":3}"
record diagram_too_large_width /v1/diagram "{\"source\":\"$(long 200)\",\"format\":\"png\"}"
# A diagram past the 50,000 bytes of source a plan takes, which the
# server calls an option.
record diagram_too_large /v1/diagram "{\"source\":\"$(long 2500)\",\"format\":\"png\"}"

record bad_parameter    /v1/chart "{\"option\":$bars,\"width\":99999}"
record invalid_json     /v1/chart '{"option":{"series":[}}'
record canvas_too_large /v1/chart "{\"option\":$bars,\"width\":4000,\"height\":4000}"
# Played at 1300 by 900, past the million pixels a frame a plan without
# an account animates, where a still of it draws.
record canvas_too_large_animated /v1/chart "{\"option\":$bars,\"width\":1300,\"height\":900,\"format\":\"gif\"}"
record not_found        /v1/nothing-here "{\"option\":$bars}"

# An option past 64 KB: 35,000 numbers of two digits, under the 40,000
# values a plan without an account may send, so it is the size that is
# refused.
big=$(awk 'BEGIN { printf "["; for (i = 0; i < 35000; i++) printf "%s12", (i ? "," : ""); printf "]" }')
record option_too_large /v1/chart "{\"option\":{\"series\":[{\"type\":\"line\",\"data\":$big}]}}"
# A body of 3 MB, past what the server reads of any: refused before
# chartshot reads it, with no code.
huge=$(awk 'BEGIN { printf "["; for (i = 0; i < 1500000; i++) printf "%s1", (i ? "," : ""); printf "]" }')
record payload_too_large /v1/chart "{\"option\":{\"series\":[{\"type\":\"line\",\"data\":$huge}]}}"

# An option 40 arrays deep, past the 32 any plan may send.
deep=$(awk 'BEGIN { for (i = 0; i < 40; i++) printf "["; for (i = 0; i < 40; i++) printf "]" }')
record option_too_complex /v1/chart "{\"option\":{\"series\":[{\"type\":\"line\",\"data\":$deep}]}}"

# A key the server holds none of: refused before anything is read (401,
# unauthorized), the minute's rate spent on it. Drawing needs no key, and
# one sent must be the server's.
record unauthorized /v1/validate "{\"option\":$bars}" \
    -H 'Authorization: Bearer recorded0key0the0server0holds0none0of0these'

# A force-layout graph of 201 nodes, one past what no account may draw.
nodes=$(awk 'BEGIN { printf "["; for (i = 0; i < 201; i++) printf "%s{\"name\":\"n%d\"}", (i ? "," : ""), i; printf "]" }')
record too_many_nodes /v1/chart "{\"option\":{\"series\":[{\"type\":\"graph\",\"layout\":\"force\",\"data\":$nodes}]}}"

# burst: the minute's burst, spent with validates until the server says
# to wait. That answer alone is kept: with no 429 the file is as it was.
burst() {
    printf '%s' "{\"option\":$bars}" > "$tmp/body"
    i=0
    while [ "$i" -lt 40 ]; do
        i=$((i + 1))
        ask /v1/validate
        if [ "$status" = 429 ]; then
            keep rate_limited "$status" > /dev/null
            printf '429 rate_limited (after %d validates)\n' "$i"
            return 0
        fi
    done
    echo "no 429 after 40 validates; rate_limited.http is left as it was" >&2
    return 1
}

code=0
if wanted rate_limited; then
    burst || code=1
fi

# A name --only gave that no case has: a slip, which recorded nothing.
missed=
for name in $(printf '%s' "$only" | tr ',' ' '); do
    case $found in
    *",$name,"*) ;;
    *) missed="$missed $name" ;;
    esac
done
if [ -n "$missed" ]; then
    echo "record: no answer is named$missed (--only takes the names of internal/api/testdata's recorded files, without .http)" >&2
    exit 2
fi
exit "$code"
