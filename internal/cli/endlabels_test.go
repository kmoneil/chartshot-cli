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
