package cli

import (
	"fmt"
	"strings"
)

// forestSaid is a forest plot's description (t416): its rows, each a
// point with its interval about the line at no effect, and which lie
// wholly to one side of the line, each with its number and its
// interval, the rest counted. It was described as a horizontal bar
// chart whose highest point, the least certain, was its headline, and
// nothing said which intervals cross the line, which is what the chart
// is read by. marked is what --mark adds after the lead.
func (p csvPlot) forestSaid(names []string, marked string) string {
	t, vi, g := p.t, p.ys[0], *p.target
	line := p.numberSaid(vi, g.level)
	var parts []altPart
	cross, with := 0, 0
	for _, side := range []string{"over", "under"} {
		for r, row := range t.rows {
			v, gap, _ := t.cell(vi, row[vi])
			lh, ok := t.interval[strings.TrimSpace(row[p.xi])]
			if gap || !ok {
				continue
			}
			over, under := lh[0] > g.level && lh[1] > g.level, lh[0] < g.level && lh[1] < g.level
			if side == "over" {
				with++
				if !over && !under {
					cross++
				}
			}
			if side == "over" && over || side == "under" && under {
				name := p.xAt(r)
				parts = append(parts, altPart{
					fmt.Sprintf(" %s lies wholly %s %s: %s, %s to %s.", name, side, line, p.numberSaid(vi, v), p.numberSaid(vi, lh[0]), p.numberSaid(vi, lh[1])),
					fmt.Sprintf(" %s lies wholly %s %s.", name, side, line),
				})
			}
		}
	}
	lead := fmt.Sprintf("%s of %s by %s, %s", forestLead, altNames(names), t.header[p.xi], intervalsSaid(p.numbersIn(vi), with, cross, line))
	return altFittedAs(lead+marked, parts, "row", "rows")
}

// intervalsSaid is how many rows a forest plot has, how many of them with
// an interval (a row with no low or no high is a point alone, t569), and
// how many of those cross line.
func intervalsSaid(rows, with, cross int, line string) string {
	each := "each with its interval"
	if with < rows {
		each = fmt.Sprintf("%d with %s", with, plural(with, "its interval", "their intervals"))
	}
	said := fmt.Sprintf("%d %s, %s, against %s", rows, plural(rows, "row", "rows"), each, line)
	switch {
	case cross == with && with == 1:
		return said + ": its interval crosses it."
	case cross == with && with > 0:
		return said + ": every interval crosses it."
	case cross > 0:
		return said + fmt.Sprintf(", %d crossing it.", cross)
	}
	return said + "."
}

// markedSaid is what --mark draws on the chart, as a description says
// it after its lead (t416): each mark's name and where it stands, as
// given, three at most and how many more. The releases a chart of
// downloads was drawn to show were in no word of it. Marks with no name,
// and the comments of --mark-from, are not said. "" for none.
func (p csvPlot) markedSaid() string {
	var said []string
	for _, m := range p.marks {
		if m.label == "" || m.line > 0 {
			continue
		}
		said = append(said, fmt.Sprintf("%s (%s)", m.label, strings.ReplaceAll(strings.TrimSpace(m.at), "/", " to ")))
	}
	if len(said) == 0 {
		return ""
	}
	return " Marked: " + listed(firstFew(said, altSeries)) + "."
}
