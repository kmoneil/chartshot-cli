package cli

import (
	"fmt"
	"strings"
	"testing"
)

// roomCharts is a chart of each type a footnote is written under: its
// CSV, its options, and where the option says what is lowest in it.
var roomCharts = map[string]struct {
	in, args string
	lowest   []any
}{
	"treemap":     {"path,KB\na/x,5\na/y,4\nb/z,3\nc,2\n", "--type treemap", []any{"series", 0, "bottom"}},
	"parallel":    {"run,lr,batch,loss\n1,0.1,32,0.9\n2,0.01,64,0.5\n3,0.02,16,0.4\n", "--type parallel", []any{"parallel", "bottom"}},
	"sankey":      {"from,to,n\na,b,3\na,c,4\n", "--type sankey", []any{"series", 0, "bottom"}},
	"bars":        {"k,v\na,1\nb,2\n", "", []any{"grid", "bottom"}},
	"heatmap":     {"k,a,b\nx,1,2\ny,3,4\n", "--type heatmap", []any{"visualMap", "bottom"}},
	"candles":     {"date,open,high,low,close\n2026-01-01,1,3,1,2\n2026-01-02,2,4,1,3\n", "--type candlestick", []any{"grid", "bottom"}},
	"with volume": {"date,open,high,low,close,volume\n2026-01-01,1,3,1,2,9\n2026-01-02,2,4,1,3,8\n", "--type candlestick", []any{"grid", 1, "bottom"}},
}

// A footnote stands under every chart, and what is lowest in the chart
// is raised over its lines: a treemap's boxes hid it, and parallel axes
// ran into it; laid over a file written without one, too (t570).
func TestCSVRaisesEachChartOverItsFootnote(t *testing.T) {
	long := strings.Repeat("A source of many words, ", 9)
	for name, c := range roomCharts {
		args := append(strings.Fields(c.args), "--title", "T")
		plain := csvIn(c.in, args...)
		inTempDir(t, map[string]string{"last.json": plain.stdout})
		without := path(t, optionOf(t, plain), c.lowest...).(float64)
		for foot, room := range map[string]float64{"Source: a report": 21, long: 49} {
			for _, over := range [][]string{nil, {"--over", "last.json"}} {
				o := optionOf(t, csvIn(c.in, append(append(args[:len(args):len(args)], "--footnote", foot), over...)...))
				if got := path(t, o, c.lowest...); got != without+room {
					t.Errorf("%s, %.9s %s: bottom %v, want %v", name, foot, over, got, without+room)
				}
			}
		}
	}
	// What is over the volume's panel, a panel of a height in pixels, is
	// raised as far as it: the prices, and the panel's name.
	volume := roomCharts["with volume"]
	ends := func(more ...string) string {
		o := optionOf(t, csvIn(volume.in, append(strings.Fields(volume.args), more...)...))
		return fmt.Sprint(path(t, o, "grid", 0, "bottom"), path(t, o, "graphic", 0, "bottom"))
	}
	if got, want := ends()+", "+ends("--footnote", "Source: a report"), "141 122, 162 143"; got != want {
		t.Errorf("the prices and the panel's name: %s, want %s", got, want)
	}
}

// A line under the title lowers what is under it, on a slide by as much
// as both grow: the first parallel axis's name stood on it, and the
// candles' highest label (t570).
func TestCSVLowersEachChartUnderItsSubtitle(t *testing.T) {
	for name, at := range map[string][]any{
		"treemap": {"series", 0, "top"}, "parallel": {"parallel", "top"}, "sankey": {"series", 0, "top"}, "bars": {"grid", "top"},
		"candles": {"grid", "top"}, "with volume": {"grid", 0, "top"},
	} {
		c := roomCharts[name]
		top := func(more ...string) float64 {
			return path(t, chartOf(optionOf(t, csvIn(c.in, append(append(strings.Fields(c.args), "--title", "T"), more...)...))), at...).(float64)
		}
		without := top()
		if got := top("--subtitle", "S"); got != without+subtitleRoom {
			t.Errorf("%s with a subtitle: top %v, want %v", name, got, without+subtitleRoom)
		}
		if got := top("--slide", "--subtitle", "S"); got != without+subtitleRoom+12 {
			t.Errorf("%s with a subtitle on a slide: top %v, want %v", name, got, without+subtitleRoom+12)
		}
	}
}

// A pie is as it was over a footnote of a line, and smaller over one of
// four, which its lowest labels lay on; its top stays where it is.
func TestCSVShrinksAPieOverALongFootnote(t *testing.T) {
	const slices = "k,v\na,1\nb,2\nc,3\nd,4\n"
	pie := func(more ...string) string {
		o := chartOf(optionOf(t, csvIn(slices, append([]string{"--type", "pie", "--title", "T"}, more...)...)))
		return jsonOf([]any{path(t, o, "series", 0, "center"), path(t, o, "series", 0, "radius")})
	}
	long := strings.Repeat("A source of many words, ", 13)
	if got, want := pie("--footnote", "Source: a report"), pie(); got != want {
		t.Errorf("over one line: %s, want %s", got, want)
	}
	if got, want := pie("--slide", "--subtitle", "S", "--footnote", long), `[["50%","49%"],["27%","45%"]]`; got != want {
		t.Errorf("over four lines on a slide: %s, want %s", got, want)
	}
}
