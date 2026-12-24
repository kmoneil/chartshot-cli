package cli

import (
	"fmt"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A Likert chart of one question by a group (t156): --by names a column
// of groups (a role, a team; years of experience in --ranges' ranges),
// and each group is a bar of the shares of its own answers, named with
// how many there are, so that a group of three reads as one. The survey
// runs asked it twice, and --count drew one column's answers by another
// as counts, not as shares about the middle.

// fewAnswers is the answers under which a group's bar is said to move a
// fifth or more for each one.
const fewAnswers = 5

// likertGroups is what a Likert chart by a group says of its rows: the
// question, the column of groups, the rows with no group, which are left
// out, and those with a group and no answer.
type likertGroups struct {
	question, by string
	left, blank  int
	// ranges is --ranges' note, where the groups are ranges of numbers.
	ranges []string
}

// byGroups is t's one question, qs's, as a table of a column for each
// group in --by's column, in the order they are met, or in --ranges'
// order where it holds numbers: each column that group's answers, and
// blank past them. A group with no answers has no column.
func (t *csvTable) byGroups(qs []int, ask csvAsk) (*csvTable, []int, *likertGroups, *report.Report) {
	bi, bad := t.column("--by", ask.by)
	if bad != nil {
		return nil, nil, nil, bad
	}
	if len(qs) > 1 {
		names := make([]string, len(qs))
		for n, i := range qs {
			names[n] = t.header[i]
		}
		return nil, nil, nil, csvUsage("--by draws one question's answers by group, and %d are to be drawn (%s): -y names one",
			len(qs), listed(firstFew(names, 3)))
	}
	q := qs[0]
	if bi == q {
		return nil, nil, nil, csvUsage("--by names %s, which is the question: it names the column of groups (a role, a team)", t.header[bi])
	}
	by := &likertGroups{question: t.header[q], by: t.header[bi]}
	src := t
	if edges, _ := rangeEdges(ask.ranges); edges != nil {
		t.readNumbers(ask.decimal, bi)
		if src, _, by.ranges, bad = t.inRanges(bi, edges); bad != nil {
			return nil, nil, nil, bad
		}
	}
	var groups []string
	answers := map[string][]string{}
	for _, row := range src.rows {
		g, a := strings.TrimSpace(row[bi]), strings.TrimSpace(row[q])
		switch {
		case g == "":
			by.left++
			continue
		case a == "":
			by.blank++
			continue
		}
		if _, met := answers[g]; !met {
			groups = append(groups, g)
		}
		answers[g] = append(answers[g], a)
	}
	if len(groups) == 0 {
		return nil, nil, nil, invalidCSV(fmt.Sprintf("%s has no row with both a group in %s and an answer to %s", t.shown, by.by, by.question),
			"--by names the column of groups, and -y the question")
	}
	groups = inOrder(groups, ask.byOrder)
	most := 0
	for _, g := range groups {
		most = max(most, len(answers[g]))
	}
	out := &csvTable{shown: t.shown, header: groups, lines: make([]int, most), clock: t.clock}
	for r := range most {
		row := make([]string, len(groups))
		for c, g := range groups {
			if r < len(answers[g]) {
				row[c] = answers[g][r]
			}
		}
		out.rows = append(out.rows, row)
	}
	cols := make([]int, len(groups))
	for c := range cols {
		cols[c] = c
	}
	return out, cols, by, nil
}

// barName is the name of a Likert chart's bar: its question's, or by a
// group, the group's and how many answers its shares are of.
func (by *likertGroups) barName(name string, answers int) string {
	if by == nil {
		return name
	}
	return fmt.Sprintf("%s (n=%d)", name, answers)
}

// notes is what stderr says of a Likert chart by a group: what it drew,
// of how many rows, and what was left out; and the groups so small that
// each answer moves their bar a fifth or more. names are the bars' names,
// as notes say them, rows the file's rows, asked each group's answers.
func (by *likertGroups) notes(names []string, groups []string, asked []int, given []reply, rows int) []string {
	notes := []string{fmt.Sprintf("likert of %s by %s, %d %s (%s), each a bar of the shares of its own answers, %s to %s, %d %s",
		by.question, by.by, len(groups), plural(len(groups), "group", "groups"), listed(names), given[0].name, given[len(given)-1].name,
		rows, plural(rows, "row", "rows"))}
	notes = append(notes, by.ranges...)
	if by.left > 0 {
		notes = append(notes, doubt(fmt.Sprintf("left out %d %s with nothing in %s", by.left, plural(by.left, "row", "rows"), by.by)))
	}
	if by.blank > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%s has no answer on %d %s: each group's shares are of its rows that have one", by.question, by.blank, plural(by.blank, "row", "rows"))))
	}
	for g, name := range groups {
		if asked[g] < fewAnswers {
			notes = append(notes, fmt.Sprintf("%s's bar is of %d %s, so each is %d%% of it", name, asked[g], plural(asked[g], "answer", "answers"), 100/asked[g]))
		}
	}
	return notes
}

// likertDescribed is what a Likert chart shows, for its alternative text
// (t304): its questions, or its question by its groups, the scale from
// one end to the other, and how many rows answered: the file's, asIs,
// where t is a column a group, as long as the largest (t569).
func likertDescribed(t, asIs *csvTable, by *likertGroups, qs []int, said []string, given []reply) string {
	ends := given[0].name + " to " + given[len(given)-1].name
	if by != nil {
		t = asIs
	}
	rows := fmt.Sprintf("%d %s", len(t.rows), plural(len(t.rows), "row", "rows"))
	if by != nil {
		return altFitted(fmt.Sprintf("Likert chart of %s by %s, %d %s (%s): each a bar of the shares of its own answers, %s, of %s.",
			by.question, by.by, len(qs), plural(len(qs), "group", "groups"), listed(said), ends, rows), nil)
	}
	return altFitted(fmt.Sprintf("Likert chart of %d %s (%s): each a bar of the shares of its answers, %s, of %s.",
		len(qs), plural(len(qs), "question", "questions"), listed(said), ends, rows), nil)
}

// likertSaid is the first of a Likert chart's notes: what it drew, of
// how many rows, and what each bar's shares leave out. t is the table
// its bars are columns of, asIs the file's, said the bars' names as the
// note lists them, and asked each bar's answers.
func likertSaid(t, asIs *csvTable, by *likertGroups, qs []int, said []string, asked []int, given []reply) []string {
	around := nonEmpty([]string{asIs.aroundNote(), asIs.readAs})
	if by != nil {
		groups := make([]string, len(qs))
		for q, i := range qs {
			groups[q] = t.header[i]
		}
		return append(by.notes(said, groups, asked, given, len(asIs.rows)), around...)
	}
	notes := []string{fmt.Sprintf("likert of %d %s (%s), each a bar of the shares of its answers, %s to %s, %d %s",
		len(qs), plural(len(qs), "question", "questions"), listed(said), given[0].name, given[len(given)-1].name, len(t.rows), plural(len(t.rows), "row", "rows"))}
	notes = append(notes, around...)
	for q, i := range qs {
		if blank := len(t.rows) - asked[q]; blank > 0 {
			notes = append(notes, doubt(fmt.Sprintf("%s has no answer on %d %s: its shares are of the %d that have one", t.header[i], blank, plural(blank, "row", "rows"), asked[q])))
		}
	}
	return notes
}

// bars is what n of a Likert chart's bars are: questions, or groups.
func (by *likertGroups) bars(n int) string {
	if by == nil {
		return plural(n, "question", "questions")
	}
	return plural(n, "group", "groups")
}

// longNote says that the longest bar's name is past the room left of
// the bars, and how a question's is given a shorter one.
func (by *likertGroups) longNote(longest, most int) string {
	if by == nil {
		return fmt.Sprintf("the longest question is %d characters, and the left of the image has room for %d: --name COLUMN=NAME gives one a shorter name", longest, most)
	}
	return fmt.Sprintf("the longest group's name is %d characters with its count, and the left of the image has room for %d", longest, most)
}
