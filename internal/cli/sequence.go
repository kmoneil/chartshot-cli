package cli

import (
	"math"
	"strconv"
	"strings"
)

// Whether a name along x that the server leaves out is one the names
// around it give away, as the server's engine reads it (renderers past
// bccc8cf): the next in a run of numbers, dates, quarters,
// months or weekdays, as a reader counts on from the names beside it. A
// name with a digit was once given away whatever it was beside, and now
// only where it counts on, so commit hashes (a1b2c3d, 9f8e7d6) and
// numbered names in no order (Dock 12, Dock 3) are warned of where they
// are left out, and csv turns them for each to be drawn.

// maxRuns is the most runs a name is cut into before it is in no run.
const maxRuns = 12

// runKind is what a run of a name counts by: a number, a month's or a
// weekday's place, or text, which must match for two names to be in one
// run.
type runKind uint8

const (
	runNumber runKind = iota
	runMonth
	runWeekday
	runText
)

// nameRuns is a name cut into the runs a reader counts by: digits, a
// word (a month's or a weekday's name counts by its place), and what is
// between. whole is false past maxRuns runs or for a number too long to
// count: such a name is in no run.
type nameRuns struct {
	kinds  []runKind
	values []uint64
	texts  []string
	whole  bool
}

// runClass is what a byte of a name is: a digit, a letter (any byte of
// a character past ASCII, so März is one word), or neither.
func runClass(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return 0
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= 0x80:
		return 1
	}
	return 2
}

// runsOf is name cut into its runs.
func runsOf(name string) nameRuns {
	r := nameRuns{whole: true}
	for i := 0; i < len(name); {
		start, class := i, runClass(name[i])
		for i < len(name) && runClass(name[i]) == class {
			i++
		}
		if len(r.kinds) == maxRuns {
			return nameRuns{}
		}
		run := name[start:i]
		kind, value := runText, uint64(0)
		switch class {
		case 0:
			n, err := strconv.ParseUint(run, 10, 64)
			if err != nil {
				return nameRuns{}
			}
			kind, value = runNumber, n
		case 1:
			if k, at, ok := calendarWord(run); ok {
				kind, value = k, at
			}
		}
		r.kinds, r.values, r.texts = append(r.kinds, kind), append(r.values, value), append(r.texts, run)
	}
	return r
}

// monthsEnglish and weekdaysEnglish are the names calendarWord counts
// by, each also by its first three letters, as the engine has them: its
// week starts on Sunday, the least a carry resets a weekday to.
var (
	monthsEnglish   = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	weekdaysEnglish = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
)

// calendarWord is word's place in the year or the week where it is a
// month's or a weekday's English name, whole or its first three letters,
// in any case.
func calendarWord(word string) (runKind, uint64, bool) {
	for _, list := range []struct {
		kind  runKind
		names []string
	}{{runMonth, monthsEnglish}, {runWeekday, weekdaysEnglish}} {
		for i, n := range list.names {
			if strings.EqualFold(n, word) || strings.EqualFold(n[:3], word) {
				return list.kind, uint64(i), true
			}
		}
	}
	return 0, 0, false
}

// dated is whether r reads as a date: three numbers (2026-01-09,
// 9.1.2026), or a month's name and a number (Oct 16).
func (r nameRuns) dated() bool {
	numbers, month := 0, false
	for _, k := range r.kinds {
		switch k {
		case runNumber:
			numbers++
		case runMonth:
			month = true
		}
	}
	return numbers >= 3 || month && numbers >= 1
}

// counts is whether any of r's runs counts: a number, a month or a
// weekday.
func (r nameRuns) counts() bool {
	for _, k := range r.kinds {
		if k != runText {
			return true
		}
	}
	return false
}

// runStep is one name's step to the next: the run that moved and by how
// much, or a carry (one run up by 1, the ones it carried from back down,
// as FY2024 Q4 to FY2025 Q1 or Oct 31 to Nov 1).
type runStep struct {
	at    int
	by    uint64
	carry bool
}

// stepOf is the step from a to b, false where they are not in one run.
func stepOf(a, b nameRuns) (runStep, bool) {
	if !a.whole || !b.whole || len(a.kinds) != len(b.kinds) {
		return runStep{}, false
	}
	changed, last := 0, 0
	for i := range a.kinds {
		switch {
		case a.kinds[i] != b.kinds[i]:
			return runStep{}, false
		case a.kinds[i] == runText:
			if a.texts[i] != b.texts[i] {
				return runStep{}, false
			}
		case a.values[i] != b.values[i]:
			changed, last = changed+1, i
		}
	}
	switch changed {
	case 0:
		return runStep{}, false
	case 1:
		return loneStep(a, b, last)
	}
	return carriedStep(a, b)
}

// loneStep is a step that moves one run: up, or round the year or week.
func loneStep(a, b nameRuns, at int) (runStep, bool) {
	from, to := a.values[at], b.values[at]
	var cycle uint64
	switch a.kinds[at] {
	case runMonth:
		cycle = 12
	case runWeekday:
		cycle = 7
	default:
		if to > from {
			return runStep{at: at, by: to - from}, true
		}
		return runStep{}, false
	}
	return runStep{at: at, by: (to + cycle - from) % cycle}, true
}

// carriedStep is a step that moves several runs: one up by 1, every
// other down.
func carriedStep(a, b nameRuns) (runStep, bool) {
	up := -1
	for i := range a.kinds {
		if a.kinds[i] == runText || a.values[i] == b.values[i] || b.values[i] < a.values[i] {
			continue
		}
		if up >= 0 || b.values[i] != a.values[i]+1 {
			return runStep{}, false
		}
		up = i
	}
	if up < 0 {
		return runStep{}, false
	}
	return runStep{at: up, by: 1, carry: true}, true
}

// nameSequence is the steps a list of names takes: the least each run
// moves by alone, learnt from each name and the next, and how often, so
// a run counted in twos (19, 21, 23) is a sequence and a skip in a run
// counted in ones is not. A step seen once is no pattern yet. And the
// least value each run takes, which a carry resets it to (a quarter to
// Q1).
type nameSequence struct {
	least, low [maxRuns]uint64
	seen       [maxRuns]int
}

// sequenceOf is the steps names take, each name and the next.
func sequenceOf(names []string) nameSequence {
	var s nameSequence
	for i := range s.low {
		s.low[i] = math.MaxUint64
	}
	for i := 1; i < len(names); i++ {
		s.learn(runsOf(names[i-1]), runsOf(names[i]))
	}
	return s
}

func (s *nameSequence) learn(a, b nameRuns) {
	for _, r := range []nameRuns{a, b} {
		for i, k := range r.kinds {
			if k != runText {
				s.low[i] = min(s.low[i], r.values[i])
			}
		}
	}
	step, ok := stepOf(a, b)
	if !ok || step.carry {
		return
	}
	switch least := &s.least[step.at]; {
	case *least == 0 || step.by < *least:
		*least, s.seen[step.at] = step.by, 1
	case step.by == *least:
		s.seen[step.at]++
	}
}

// follows is whether b comes next after a: by its run's usual step, seen
// twice at least, or by a carry that resets the runs it carries from to
// their least. A date counts on by any days: a weekend, a holiday.
func (s nameSequence) follows(a, b string) bool {
	from, to := runsOf(a), runsOf(b)
	step, ok := stepOf(from, to)
	switch {
	case !ok:
		return false
	case from.dated():
		return true
	case step.carry:
		for i, k := range from.kinds {
			if k != runText && to.values[i] < from.values[i] && to.values[i] != s.low[i] {
				return false
			}
		}
		return true
	}
	return s.seen[step.at] >= 2 && step.by == s.least[step.at]
}

// toldAt is whether names[i], left out, is one a reader can tell: no
// name (empty), or one that counts on from the name before it and into
// the name after it. An empty neighbour asks nothing, and a name with
// neither has nothing to count from.
func (s nameSequence) toldAt(names []string, i int) bool {
	name := names[i]
	if name == "" {
		return true
	}
	if !runsOf(name).counts() {
		return false
	}
	asked := false
	if i > 0 && names[i-1] != "" {
		asked = true
		if !s.follows(names[i-1], name) {
			return false
		}
	}
	if i+1 < len(names) && names[i+1] != "" {
		asked = true
		if !s.follows(name, names[i+1]) {
			return false
		}
	}
	return asked
}

// allTold is whether every one of names, were the server to leave it
// out, is told by the ones around it: such names csv leaves flat, as
// the server leaves some out without a word.
func allTold(names []string) bool {
	s := sequenceOf(names)
	for i := range names {
		if !s.toldAt(names, i) {
			return false
		}
	}
	return true
}
