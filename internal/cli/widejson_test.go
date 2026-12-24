package cli

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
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
	const n = 50000
	wide := wideObject(n)
	inTempDir(t, map[string]string{
		"wide.json":   wide,
		"body.json":   `{"option":` + wide + `,"width":600}`,
		"series.json": `{"series":[{"type":"bar","data":[1],"own":` + wide + `}],"xAxis":` + wide + `}`,
	})
	for _, args := range [][]string{
		{"url", "wide.json", "--no-check", "--set", "k1=x"},
		{"url", "body.json", "--no-check"},
		{"url", "series.json", "--no-check", "--style", "series.json"},
		{"panels", "series.json", "wide.json", "-o", "p.json"},
	} {
		began := time.Now()
		if r := chartshot(args...); r.code != 0 && !strings.Contains(r.stderr, "too large for a link") {
			t.Errorf("%q: exit %d, %.200s", args, r.code, r.stderr)
		}
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("%q: %d keys took %v", args, n, took)
		}
	}
	for _, over := range []string{"wide.json", "series.json"} {
		began := time.Now()
		r := csvIn("k,v\na,1\nb,2\n", "--over", over, "--set", "k2=x")
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("--over %s: %d keys took %v", over, n, took)
		}
		if !strings.Contains(r.stdout, `"k49999": 49999`) || !strings.Contains(r.stdout, `"k2": "x"`) {
			t.Errorf("--over %s: exit %d, %.200s", over, r.code, r.stderr)
		}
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
