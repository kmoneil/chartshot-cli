package cli

import "testing"

// Two lines' end numbers that would be drawn over each other are moved
// apart about their middle (t244): 0.011 and 0.09 on an axis to 2.5 were
// a pixel or two apart, and the server warned of the overlap. Numbers
// far apart are left where they are.
func TestCSVLinesEndNumbersAreKeptApart(t *testing.T) {
	const close = "step,train_loss,val_loss\na,2.31,2.35\nb,1.12,1.20\nc,0.61,0.70\nd,0.22,0.31\ne,0.04,0.12\nf,0.011,0.09\n"
	o := optionOf(t, csvIn(close, "--type", "line", "--labels"))
	if got := jsonOf(path(t, o, "series", 0, "endLabel", "offset")); got != `[0,3]` {
		t.Errorf("the lower: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 1, "endLabel", "offset")); got != `[0,-3]` {
		t.Errorf("the higher: %s", got)
	}
	const far = "m,a,b\nx,1,90\ny,2,95\n"
	o = optionOf(t, csvIn(far, "--type", "line", "--labels"))
	for n := range 2 {
		if got := jsonOf(path(t, o, "series", n, "endLabel")); got != `{"formatter":"`+map[int]string{0: "2", 1: "95"}[n]+`","show":true}` {
			t.Errorf("far apart, moved: %s", got)
		}
	}
}

// A line's end number is written to its own number's places: 111.27
// beside 178.24, where it was 111.265 for two of its column's earlier
// numbers, 100.1234 and 100.1236, that read alike to two places (t417).
// An average keeps its own rule, a place more than its cells.
func TestCSVLinesEndNumberIsWrittenToItsOwnPlaces(t *testing.T) {
	const prices = "day,a,b\n2026-01-01,170.1234,100.1234\n2026-01-02,175.5678,100.1236\n2026-01-03,178.2412,111.2653\n"
	o := optionOf(t, csvIn(prices, "--labels"))
	for n, want := range []string{"178.24", "111.27"} {
		if got := path(t, o, "series", n, "endLabel", "formatter"); got != want {
			t.Errorf("series %d's end: %v, want %s", n, got, want)
		}
	}
	// Its labels at each point still keep the place that tells two apart.
	o = optionOf(t, csvIn(prices, "--labels", "all", "-y", "b"))
	if got := path(t, o, "series", 0, "data", 1, "label", "formatter"); got != "100.124" {
		t.Errorf("b's second point: %v", got)
	}
}
