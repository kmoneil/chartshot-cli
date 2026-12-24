package cli

import (
	"slices"
	"strings"
	"testing"
)

// flagsTried is csv's flags that shape a chart, each with values that
// suit some of sweepTables: not those that say how the file is read
// (--dates, --decimal, --gaps), of no effect on one that reads so already.
var flagsTried = []struct {
	name string
	vals []string
}{
	{"--by", []string{"who", "a", "name", "label"}}, {"--split", nil}, {"--across", []string{"1", "2"}}, {"--same-scale", nil},
	{"--every", []string{"day", "week", "month"}}, {"--mean", nil}, {"--median", nil}, {"--sum", nil}, {"--count", nil}, {"--share", nil}, {"-n", nil},
	{"--last", nil}, {"--full", nil}, {"--low-high", nil}, {"--spread", []string{"sd"}}, {"--points", nil}, {"--rolling", []string{"2"}},
	{"--ratio", []string{"a/b", "/previous"}}, {"--sort", []string{"asc", "desc"}}, {"--top", []string{"1", "2"}},
	{"--scale", []string{"a=100", "2"}}, {"--rebase", []string{"100"}}, {"--change", nil}, {"--drawdown", nil},
	{"--ranges", []string{"0,2,5", "1"}}, {"--low", []string{"lo", "low"}}, {"--high", []string{"hi", "high"}},
	{"--target", []string{"5", "b"}}, {"--limit", []string{"2", "b"}},
	{"--log", []string{"y", "x"}}, {"--max", []string{"50", "2"}}, {"--min", []string{"0", "-1"}}, {"--from-zero", nil},
	{"--mark", []string{"2026-02-01=x", "Oslo=x"}}, {"--mark-from", []string{"c"}},
	{"--highlight", []string{"a", "Oslo"}}, {"--labels", nil}, {"--labels=all", nil}, {"--unit", []string{"%", "ms"}}, {"--slide", nil},
	{"--since", []string{"2026-01-31"}}, {"--until", []string{"2026-02-01"}},
	{"--order", []string{"b,a", "Bern,Oslo", "B,A"}}, {"--name", []string{"a=Alpha"}}, {"--title", []string{"T"}}, {"--subtitle", []string{"S"}}, {"--footnote", []string{"F"}},
	{"--positive", []string{"yes", "no"}}, {"--to", []string{"b"}}, {"--totals", nil}, {"--colors", []string{"red,blue"}},
}

// sweepTables is a file for each thing csv draws, and a few that suit many.
var sweepTables = []string{
	"day,a,b,c\n2026-01-30,1,10,x\n2026-01-31,2,20,\n2026-02-01,-3,0,y\n2026-02-28,4,40,\n2026-03-01,5,50,z\n",
	"city,a,b\nRome,5,2\nOslo,3,4\nBern,9,1\nLima,7,8\nBern,8,2\n",
	"day,who,v,w\n2026-01-01,A,1,5\n2026-01-01,B,2,6\n2026-01-02,A,3,4\n2026-01-03,B,0,8\n",
	"name,a,b,lo,hi\nx,1,2,0,3\ny,2,0,1,4\nz,3,5,2,6\n",
	"x,a,b\n1,2,3\n2,4,1\n10,8,1\n1000,16,2\n",
	"a,b,label\n0.9,1,yes\n0.9,2,no\n0.1,3,no\n0.4,3,yes\n",
	"date,open,high,low,close,volume\n2026-01-02,1,3,0.5,2,100\n2026-01-05,2,2.5,1,1.5,90\n2026-01-06,1.5,4,1.5,4,300\n",
	"from,to,b,a\nA,B,x,3\nB,C,y,2\nA,C,x,4\n",
	"path,a\nx/y,3\nx/z,1\nw,4\n",
	"task,start,end\nm,2026-01-01,2026-01-09\nn,2026-01-05,2026-01-20\n",
	"task,lo,hi\nm,53,59\nn,57,64\n",
	"who,name,Easy,Fast\np,A,Agree,Neutral\nq,B,Disagree,Agree\nr,A,Strongly agree,Disagree\n",
}

// A flag given with each type is drawn, refused or said to do nothing
// (t555): of the files it is taken with, one has another chart or another
// note. --change, --drawdown and --unit did nothing to four types, --order,
// --same-scale and --across to a sankey, and --by to a number tile, unsaid.
func TestCSVNoFlagIsTakenAndIgnored(t *testing.T) {
	asIs := map[string]string{
		// What the type does with no flag.
		"number": "--sum", "waterfall": "--labels --labels=all", "": "--from-zero",
		// Of a number written short, which none of these tables has.
		"number more": "--full",
		// The column it takes where none is named.
		"sankey": "--to", dependencyKind: "--to",
	}
	for _, kind := range append([]string{""}, csvTypes...) {
		t.Run("type "+kind, func(t *testing.T) {
			t.Parallel()
			var base []string
			if kind != "" {
				base = []string{"--type", kind}
			}
			// The files it draws as they are, or with what it must have.
			type drawn struct {
				csv  string
				args []string
				was  result
			}
			var files []drawn
			for _, csv := range sweepTables {
				for _, more := range [][]string{nil, {"-y", "a"}, {"--positive", "yes"}, {"-x", "a", "-y", "b"}} {
					args := slices.Concat(base, more)
					if r := csvIn(csv, args...); r.code == 0 {
						files = append(files, drawn{csv, args, r})
						break
					}
				}
			}
			if len(files) == 0 {
				t.Fatal("no table is drawn")
			}
			for _, f := range flagsTried {
				if slices.Contains(strings.Fields(asIs[kind]+" "+asIs[kind+" more"]), f.name) {
					continue
				}
				ignored := ""
				for _, file := range files {
					if ignored == "changed" {
						break
					}
					for _, v := range append(slices.Clone(f.vals), "")[:max(len(f.vals), 1)] {
						args := append(slices.Clone(file.args), f.name)
						if v != "" {
							args = append(args, v)
						}
						r := csvIn(file.csv, args...)
						if r.code != 0 {
							continue
						}
						if r.stdout != file.was.stdout || r.stderr != file.was.stderr {
							ignored = "changed"
							break
						}
						ignored = strings.Join(args, " ") + " of\n" + file.csv
					}
				}
				if ignored != "" && ignored != "changed" {
					t.Errorf("%s changes nothing and says nothing: %s", f.name, ignored)
				}
			}
		})
	}
}

// Each says what the type draws, naming the flag given.
func TestCSVRefusesAFlagTheTypeHasNothingFor(t *testing.T) {
	const labels = "label,x\n0,0.1\n1,0.9\n"
	for _, c := range []struct {
		csv, args, want string
	}{
		{labels, "--type roc --drawdown", "--drawdown draws each column's fall from its highest so far along x, and --type roc has none"},
		{labels, "--type pr --change", "--change draws each row's change from the row before along x, and --type pr has no such rows"},
		{labels, "--type roc --unit ms", "--unit is not a curve's: it draws each score column's true positive rate"},
		{"a,b,n\nx,y,1\n", "--type sankey --order y,x", "--order is not a sankey's: it draws flows, each from a name to a name and as wide as its number"},
		{"a,b,n\nx,y,1\n", "--type sankey --across 2", "--across is not a sankey's"},
		{"a,b,n\nx,y,1\n", "--type number --by a", "--by is not a number tile's"},
		{"a,b\nx,y\n", "--type dependencies --unit ms", "--unit is not a dependency matrix's"},
		{"q,a\nx,Agree\ny,Disagree\n", "--type likert --across 2", "--type likert counts each question's answers itself"},
		{"path,a\nx,3\ny,1\n", "--by a", "--by makes a series for each name in a, and stdin has no other column of numbers to draw: -y a alone draws it"},
		{"day,v\n2026-01-01,3\n2026-01-01,5\n2026-01-02,4\n", "--mean -n", "-n writes under each name along x, and day holds dates, on an axis whose labels the server writes: leave out -n"},
		{"n,v\n1,3\n1,5\n2,4\n", "--mean -n --type line", "-n writes under each name along x, and n holds numbers, on an axis"},
	} {
		if r := csvIn(c.csv, strings.Fields(c.args)...); r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: exit %d\n%s", c.args, r.code, r.stderr)
		}
	}
}
