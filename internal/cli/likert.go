package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// likertMistake is what is wrong with the options given beside --type
// likert; "" for nothing.
func (a csvAsk) likertMistake() string {
	switch {
	case a.totals && a.kind != "likert":
		return "--totals writes each side's total at the ends of a Likert chart's bars: give --type likert"
	case a.kind != "likert":
	case a.x != "":
		return "-x names the column along x, and a Likert chart has none: each row is one person's answers, and -y names the questions"
	case a.split || a.every != "" || a.to != "" || a.count || a.sum || a.mean || a.ratio != "" || a.target != "" || a.limit != "" ||
		len(a.highlight) > 0 || a.labels || a.unit != "" || a.share || a.scale != "" || a.sameScale || a.across > 0:
		return "--type likert counts each question's answers itself, as shares, in its scale's colours: it takes -y, --by and --ranges, --order, --sort, --totals, --name, --title, --subtitle, --slide and --over, besides the file's settings (-w, -h, --dpr, --locale)"
	case a.ranges != "" && a.by == "":
		return "--ranges puts the numbers of --by's column into ranges, for a Likert chart's groups: give --by too"
	}
	return ""
}

// neutrals are the answers of scales that lie in the middle of one,
// neither for nor against.
var neutrals = []string{"neutral", "neither agree nor disagree", "neither satisfied nor dissatisfied", "neither", "undecided",
	"sometimes", "occasionally", "average", "medium", "moderate"}

// The colours of a Likert chart: against, from the strongest answer to
// the mildest; the middle; and for, likewise.
var (
	againstStrong, againstMild = [3]float64{0xb8, 0x54, 0x0a}, [3]float64{0xf2, 0xb5, 0x6b}
	forStrong, forMild         = [3]float64{0x1f, 0x5f, 0xae}, [3]float64{0x8f, 0xb8, 0xf0}
)

const (
	neutralColour = "#d3d7de"
	// zeroLine is the line at 0, where against meets for: the category
	// axis's own, which is drawn under the bars, so it shows between
	// them and never through a number (t175). It is a grey quiet on a
	// light page and a dark, as the theme's own axis colour is not.
	zeroLine = "#8c959f"
	darkInk  = "#0d1220"
	// labelRoom is the pixels a part of a bar needs for its number
	// (38%), and drawnWide the width an image has unless told.
	labelRoom, drawnWide = 24, 600
	// slideWide is the width --slide lays a chart out for.
	slideWide = 800
)

// smallShare is the share, in percent, under which a part of a bar has
// no room for its number, in an image wide pixels wide: 5 at the least,
// and more where long questions, a wide reach or a narrow image leave
// the bars less of it; 100 where they are left none.
func smallShare(gridLeft int, span float64, wide int) float64 {
	room := float64(wide - gridLeft - 24)
	if room <= 0 {
		return 100
	}
	return min(100, max(5, math.Ceil(labelRoom*span/room)))
}

// smallNote says that a share under small has no number on it, and,
// while a wider image would have room for more of them, that it would.
func smallNote(small float64) string {
	note := fmt.Sprintf("a share under %g%% is drawn without its number, for want of room", small)
	if small > 5 {
		note += ": a wider image (-w) has room for more"
	}
	return note
}

// likertWide is the width a Likert chart is drawn at, as far as csv
// knows: the one its file carries (-w's, --slide's, --over's file's),
// or else the one --slide's note asks for, or the one an image has
// unless told; and usual, that width as text of the usual size has it,
// a slide's being a third larger.
func (a csvAsk) likertWide(tall int) (wide, usual int) {
	wide = drawnWide
	if a.slide {
		wide = slideWide
	}
	if w := a.carried(tall).width.v; w != nil {
		wide = *w
	}
	if a.slide {
		return wide, wide * 3 / 4
	}
	return wide, wide
}

// seamless is o with the right end of its axis a hair further out, so
// that 0, where the two halves of the middle answer meet, is on a whole
// pixel of an image wide pixels wide. On a part of a pixel each half
// covers a part of that column, and the page shows between them: a pale
// line down the middle answer, at any --dpr. The bars are narrower by
// under a pixel for it. o as it is where the ends lo and hi, or the
// grid's edges, are not the numbers csv wrote (--over's file's are its
// own); and drawn at another width than wide the line may be back.
func seamless(o obj, wide int, lo, hi float64) obj {
	grid, axis := objOf(keyOf(o, "grid")), objOf(keyOf(o, "xAxis"))
	left, okLeft := keyOf(grid, "left").(int)
	right, okRight := keyOf(grid, "right").(int)
	if !okLeft || !okRight || keyOf(axis, "min") != any(lo) || keyOf(axis, "max") != any(hi) {
		return o
	}
	plot := float64(wide - left - right)
	at := math.Floor(plot * -lo / (hi - lo))
	if at < 1 {
		return o
	}
	// Six places put 0 within a thousandth of a pixel of a whole one.
	end := math.Round(-lo*(plot-at)/at*1e6) / 1e6
	return setKey(o, "xAxis", setKey(axis, "max", end))
}

// shade is the colour of the nth of count answers on one side, counted
// from the strongest, and the ink that reads on it.
func shade(strong, mild [3]float64, n, count int) (colour, ink string) {
	at := 0.3
	if count > 1 {
		at = float64(n) / float64(count-1)
	}
	var c [3]float64
	for i := range c {
		c[i] = math.Round(strong[i] + (mild[i]-strong[i])*at)
	}
	ink = "#ffffff"
	if 0.299*c[0]+0.587*c[1]+0.114*c[2] > 150 {
		ink = darkInk
	}
	return fmt.Sprintf("#%02x%02x%02x", int(c[0]), int(c[1]), int(c[2])), ink
}

// reply is one of a Likert chart's answers: its name as the chart says
// it, and its side, -1 against, 0 the middle, 1 for.
type reply struct {
	name string
	side int
}

// sides is a scale's answers, lower case and from least to most, each
// with its side: about the scale's neutral answers when it has them
// (those all one answer, the middle); else, as --order's are, about the
// middle one of an odd number, or in two halves.
func sides(scale []string, known bool) (answers []reply, of map[string]int) {
	first, last := -1, -1
	for i, name := range scale {
		if known && slices.Contains(neutrals, name) {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		first, last = len(scale)/2, len(scale)/2-1
		if len(scale)%2 == 1 {
			last = first
		}
	}
	of = map[string]int{}
	for i, name := range scale {
		side := 0
		switch {
		case i < first:
			side = -1
		case i > last:
			side = 1
		}
		if side == 0 && i > first {
			// A second name for the middle is the same answer.
			of[name] = of[scale[first]]
			continue
		}
		of[name] = len(answers)
		answers = append(answers, reply{name: name, side: side})
	}
	return answers, of
}

// surveyHint says that the columns of t that are neither x (xi) nor
// drawn (ys), and hold answers on a scale csv knows, two or more of its
// answers each, are a survey's questions, which --type likert draws; ""
// where none is. A survey drawn as csv draws a file was a bar per
// respondent, its questions left out unsaid (t415).
func (t *csvTable) surveyHint(xi int, ys []int) string {
	var names []string
	var on []string
	for i := range t.header {
		if i == xi || slices.Contains(ys, i) || t.numeric(i) {
			continue
		}
		answers := map[string]bool{}
		for _, row := range t.rows {
			if v := strings.ToLower(strings.TrimSpace(row[i])); v != "" {
				answers[v] = true
			}
		}
		for _, s := range scales {
			if ok, _, _ := t.fits(i, s); ok && len(answers) > 1 {
				names = append(names, t.header[i])
				if on == nil {
					on = s
				}
				break
			}
		}
	}
	if len(names) == 0 {
		return ""
	}
	shown := firstFew(names, 3)
	if len(names) > len(shown) {
		shown = append(shown, fmt.Sprintf("%d more", len(names)-len(shown)))
	}
	return fmt.Sprintf("%s %s answers on a scale, %s to %s: --type likert draws each question as a bar of the shares of its answers",
		listed(shown), plural(len(names), "holds", "hold"), upperFirst(on[0]), upperFirst(on[len(on)-1]))
}

// surveyNotes is surveyHint's note, where neither a --type nor a column
// was asked for: what is asked for is the chart wanted.
func (t *csvTable) surveyNotes(xi int, ys []int, ask csvAsk) []string {
	if ask.kind != "" || ask.y != "" {
		return nil
	}
	return nonEmpty([]string{t.surveyHint(xi, ys)})
}

// upperFirst is s with its first letter upper case: a scale's answer as
// a sentence names it.
func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// fits is whether column i holds an answer, and nothing but the answers
// of scale; and its first cell that is none of them, with its line.
func (t *csvTable) fits(i int, scale []string) (ok bool, line int, cell string) {
	some := false
	for r, row := range t.rows {
		v := strings.TrimSpace(row[i])
		if v == "" {
			continue
		}
		if !slices.Contains(scale, strings.ToLower(v)) {
			return false, t.lines[r], v
		}
		some = true
	}
	return some, 0, ""
}

// asked is the columns y names, after commas; or every column, for "".
func (t *csvTable) asked(y string) ([]int, *report.Report) {
	var among []int
	for _, name := range splitNames(y) {
		i, bad := t.column("-y", name)
		if bad != nil {
			return nil, bad
		}
		among = append(among, i)
	}
	if y != "" {
		return among, nil
	}
	for i := range t.header {
		among = append(among, i)
	}
	return among, nil
}

// questions is the columns a Likert chart draws and the scale their
// answers are on, lower case and from least to most: -y's columns or
// every column of answers, on --order's scale or the one of those csv
// knows that the most of them are on. known is whether it is one of
// those.
func (t *csvTable) questions(ask csvAsk) (qs []int, scale []string, known bool, bad *report.Report) {
	among, bad := t.asked(ask.y)
	if bad != nil {
		return nil, nil, false, bad
	}
	on := func(scale []string) (qs []int) {
		for _, i := range among {
			if ok, _, _ := t.fits(i, scale); ok {
				qs = append(qs, i)
			}
		}
		return qs
	}
	if len(ask.order) > 0 {
		for _, name := range ask.order {
			scale = append(scale, strings.ToLower(name))
		}
		qs = on(scale)
	} else {
		for _, s := range scales {
			if fit := on(s); len(fit) > len(qs) {
				qs, scale, known = fit, s, true
			}
		}
	}
	const hint = "--order names the answers, from least to most (--order No,Maybe,Yes)"
	if len(qs) == 0 {
		rep := invalidCSV(fmt.Sprintf("%s has no column whose cells are all answers on one scale, such as Strongly disagree to Strongly agree, so there is no question to draw", t.shown), hint)
		if len(ask.order) > 0 {
			rep = invalidCSV(fmt.Sprintf("%s has no column whose cells are all among --order's answers, %s", t.shown, listed(ask.order)), "-y names the questions, a column each")
		}
		return nil, nil, false, rep
	}
	// A column -y names that is not on the scale is a mistake to say, not
	// a column to leave out.
	for _, i := range among {
		if ask.y == "" || slices.Contains(qs, i) {
			continue
		}
		_, line, cell := t.fits(i, scale)
		if cell == "" {
			return nil, nil, false, invalidCSV(fmt.Sprintf("%s holds no answers, only gaps", t.header[i]), "-y names the questions, a column each")
		}
		return nil, nil, false, invalidCSV(fmt.Sprintf("%s's line %d is %q, which is not an answer on the scale %s to %s", t.header[i], line, cell, scale[0], scale[len(scale)-1]), hint)
	}
	return qs, scale, known, nil
}

// tally is the answers given to each question: shares[q][a] is the
// share, in whole percent, of question q's answers that are answer a,
// and exact[q][a] the same unrounded, for sums of shares (sideTotals,
// reach): 1 Agree and 1 Strongly agree of 6 are 17% each, and their
// rounded sum, 34%, was said of 2 of 6 (t415);
// asked[q] is how many rows answered it; and each answer has the name
// it is first written with. Answers nobody gave are left out, unless
// keep is set, as it is for --order's, which keep the names typed there.
func (t *csvTable) tally(qs []int, answers []reply, of map[string]int, keep bool) (shares, exact [][]float64, asked []int, given []reply, kept []int) {
	counts := make([][]int, len(qs))
	seen := make([]bool, len(answers))
	answers = slices.Clone(answers)
	for q, i := range qs {
		counts[q] = make([]int, len(answers))
		for _, row := range t.rows {
			v := strings.TrimSpace(row[i])
			if v == "" {
				continue
			}
			a := of[strings.ToLower(v)]
			if !seen[a] && !keep {
				// A known scale's answer is said as the file first writes it.
				answers[a].name = v
			}
			seen[a] = true
			counts[q][a]++
		}
	}
	for a := range answers {
		if seen[a] || keep {
			kept = append(kept, a)
			given = append(given, answers[a])
		}
	}
	shares, exact = make([][]float64, len(qs)), make([][]float64, len(qs))
	asked = make([]int, len(qs))
	for q := range qs {
		for _, c := range counts[q] {
			asked[q] += c
		}
		for _, a := range kept {
			share := 100 * float64(counts[q][a]) / float64(asked[q])
			shares[q], exact[q] = append(shares[q], math.Round(share)), append(exact[q], share)
		}
	}
	return shares, exact, asked, given, kept
}

// likertSeries is the bars' series: the middle answer halved to either
// side of 0, then each side's answers from the mildest outward, as a
// stack is built; with the reach of the bars to the left and right.
func likertSeries(given []reply, shares [][]float64, small float64) (series []any) {
	var against, for_ []int
	middle := -1
	for a, ans := range given {
		switch ans.side {
		case -1:
			against = append(against, a)
		case 0:
			middle = a
		default:
			for_ = append(for_, a)
		}
	}
	bar := func(name, colour string) obj {
		return obj{{"name", name}, {"type", "bar"}, {"stack", "answers"}, {"barWidth", 30}, {"itemStyle", obj{{"color", colour}}}}
	}
	// The middle answer is halved to either side of 0, and its number,
	// the whole share, is written once, on the half to the right, set at
	// its left end and centred there: at 0, the middle of the whole.
	// Each half had none, and the middle answer went without a number
	// (t175). It has room where the whole does.
	half := func(sign float64) {
		if middle < 0 {
			return
		}
		var data compact
		for q := range shares {
			s := shares[q][middle]
			switch {
			case sign < 0:
				data = append(data, signed(sign, s/2))
			case s < small:
				data = append(data, obj{{"value", s / 2}, {"label", obj{{"show", false}}}})
			default:
				data = append(data, obj{{"value", s / 2}, {"label", obj{{"formatter", fmt.Sprintf("%g%%", s)}}}})
			}
		}
		s := bar(given[middle].name, neutralColour)
		if sign > 0 {
			s = append(s, kv{"label", obj{{"show", true}, {"position", "insideLeft"}, {"align", "center"}, {"distance", 0},
				{"color", darkInk}, {"fontSize", 11}}})
		}
		series = append(series, append(s, kv{"data", data}))
	}
	side := func(list []int, sign float64, strong, mild [3]float64) {
		for n, a := range list {
			// Each side is stacked from 0 outward: its strongest is last.
			colour, ink := shade(strong, mild, len(list)-1-n, len(list))
			var data compact
			for q := range shares {
				s := shares[q][a]
				switch {
				case s < small:
					data = append(data, obj{{"value", signed(sign, s)}, {"label", obj{{"show", false}}}})
				case sign < 0:
					data = append(data, obj{{"value", -s}, {"label", obj{{"formatter", fmt.Sprintf("%g%%", s)}}}})
				default:
					data = append(data, s)
				}
			}
			series = append(series, append(bar(given[a].name, colour),
				kv{"label", obj{{"show", true}, {"formatter", "{c}%"}, {"color", ink}, {"fontSize", 11}}}, kv{"data", data}))
		}
	}
	half(-1)
	// Against is stacked from 0 outward: the mildest first.
	slices.Reverse(against)
	side(against, -1, againstStrong, againstMild)
	half(1)
	side(for_, 1, forStrong, forMild)
	return series
}

// sideTotals is, with --totals, the series that write each side's total
// share past its end (t201): '57% disagree' was the audience's sum to
// do. The middle answer is in neither. Each is a sliver stacked last on
// its side, unseen, its label out past it in the side's strongest
// colour; not in the legend, which names the answers. Each total is of
// the exact shares, rounded once (tally).
func (a csvAsk) sideTotals(given []reply, exact [][]float64) []any {
	if !a.totals {
		return nil
	}
	end := func(sign int, strong [3]float64, name, position string) obj {
		var data compact
		for q := range exact {
			total := 0.0
			for at, ans := range given {
				if ans.side == sign {
					total += exact[q][at]
				}
			}
			data = append(data, obj{{"value", float64(sign) * 0.001}, {"label", obj{{"formatter", fmt.Sprintf("%g%%", math.Round(total))}}}})
		}
		colour, _ := shade(strong, strong, 0, 1)
		return obj{{"name", name}, {"type", "bar"}, {"stack", "answers"}, {"barWidth", 30}, {"itemStyle", obj{{"color", "rgba(0,0,0,0)"}}},
			{"label", obj{{"show", true}, {"position", position}, {"color", colour}, {"fontSize", 11}, {"fontWeight", "bold"}}}, {"data", data}}
	}
	return []any{end(-1, againstStrong, "total against", "left"), end(1, forStrong, "total for", "right")}
}

// totalsRoom is, with --totals, the share each end of the axis is moved
// out by, for a total's label past the longest bar, 100% at 11 pixels:
// at the end, it was written over the question's name. span is the
// bars' reach, left and right; the plot is the image's width, usual,
// less the names' room and the right margin. No more than the bars'
// reach: an image too narrow for the names (200 wide) has no room for
// the totals either, and stderr's warnings say so.
func (a csvAsk) totalsRoom(gridLeft, usual int, span float64) float64 {
	if !a.totals {
		return 0
	}
	label := textWidth("100%", 11) + 8
	plot := float64(usual - gridLeft - 24)
	return min(math.Ceil(label*span/max(plot-2*label, 1)), math.Ceil(span))
}

// signed is the share s on the side sign: 0 as itself, where -1 times
// it is -0, which the option wrote for an answer nobody gave.
func signed(sign, s float64) float64 {
	if s == 0 {
		return 0
	}
	return sign * s
}

// reach is how far the bars go to the left and to the right of 0, in
// percent, and favour each question's share of answers for.
func reach(given []reply, shares [][]float64) (left, right float64, favour []float64) {
	for q := range shares {
		l, r := 0.0, 0.0
		for a, ans := range given {
			switch ans.side {
			case -1:
				l += shares[q][a]
			case 0:
				l, r = l+shares[q][a]/2, r+shares[q][a]/2
			default:
				r += shares[q][a]
			}
		}
		left, right = max(left, l), max(right, r)
		favour = append(favour, r-l)
	}
	return left, right, favour
}

// sideShares is each question's share of answers against and its share
// for, the middle answer in neither, as --totals writes them.
func sideShares(given []reply, shares [][]float64) (against, favoured []float64) {
	for q := range shares {
		l, r := 0.0, 0.0
		for a, ans := range given {
			switch ans.side {
			case -1:
				l += shares[q][a]
			case 1:
				r += shares[q][a]
			}
		}
		against, favoured = append(against, l), append(favoured, r)
	}
	return against, favoured
}

// ranked is the questions qs in --sort's order: of favour, the share of
// answers for less the share against, desc the best liked first; or by
// one side's share, its most first (for, against), as --totals writes
// it, where by favour 70, 61, 63, 55, 40 against read unsorted (t447);
// their shares, exact shares and answers with them. side is each
// question's share against and for (sideShares).
func ranked(qs []int, shares, exact [][]float64, asked []int, favour []float64, side [2][]float64, order string) ([]int, [][]float64, [][]float64, []int) {
	at := make([]int, len(qs))
	for i := range at {
		at[i] = i
	}
	key := map[string][]float64{"desc": favour, "asc": favour, "against": side[0], "for": side[1]}[order]
	slices.SortStableFunc(at, func(a, b int) int {
		if order == "asc" {
			a, b = b, a
		}
		return cmp.Compare(key[b], key[a])
	})
	outQ, outS, outE, outA := make([]int, len(qs)), make([][]float64, len(qs)), make([][]float64, len(qs)), make([]int, len(qs))
	for n, i := range at {
		outQ[n], outS[n], outE[n], outA[n] = qs[i], shares[i], exact[i], asked[i]
	}
	return outQ, outS, outE, outA
}

// likert is the option that draws t as a Likert chart: a row is one
// person's answers, a column a question, and each question a bar of
// the shares of its answers, those against to the left of the middle
// and those for to the right, as the bar-likert example is built.
func (t *csvTable) likert(ask csvAsk) report.Report {
	qs, scale, known, bad := t.questions(ask)
	if bad != nil {
		return *bad
	}
	asIs := t
	if t, bad = t.renamed(-1, qs, ask.name); bad != nil {
		return *bad
	}
	var by *likertGroups
	if ask.by != "" {
		if t, qs, by, bad = t.byGroups(qs, ask); bad != nil {
			return *bad
		}
		// The bars are the groups: the question is the title.
		ask.title = cmp.Or(ask.title, by.question)
	}
	answers, of := sides(scale, known)
	if !known {
		// --order's names are said as they were typed.
		for a := range answers {
			answers[a].name = ask.order[slices.Index(scale, answers[a].name)]
		}
	}
	shares, exact, asked, given, _ := t.tally(qs, answers, of, !known)
	// The bars reach as far as they are drawn, their rounded shares; the
	// favour --sort ranks by is of the exact ones.
	left, right, _ := reach(given, shares)
	_, _, favour := reach(given, exact)
	if ask.sort != "" {
		against, favoured := sideShares(given, exact)
		qs, shares, exact, asked = ranked(qs, shares, exact, asked, favour, [2][]float64{against, favoured}, ask.sort)
	}

	var names, legend []any
	longest := 0
	for q, i := range qs {
		name := by.barName(t.header[i], asked[q])
		names = append(names, name)
		longest = max(longest, len([]rune(name)))
	}
	for _, a := range given {
		legend = append(legend, a.name)
	}
	// The height each bar needs, and the height drawn: a slide's bars
	// and text are a third larger, in an image 450 high.
	top := 16
	if ask.title != "" {
		top = 48
	}
	height, drawnHigh := top+48+46*len(qs), 400
	if ask.slide {
		height, drawnHigh = height*4/3, 450
	}
	// tall is the height the bars ask for where the image's would crowd
	// them, which a slide's file carries (t174), else 0.
	tall := 0
	if height > drawnHigh {
		tall = height
	}
	wide, usual := ask.likertWide(tall)
	// most is the characters of a question that the left of the image
	// has room for: 40, or fewer where three fifths of the image is less,
	// so that the bars keep the rest. At 160 wide, 40 characters' room
	// was wider than the image, and no bar drew (W1214, t389).
	most := max(1, min(40, (usual*3/5-24)/7))
	var o obj
	if ask.title != "" {
		o = append(o, kv{"title", obj{{"text", ask.title}, {"left", 16}, {"top", 12}}})
	}
	round := func(v float64) float64 { return math.Ceil((v+1)/5) * 5 }
	gridLeft := 24 + 7*min(longest, most)
	room := ask.totalsRoom(gridLeft, usual, left+right)
	lo, hi := -round(left+room), round(right+room)
	small := smallShare(gridLeft, hi-lo, usual)
	o = append(o,
		kv{"legend", obj{{"bottom", 10}, {"left", "center"}, {"data", legend}}},
		kv{"grid", obj{{"left", gridLeft}, {"right", 24}, {"top", top}, {"bottom", 48}}},
		kv{"xAxis", obj{{"type", "value"}, {"min", lo}, {"max", hi}, {"axisLabel", obj{{"show", false}}}, {"splitLine", obj{{"show", false}}}}},
		kv{"yAxis", obj{{"type", "category"}, {"inverse", true}, {"axisTick", obj{{"show", false}}},
			{"axisLine", obj{{"show", true}, {"onZero", true}, {"lineStyle", obj{{"color", zeroLine}, {"width", 1}}}}}, {"data", names}}},
		kv{"series", slices.Concat(likertSeries(given, shares, small), ask.sideTotals(given, exact))})
	said := make([]string, len(names))
	for n, name := range names {
		said[n] = name.(string)
	}
	if len(said) > 4 {
		said = append(said[:3:3], fmt.Sprintf("%d more", len(said)-3))
	}
	o = withDescription(o, ledByTitle(ask.givenTitle(), likertDescribed(t, by, qs, said, given)))
	o, laid, bad := dressed(o, ask)
	if bad != nil {
		return *bad
	}
	text := format(seamless(o, wide, lo, hi))

	notes := likertSaid(t, asIs, by, qs, said, asked, given)
	if slices.ContainsFunc(shares, func(row []float64) bool {
		return slices.ContainsFunc(row, func(s float64) bool { return s > 0 && s < small })
	}) {
		notes = append(notes, smallNote(small))
	}
	if longest > most {
		notes = append(notes, by.longNote(longest, most))
	}
	switch ask.sort {
	case "desc", "asc":
		first := map[string]string{"desc": "most for", "asc": "most against"}[ask.sort]
		notes = append(notes, fmt.Sprintf("--sort %s orders the bars by the share of answers for less the share against, the %s first: %s", ask.sort, first, said[0]))
	case "for", "against":
		notes = append(notes, fmt.Sprintf("--sort %s orders the bars by the share of answers %s, the middle answer in neither, the most first: %s", ask.sort, ask.sort, said[0]))
	}
	if tall > 0 {
		if note := tallNote(fmt.Sprintf("%d %s", len(qs), by.bars(len(qs))), "for each bar", tall, tall, ask.slideSized(), ask.givenHeight()); note != "" {
			notes = append(notes, note)
		}
	}
	notes = slices.Concat(notes, laid, ask.slideNotes(tall))
	notes = append(notes, ask.sizeNote(text, "labels", false, 1)...)
	notes, aside := csvAside(notes, 1)
	return ask.carry(report.Report{Option: json.RawMessage(text), Text: text, Aside: aside, Notes: notes}, tall)
}
