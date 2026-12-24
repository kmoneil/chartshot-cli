package cli

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
	"github.com/kmoneil/chartshot-cli/internal/shell"
)

// A second file joined on x (t498): --join FILE puts FILE's columns of
// numbers beside the first file's, a row for each x either has. A share
// against an index came as two files in two forms, a broker's export
// with 11/30/2026 and $86.75 and an index's with 2025-01-02 and
// 5921.74, and was merged in a script each time before --rebase could
// compare them; a training run's files, one a run, likewise.
//
// Each file is read as a file of its own is: its dates as it writes
// them, its numbers by its own decimal mark (joined.marks), its rows
// under the data left out, and what is said of that names it. Rows are
// matched by what x holds, a date's instant, a number's value or a
// name; a joined file has one row for each. A row one file has no x for
// is no gap in its columns: its line runs through (runsThrough).

// maxJoined is the most files --join puts beside the first: with it,
// as many as --split draws panels.
const maxJoined = maxPanels - 1

// joinedFiles is what a table put together of two files or more keeps of
// them. Its maps are by a column's name in the table, which stays as
// columns are added and left out before the numbers are read.
type joinedFiles struct {
	// stems is each file's name for a column, the first file's first:
	// its file's, with no directory and no extension.
	stems []string
	// of is the file of each column a joined file gave, 1 for the first
	// joined; a column of none is the first file's.
	of map[string]int
	// marks is the decimal mark each such column's numbers are read
	// with, its own file's.
	marks map[string]rune
	// has is the x's each file has a row for, as the table writes them.
	has []map[string]bool
	// each is the columns a name stands for that more than one file
	// has, each named for its file: what -y NAME draws.
	each map[string][]string
	// notes is what stderr says of the join and of each joined file.
	notes []string
}

// joinKinds are the chart types --join draws: those of columns of
// numbers along x.
var joinKinds = []string{"", "line", "bar", "stacked-bars", "line-stacked", "bar-horizontal", "scatter"}

// joinMistake is what is wrong with --join's files as they were given
// with the rest, or "": main is the first file.
func (a csvAsk) joinMistake(files []string, main string) string {
	stdins := 0
	for _, name := range append([]string{main}, files...) {
		if name == "-" {
			stdins++
		}
	}
	switch {
	case len(files) == 0:
		return ""
	case len(files) > maxJoined:
		return fmt.Sprintf("--join puts up to %d files beside the first, and was given %d", maxJoined, len(files))
	case stdins > 1:
		return "--join - reads stdin, which the first file is read from too: name one of them as a file"
	case slices.Contains(files, ""):
		return "--join takes a file's name, and was given none"
	case a.by != "":
		return "--join puts each file's columns of numbers beside the first's along x, and --by reads one long table: join files of a column a series"
	case a.count:
		return "--join puts each file's columns of numbers beside the first's along x, and --count counts one file's rows"
	case !slices.Contains(joinKinds, a.kind):
		return fmt.Sprintf("--join puts each file's columns of numbers beside the first's along x, for a line, bars or a scatter, and --type %s reads one file", a.kind)
	}
	return ""
}

// joinedWith is t with each of files joined to it in turn, read as t
// was (how), on the x column x names.
func (t *csvTable) joinedWith(ctx context.Context, inv *Invocation, files []string, x string, how csvReading) (*csvTable, *report.Report) {
	if column, _, part := strings.Cut(x, ":"); part && !slices.Contains(t.header, x) {
		// -x when:hour is a part of a column's times: the column joins.
		x = strings.TrimSpace(column)
	}
	for _, name := range files {
		other, bad := readCSV(ctx, inv, name, how)
		if bad != nil {
			return nil, bad
		}
		if t, bad = t.joinedTo(other, x, how); bad != nil {
			return nil, bad
		}
	}
	return t, nil
}

// stem is the name a file's columns take where another file has one of
// the same: the file's, with no directory and no extension.
func stem(shown string) string {
	base := filepath.Base(shown)
	return cmp.Or(strings.TrimSuffix(base, filepath.Ext(base)), base)
}

// xKey is what a row is matched by, of its cell s of the x column xi,
// which holds kind: a date's instant, a number's value, else the name;
// with its place among the others where dates and numbers are put in
// order. false for a cell that is none.
func (t *csvTable) xKey(xi int, kind, s string) (key string, order float64, ok bool) {
	s = strings.TrimSpace(s)
	switch kind {
	case "dates":
		at, ok := t.when(s)
		return strconv.FormatInt(at, 10), float64(at), ok
	case "numbers":
		v, gap, ok := t.cell(xi, s)
		return strconv.FormatFloat(v, 'g', -1, 64), v, ok && !gap
	}
	return s, 0, s != ""
}

// xNamedAs is the column of t rows are matched on: the one named as the
// first file's x is, in any case, or its first.
func (t *csvTable) xNamedAs(name string) int {
	return max(0, slices.IndexFunc(t.header, func(h string) bool { return strings.EqualFold(h, name) }))
}

// joinedRow is a row of a joined table: the first file's row, or -1,
// the joined file's, or -1, and its place in the order of dates or
// numbers.
type joinedRow struct {
	a, b  int
	order float64
}

// joinedTo is t with b's columns of numbers beside its own, matched on
// t's x column, the one x names, and b's of that name or its first: a
// row for each x either has, dates and numbers in order, names in t's
// order and then b's. A refusal where their x columns hold different
// things, b has two rows for one x, or no x is in both.
func (t *csvTable) joinedTo(b *csvTable, x string, how csvReading) (*csvTable, *report.Report) {
	xi, bad := t.xRead(x)
	if bad != nil {
		return nil, bad
	}
	bx := b.xNamedAs(t.header[xi])
	if bad := cmp.Or(b.footer(bx), b.datesOnly(bx)); bad != nil {
		return nil, bad
	}
	t.readNumbers(how.decimal, xi)
	said := b.readNumbers(how.decimal, bx)
	if how.gaps {
		b.gapBadCells(bx)
	}
	kind := t.xKind(xi)
	if other := b.xKind(bx); other != kind {
		return nil, invalidCSV(fmt.Sprintf("--join matches the files' rows on x, and %s's %s holds %s where %s's %s holds %s", t.shown, t.header[xi], kind, b.shown, b.header[bx], other),
			"-x names the column of the first file to match on; the joined file's is the one of that name, or its first")
	}
	ys, leftOut, bad := b.columns(bx, "")
	if bad != nil {
		return nil, bad
	}
	at, blank, bad := b.rowOfEach(bx, kind)
	if bad != nil {
		return nil, bad
	}
	rows, both, onlyA := t.matched(b, xi, bx, kind, at)
	if both == 0 {
		hint := "-x names the column of the first file to match on; the joined file's is the one of that name, or its first"
		if kind == "dates" {
			hint = "each file's dates are read as it writes them (--dates month-first or day-first for ones with slashes), and a date is not a time of that day"
		}
		return nil, invalidCSV(fmt.Sprintf("%s and %s have no %s in common to match their rows on: %s's %s starts at %s, and %s's %s at %s",
			t.shown, b.shown, t.header[xi], t.shown, t.header[xi], strings.TrimSpace(t.rows[0][xi]), b.shown, b.header[bx], strings.TrimSpace(b.rows[0][bx])), hint)
	}
	out := *t
	j := t.joined.grown(t, len(b.header))
	out.joined = j
	file := len(j.stems)
	j.stems = append(j.stems, stem(b.shown))
	j.has = append(j.has, map[string]bool{})
	out.header = slices.Clone(t.header)
	var named []string
	for _, i := range ys {
		name := out.joinName(b.header[i], file)
		out.header = append(out.header, name)
		j.of[name], j.marks[name] = file, b.mark(i)
		named = append(named, name)
	}
	out.put(rows, t, b, xi, bx, kind, ys)
	j.notes = slices.Concat(j.notes, b.joinNotes(said, bx, ys, leftOut, blank),
		[]string{t.matchNote(b, xi, bx, kind, both, onlyA, len(at)-both, named)})
	return &out, nil
}

// rowOfEach is b's row for each x of its column bx, by the x's key, and
// how many rows have none. Each x once: which of two rows is beside the
// first file's is nobody's to guess.
func (b *csvTable) rowOfEach(bx int, kind string) (at map[string]int, blank int, bad *report.Report) {
	at = map[string]int{}
	for r, row := range b.rows {
		key, _, ok := b.xKey(bx, kind, row[bx])
		if !ok {
			blank++
			continue
		}
		if first, twice := at[key]; twice {
			return nil, 0, invalidCSV(fmt.Sprintf("%s has two rows for %s, lines %d and %d, and --join takes one row of a joined file for each %s", b.shown, strings.TrimSpace(row[bx]), b.lines[first], b.lines[r], b.header[bx]),
				"put its rows into one first, or draw it alone with --sum or --mean")
		}
		at[key] = r
	}
	return at, blank, nil
}

// put gives out, whose header is t's and then b's columns ys, its rows:
// each of rows from t's or with b's x alone, b's numbers beside them,
// its line the first file's or b's own; and marks the x's each file has
// a row for, b the last of them.
func (out *csvTable) put(rows []joinedRow, t, b *csvTable, xi, bx int, kind string, ys []int) {
	j := out.joined
	file := len(j.has) - 1
	out.rows, out.lines, out.short = make([][]string, len(rows)), make([]int, len(rows)), map[int]int{}
	for n, from := range rows {
		row := make([]string, len(out.header))
		if from.a >= 0 {
			copy(row, t.rows[from.a])
			out.lines[n] = t.lines[from.a]
		} else {
			row[xi], out.lines[n] = b.xText(bx, from.b, kind, t.mark(xi)), b.lines[from.b]
		}
		xText := strings.TrimSpace(row[xi])
		for f := range file {
			if from.a >= 0 && (t.joined == nil || t.joined.has[f][xText]) {
				j.has[f][xText] = true
			}
		}
		if from.b >= 0 {
			j.has[file][xText] = true
			for c, i := range ys {
				row[len(t.header)+c] = b.numberText(i, b.rows[from.b][i])
			}
		}
		out.rows[n] = row
	}
}

// joinedOnce is t with each number a joined file gave (--join) on the
// first of the first file's rows for its x alone, for the rows to be put
// into one: it is one number of that file's, beside each of them, and
// a budget of 100 beside two orders was summed as 200 (t541).
func (t *csvTable) joinedOnce(xi int, ys []int) *csvTable {
	if t.joined == nil {
		return t
	}
	joined := slices.DeleteFunc(slices.Clone(ys), func(i int) bool { return t.fileOf(i) == 0 })
	if len(joined) == 0 {
		return t
	}
	out := *t
	out.rows = slices.Clone(t.rows)
	kind, met := t.xKind(xi), map[string]bool{}
	for r, row := range t.rows {
		key, _, ok := t.xKey(xi, kind, row[xi])
		if !ok || !met[key] {
			met[key] = met[key] || ok
			continue
		}
		out.rows[r] = slices.Clone(row)
		for _, i := range joined {
			out.rows[r][i] = ""
		}
	}
	return &out
}

// matched is the rows of t and b put together, b's by their x's key in
// at: each of t's with b's of its x beside it, then b's that t has no x
// for, dates, times and numbers in order; how many x's are in both, and how
// many of t's are in t alone.
func (t *csvTable) matched(b *csvTable, xi, bx int, kind string, at map[string]int) (rows []joinedRow, both, onlyA int) {
	met, alone := map[string]bool{}, map[string]bool{}
	for r, row := range t.rows {
		key, order, ok := t.xKey(xi, kind, row[xi])
		from, has := at[key]
		switch {
		case ok && has:
			met[key] = true
		case ok:
			from, alone[key] = -1, true
		default:
			from = -1
		}
		rows = append(rows, joinedRow{r, from, order})
	}
	for r, row := range b.rows {
		if key, order, ok := b.xKey(bx, kind, row[bx]); ok && !met[key] && at[key] == r {
			rows = append(rows, joinedRow{-1, r, order})
		}
	}
	if kind == "time" {
		t.orderTimes(rows, b, xi, bx)
	}
	if kind != "labels" {
		slices.SortStableFunc(rows, func(p, q joinedRow) int { return cmp.Compare(p.order, q.order) })
	}
	return rows, len(met), len(alone)
}

// orderTimes gives each of rows its place among the months, quarters or
// times of day of t and b, as a long table's names go (alongOrder): Dec
// 2025 of the second file was drawn after the first's Mar 2026 (t542).
func (t *csvTable) orderTimes(rows []joinedRow, b *csvTable, xi, bx int) {
	both := make([][]string, 0, len(t.rows)+len(b.rows))
	for _, row := range t.rows {
		both = append(both, []string{strings.TrimSpace(row[xi]), "first"})
	}
	for _, row := range b.rows {
		both = append(both, []string{strings.TrimSpace(row[bx]), "joined"})
	}
	place := map[string]float64{}
	for n, x := range (&csvTable{rows: both}).alongOrder(0, 1, false) {
		place[x] = float64(n)
	}
	for n, from := range rows {
		if from.a >= 0 {
			rows[n].order = place[strings.TrimSpace(t.rows[from.a][xi])]
		} else {
			rows[n].order = place[strings.TrimSpace(b.rows[from.b][bx])]
		}
	}
}

// grown is j, or the first file's alone where t is not joined yet, with
// room for a file more: its own maps, so that the table it was is as it
// was.
func (j *joinedFiles) grown(t *csvTable, more int) *joinedFiles {
	out := &joinedFiles{of: make(map[string]int, more), marks: make(map[string]rune, more), each: map[string][]string{}}
	if j == nil {
		out.stems, out.has = []string{stem(t.shown)}, []map[string]bool{{}}
		return out
	}
	out.stems, out.notes = slices.Clone(j.stems), slices.Clone(j.notes)
	for name, file := range j.of {
		out.of[name], out.marks[name] = file, j.marks[name]
	}
	for name, columns := range j.each {
		out.each[name] = slices.Clone(columns)
	}
	// Each file's x's are found again as the rows are put together.
	out.has = make([]map[string]bool, len(j.has))
	for f := range out.has {
		out.has[f] = map[string]bool{}
	}
	return out
}

// joinName is the name t gives a column of the joined file file, called
// name there: its own, or, where a file before it has a column of that
// name, both named for their files (run1 val_loss, run2
// val_loss), the earlier one renamed in t.
func (t *csvTable) joinName(name string, file int) string {
	j := t.joined
	if at := slices.Index(t.header, name); at >= 0 && j.each[name] == nil {
		was := t.unique(j.stems[j.of[name]] + " " + name)
		if f, joinedColumn := j.of[name]; joinedColumn {
			delete(j.of, name)
			j.of[was], j.marks[was] = f, j.marks[name]
			delete(j.marks, name)
		}
		t.header[at] = was
		j.each[name] = []string{was}
	}
	if j.each[name] == nil {
		return t.unique(name)
	}
	own := t.unique(j.stems[file] + " " + name)
	j.each[name] = append(j.each[name], own)
	return own
}

// unique is name, or name with a number after it where t has a column
// called that already: two files of one name, in two directories.
func (t *csvTable) unique(name string) string {
	out := name
	for n := 2; slices.Contains(t.header, out); n++ {
		out = fmt.Sprintf("%s %d", name, n)
	}
	return out
}

// xText is row r's x of b as the joined table writes it, where the
// first file has no row for it: as b writes it, but a number with the
// first file's decimal mark, which its x column is read with.
func (b *csvTable) xText(bx, r int, kind string, mark rune) string {
	s := strings.TrimSpace(b.rows[r][bx])
	if kind != "numbers" {
		return s
	}
	v, _, _ := b.cell(bx, s)
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if mark == ',' {
		text = strings.Replace(text, ".", ",", 1)
	}
	return text
}

// numberText is the cell s of b's column i as the joined table holds
// it: as b writes it where it is a number, and empty where it is a gap
// of any kind, which b's own notes have said with its lines.
func (b *csvTable) numberText(i int, s string) string {
	if _, gap, ok := b.fileCell(i, s); gap || !ok {
		return ""
	}
	if _, _, ok := cell(s, b.mark(i)); !ok {
		// A cell --gaps reads as a gap.
		return ""
	}
	return strings.TrimSpace(s)
}

// joinNotes is what stderr says of b, a joined file, each line naming
// it: how it was read, what around its table and which of its columns
// were left out, and the gaps in those joined.
func (b *csvTable) joinNotes(said []string, bx int, ys []int, leftOut []report.Warning, blank int) []string {
	// Its gaps, with their lines; what unit its numbers are in is said
	// of the table they are joined into, once.
	gaps := *b
	gaps.numbers = slices.Clone(b.numbers)
	for i := range gaps.numbers {
		gaps.numbers[i].currencies = nil
	}
	notes := slices.Concat(nonEmpty([]string{b.readAs}), b.readDates, said, nonEmpty([]string{b.aroundNote()}), gaps.numberNotes(ys))
	for _, w := range leftOut {
		notes = append(notes, doubt(w.Path+" is not joined: "+strings.TrimPrefix(w.Message, "left out: ")))
	}
	if blank > 0 {
		notes = append(notes, doubt(fmt.Sprintf("left out %d %s with nothing in %s", blank, plural(blank, "row", "rows"), b.header[bx])))
	}
	for n, note := range notes {
		if rest, doubted := strings.CutPrefix(note, doubtMark); doubted {
			notes[n] = doubt(b.shown + ": " + rest)
		} else {
			notes[n] = b.shown + ": " + note
		}
	}
	return notes
}

// matchNote says how the rows of t and b matched, always: a join that
// matches a part of what was meant draws a chart that looks whole.
func (t *csvTable) matchNote(b *csvTable, xi, bx int, kind string, both, onlyA, onlyB int, named []string) string {
	one, many := map[string][2]string{"dates": {"date", "dates"}, "numbers": {"number", "numbers"}}[kind], "names"
	if one[0] == "" {
		one = [2]string{"name", many}
	}
	on := t.header[xi]
	if b.header[bx] != on {
		on += ", its " + b.header[bx]
	}
	note := fmt.Sprintf("%s is joined on %s: %d %s in both files", b.shown, on, both, plural(both, one[0], one[1]))
	if onlyA+onlyB > 0 {
		note += fmt.Sprintf(", %d only in %s and %d only in %s", onlyA, t.shown, onlyB, b.shown)
		if kind == "dates" || kind == "numbers" {
			note += ", where the other's line runs through"
		}
	}
	return note + "; it adds " + manyNames(named)
}

// sharedNote says which columns more than one file has, and that each
// is named for its file; "" for none.
func (j *joinedFiles) sharedNote() string {
	names := slices.Sorted(maps.Keys(j.each))
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf("%s %s in more than one file, and each file's is named for it (%s): -y %s draws each file's",
		listed(names), plural(len(names), "is", "are"), strings.Join(j.each[names[0]], ", "), shell.Word(names[0]))
}

// ofEach is y, -y's names, with a name more than one joined file has
// standing for each file's column of it.
func (t *csvTable) ofEach(y string) string {
	if t.joined == nil || y == "" {
		return y
	}
	var names []string
	for _, name := range splitList(y) {
		each := t.joined.each[strings.TrimSpace(name)]
		if each == nil || slices.Contains(t.header, strings.TrimSpace(name)) {
			names = append(names, keepCommas(name))
			continue
		}
		for _, column := range each {
			names = append(names, keepCommas(column))
		}
	}
	return strings.Join(names, ",")
}

// fileOf is the file column i came from, 0 for the first, by the name
// it has or had in the file.
func (t *csvTable) fileOf(i int) int {
	if file, ok := t.joined.of[t.header[i]]; ok {
		return file
	}
	return t.joined.of[t.fileHeader(i)]
}

// joinedMarks gives each column a joined file gave its own file's
// decimal mark, once the first file's is decided (readNumbers).
func (t *csvTable) joinedMarks() {
	if t.joined == nil {
		return
	}
	for i, h := range t.header {
		if mark, ok := t.joined.marks[h]; ok && i < len(t.numbers) {
			t.numbers[i].mark = mark
		}
	}
}

// joinedColumn is whether a joined file gave column i, whose cells say
// nothing of how the first file writes its numbers.
func (t *csvTable) joinedColumn(i int) bool {
	if t.joined == nil || i >= len(t.header) {
		return false
	}
	_, ok := t.joined.of[t.header[i]]
	return ok
}

// joinSaid is what stderr says of the files joined to t, nil for none.
func (t *csvTable) joinSaid() []string {
	if t.joined == nil {
		return nil
	}
	return append(slices.Clone(t.joined.notes), nonEmpty([]string{t.joined.sharedNote()})...)
}

// runsThrough is whether column i's line runs through each row it has
// no number on: a joined table's, where every such row is one its file
// has no x for, another market's holiday, and not a gap of its own.
func (t *csvTable) runsThrough(xi, i int) bool {
	if t.joined == nil {
		return false
	}
	has, through := t.joined.has[t.fileOf(i)], false
	for _, row := range t.rows {
		if _, gap, ok := t.cell(i, row[i]); ok && !gap {
			continue
		}
		if has[strings.TrimSpace(row[xi])] {
			return false
		}
		through = true
	}
	return through
}

// lineSaid is text of a row's line or lines, said as format writes
// them, and "" of a joined table's, whose rows are of two files: the
// row's x, said beside it, finds it in either.
func (t *csvTable) lineSaid(format string, lines ...any) string {
	if t.joined != nil {
		return ""
	}
	return fmt.Sprintf(format, lines...)
}
