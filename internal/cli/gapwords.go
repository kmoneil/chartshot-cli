package cli

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
)

// The words of --mark at a gap in one line are written where that line
// breaks, and were written there whatever else ran through: another
// line, or the line's own ends either side of a narrow gap (t493), and
// the server warned (W1202), exit 4. They are now written as near the
// gap, over it or under it, as no line and no number is in their way;
// and one at the plot's end runs inward from it, where half of it ran
// past the edge (W1203).

// wordsDistance is how far the server writes a label from its point
// where it is given no distance.
const wordsDistance = 5

// heights is a part of the plot's height, in pixels up it.
type heights struct{ foot, head float64 }

// wordsBox is where words are written on the plot, in pixels along it
// and up it.
type wordsBox struct {
	left, right float64
	heights
}

// placeGapWords is a note of the words that no height of the plot is
// clear for, "" for none, with the size at which each is; and it gives
// each of scoped, marks at gaps by their series, the label its words
// need to be clear on o, a line chart in one plot: none where they are
// clear over the gap, nor where they are clear nowhere.
func (p csvPlot) placeGapWords(o obj, scoped map[int][]gapMark) string {
	if p.split || len(scoped) == 0 {
		return ""
	}
	var crossed []string
	p.gapWords(o, scoped, p.canvasWidth(), p.canvasHeight(), func(m *gapMark, written obj, clear bool) {
		if m.written = written; !clear {
			crossed = append(crossed, m.at)
		}
	})
	if len(crossed) == 0 {
		return ""
	}
	room := p.numbersRoom(func(w, h int) bool {
		all := true
		p.gapWords(o, scoped, w, h, func(_ *gapMark, _ obj, clear bool) { all = all && clear })
		return all
	}, "-w", "-h")
	if room != "" {
		room = ": " + room + " gives them room"
	}
	return fmt.Sprintf("--mark %s: no place by the gap is clear of the lines for its words at %d by %d%s",
		listed(crossed), p.canvasWidth(), p.canvasHeight(), room)
}

// gapWords calls each with every mark of scoped that has words, how they
// are written by its gap on o at width by height, and whether they are
// clear there of the lines, their numbers and the words before them.
func (p csvPlot) gapWords(o obj, scoped map[int][]gapMark, width, height int, each func(m *gapMark, written obj, clear bool)) {
	pl, ok := p.lineMarks(o, width, height)
	if !ok {
		return
	}
	size := 12 * p.textScale()
	var written []wordsBox
	for _, b := range pl.boxes(p.textScale()) {
		written = append(written, wordsBox{b.place - b.width/2, b.place + b.width/2, heights{b.level - size*7/12, b.level + size*7/12}})
	}
	series := keyOf(o, "series").([]any)
	for _, n := range slices.Sorted(maps.Keys(scoped)) {
		for i := range scoped[n] {
			m := &scoped[n][i]
			r := slices.Index(pl.stands, float64(m.from.order))
			if m.label == "" || r < 0 {
				continue
			}
			box, shift := pl.across(pl.places[r], textWidth(m.wordsOn(series[n].(obj)), size))
			level := pl.up(m.level)
			distance, below, clear := clearOf(pl.inTheWay(box, written), level, size, pl.length)
			if !clear {
				distance = wordsDistance
			}
			var label obj
			if below {
				label = append(label, kv{"position", "bottom"})
			}
			if distance > wordsDistance {
				label = append(label, kv{"distance", distance})
			}
			if shift != 0 {
				label = append(label, kv{"offset", []any{int(math.Round(shift)), 0}})
			}
			box.heights = wordsSpan(level, float64(distance), below, size)
			written = append(written, box)
			each(m, label, clear)
		}
	}
}

// across is where words of a width go along the plot at place: about it,
// or running inward from it where they would pass the plot's end, and how
// far that shifts them, rightward. A markPoint's label takes no align,
// as a line's own numbers do (edged), but it takes an offset.
func (pl linePlot) across(place, width float64) (box wordsBox, shift float64) {
	switch {
	case place-width/2 < 0 && place+width <= pl.along:
		shift = width / 2
	case place+width/2 > pl.along && place >= width:
		shift = -width / 2
	}
	return wordsBox{left: place + shift - width/2, right: place + shift + width/2}, shift
}

// wordsSpan is where words of a size are, a distance over the level they
// are written at or under it, with the margin inside which the server
// says a line 2 px wide is across them: at 12 px and at 16 it warned of
// one from 1 px nearer than the distance to 1 past the size over it, and
// of none a pixel further either way (2026-12-21).
func wordsSpan(level, distance float64, below bool, size float64) heights {
	near, far := distance-2, distance+size+2
	if below {
		return heights{level - far, level - near}
	}
	return heights{level + near, level + far}
}

// inTheWay is the heights that lines and the words already written pass
// through within box's width, lowest first.
func (pl linePlot) inTheWay(box wordsBox, written []wordsBox) []heights {
	left, right := box.left-strokeReach, box.right+strokeReach
	var taken []heights
	for _, levels := range pl.levels {
		for r := 1; r < len(levels); r++ {
			if foot, head, ok := pl.passes(levels, r, left, right); ok {
				taken = append(taken, heights{foot, head})
			}
		}
	}
	for _, w := range written {
		if w.right > left && w.left < right {
			taken = append(taken, w.heights)
		}
	}
	slices.SortFunc(taken, func(a, b heights) int { return cmp.Compare(a.foot, b.foot) })
	return taken
}

// clearOf is the least distance from level, over it or under it, at
// which words of a size are clear of taken, heights lowest first, and
// inside a plot height tall; over it where the two are as near. Not ok
// where there is none.
func clearOf(taken []heights, level, size, height float64) (distance int, below, ok bool) {
	// Each step goes past the first height in the way, so taken is read
	// once each way. slack is for what the plot's size here, reckoned,
	// may be off the server's.
	const slack = 2
	over, under := float64(wordsDistance), float64(wordsDistance)
	for _, t := range taken {
		if s := wordsSpan(level, over, false, size); t.head+slack > s.foot && t.foot-slack < s.head {
			over = math.Ceil(t.head + slack - level + 2)
		}
	}
	slices.SortFunc(taken, func(a, b heights) int { return cmp.Compare(b.head, a.head) })
	for _, t := range taken {
		if s := wordsSpan(level, under, true, size); t.head+slack > s.foot && t.foot-slack < s.head {
			under = math.Ceil(level - t.foot + slack + 2)
		}
	}
	overFits := wordsSpan(level, over, false, size).head <= height
	underFits := wordsSpan(level, under, true, size).foot >= 0
	switch {
	case overFits && (over <= under || !underFits):
		return int(over), false, true
	case underFits:
		return int(under), true, true
	}
	return 0, false, false
}
