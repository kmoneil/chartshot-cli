package cli

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// wideObject is an object of n keys, k0 to its last.
func wideObject(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, `,"k%d":%d`, i, i)
	}
	return "{" + b.String()[1:] + "}"
}

// An object of many keys is read, and laid over another, in time that
// grows as its keys do: 40,000 took from six seconds to twenty, and a
// body's file took them with nothing asked of it (t573).
func TestAWideObjectIsReadInTimeWithItsKeys(t *testing.T) {
	const n = 10000
	files := map[string]string{}
	for _, size := range []int{n, 4 * n} {
		wide := wideObject(size)
		files[fmt.Sprintf("%d/wide.json", size)] = wide
		files[fmt.Sprintf("%d/body.json", size)] = `{"option":` + wide + `,"width":600}`
		files[fmt.Sprintf("%d/series.json", size)] = `{"series":[{"type":"bar","data":[1],"own":` + wide + `}],"xAxis":` + wide + `}`
	}
	inTempDir(t, files)
	// N is the directory of the size.
	for _, line := range []string{
		"url N/wide.json --no-check --set k1=x",
		"url N/body.json --no-check",
		"url N/series.json --no-check --style N/series.json",
		"panels N/series.json N/wide.json -o p.json",
	} {
		growsEvenly(t, line, n, func(size int) {
			args := strings.Fields(strings.ReplaceAll(line, "N/", fmt.Sprintf("%d/", size)))
			if r := chartshot(args...); r.code != 0 && !strings.Contains(r.stderr, "too large for a link") {
				t.Errorf("%q: exit %d, %.200s", args, r.code, r.stderr)
			}
		})
	}
	for _, over := range []string{"wide.json", "series.json"} {
		growsEvenly(t, "--over "+over, n, func(size int) {
			r := csvIn("k,v\na,1\nb,2\n", "--over", fmt.Sprintf("%d/%s", size, over), "--set", "k2=x")
			if last := fmt.Sprintf(`"k%d": %d`, size-1, size-1); !strings.Contains(r.stdout, last) || !strings.Contains(r.stdout, `"k2": "x"`) {
				t.Errorf("--over %s of %d: exit %d, %.200s", over, size, r.code, r.stderr)
			}
		})
	}
}

// A key written twice is its last value, at the place of its first, in an
// object of few keys and of many.
func TestAKeyWrittenTwiceIsTheLast(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 74))
	for range 500 {
		var b strings.Builder
		var order []string
		want := map[string]int{}
		for i := range 1 + r.IntN(60) {
			k := fmt.Sprint("k", r.IntN(40))
			if _, met := want[k]; !met {
				order = append(order, k)
			}
			want[k] = i
			fmt.Fprintf(&b, `,"%s":%d`, k, i)
		}
		text := "{" + b.String()[1:] + "}"
		o, ok := orderedObject([]byte(text))
		if !ok || len(o) != len(order) {
			t.Fatalf("%s: %v", text, o)
		}
		for n, k := range order {
			if o[n].k != k || o[n].v != json.Number(fmt.Sprint(want[k])) {
				t.Fatalf("%s: %v, want %s of %d in place %d", text, o, k, want[k], n)
			}
		}
	}
}

// A file of brackets alone is refused, where reading it ran out of stack,
// which ends the process whatever is in hand (t573).
func TestAVeryDeepValueIsRefused(t *testing.T) {
	for _, open := range []string{"[", `{"a":`} {
		for _, deep := range []int{deepestJSON, deepestJSON + 1, 4000000} {
			text := strings.Repeat(open, deep)
			if open == "[" {
				text += strings.Repeat("]", deep)
			} else {
				text += "1" + strings.Repeat("}", deep)
			}
			_, whole := wholeJSON([]byte(text))
			if whole != (deep <= deepestJSON) || whole != json.Valid([]byte(text)) {
				t.Errorf("%d of %s: read whole is %v", deep, open, whole)
			}
		}
	}
	if r := csvIn(strings.Repeat("[", 4000000)); r.code != 3 {
		t.Errorf("exit %d, %.200s", r.code, r.stderr)
	}
}
