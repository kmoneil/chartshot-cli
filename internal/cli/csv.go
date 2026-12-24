package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
	"github.com/kmoneil/chartshot-cli/internal/shell"
)

// csvName is csv's name, which csvUsage reports name too.
const csvName = "csv"

// csvTasks are help csv's index, by task, each naming the part that
// tells of it and the options that do it: runs looking for tiles or a
// survey met them last among forty options in name order (t197), and
// one that needed a part found the list of parts at the end of 13 KB
// (t299). A test holds every heading's options among its part's rows.
var csvTasks = []Task{
	{"file", "how the file is read, JSON and Markdown too", ""},
	{"dates", "dates and labels along x, a time's zone, a window", "--dates, --tz, --since, --until"},
	{"numbers", "numbers as a spreadsheet writes them", "--decimal"},
	{"numbers", "the value axis's ends, as a score's scale", "--max, --min, --from-zero, --log"},
	{"numbers", "a column multiplied, a rate as a count, an index", "--scale, --rebase, --drawdown, --change"},
	{"gaps", "cells that are not numbers, or a fault's, as gaps", "--gaps, --missing"},
	{"long", "a long table's names as series; a second file", "--by, --join"},
	{"count", "rows of one thing, counted or added by name", "--count, --sum, --mean, --median, -n, --ranges, --spread, --points"},
	{"every", "dates put into months, weeks, days; lows, highs", "--every, --last, --low-high"},
	{"every", "a noisy series as its rolling mean", "--rolling"},
	{"names", "a series named, a title, a subtitle, the alt text", "--name, --title, --subtitle, --footnote"},
	{"ratio", "one column as a percent of another, an order", "--ratio, --sort"},
	{"top", "the largest kept, the rest added into Other", "--top"},
	{"heatmap", "cells coloured by number, a calendar of days", "--type heatmap, --type calendar, --colors"},
	{"likert", "a survey's answers as shares", "--type likert, --totals"},
	{"waterfall", "steps up and down from a start to a total", "--type waterfall"},
	{"candles", "a broker's prices as candles, volume under them", "--type candlestick"},
	{"target", "against a target, or under a limit", "--target, --limit"},
	{"interval", "a number with its interval, a forest plot", "--low, --high"},
	{"mark", "a release, an outage or a comment on the chart", "--mark, --mark-from"},
	{"emphasis", "one series stood out, numbers on the bars", "--highlight, --labels, --unit, --slide"},
	{"over", "one key set, edits of one's own on new data", "--set, --over"},
	{"settings", "another language's numbers, a size kept", "--locale, -w, -h, --dpr"},
	{"columns", "each column as csv reads it", "--columns"},
	{"print", "the chart's numbers as a table", "--print"},
	{"tiles", "sparklines and number tiles, one a column", "--type sparkline, --type number, -d"},
	{"split", "a panel for each series, small multiples", "--split, --across"},
	{"sankey", "flows from name to name, or what depends on what", "--type sankey, dependencies"},
	{"curves", "how well scores tell two labels apart", "--type roc, --type pr, --positive"},
	{"parallel", "each row a line across many columns, a sweep", "--type parallel, --log"},
	{"range", "a plan's tasks, start to end; a before and after", "--type range"},
	{"treemap", "paths and their sizes, as boxes in boxes (du)", "--type treemap"},
	{"draw", "the image or its text, in the one call", "-o, --txt, --ansi, --theme, --bg, --dark, --html, --plays"},
}

var csvCommand = Command{
	Name:    csvName,
	Summary: "an option from a CSV file, its columns drawn or its rows counted, to check and draw",
	Args:    "FILE [-x COLUMN] [-y COLUMNS] [--type TYPE] [--title TITLE] [-o FILE] [options]",
	Help: "Makes a chart of a CSV file's columns, so a table of numbers never has\n" +
		"to be typed out as JSON. -o's name says what is written: an image,\n" +
		"drawn in the one call, or the option, .json, to check, edit and render\n" +
		"(stdout with no -o):\n" +
		"\n" +
		"    chartshot csv sales.csv -x month -y revenue,costs --title Sales -o sales.png\n" +
		"    chartshot csv sales.csv -x month -y revenue,costs --title Sales -o sales.json\n" +
		"\n" +
		"The header row names the columns. -x is the column along the x axis, the\n" +
		"first when not given; -y the columns drawn, every one but x that holds\n" +
		"numbers when not given. --type is line when x holds dates, months or\n" +
		"years, and bar otherwise. Most charts need no more than these and -o.\n" +
		"stderr says what was drawn, then what may keep it from the file's\n" +
		"numbers (a total that does not match, a gap), then how the file was\n" +
		"read. Unless it draws, nothing is sent: it needs no network.",
	Tasks: csvTasks,
	Parts: []string{"file", "dates", "numbers", "gaps", "long", "count", "every", "names", "ratio", "top", "heatmap", "likert", "waterfall", "candles", "target", "interval", "mark", "emphasis", "over", "settings", "columns", "print", "tiles", "split", "sankey", "curves", "parallel", "range", "treemap", "draw"},
	More: "The file:\n" +
		"A table written another way is read too, and stderr says as what:\n" +
		"JSON, a list of objects (a row each, their keys the columns), a list\n" +
		"of lists under a header, or an object whose one list is either\n" +
		"({\"data\": [...]}); an object a line (NDJSON); a Markdown table; and\n" +
		"columns lined up with spaces, as a terminal prints one (two spaces or\n" +
		"more between them where a cell holds one).\n" +
		"The delimiter is a comma, a semicolon or a tab: whichever most of the\n" +
		"first ten lines hold the same number of. Rows above the header (a\n" +
		"title, a date) and under the data (a total, a source) are left out,\n" +
		"and stderr names them; a total is checked against what its column's\n" +
		"cells add up to, and stderr says where they differ, and which cell\n" +
		"drawn as a gap may hold it. A file that is not UTF-8 is read as\n" +
		"Windows-1252, as Excel on Windows writes a CSV, and stderr says so with\n" +
		"a cell to check. UTF-16 is read by its byte order mark.\n" +
		"\n" +
		"Dates and labels along x:\n" +
		"Dates (2026-01-05, 2026-01-05 08:30, 2026-01, 2026, and with dots, day\n" +
		"first: 05.01.2026, 01.2026; with slashes, 2026/11/30, or 11/30/2026 or\n" +
		"30/11/2026, month or day first as a number past 12 says, or --dates\n" +
		"where none does) are drawn in date order, and a line or bars put them on\n" +
		"a time axis, spaced by time, its months named in render's --locale (a\n" +
		"scatter takes years alone as numbers); where a cell or its form keeps\n" +
		"them labels, stderr names it. A week or less of days or hours is labelled by\n" +
		"weekday, Mon 30, Tue 1, and the axis named for its dates, 30 Nov –\n" +
		"6 Dec 2026. Anything else is a label, in the file's order.\n" +
		"A time with no zone is drawn as written. One with its zone\n" +
		"(2026-10-25T00:00:00Z, +02:00) is drawn at its instant, labelled in\n" +
		"UTC, or on --tz's clock, Europe/Berlin or +02:00, which the file\n" +
		"carries: the hour the clocks go back is drawn twice, an hour apart,\n" +
		"and a change of the clock among them is said. --tz own reads each on\n" +
		"its own clock, as written, its zone left off: a commit log's authors'\n" +
		"hours and days, each in their own zone.\n" +
		"-x when:hour takes each row's hour of its time in when as a column of\n" +
		"its own, and so does --by, of hour, weekday, month or year, each in\n" +
		"its order, on the clock its times are read on: -x when:hour --by\n" +
		"when:weekday --count --type heatmap draws when people work.\n" +
		"Months drawn as labels (--type pie, --target and --limit) are written\n" +
		"by name, in --locale's language: Mrz with de.\n" +
		"--since 2026-10 and --until 2026-12-31 draw the rows dated within\n" +
		"them, both days kept, a month or a year given whole: the last quarter\n" +
		"of a year's prices. --rolling's means take in the rows before\n" +
		"--since, so the first drawn is a mean of as many as the rest;\n" +
		"--every's periods and --top's sums are the window's.\n" +
		"\n" +
		"Numbers:\n" +
		"Numbers are read as a spreadsheet in any country writes them: 1,234.5\n" +
		"or 1.234,5, 1 234,5 or 1'234.5, $1,234.50 or 1.234,50 €, (12) or 12-\n" +
		"for a negative, 45%. The decimal mark is the one the file's numbers\n" +
		"show (1,5 or 3.14); when none shows one (12,500), a comma in a file of\n" +
		"semicolons and a point otherwise; --decimal comma or point names it.\n" +
		"stderr says which, and names a currency taken off; the axis says it,\n" +
		"$1,200 or 1,200 kr as the file does, when its columns share one (THB\n" +
		"for ฿, which a PNG's font cannot draw). A line whose numbers lie far\n" +
		"from 0, the least a third of the largest or more, is drawn on a y\n" +
		"axis about them, and stderr says so; --from-zero keeps 0. Bars and\n" +
		"stacked areas start at 0. --max and --min set the value axis's ends,\n" +
		"every panel's: --max 10 for the means of a score out of 10, which\n" +
		"would end at the largest. Under bars --min is 0 or under, as a bar's\n" +
		"length is its number from 0; stderr names a number past either.\n" +
		"--log y draws a line's or a scatter's y axis on a log scale, for\n" +
		"numbers that span powers of ten (a loss of 2.3 to 0.01), each panel's\n" +
		"under --split, --same-scale's from one power of ten to another; --log\n" +
		"x or xy its x, where that holds numbers. A line along a column of\n" +
		"numbers (a step, a size) draws each at its place on an axis of\n" +
		"numbers, every panel's alike; more than 100 of them in order are a\n" +
		"line with no --type given, and --type bar draws the bars.\n" +
		"--scale requests_per_min=5 multiplies a column as it is read: a rate\n" +
		"a minute in rows 5 minutes apart, added up, is then the requests.\n" +
		"--scale 0.001 alone multiplies every column but x, ms to seconds.\n" +
		"A column written in € or % that is multiplied is drawn with no unit:\n" +
		"--unit names the one it is in then (--unit 'k€'). --rebase 100 draws\n" +
		"each column but x as an index from 100 at its first number, the oldest\n" +
		"by date: two prices compared from one start. --drawdown draws each as\n" +
		"how far it lies under its highest so far, in percent. --change draws\n" +
		"each row as its change from the row before, in percent, as bars: a\n" +
		"month's return, with --every month --last; the first row has none.\n" +
		"stderr says where a column named for a rate (per_min, /s, rps), or\n" +
		"given one by --unit (req/min), or in % is added up, by a tile, --every\n" +
		"or --sum, and the factor; a sum of req/min is written in req.\n" +
		"\n" +
		"Gaps:\n" +
		"An empty cell, NA, null, n.v., - or #N/A is a gap (stderr counts those\n" +
		"said in a word), and so is a formula that failed (#DIV/0!), which\n" +
		"stderr counts too. A column of numbers with a cell that is not one (1O\n" +
		"for 10) is left out with a warning, and the exit is 4; --gaps keeps\n" +
		"it, reading each such cell as a gap, and stderr names them. --missing\n" +
		"-999,85.0 reads each cell of those numbers as a gap, in every column\n" +
		"but x: the values a logger writes for a fault, which are numbers and\n" +
		"would be drawn as readings; stderr counts them in each column.\n" +
		"--missing temp=2026-10-24T09:00/2026-10-24T12:00 reads the rows within\n" +
		"two dates as gaps, in the column named or in every one with no name:\n" +
		"a sensor stuck at one reading, which stderr says where it finds one\n" +
		"number far longer in a column than any other.\n" +
		"Rows missing from a line along a time axis whose rows come at one step\n" +
		"(a reading a minute, a row a day or a month) are a gap too: the line\n" +
		"breaks there, and stderr says where. Weekdays alone, a market's or an\n" +
		"office's, are drawn across their weekends and holidays. In a table of\n" +
		"a row for each date and name, a name with no row at a date another\n" +
		"has is a gap in its line, and stderr says where. A column with a\n" +
		"number every so many rows, evenly (a validation loss each hundredth\n" +
		"step), has no gaps between: its line is joined across them.\n" +
		"\n" +
		"A long table (--by), and a second file (--join):\n" +
		"A long table, a row for each x and name (2026-01,Nord,12), draws a\n" +
		"series for each name: --by names the column of names, found by itself\n" +
		"when one column fits (not with --sum or --mean, which put a name's\n" +
		"rows into one), and -y the column of numbers drawn. -y of two\n" +
		"to four draws a panel for each name, up to four, each column a series\n" +
		"in it of one colour in all: -y Umsatz,Kosten --by Region. The panels\n" +
		"share one y scale from 0, so a region's size compares with the next;\n" +
		"stderr says one that reads flat on it, and --same-scale=false gives\n" +
		"each its own. --name Umsatz=Revenue renames a column in every panel\n" +
		"and the legend, and --name Nord=North a panel.\n" +
		"--join FILE puts a second file's columns of numbers beside the first\n" +
		"file's, their rows matched on x: a share's prices and an index's (-y\n" +
		"Close,close --rebase 100), a run's log beside another's. Each file is\n" +
		"read as it writes its dates and numbers, 11/30/2026 and $86.75 in\n" +
		"one, 2026-11-30 and 86,75 in the other; FILE's x is its column named\n" +
		"as the first file's, in any case, or its first. A date, a number or\n" +
		"a name either file has is a row, dates and numbers in order, and a\n" +
		"line runs through a row its file has none for. stderr says how many\n" +
		"matched; where none does, or FILE has two rows for one x, it is\n" +
		"refused. A name both files have is each's, named for its file\n" +
		"(run1 val_loss, run2 val_loss), and -y val_loss draws them\n" +
		"all. --join again joins a third file, up to 11; --decimal and --dates\n" +
		"read every file their way. Not with --by or --count.\n" +
		"\n" +
		"A row a thing (--count, --sum, --mean, --median):\n" +
		"A table of a row a thing (a row an answer, an order, an error) is put\n" +
		"into a row a name first: --count draws how many rows each name along x\n" +
		"has, and with --by a series for each name in a second column (answers\n" +
		"by team); --sum adds up the rows of each name, and --mean averages\n" +
		"them, and with -n writes under each name how many rows its mean is\n" +
		"of, n = 12; --median takes their middle. With either, --low-high\n" +
		"draws the lowest and highest of each name's rows about it: whiskers\n" +
		"on bars, a band about a line (benchmark runs of a commit, as a median\n" +
		"with their range). --spread sd draws a standard deviation either side\n" +
		"of each mean the same way (se its standard error, ci its 95% confidence\n" +
		"interval by Student's t), and --points each row as a dot over it:\n" +
		"replicates of a dose, of one column, or with --by over each name's\n" +
		"line in its colour (--type line). A spread's end past a --limit is\n" +
		"no row's: the mean alone is held to it.\n" +
		"With --by, a name repeated beside one x is put into one so.\n" +
		"With --every, --count is how many rows each period has, and a period\n" +
		"between the first and the last with none is 0. A file of the one\n" +
		"column --count counts will do: a list of dates or names.\n" +
		"Names that are numbers go in number order, and rows with no name are\n" +
		"left out. Names along x are in the file's order: --order Low,Medium,High\n" +
		"puts them in another, and the answers of a scale csv knows (Strongly\n" +
		"disagree to Strongly agree, Never to Always, Poor to Excellent) are\n" +
		"put in the scale's when they are counted.\n" +
		"--ranges 3,6,11 puts numbers along x (years, an age) into ranges first,\n" +
		"0–2, 3–5, 6–10 and 11+, each drawn, one with no rows as 0. --share\n" +
		"draws --count's counts as percents of the rows: with --by, of each\n" +
		"series' rows, and with --type stacked-bars, of each bar's.\n" +
		"\n" +
		"Periods and rolling means (--every, --low-high, --rolling):\n" +
		"--every week (or hour, day, month, quarter, year) sums each column over\n" +
		"each period of the dates along x, leaving out a part period at either\n" +
		"end (an hour is --tz's clock's, and one that comes twice is two);\n" +
		"--last takes each period's last row by date instead (a price at each\n" +
		"month's end, though the file runs newest first), keeping a part\n" +
		"period. --mean averages instead, keeping a part period (stderr names\n" +
		"one of far fewer rows, and what leaves it out), and with\n" +
		"--mean (or --median) --low-high draws each period's lowest and\n" +
		"highest row about it: a faint band about a line in its colour,\n" +
		"whiskers on bars (a day's coldest and warmest about its average);\n" +
		"against --limit or --target, a period with any row past it is past it.\n" +
		"--low-high alone draws each period's lowest to its highest as a bar\n" +
		"of its own, on an axis about them, red where it crosses --limit; with\n" +
		"--labels the lowest's number under it and the highest's over it.\n" +
		"--rolling 7 draws each series as a line of the mean of each row and\n" +
		"the 6 before it, named for it, visits (7-day mean), and the numbers\n" +
		"themselves thin and faint behind it in its colour; the first 6 have\n" +
		"no mean. Days a day apart make it a 7-day mean, and so for hours,\n" +
		"weeks and months (--every week --rolling 4: a 4-week mean); other\n" +
		"rows a 7-point mean. A gap in a window is left out of its mean.\n" +
		"--rolling 15:train_loss smooths that column alone, more after\n" +
		"commas, and draws the rest as they are: a validation loss as logged.\n" +
		"In panels, --split's or --by's with two -y (a run each), each panel's\n" +
		"are smoothed, and train_loss names a long table's in every panel.\n" +
		"--rolling ema:15 draws an exponential moving average over a span of\n" +
		"15 in place of the mean, from the first row (ema:15:train_loss too).\n" +
		"\n" +
		"Names (--name, --title, --subtitle, --footnote):\n" +
		"A series is named for its column, and the chart for its one series,\n" +
		"each drawn with its underscores as spaces: p50_ms as p50 ms, where\n" +
		"stderr, -y and --highlight take it as the file writes it, or as drawn.\n" +
		"--name p50_ms=p50,p95_ms=p95 names series for the legend, --title the\n" +
		"chart, and --subtitle puts a line under the title. Rows put into one\n" +
		"are titled by how (mean score by years); where --title takes that\n" +
		"place, the axes say it, named for the columns, and --name names x's\n" +
		"column too (--name years=\"Years of experience\").\n" +
		"--footnote \"Source: city ledger\" writes a line small at the bottom\n" +
		"left, under the chart: a source, or a note (Fiscal year starts in\n" +
		"April). It wraps short of the watermark at the right, and the plot is\n" +
		"raised over it. By hand, it is a graphic text: {\"graphic\": [{\"type\":\n" +
		"\"text\", \"left\": 16, \"bottom\": 8, \"style\": {\"text\": \"Source: ...\",\n" +
		"\"fontSize\": 11}}]}, with the grid's bottom raised by 20 for it.\n" +
		"Each chart says what it shows in its aria description, the alt text\n" +
		"render --html and url --markdown give it where --alt is not: its type,\n" +
		"what by what, and each series' first and last number and its low or\n" +
		"high, three series at most; a sankey's amounts and largest flows; and\n" +
		"against --target or --limit, which miss it. It is 200 characters at\n" +
		"most: each series' low and high go first, from the last back, then\n" +
		"whole series, counted (And 1 more series.). --set\n" +
		"aria.label.description=TEXT writes one's own.\n" +
		"\n" +
		"A percent of another column (--ratio), and --sort:\n" +
		"--ratio errors/requests draws errors as a percent of requests, in\n" +
		"place of the columns themselves: with --sum, --mean or --every it is\n" +
		"the ratio of the sums, not the sum of each row's. Of a long table\n" +
		"(--by service) it is a series for each name.\n" +
		"--ratio /signups, no A, draws each column of numbers but x (or -y's)\n" +
		"as a percent of signups, under its own name: a cohort table's weeks\n" +
		"as shares of its signups, a grid with --type heatmap --labels.\n" +
		"--ratio /previous draws each row as a percent of the row before it\n" +
		"along x, the first none: a funnel's steps, each the share that came\n" +
		"through from the step before (-x step --by channel for a series a\n" +
		"channel); users/previous names the one column. --rebase 100 is each\n" +
		"as a percent of the first. --sort desc puts\n" +
		"the rows in the order of the first series drawn, largest first.\n" +
		"\n" +
		"The largest, and the rest as Other (--top):\n" +
		"--top 5 keeps the 5 series whose numbers add up to the most, in the\n" +
		"file's order, and adds the rest up, row by row, into one more series\n" +
		"named Other in the chart's language (Sonstige with --locale de). With\n" +
		"one series of bars or a pie, it keeps the 5 largest names along x and\n" +
		"adds the rest into one, Other, last. stderr names what went into it;\n" +
		"--highlight Other names it in any language. One left over is drawn\n" +
		"as itself. Not with --mean or --ratio, whose numbers do not add up.\n" +
		"\n" +
		"Heatmaps and calendars (--type heatmap, --type calendar):\n" +
		"--type heatmap colours a cell for each number, on a scale whose key is\n" +
		"under it, as light as the page at 0: from 0, or about 0 where the\n" +
		"numbers lie both sides of it (gains and losses), red under it and blue\n" +
		"over it, or --colors red,green's two. Where one number lies more than\n" +
		"twice as far from 0 as 95% of them (a crash month), the scale ends\n" +
		"where they do, and its cell takes the end's colour, the key's end\n" +
		"written ≤ -4, as stderr says. --max and --min set the ends; one alone,\n" +
		"on a scale both sides of 0, sets both, as far either way. A file\n" +
		"that is the grid (a cohort's weeks, a confusion matrix) is drawn as it\n" +
		"reads: its first column's names down the side, its header along the\n" +
		"top, and a corner of true \\ predicted names the side true and the top\n" +
		"predicted. A long table, a row for each pair, is drawn with -x along the\n" +
		"bottom and --by's names up the side (days and months in their order):\n" +
		"-y the number, or --count how many rows each pair has (--count -x hour\n" +
		"--by weekday). An x of whole numbers runs from its first to its last,\n" +
		"those with no row kept; one headed as hours (hour, Stunde) the whole\n" +
		"day, 0 to 23, and as months the year, 1 to 12. A year by month grid\n" +
		"of changes from daily prices, in a file of the columns date and close,\n" +
		"is -x date:month --by date:year -y close --every month --last --change:\n" +
		"worked out along the dates, then laid out. A blank cell is none.\n" +
		"--labels writes each cell's number, dark or light by its colour, all\n" +
		"to as many decimals, fewer where the cells are too narrow for them,\n" +
		"which stderr says, with the -w that has room; --share draws each row's as\n" +
		"percents of it, each at its nearest, on a scale to 100%: a row may\n" +
		"add to a little over or under 100, where a stack's parts are made\n" +
		"to add to 100 for its axis to end there.\n" +
		"--type calendar lays a number a day out as weeks, a strip of 53 at\n" +
		"most across New Year or not (a rolling year), past that a calendar a\n" +
		"year, a cell a day on the same scale: x the dates, and -y one column, or\n" +
		"--count how many rows each day has, a commit log's times counted a day.\n" +
		"Rows of times, or a day on two rows, are put into days (--every day),\n" +
		"the first and the last kept whole; a day with no row is an empty cell,\n" +
		"or 0 counted. --print lists the days.\n" +
		"\n" +
		"A survey (--type likert):\n" +
		"Each row is one person's answers and each column a question. Every\n" +
		"question is a bar of the shares of its answers, those against to the\n" +
		"left of the middle and those for to the right. The questions are the\n" +
		"columns whose cells are all on one scale (Strongly disagree to Strongly\n" +
		"agree, Never to Always, Very poor to Excellent and more), or -y's;\n" +
		"--order names the answers of any other scale, from least to most, and\n" +
		"--name Q1=\"Docs are clear\" names a question, and --sort desc puts the\n" +
		"best liked first, by the share for less the share against; --sort for\n" +
		"or against, the most of that side first, as --totals counts it. --totals\n" +
		"writes each side's total at its end of a bar, 57% against and 30%\n" +
		"for, the middle answer in neither. A blank cell is no answer. -y Q\n" +
		"--by role draws one question by group: a bar a role, each the shares\n" +
		"of its own answers, named with how many (Support (n=3)); --ranges\n" +
		"3,6,11 puts a column of numbers (years) into ranges for groups.\n" +
		"\n" +
		"Waterfalls (--type waterfall):\n" +
		"Each row is a step up or down from the running total, in the file's\n" +
		"order: a bar floating from where it starts to where it ends, green up,\n" +
		"red down, written with its sign (+30, \u221235). The first row is where\n" +
		"the steps start, a whole bar from 0. A total under the table (Total,\n" +
		"Summe) is the closing bar, and stderr says where it is not the sum of\n" +
		"the rows; a last row that is where the steps before it end is drawn\n" +
		"as it (stderr says so); else a closing total is added. One column of\n" +
		"numbers, at 0 and over all through.\n" +
		"\n" +
		"Candlesticks (--type candlestick):\n" +
		"A broker's export of prices, a row a day, is drawn as candles in date\n" +
		"order: each row's open, high, low and close, green up and red down.\n" +
		"The columns are found by their headers (Open, High, Low, Close, in\n" +
		"any case; Close/Last and Price too), or -y names them in that order;\n" +
		"an Adj Close is the close only where -y names it so. A Volume column\n" +
		"is bars in a panel under the candles, each coloured as its candle.\n" +
		"--rolling 20 draws the close's 20-day mean over them, and --rolling\n" +
		"20,50 two. The file's name is the title: AAPL.csv, AAPL.\n" +
		"\n" +
		"Against a target (--target, --limit):\n" +
		"--target draws the one column of numbers against what it should reach,\n" +
		"a column of targets or a number (--target 99.9): bars, the target a\n" +
		"dashed line (a column's across each bar's whole month), and those\n" +
		"under it in red, named on stderr and in the legend in the file's own\n" +
		"words (uptime < goal). --limit is\n" +
		"the same for what it should stay under, a plan or a budget, with those\n" +
		"over it marked; --limit 2,8 is a range to stay within, drawn as a band.\n" +
		"A number's line is labelled \"target 99.9\"; --target 99.9=SLO names it,\n" +
		"and --target 99.9= leaves it unlabelled.\n" +
		"Numbers that lie close together far from 0 (uptime of 99.2 to 99.99)\n" +
		"are drawn as points on a scale about them, where bars from 0 would all\n" +
		"look alike. Along more than 31 dates (a log of readings), the numbers\n" +
		"are a line on its time axis, each stretch past the limit a red band\n" +
		"and, against a number or a range, the line itself red there; stderr\n" +
		"names each with when it began and ended and how long it lasted.\n" +
		"With --split, a number's line is drawn in every panel, each panel's\n" +
		"misses red; a column of targets is one column's, drawn without it.\n" +
		"--limit temp_c=2,8 holds that column's panel alone and draws the rest\n" +
		"plain: a room's temperature in its range, its compressor's current\n" +
		"under it (COLUMN=NUMBER, and --target likewise).\n" +
		"--by service --ratio errors/requests --limit 1 --split is a panel for\n" +
		"each service's share of requests that failed, against 1%.\n" +
		"\n" +
		"Intervals (--low, --high):\n" +
		"--low lo95 --high hi95 names the columns of each row's interval about\n" +
		"its number, a confidence interval's ends: whiskers on bars, a faint\n" +
		"band about a line, --labels writing a bar's number past its whisker's\n" +
		"end. Against --target each row is a point with its whisker, red\n" +
		"where all of the interval lies under the line (over a --limit), solid\n" +
		"where all of it lies on the other side, hollow where it crosses the\n" +
		"line: a forest plot, with --type bar-horizontal --target 0 (1 for a\n" +
		"ratio), its line labelled as its number (--target \"0=no effect\"\n" +
		"names it) and --labels writing each point's number beside it.\n" +
		"One column of numbers and a row for each place along x; stderr names\n" +
		"a row with no interval, and a number outside its own.\n" +
		"\n" +
		"Events (--mark, --mark-from):\n" +
		"--mark 2026-03-02=v1.0 draws a grey line at that date and writes v1.0\n" +
		"over it: a release, a deploy. --mark 2026-03-23/2026-04-06=outage is a\n" +
		"band between two. A date is written any way the file's may be, to the\n" +
		"minute on a chart of hours (2026-11-30T14:00/2026-11-30T16:30); on an\n" +
		"axis of names it is a name (--mark Mar=launch, Apr/May=freeze). Give\n" +
		"more after commas, or --mark again; =LABEL may be left off. For a line\n" +
		"or bars that stand, not --type bar-horizontal, pie or scatter. A mark\n" +
		"at a gap that some series have and not all is drawn on those alone:\n" +
		"its words by the line's break, West: no figure, over it or under it as\n" +
		"the lines leave room, or the line in their panels under --split. Where --labels writes each bar's number, or\n" +
		"--labels all each point's, a mark at one place shades the bar's or\n" +
		"point's place under them, named over it: a line would cross them.\n" +
		"--mark-from Kommentar writes each cell of that column that has words\n" +
		"at its row, as --mark does, and does not draw the column: an export's\n" +
		"comments. Words that would run into another's are left off, and\n" +
		"stderr names their lines, the width that fits them, and --footnote.\n" +
		"In a panel for each name of a long table (--by), a comment is drawn in\n" +
		"its row's name's panel, its words down the line where the panel's\n" +
		"own lines do not cross them: the top, the foot or the middle; where\n" +
		"they cross each, it is left off and said.\n" +
		"\n" +
		"Emphasis (--highlight, --labels, --unit, --slide):\n" +
		"--highlight checkout draws that series in its colour and the rest grey;\n" +
		"where one series is drawn as bars or a pie, it names bars or slices\n" +
		"along x, the bars in the theme's first colour, written (palette(0)),\n" +
		"so that chartshot panels keeps one name in one colour. In panels it\n" +
		"names a series, or a bar in each panel. --labels writes each bar's number past its end, under a bar\n" +
		"below 0, and a line's last at its end, grouped as the file writes\n" +
		"them (48,200); with --target or --limit, each miss's number and how far\n" +
		"it is past it (57,300 (+2,300); between percents, in points: 99.62\n" +
		"(-0.28 pts)), and those that hold none. --labels all writes\n" +
		"every point's number, a line's and those that hold a target too, up\n" +
		"to 24 points along a line, each where no other line runs: over its\n" +
		"point or under it, a stack's in its own band, else left off. Numbers\n" +
		"too many for the size csv lays them out for are written where they\n" +
		"fit, and those of parts of a stack too short for them are left off;\n" +
		"stderr says so, and the size that has room for each. --unit ms puts\n" +
		"a unit on the axis and\n" +
		"the labels where the file's numbers have none; a column named so\n" +
		"(uptime_pct, error_percent) is in % unasked. --slide makes the text\n" +
		"a third larger, for a chart drawn -w 800 -h 450, or taller where it\n" +
		"is in panels or has many bars.\n" +
		"\n" +
		"Edits of one's own (--set, --over):\n" +
		"--set PATH=VALUE puts one key into the option csv made, with no file\n" +
		"and no script: --set 'series[].smooth=true', each of a list; --set\n" +
		"'grid[0].top=118', one by its place from 0; --set\n" +
		"'series[pro].lineStyle.width=4', the entry of that name. Quote each\n" +
		"with [ ]: zsh refuses one as a pattern that names no file. A key that is\n" +
		"not there is added, and a list entry that is not there is a mistake,\n" +
		"said with what the list has. VALUE is JSON where it reads as JSON (26,\n" +
		"true, [\"#111\",\"#e33\"]) and else text as it stands; a text of digits\n" +
		"takes quotes of its own, --set 'title.text=\"2026\"'. More are --set\n" +
		"again. render, validate and url take it too, on a file's option.\n" +
		"--over mine.json lays an option of one's own over csv's: its objects\n" +
		"merged key by key, its series by name, and anything else in place of\n" +
		"csv's. The numbers stay csv's (a series' data, an axis's labels, dates\n" +
		"and ends, whiskers, a color scale), so last month's option, edited by\n" +
		"hand, can be given whole: csv new.csv --over chart.json -o chart.json\n" +
		"keeps the edits and draws the new rows; stderr says what it left out.\n" +
		"--title, --subtitle, --target, --limit, --mark, --max and --min win over\n" +
		"the file's, and --footnote over its footnote, which is drawn again\n" +
		"where it is not given.\n" +
		"\n" +
		"Settings the file carries (--locale, -w, -h, --dpr):\n" +
		"--locale de, -w, -h and --dpr are written into the file beside the\n" +
		"option, as the server's body, so render, validate and url draw it so\n" +
		"with no flag (--dpr 2 as its pixelRatio);\n" +
		"--slide writes the 800 by 450 it lays a chart out for, or by the\n" +
		"height panels or many bars ask for. --over a body keeps its settings,\n" +
		"but for those given.\n" +
		"\n" +
		"Columns (--columns):\n" +
		"--columns draws nothing, and prints each column as csv reads it: dates,\n" +
		"numbers (their unit, the least and the largest), labels (the most\n" +
		"common), answers on a scale, and its blank cells; to see what the file\n" +
		"holds before choosing -x, -y and --by. --decimal and --gaps read it as\n" +
		"a chart would. A row of another length than the header's, which a\n" +
		"chart is refused for, is left out and named on stderr, and the exit is\n" +
		"4; --print does the same.\n" +
		"\n" +
		"The table (--print):\n" +
		"--print draws nothing, and prints what the chart would: a row for each\n" +
		"place along x and a column a series, after --count, --sum, --mean,\n" +
		"--by, --every, --ratio, --top and --rolling have made them, so the\n" +
		"counts of a row a thing, a group's means or a week's sums are read\n" +
		"with no script; a survey's shares with --type likert, a heatmap's\n" +
		"cells, a sankey's flows. Under it each column has a line: how many\n" +
		"numbers, the least and the largest and where along x, their sum and\n" +
		"mean, the first and the last. Past 200 rows the middle is left out of\n" +
		"the text, and the summary is of every row; --json has each, under\n" +
		"table. It needs no network.\n" +
		"\n" +
		"Sparklines and number tiles (--type sparkline or number, -d):\n" +
		"--type sparkline draws one column as its line alone, a dot on its last\n" +
		"number: no axis, title or legend, for a table's cell or a line of\n" +
		"text. Its file carries its size, 240 by 60 (-w and -h give another),\n" +
		"so render needs neither, and room is kept at its foot for the mark.\n" +
		"-d DIR writes one for each column into DIR, each named as its column\n" +
		"(gateway.json), and stdout is their paths: chartshot render\n" +
		"DIR/*.json -d DIR --dpr 2 then draws the row of them, sharp on a\n" +
		"high-density screen. DIR/order.txt holds the columns' order, which\n" +
		"render --table's rows keep; and each file\n" +
		"says what it shows, its numbers in full, for render --html's alt,\n" +
		"in --unit's unit where the file's cells name none (--unit req/min).\n" +
		"--type number is a tile of one number of a column: its sum, --mean's,\n" +
		"or --last's, its newest; written as the file writes it ($2,646,517),\n" +
		"but short past a million ($2.6M) unless --full, and in a -d set with\n" +
		"one past a million, past a hundred thousand too (886K), one style for\n" +
		"the set. It is 200 by 60, and -d names each beside its sparkline:\n" +
		"gateway-number.json. A column of both lines up at one width: give each\n" +
		"call the same -w (-w 240), which every file of its set carries.\n" +
		"\n" +
		"Panels (--split, --across):\n" +
		"--split puts each series in its own panel, one above the next, each\n" +
		"with its own axis: for series whose sizes differ so much that one\n" +
		"would read flat beside another, which stderr says when it sees it, as\n" +
		"it does series on one axis written in different units (%, $, none).\n" +
		"--unit COLUMN=UNIT gives a panel its unit where the cells have none\n" +
		"(--unit 'revenue=Mio. €'); a plain --unit goes on every panel.\n" +
		"--type bar-horizontal lays each panel's bars along x, for long names:\n" +
		"its names up its side, the first column's alone side by side, and its\n" +
		"numbers under it.\n" +
		"--same-scale gives the panels one y scale, for series of one measure,\n" +
		"as --by's panels have by themselves. Stacked with no -h, the file\n" +
		"carries the height the panels are laid out for (700 for three), as\n" +
		"stderr says. Where\n" +
		"csv's -w and -h, or --slide's 800 by 450, are short of the stack and\n" +
		"wide, the panels are side by side, four two by two, if their x labels\n" +
		"have room; stderr says what size does. Past four, up to twelve, they\n" +
		"stand in rows, three across, or two under 480 wide; --across N stands\n" +
		"N in a row (--across 4 -w 620). Panels under 240 wide are small\n" +
		"multiples: one y scale, its numbers left of the first column alone,\n" +
		"the x labels under the bottom row, a name over each; with no -h, the\n" +
		"file carries the height laid out for them. stderr names one that reads\n" +
		"flat on the one scale, and --same-scale=false keeps each its own.\n" +
		"--highlight NAME draws that\n" +
		"series' panel in colour and the rest grey; a name along x, that bar\n" +
		"in every panel. A long table's panels (--by and two -y) take a\n" +
		"column's name, in colour in every panel, or a name of --by's, its\n" +
		"panel.\n" +
		"\n" +
		"Flows (--type sankey):\n" +
		"--type sankey reads a row for each flow, from a name to a name: -x is\n" +
		"the column the flows start at, --to the one they end at (the first of\n" +
		"names besides x), -y their sizes (the one column of numbers). Rows\n" +
		"between the same two names are added up, and flows that run in a\n" +
		"circle are refused: a sankey's run one way. A colour is a branch's: a\n" +
		"name that flows from nowhere begins one, and a name reached from one\n" +
		"name alone has its colour; the one name all flows leave is grey, and\n" +
		"its children the branches. A name reached from several is grey too,\n" +
		"and branches begin again after it where a colour is left unused for\n" +
		"each (else they are grey, and stderr says so). Flows that are a tree\n" +
		"are drawn in its order, each name's children under it, so no band\n" +
		"crosses another. --highlight checkout draws that name and the flows\n" +
		"into and out of it in colour, and the rest faded.\n" +
		"--type dependencies reads a row the same way, a name and one it\n" +
		"depends on (an import), and draws a square matrix: the names along\n" +
		"both sides, each after what it depends on, so a row's cells lie left\n" +
		"of the diagonal; those in a cycle, which no order can put there, are\n" +
		"red, and stderr names each cycle. A cell is how many rows, or -y's\n" +
		"sum, written in it with -y or --labels. Lines written a -> b, with\n" +
		"no header, are read as such rows.\n" +
		"\n" +
		"Curves of scores (--type roc, --type pr):\n" +
		"--type roc reads a row for each case, its label and a score from each\n" +
		"model: -x is the labels (the first column of 0 and 1, or true and\n" +
		"false), -y the scores (each column of numbers but x). Each model is\n" +
		"its true positive rate against its false positive rate, from its\n" +
		"highest score down, its AUC by its name, the diagonal dashed. --type\n" +
		"pr is its precision against its recall, its average precision by its\n" +
		"name, the base rate dashed. Rows of one score are one step. Labels of\n" +
		"other words, or of more than two, need --positive NAME: the one a\n" +
		"score should find, the rest the negatives.\n" +
		"\n" +
		"Rows as lines (--type parallel):\n" +
		"--type parallel draws each row as a line across an axis for each\n" +
		"column -y names (each column of numbers but x when not given; a column\n" +
		"of names is an axis of its names), coloured on a scale by the last, a\n" +
		"sweep's score: the highest dark and drawn over the rest. Each axis\n" +
		"runs about its own numbers; --log lr,decay draws those on a log scale.\n" +
		"A row with a blank cell is left out, and stderr names it by its x.\n" +
		"--highlight 'val_acc >= 0.9' (or >, <= or <, on any axis of numbers)\n" +
		"draws the rows past it in colour over the rest in grey, the key\n" +
		"counting each: the best runs of a sweep, picked out.\n" +
		"\n" +
		"Starts and ends (--type range):\n" +
		"--type range draws each row from one column to another, a line each,\n" +
		"the first at the top. Two columns of dates are a plan: a bar from\n" +
		"each task's start to its end along the dates, drawn with no --type\n" +
		"too where the file has no column of numbers:\n" +
		"\n" +
		"    chartshot csv plan.csv --title 'The rollout waits on billing' -o plan.png\n" +
		"\n" +
		"Two columns of numbers are a before and an after: a dot at each, a\n" +
		"line between. -y names the two, the start first (-y start,end), where\n" +
		"the file has more; --labels writes the dates past each bar, or the\n" +
		"numbers beside the dots. A row with a blank end keeps its name and\n" +
		"draws no bar, and stderr names it, and the line of an end before its\n" +
		"start. An arrow from the one to the other is --set\n" +
		"'series[0].shape=arrow'; the widest first is --set\n" +
		"'series[0].sort=gap' --set 'series[0].sortOrder=asc'.\n" +
		"\n" +
		"Paths and sizes (--type treemap):\n" +
		"--type treemap reads a row for each path, split at /, and its size:\n" +
		"-x is the paths (the first column with a / in it), -y the sizes (the\n" +
		"one column of numbers). Each path is a box inside its parent's, as\n" +
		"big as its size, its name and size written on it where they fit, a\n" +
		"long name over two lines; stderr names a box with no room for one,\n" +
		"and the -w and -h that name each. A row others are under is their\n" +
		"total, as du's is, where each is at least what is under it, its own\n" +
		"files a box of its name inside it; else its own size, added to\n" +
		"theirs. stderr says which. du writes the size first and no header:\n" +
		"\n" +
		"  (printf 'KB\\tpath\\n'; du -k -d 2 .) |\n" +
		"    chartshot csv - --type treemap -x path -y KB --unit KB -o disk.png\n" +
		"\n" +
		"A path's rows are added up, so a table of spending by\n" +
		"food/groceries is one too.\n" +
		"\n" +
		"Drawn in the one call (-o, --txt, --ansi, --theme, --bg, --dark, --html, --plays):\n" +
		"-o chart.png or chart.svg sends the option to the server, as render\n" +
		"does, and writes the image, its path on stdout (-o chart.gif its entry\n" +
		"played, --plays as render takes it); -o chart.txt, or --txt\n" +
		"with no -o (stdout), its drawing as text, --ansi in colour, with\n" +
		"--cols, --rows, --ascii and --comment as render takes them. Names\n" +
		"along x stay level in text: where the columns have no room for each,\n" +
		"bars lie flat unless --type says how they stand. -w, -h,\n" +
		"--dpr and --locale are the size and the language it is drawn in, and\n" +
		"--theme dark and --bg its theme and ground; --check-colors warns also\n" +
		"of text under 4.5:1, colours alike and a line through a label. --dark\n" +
		"with -o chart.png draws chart-dark.png too, under the dark theme (on\n" +
		"--dark-bg), and --html prints the tag of the image, a <picture> of\n" +
		"the two, --src where the page finds them: a README's chart in one\n" +
		"call. The\n" +
		"server's warnings follow csv's notes on stderr, and the exit is\n" +
		"render's: 4 with a warning, 5 and nothing written under --strict.\n" +
		"Lines past the 64 KB the server takes without an account are cut to\n" +
		"fit, each run's highest and lowest kept (chartshot thin), and stderr\n" +
		"says how many points went. The option is not kept: -o chart.json\n" +
		"writes it whole, for render, url, an edit of one's own or --over.",
	Bind: briefly(func(fs *flag.FlagSet) Run {
		x := fs.String("x", "", "the `COLUMN` along the x axis (the first when not given); COLUMN:PART a part of its times, hour, weekday, month or year")
		var y, name, ratio, highlight, order, ranges listFlag
		fs.Var(&y, "y", "the `COLUMNS` to draw, comma-separated, or -y again (every one but x that holds numbers when not given)")
		kind := fs.String("type", "", "the chart's `TYPE`: "+strings.Join(csvTypes, ", ")+" (line for dates, months, years or times of day, and for more than 100 numbers in order, as steps; range for two columns of dates and none of numbers, a plan; bar otherwise; line-stacked is filled areas, one on another)")
		title := fs.String("title", "", "the chart's `TITLE` (one series' name when not given)")
		out := fs.String("o", "", "write the option to `FILE`, .json, in place of stdout (-o - is stdout); or draw it, to a FILE named .png or .svg, played as .gif or .apng, or as text .txt (.ansi in colour)")
		draw := bindCSVDraw(fs)
		print := fs.Bool("print", false, "print the table the chart would draw, and draw nothing: a row for each place along x and a column a series, as counted, added up or averaged, then each column's least and largest and where, sum, mean, first and last")
		var setKeys setFlag
		fs.Var(&setKeys, "set", setHelp)
		dir := fs.String("d", "", "with --type sparkline or number, write one for each column into `DIR` (made if it is not there), each named as its column")
		last := fs.Bool("last", false, "with --type number, the number is each column's newest, its last row's (by date where x holds dates), in place of its sum; with --every, each period's last row (a price at each month's end)")
		fromZero := fs.Bool("from-zero", false, "a line's y axis from 0, where its numbers lie far from 0 and it is drawn about them")
		footnote := fs.String("footnote", "", "write `TEXT` small at the chart's bottom left, its source or a note (Fiscal year starts in April); --over's file carries it")
		var logAxes string
		fs.Func("log", "draw an `AXIS` on a log scale, y, x or xy: a line's or a scatter's numbers that span powers of ten (a loss of 2.3 to 0.01); with --type parallel, the columns of the axes so drawn (--log lr,decay)", func(s string) error {
			// --log -o x.png took -o for the axis, and x.png for a second
			// file (t475).
			if strings.HasPrefix(s, "-") {
				return errors.New("it takes the axis, y, x or xy, or with --type parallel its columns")
			}
			logAxes = s
			return nil
		})
		largest := fs.Int("top", 0, "keep the `N` largest series by their sum, and add the rest into one, Other (in the chart's language); with one series of bars or a pie, its N largest names along x")
		var rolling rollingFlag
		fs.Var(&rolling, "rolling", "draw each series as the mean of its row and the `N`-1 before it, a line, the numbers themselves faint behind: 7 for a week of days; N:COLUMN those columns alone, 15:train_loss; ema:N an exponential moving average; over candles, the close's, and 20,50 draws two")
		var top, bottom optFloat
		fs.Var(&top, "max", "the value axis's top, a `NUMBER`: 10 for the means of a score out of 10, where the axis would end at the largest drawn")
		fs.Var(&bottom, "min", "the value axis's bottom, a `NUMBER`: under bars, 0 or under, as a bar's length is its number from 0")
		colors := fs.String("colors", "", "a heatmap's or a calendar's two `COLOURS`, the one under 0 and the one over it, LOW,HIGH: red,green for gains in green (red and blue when not given)")
		full := fs.Bool("full", false, "with --type number, write the number whole (2,646,517) where past a million it is written short (2.6M)")
		fs.Var(&name, "name", "a series' name in the legend in place of its column's: `COLUMN=NAME`, and more after commas (p50_ms=p50,p95_ms=p95), or --name again; x's column too, and the column a long table's series hold (revenue, where the series are the regions), for the title and an axis that names it")
		target := fs.String("target", "", "draw the one column of numbers against a target it should reach: a `COLUMN` of targets, or a number; those under it are marked; COLUMN=NUMBER holds that one of --split's panels alone")
		limit := fs.String("limit", "", "as --target, for a `COLUMN` or a number it should stay under (a plan, a budget), or LOW,HIGH to stay within: those past it are marked")
		fs.Var(&ratio, "ratio", "draw one column as a percent of another, `A/B`, and more after commas (errors/requests), or --ratio again; /B alone, each column drawn as a percent of B, a cohort's weeks of its signups; /previous, each row as a percent of the row before, a funnel's steps")
		sortBy := fs.String("sort", "", "the rows by the first series drawn: `ORDER` is desc, largest first, or asc; a Likert chart's bars also for or against, the most of that side first")
		subtitle := fs.String("subtitle", "", "a line of `TEXT` under the title: the unit, the period, the source")
		fs.Var(&highlight, "highlight", "draw the series `NAMES` names in colour and the rest grey, comma-separated, or --highlight again; with one series drawn, the bars or slices of those names along x; on a sankey, those names and their flows")
		var marked marks
		fs.Var(&marked, "mark", "a line at a place along x and a name by it, `WHEN=LABEL`: a date as the file writes one, or a name; START/END=LABEL is a band; more after commas, or --mark again")
		var joins listFlag
		fs.Var(&joins, "join", "put the columns of numbers of a second `FILE` beside the first's, their rows matched on x: a date's instant, a number or a name, each file read as it writes them, a row for each x either has; --join again for a third; a name both have is each's, named for its file")
		markFrom := fs.String("mark-from", "", "a mark at each row whose cell in `COLUMN` has words, the words by it: a column of comments, which is not drawn")
		var labels labelsFlag
		fs.Var(&labels, "labels", "write each bar's number on it, and a line's last number at its end; with --target or --limit, each miss's number and how far it is past it; --labels all, every point's number too, up to 24 along a line")
		var unit listFlag
		fs.Var(&unit, "unit", "the `UNIT` of the numbers, on the axis, the labels and the alt text: ms after each, % right after, $, £ or ¥ before (from the file's numbers, or % from a name such as uptime_pct, when not given); COLUMN=UNIT gives one column its own, as panels in other units want, more after commas or --unit again")
		slide := fs.Bool("slide", false, "larger text, for a chart on a slide or a screen across a room (drawn -w 800 -h 450, or taller for panels)")
		overFile := fs.String("over", "", "lay the option in `FILE` over csv's, last month's edited or a part of one: its colours, marks and fonts kept, the numbers csv's")
		fs.Var(&order, "order", "the `NAMES` along x in this order, comma-separated (Low,Medium,High), or --order again; those not named follow. Names of --by's column order what it draws, a heatmap's rows or a Likert chart's groups (--order Sun for a week from Sunday)")
		sameScale := fs.Bool("same-scale", false, "with --split, one y scale for every panel, so their sizes compare, as --by's panels and small multiples have unless --same-scale=false")
		split := fs.Bool("split", false, fmt.Sprintf("draw each series in its own panel, with its own axis (line or bar, 2 to %d series), side by side where -w and -h are wide, in rows past four", maxPanels))
		across := fs.Int("across", 0, "with --split, how many panels stand in a row, `N`: three past four when not given, two in a canvas under 480 wide; under 240 wide each, small multiples on one scale")
		every := fs.String("every", "", "sum each column over each `PERIOD` of the dates along x: "+strings.Join(periods, ", "))
		since := fs.String("since", "", "draw the rows dated `DATE` or after, as the file writes one: 2026-10-01, or 2026-10 for the month whole; --rolling's means take in the rows before it")
		until := fs.String("until", "", "draw the rows dated `DATE` or before, as the file writes one: 2026-12-31, or 2026-12 for the month whole")
		mean := fs.Bool("mean", false, "average the rows of each name along x into one; with --every, each period's in place of summing them")
		low := fs.String("low", "", "the `COLUMN` of each row's low end of its interval, a confidence interval's, with --high: whiskers on bars, a band about a line, and against --target points, a forest plot")
		high := fs.String("high", "", "the `COLUMN` of each row's high end of its interval, with --low")
		median := fs.Bool("median", false, "as --mean, the middle of the rows put into one in place of their mean: benchmark runs, a skewed spread")
		lowHigh := fs.Bool("low-high", false, "draw the lowest and the highest of the rows put into each one, a period's (--every) or a name's: alone, a bar from each one's lowest to its highest; with --mean or --median, about it, a band about a line, whiskers on bars")
		spread := fs.String("spread", "", "with --mean, draw the `SPREAD` of the rows put into each one about it, as --low-high draws theirs: sd a standard deviation either side, se its standard error, ci its 95% confidence interval")
		points := fs.Bool("points", false, "with --mean or --median, draw each row put into one as a dot over it, of one column")
		withN := fs.Bool("n", false, "with --mean, write under each name along x how many rows its mean is of: n = 12")
		rebase := fs.Float64("rebase", 0, "draw each column but x as an index from `N` at its first number drawn, the oldest where x holds dates: 100 for two prices compared from one start")
		drawdown := fs.Bool("drawdown", false, "draw each column as how far it lies under its highest so far along x, in percent: a price's fall from its peak")
		change := fs.Bool("change", false, "draw each column as each row's change from the row before along x, in percent, as bars: a month's return from month-end prices (--every month --last); the first row has none")
		var scales listFlag
		fs.Var(&scales, "scale", "multiply a column's numbers by a factor, `COLUMN=FACTOR`: requests_per_min=5 for a rate a minute in rows 5 minutes apart, ms=0.001 for seconds; a FACTOR alone, 0.001, for every column but x; more after commas, or --scale again")
		totals := fs.Bool("totals", false, "with --type likert, write each side's total share at its end of each bar: 57% against, 30% for, the middle answer in neither")
		sum := fs.Bool("sum", false, "add up the rows of each name along x into one")
		count := fs.Bool("count", false, "draw how many rows each name along x has (each period, with --every); with --by, a series for each name in that column")
		fs.Var(&ranges, "ranges", "put the numbers along x into ranges that start at `NUMBERS`, comma-separated (3,6,11: 0–2, 3–5, 6–10 and 11+), or --ranges again, before --count, --sum or --mean")
		share := fs.Bool("share", false, "draw --count's counts as percents of the rows: with --by, of each series' rows, and stacked, of each bar's")
		var set settings
		sizeFlags(fs, &set.width, &set.height, ", which the file carries in pixels beside the option, {\"option\": {...}, \"width\": 800}, the server's body (a script finds the series at .option.series), so render and url need no -w", ", which the file carries likewise")
		fs.Var(&set.dpr, "dpr", "the pixel `ratio` it is drawn at, 1 to 8, which the file carries likewise: 2 for a PNG sharp on a high-density screen")
		fs.Var(localeFlag{&set.locale}, "locale", "the `language` of its axis numbers and month names, and where a currency's sign goes, which the file carries likewise: de for 80.000 € (€80,000 unless told), fr, es, pt-br, ja, zh")
		bindSecondNames(fs)
		decimal := fs.String("decimal", "", "the `MARK` the numbers' decimals follow, comma or point (from the file when not given)")
		by := fs.String("by", "", "a series for each name in `COLUMN`, from a long table: a row for each x and name (found by itself when one column fits); with -y of two or more, a panel for each name; with --type likert, a bar for each group in it")
		to := fs.String("to", "", "with --type sankey, the `COLUMN` of the names the flows end at (the first of names besides x when not given); with --type dependencies, of the names each row depends on")
		positive := fs.String("positive", "", "with --type roc or pr, the `LABEL` a score should find, the rest the negatives (1 or true where the labels are 0 and 1, or true and false)")
		columns := fs.Bool("columns", false, "print each column as csv reads it, what it holds (dates, numbers and their unit, labels, answers on a scale) and its blanks, and draw nothing")
		gaps := fs.Bool("gaps", false, "in a column mostly of numbers, read a cell that is not one as a gap, and name it on stderr")
		var missing listFlag
		fs.Var(&missing, "missing", "read each cell of these `NUMBERS` as a gap, after commas (-999,85.0): the values a logger writes for a fault, compared as numbers in every column but x, and counted on stderr; or the rows within two dates, START/END, in every column or in COLUMN=START/END's: a sensor stuck at one reading")
		dates := fs.String("dates", "", "how dates written with slashes are read where no cell says (a number past 12 does): `ORDER` is month-first, 11/30/2026 as the US writes it, or day-first, 30/11/2026")
		fs.StringVar(&set.timeZone, "tz", "", "label a time axis on the clock of `ZONE`, Europe/Berlin or +02:00, which the file carries likewise: a time written with its zone (Z, +02:00) is drawn at its instant, and one without, and --mark's, read on this clock; UTC when not given; own reads each time on its own clock, as written, its zone left off")
		return func(ctx context.Context, inv *Invocation) report.Report {
			switch len(inv.Args) {
			case 1:
			case 0:
				return inv.usagef("needs the CSV file, or - for stdin")
			default:
				loose := inv.looseSaid(inv.Args)
				if loose == "" {
					// Two files to put on one chart are typed so (t498).
					loose = fmt.Sprintf("; --join %s puts a second file's columns of numbers beside the first's, their rows matched on x", inv.Args[1])
				}
				return inv.usagef("reads one CSV a call, and was given %d: %s%s", len(inv.Args), strings.Join(inv.Args, " "), loose)
			}
			if *columns {
				return csvColumns(ctx, inv, fs, *decimal, *dates, *gaps)
			}
			if rep := csvOutput(inv, inv.Args[0], *out); rep != nil {
				return *rep
			}
			var dest destination
			drawn := draw.asked(*out)
			if drawn {
				var bad string
				if dest, bad = draw.destination(inv.Args[0], *out, *dir, inv.JSON, &set); bad != "" {
					return inv.usagef("%s", bad)
				}
			} else if bad := draw.optionOnly(fs, csvName); bad != "" {
				return inv.usagef("%s", bad)
			}
			if bad := printMistake(*kind, *out, *dir, drawn); *print && bad != "" {
				return inv.usagef("%s", bad)
			}
			if *dir != "" && *out != "" {
				return inv.usagef("-o names the one file written, and -d a directory for a file a column: give one of them")
			}
			if *every != "" && !slices.Contains(periods, *every) {
				rep := inv.usagef("--every takes a period, and was given `%s`%s", *every, didYouMean(nearest(*every, periods)))
				rep.Error.Hint = "the periods are " + strings.Join(periods, ", ")
				return rep
			}
			if *kind != "" && !slices.Contains(csvTypes, *kind) {
				rep := inv.usagef("no type `%s`%s", *kind, didYouMean(nearest(*kind, csvTypes)))
				rep.Error.Hint = "the types are " + strings.Join(csvTypes, ", ")
				return rep
			}
			mark, bad := decimalMark(*decimal)
			if bad != nil {
				return *bad
			}
			sets, setBad := parseSets(setKeys)
			if setBad != "" {
				return inv.usagef("%s", setBad)
			}
			over, bad := readOver(ctx, inv, *overFile, inv.Args[0])
			if bad != nil {
				return *bad
			}
			// Last month's file's clock, where no --tz is given: its
			// times were drawn on it, and this month's are read on it.
			tz := set.timeZone
			if tz == "" && over != nil {
				tz = over.set.timeZone
			}
			if bad := (csvAsk{by: *by, count: *count, kind: *kind}).joinMistake(joins, inv.Args[0]); bad != "" {
				return inv.usagef("%s", bad)
			}
			for _, name := range joins {
				if rep := csvOutput(inv, name, *out); rep != nil {
					return *rep
				}
			}
			reading := csvReading{dates: *dates, tz: tz, decimal: mark, gaps: *gaps, counted: *count || *kind == "likert", looking: *print}
			table, bad := readCSV(ctx, inv, inv.Args[0], reading)
			if ownClock(set.timeZone) {
				// Each time is its own clock's, written so: the file
				// carries no zone to label the axis on.
				set.timeZone = ""
			}
			if bad == nil {
				table, bad = table.joinedWith(ctx, inv, joins, *x, reading)
			}
			if bad != nil {
				return *bad
			}
			// A name with a comma in it is read whole where the file has
			// it (t220).
			commas := table.commaNames()
			names := func(l listFlag) string { return withNameCommas(l, commas, false) }
			pairs := func(l listFlag) string { return withNameCommas(l, commas, true) }
			ask := csvAsk{x: *x, y: names(y), by: *by, to: *to, positive: *positive, kind: *kind, title: *title, split: *split, sameScale: *sameScale, ownScales: givenFalse(fs, "same-scale"), across: *across, order: splitNames(names(order)), name: pairs(name), subtitle: *subtitle, ratio: pairs(ratio), sort: *sortBy, target: *target, limit: *limit, every: *every, mean: *mean || *median || *lowHigh, median: *median, floating: *lowHigh && !*mean && !*median, sum: *sum, count: *count, decimal: mark, gaps: *gaps,
				highlight: splitNames(names(highlight)), labels: labels.on, everyPoint: labels.all, unit: unit.String(), slide: *slide, over: over, ranges: ranges.String(), share: *share, set: set, dir: *dir, last: *last, full: *full, fromZero: *fromZero, log: logAxes, footnote: *footnote, rolling: rolling.ns.first(), averages: rolling.ns, rollOnly: rolling.columns, rollEMA: rolling.ema, top: *largest,
				bounds: bounds{top: top.v, bottom: bottom.v}, n: *withN, totals: *totals, scale: pairs(scales), rebase: *rebase, drawdown: *drawdown, change: *change, theme: draw.chart.theme, markFrom: *markFrom, lowHigh: *lowHigh, spread: *spread, points: *points, low: *low, high: *high,
				window: window{*since, *until}, drawn: drawn, cells: draw.textCells(*out)}
			ask.y = table.ofEach(ask.y)
			ask, bad = ask.overPrevious(table)
			if bad != nil {
				return *bad
			}
			if (ask.floating || ask.change || ask.before) && ask.kind == "" {
				// --low-high alone draws bars (floatingOption), and each
				// row's change stands alone (--change, t444), as its
				// percent of the one before does (--ratio /previous).
				ask.kind = "bar"
			}
			for i, m := range marked {
				marked[i] = pairs(listFlag{m})
			}
			for i, u := range unit {
				if strings.Contains(u, "=") {
					unit[i] = pairs(listFlag{u})
				}
			}
			units, unitBad := unitPairs(unit)
			if unitBad != "" {
				return inv.usagef("%s", unitBad)
			}
			if ask.missing, unitBad = missingValues(missing); unitBad != "" {
				return inv.usagef("%s", unitBad)
			}
			if ask.sides, unitBad = scaleSides(*colors); unitBad != "" {
				return inv.usagef("%s", unitBad)
			}
			ask.units = units
			ask.marks, ask.markBad = marksOf(marked)
			for i := range ask.marks {
				ask.marks[i].at = isoMark(ask.marks[i].at, table.slashOrder)
			}
			ask.title, ask.subtitle, ask.overTitled = over.titled(ask.title, ask.subtitle)
			ask.footnote = over.footnoted(ask.footnote)
			if bad := ask.likertMistake(); bad != "" {
				return inv.usagef("%s", bad)
			}
			if bad := ask.derivedMistake(); bad != "" {
				return inv.usagef("%s", bad)
			}
			if bad := ask.emphasisMistake(); bad != "" {
				return inv.usagef("%s", bad)
			}
			if bad := ask.rangesMistake(); bad != "" {
				return inv.usagef("%s", bad)
			}
			if bad := ask.groupMistake(); bad != "" {
				return inv.usagef("%s", bad)
			}
			if bad := cmp.Or(ask.windowFlagMistake(), ask.windowMistake(), ask.dependenciesMistake(), ask.curvesMistake(), ask.parallelMistake(), ask.sankeyMistake(), ask.treemapMistake(), ask.untaken()); bad != "" {
				return inv.usagef("%s", bad)
			}
			if bad := ask.sparklineMistake(); bad != "" {
				return inv.usagef("%s", bad)
			}
			if bad := cmp.Or(ask.set.sizeMistake(), ask.changeMistake(), ask.numberMistake(), ask.fromZeroMistake(), ask.boundsMistake(), ask.logMistake(), ask.footnoteMistake(), ask.rollingMistake(), ask.topMistake(), ask.heatmapMistake(), ask.calendarMistake(), ask.colorsMistake(), ask.waterfallMistake(), ask.intervalMistake(), ask.spreadMistake(), ask.lowHighMistake(), ask.pricesMistake()); bad != "" {
				return inv.usagef("%s", bad)
			}
			rep, setBad := setInReport(fromCSV(table, ask), sets)
			if setBad != "" {
				return inv.usagef("%s", setBad)
			}
			switch {
			case *print:
				return table.looked(printed(rep, printedX(*kind, *by, *x, cmp.Or(table.xAsked(ask.planned(table)), table.header[0]))))
			case rep.Error != nil:
				return rep
			case drawn:
				return draw.draw(ctx, inv, rep, dest)
			case *dir != "":
				return writeEach(*dir, rep)
			case *out == "" || *out == "-":
				return rep
			}
			return writeOption(*out, rep)
		}
	}),
}

// decimalMark is the mark --decimal names, comma or point (or the mark
// itself), or 0 when it names none and the file decides.
func decimalMark(name string) (rune, *report.Report) {
	switch name {
	case "":
		return 0, nil
	case "comma", ",":
		return ',', nil
	case "point", ".":
		return '.', nil
	}
	rep := csvUsage("--decimal takes comma or point, and was given `%s`%s", name, didYouMean(nearest(name, []string{"comma", "point"})))
	return 0, rep
}

// csvOutput refuses an -o that would overwrite the CSV. One that names
// an image is drawn (csvDraw).
func csvOutput(inv *Invocation, in, out string) *report.Report {
	if out == "" || out == "-" || in == "-" {
		return nil
	}
	a, aerr := os.Stat(in)
	b, berr := os.Stat(out)
	if aerr == nil && berr == nil && os.SameFile(a, b) {
		rep := inv.usagef("-o %s is the CSV it reads, and would be overwritten", out)
		return &rep
	}
	return nil
}

// writeOption puts the option csv made in the file out, as render puts an
// image: whole, or not at all.
func writeOption(out string, rep report.Report) report.Report {
	fail := func(err error) report.Report {
		bad := unwritable(out, err)
		bad.Error.Title = "The option could not be written"
		return bad
	}
	file, err := create(out)
	if err != nil {
		return fail(err)
	}
	defer file.discard()
	if err := file.commit([]byte(rep.Text)); err != nil {
		return fail(err)
	}
	rep.Outputs = []report.Output{{Path: out, Format: "json", Bytes: int64(len(rep.Text))}}
	rep.Text = fmt.Sprintln(out)
	return rep
}

// csvTypes is what --type takes: the forms a table of columns draws as,
// each the style of the example of its name.
var csvTypes = []string{"line", "bar", "stacked-bars", "line-stacked", "bar-horizontal", "scatter", "pie", "heatmap", "calendar", "sankey", dependencyKind, rocKind, prKind, parallelKind, rangeKind, "likert", "waterfall", "candlestick", "treemap", "sparkline", "number"}

// palette is the site's series colours, in order: the guide's (`chartshot
// skill choose`), checked to stay apart for colour-blind readers. The
// server draws them where an option names no colours, and under the dark
// theme a set of the same hues lifted for a dark ground. Where csv has
// to name one (a sankey's branches and --highlight's names on one, and a
// line's colour within --limit), it names it as paletteColours says.
var palette = []string{"#075fc9", "#cf7e05", "#189772", "#8865f3", "#e759a5", "#3496d4", "#d8312e"}

// byPlace is the palette as an option names a colour by its place:
// palette(N), from 0, which the server draws as the Nth of the theme it
// draws in (chartshot t157). A colour written out wins over the theme,
// so the dark theme did not lift it: a line's blue within a limit was
// 3.1:1 on the dark ground, where the lifted one is 4.4:1 (t271).
var byPlace = func() []string {
	out := make([]string, len(palette))
	for i := range out {
		out[i] = fmt.Sprintf("palette(%d)", i)
	}
	return out
}()

// paletteColours is the palette csv names a colour from in an option
// drawn in theme, "" where csv writes the option and does not draw it:
// by its place under the default theme and the dark, whose palettes are
// the one palette, blue first and red last, so that one option drawn in
// both (render --dark, url --dark) has each its own; written out under
// any other theme, whose palette is another, three of them red first
// (crimson, vivid, bold), where a line within a limit would be as red as
// the part past it, and a sankey's branches, which leave the red out,
// would have it.
func paletteColours(theme string) []string {
	if theme == "" || strings.EqualFold(theme, "default") || strings.EqualFold(theme, "dark") {
		return byPlace
	}
	return palette
}

// csvTable is a CSV file read whole: its header and its rows, each as
// long as the header.
type csvTable struct {
	// shown is the file as an error names it: its path, or stdin.
	shown string
	// readAs is the note of a file that is not UTF-8, read as
	// Windows-1252, and "" of one that is.
	readAs string
	// readDates is the notes of columns of dates written with slashes,
	// read as ISO 8601 or left as labels (readSlashedDates), and of times
	// written with their zone (onClock); slashOrder the order one was
	// read in, "" for none; and clock --tz's, which a time with no zone
	// is read on (when), nil for UTC, and tz as it was given.
	readDates  []string
	slashOrder string
	clock      *time.Location
	tz         string
	// aims is the numbers of --target or --limit, on whose side of each a
	// number csv rounds is kept (placesApart); none for a column's.
	aims []float64
	// comma is what the file's cells are divided by: a comma, a semicolon
	// or a tab.
	comma rune
	// unrolled is the table --rolling made this one's means from, whose
	// numbers are drawn faint behind them; nil for any other.
	unrolled *csvTable
	// lead is how many of its first rows lie before --since, which
	// --rolling's means take in and are not drawn (windowed); led is the
	// table those rows led, once they are taken off (afterLead), nil
	// where none were. starts is each row's period's start, a table of
	// --every's periods' (periodTable), nil for any other.
	lead   int
	led    *leadIn
	starts []time.Time
	// until is where the last of --every's periods ends, zero for a
	// table of none.
	until time.Time
	// lowHigh is the lowest and the highest number of the rows --every
	// --mean put into each period, by the column's name and the period
	// as x writes it, for --low-high; nil for a table of no periods.
	lowHigh lowHighs
	// each is the numbers of the rows --mean or --median put into each
	// one, as lowHigh is kept: --points' dots, and how many a spread is
	// of.
	each rowsOf
	// tallies is the names --count's --by counts, a column for each
	// once the rows are put into periods or names; nil without it.
	tallies *nameTally
	// interval is --low's and --high's: each row's low and high, by x as
	// it writes it, of the one column drawn; and the two columns' names.
	// nil without them.
	interval     map[string][2]float64
	intervalEnds [2]string
	header       []string
	// asRead is the header as the file has it, where --name renamed a
	// column drawn; nil where none was (fileHeader).
	asRead []string
	rows   [][]string
	// whole is the file's rows, where --since, --until or --missing took
	// some or their cells away: what a total under them is of. nil where
	// rows is them all.
	whole [][]string
	// lines is the line each row starts on, for an error to point at.
	lines []int
	// numbers is what each column's cells show of how its numbers are
	// written, and the decimal mark they are read with (readNumbers).
	numbers []columnNumbers
	// lang is the language the chart is drawn in, --locale's ("" for
	// English), which a currency's sign is placed as (signTemplate);
	// typedUnit is whether --unit was a template, {value} €, its sign
	// placed by hand and kept there.
	lang      string
	typedUnit bool
	// gapped is the columns --gaps keeps, whose cells that are not
	// numbers are read as gaps (gapBadCells).
	gapped map[int]bool
	// reading is how the run was asked to read the cells.
	reading csvReading
	// above and below are the rows left out around the table: above its
	// header, and under its data (footer).
	above, below []leftRow
	// short is the rows of another length than the header's, by index,
	// and their length, for footer to leave out or refuse.
	short map[int]int
	// ragged is the rows of another length left out where the run only
	// looks (csvReading.looking), each as fieldsNote names it, in the
	// order of their lines: what a chart's refusal names.
	ragged []string
	// counted is how many numbers each name along x was put into one
	// from (byNames), by the name and then by column: -n's.
	counted map[string][]int
	// joined is what a table of two files or more keeps of them
	// (--join); nil for one file's.
	joined *joinedFiles
}

// csvReading is how a CSV's cells are read, as the options say: the
// order of dates written with slashes, --tz's clock, --decimal's mark (0
// for the file's) and --gaps.
type csvReading struct {
	dates, tz string
	decimal   rune
	gaps      bool
	// counted is --count's and --type likert's: the one column it counts
	// is a table, a list of dates or names cut from an export (t343), or
	// one question's answers (t582).
	counted bool
	// looking is --columns' and --print's, the commands to look at a
	// file with first: a row of another length is left out and named
	// (ragged), where a chart of the file is refused (t397).
	looking bool
}

// readCSV reads the CSV from the file name, or from stdin for "-". A report
// is returned in its place when it cannot be read (exit 2) or is not a
// table (exit 3).
func readCSV(ctx context.Context, inv *Invocation, name string, how csvReading) (*csvTable, *report.Report) {
	zone := how.tz
	if ownClock(zone) {
		zone = ""
	}
	clock, bad := zoneNamed(zone)
	if bad != nil {
		return nil, bad
	}
	order, bad := datesOrder(how.dates)
	if bad != nil {
		return nil, bad
	}
	var (
		data []byte
		err  error
	)
	shown := name
	if name == "-" {
		shown = "stdin"
		data, err = readStdin(ctx, inv.Stdin)
	} else {
		data, err = readFile(name)
	}
	switch {
	case errors.Is(err, context.Canceled):
		rep := interrupted("stopped while " + shown + " was read")
		return nil, &rep
	case err != nil:
		return nil, csvUnreadable(fmt.Sprintf("%s could not be read: %s", shown, pathReason(err)))
	case len(data) > maxOption:
		return nil, csvUnreadable(fmt.Sprintf("%s is larger than %d MB, far more than a chart can draw", shown, maxOption>>20))
	}
	// Excel's "CSV (Comma delimited)" is in the Windows code page, where a
	// name such as Città is not UTF-8: read as it is, the chart would say
	// Citt� and nothing would say why. It is read as that code page, and
	// a note says so; UTF-16 is read by its byte order mark (csvText).
	data, readAs, bad := csvText(data, shown)
	if bad != nil {
		return nil, bad
	}
	// A table written another way, JSON or lined up with spaces, is read
	// as its rows (tableRecords), and a note says so.
	data = lineEnds(data)
	found, shape, notTable := tableRecords(data)
	if notTable != "" {
		return nil, invalidCSV(shown+" "+notTable, "")
	}
	readAs = strings.Join(nonEmpty([]string{readAs, shape}), "; ")
	if found.rows == nil {
		if found, bad = dividedRecords(data, shown); bad != nil {
			return nil, bad
		}
	}
	width, bad := squared(shown, found.rows, found.lines, found.width)
	if bad != nil {
		return nil, bad
	}
	t, ragged := csvRecords(shown, found.comma, width, found.rows, found.lines)
	t.reading = how
	switch {
	case ragged != nil && how.looking:
		t.leaveOut(ragged)
	case ragged != nil:
		return nil, t.raggedRefusal(ragged, 0)
	}
	t.readAs = readAs
	switch {
	case t.header == nil:
		return nil, invalidCSV(shown+" is empty", "")
	case len(t.header) < 2 && !how.counted:
		return nil, invalidCSV(shown+" has one column, "+t.header[0]+": a chart needs a column of labels or dates and one of numbers", "")
	case len(t.rows) == 0 && t.ragged != nil:
		// Every row of another length: nothing is left to look at.
		return nil, t.raggedRefusal(t.ragged, 0)
	case len(t.rows) == 0:
		return nil, invalidCSV(shown+" has no rows under its header", "")
	}
	// Before its dates are rewritten: a header that is a row of them is
	// written as they were.
	noNames := t.noNamesNote()
	if t.readDates, bad = t.readSlashedDates(order); bad != nil {
		return nil, bad
	}
	t.readDates = append(nonEmpty([]string{noNames, t.namedApart()}), t.readDates...)
	t.clock, t.tz = clock, strings.TrimSpace(how.tz)
	if ownClock(how.tz) {
		t.readDates = append(t.readDates, t.onOwnClocks()...)
		return t, nil
	}
	t.readDates = append(t.readDates, t.onClock(clock, t.tz)...)
	return t, nil
}

// leadingTrimmed cuts the white space at the start of each of record's
// cells, as the CSV reader's TrimLeadingSpace does where a tab is not
// the delimiter.
func leadingTrimmed(record []string) {
	for i, cell := range record {
		record[i] = strings.TrimLeftFunc(cell, unicode.IsSpace)
	}
}

// csvRecords is the CSV's records as a table: its header the first record of
// two cells or more, and of the table's width when one is (a title with
// the delimiter in it is shorter), any above it left out (a title, the
// day it was written: a spreadsheet's export has them, t82), and every
// record with no cell filled left out. A record of another length than
// the header's is an error, but for one of a cell at most, which footer
// judges once x is known: ragged names each, in the order of their
// lines, and the table holds the others.
func csvRecords(shown string, comma rune, width int, records [][]string, lines []int) (t *csvTable, ragged []string) {
	t = &csvTable{shown: shown, comma: comma, short: map[int]int{}}
	start := slices.IndexFunc(records, func(r []string) bool { return filled(r) >= 2 && len(r) == width })
	if start < 0 {
		start = slices.IndexFunc(records, func(r []string) bool { return filled(r) >= 2 })
	}
	if start < 0 {
		// No header of two names: the first record is the header, and the
		// errors below say what is wrong with it.
		start = slices.IndexFunc(records, func(r []string) bool { return filled(r) > 0 })
		if start < 0 {
			return t, nil
		}
	}
	for k, record := range records[:start] {
		if filled(record) > 0 {
			t.above = append(t.above, leftRow{line: lines[k], text: firstFilled(record)})
		}
	}
	for i, h := range records[start] {
		h = strings.TrimSpace(h)
		if h == "" {
			h = fmt.Sprintf("column %d", i+1)
		}
		t.header = append(t.header, h)
	}
	// Every row of another length is named in one run, not the first
	// alone: a nightly build fixed one a build (t231). A row of one cell
	// is footer's to judge, but for one above a longer row of another
	// length, which no footer is.
	var other []string
	for k := start + 1; k < len(records); k++ {
		record := records[k]
		switch n := filled(record); {
		case n == 0:
			continue
		case len(record) != len(t.header) && n > 1:
			for r, length := range t.short {
				other = append(other, fieldsNote(t.lines[r], length))
				delete(t.short, r)
			}
			other = append(other, fieldsNote(lines[k], len(record)))
			continue
		case len(record) != len(t.header):
			t.short[len(t.rows)] = len(record)
			record = fitted(record, len(t.header))
		}
		t.rows = append(t.rows, record)
		t.lines = append(t.lines, lines[k])
	}
	slices.SortFunc(other, func(a, b string) int { return cmp.Compare(lineOf(a), lineOf(b)) })
	return t, other
}

// raggedRefusal is the refusal of a table with rows of another length
// than its header's, other naming each. It names too each cell of the
// other rows that is not a number, in a column mostly of numbers, read
// as the run reads them (xi its x): a short line hid a bad cell above
// it, which was said only on the next run (t325). With --gaps such a
// cell is a gap, and none is named.
func (t *csvTable) raggedRefusal(other []string, xi int) *report.Report {
	detail := fmt.Sprintf("%s, %s, and the header has %d", t.shown, shortList(other), len(t.header))
	if !t.reading.gaps && len(t.rows) > 0 {
		read := *t // its numbers its own
		read.readNumbers(t.reading.decimal, xi)
		for i, name := range read.header {
			if !read.gappable(i) {
				continue
			}
			if cells := read.nonNumbers(i); len(cells) == 1 {
				detail += fmt.Sprintf("; %s, line %d: %q is not a number", name, cells[0].line, cells[0].text)
			} else {
				detail += fmt.Sprintf("; %s: %s are not numbers", name, badCellList(cells))
			}
		}
	}
	return invalidCSV(detail, "")
}

// leaveOut takes the rows other names out of the table, where the run
// only looks, and keeps their notes (ragged).
func (t *csvTable) leaveOut(other []string) {
	gone := map[int]bool{}
	for _, note := range other {
		gone[lineOf(note)] = true
	}
	var rows [][]string
	var lines []int
	short := map[int]int{}
	for i, row := range t.rows {
		if gone[t.lines[i]] {
			continue
		}
		if n, ok := t.short[i]; ok {
			short[len(rows)] = n
		}
		rows, lines = append(rows, row), append(lines, t.lines[i])
	}
	t.rows, t.lines, t.short = rows, lines, short
	t.ragged = append(t.ragged, other...)
	slices.SortFunc(t.ragged, func(a, b string) int { return cmp.Compare(lineOf(a), lineOf(b)) })
}

// raggedSaid is the rows a look at the file left out, as a chart's
// refusal names them, or "".
func (t *csvTable) raggedSaid() string {
	if len(t.ragged) == 0 {
		return ""
	}
	return fmt.Sprintf("%s, %s, and the header has %d", t.shown, shortList(t.ragged), len(t.header))
}

// looked is rep, a look at the file (--columns, --print), with the rows
// it left out for their length named: a warning, exit 4, where the
// table was printed; the refusal's words, where it was not (t397).
func (t *csvTable) looked(rep report.Report) report.Report {
	said := t.raggedSaid()
	switch {
	case said == "":
		return rep
	case rep.Error != nil && rep.Error.Code == report.CodeInvalidCSV:
		rep.Error.Detail = said + "; " + rep.Error.Detail
		return rep
	case rep.Error != nil:
		return rep
	}
	rep.Warnings = append([]report.Warning{{Severity: "warning", Message: said + ": " +
		plural(len(t.ragged), "the row is", "the rows are") + " left out here, and a chart of the file is refused until " +
		plural(len(t.ragged), "it is", "they are") + " fixed"}}, rep.Warnings...)
	if rep.Exit == exitcode.OK {
		rep.Exit = exitcode.Warnings
	}
	return rep
}

// fieldsNote names a row of another length than the header's.
func fieldsNote(line, fields int) string {
	return fmt.Sprintf("line %d: %d %s", line, fields, plural(fields, "field", "fields"))
}

// lineOf is the line a note of a row names first: 12 of "line 12: ...".
func lineOf(note string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(strings.SplitN(note, ":", 2)[0], "line "))
	return n
}

// leftRow is a row csv left out around the table: its line, its first
// cell filled, and whether it is a total, with a total's cells, which
// are checked against the columns' (totalNotes).
type leftRow struct {
	line   int
	text   string
	total  bool
	record []string
}

// filled is how many of a record's cells hold more than spaces.
func filled(record []string) int {
	n := 0
	for _, c := range record {
		if strings.TrimSpace(c) != "" {
			n++
		}
	}
	return n
}

func firstFilled(record []string) string {
	for _, c := range record {
		if c = strings.TrimSpace(c); c != "" {
			return c
		}
	}
	return ""
}

// fitted is a record of one cell filled at most, as long as the header:
// cut where it is longer, the cell kept, and filled out with empty cells.
func fitted(record []string, n int) []string {
	out := make([]string, n)
	for i, c := range record {
		if strings.TrimSpace(c) == "" {
			continue
		}
		out[min(i, n-1)] = c
	}
	return out
}

// totalWord is a total's label, as a spreadsheet's export writes one
// under its rows: Total, Grand total, Summe, Gesamt, Somme, Suma, Totaal.
var totalWord = regexp.MustCompile(`(?i)^(grand\s+)?(totals?|totaal|totale|totalt|sum|summe|summa|somme|suma|gesamt|gesamtsumme|insgesamt|i alt)\b`)

// footer leaves out the rows at the end that are not data, as an export
// has them under its table: a total (its first cell Summe, Total, or its
// cell in x: cloc's SUM is in its second column, after the files
// counted, t221) and notes of one cell (Quelle: ..., Source: ...), with
// blank rows between.
// A row of one cell stays when the cell is in x and of x's kind, a date
// among dates, a month to come with nothing yet; and so does a total with
// one, where another row is called the same: a long table's series named
// Total, which lost its last rows (t531). A row of another length than
// the header's that stays is an error, as every one was.
func (t *csvTable) footer(xi int) *report.Report {
	totalIn := func(row []string) (string, bool) {
		if x := strings.TrimSpace(row[xi]); totalWord.MatchString(x) {
			return x, true
		}
		return firstFilled(row), totalWord.MatchString(firstFilled(row))
	}
	// A row of data fills two cells, or in a file of one column, --count's
	// list of names or dates, its one (t343): there every name was a note.
	whole := min(2, len(t.header))
	end := len(t.rows)
	for end > 1 {
		if _, total := totalIn(t.rows[end-1]); !total && filled(t.rows[end-1]) >= whole {
			break
		}
		end--
	}
	kind := (&csvTable{rows: t.rows[:end]}).xKind(xi)
	called := map[string]int{}
	for _, row := range t.rows {
		called[firstFilled(row)]++
	}
	// Numbers along x are added up too, in a total's row: a date is not.
	timed := kind == "dates" || kind == "time"
	cut := len(t.rows)
	for ; cut > end; cut-- {
		row := t.rows[cut-1]
		text, total := totalIn(row)
		if (!total && kind != "labels" || timed && called[text] > 1) && strings.TrimSpace(row[xi]) != "" &&
			(&csvTable{rows: [][]string{row}}).xKind(xi) == kind {
			break
		}
		left := leftRow{line: t.lines[cut-1], text: text, total: total}
		if total {
			left.record = row
		}
		t.below = append(t.below, left)
	}
	// Found from the end, so in the file's order backwards: each put
	// first as it came took a copy of all found before it (t92).
	slices.Reverse(t.below)
	t.rows, t.lines = t.rows[:cut], t.lines[:cut]
	var other []string
	for r := range t.rows {
		if n, ok := t.short[r]; ok {
			other = append(other, fieldsNote(t.lines[r], n))
		}
	}
	switch {
	case len(other) > 0 && t.reading.looking:
		t.leaveOut(other)
	case len(other) > 0:
		return t.raggedRefusal(other, xi)
	}
	return nil
}

// tail is where the rows at t's end begin that footer may leave out,
// whichever column is x: a total by any of its cells, and notes of one
// cell. What reads a whole column before x is known passes over them.
func (t *csvTable) tail() int {
	whole := min(2, len(t.header))
	end := len(t.rows)
	for end > 1 && (filled(t.rows[end-1]) < whole || slices.ContainsFunc(t.rows[end-1], func(c string) bool { return totalWord.MatchString(strings.TrimSpace(c)) })) {
		end--
	}
	return end
}

// aroundNoteOf is aroundNote of a chart of the kind given: a waterfall
// draws each total under the table as its closing bar, which is not
// left out.
func (t *csvTable) aroundNoteOf(kind string) string {
	if kind != "waterfall" {
		return t.aroundNote()
	}
	drawn := *t
	drawn.below = slices.DeleteFunc(slices.Clone(t.below), func(r leftRow) bool { return r.total })
	return drawn.aroundNote()
}

// aroundNote says which rows csv left out around the table, by line and
// first cell, so that a row taken for a title can be found.
func (t *csvTable) aroundNote() string {
	var parts []string
	if len(t.above) > 0 {
		parts = append(parts, "above the header, "+rowList(t.above))
	}
	if len(t.below) > 0 {
		parts = append(parts, "below the data, "+rowList(t.below))
	}
	if parts == nil {
		return ""
	}
	return doubt("left out " + strings.Join(parts, "; and "))
}

// longestSaid is the most characters of one thing csv says, a note or
// what is wrong: more than any it writes itself, and less than a file can
// put in one by the name of a column.
const longestSaid = 4000

// briefly is bind, with each note, warning and refusal of the command cut
// to longestSaid. A file of 20 MB on one line is a column of that name, and
// was written to stderr whole, once for each note that named it (t566).
func briefly(bind func(*flag.FlagSet) Run) func(*flag.FlagSet) Run {
	cut := func(s *string) {
		if len(*s) > longestSaid {
			if said := []rune(*s); len(said) > longestSaid {
				*s = string(said[:longestSaid]) + "…"
			}
		}
	}
	return func(fs *flag.FlagSet) Run {
		run := bind(fs)
		return func(ctx context.Context, inv *Invocation) report.Report {
			rep := run(ctx, inv)
			if rep.Error != nil {
				cut(&rep.Error.Detail)
				cut(&rep.Error.Hint)
			}
			for i := range rep.Notes {
				cut(&rep.Notes[i])
			}
			for i := range rep.Warnings {
				cut(&rep.Warnings[i].Path)
				cut(&rep.Warnings[i].Message)
			}
			if len(rep.Aside) > longestSaid {
				lines := strings.Split(rep.Aside, "\n")
				for i := range lines {
					cut(&lines[i])
				}
				rep.Aside = strings.Join(lines, "\n")
			}
			return rep
		}
	}
}

// cutCell is a cell as a note names it: its first forty characters.
func cutCell(text string) string {
	if cell := []rune(text); len(cell) > 40 {
		return strings.TrimSpace(string(cell[:39])) + "…"
	}
	return text
}

// rowList is rows by line: line 1 (Title), or lines 1 (Title) and 2
// (Stand: 01.12.2026); the first six and how many more, so that 40,000
// rows under a table are not a line of half a megabyte (t92).
func rowList(rows []leftRow) string {
	const shown = 6
	each := make([]string, min(len(rows), shown))
	for i, r := range rows[:len(each)] {
		text := cutCell(r.text)
		if r.total {
			text += ", a total"
		}
		each[i] = fmt.Sprintf("%d (%s)", r.line, text)
	}
	switch {
	case len(rows) > shown:
		return "lines " + strings.Join(each, ", ") + fmt.Sprintf(" and %d more", len(rows)-shown)
	case len(each) == 1:
		return "line " + each[0]
	}
	return "lines " + strings.Join(each[:len(each)-1], ", ") + " and " + each[len(each)-1]
}

// invalidUTF8 is where the first byte that is not UTF-8 is, or -1.
func invalidUTF8(data []byte) int {
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size == 1 {
			return i
		}
		i += size
	}
	return -1
}

// delimiter is the comma, semicolon or tab that most of the first ten
// lines not blank hold the same number of, and the width of a record
// that holds that many, 0 when none does: a comma then. A table's rows
// agree on their delimiter. A title above them may have none (t82), or
// one of another (Umsatz nach Region, vorläufig, above a table of
// semicolons, t92), and a row of decimal commas (1,5;2,5;3,5) has
// commas as many as its numbers' digits allow, which vary.
//
// Where as many lines agree on two of them, it is the tab, then the
// semicolon: a decimal comma in each row, and one in the header's words
// (Umsatz, Mio. EUR), are a comma a line too, and the file was divided at
// them, Jan;1 the first name and 50 its number (t528). One in a quoted
// cell divides nothing, and counts only where every one is in quotes.
func delimiter(data []byte) (rune, int) {
	var lines [][]byte
	for line := range bytes.Lines(data) {
		if len(bytes.TrimSpace(line)) > 0 {
			lines = append(lines, line)
		}
		if len(lines) == 10 {
			break
		}
	}
	for _, count := range []func([]byte, byte) int{unquotedCount, func(line []byte, d byte) int { return bytes.Count(line, []byte{d}) }} {
		best, width, agree := ',', 0, 0
		for _, d := range []byte{'\t', ';', ','} {
			wide, most := agreed(lines, d, count)
			if most > agree {
				best, width, agree = rune(d), wide, most
			}
		}
		if agree > 0 {
			return best, width
		}
	}
	return ',', 0
}

// agreed is the width of a record that holds as many of d as most of
// lines do, by count, and how many of them do. A tie goes to the wider,
// so that it does not hang on a map's order.
func agreed(lines [][]byte, d byte, count func([]byte, byte) int) (width, most int) {
	times := map[int]int{}
	for _, line := range lines {
		if n := count(line, d); n > 0 {
			times[n]++
		}
	}
	for n, lines := range times {
		if lines > most || lines == most && n+1 > width {
			width, most = n+1, lines
		}
	}
	return width, most
}

// unquotedCount is how many of d stand in line outside its quoted cells:
// a quote opens one at a cell's start alone, so the inches of a 5" pipe
// open none.
func unquotedCount(line []byte, d byte) int {
	n, start, quoted := 0, true, false
	for _, c := range line {
		switch {
		case c == '"' && (start || quoted):
			// One doubled inside a cell closes it and opens it again.
			quoted, start = !quoted, quoted
		case quoted:
		case c == d:
			n++
			start = true
		case c != ' ':
			start = false
		}
	}
	return n
}

func csvUnreadable(detail string) *report.Report {
	return &report.Report{Exit: exitcode.File, Error: &report.Error{
		Code:   report.CodeUnreadableInput,
		Title:  "The CSV could not be read",
		Detail: detail,
	}}
}

func invalidCSV(detail, hint string) *report.Report {
	return &report.Report{Exit: exitcode.MalformedInput, Error: &report.Error{
		Code:   report.CodeInvalidCSV,
		Title:  "The CSV is not a table of columns",
		Detail: detail,
		Hint:   hint,
	}}
}

// numeric is whether every cell of column i is a number or a gap, and at
// least one a number.
func (t *csvTable) numeric(i int) bool {
	found := false
	for _, row := range t.rows {
		_, gap, ok := t.cell(i, row[i])
		if !ok {
			return false
		}
		found = found || !gap
	}
	return found
}

// timeLayouts are the dates a time axis takes, with dottedLayouts: the
// ISO 8601 forms a CSV writes them in. Not slashes: 01/02/2026 is
// January or February by country, so a column of them is read as its
// cells settle and rewritten in these (readSlashedDates). One without a
// zone is UTC.
var timeLayouts = []string{
	"2006-01-02", "2006-01", time.RFC3339Nano,
	"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02 15:04",
}

// dottedLayouts are the dates of German, Russian and much of Europe's
// exports (31.01.2026, 1.2.2026, 01.2026), where a dot always has the day
// first (t87). A month with no day has two digits, as exports write it,
// and the year is held to 1000-2999, as a year alone is: so an exchange
// rate (1.0850) or a version (1.2000, 10.0850) is still a number (t91).
var dottedLayouts = []string{"2.1.2006", "01.2006", "2.1.2006 15:04:05", "2.1.2006 15:04"}

// year is a year alone, 2026, which is a date too: from 1000 to 2999, as
// timeish takes a year, so that a column of numbers such as 5000 is not
// one. Kept as a label, years with some missing stood evenly apart, a gap
// of four years as wide as one (t52).
var year = regexp.MustCompile(`^[12]\d{3}$`)

// yearsAlone is whether every cell of column i is a year alone, which is
// a number as well.
func (t *csvTable) yearsAlone(i int) bool {
	return !slices.ContainsFunc(t.rows, func(row []string) bool { return !year.MatchString(strings.TrimSpace(row[i])) })
}

// when is a cell of t read as a date: milliseconds since 1970, which is
// what the server's time axis reads. One written with no zone is read on
// --tz's clock, or UTC's (t323).
func (t *csvTable) when(s string) (int64, bool) {
	return whenIn(s, t.zone())
}

// zone is the clock t's times with no zone are read on: --tz's, or UTC.
func (t *csvTable) zone() *time.Location {
	if t.clock != nil {
		return t.clock
	}
	return time.UTC
}

// whenIn is a cell read as a date, a time with no zone read on loc's
// clock: milliseconds since 1970.
func whenIn(s string, loc *time.Location) (int64, bool) {
	s = strings.TrimSpace(s)
	if year.MatchString(s) {
		y, _ := strconv.Atoi(s)
		return dayStart(y, time.January, 1, loc).UnixMilli(), true
	}
	if len(s) < len("2006-01") || !digit(s[0]) {
		// No layout is shorter, and each starts with a digit: a column of
		// numbers was held against all of them, an error made for each.
		return 0, false
	}
	for _, layout := range timeLayouts {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			if !strings.Contains(layout, "15") {
				t = dayOf(t)
			}
			return t.UnixMilli(), true
		}
	}
	for _, layout := range dottedLayouts {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil && t.Year() >= 1000 && t.Year() <= 2999 {
			return t.UnixMilli(), true
		}
	}
	if len(s) > len("2026-10-25 00:00") {
		t, ok := zonedTime(s)
		return t.UnixMilli(), ok
	}
	return 0, false
}

// midnight is whether t is the start of its day, on its own clock: a
// day on --tz's clock is no whole number of days since 1970 in UTC.
func midnight(t time.Time) bool {
	return t.Equal(dayStart(t.Year(), t.Month(), t.Day(), t.Location()))
}

// dateStep is the least step between the labels of a time axis along
// column xi: the finest part its dates are written to, a year (2026), a
// month (2026-01, 01.2026) or a day (2026-01-05, 05.01.2026); 0 when one
// gives a time of day.
// Without it, the axis labelled the months between two years, the days
// between two months, and the hours between two days.
func (t *csvTable) dateStep(xi int) time.Duration {
	const day = 24 * time.Hour
	step := 365 * day
	for _, row := range t.rows {
		s := strings.TrimSpace(row[xi])
		switch {
		case year.MatchString(s):
		case writtenAs("2006-01", s) || writtenAs("01.2006", s):
			step = min(step, 28*day)
		case writtenAs("2006-01-02", s) || writtenAs("2.1.2006", s):
			step = min(step, day)
		default:
			return 0
		}
	}
	return step
}

func writtenAs(layout, s string) bool {
	_, err := time.Parse(layout, s)
	return err == nil
}

// timeAxis is an x axis of time along column xi, with keys after its
// type, its labels no closer than its dates fall, and written as ticks
// says. The server's own labels hide where they overlap, a day's under a
// month's: its ticks past a 31-day month or a week's fall unevenly (29
// Feb 5 8, the reference's cadence, chartshot t75), and the 29 ran into
// Feb.
func (t *csvTable) timeAxis(xi int, keys ...kv) obj {
	x := append(obj{{"type", "time"}}, keys...)
	step, labels := t.ticks(xi)
	if step > 0 {
		x = append(x, kv{"minInterval", step.Milliseconds()})
	}
	if labels != "" {
		return append(x, kv{"axisLabel", obj{{"formatter", labels}}})
	}
	label := obj{{"hideOverlap", true}}
	if t.fewDays(xi) {
		label = append(label, kv{"formatter", midnights})
	}
	return append(x, kv{"axisLabel", label})
}

// fewDays is whether column xi is times over less than the three days
// that are labelled by their weekdays (ticks). A midnight among them is
// written with its month, 8 Dec: the server's own label for it, a lone 8
// beside 04:00 and 08:00, read as a mistake, and so did Dec at a month's
// first and 2026 at a year's (t490).
func (t *csvTable) fewDays(xi int) bool {
	stamps := t.stamps(xi)
	if len(stamps) == 0 || t.dateStep(xi) != 0 {
		return false
	}
	first, last := span(stamps)
	return last.Sub(first) < 3*24*time.Hour
}

// ticks is the least step between the labels of a time axis along column
// xi, and the template they are written in where the server's own were
// taken for mistakes (t81): a year of months
// labelled its January 2026, and a week of hours its first day 30, with
// no month. Dates all on a month's first day are months, 2026-01-01 as
// 2026-01 is. Months in one year read {MMM}. A week or less of days, or
// of times over three days or more, is a label a day by its weekday,
// Mon 30, Tue 1 (t205): a team thinks of a week by its days, and a run
// put Friday in its title by hand; the axis is named for the dates
// (weekName), so no month goes unsaid. Anything longer keeps the
// server's labels: past a label a day its ticks fall unevenly where a
// 31-day month ends (31, Apr, 2, 3), and a label with its month in it
// would overlap the next there (chartshot t75).
func (t *csvTable) ticks(xi int) (time.Duration, string) {
	const day = 24 * time.Hour
	step := t.dateStep(xi)
	stamps := t.stamps(xi)
	if len(stamps) == 0 {
		return step, ""
	}
	first, last := span(stamps)
	switch {
	case step == 28*day || step == day && monthStarts(stamps):
		if first.Year() == last.Year() {
			return 28 * day, "{MMM}"
		}
		return 28 * day, ""
	case step == 0 && last.Sub(first) >= 3*day && last.Sub(first) <= 7*day,
		step == day && last.Sub(first) <= 7*day && closest(stamps) <= day:
		return day, weekdays
	}
	return step, ""
}

// closest is the least time between two of stamps that differ: a day for
// days, where a week's sums are 7 apart and are no day's (--every week).
func closest(stamps []time.Time) time.Duration {
	sorted := slices.SortedFunc(slices.Values(stamps), time.Time.Compare)
	least := time.Duration(math.MaxInt64)
	for n := 1; n < len(sorted); n++ {
		if gap := sorted[n].Sub(sorted[n-1]); gap > 0 {
			least = min(least, gap)
		}
	}
	return least
}

// monthStarts is whether every date is the start of a month.
func monthStarts(stamps []time.Time) bool {
	for _, s := range stamps {
		if s.Day() != 1 || !midnight(s) {
			return false
		}
	}
	return true
}

// monthNamed is a month's name or its short one, in English or as the
// languages near it write theirs: any word that began as a month does
// was one, and the teams Marketing, Decor and Mayoral were joined by a
// line (t563).
const monthNamed = `(jan(uary|uar|uari|vier|v)?|feb(ruary|ruar|ruari|rero)?|mar(ch|s|zo|ts)?|apr(il|ile)?|may(o)?|jun(e|i|io)?|jul(y|i|io)?|` +
	`aug(ust|usti|ustus)?|sept?(ember|embre|iembre)?|oct(ober|obre|ubre)?|nov(ember|embre|iembre)?|dec(ember|embre)?)`

// timeish matches labels that are points in time without being dates:
// a month's name, a year, a quarter, a time of day (08:30). A line suits
// them, as it does dates: 288 times of day drew as 288 bars.
var timeish = regexp.MustCompile(`(?i)^(` +
	monthNamed + `\.?( \d{2,4})?` +
	`|[12]\d{3}` +
	`|q[1-4][ -]?[12]\d{3}|[12]\d{3}[ -]?q[1-4]` +
	`|([01]?\d|2[0-3]):[0-5]\d(:[0-5]\d)?` +
	`)$`)

// xKind is what the x column holds: "dates" (every cell a date), "time"
// (months, years or quarters, kept as labels), "numbers", or "labels".
func (t *csvTable) xKind(i int) string {
	dates, times, numbers := true, true, true
	for _, row := range t.rows {
		v := strings.TrimSpace(row[i])
		if _, ok := t.when(v); !ok {
			dates = false
		}
		if !timeish.MatchString(v) {
			times = false
		}
		if _, gap, ok := t.cell(i, v); !ok || gap {
			numbers = false
		}
	}
	switch {
	case dates:
		return "dates"
	case times:
		return "time"
	case numbers:
		return "numbers"
	}
	return "labels"
}

// xKindOf is what t's column xi holds, as the chart asked for takes it:
// 1200, 1850 and 2400 are years to a line, and to a scatter, whose x is
// numbers, they are those, as no option could say (t564).
func (a csvAsk) xKindOf(t *csvTable, xi int) string {
	if a.kind == "scatter" && t.yearsAlone(xi) {
		return "numbers"
	}
	return t.xKind(xi)
}

// column is the index of the column named name, or a usage report naming
// the near misses and every column. A column is found by any name it has:
// the one drawn, the file's own where --name gave another, or either with
// its underscores as spaces (t470).
func (t *csvTable) column(flagName, name string) (int, *report.Report) {
	if i := slices.Index(t.header, name); i >= 0 {
		return i, nil
	}
	for i := range t.header {
		if t.fileHeader(i) == name {
			return i, nil
		}
	}
	// A column a chart draws spaced is found by the name drawn too, and
	// stderr's word for it by its own (t365): p50 ms is p50_ms.
	for i, h := range t.header {
		if spaced(h) == spaced(name) {
			return i, nil
		}
	}
	rep := csvUsage("%s names `%s`, and %s has no column called that%s", flagName, name, t.shown, didYouMean(nearest(name, t.header)))
	rep.Error.Hint = "its columns are " + strings.Join(t.header, ", ")
	return 0, rep
}

// csvAsk is what a csv call asks for, from its options: the columns, the
// form and title, the panels, and the periods.
type csvAsk struct {
	x, y, kind, title string
	// by is --by, the column of a long table's names.
	by string
	// to is --to, the column a sankey's flows end at, or what a
	// dependency matrix's rows depend on.
	to string
	// positive is --positive, the label a curve's score should find
	// (curves).
	positive string
	split    bool
	// name is --name's pairs, a series' name for its column's, and
	// subtitle the line under the title.
	name, subtitle string
	// target and limit are what the one column drawn is held against:
	// a column or a number it should reach, or stay under.
	target, limit string
	// ratio is --ratio's pairs, A/B: A drawn as a percent of B; and
	// sort the order of the rows by the first series, desc or asc.
	ratio, sort string
	// before is --ratio /previous, read so (overPrevious): each column
	// drawn as a percent of its row before along x, as --change draws
	// its change from it.
	before bool
	// order is the names along x in the order asked for; byOrder those of
	// --by's column, the series' or the groups' (byOrdered).
	order, byOrder []string
	// sameScale gives --split's panels one y scale; across is --across,
	// how many stand in a row.
	sameScale bool
	across    int
	// ownScales is --same-scale=false: each of --by's panels its own
	// scale, where they share one when it is not given (t367), and each
	// narrow panel, where they are small multiples on one (t457).
	ownScales bool
	every     string
	mean      bool
	// median is --median, which sets mean too: the middle of the rows
	// put into one, not their mean.
	median bool
	// sum and count, and mean without every, put the rows of one name
	// along x into one: added up, counted, or averaged.
	sum, count bool
	// ranges is --ranges' numbers, as given, which put the numbers along
	// x into ranges before the rows are put into one; share draws
	// --count's counts as percents of the rows.
	ranges string
	share  bool
	// set is what csv's file carries beside the option (t136): --locale,
	// -w and -h as given.
	set settings
	// stack is the height a stack of panels is laid out for (csvPlot's
	// tall), carried where no -h is given (t265), or 0.
	stack int
	// decimal is the decimal mark --decimal names, or 0 for the file to
	// decide.
	decimal rune
	// gaps reads a cell that is not a number as a gap, in a column most
	// of whose cells are numbers.
	gaps bool
	// highlight is the series or names along x --highlight picks out;
	// labels writes the numbers on the bars; unit is --unit's, the
	// numbers' unit; and slide makes the text larger.
	highlight []string
	// missing is --missing's numbers, each read as a gap.
	missing []missingValue
	// marks are --mark's, and markBad what is wrong with one as given;
	// markFrom is --mark-from's column of comments, each a mark.
	marks    []mark
	markBad  string
	markFrom string
	// lowHigh is --low-high: each period's lowest and highest row drawn
	// about its mean; floating is --low-high without --mean or --median,
	// each period's lowest to highest a bar of its own (t430), which puts
	// the rows into one as --mean does, mean set with it.
	lowHigh, floating bool
	// spread is --spread's, the mean's spread drawn as lowHigh is: sd,
	// se or ci, "" for none; points is --points, each row a dot.
	spread string
	points bool
	// low and high are --low's and --high's columns: each row's interval.
	low, high string
	labels    bool
	// everyPoint is --labels all: a number at every point, a line's too.
	everyPoint bool
	// unit is --unit as given, every occurrence after commas; units its
	// COLUMN=UNIT pairs, or nil for one unit for every column (t233).
	unit  string
	units []unitPair
	slide bool
	// over is --over's option, laid over csv's last, or nil.
	over *overlay
	// overTitled is whether the title is --over's file's, --title not
	// given (t193).
	overTitled bool
	// dir is -d's directory, where a sparkline for each column is
	// written, or "" for the one option.
	dir string
	// last is --last, a number tile's number its column's newest, and
	// full --full, the number written whole past a million.
	last, full bool
	// fromZero keeps a line's y axis at 0 (offZero).
	fromZero bool
	// bounds is --max and --min, the value axis's ends.
	bounds bounds
	// log is --log's axes: y, x or xy.
	log string
	// footnote is --footnote's line under the chart, or --over's file's
	// (footnoted).
	footnote string
	// rolling is --rolling's N, each series a mean of N rows (rolled);
	// averages all it was given, 20,50, two means over candles.
	rolling  int
	averages windows
	// rollOnly is the columns --rolling N:COLUMN smooths, nil for every
	// one drawn (rollingColumns); rollEMA whether it is ema:N, an
	// exponential moving average (emaColumn).
	rollOnly []string
	rollEMA  bool
	// byGiven is whether --by was given, or found, before rows were put
	// into one by it (acrossX).
	byGiven bool
	// top is --top's N, the largest kept and the rest added into Other
	// (topped).
	top int
	// n is -n: each name's count of rows under it (xNames).
	n bool
	// totals is --totals: a Likert chart's sides' totals (sideTotals).
	totals bool
	// scale is --scale's COLUMN=FACTOR pairs (scaled).
	scale string
	// rebase is --rebase's N, 0 for none (rebased); drawdown is
	// --drawdown (drawnDown), and change --change (changed).
	rebase           float64
	drawdown, change bool
	// held is the columns of numbers a long table's series hold, its
	// measures, once it is wide: uptime_pct, drawn as Nord and Sued.
	held []string
	// heldNamed is whether --name named one of them (measuresNamed).
	heldNamed bool
	// theme is --theme, the theme csv draws the option in, or "" where
	// it writes the option alone: what its colours are named by
	// (paletteColours).
	theme string
	// sides is --colors' two colours, a heatmap's or a calendar's under
	// 0 and over it, or nil (heatBounds).
	sides []string
	// window is --since's and --until's dates, the rows drawn (windowed).
	window window
	// drawn is whether csv draws an image, where it cuts long lines to
	// fit (thinnedToDraw), or writes the option, whole.
	drawn bool
	// cells is how many columns wide the text csv draws is, 0 where it
	// draws none (textnames.go).
	cells int
}

// colours is the palette csv names a colour from (paletteColours).
func (a csvAsk) colours() []string {
	return paletteColours(a.theme)
}

// csvUsage is the report of csv called wrongly, as the command's usagef
// makes it. The steps of fromCSV return one, so none of them needs the
// Invocation.
func csvUsage(format string, a ...any) *report.Report {
	rep := usage(csvName, fmt.Sprintf(format, a...))
	return &rep
}

// fromCSV is the option that draws t as ask says, with the aside on what
// was drawn and the notes on how it will read; or the report of why it
// cannot be drawn. Each step returns no more than its report. A time's
// part that -x or --by names as a column is made one first (t445).
func fromCSV(t *csvTable, ask csvAsk) report.Report {
	t, ask, bad := t.workedAlong(ask)
	if bad == nil {
		t, ask, bad = t.withParts(ask)
	}
	if bad != nil {
		return *bad
	}
	return fromTable(t, ask.planned(t))
}

// ownForm is t drawn as a type whose rows are not numbers along x, each
// made by a function of its own, and whether ask's is one.
func (t *csvTable) ownForm(xi int, ask csvAsk, around string, readNotes []string) (report.Report, bool) {
	if ask.kind == rangeKind {
		return t.span(xi, ask, around, readNotes), true
	}
	draw, ok := map[string]func(int, csvAsk, string, []string) report.Report{
		"sankey": t.sankey, dependencyKind: t.dependencies, rocKind: t.curves, prKind: t.curves, parallelKind: t.parallel, "treemap": t.treemap,
	}[ask.kind]
	if !ok {
		return report.Report{}, false
	}
	return draw(xi, ask, around, append(readNotes, unlocalised(ask)...)), true
}

// fromTable is fromCSV of a table whose columns ask names.
func fromTable(t *csvTable, ask csvAsk) report.Report {
	ask = ask.byOrdered(t)
	if ask.kind == "likert" {
		return t.likert(ask)
	}
	xi, bad := t.xRead(t.xAsked(ask))
	if bad != nil {
		return *bad
	}
	// --mark-from's column of comments is marks, and drawn as nothing else.
	var from []mark
	if t, xi, from, bad = t.commentMarks(xi, ask); bad != nil {
		return *bad
	}
	ask.marks = append(slices.Clone(ask.marks), from...)
	t.aims = ask.aims(t)
	// Said of the file's own table, before it is put wide, in date order
	// or into periods, each a table of its own (t92).
	around := t.aroundNoteOf(ask.kind)
	t, missed := t.withoutMissing(ask.missing, ask.decimal, xi)
	readNotes := slices.Concat(nonEmpty([]string{t.readAs}), t.readDates, missed, t.readNumbers(ask.decimal, xi))
	xi, scaled, bad := t.prepared(xi, ask)
	if bad != nil {
		return *bad
	}
	readNotes = slices.Concat(readNotes, t.clockNotes(), scaled)
	// A calendar's rows put into days where they are more than one a day.
	ask = ask.calendarDays(t, xi)
	if rep, ok := t.ownForm(xi, ask, around, readNotes); ok {
		return rep
	}
	// All the rows there were, whatever they are put into below; less
	// those with no name to be counted under.
	// --since's lead, the rows before it --rolling's means take in, are
	// not drawn (windowed), and are taken off once they are (afterLead).
	rows := len(t.rows) - t.lead - t.nameless(xi, ask)
	var drawnRanges, rangeNotes []string
	// Said before --count's rows put into one take --by's column.
	ask.byGiven = ask.by != ""
	if t, xi, ask.by, drawnRanges, rangeNotes, bad = t.toGroup(xi, ask); bad != nil {
		return *bad
	}
	wide, ask, long, bad := t.readLong(xi, ask)
	if bad != nil {
		return *bad
	}
	group := long.group
	if group == nil {
		ask.marks = unpanelled(ask.marks)
	}
	readNotes = append(readNotes, long.notes...)
	// gapAt is where along x the first gap the notes speak of lies.
	gapAt := long.gapAt
	// A column of comments left out is said of the table as read: a long
	// one turned wide keeps x and a column a name, and its comments went
	// unsaid (t184).
	asRead, asReadX := t, xi
	if wide != nil {
		t, xi = wide, 0
	}
	// A long table's measures in a panel for each name are panels as
	// --split's are (t179).
	split := ask.split || group != nil
	ratios, plan, y, bad := t.askedColumns(xi, ask, long.ratios)
	if bad != nil {
		return *bad
	}
	if y != "" {
		ask.y = y
	}
	ys, leftOut, bad := t.columns(xi, ask.y)
	if bad != nil {
		return *bad
	}
	if wide == nil {
		readNotes = slices.Concat(readNotes, t.numberNotes(ys), t.summedNotes(xi, ys, ask), t.stuckNotes(xi, ys))
		gapAt = t.gapPlace(xi, ys)
	}
	xKind := ask.xKindOf(t, xi)
	kind := ask.textKind(ask.runKind(ask.kindFor(xKind, len(t.rows)), t, xi), t, xi, ys)
	readNotes = append(readNotes, nonEmpty([]string{ask.gapNote(gapAt, kind), t.nearDates(xi, xKind, kind)})...)
	// Said here, of the file's own cells: --every's table of periods keeps
	// their numbers and units, and not how else they were written.
	if note := t.unitNote(ys, kind, split); note != "" && ratios == nil && ask.unit == "" && ask.rebase == 0 {
		readNotes = append(readNotes, note)
	}
	readNotes = append(readNotes, t.localeNote(ys, kind, ask.carried(0).locale != "")...)
	readNotes = append(readNotes, asRead.wordsNote(asReadX, asReadColumns(long.ms, ys))...)
	readNotes = append(readNotes, asRead.surveyNotes(asReadX, asReadColumns(long.ms, ys), ask)...)
	// rowNotes say what was done to the rows: put in date order, into
	// --every's periods, or into a row a name.
	averaged := ask.averagedPlaces(t, ys, ratios != nil)
	t, xi, ys, xKind, rowNotes, bad := t.arranged(xi, ys, xKind, ask.arranging(kind))
	if bad != nil {
		return *bad
	}
	t, shareNotes := t.withEmpty(xi, ys, drawnRanges, ask.mean).asShares(ys, kind, ask)
	rowNotes = slices.Concat(rangeNotes, rowNotes, shareNotes)
	if note := t.repeatNote(xi, xKind, kind); note != "" {
		rowNotes = append(rowNotes, note)
	}
	t, ys, group, more, bad := t.derived(xi, ys, xKind, ratios, group, plan, ask)
	if bad != nil {
		return *bad
	}
	rowNotes = append(rowNotes, more...)
	// Set on the table drawn: one put wide, into periods or groups is a
	// table of its own.
	t.lang, t.typedUnit = ask.locale(), strings.Contains(ask.unit, "{value}")
	p := csvPlot{t: t, xi: xi, ys: ys, kind: kind, xKind: xKind, split: split, groups: group, sameScale: ask.scaleShared(group), sharedByDefault: ask.sharedByDefault(group), ownScales: ask.ownScales, target: plan, labels: ask.labels, endsAsked: ask.over.endsAsked(), everyPoint: ask.everyPoint, locale: ask.locale(), colours: ask.colours(), marks: ask.marks, averaged: averaged, subtitle: ask.subtitle, fromZero: ask.fromZero, bounds: ask.bounds, log: ask.log, wholes: stackedShares(ys, kind, ask), n: ask.n, sized: ask.slideSized(), given: ask.givenHeight(), slide: ask.slide, wide: ask.givenWidth(), periods: ask.every != "", cells: ask.cells, across: ask.acrossX(), shares: ask.share, counts: ask.count, sides: ask.sides}
	p.markFrom, p.yGiven, p.yOrder, p.averages, p.perRow = ask.markFrom, ask.y != "", splitNames(ask.y), ask.averages, ask.across
	p.byOrder = ask.byOrder
	p.ys = p.drawnOrder()
	p.lowHigh = map[bool]string{true: cmp.Or(ask.every, t.header[xi])}[ask.aboutMeans()]
	p.floating = ask.floating
	p.spread, p.points = ask.spread, ask.points
	names := p.names()
	p.lit, bad = p.drawable(ask.highlight)
	if bad = cmp.Or(plan.heldAmong(t, p.ys, split), bad); bad != nil {
		return *bad
	}
	if kind == "sparkline" || kind == "number" {
		read := slices.Concat(nonEmpty([]string{around}), readNotes, rowNotes)
		return p.eachAlone(ask, ask.arranging(kind).counted(len(t.rows), rows), read, leftOut)
	}
	titled, names := group.titled(names, long.of)
	p.title = ask.titleFor(kind, titled, t.header[xi])
	p.xName, p.yName = ask.axisNames(kind, titled, t.header[xi])
	option, notes, bad := p.draw()
	if bad != nil {
		return *bad
	}
	// Before --over's file, whose own description is laid over it, and
	// with its names for csv's series.
	option = withDescription(p.ruledOff(option), ledByTitle(ask.leadTitle(kind, titled, t.header[xi]), p.describe(ask.over.named(names))))
	notes = append(notes, p.axesNote(ask, titled)...)
	if option, more, bad = dressed(option, ask); bad != nil {
		return *bad
	}
	notes = slices.Concat(notes, more, ask.slideNotes(p.tall()))
	text, thinned := ask.thinnedToDraw(format(option), lineKind(kind))
	summary := fmt.Sprintf("%s of %s by %s (%s), %s",
		kind, manyNames(p.asWrittenNames(names)), t.asWritten(xi), p.along(), p.countSaid(ask, rows))
	notes = slices.Concat([]string{summary}, nonEmpty([]string{around}), readNotes, rowNotes, notes, group.advice(t, ys, kind, split, ask), thinned, ask.sizeNote(text, xKind, lineKind(kind), len(ys)))
	notes, aside := csvAside(notes, 1)
	// A column of the file left out is a warning, as render's are, and
	// exits 4: a chart short of a series, said only in a note, was taken
	// for the whole file by a reader of the exit alone (t69). The notes
	// go in --json's object too, where stderr has nothing (t78).
	rep := report.Report{Option: json.RawMessage(text), Text: text, Aside: aside, Warnings: leftOut, Notes: notes}
	if len(leftOut) > 0 {
		rep.Exit = exitcode.Warnings
	}
	ask.stack = p.tall()
	return ask.carry(rep, p.tall())
}

// doubtMark heads a note that says the chart may not show the file's
// numbers (doubt); csvAside takes it off. A test of every run's output
// holds that it never reaches one.
const doubtMark = "\x01"

// doubt is note, marked as one that says the chart may not show the
// file's numbers as they are: a total that does not match its column,
// rows left out, cells drawn as gaps. A dozen notes a run said such a
// thing as plainly as where a currency's sign goes (t325).
func doubt(note string) string { return doubtMark + note }

// csvAside is notes in the order stderr and --json say them, and
// stderr's lines: the first lead as they are (the summary of what was
// drawn), then each that casts doubt on the numbers (doubt), then those
// on how the file was read and drawn, each group in the order it came.
func csvAside(notes []string, lead int) ([]string, string) {
	lead = min(lead, len(notes))
	ordered := slices.Clone(notes[:lead])
	for _, doubts := range []bool{true, false} {
		for _, n := range notes[lead:] {
			if strings.HasPrefix(n, doubtMark) == doubts {
				ordered = append(ordered, strings.TrimPrefix(n, doubtMark))
			}
		}
	}
	var aside strings.Builder
	for _, n := range ordered {
		aside.WriteString("chartshot csv: " + n + "\n")
	}
	return ordered, aside.String()
}

// repeatNote says when a column of labels along x holds the same label
// on several rows: each row is drawn as its own, a bar a row, which for
// a table of one row a person (312 answers, five roles) is not the
// chart of the five that was wanted: --count, --sum and --mean are.
func (t *csvTable) repeatNote(xi int, xKind, kind string) string {
	if xKind != "labels" || kind == "scatter" || kind == "number" {
		return ""
	}
	seen := map[string]bool{}
	for _, row := range t.rows {
		seen[strings.TrimSpace(row[xi])] = true
	}
	if len(seen) == len(t.rows) {
		return ""
	}
	return doubt(fmt.Sprintf("%s holds %d names on %d rows, and each row is drawn as its own: --count draws how many rows each name has, and --sum or --mean puts their numbers into one",
		t.header[xi], len(seen), len(t.rows)))
}

// arranged is t with its rows as they are drawn: in --every's periods,
// which come out in order; or the rows of one name put into one
// (--count, --sum, --mean); and dates in date order. A table made of
// periods or of names is the x column, then the columns drawn, so xi
// and ys are its own, and xKind what its x holds.
func (t *csvTable) arranged(xi int, ys []int, xKind string, ask csvAsk) (*csvTable, int, []int, string, []string, *report.Report) {
	own := func() {
		xi, ys = 0, make([]int, len(t.header)-1)
		for c := range ys {
			ys[c] = c + 1
		}
		xKind = t.xKind(xi)
	}
	var notes []string
	header := t.header[xi]
	switch {
	case ask.every != "":
		var bad *report.Report
		if t, notes, bad = t.periodic(xi, ys, xKind, ask); bad != nil {
			return nil, 0, nil, "", nil, bad
		}
		own()
		if ask.every == "month" && ask.namesMonths().named {
			// Months by name in any language, where xKind knows the
			// English ones alone: Mrz and 3月 were labels to it, and a
			// chart is the same one whatever its language.
			xKind = "time"
		}
		return t, xi, ys, xKind, notes, nil
	case ask.grouped() && t.lowHigh == nil:
		// A long table's repeats are averaged as it is put wide (widen),
		// each name's lowest and highest kept: not again here.
		if bad := t.nothingToGroup(xi, xKind, ask); bad != nil {
			return nil, 0, nil, "", nil, bad
		}
		if !ask.count {
			notes = t.blanksSaid(xi, ys, ask.putInto(), false)
		}
		var blank int
		t, blank = t.joinedOnce(xi, ys).byNames(xi, ys, ask.averaging())
		if blank > 0 {
			notes = append(notes, doubt(fmt.Sprintf("left out %d %s with nothing in %s", blank, plural(blank, "row", "rows"), header)))
		}
		own()
		if xKind == "numbers" {
			t.inNumberOrder(xi)
		}
	}
	if xKind == "dates" {
		var more []string
		t, more = t.inDateOrder(xi)
		notes = append(notes, more...)
	}
	if xKind == "numbers" && ask.kind == "line" && ask.sort == "" && !ask.grouped() {
		var more []string
		t, more = t.inLineOrder(xi)
		notes = append(notes, more...)
	}
	t, more, bad := t.nameOrder(xi, xKind, ask)
	if bad != nil {
		return nil, 0, nil, "", nil, bad
	}
	return t, xi, ys, xKind, append(notes, more...), nil
}

// xColumn is the x column: -x's, or the first.
func (t *csvTable) xColumn(x string) (int, *report.Report) {
	if x == "" {
		return 0, nil
	}
	return t.column("-x", x)
}

// columns are the columns drawn, beside x: those -y names, or else every
// column of numbers but x, with a note for each left out for a cell that
// is not a number.
func (t *csvTable) columns(xi int, y string) (ys []int, leftOut []report.Warning, bad *report.Report) {
	if y != "" {
		ys, bad = t.named(y, xi)
		return ys, nil, bad
	}
	return t.numberColumns(xi)
}

// named is the columns -y names, in its order: each one a column, not x,
// not named before, and of numbers.
func (t *csvTable) named(y string, xi int) ([]int, *report.Report) {
	var ys []int
	for _, name := range splitList(y) {
		i, bad := t.column("-y", strings.TrimSpace(name))
		switch {
		case bad != nil:
			return nil, bad
		case i == xi:
			return nil, csvUsage("-y names %s, which is the x column", t.header[i])
		case slices.Contains(ys, i):
			// Drawn twice, it would be two series of one name, the
			// second over the first (t39).
			return nil, csvUsage("-y names %s twice", t.header[i])
		case !t.numeric(i):
			return nil, notNumbers(t, i)
		}
		ys = append(ys, i)
	}
	return ys, nil
}

// numberColumns is every column of numbers but x, for a call with no -y.
// A column of numbers with one typo in it is left out, and leftOut says
// so: a chart quietly short of a series is worse than one that would not
// draw.
func (t *csvTable) numberColumns(xi int) (ys []int, leftOut []report.Warning, bad *report.Report) {
	for i := range t.header {
		switch {
		case i == xi:
		case t.numeric(i):
			ys = append(ys, i)
		default:
			if note := t.leftOutNote(i); note != "" {
				leftOut = append(leftOut, report.Warning{Severity: "warning", Path: t.header[i], Message: note})
			}
		}
	}
	if len(ys) > 0 {
		return ys, leftOut, nil
	}
	detail := fmt.Sprintf("%s has no column of numbers besides %s, so there is nothing to draw", t.shown, t.header[xi])
	if len(leftOut) == 1 && strings.HasPrefix(leftOut[0].Message, "left out: line") {
		// One column, short of numbers by its cells: they are the
		// cause, and said first, not inside two pairs of brackets under
		// another complaint, with a hint that pointed away (t231).
		cause, hint, _ := strings.Cut(strings.TrimPrefix(leftOut[0].Message, "left out: "), " (")
		detail = fmt.Sprintf("%s: %s is left out, as %s, and no other column besides %s holds numbers to draw", t.shown, leftOut[0].Path, cause, t.header[xi])
		return nil, nil, invalidCSV(detail, cmp.Or(strings.TrimSuffix(hint, ")"), "-y names the columns to draw, and -x the one along the x axis"))
	}
	if len(leftOut) > 0 {
		said := make([]string, len(leftOut))
		for n, w := range leftOut {
			said[n] = w.Path + " " + w.Message
		}
		detail += " (" + strings.Join(said, "; ") + ")"
	}
	return nil, nil, invalidCSV(detail, cmp.Or(t.surveyHint(xi, nil), "-y names the columns to draw, and -x the one along the x axis"))
}

// lineSymbols is a line's keys for its points' symbols: shown, or none.
// None is symbol "none", not showSymbol false, which hid them on the
// line but left each line's swatch in the legend a ring on a line, a
// symbol the line does not have (t176). Shown is each one: the server's
// showAllSymbol 'auto' leaves all but the labelled categories' out once
// 1.5 symbols outgrow a category, 20 of 24 at 200 wide, and warns of it
// (W1215, renderers past 9787095), where a point between two gaps is drawn only
// as its symbol (t405).
func lineSymbols(shown bool) obj {
	if shown {
		return obj{{"showSymbol", true}, {"showAllSymbol", true}}
	}
	return obj{{"symbol", "none"}}
}

// asReadColumns is the columns drawn, in the table as it was read: a
// long table's columns of numbers, ms, or ys.
func asReadColumns(ms, ys []int) []int {
	if ms != nil {
		return ms
	}
	return ys
}

// wordsNote says of each column that holds words on a few of its rows,
// and is not drawn, that it does: a column of comments (a one-off
// effect, a late booking) changes how its row is read, and a chart of
// the numbers alone does not carry it. A column with words on half its
// rows or more is one of names, and needs no saying.
func (t *csvTable) wordsNote(xi int, ys []int) []string {
	var notes []string
	for i := range t.header {
		if i == xi || slices.Contains(ys, i) || t.numeric(i) || t.leftOutNote(i) != "" {
			continue
		}
		var lines []string
		for r, row := range t.rows {
			if strings.TrimSpace(row[i]) != "" {
				lines = append(lines, strconv.Itoa(t.lines[r]))
			}
		}
		if n := len(lines); n > 0 && 2*n < len(t.rows) {
			notes = append(notes, fmt.Sprintf("%s has words on %d %s (%s %s), which a chart of the numbers does not show",
				t.header[i], n, plural(n, "row", "rows"), plural(n, "line", "lines"), listed(lines[:min(n, 5)])))
		}
	}
	return notes
}

// leftOutNote is the warning's message for column i, left out of a call
// with no -y for holding something other than numbers: its first cell
// that is not a number, or that it holds only gaps. Only a column of
// labels is left out unsaid: one with no number in it and no cell written
// as one. A column of numbers written with a decimal comma (1,5), or of
// nothing but gaps, was left out unsaid too (t50).
func (t *csvTable) leftOutNote(i int) string {
	line, text, someNumber := t.firstNonNumber(i)
	switch {
	case text == "":
		return "left out: it holds no numbers, only gaps"
	case !someNumber:
		if line, text = t.firstNumberLike(i); text == "" {
			return ""
		}
	}
	note := fmt.Sprintf("left out: line %d is %q, not a number", line, text)
	cells := t.nonNumbers(i)
	if someNumber && len(cells) > 1 {
		// Each named, not the first alone (t231).
		note = "left out: " + badCellList(cells) + " are not numbers"
	}
	if hint := t.markHint(i, text); hint != "" {
		note += " (" + hint + ")"
	} else if t.gappable(i) {
		note += " (--gaps draws " + plural(len(cells), "it, with a gap there", "them, with a gap at each") + ")"
	}
	return note
}

// gapBadCells is --gaps: each column but x that gappable passes keeps its
// cells that are not numbers as gaps from here on, and its numbers record
// them for numberNotes to name.
func (t *csvTable) gapBadCells(xi int) {
	t.gapped = map[int]bool{}
	for i := range t.header {
		if i == xi || !t.gappable(i) {
			continue
		}
		c := &t.numbers[i]
		for r, row := range t.rows {
			if _, _, ok := t.cell(i, row[i]); !ok {
				if c.gapped == 0 {
					c.firstGapped = evidence{line: t.lines[r], text: strings.TrimSpace(row[i])}
				}
				c.gapped++
			}
		}
		t.gapped[i] = true
	}
}

// gappable is whether column i has cells that are not numbers, and more
// that are: a typo in a column of numbers, and not a column of notes
// with a number in one.
func (t *csvTable) gappable(i int) bool {
	numbers, others := 0, 0
	for _, row := range t.rows {
		_, gap, ok := t.cell(i, row[i])
		switch {
		case !ok:
			others++
		case !gap:
			numbers++
		}
	}
	return others > 0 && numbers > others
}

// firstNumberLike is the line and text of column i's first cell that is
// written as a number would be (digits, and no letter) and is not read
// as one; text is "" when there is none.
func (t *csvTable) firstNumberLike(i int) (line int, text string) {
	for r, row := range t.rows {
		s := strings.TrimSpace(row[i])
		if _, _, ok := t.cell(i, s); !ok && numberLike(s) {
			return t.lines[r], s
		}
	}
	return 0, ""
}

// numberLike is whether s has a digit in it and no letter: 1,5 or $12
// or 10:30, which someone meant as a number, and not Q1 or Payments.
func numberLike(s string) bool {
	digit := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			return false
		}
		digit = digit || unicode.IsDigit(r)
	}
	return digit
}

// inDateOrder is t with its rows in the order of the dates in column xi,
// earliest first, and a note naming the first row out of order when the
// file had them in another. In the file's order, a line on a time axis
// went back over itself to each date out of place, and bars along dates
// stood out of order, with nothing said (t49). Rows of one date keep the
// file's order.
func (t *csvTable) inDateOrder(xi int) (*csvTable, []string) {
	// Times are their instants, so the hour the clock goes back comes
	// twice in order, once either side of the change (t314, t323).
	stamps := make([]int64, len(t.rows))
	for r, row := range t.rows {
		stamps[r], _ = t.when(row[xi])
	}
	first := 0
	for r := 1; r < len(stamps) && first == 0; r++ {
		if stamps[r] < stamps[r-1] {
			first = r
		}
	}
	if first == 0 {
		return t, nil
	}
	order := make([]int, len(t.rows))
	for r := range order {
		order[r] = r
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(stamps[a], stamps[b]) })
	// All else of the table goes with it: the bands, the dots and how its
	// dates were read were lost to a file written newest first (t533).
	out := *t
	out.rows, out.lines = make([][]string, len(order)), make([]int, len(order))
	if len(t.starts) == len(order) {
		out.starts = make([]time.Time, len(order))
	}
	for n, r := range order {
		out.rows[n], out.lines[n] = t.rows[r], t.lines[r]
		if len(t.starts) == len(order) {
			out.starts[n] = t.starts[r]
		}
	}
	note := fmt.Sprintf("the rows are drawn in date order: in the file, line %d's %s comes after line %d's %s",
		t.lines[first], strings.TrimSpace(t.rows[first][xi]), t.lines[first-1], strings.TrimSpace(t.rows[first-1][xi]))
	return &out, []string{note}
}

// kindFor is the chart's type: --type's, or else a line along dates,
// months or years, and bars along anything else. Against a target, bars,
// but for a run of dates past maxTargetBars rows, which stays a line on
// its time axis (t229): a cold room's minutes against its limit were
// 20,160 bars that nothing could draw.
func (a csvAsk) kindFor(xKind string, rows int) string {
	switch {
	case a.kind != "":
		return a.kind
	case a.rolling > 0:
		return "line"
	case (a.target != "" || a.limit != "") && xKind == "dates" && a.every == "" && rows > maxTargetBars:
		return "line"
	case a.target != "" || a.limit != "":
		// Bars against a line of targets, whatever lies along x.
		return "bar"
	case xKind == "dates" || xKind == "time":
		return "line"
	}
	return "bar"
}

// periodic is t put into the periods --every names (every's table: the
// period, then the columns ys), with every's notes; x must hold dates.
func (t *csvTable) periodic(xi int, ys []int, xKind string, ask csvAsk) (*csvTable, []string, *report.Report) {
	if xKind != "dates" {
		return nil, nil, invalidCSV(fmt.Sprintf("--every puts dates into periods, and %s's %s holds %s", t.shown, t.header[xi], t.heldForDates(xi, xKind)),
			"-x names a column of dates (2026-01-05)")
	}
	out, notes, problem := t.joinedOnce(xi, ys).every(xi, ys, ask.every, ask.periodHow(), ask.namesMonths(), ask.count, ask.kind == "calendar")
	if problem != "" {
		return nil, nil, csvUsage("%s", problem)
	}
	// A long table's gaps are its names' rows not there, said as it is
	// read (measuresRead); a mean is of the numbers there are.
	if ask.periodHow() == "" && !ask.count && len(ask.held) == 0 {
		notes = append(notes, t.blanksSaid(xi, ys, "sums", true)...)
	}
	return out, notes, nil
}

// namesMonths is whether --every month's periods are written by name
// (Jan, Dec 2025) and not as dates (2026-01): where the chart draws its
// x as labels, on which a date is written as it stands. That is any
// chart but a line or bars on a time axis (csvPlot.timeAxis), and rows
// put in their numbers' order (--sort), which dates refuse. The names
// are in the language of the locale the file carries.
func (a csvAsk) namesMonths() monthsAs {
	named := !onTimeAxis(a.kindFor("dates", 0)) || a.target != "" || a.limit != "" || a.sort != ""
	return monthsAs{named: named, locale: a.locale()}
}

// locale is the language the chart is drawn in: --locale's, or the one
// --over's file carries.
func (a csvAsk) locale() string {
	return a.carried(0).locale
}

// csvPlot is a chart csv draws: the table's columns ys beside its x
// column xi, as kind, along an x that holds xKind, under title; with
// split, each series in a panel of its own.
type csvPlot struct {
	t *csvTable
	// cells is csvAsk's: the columns of the text drawn, 0 for none.
	cells       int
	xi          int
	ys          []int
	kind, xKind string
	title       string
	// counts is whether its numbers are --count's, of which a name not
	// met is 0, not a gap.
	counts bool
	// across is whether a heatmap's rows lie along x, a long table's
	// (acrossX), or up the side, the file's grid's; shares whether its
	// numbers are --share's, a scale to 100%.
	across, shares bool
	// xName and yName are the axes' names, where they have them
	// (axisNames).
	xName, yName string
	split        bool
	sameScale    bool
	// sharedByDefault is sameScale given to --by's panels, not asked for;
	// ownScales is --same-scale=false, which keeps narrow panels' own
	// scales, where small multiples share one (t457).
	sharedByDefault, ownScales bool
	// groups is a long table's names, a panel each, with each of its
	// measures in every one, where -y named more than one; nil else.
	groups *grouping
	// target is what the one column drawn is held against, or nil.
	target *target
	// labels writes the numbers on the bars, or at the lines' ends
	// (--labels), and everyPoint at every point (--labels all); lit is
	// what --highlight picks out, or nil.
	labels, everyPoint bool
	// endsAsked is the series whose lines end in a number in --over's
	// file: each is written again from the CSV, as --labels writes it.
	endsAsked map[string]bool
	lit       *lit
	// averaged is the decimal places the cells of each column in ys were
	// written with before --mean averaged them, or nil when it did not:
	// what a label of an average goes by (labelPlaces).
	averaged []int
	// locale is the language the chart is drawn in, in which months
	// along an axis of labels are named.
	locale string
	// colours is the palette csv names a colour from (paletteColours).
	colours []string
	// marks are --mark's: lines and bands at places along x; and
	// markFrom the column --mark-from's comments came from.
	marks    []mark
	markFrom string
	// lowHigh is --every's period when --low-high draws each period's
	// lowest and highest about its mean, or --spread its mean's spread,
	// "" for none; floating whether it draws them alone, a bar from the
	// one to the other (floatingOption).
	lowHigh  string
	floating bool
	// spread is --spread's, and points --points (spread.go).
	spread string
	points bool
	// yGiven is whether -y named the columns, and yOrder its names in
	// its order, which ys keep in the file's; averages is --rolling's
	// Ns, each a mean over candles.
	yGiven   bool
	yOrder   []string
	averages []int
	// byOrder is --order's names of --by's column (byOrdered): the rows'
	// order, before a week's or a year's.
	byOrder []string
	// perRow is --across: how many panels stand in a row, 0 for csv's
	// choice (gridLayout).
	perRow int
	// subtitle is --subtitle's line, which may say the year (yearName).
	subtitle string
	// fromZero is --from-zero: a line's y axis from 0 (offZero).
	fromZero bool
	// bounds is --max and --min, set on the value axes (bounded).
	bounds bounds
	// log is --log's axes, y, x or xy, drawn on a log scale (logged).
	log string
	// wholes is whether each stack is a whole of 100 (--share's,
	// stacked), whose value axis ends at 100 unless --max says.
	wholes bool
	// n is -n: each name along x has under it how many rows its mean
	// is of.
	n bool
	// sized is whether the file carries the size csv lays the chart out
	// for, --slide's: a tall one's note then says its height, which the
	// file carries, where it said to render at it (t174). given is -h's
	// height, or 0.
	sized bool
	given int
	// slide is --slide, and wide -w's width, or 0: with given, the
	// canvas panels are laid out for (box).
	slide bool
	wide  int
	// periods is whether the rows are periods, --every's, each dated
	// by its start.
	periods bool
	// sides is --colors' two colours, a heatmap's or a calendar's under
	// 0 and over it, or nil for red and blue (heatBounds).
	sides []string
}

// tall is the height panels ask for (layPanels), or 0 where the chart
// is not in panels.
func (p csvPlot) tall() int {
	if p.kind == "calendar" {
		return p.calendarHeight()
	}
	if !p.split {
		return 0
	}
	switch l := p.layout(p.splitLeft()); {
	case l.cols == 1:
		return l.own
	case l.carried:
		return l.height
	}
	return 0
}

// names is the columns drawn, by their headers.
func (p csvPlot) names() []string {
	names := make([]string, len(p.ys))
	for c, i := range p.ys {
		names[c] = p.t.header[i]
	}
	return names
}

// timeAxis is whether the dates along x are on a time axis: a line, or
// bars (t137), so that a locale names their months as it does a line's,
// where a category axis writes the file's 2026-01 in any. Horizontal
// bars' is up the side (t158: the server drew them a pixel thin there
// until its renderer 4e71943). Not bars against a target, whose data are
// a category axis's.
func (p csvPlot) timeAxis() bool {
	if p.xKind != "dates" || p.target != nil && !lineKind(p.kind) {
		return false
	}
	return onTimeAxis(p.kind)
}

// onTimeAxis is whether a chart of kind draws its dates on a time axis:
// a line, bars standing on it or lying along it, or a sparkline's line.
func onTimeAxis(kind string) bool {
	return lineKind(kind) || kind == "bar" || kind == "stacked-bars" || kind == "bar-horizontal" || kind == "sparkline"
}

// sideways is whether p's dates are on a time axis up the side, as
// horizontal bars' are: each point is [number, date] there, where it is
// [date, number] along the bottom.
func (p csvPlot) sideways() bool {
	return p.kind == "bar-horizontal" && p.timeAxis()
}

// pointValue is the number of a point of p's data on a time axis, a
// [date, number] pair, or [number, date] up the side.
func (p csvPlot) pointValue(pair compact) any {
	if p.sideways() {
		return pair[0]
	}
	return pair[1]
}

// dataOf is column i's cells as p's series draws them (seriesData),
// each pair turned [number, date] where the dates are up the side.
func (p csvPlot) dataOf(i int) compact {
	if p.valueX() {
		return p.t.numberPairs(p.xi, i)
	}
	data := p.t.seriesData(p.xi, i, p.timeAxis())
	if !p.sideways() {
		return data
	}
	for r, v := range data {
		pair := v.(compact)
		data[r] = compact{pair[1], pair[0]}
	}
	return data
}

// monthNames is the months along x by name in locale's language, where
// its dates are a year's months or several years': Jan, or Dec 2025
// where they span two years, as --every month names them on a chart of
// labels; nil for any other x. --highlight takes them, so that Mar picks
// out a bar as 2026-03 does.
func (p csvPlot) monthNames(locale string) []string {
	stamps := p.t.stamps(p.xi)
	if p.xKind != "dates" || len(stamps) == 0 {
		return nil
	}
	if step, _ := p.t.ticks(p.xi); step != 28*24*time.Hour {
		return nil
	}
	first, last := span(stamps)
	names := make([]string, len(stamps))
	for r, s := range stamps {
		names[r] = monthLabel(s, locale, first.Year() != last.Year())
	}
	return names
}

// xNames is the names along x as an axis of labels, a pie or a note
// writes them: the cells as the file has them, but that a year's months
// written as dates (2026-03) are named as a time axis names them, in the
// chart's language. An axis of labels is drawn as written in any locale,
// so 2026-03 stayed 2026-03 beside 80.000 €, and of eleven of them
// every other one was drawn, where Mrz has room.
func (p csvPlot) xNames() []string {
	names := p.plainNames()
	if p.namesUpSide() {
		names, _ = p.sideNames(names, 12*p.textScale())
	}
	if p.n {
		for r, row := range p.t.rows {
			names[r] += "\nn = " + p.countOf(strings.TrimSpace(row[p.xi]))
		}
	}
	return names
}

// namesUpSide is whether p's names are up the side of bars lying along
// x, where a long one is cut short (sideNames): each takes its width
// from the bars, and one of 140 letters left them none (W1214).
func (p csvPlot) namesUpSide() bool {
	return p.kind == "bar-horizontal" && !p.timeAxis()
}

// plainNames is xNames without -n's line under each: the names as a
// mark or a note names them.
func (p csvPlot) plainNames() []string {
	if names := p.monthNames(p.locale); names != nil {
		return names
	}
	names := make([]string, len(p.t.rows))
	for r, row := range p.t.rows {
		names[r] = strings.TrimSpace(row[p.xi])
	}
	return names
}

// shapeProblem is what keeps p from being drawn: --split's limits, a pie
// of more than one column, or a scatter along anything but numbers.
func (p csvPlot) shapeProblem() *report.Report {
	names := p.names()
	switch {
	case p.sameScale && !p.split:
		return csvUsage("--same-scale gives --split's panels one y scale, and --split was not given")
	case p.split && p.kind != "line" && p.kind != "bar" && p.kind != "bar-horizontal":
		return csvUsage("--split takes --type line, bar or bar-horizontal, and was given %s: a stack is one whole, and a scatter or a pie one panel", p.kind)
	case p.groups != nil:
		// Its names and kind were seen to (grouping.mistake).
	case p.split && len(names) < 2:
		return csvUsage("--split puts each series in its own panel, and there is one to draw, %s", names[0])
	case p.perRow > 0 && !p.split && p.groups == nil:
		return csvUsage("--across is how many of --split's panels stand in a row, and this is one plot: give --split")
	case p.split && len(names) > maxPanels:
		return csvUsage("--split draws up to %d panels, and %d series are to be drawn (%s): give -y up to %d of them",
			maxPanels, len(names), strings.Join(p.asWrittenNames(names), ", "), maxPanels)
	case p.labels && !p.everyPoint && p.target != nil && lineKind(p.kind) && len(p.t.rows) > maxLabelled:
		return csvUsage("--labels writes each miss's number and how far it is, and a line of %d rows marks each stretch past its %s in red, named on stderr: leave out --labels",
			len(p.t.rows), p.target.word())
	case p.everyPoint && (lineKind(p.kind) || p.target != nil) && len(p.t.rows) > maxLabelled:
		alone := "each line's last"
		if p.target != nil {
			alone = "each miss's number and how far it is"
		}
		return csvUsage("--labels all writes a number at every point, and there are %d along x, past the %d that have room: --labels alone writes %s", len(p.t.rows), maxLabelled, alone)
	case p.n && (p.timeAxis() || p.valueX()):
		// It wrote none, and said nothing (t555).
		return csvUsage("-n writes under each name along x, and %s holds %s, on an axis whose labels the server writes: leave out -n", p.t.header[p.xi], map[bool]string{true: "dates", false: "numbers"}[p.timeAxis()])
	case p.kind == "pie" && len(names) > 1:
		return csvUsage("a pie draws one column, and %d are to be drawn (%s): give -y one of them", len(names), strings.Join(p.asWrittenNames(names), ", "))
	case p.points && pointsMistake(p.kind, names, p.asWrittenNames(names)) != "":
		// Beside grouped bars, a dot needs its bar's place (t368).
		return csvUsage("%s", pointsMistake(p.kind, names, p.asWrittenNames(names)))
	case p.kind == "scatter" && p.xKind != "numbers":
		held := map[string]string{"dates": "dates", "time": "months, years, quarters or times of day", "labels": "labels"}[p.xKind]
		return invalidCSV(fmt.Sprintf("a scatter needs numbers along x, and %s's %s holds %s", p.t.shown, p.t.header[p.xi], held),
			"-x names a column of numbers; for labels or dates, --type line or bar")
	}
	return nil
}

// chartTitle is --title, or else the name of the one column drawn, and for
// a scatter the x column's too: neither axis is named beside it.
func chartTitle(title, kind string, names []string, x string) string {
	switch {
	case title != "" || len(names) != 1:
		return title
	case kind == "scatter":
		return names[0] + " by " + x
	}
	return names[0]
}

// unmarked is the option that draws p, and its notes, before --mark's
// marks are put on it (draw).
func (p csvPlot) unmarked() (option obj, notes []string, bad *report.Report) {
	if bad := p.intervalMistake(); bad != nil {
		return nil, nil, bad
	}
	switch p.kind {
	case "pie":
		return p.pieOption()
	case "heatmap":
		return p.heatmapOption()
	case "calendar":
		return p.calendarOption()
	case "waterfall":
		return p.waterfallOption()
	case "candlestick":
		return p.candleOption()
	case "scatter":
		option, notes = p.scatterOption()
		return p.recoloured(option), append(notes, p.t.unitNotes(p.ys, false)...), nil
	}
	if p.timeAxis() {
		notes = p.t.sameDates(p.xi, !lineKind(p.kind))
	}
	notes = append(notes, p.t.unitNotes(p.ys, p.split)...)
	notes = append(notes, p.offZeroNotes()...)
	if p.namesUpSide() {
		_, cut := p.sideNames(p.plainNames(), 12*p.textScale())
		notes = append(notes, cut...)
	}
	notes = append(notes, nonEmpty([]string{p.unevenNote()})...)
	notes = append(notes, p.intervalNotes()...)
	notes = append(notes, nonEmpty([]string{p.spreadNote(), p.pointsNote(), p.joinedNote()})...)
	if p.floating {
		option, more, bad := p.floatingOption()
		return option, append(notes, more...), bad
	}
	if p.target != nil && (!p.split || p.groups != nil) {
		if bad := p.oneHeld(); bad != nil {
			return nil, nil, bad
		}
	}
	if p.target != nil && !p.split && lineKind(p.kind) {
		option, more := p.targetLine()
		return option, append(fromZeroAfterAll(option, notes), more...), nil
	}
	if p.target != nil && !p.split {
		option, more, bad := p.targetOption()
		if bad == nil {
			more = append(more, nonEmpty([]string{p.turnNote(option)})...)
		}
		return option, append(notes, more...), bad
	}
	if !p.split {
		option, crowd := p.crowding(p.ends(p.apart(p.withLowHigh(p.recoloured(p.axisOption())))))
		option, parts := p.shortParts(option)
		return option, append(notes, nonEmpty([]string{p.turnNote(option), crowd, parts, p.lowHighNote()})...), nil
	}
	option, layout := p.splitOption()
	// Each panel's band or whiskers about its line or bars, and its rows'
	// dots (t436): a long table's panels drew none, and said nothing.
	option = p.ends(p.withLowHigh(p.recoloured(option)))
	notes = append(notes, nonEmpty([]string{p.lowHighNote()})...)
	if p.target != nil {
		var more []string
		option, more = p.targetPanels(option, layout)
		notes = append(notes, more...)
	}
	notes = append(notes, nonEmpty([]string{p.turnNote(option), layout.gridNote()})...)
	if note := tallNote(fmt.Sprintf("%d panels", layout.count), "in each", layout.own, layout.need, p.given == 0, p.given); note != "" && layout.cols == 1 {
		if layout.panel <= 0 {
			// Its margins and gaps take all of -h's height: the server
			// warns that each grid draws nothing (W1214), and "their
			// labels crowd" said less than that (t389).
			note = fmt.Sprintf("%d panels: -h %d leaves them no room, and none draws: -h %d or taller gives room in each", layout.count, p.given, layout.own)
		}
		notes = append(notes, note+p.acrossHint())
	}
	if unit := unitNamed(p.t.unit(p.ys[0])); !p.sameScale && !layout.compact && unit != "" && !slices.ContainsFunc(p.ys, func(i int) bool { return unitNamed(p.t.unit(i)) != unit }) {
		notes = append(notes, fmt.Sprintf("each panel has its own %s scale, though all are in %s: --same-scale gives them one, so their sizes compare", p.scaleAxis(), unit))
	}
	if note := p.flatPanelsNote(); note != "" {
		notes = append(notes, note)
	}
	return option, notes, nil
}

// scaleShared is whether the panels share one y scale: asked for, or
// --by's by default.
func (a csvAsk) scaleShared(group *grouping) bool {
	return a.sameScale || a.sharedByDefault(group)
}

// sharedByDefault is whether the panels of group, --by's, share one y
// scale where --same-scale was not given (t367): each of one measure,
// whose sizes the panels are there to compare.
func (a csvAsk) sharedByDefault(group *grouping) bool {
	return group != nil && !a.sameScale && !a.ownScales
}

// givenFalse is whether the bool option name was given, as false:
// --same-scale=false, where --by's panels share a scale when it is not
// given at all (t367).
func givenFalse(fs *flag.FlagSet, name string) bool {
	given := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name && f.Value.String() == "false" {
			given = true
		}
	})
	return given
}

// flatPanelsNote says which panels read flat on the one scale they share
// where none was asked for, each under a tenth of the largest's numbers,
// and how to give each its own; "" else. --by's share one (t367), and so
// do small multiples (t457): visits of 12,000 beside signups of 300 in
// three panels at 800 wide drew signups a sliver, and said nothing.
func (p csvPlot) flatPanelsNote() string {
	l := p.layout(p.splitLeft())
	small := l.compact && !p.sameScale
	if !p.sharedByDefault && !small {
		return ""
	}
	sizes, top := p.panelSizes()
	var flat []string
	for n, size := range sizes {
		if size < sizes[top]/10 {
			flat = append(flat, p.panelWritten(n))
		}
	}
	if len(flat) == 0 {
		return ""
	}
	shared, wider := "--by's panels share", ""
	if small {
		shared, wider = "small multiples share", fmt.Sprintf(", and so does -w %d, where they are no small multiples", p.roomyWidth(l))
	}
	return fmt.Sprintf("on the one %s scale %s, %s %s under a tenth of %s and read as flat: --same-scale=false gives each panel its own%s",
		p.scaleAxis(), shared, listed(flat), plural(len(flat), "is", "are"), p.panelWritten(top), wider)
}

// panelSizes is the largest number of each of p's panels, by its size
// either side of 0, and the panel of the largest of them.
func (p csvPlot) panelSizes() (sizes []float64, top int) {
	sizes = make([]float64, p.panelCount())
	for n := range sizes {
		for _, i := range p.inPanel(n) {
			for _, row := range p.t.rows {
				if v, gap, ok := p.t.cell(i, row[i]); ok && !gap {
					sizes[n] = max(sizes[n], math.Abs(v))
				}
			}
		}
		if sizes[n] > sizes[top] {
			top = n
		}
	}
	return sizes, top
}

// along is what lies along p's x axis, as the summary says it.
func (p csvPlot) along() string {
	switch p.kind {
	case "pie":
		return "slices"
	case "scatter":
		return "numbers"
	case "candlestick":
		return "a candle a row"
	case "calendar":
		return "days, a cell each"
	}
	axis := "labels"
	if p.valueX() {
		axis = "numbers, each at its place"
	}
	if p.timeAxis() {
		axis = "dates, on a time axis"
		if _, labels := p.t.ticks(p.xi); labels != "" && p.kind != "sparkline" {
			axis += " labelled " + map[string]string{"{MMM}": "by month", weekdays: "by weekday", dayMonth: "by day and month"}[p.labelsAs(labels)]
		}
	}
	switch {
	case p.groups != nil:
		axis += "; a panel for each " + p.groups.by
	case p.split:
		axis += "; a panel each"
	}
	if p.split && p.layout(p.splitLeft()).cols > 1 {
		axis += ", side by side"
	}
	return axis
}

// sameDates says when a date is on two rows or more, which a line on a
// time axis joins straight up or down, a jump that is not in the data,
// and bars draw one over the other, the least alone seen; and how to
// put them into one: --every at the step the dates are written to. The
// rows are in date order, so rows of one date are side by side.
func (t *csvTable) sameDates(xi int, bars bool) []string {
	stamps := make([]int64, len(t.rows))
	for r, row := range t.rows {
		stamps[r], _ = t.when(row[xi])
	}
	// runs are the rows, from and to, of each date on more than one.
	var runs [][2]int
	for from := 0; from < len(stamps); {
		to := from + 1
		for to < len(stamps) && stamps[to] == stamps[from] {
			to++
		}
		if to-from > 1 {
			runs = append(runs, [2]int{from, to})
		}
		from = to
	}
	if len(runs) == 0 {
		return nil
	}
	var shown []string
	for _, l := range t.lines[runs[0][0]:runs[0][1]] {
		shown = append(shown, strconv.Itoa(l))
	}
	note := fmt.Sprintf("%s is on lines %s and %s", strings.TrimSpace(t.rows[runs[0][0]][xi]),
		strings.Join(shown[:len(shown)-1], ", "), shown[len(shown)-1])
	if others := len(runs) - 1; others > 0 {
		note += fmt.Sprintf(" (%d other %s on more than one line too)", others, plural(others, "date is", "dates are"))
	}
	if bars {
		note += ", and their bars are drawn one over the other: "
	} else {
		note += ", and the line joins them straight up or down: "
	}
	period := map[time.Duration]string{365 * 24 * time.Hour: "year", 28 * 24 * time.Hour: "month", 24 * time.Hour: "day"}[t.dateStep(xi)]
	if period == "" {
		return []string{doubt(note + "sum or average them into one row first")}
	}
	return []string{doubt(note + fmt.Sprintf("--every %s sums each %s's rows into one, and with --mean averages them", period, period))}
}

// advice is the notes on how the chart will read: more series than there
// are colours, or one so small beside another that it reads as flat; but
// not on a log axis, where a tenth is a step down and keeps its shape.
// --split is offered where it can be had: --rolling refuses it (t319).
func (t *csvTable) advice(ys []int, kind string, split bool, ask csvAsk) []string {
	var notes []string
	if len(ys) > len(palette) && kind != "heatmap" && !split {
		notes = append(notes, fmt.Sprintf("%d series is more than the %d colours, which repeat: --top %d adds the smallest into Other, or draw several charts", len(ys), len(palette), len(palette)-1))
	}
	if split || strings.Contains(ask.log, "y") || (kind != "line" && kind != "bar" && kind != "bar-horizontal" && kind != "scatter") {
		return notes
	}
	big, small := t.flat(ys)
	if len(small) == 0 {
		return notes
	}
	names := make([]string, len(small))
	for n, i := range small {
		names[n] = t.asWritten(i)
	}
	note := fmt.Sprintf("%s is under a tenth of %s, and on one axis reads as flat: ", listed(names), t.asWritten(big))
	if len(small) > 1 {
		note = fmt.Sprintf("%s are under a tenth of %s, and on one axis read as flat: ", listed(names), t.asWritten(big))
	}
	switch {
	case t.unitNote(ys, kind, split) != "":
		// Columns in units unlike were told the same a line before, -y
		// for -y (t237): the size is said, and not the remedy again.
		note = strings.TrimSuffix(note, ": ") + ", a second reason to draw them apart"
	case splits(kind, len(ys)) && ask.rolling == 0:
		note += "run this again with --split, for each in its own panel with its own axis"
	default:
		// The file's names, which -y takes: "-y loss (2-day mean)" named
		// a column --rolling made.
		header := t.header
		if t.unrolled != nil {
			header = t.unrolled.header
		}
		note += "draw each on its own chart, with " + dashY(append([]int{big}, small...), header)
	}
	return append(notes, note)
}

// splits is whether --split can draw a chart of this kind with n series.
func splits(kind string, n int) bool {
	return (kind == "line" || kind == "bar") && n <= maxPanels
}

// dashY is the -y of each column ys, as a note offers them: "-y a and -y b".
func dashY(ys []int, header []string) string {
	each := make([]string, len(ys))
	for n, i := range ys {
		each[n] = "-y " + shell.Word(header[i])
	}
	return listed(each)
}

// listed is items as a sentence lists them: "a", "a and b", "a, b and c".
func listed(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// thinnedToDraw is text with its lines cut to fit, where csv draws an
// image of lines, and the note of how many points went; text whole
// where it writes the option.
func (a csvAsk) thinnedToDraw(text string, lines bool) (string, []string) {
	if !a.drawn || !lines {
		return text, nil
	}
	return thinnedToDraw(text)
}

// sizeNote says when the option is past what the server takes without an
// account, and what would make it smaller. Drawn, it says nothing: the
// server answers within the call, by the plan of the key it is sent with,
// and a key's plan takes more (t396: a chart drawn was said to be
// refused). A refusal's hint is csvTooLarge.
func (a csvAsk) sizeNote(text, xKind string, lines bool, columns int) []string {
	size := sentSize(text)
	if size <= freeOption || a.drawn {
		return nil
	}
	var ways []string
	if lines {
		// thin fits a line of many points, its peaks kept; it leaves bars
		// as they are (t237: the note never named it). Drawn, csv cuts
		// them itself (t375).
		ways = append(ways, "draw it with csv -o FILE.png, which cuts its lines to fit, their peaks kept, or cut them with `chartshot thin`")
	}
	every := a.every
	if columns > 1 {
		ways = append(ways, "draw fewer columns with -y")
	}
	if xKind == "dates" && every == "" {
		ways = append(ways, "sum the rows with --every week or month (--mean for readings)")
	} else {
		ways = append(ways, "draw fewer rows")
	}
	said := ways[len(ways)-1]
	if len(ways) > 1 {
		said = strings.Join(ways[:len(ways)-1], "; ") + "; or " + said
	}
	return []string{fmt.Sprintf("the option is %d bytes, past the 64 KB the server takes without an account, "+
		"and would be refused: %s", size, said)}
}

// counted is how many rows were drawn, as the aside says it: "3 rows", or
// with --every, "3 weeks summed from 18 rows".
func (a csvAsk) counted(n, rows int) string {
	switch {
	case a.grouped():
		return a.groupedCount(n, rows)
	case a.every == "":
		return fmt.Sprintf("%d %s", n, plural(n, "row", "rows"))
	}
	verb := "summed"
	switch {
	case a.last:
		verb = "each its last row's"
	case a.count:
		verb = "counted"
	case a.median:
		verb = "as medians"
	case a.floating:
		verb = "each its lowest to its highest"
	case a.mean:
		verb = "averaged"
	}
	return fmt.Sprintf("%d %s %s from %d rows", n, plural(n, a.every, a.every+"s"), verb, rows)
}

// flatShare is the share of an axis under which a series' own rise and
// fall is lost: about 9 pixels of a chart's 300 (t154). p50 latency of 26
// to 59 ms under a p99 that reaches 711 runs over 4% of its axis, low and
// steady as it is drawn to show, and plain to read; refunds of 12 to 30
// beside revenue of 1,410 run over 1%, and read as a line along the
// bottom.
const flatShare = 0.03

// flat is the largest series drawn, and each so much smaller than it
// that, on the one axis they share, it reads as a flat line along the
// bottom: under a tenth of it, and its own rise and fall under flatShare
// of the axis. Every one, not only the smallest (t68). Stacked forms are
// left alone: there the parts make one whole.
func (t *csvTable) flat(ys []int) (big int, small []int) {
	big = ys[0]
	for _, i := range ys {
		if t.peak(i) > t.peak(big) {
			big = i
		}
	}
	axis := roundUp(t.peak(big))
	for _, i := range ys {
		if t.peak(i)*10 < t.peak(big) && t.spread(i) < flatShare*axis {
			small = append(small, i)
		}
	}
	return big, small
}

// spread is how far column i's numbers run, from the least to the
// largest: 0 for one number, or none.
func (t *csvTable) spread(i int) float64 {
	low, high := math.Inf(1), math.Inf(-1)
	for _, row := range t.rows {
		if v, gap, _ := t.cell(i, row[i]); !gap {
			low, high = min(low, v), max(high, v)
		}
	}
	return max(0, high-low)
}

// peak is the largest of column i's numbers, by size: how far its axis
// reaches from zero.
func (t *csvTable) peak(i int) float64 {
	most := 0.0
	for _, row := range t.rows {
		if v, gap, _ := t.cell(i, row[i]); !gap {
			most = max(most, math.Abs(v))
		}
	}
	return most
}

// labelChars is about how many characters the widest y axis label of the
// columns takes. An axis's top label is a round number at or past its
// largest, so a fifth more allows for the round up: 9,400 is labelled
// 10,000.
func (t *csvTable) labelChars(ys []int) int {
	most := 0
	for _, i := range ys {
		whole, negative := true, false
		for _, row := range t.rows {
			if v, gap, _ := t.cell(i, row[i]); !gap {
				whole = whole && v == math.Trunc(v)
				negative = negative || v < 0
			}
		}
		top := t.peak(i) * 1.2
		digits := len(strconv.FormatFloat(math.Max(1, math.Ceil(top)), 'f', 0, 64))
		chars := digits + (digits-1)/3
		switch {
		case top < 1:
			chars = 4 // 0.05
		case top < 10 && !whole:
			chars = 3 // 2.5
		}
		if negative {
			chars++
		}
		most = max(most, chars)
	}
	return most
}

func notNumbers(t *csvTable, i int) *report.Report {
	if cells := t.nonNumbers(i); len(cells) > 0 {
		hint := "a column drawn holds numbers; an empty cell, NA, - or #N/A is a gap"
		if markHint := t.markHint(i, cells[0].text); markHint != "" {
			hint = markHint
		} else if t.gappable(i) {
			hint = "--gaps draws it, with a gap " + plural(len(cells), "there", "at each")
		}
		if len(cells) == 1 {
			return invalidCSV(fmt.Sprintf("%s, line %d: %s is %q, which is not a number", t.shown, cells[0].line, t.header[i], cells[0].text), hint)
		}
		return invalidCSV(fmt.Sprintf("%s: %s holds %d cells that are not numbers, %s", t.shown, t.header[i], len(cells), badCellList(cells)), hint)
	}
	return invalidCSV(fmt.Sprintf("%s's %s holds no numbers, only gaps", t.shown, t.header[i]), "")
}

// badCell is a cell that is not a number, by its line and its text.
type badCell struct {
	line int
	text string
}

// badCellList is cells as a note names them: line 3's "3m41s", line 5's
// "abc", and past six, how many more (t231: one named a run, the next
// only once it was fixed).
func badCellList(cells []badCell) string {
	said := make([]string, len(cells))
	for n, c := range cells {
		said[n] = fmt.Sprintf("line %d's %q", c.line, c.text)
	}
	if len(said) > 6 {
		return shortList(said)
	}
	return listed(said)
}

// nonNumbers is each cell of column i that is neither a number nor a
// gap.
func (t *csvTable) nonNumbers(i int) []badCell {
	var cells []badCell
	for r, row := range t.rows {
		if _, _, ok := t.cell(i, row[i]); !ok {
			cells = append(cells, badCell{t.lines[r], strings.TrimSpace(row[i])})
		}
	}
	return cells
}

// firstNonNumber is the line and text of column i's first cell that is
// neither a number nor a gap, and whether the column holds a number at
// all; bad is "" when every cell is a number or a gap.
func (t *csvTable) firstNonNumber(i int) (line int, bad string, someNumber bool) {
	for r, row := range t.rows {
		_, gap, ok := t.cell(i, row[i])
		switch {
		case !ok && bad == "":
			line, bad = t.lines[r], strings.TrimSpace(row[i])
		case ok && !gap:
			someNumber = true
		}
	}
	return line, bad, someNumber && bad != ""
}

// yearName is the year every date along x is in, for the x axis to be
// named, where its labels do not say it and the title and subtitle do
// not either (t148): a year of months reads Jan to Nov, and weeks from
// 5 January Feb to Jun, with no 2026 anywhere, so the year was typed
// into a title each time. "" for dates over more than a year; for the
// file's own dates as labels, which say theirs; and for charts with no
// axis of dates (a pie, a sparkline) or with one under panels (--split),
// whose labels have no room under them. Horizontal bars' is up the side
// (t158), named beside its labels.
func (p csvPlot) yearName() string {
	stamps := p.t.stamps(p.xi)
	if p.xKind != "dates" || p.split || len(stamps) == 0 || p.kind == "pie" || p.kind == "sparkline" {
		return ""
	}
	first, last := span(stamps)
	year := strconv.Itoa(first.Year())
	switch {
	case first.Year() != last.Year(), strings.Contains(p.title+" "+p.subtitle, year):
		return ""
	case p.timeAxis():
	case p.monthNames(p.locale) == nil:
		return ""
	}
	return year
}

// dateAxis is the time axis of p's dates, with keys after its type:
// drawn from its first month's start (fromMonth) and named for its year
// (yearNamed).
func (p csvPlot) dateAxis(keys ...kv) obj {
	return p.yearNamed(p.fromMonth(p.t.timeAxis(p.xi, keys...)))
}

// fromMonth is the time axis x drawn from the start of the month of its
// first date, where the server writes its own labels (ticks gives none)
// and the date falls a little past that start (monthStart): weeks from
// 5 January read Feb to Jun, the server labelling the months that start
// inside the dates, and January, a third of the plot under it, was named
// nowhere (t159). And where the dates lie in one
// year and the axis starts on its first day, that day's label is its
// month's, Jan, where the server writes the year: '2026, Feb, Mar' was
// taken for a mistake (t81), and the axis is named for the year
// (yearName). A day's and a month's labels stay the server's, so {MMM}
// is not written on days where it ticks by day.
func (p csvPlot) fromMonth(x obj) obj {
	stamps := p.t.stamps(p.xi)
	if _, labels := p.t.ticks(p.xi); labels != "" || len(stamps) == 0 {
		return x
	}
	first, last := span(stamps)
	if start, ok := monthStart(first, last); ok {
		x, first = append(x, kv{"min", start.UnixMilli()}), start
	}
	if first.Year() == last.Year() && first.YearDay() == 1 && midnight(first) && !p.t.fewDays(p.xi) {
		x = setKey(x, "axisLabel", setKey(objOf(keyOf(x, "axisLabel")), "formatter", yearAsMonth))
	}
	return x
}

// monthStart is the start of the month of first, where a time axis from
// first to last is drawn from it (fromMonth): first falls past it by a
// week or less, and a tenth of the axis or less. Further, the axis had
// an empty strip before its data, which read as data missing, and
// still no month named: from 10 September the server's first label was
// a lone 2 (t230).
func monthStart(first, last time.Time) (time.Time, bool) {
	start := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, first.Location())
	gap := first.Sub(start)
	return start, gap > 0 && gap <= 7*24*time.Hour && gap*10 <= last.Sub(start)
}

// spanName is a time axis's name where it starts at its data, past the
// start of a month (monthStart does not move it there), and the server
// writes its labels: the first it writes is a day's (17) or the next
// month's, so the dates are named, 10 Sep – 8 Dec 2026, and with them
// the first month (t230). "" where yearName's reasons for none hold, and
// where the axis starts on a month's first day, which is labelled.
func (p csvPlot) spanName() string {
	stamps := p.t.stamps(p.xi)
	if !p.timeAxis() || p.split || len(stamps) == 0 || p.kind == "sparkline" {
		return ""
	}
	if _, labels := p.t.ticks(p.xi); labels != "" {
		return ""
	}
	first, last := span(stamps)
	if _, moved := monthStart(first, last); moved || first.Day() == 1 ||
		strings.Contains(p.title+" "+p.subtitle, strconv.Itoa(first.Year())) {
		return ""
	}
	return datesName(first, last, p.locale)
}

// yearNamed is the x axis x named for the year of its dates, centred
// under its labels, where yearName gives one; or for its dates, where
// weekName or spanName does.
func (p csvPlot) yearNamed(x obj) obj {
	year := cmp.Or(p.weekName(), p.spanName(), p.yearName())
	if year == "" {
		return x
	}
	gap := 30
	if p.sideways() {
		// Beside the labels up the side, past the widest: Jan, Mon 30,
		// 31 Dec among times, or the server's own (Feb, 15).
		_, labels := p.t.ticks(p.xi)
		if p.t.fewDays(p.xi) {
			labels = dayMonth
		}
		gap = 7*cmp.Or(map[string]int{"{MMM}": 3, weekdays: 6, dayMonth: 6}[labels], 4) + 16
	}
	return append(x, kv{"name", year}, kv{"nameLocation", "middle"}, kv{"nameGap", gap})
}

// weekdays is the template of a week's labels, Mon 30 (ticks); and
// dayMonth a week's in panels, 30 Nov (labelsAs), and a midnight's among
// times (fewDays).
const weekdays, dayMonth = "{ee} {d}", "{d} {MMM}"

// yearAsMonth writes a year's first label as its month, Jan (fromMonth),
// and midnights each midnight among times by day and month (fewDays).
// timeLabels is every way csv has a time axis write its labels, each for
// the dates along it.
var (
	yearAsMonth = obj{{"year", "{MMM}"}}
	midnights   = obj{{"year", dayMonth}, {"month", dayMonth}, {"day", dayMonth}}
	timeLabels  = []any{"{MMM}", weekdays, dayMonth, yearAsMonth, midnights}
)

// labelsAs is the template p's time axis writes its labels in, where
// ticks gives labels: a week's in panels by day and month, as their x
// axis has no name to say the month in.
func (p csvPlot) labelsAs(labels string) string {
	if p.split && labels == weekdays {
		return dayMonth
	}
	return labels
}

// weekName is the name of a time axis labelled by weekday: its dates,
// 30 Nov – 6 Dec 2026, or 7–13 Dec 2026, as its labels name no month;
// "" where it is not one, or has no name (as yearName).
func (p csvPlot) weekName() string {
	stamps := p.t.stamps(p.xi)
	if !p.timeAxis() || p.split || len(stamps) == 0 || p.kind == "sparkline" {
		return ""
	}
	if _, labels := p.t.ticks(p.xi); labels != weekdays {
		return ""
	}
	first, last := span(stamps)
	return datesName(first, last, p.locale)
}

// frame is what every chart on axes shares: the title and legend at the
// top, and a grid that holds its labels, with the bottom left free for
// the mark drawn there without an account. It names no colours: the
// theme's palette is the one drawn (see palette).
func (p csvPlot) frame(names []string, title string, right int) obj {
	var o obj
	top := 24
	if title != "" {
		o = append(o, kv{"title", obj{{"text", title}, {"left", 16}, {"top", 12}}})
		top = 52
	}
	if len(names) > 1 {
		// A legend beside a long title would run into it: under it, then.
		legend := obj{{"top", 12}, {"right", 16}}
		if title != "" && !p.besideTitle(title, names) {
			legend = obj{{"top", 40}, {"left", 16}}
			top = 76
		}
		o = append(o, kv{"legend", legend})
		// Each row it wraps onto is the grid's lower by one (t186): eight
		// names under a title ran onto a second row, over the y axis's
		// top number.
		top = max(top, 52) + (p.legendRows(names)-1)*int(24*p.textScale())
	}
	o = append(o, kv{"grid", obj{{"left", 16}, {"right", right}, {"top", top}, {"bottom", 44}, {"containLabel", true}}})
	return o
}

// besideTitle is whether a legend of names fits beside title on the
// canvas csv lays the chart out for, their text measured as the
// server's font draws it (t192): the title at 18 px, each name a 25 px
// icon, 5 px and the name at 12 px, 10 apart, all a third larger on a
// slide, with 16 px and the padding at each side and 8 between. Nine
// pixels a letter at 600 wide put a slide's legend over a title of 48.
func (p csvPlot) besideTitle(title string, names []string) bool {
	scale := p.textScale()
	width := textWidth(title, 18*scale) + 2*(16+5) + 8
	for k, n := range names {
		width += 30 + textWidth(n, 12*scale)
		if k > 0 {
			width += 10
		}
	}
	return width <= float64(p.canvasWidth())
}

// legendRows is how many rows the server's legend of names takes across
// the canvas csv lays the chart out for, as the reference flows it:
// each a 25 px icon, 5 px and its name, 10 px apart, in the width less
// 16 px each side and its padding.
func (p csvPlot) legendRows(names []string) int {
	scale := p.textScale()
	limit := float64(p.canvasWidth()-32) - 10
	rows, at := 1, 0.0
	for _, n := range names {
		item := 30 + textWidth(n, 12*scale)
		if at > 0 && at+item > limit {
			rows, at = rows+1, 0
		}
		at += item + 10
	}
	return rows
}

// axesNote says the axes are named, and why, where they are (axisNames).
func (p csvPlot) axesNote(ask csvAsk, titled []string) []string {
	if p.yName == "" || p.kind == "calendar" {
		return nil
	}
	given := "--title"
	if ask.overTitled {
		given = ask.over.shown + "'s title"
	}
	how := ": --name COLUMN=NAME renames either"
	if ask.name != "" || ask.heldNamed {
		// Said to a run that had given --name, it was noise (t301).
		how = ""
	}
	ask.title = ""
	return []string{fmt.Sprintf("%s takes the place of csv's own, %s, so the axes are named%s",
		given, ask.titleFor(p.kind, titled, p.t.header[p.xi]), how)}
}

// valuesNamed is the value axis named yName, and o with room for it:
// along the bottom under its numbers, where it lies along (bars on
// their side); else up the side, beside its numbers, past the widest
// of them, with the plot moved right to make room.
func (p csvPlot) valuesNamed(values, o obj, along bool) (obj, obj) {
	if along {
		return append(values, kv{"name", p.yName}, kv{"nameLocation", "middle"}, kv{"nameGap", 30}), o
	}
	// The gap clears the numbers' width, as labelChars has it, which is
	// at least one figure's, and the plot is moved right as far, so that
	// the name keeps clear of the image's edge however wide they are.
	gap := 7*(p.t.labelChars(p.ys)+p.t.unitChars(p.ys)) + 18
	grid := keyOf(o, "grid").(obj)
	return append(values, kv{"name", p.yName}, kv{"nameLocation", "middle"}, kv{"nameGap", gap}),
		setKey(o, "grid", setKey(grid, "left", max(keyOf(grid, "left").(int), gap+4)))
}

// rightEdge is the room left of the image's right edge: 24 pixels, and
// more for a line along labels, whose last point is at the grid's edge
// with its label centred under it, half of it past the edge. The server
// keeps no room for that half, and a long last label (Nov 2026) was cut.
func (p csvPlot) rightEdge() int {
	if p.kind == "bar-horizontal" {
		// The numbers run along the bottom, and half of the last is past
		// the plot: 3,500,000 was cut.
		chars := p.t.labelChars(p.ys) + p.t.unitChars(p.ys)
		edge := min(max(24, 4*chars+4), 80)
		if p.lying() && p.labels {
			// A panel's longest bar may reach its plot's end, and its
			// number all past it, against a target with how far it misses
			// by: '1,880 (+880)' ran 42 pixels past a panel's edge.
			if p.target != nil {
				chars = 2*chars + 4
			}
			edge = max(edge, 7*chars+10)
		}
		return edge
	}
	if !lineKind(p.kind) || p.timeAxis() || p.valueX() || len(p.t.rows) == 0 {
		return max(24, p.endRoom())
	}
	last := strings.TrimSpace(p.t.rows[len(p.t.rows)-1][p.xi])
	return max(min(max(24, 4*len([]rune(last))+4), 80), p.endRoom())
}

func (p csvPlot) axisOption() obj {
	t, ys, kind := p.t, p.ys, p.kind
	o := p.frame(p.legendNames(p.names()), p.title, p.rightEdge())
	category := obj{{"type", "category"}}
	if kind == "line" || kind == "line-stacked" {
		category = append(category, kv{"boundaryGap", false})
	}
	if kind == "bar-horizontal" {
		// The first row at the top, as the file reads.
		category = append(category, kv{"inverse", true})
	}
	category = append(category, kv{"data", compact(anys(p.xNames()))})
	unit, _ := t.axisUnit(ys...)
	values, _ := p.offZeroed(t.withUnit(obj{{"type", "value"}}, unit), ys)
	along := p.yName != "" && (p.sideways() || kind == "bar-horizontal")
	if p.yName != "" {
		values, o = p.valuesNamed(values, o, along)
	}
	switch {
	case p.sideways():
		// The first date at the top, as the file reads.
		y := p.dateAxis(kv{"inverse", true})
		if gap, ok := keyOf(y, "nameGap").(int); ok {
			// Room at the left for the year beside the labels.
			o = setKey(o, "grid", setKey(keyOf(o, "grid").(obj), "left", gap-10))
		}
		o = append(o, kv{"xAxis", values}, kv{"yAxis", y})
	case p.timeAxis():
		o = append(o, kv{"xAxis", p.dateAxis()}, kv{"yAxis", values})
	case p.valueX():
		// About its numbers, as a scatter's: steps from 100 to 1,000
		// are not drawn from 0.
		x := obj{{"type", "value"}, {"scale", true}, {"name", cmp.Or(p.xName, t.header[p.xi])}, {"nameLocation", "middle"}, {"nameGap", 30}}
		o = append(o, kv{"xAxis", x}, kv{"yAxis", values})
	case kind == "bar-horizontal":
		o = append(o, kv{"xAxis", values}, kv{"yAxis", category})
	default:
		// Names under bars turned where they will not fit flat (t167),
		// and the axis's name under them as far as they reach.
		grid := keyOf(o, "grid").(obj)
		degrees, reach := p.nameTurn(grid)
		x := p.levelNames(turned(p.yearNamed(category), degrees))
		if p.xName != "" && index(x, "name") < 0 {
			x = append(x, kv{"name", p.xName}, kv{"nameLocation", "middle"}, kv{"nameGap", max(30, reach+14)})
		}
		o = append(o, kv{"xAxis", x}, kv{"yAxis", values})
	}

	var series []any
	holes, _ := p.holes()
	for n, i := range ys {
		data := p.dataOf(i)
		s := append(obj{{"name", t.header[i]}}, style(kind, len(t.rows), n, len(ys))...)
		s, data = p.labelled(s, data, i, unit)
		s, data = p.lineData(s, i, broken(p.roundedUnder(p.litBars(data)), holes))
		series = append(series, append(p.litSeries(s), kv{"data", data}))
	}
	return append(o, kv{"series", append(series, p.rawSeries()...)})
}

// labels is column xi's cells as a category axis's data.
func (t *csvTable) labels(xi int) compact {
	var labels compact
	for _, row := range t.rows {
		labels = append(labels, strings.TrimSpace(row[xi]))
	}
	return labels
}

// lonePoints is a line's data with each number that has none beside it,
// a gap or the end on either side, given a symbol of its own, where the
// line is long enough to have none (style): such a point is drawn only
// as its symbol, and a column with a number every fifth row of 30 was in
// the legend and nowhere on the plot (t361). Filled, and larger than a
// short line's rings, as it stands alone.
func lonePoints(kind string, rows int, data compact) compact {
	if kind != "line" || rows <= shortLine {
		return data
	}
	none := func(k int) bool { return k < 0 || k >= len(data) || isGap(data[k]) }
	out, cloned := data, false
	for k, item := range data {
		if none(k) || !none(k-1) || !none(k+1) {
			continue
		}
		if !cloned {
			out, cloned = slices.Clone(data), true
		}
		point := obj{{"symbol", "circle"}, {"symbolSize", 6}}
		if o, ok := item.(obj); ok {
			out[k] = append(slices.Clone(o).without("symbol").without("symbolSize"), point...)
			continue
		}
		out[k] = append(obj{{"value", item}}, point...)
	}
	return out
}

// isGap is whether a point of a series' data has no number: null, or a
// pair or an item whose number is null.
func isGap(item any) bool {
	if o, ok := item.(obj); ok {
		item = keyOf(o, "value")
	}
	if pair := dataList(item); len(pair) == 2 {
		item = pair[1]
	}
	return item == nil
}

// shortLine is the most rows of a line that shows each point's symbol.
const shortLine = 24

// style is the keys a series is drawn with after its name: those of the
// example of its type. n is its place among count series.
func style(kind string, rows, n, count int) obj {
	switch kind {
	case "line":
		// A point between two gaps is drawn only as its symbol, and a
		// short series reads better with them; a long one is a line.
		// A long series is dense: a thinner line keeps its days apart.
		width := 3
		if rows > 60 {
			width = 2
		}
		return slices.Concat(obj{{"type", "line"}}, lineSymbols(rows <= shortLine), obj{{"lineStyle", obj{{"width", width}}}})
	case "line-stacked":
		return slices.Concat(obj{{"type", "line"}, {"stack", "all"}}, lineSymbols(false),
			obj{{"areaStyle", obj{{"opacity", 0.85}}}, {"lineStyle", obj{{"width", 0}}}})
	case "bar":
		return obj{{"type", "bar"}, {"barMaxWidth", 40}, {"itemStyle", obj{{"borderRadius", []any{4, 4, 0, 0}}}}}
	case "stacked-bars":
		s := obj{{"type", "bar"}, {"stack", "all"}, {"barMaxWidth", 44}}
		if n == count-1 {
			// The top of the stack is rounded, the parts under it square.
			s = append(s, kv{"itemStyle", obj{{"borderRadius", []any{4, 4, 0, 0}}}})
		}
		return s
	case "bar-horizontal":
		s := obj{{"type", "bar"}, {"barMaxWidth", 28}, {"itemStyle", obj{{"borderRadius", []any{0, 4, 4, 0}}}}}
		if count == 1 {
			s = append(s, kv{"label", obj{{"show", true}, {"position", "right"}}})
		}
		return s
	}
	panic("csv: no style for " + kind)
}

// maxPanels is the most panels --split draws: past twelve, each is too
// small to read at any size a page gives a chart. Past four they stand
// in rows (gridLayout), four having been the most a stack held (t292).
const maxPanels = 12

// perPanel is the most series a long table's panel holds, one for each
// column -y names: past four, they crowd it.
const perPanel = 4

// splitOption draws each series in its own panel, or a long table's
// measures in a panel for each name (groups), each with a y axis named
// for it, and all on one x axis whose labels the bottom panels alone
// show: one above the next, or side by side where the canvas is wide
// (layout).
func (p csvPlot) splitOption() (obj, panels) {
	t, ys := p.t, p.ys
	left := p.splitLeft()
	layout := p.layout(left)
	var o obj
	if p.title != "" {
		o = append(o, kv{"title", obj{{"text", p.title}, {"left", 16}, {"top", 12}}})
	}
	if p.groups != nil {
		// Each measure is in every panel, its name once and its colour
		// the same in each: the server colours series of one name alike.
		o = append(o, kv{"legend", obj{{"top", p.legendTop()}, {"right", 16}, {"data", anys(p.groups.measures)}}})
	}
	one := oneScale{compact: layout.compact}
	one.low, one.high = t.scale(ys)
	if layout.compact {
		one.low, one.high = p.compactScale()
	}
	one.logLow, one.logHigh = t.logScale(ys)
	var grids, yAxes []any
	for n := range layout.count {
		grids = append(grids, layout.grid(n, left, p.rightEdge()))
		yAxes = append(yAxes, p.panelValues(n, layout, left, one))
	}
	// --rolling's faint numbers behind each panel's means (t446).
	series := append(p.panelSeries(), p.rawSeries()...)
	if p.lying() {
		return append(o, kv{"grid", grids}, kv{"xAxis", yAxes}, kv{"yAxis", p.panelAxes(layout)}, kv{"series", series}), layout
	}
	o = append(o, kv{"grid", grids}, kv{"xAxis", p.panelAxes(layout)}, kv{"yAxis", yAxes}, kv{"series", series})
	return o, layout
}

// oneScale is the scale panels share: small multiples', or
// --same-scale's, from low to high, and on a log axis from logLow to
// logHigh.
type oneScale struct {
	low, high, logLow, logHigh float64
	compact                    bool
}

// panelValues is panel n's axis of numbers, of the panels laid out as
// layout, each plot beginning left pixels in: up its side, or along its
// bottom where bars lie along x.
func (p csvPlot) panelValues(n int, layout panels, left int, one oneScale) obj {
	t, in := p.t, p.inPanel(n)
	unit, _ := t.axisUnit(in...)
	// The name starts at the axis's line (t166): centred over it, one
	// longer than about twice the left csv gives pulled that panel's plot
	// right of the others, and bars of a name did not line up down the
	// page. Bars lying along x have it on their names' axis, this one
	// along the bottom (panelAxes).
	y := obj{{"type", "value"}, {"gridIndex", n}}
	if !p.lying() {
		y = append(y, kv{"name", p.panelName(n)}, kv{"nameTextStyle", obj{{"align", "left"}}})
	}
	switch {
	case p.logs("y"):
		// One scale on a log axis is its ends, each a power of 10: its max
		// alone left each panel's floor its own, 1 beside 0.01 (t363).
		if one.compact || p.sameScale {
			y = append(y, kv{"min", one.logLow}, kv{"max", one.logHigh})
		}
	case one.compact:
		y = append(y, kv{"min", one.low}, kv{"max", one.high})
		if one.low >= 0 || one.high <= 0 {
			y = append(y, kv{"interval", (one.high - one.low) / 2})
		} else {
			y = append(y, kv{"splitNumber", 2})
		}
	case p.sameScale:
		if one.low < 0 {
			y = append(y, kv{"min", one.low})
		}
		y = append(y, kv{"max", one.high})
	default:
		y, _ = p.offZeroed(y, in)
	}
	return p.numbersShown(t.withUnit(y, unit), n, layout, left)
}

// numbersShown is panel n's axis of numbers y with as many of them shown
// as it has room for: small multiples' in the left column alone, or the
// bottom row's where they run along it; and where bars lie along x, as
// many along a panel's width as fit: 3,000 to 12,000 ran into each other
// in 120 pixels, and 200,000 to 400,000 in a stack 200 wide. A slide's
// are a third wider.
func (p csvPlot) numbersShown(y obj, n int, layout panels, left int) obj {
	hidden := n%layout.cols != 0
	if p.lying() {
		hidden = n+layout.cols < layout.count
	}
	if layout.compact && hidden {
		return setKey(y, "axisLabel", setKey(objOf(keyOf(y, "axisLabel")), "show", false))
	}
	if !p.lying() {
		return y
	}
	wide := layout.wide
	if layout.cols == 1 {
		wide = p.plotWidth(left, p.rightEdge())
	}
	in := p.inPanel(n)
	if fit := int(float64(wide) / (7*p.textScale()*float64(p.t.labelChars(in)+p.t.unitChars(in)) + 16)); fit < 5 {
		y = append(y, kv{"splitNumber", max(2, fit)})
	}
	return y
}

// panelSeries is each series of p's panels, on its panel's axes.
func (p csvPlot) panelSeries() []any {
	t := p.t
	holes, _ := p.holes()
	var series []any
	for c, i := range p.ys {
		n := p.panelOf(c)
		unit, _ := t.axisUnit(p.inPanel(n)...)
		s := append(obj{{"name", p.seriesName(c)}}, style(p.kind, len(t.rows), 0, 1)...)
		if p.lying() {
			// A panel's bars have their numbers where --labels asks, as
			// bars standing in panels have.
			s = s.without("label")
		}
		s, data := p.labelled(s, p.dataOf(i), i, unit)
		s, data = p.lineData(s, i, broken(p.roundedUnder(p.litBars(data)), holes))
		s = append(p.litSeries(s), kv{"xAxisIndex", n}, kv{"yAxisIndex", n}, kv{"data", data})
		series = append(series, s)
	}
	return series
}

// splitLeft is where every panel's plot begins, past its y labels: one
// edge for all, wide enough for the widest axis's labels, so a point
// falls at the same x in each. containLabel would fit each panel to its
// own labels, and they would not line up. Side by side, each panel's
// labels have as much room. Bars lying along x have their names there,
// up the side: as wide as the widest, at 12 px (--slide widens the edge
// a third, slideGrid), and the axis label's 8 from the line.
func (p csvPlot) splitLeft() int {
	if !p.lying() {
		return 16 + 10 + 7*(p.t.labelChars(p.ys)+p.t.unitChars(p.ys))
	}
	if p.timeAxis() {
		// The server writes the dates: Jan, 30 Nov, or its own, as wide.
		_, labels := p.t.ticks(p.xi)
		return 16 + 7*cmp.Or(map[string]int{"{MMM}": 3}[p.labelsAs(labels)], 6) + 8
	}
	widest := 0.0
	for _, n := range p.xNames() {
		widest = max(widest, textWidth(n, 12))
	}
	return 16 + int(math.Ceil(widest)) + 8
}

// lying is whether p is --split's panels of bars lying along x: their
// names up each panel's side, the first column's alone side by side, and
// each panel's numbers along its bottom.
func (p csvPlot) lying() bool {
	return p.split && p.kind == "bar-horizontal"
}

// scaleAxis is the axis p's panels have their numbers on, as stderr
// names it: y, or x where bars lie along it.
func (p csvPlot) scaleAxis() string {
	if p.lying() {
		return "x"
	}
	return "y"
}

// numbersUnder is the room a panel of bars lying along x keeps under it
// for its numbers, past the gap over the next panel for its name.
const numbersUnder = 20

// panelInner is the room from one panel's plot to the next one's side
// by side: the next one's labels' and the last number's past this one's
// end, right; where bars lie along x, the next one's names are not
// drawn, and its first number is 0 at its line.
func (p csvPlot) panelInner(room, right int) int {
	if p.lying() {
		return right + 16
	}
	return room + right
}

// barsTall is the least height a panel of bars lying along x has room
// for its names in, one above the next, and a long table's measures
// beside each other at each name (--by); 0 for other panels.
func (p csvPlot) barsTall() int {
	if !p.lying() {
		return 0
	}
	each := 1
	if p.groups != nil {
		each = len(p.groups.measures)
	}
	return (14 + 8*each) * len(p.t.rows)
}

// panelCount is how many panels p is drawn in: one for each series, or
// for each name of a long table's.
func (p csvPlot) panelCount() int {
	if p.groups != nil {
		return len(p.groups.names)
	}
	return len(p.ys)
}

// panelOf is the panel the series c, by its place in ys, is drawn in.
func (p csvPlot) panelOf(c int) int {
	if p.groups == nil {
		return c
	}
	n, _ := p.groups.of(p.groupHeader(p.ys[c]))
	return max(n, 0)
}

// groupHeader is column i's name as a long table's grouping knows it:
// its own, before --rolling named it for its mean (t446), which put
// every run's means in the first panel.
func (p csvPlot) groupHeader(i int) string {
	if raw := p.t.unrolled; raw != nil && i < len(raw.header) {
		return raw.header[i]
	}
	return p.t.header[i]
}

// firstOfPanel is whether the series c is the first drawn in its panel:
// the one --mark's lines go on, once a panel.
func (p csvPlot) firstOfPanel(c int) bool {
	return c == 0 || p.panelOf(c-1) != p.panelOf(c)
}

// inPanel is the columns drawn in panel n.
func (p csvPlot) inPanel(n int) []int {
	var in []int
	for c, i := range p.ys {
		if p.panelOf(c) == n {
			in = append(in, i)
		}
	}
	return in
}

// nameRaised is how much higher than the server's 15 pixels a panel's
// name stands over it: where bars lie along x, the line of --target or
// --limit runs up the panel with its label at the top, and on a line
// near the panel's left 'limit 250' was drawn over its name, visits.
func (p csvPlot) nameRaised() int {
	if !p.lying() || p.target == nil {
		return 0
	}
	return int(14 * p.textScale())
}

// panelName is the name over panel n: its series', or its name's.
func (p csvPlot) panelName(n int) string {
	if p.groups != nil {
		return p.groups.names[n]
	}
	return p.t.header[p.ys[n]]
}

// panelWritten is panel n's name as stderr says it, as the file writes
// it where csv only spaced it (t365).
func (p csvPlot) panelWritten(n int) string {
	if p.groups != nil {
		return p.groups.nameWritten(n)
	}
	return p.t.asWritten(p.ys[n])
}

// seriesName is the series c's name, its column's, or of a long table's
// names in panels, its measure's: Umsatz in each.
func (p csvPlot) seriesName(c int) string {
	h := p.t.header[p.ys[c]]
	if p.groups == nil {
		return h
	}
	if _, k := p.groups.of(p.groupHeader(p.ys[c])); k >= 0 {
		return p.groups.measures[k]
	}
	return h
}

// legendTop is where the legend of a long table's measures stands: at
// the top, beside the title, or under one too long to be beside it.
func (p csvPlot) legendTop() int {
	if p.title == "" {
		return 12
	}
	if !p.besideTitle(p.title, p.groups.measures) {
		return 40
	}
	return 12
}

// panelTop is the room over the first panels: for the title, the
// legend, or both, one under the other, and a line under the title; and
// a panel's name raised over its target's label (nameRaised).
func (p csvPlot) panelTop() int {
	under := 0
	if p.subtitle != "" {
		under = subtitleRoom
	}
	switch {
	case p.groups != nil && p.legendTop() > 12:
		return 96 + under + p.nameRaised()
	case p.title != "" || p.groups != nil:
		return 72 + under + p.nameRaised()
	}
	return 44 + p.nameRaised()
}

// box is the canvas p is laid out for, where csv knows its height:
// --slide's 800 by 450, or -h's with -w's width, --slide's 800, or the
// server's 600; and 0, 0 where it does not.
func (p csvPlot) box() (width, height int) {
	switch {
	case p.sized:
		return slideBox(0)
	case p.given == 0:
		return 0, 0
	case p.wide > 0:
		return p.wide, p.given
	case p.slide:
		return 800, p.given
	}
	return 600, p.given
}

// layout is how p's panels are laid out, left being where each plot
// begins: one above the next, or side by side (t179) where the canvas
// is known, too short for them stacked, and wide, as a slide's 16:9 is.
// Stacked, three panels asked -h 700, which at 800 wide is no slide.
func (p csvPlot) layout(left int) panels {
	count := p.panelCount()
	if count > 4 || p.perRow > 1 {
		return p.gridLayout(left, count)
	}
	// Names turned under the bottom panel reach further down than flat
	// ones' 16 pixels (t167). Bars lying along x have their numbers
	// there, under each panel.
	_, reach := p.nameTurn(nil)
	gap := stackGap
	if p.lying() {
		reach, gap = 16, stackGap+numbersUnder
	}
	stacked := layPanels(count, p.panelTop(), 44+max(0, reach-16), gap, max(160, p.barsTall()))
	if p.given > 0 {
		// The file carries -h's height, so the edges between panels are
		// shares of it: shares of the stack's own, at -h 300 they put the
		// first panel's bottom over its top, and it drew nothing (t389).
		stacked = stacked.in(p.given)
	}
	width, height := p.box()
	if height == 0 || stacked.need <= height || width*3 < height*4 {
		return stacked
	}
	// --slide's labels are a third wider, and their edges with them
	// (slideGrid): the panels between are placed for that.
	room, right := left-16, p.rightEdge()
	if p.slide {
		room = room * 4 / 3
		if right > 24 {
			right = right * 4 / 3
		}
	}
	if across := layAcross(count, p.panelTop(), width, height, room, right, p.panelInner(room, right), gap); across.wide >= p.leastPanelWidth() {
		return across
	}
	return stacked
}

// compactScale is the one y scale of small multiples: --same-scale's,
// from 0, for bars and a line near it; for lines far from 0, about their
// numbers, from a round number at or under the least to one at or over
// the largest, two steps apart.
func (p csvPlot) compactScale() (low, high float64) {
	if p.kind != "line" || !p.offZero(p.ys) {
		return p.t.scale(p.ys)
	}
	least, most := math.Inf(1), math.Inf(-1)
	for _, i := range p.ys {
		for _, row := range p.t.rows {
			if v, gap, ok := p.t.cell(i, row[i]); ok && !gap {
				least, most = min(least, v), max(most, v)
			}
		}
	}
	step := niceInterval((most - least) / 2)
	return math.Floor(least/step) * step, math.Ceil(most/step) * step
}

// gridNote says how panels in rows were laid out, and as small
// multiples, what that leaves out; "" for a stack, or four or fewer
// side by side as -w and -h fit them.
func (l panels) gridNote() string {
	if l.cols == 1 || l.count <= 4 && !l.compact {
		return ""
	}
	rows := (l.count + l.cols - 1) / l.cols
	note := fmt.Sprintf("%d panels, %d across in %d %s, each %d by %d", l.count, l.cols, rows, plural(rows, "row", "rows"), l.wide, l.panel)
	switch {
	case l.compact && l.lying:
		note += ": small multiples, on one x scale, its numbers under the bottom ones alone"
	case l.compact:
		note += ": small multiples, on one y scale, its numbers left of the first column alone"
	}
	return note + "; --across N stands N in a row"
}

// compactWidth is the width under which panels side by side are small
// multiples (gridLayout): about a sparkline's.
const compactWidth = 240

// gridLayout lays count panels out in rows (t292): --across's to a row,
// else three, or two in a canvas under 480 wide. Four across do not fit
// in 620 pixels, nor twelve in a phone's width.
// Under compactWidth each, they are small multiples: one y scale, its
// numbers left of the first column alone, and as little room between as
// a name over each needs; but where --same-scale=false asks each its own
// (t457), whose numbers each panel then has. With no -h, each is three
// quarters as tall as wide, 80 to 160 pixels, and the file carries the
// height.
func (p csvPlot) gridLayout(left, count int) panels {
	width, height := p.canvasWidth(), 0
	if p.given > 0 || p.sized {
		_, height = p.box()
	}
	cols := p.perRow
	if cols == 0 {
		cols = map[bool]int{true: 2, false: 3}[width < 480]
	}
	cols = min(cols, count)
	rows := (count + cols - 1) / cols
	room, right := left-16, p.rightEdge()
	if p.slide {
		room = room * 4 / 3
	}
	gap := 48
	if p.lying() {
		// Each row's numbers are under it.
		gap += numbersUnder
	}
	l := panels{count: count, top: p.panelTop(), bottom: 44, gap: gap, cols: cols, width: width, room: room, right: right, inner: p.panelInner(room, right), lying: p.lying()}
	l.wide = (width - 16 - room - right - (cols-1)*l.inner) / cols
	if l.wide < compactWidth && !p.ownScales {
		// A line's first and last x labels stand half past its ends, and
		// the next panel's ran into them (MarJan): more room between. A
		// slide's text is a third larger, and so is the room for it. Bars
		// lying along x keep theirs: the bottom row's last number is past
		// each panel's end.
		scale := p.textScale()
		l.compact, l.gap = true, int(36*scale)+p.nameRaised()
		if !p.lying() {
			l.inner = int(float64(map[bool]int{true: 36, false: 20}[lineKind(p.kind)]) * scale)
		}
		l.wide = (width - 16 - room - right - (cols-1)*l.inner) / cols
	}
	if degrees, reach := p.panelTurn(l); degrees > 0 {
		// Names turned under the bottom row reach further down than flat
		// ones' 16 pixels, as a stack's do (t167, t425).
		l.bottom += max(0, reach-16)
	}
	if height == 0 {
		l.panel = max(min(max(l.wide*3/4, 80), 160), p.barsTall())
		l.need = l.top + l.bottom + (rows-1)*l.gap + rows*l.panel
		height, l.carried = (l.need+9)/10*10, true
	}
	l.height = height
	l.panel = (height - l.top - l.bottom - (rows-1)*l.gap) / rows
	return l
}

// roomyWidth is the -w at which panels laid out as l in rows are each
// compactWidth wide, and so no small multiples, to the next 50: with as
// many in a row, or where csv chooses, three past 480 wide.
func (p csvPlot) roomyWidth(l panels) int {
	need := func(cols int) int {
		return 16 + l.room + l.right + (cols-1)*p.panelInner(l.room, l.right) + cols*compactWidth
	}
	cols := l.cols
	if p.perRow == 0 && cols == 2 && need(cols) >= 480 {
		cols = min(3, l.count)
	}
	return (need(cols) + 49) / 50 * 50
}

// leastPanelWidth is the narrowest a panel side by side may be: room
// for each of its x labels where they are names, which a category axis
// draws each in its own share of the width, and the server leaves out
// where they do not fit (5 teams in a third of a slide lost two); and
// else minPanelWidth, a time axis's labels as few as its width has room
// for (panelAxes).
func (p csvPlot) leastPanelWidth() int {
	if p.timeAxis() || p.lying() {
		// Names up the side need no width; numbers along it are as few
		// as it has room for (splitOption).
		return minPanelWidth
	}
	most := 0
	for _, label := range p.t.labels(p.xi) {
		most = max(most, utf8.RuneCountInString(label.(string)))
	}
	char := 7
	if p.slide {
		char = 7 * 4 / 3
	}
	return max(minPanelWidth, len(p.t.rows)*(most*char+16))
}

// acrossHint is how a stack too tall for its canvas is had side by side
// instead: csv's -w and -h, a canvas of a slide's shape, or of the one
// given, wide enough for the panels and their labels.
func (p csvPlot) acrossHint() string {
	_, height := p.box()
	given := height > 0
	if !given {
		height = 450
	}
	count := p.panelCount()
	cols := map[bool]int{true: 2, false: count}[count == 4]
	room, right := p.splitLeft()-16, p.rightEdge()
	least := 16 + room + cols*p.leastPanelWidth() + (cols-1)*p.panelInner(room, right) + right
	width := (max(800, least, height*4/3) + 49) / 50 * 50
	switch {
	case width > 1600:
		// Names along x too wide for panels side by side on any screen.
		return ""
	case given:
		return fmt.Sprintf("; or side by side: -w %d -h %d", width, height)
	case width == 800:
		return "; or side by side: csv -w 800 -h 450, or --slide"
	}
	return fmt.Sprintf("; or side by side: csv -w %d -h 450", width)
}

// scale is the one y scale --same-scale gives every panel of the
// columns ys: from 0, or from a round number at or under the least of
// their numbers when one is under 0, to a round number at or past the
// largest.
func (t *csvTable) scale(ys []int) (low, high float64) {
	for _, i := range ys {
		for _, row := range t.rows {
			if v, gap, _ := t.cell(i, row[i]); !gap {
				low, high = min(low, v), max(high, v)
			}
		}
	}
	if high == 0 && low == 0 {
		return 0, 1
	}
	return -roundUp(-low), roundUp(high)
}

// roundUp is the first of 1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8 and 10
// times a power of ten that is at or past v, which is 0 or more: where
// an axis ends, with little left empty over its largest number.
func roundUp(v float64) float64 {
	if v <= 0 || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0
	}
	exp := int(math.Floor(math.Log10(v)))
	for _, step := range []float64{1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10} {
		// Written and read back, so that 1.2 times 0.1 is 0.12 and not
		// 0.12000000000000001.
		top, err := strconv.ParseFloat(strconv.FormatFloat(step, 'f', -1, 64)+"e"+strconv.Itoa(exp), 64)
		if err == nil && top >= v {
			return top
		}
	}
	return v
}

// panelAxes is each panel's x axis: all alike, on a time axis from the
// first date to the last, and on one of numbers from and to round ones, but that the bottom ones alone show their
// labels. Side by side, a time axis's labels are fewer, for the room a
// panel's width has. Bars lying along x have it up the side, as their y
// axis (splitOption).
func (p csvPlot) panelAxes(l panels) []any {
	t, xi, count := p.t, p.xi, l.count
	var first, last int64
	if p.timeAxis() {
		f, l := span(t.stamps(xi))
		first, last = f.UnixMilli(), l.UnixMilli()
	}
	var low, high float64
	if p.valueX() {
		low, high = p.numbersSpan()
	}
	labels := t.labels(xi)
	if p.namesUpSide() {
		// Cut as one chart's are, and as splitLeft measures them.
		cut, _ := p.sideNames(p.t.xNames(xi), 12*p.textScale())
		labels = compact(anys(cut))
	}
	var xs []any
	for n := range count {
		x := obj{{"type", "category"}, {"gridIndex", n}}
		switch {
		case p.timeAxis():
			x = p.panelTime(n, l, first, last)
		case p.valueX():
			x = p.panelNumbers(n, l, low, high)
		case p.kind == "line":
			x = append(x, kv{"boundaryGap", false})
		}
		if !p.timeAxis() && !p.valueX() {
			degrees, _ := p.nameTurn(nil)
			if l.cols > 1 {
				degrees, _ = p.panelTurn(l)
			}
			x = turned(x, degrees)
			if l.cols == 1 {
				x = p.levelNames(x)
			}
		}
		hidden := n+l.cols < count
		if p.lying() {
			x, hidden = p.upTheSide(x, n), n%l.cols != 0
		}
		if hidden {
			// In place of a time axis's template: a key once.
			x = append(x.without("axisLabel"), kv{"axisLabel", obj{{"show", false}}})
		}
		if !p.timeAxis() && !p.valueX() {
			x = append(x, kv{"data", labels})
		}
		xs = append(xs, x)
	}
	return xs
}

// panelTime is panel n's time axis, of panels laid out as l: from the
// first date to the last, so a gap at one end of a series does not shift
// it against the rest.
func (p csvPlot) panelTime(n int, l panels, first, last int64) obj {
	x := p.t.timeAxis(p.xi, kv{"gridIndex", n}, kv{"min", first}, kv{"max", last})
	if labels, _ := keyOf(objOf(keyOf(x, "axisLabel")), "formatter").(string); labels != p.labelsAs(labels) {
		x = setKey(x, "axisLabel", setKey(objOf(keyOf(x, "axisLabel")), "formatter", p.labelsAs(labels)))
	}
	switch {
	case p.lying():
		// Up the side of a short panel, a year's months ran into each
		// other: those crowded are left out.
		x = setKey(x, "axisLabel", setKey(objOf(keyOf(x, "axisLabel")), "hideOverlap", true))
	case l.cols > 1:
		// Eleven months in 170 pixels crowded: about one label for every
		// 45, and where the server's ticks are still closer (six months of
		// bars kept a tick each), every other label.
		x = append(x, kv{"splitNumber", max(2, l.wide/45)})
		// Its ends labelled as well (t425): sixteen years in two ticks
		// were labelled 2010 and 2018, the last year unsaid.
		label := setKey(objOf(keyOf(x, "axisLabel")), "hideOverlap", true)
		x = setKey(x, "axisLabel", setKey(setKey(label, "showMinLabel", true), "showMaxLabel", true))
	}
	return x
}

// upTheSide is panel n's axis of names or dates x up its side, where its
// bars lie along x: the first row at the top as the file reads, and the
// panel's name over it from its line (t166), as a value axis has it where
// bars stand. Its line at the plot's left, not at 0: with numbers under
// 0 the name stood over the middle of its panel, away from the names.
func (p csvPlot) upTheSide(x obj, n int) obj {
	x = append(x, kv{"inverse", true}, kv{"axisLine", obj{{"onZero", false}}},
		kv{"name", p.panelName(n)}, kv{"nameLocation", "start"}, kv{"nameTextStyle", obj{{"align", "left"}}})
	if p.nameRaised() > 0 {
		// The server's 15, and a line more; --slide's a third more
		// (slideAxis).
		x = append(x, kv{"nameGap", 29})
	}
	return x
}

// panels is --split's layout of count panels, in cols columns: room
// above each for its axis's name, and below the last for the x labels
// and the mark drawn there without an account. It is laid out for
// height, and side by side for width, at which the panels are equal; at
// own or taller each has room. The edges between panels are shares of
// height, so drawn at another the first panel's top keeps its pixels
// while its bottom moves: a stack is laid out for -h's height where one
// is given (t389), its gaps scaled with it.
type panels struct {
	count, top, bottom, gap, panel, height int
	// need is the least height a stack has room at: own is it rounded up
	// to a fifty, the height a file carries where -h gives none, and a
	// -h between the two is no crowding (t246); ownGap is gap at own.
	need, own, ownGap int
	// cols is how many panels are side by side, 1 for a stack; wide is
	// each one's width, room the first one's y labels' before it, right
	// the room after the last, and inner the room from one plot's end to
	// the next one's start, in a canvas width wide.
	cols, wide, room, right, inner, width int
	// compact is whether the panels are small multiples: one y scale,
	// its numbers on the left ones alone; carried whether height is the
	// layout's own, which the file carries, and not -h's; lying whether
	// their bars lie along x, the one scale x's and its numbers under the
	// bottom ones.
	compact, carried, lying bool
}

// minPanelWidth is the narrowest panel laid side by side: under it, a
// stack.
const minPanelWidth = 100

// layPanels lays out count panels one above the next, top pixels of room
// over the first for a title or a legend, and bottom under the last for
// its names and the mark, gap between each at the stack's own height and
// each at least tall.
func layPanels(count, top, bottom, gap, tall int) panels {
	l := panels{count: count, top: top, bottom: bottom, gap: gap, ownGap: gap, panel: tall, cols: 1}
	l.need = max(400, l.top+l.bottom+(count-1)*l.gap+count*l.panel)
	l.own = (l.need + 49) / 50 * 50
	return l.in(l.own)
}

// stackGap is the room between panels one above the next, for the name
// over each, at the stack's own height.
const stackGap = 48

// in is the stack l laid out in a canvas height high: its margins as
// they are, its gaps the share of it they are at its own height, and the
// panels sharing the rest equally. Under its need they crowd; at 150
// high, gaps kept whole left three panels none (t389).
func (l panels) in(height int) panels {
	l.height = height
	l.gap = (l.ownGap*height + l.own/2) / l.own
	l.panel = (height - l.top - l.bottom - (l.count-1)*l.gap) / l.count
	return l
}

// layAcross lays out count panels side by side in a canvas width by
// height, the first plot beginning room pixels past the canvas's edge,
// 16, for its y labels, each ending right pixels before the next one's
// panel, or the canvas's edge, for a line's last label (--labels), and
// the next beginning inner pixels past the last one's end: in a row of
// three or fewer, and four two by two, gap between the rows.
func layAcross(count, top, width, height, room, right, inner, gap int) panels {
	l := panels{count: count, top: top, bottom: 44, gap: gap, height: height, cols: count, width: width, room: room, right: right, inner: inner}
	if count == 4 {
		l.cols = 2
	}
	rows := (count + l.cols - 1) / l.cols
	l.panel = (height - l.top - l.bottom - (rows-1)*l.gap) / rows
	l.wide = (width - 16 - room - right - (l.cols-1)*inner) / l.cols
	return l
}

// grid is panel n's grid, its plot's left edge at left and its right
// at right from the canvas's, as the first and the last have them: the
// outer edges in pixels, and those between as shares of the canvas.
func (l panels) grid(n, left, right int) obj {
	col, row := n%l.cols, n/l.cols
	rows := (l.count + l.cols - 1) / l.cols
	g := obj{{"left", left}, {"right", right}}
	if l.cols > 1 {
		from := 16 + l.room + col*(l.wide+l.inner)
		g = obj{{"left", l.edge(from, false, l.width)}, {"right", l.edge(l.width-from-l.wide, false, l.width)}}
		if col == 0 {
			g[0].v = left
		}
		if col == l.cols-1 {
			g[1].v = right
		}
	}
	upper := l.top + row*(l.panel+l.gap)
	g = append(g, kv{"top", l.edge(upper, row == 0, l.height)})
	if row == rows-1 {
		// What the panels' rounding leaves over is theirs, not the
		// margin's.
		return append(g, kv{"bottom", l.bottom})
	}
	return append(g, kv{"bottom", l.edge(l.height-upper-l.panel, false, l.height)})
}

// edge is px, an edge's place: as it is at the canvas's edge, outer, and
// else as a share of of, to a tenth of a percent.
func (l panels) edge(px int, outer bool, of int) any {
	if outer {
		return px
	}
	return strconv.FormatFloat(math.Round(float64(px)*1000/float64(of))/10, 'f', -1, 64) + "%"
}

// seriesData is column i's cells as a series' data: a number or null
// each, or on a time axis a [milliseconds, number] pair each.
func (t *csvTable) seriesData(xi, i int, timeAxis bool) compact {
	var data compact
	for _, row := range t.rows {
		if timeAxis {
			ms, _ := t.when(row[xi])
			data = append(data, compact{ms, t.value(i, row[i])})
		} else {
			data = append(data, t.value(i, row[i]))
		}
	}
	return data
}

func (p csvPlot) scatterOption() (obj, []string) {
	t, xi, ys := p.t, p.xi, p.ys
	// The axis is named at its end, as the server does not read
	// nameLocation, so the grid leaves room on the right for the name.
	o := p.frame(p.names(), p.title, 24+len(t.header[xi])*8)
	xUnit, _ := t.axisUnit(xi)
	yUnit, _ := t.axisUnit(ys...)
	if t.yearsAlone(xi) {
		// As the file has them, 2026: with the axis's own mark, 2,026.
		xUnit = "{value:d}"
	}
	o = append(o,
		kv{"xAxis", t.withUnit(obj{{"type", "value"}, {"scale", true}, {"name", t.header[xi]}}, xUnit)},
		kv{"yAxis", t.withUnit(obj{{"type", "value"}, {"scale", true}}, yUnit)})
	var series []any
	skipped := 0
	for _, i := range ys {
		var data []any
		for _, row := range t.rows {
			x, y := t.value(xi, row[xi]), t.value(i, row[i])
			if x == nil || y == nil {
				skipped++
				continue
			}
			data = append(data, []any{x, y})
		}
		series = append(series, obj{{"name", t.header[i]}, {"type", "scatter"}, {"symbolSize", 10},
			{"itemStyle", obj{{"opacity", 0.8}}}, {"data", data}})
	}
	var notes []string
	if skipped > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%d %s left out for a gap in x or y", skipped, plural(skipped, "point", "points"))))
	}
	return append(o, kv{"series", series}), notes
}

func (p csvPlot) pieOption() (obj, []string, *report.Report) {
	t, yi, title := p.t, p.ys[0], p.title
	unit, _ := t.axisUnit(yi)
	places, whole := p.labelPlaces(yi)
	var data []any
	// rows is the row of each slice, for --highlight's names along x.
	var rows []int
	names := p.xNames()
	for r, row := range t.rows {
		v := t.value(yi, row[yi])
		if v == nil {
			continue
		}
		if v.(float64) < 0 {
			return nil, nil, invalidCSV(fmt.Sprintf("%s, line %d: %s is %v, and a slice cannot be less than nothing", t.shown, t.lines[r], t.header[yi], v),
				"for amounts above and below zero, --type bar")
		}
		name := names[r]
		slice := obj{{"name", name}, {"value", v}}
		if p.labels {
			// Its number beside its share, written whole: {c} would
			// print 48200.
			slice = append(slice, kv{"label", obj{{"formatter", name + "  " + p.written(yi, v.(float64), places, whole, unit) + "  {d}%"}}})
		}
		data, rows = append(data, slice), append(rows, r)
	}
	pie := obj{{"name", t.header[yi]}, {"type", "pie"}}
	if p.lit != nil {
		// The slices picked out in the series' colour, the theme's
		// first, as a bar picked out is, and the rest faded.
		pie = append(pie, kv{"colorBy", "series"})
		for k := range data {
			if !p.lit.rows[rows[k]] {
				data[k] = append(data[k].(obj), kv{"itemStyle", obj{{"color", fadedColour}}})
			}
		}
	}
	var o obj
	center := []any{"50%", "50%"}
	if title != "" {
		o = append(o, kv{"title", obj{{"text", title}, {"left", 16}, {"top", 12}}})
		center = []any{"50%", "55%"}
	}
	o = append(o, kv{"series", []any{append(pie,
		kv{"radius", []any{"38%", "62%"}}, kv{"center", center},
		kv{"itemStyle", obj{{"borderRadius", 4}}}, kv{"label", obj{{"formatter", "{b}  {d}%"}}},
		kv{"labelLine", obj{{"length", 10}, {"length2", 8}}}, kv{"data", data},
	)}})
	var notes []string
	if len(data) > 5 {
		notes = append(notes, fmt.Sprintf("%d slices: past five, a pie is hard to read; --type bar compares them, or --top 4 adds the smallest into Other", len(data)))
	}
	return o, notes, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func anys(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// compact is a series' data or an axis's labels, written with no space
// after each comma, so a year of days stays a line of the file and not a
// screen of it.
type compact []any

// freeOption is the largest option the server draws without an account,
// as the guide's Limits say: 64 KB, which was 16 until 2026-12-11 (its
// capabilities' optionBytes for no account, 65,536). The server measures
// the option's own bytes as they are sent, its spaces too, and render,
// validate and url send it compact; the request around it has 4 KB of
// room of its own.
const freeOption = 64 << 10

// sentSize is the size of an option as render sends it, compact: what the
// server holds to freeOption.
func sentSize(text string) int { return len(api.Compact([]byte(text))) }

// obj is a JSON object whose keys keep the order they were written in, so
// an option reads as the examples do: colours, title, legend, grid, axes,
// series.
type obj []kv

type kv struct {
	k string
	v any
}

// without is o less its key k.
func (o obj) without(k string) obj {
	return slices.DeleteFunc(slices.Clone(o), func(e kv) bool { return e.k == k })
}

// format writes an option as the examples are written: a key a line, each
// series on its own line, and nothing else broken.
func format(o obj) string {
	var b strings.Builder
	b.WriteString("{\n")
	for i, f := range o {
		b.WriteString("  ")
		writeJSON(&b, f.k)
		b.WriteString(": ")
		// A panel's grid and axes, as each series, take a line each.
		if series, ok := f.v.([]any); ok && f.k != "color" {
			b.WriteString("[\n")
			for j, s := range series {
				b.WriteString("    ")
				writeJSON(&b, s)
				if j < len(series)-1 {
					b.WriteString(",")
				}
				b.WriteString("\n")
			}
			b.WriteString("  ]")
		} else {
			writeJSON(&b, f.v)
		}
		if i < len(o)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// writeJSON writes v on one line, with the spacing the examples use.
func writeJSON(b *strings.Builder, v any) {
	switch v := v.(type) {
	case obj:
		b.WriteString("{")
		for i, f := range v {
			if i > 0 {
				b.WriteString(", ")
			}
			writeJSON(b, f.k)
			b.WriteString(": ")
			writeJSON(b, f.v)
		}
		b.WriteString("}")
	case compact:
		writeList(b, v, ",")
	case []any:
		writeList(b, v, ", ")
	case string:
		var s bytes.Buffer
		enc := json.NewEncoder(&s)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
		b.WriteString(strings.TrimSuffix(s.String(), "\n"))
	case float64:
		b.WriteString(formatNumber(v))
	case int:
		b.WriteString(strconv.Itoa(v))
	case int64:
		b.WriteString(strconv.FormatInt(v, 10))
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case json.Number:
		// A number of --over's file, as it wrote it.
		b.WriteString(string(v))
	case nil:
		b.WriteString("null")
	default:
		panic(fmt.Sprintf("csv: no JSON for %T", v))
	}
}

// writeList writes a list on one line, sep between its items: ", " as
// the examples space one, "," for compact.
func writeList(b *strings.Builder, items []any, sep string) {
	b.WriteString("[")
	for i, x := range items {
		if i > 0 {
			b.WriteString(sep)
		}
		writeJSON(b, x)
	}
	b.WriteString("]")
}

// dateShaped is a cell written as a day is, whether or not it is one:
// 2026-13-12 as 2026-12-13, 31.02.2026 as 28.02.2026. Not a month alone,
// 2026-27, which is a fiscal year as often as a month.
var dateShaped = regexp.MustCompile(`^\d{4}-\d{1,2}-\d{1,2}([T ]\d{1,2}:\d{2}(:\d{2}(\.\d+)?)?( ?(Z|UTC|GMT|[+-]\d{2}(:?\d{2})?( UTC)?))?)?$|^\d{1,2}\.\d{1,2}\.[12]\d{3}( \d{1,2}:\d{2}(:\d{2})?)?$`)

// badDates is each cell of column i written as a date that is none
// (2026-13-12, 2026-02-30), where the column holds a date: nil where it
// holds none, a column of labels.
func (t *csvTable) badDates(i int) []badCell {
	var cells []badCell
	dated := false
	for r, row := range t.rows {
		s := strings.TrimSpace(row[i])
		if _, ok := t.when(s); ok {
			dated = true
		} else if dateShaped.MatchString(s) {
			cells = append(cells, badCell{t.lines[r], s})
		}
	}
	if !dated {
		return nil
	}
	return cells
}

// datesOnly refuses an x column of dates with one that is none: one typo,
// 2026-13-12, made x labels, and a line along 90 nights bars of them,
// exit 0 and unsaid (t312), where a cell of y that is not a number is
// refused by its line.
func (t *csvTable) datesOnly(xi int) *report.Report {
	cells := t.badDates(xi)
	if len(cells) == 0 {
		return nil
	}
	hint := "a date is written 2026-12-13 or 13.12.2026, its month 01 to 12 and its day one the month has"
	if len(cells) == 1 {
		return invalidCSV(fmt.Sprintf("%s, line %d: %s is %q, which is no date, among dates", t.shown, cells[0].line, t.header[xi], cells[0].text), hint)
	}
	return invalidCSV(fmt.Sprintf("%s: %s holds %d cells written as dates that are none, %s", t.shown, t.header[xi], len(cells), badCellList(cells)), hint)
}

// xRead is the x column as --x names it, or the first: its rows below the
// data left out (footer), and refused where its dates hold one that is
// none (datesOnly).
func (t *csvTable) xRead(x string) (int, *report.Report) {
	xi, bad := t.xColumn(x)
	if bad == nil {
		bad = t.footer(xi)
	}
	if bad == nil {
		bad = t.datesOnly(xi)
	}
	return xi, bad
}
