# Changelog

What changed in each release, for someone deciding whether to take it.
The release workflow publishes a version's section as that release's
notes, and will not publish a version without one (RELEASING.md).

## [Unreleased]

## [0.4.13] - 2026-12-24

### Fixed

- `chartshot csv` draws a long file in time that grows with its rows: a
  file of a time a row took four times as long at twice the rows, six
  seconds for 60,000. `--type heatmap`, `--by`, `--count`, `--columns`
  and `--mark` over many names are quicker the same way.
- Every command exits 2 (`unwritable_output`) where stdout cannot be
  written, `--json` too, and says why on stderr: on a full disk
  `chartshot csv sales.csv > chart.json` wrote 0 bytes and exited 0.
- `chartshot csv` reads a file of semicolons or tabs whose header has a
  comma in its words (`Monat;Umsatz, Mio. EUR` over `Jan;1,50`): it was
  divided at the commas, and drew 50 for 1.5 with nothing said. A
  delimiter inside a quoted cell is not counted as one.
- `chartshot csv` reads a header with a comma at its end, or over rows
  that each have one: it was left out as a title, and the first row's
  numbers named the columns. A header a name short of its rows, as R's
  `write.table` writes one, or a name over, is refused with both widths.
- `chartshot csv` reads dates with slashes, and times with their zone for
  `--tz own`, in a table with a total or a source line under it: that one
  row left them labels in the file's order, and a broker's export, newest
  first, drew a share that rose as falling.
- `chartshot csv` keeps every row of a long table's series named Total:
  its last row, or all of them where the file is sorted by name, was
  left out as the table's total, and the rest said not to add up.
- `chartshot csv` says where a file's first row, taken for the names of
  its columns, reads as a row of data (`2026-01-01,5` over dates and
  numbers): the row was not drawn, and nothing said so.
- `chartshot csv` draws a file written newest first as it does its
  reverse: `--low` and `--high`, `--low-high`, `--spread` and `--points`
  lost their bands and dots, and `--since 11/26/2026 --rolling 3` drew
  the two days before it. `--count` puts 1,5 before 10,5, as `--sum` did.
- `chartshot csv --top` reads the bars it keeps as it does Other:
  `--scale` and `--rebase` left them as the file has them, and a file
  with decimal commas drew 5,125 as 5125 beside an Other of 7.5.
- `chartshot csv --by --mean` (and `--median`) reads every number as it
  wrote it: `--scale` multiplied each mean twice and a name on one row
  once, and in a file with decimal commas 5,125 and 4,873 averaged to
  4999. A replicate with nothing in it is left out of its mean and said;
  after a number, it left a gap. `--share`'s percents are not scaled.
- `chartshot csv --rebase 100` starts each series at 100 where it is
  drawn from: after `--since`, `--by`, `--every` and `--ratio`, where it
  started from the file's first row, one factor for every ticker of a
  long table. A `--limit` column takes its series' factor, a candle its
  close's, and a band or whisker is multiplied with its line; each had a
  factor of its own. `--top` into Other, and types with no first along
  x (`sankey`, `treemap`, `parallel`, `roc`), are refused.
- `chartshot csv --drawdown` draws nothing while the highest so far is 0
  or less, and says where, as `--change` does: a loss that deepened from
  5 to 20 was drawn as a rise of 300%. `--rebase` leaves a column that
  starts under 0 as it is, as one that starts at 0.
- `chartshot csv` refuses `--low-high`, `--spread`, `--points`, and
  `--low` with `--high`, beside `--ratio`, `--change`, `--drawdown` or
  `--rolling`: the file's own numbers were drawn about a percent, or
  nothing was and stderr described a band.
- `chartshot csv` breaks a band where its line breaks for missing rows:
  one day missing took the whole band of `--low-high`, `--spread` or
  `--low` and `--high` away, and stderr described it all the same.
- `chartshot csv --rolling ema:N --since` draws the points the whole file
  does: an exponential mean weighs every row before it, and took in the
  N-1 before the window alone, 349.2 where the file's is 343.
- `chartshot csv --join` counts the joined file's number once for each x
  where `--sum`, `--mean` or `--every` puts rows into one: a budget of
  100 beside two orders was summed as 200, and `--ratio amount/budget`
  halved.
- `chartshot csv --join` puts months, quarters and times of day in their
  order, as it does dates: Dec 2025 of the second file was drawn after
  Mar 2026 of the first.
- `chartshot csv --every` keeps a period whole whose missing days are a
  weekend's, in a file of weekdays: a February from Monday the 2nd and a
  May to Friday the 29th were left out as part months. A week that ends
  on a clock change is whole too, a day whose midnight the clock passes
  over is that day and not the one before, and the day Samoa never had,
  30 December 2011, no longer runs `--count` without end, taking memory
  until it is stopped. A count's part periods no longer advise `--mean`,
  which `--count` refuses.
- `chartshot csv` judges a percent, a change, a fall or a mean against
  `--target` or `--limit` as it is and not as it is rounded: 99.8996% met
  a target of 99.9 as 99.9%. One that near its target is written with the
  places that tell the two apart. A ratio under a millionth of a percent
  is no longer 0.
- `chartshot csv --limit` ends a stretch where rows are missing: one
  reading past the limit before two hours of no rows was marked in red
  for the two hours. A time written on two rows no longer hides the rows
  missing after it.
- `chartshot csv --labels` writes on a miss the number that misses:
  a day of 1 and 12, against `--limit 8` with `--low-high`, was labelled
  6.5 (+4), its mean, and is 12 (+4). A 1 under `--limit 2.5,8` is 1.5
  under, and said 2.
- `chartshot csv` puts a stretch past `--limit` and a comment of
  `--mark-from` at their own rows where a name along x is on many: a
  peak in the sixth week of Mon to Sun was marked in the first, and the
  comments of two Tuesdays were one mark. Along numbers written 1,900 the
  band is drawn, and `--mark` under `--labels all` is as wide as its
  point's place, where it was nothing. `thin` moves such a mark with its
  row.
- `chartshot csv --max` and `--min` say what they cut off however it is
  drawn: a day's highest under `--low-high` or `--points`, an interval's
  end, the numbers behind `--rolling`, and the line of `--target` or
  `--limit`, which was left off the chart unsaid. `--log y` refuses a
  limit of 0 or under, and its axis reaches a limit past the numbers.
- `chartshot csv --type waterfall` draws a row that is where the steps
  before it end as a total wherever it is, and says so: a profit and loss
  table's gross profit of 60 was a step up, and a net income of 40 ended
  at an added Total of 140. A step of as much is written `+60`. Amounts
  that add up to 0 are no longer refused as below it.
- `chartshot csv --type treemap` reads `du`'s row for `/` as the whole,
  where it was a box beside `/usr` and doubled every size, and `du -m`'s
  rows as totals though sizes rounded up to a megabyte add up to a
  little more than them: 251 MB of `/usr/share` was drawn as 954.
- `chartshot csv --type roc` and `pr` find the labels as the column of
  two values: with `--positive 1` an id column with a 1 in it was taken
  for them, and the model's AUC was another number. Where two columns
  could be, they ask for `-x`. A column that numbers the rows is no
  longer drawn as a score.
- `chartshot csv --over` with last month's file draws this month's chart:
  the dates the axis is named for, the ends of an axis and a color
  scale, whiskers, a calendar's days, the red entry of a legend, and the
  description of a curve, a forest plot or a dependency matrix were last
  month's, and a ROC curve was drawn beside the new one. `--limit`,
  `--target`, `--mark`, `--max` and `--min` given in the call win over
  the file's. What was typed into the file by hand is kept.
- `chartshot csv --print` reads each point by its own axes: a
  candlestick prints its open, high, low and close at its date, bars
  along x their dates and numbers the right way round, `--points` its
  rows and `--low-high` its lows and highs by name, and a waterfall no
  column for the bars its steps stand on. Times have their seconds, the
  least and largest are the cells as written (0.0000004 was 0), and a
  sum past the largest number is left out, where `--json` failed.
- `chartshot csv` refuses a flag its `--type` has nothing for, naming it
  and what the type draws, where these were taken and ignored:
  `--change`, `--drawdown` and `--unit` with a curve, a parallel chart or
  a dependency matrix, `--order`, `--same-scale` and `--across` with a
  sankey, `--by` with a number tile, `--scale`, `--same-scale` and
  `--across` with a Likert chart, `-n` along dates or numbers, and `--by`
  of the only column of numbers.
- `chartshot csv` takes little memory for a small file, where four kinds
  took gigabytes: `--type heatmap` over ids of 19 digits, `--count
  --every hour` with a null date (`0001-01-01`) among this year's,
  `--count --by` or `--by` a column of thousands of names, and JSON
  objects that share few of their keys. A count over more than 200,000
  periods is refused, naming the date far from the rest and the
  `--since` or `--until` that leaves it out, and so is a table of more
  than 4 million cells the file does not hold.
- `chartshot thin`, and an image `csv` draws of a long file, cut the
  lines of one stack over time to the same rows. Each was cut to its own,
  and the server stacks them by row, so points of different hours stood
  on one another: a stack's top, or the edge of a `--low-high` band, was
  a sum the file never had. The rows kept are the stack's highest and
  lowest as drawn, on a category axis too.
- `chartshot panels` keeps a transform on its own file's data: a dataset
  with a `transform` and no `fromDatasetIndex` is made from its file's
  first dataset, and from the second file on it was made from the first
  file's, whose numbers the panel drew.
- `chartshot panels` names each file whose theme, background, locale or
  time zone the figure is not drawn in, also where the file carries none:
  one made with `--tz America/New_York` beside one in UTC set the
  second's axis to New York's clock, midnight at 19:00 the day before,
  and nothing said so. A file with no axis of time gives the figure no
  zone where another has one, and `--theme` or `--bg` in the call is
  every panel's, with nothing to say.
- `chartshot render --changed` draws what it skipped and should not have:
  an image whose `--grey`, `--frames`, `--comment`, `--dpi`, `--accept`
  or width in millimetres is new, or whose grey or frames image is gone;
  under `--strict`, one drawn with warnings before, where a build's gate
  passed the next time; and one drawn otherwise in between, under
  `--theme dark` or by `csv -o`, which was taken for its own. A record
  that cannot be read, a merge's conflict in it, is said, and its images
  are drawn. `--accept` no longer says it met no warning where an image
  was not drawn again.
- `chartshot csv --mark` marks any day of the last period drawn: 15 March
  of a chart by month to March (`--every month`, or a file of months) was
  refused as not among its dates, and a band to that day was cut to the
  1st. The axis runs on to the mark. Two marks on one date under
  `--split` are one line with the words of both: at a gap in one panel
  only the first was drawn, and elsewhere they were over each other.
- `chartshot thin`, and `csv -o FILE.png` past 64 KB, keep a row that a
  mark or a band stands at, and draw no line across a break. A mark at a
  name that was cut was not drawn, and only the first gap in a run was
  kept, so a line was joined across the next. A point left alone between
  two gaps, of which nothing is drawn, is kept with the one beside it.
  Where several lines share rows and break at many different ones, as
  many breaks as fit in twice `-n` are kept and stderr counts the rest.
- `chartshot csv` reads dates with the year first and slashes
  (2026/10/25), and times with their zone as databases write them
  (2026-10-25 00:00:00 UTC, +00:00, +0000), on a time axis; each was
  labels, and nothing said so. Where most of the column along x is dates,
  a note names the cell that kept them labels (`TBD`, a blank, a second
  way of writing them) or the form csv does not read (10/25/26,
  5 Jan 2026), and so do `--every`, `--since` and `--type calendar`
  where they refuse one. Names that only begin as a month does
  (Marketing, Decor, Mayoral) are bars, not a line.
- `chartshot csv --type scatter` takes a column of numbers from 1000 to
  2999 along x: square feet of 1200 to 2400 were refused as dates, years
  alone, and no option said they were numbers. The axis and the
  description write them as the file does, 2026 and not 2,026.
- `chartshot csv` numbers the columns after the first of one name, v and
  v.2, on the chart, to `-y` and in a note: they were two series of one
  name, `-y v` took the first and said nothing of the second, and
  `--low-high` drew the second's band about both. `--name` is refused
  where it gives two series one name, and v_a and "v a" are kept as they
  are written. `--top` adds what it folds to the file's own Other, which
  stood beside a second bar called Other.
- `chartshot csv` names the file's own line for a cell of a JSON or
  Markdown table, or of columns divided by spaces: it was the line of the
  rows written out as a CSV, 3 for line 8 of indented JSON. A Markdown
  rule of single dashes is one, `\|` is a pipe in its cell, a file whose
  lines end with a carriage return alone is read, and of JSON with
  several lists the first of two columns or more is the table. A name of
  megabytes, a file with no line ends, is said by its start.
- `chartshot csv` refuses a number it works out past the largest there
  is, naming its row: `--scale` and `--rebase` over numbers near 1e308
  wrote `+Inf` in the option, which is then no JSON, and a number tile
  and a sankey's label read `+,Inf`. It refuses a `-w` or `-h` the server
  would (16 to 8192 pixels): `-w 0` was written into the file, and
  `-w 1e300in` as 9223372036854775807.
- `chartshot csv`'s notes hold for the chart drawn: a total under the
  rows is checked against the file's rows, not those `--since`,
  `--until` or `--missing` left; rows a minute, five minutes or two days
  apart are evenly apart to `--rolling`; the `--missing` window given for
  a stuck sensor starts at its earlier end in a log newest first; "2 of 3
  are over the limit" counts rows with a number; `--change` drawn as a
  line has no bars; 60 names with a row missing, or ten changes of a
  clock, are a note or three; and 300 ranges are told the height they
  need. `--min` over 0 is taken where numbers are drawn as points against
  a target, and a line `--highlight` lights has its band in its colour.
- `chartshot csv`'s alternative text counts what is drawn: slices, bars,
  points and candles with a number, the 24 rows of a day's hours, the
  rows of a survey by team, and a forest plot's intervals where a row has
  none. A chart of `--change` runs from the first month with a change,
  series it names are not counted again as "2 more series", and "3 more
  and 2 more" of names is 5 more.
- `chartshot csv --footnote` has its room under a treemap, whose boxes
  hid it, under parallel axes, a long one under a pie, and under candles
  with a volume panel, which was pushed up into the prices; and under
  any chart that `--over` lays a file on written without one. Parallel
  axes and candles over their volume stand clear of a `--subtitle`.
- `csv` does not go through a long table again for each of its rows or
  names: a dependency matrix of 4,000 names took 48 seconds and takes
  0.03, a sankey of 8,000 flows 4.4 and 0.13, and `--rolling 1440` over
  40,000 rows 4.3 and under one. `--limit` on a line of names, `--low-high` under
  a limit, a treemap of one flat directory or of a very deep path, and
  the note that numbers want `--ranges` were the same.
- A JSON object of many keys is read, and laid over or under another, in
  time that grows as its keys do: 40,000 keys took 7 to 20 seconds with
  `--set`, `--over`, `--style`, or as a body's file with no flag at all,
  and take under 0.3. A body's file that is only sent on is not taken
  apart. And `csv` refuses a file of brackets millions deep, which ran it
  out of stack.
- `render --html` and `csv --html` write each image's text from the option
  that was sent, not from the file it was read from: `--set
  title.text=New` wrote an alt of the old title, and a CSV's image had
  none of `--title`'s. A description csv wrote is led by the title
  `--set` gives. An image's name is written as a URL: with a space in
  it, readers in the dark theme were shown the light image, and a `#` or
  a `?` broke any image.
- `render --grey` refuses two inputs of which one's image in greys would
  be written over the other's image, `a.json` and `a-grey.json`, as it
  refuses two drawn to one file; it lost one of them and exited 0.
- What a file that is the server's body says of its drawing is checked as
  the flag that says it is: `url` and `render --dark` of one whose theme
  is dark made two dark images, and `url --markdown` of one whose format
  is `txt` an image of a text. `--cols`, `--rows` and `--ascii` are taken
  by `url` and `validate` where the file's format is text.
- A command or an option chartshot suggests is one a shell reads as it is
  meant: the `chmod` that mends a credentials file others can read, whose
  path on macOS always has a space, `chartshot thin 'my file.json'`,
  `--missing 'Sensor 1=...'`, `-y 'free users'`, and a key's path in
  `capabilities --keys`, which a file could write to be a command of its
  own. On Windows `icacls` is given the account's SID, which it looks up.
- A `CHARTSHOT_URL` that is refused is named without the user, password
  and query in it, whatever is wrong with it: a CI log kept the password.
  One that ends in a bare `?` is refused, since its links had two, and so
  is one that names a port and no host.
- The tables on stdout (`capabilities`, `examples`, `validate` of several,
  `csv --columns` and `--print`) write out a control character in a
  header, a file's name or the server's words, as stderr does; and a
  header of two lines is on one there.
- `url` of a diagram, with no key and the day's or the minute's drawings
  spent, asks as often as `--no-retry` or its three tries say, where it
  asked and waited twice over.
- `--set 'series[2].color=red'` is refused where 2 is one series' place
  and another's name, each said with how to name it (`series.2` is always
  the place), where it coloured the one numbered 2; and `series[2024]` is
  the series of that name where there are not so many. A name in brackets
  may hold an `=` or brackets of its own.
- `mcp`: the calls of a batch (a session of 2025-03-26) are each answered
  within `--within` of when the batch came, where each had the whole time
  again; a call the client cancels is logged as interrupted and not as a
  server out of reach; arguments that are no object are refused in plain
  words; and a whole number may be `960.0`, as JSON Schema has it, in a
  body's file too.
- Small faults, each with what it does now: `validate` of files it could
  not read ends "checked 0 of 2", not "drew". A number such as 1e308 is
  written `1e+308` in an option and in `--print`'s table, where it was 309
  digits. A whole number with more digits than a chart holds
  (9007199254740993) is said, with what it is drawn as. `--type likert`
  draws a file of one question. Where `--grey`'s or `--frames`' file
  cannot be written, `--json` still names the image that was, with its
  warnings. `-o` naming a directory is refused before a render is spent,
  and `-o` naming a link writes the file it leads to. `--same-text
  --changed` keeps what it measured, where a page with nothing changed
  still cost a render a diagram. `--dark --narrow --sheet` lists a warning
  both images share once. `url --dark` of a diagram holds the dark link to
  the 8,000 characters too. `--timeout inf` is refused on every machine.
  `thin` says why a line up a category y axis is left as it is.

## [0.4.12] - 2026-12-23

### Added

- `chartshot csv shares.csv --join market.csv` puts a second file's
  columns of numbers beside the first's, their rows matched on x, a
  date's instant, a number or a name: a share against an index, in two
  files of two forms, was merged in a script before `--rebase 100`
  could compare them. Each file is read as it writes its dates and
  numbers, a row either has is a row, and a line runs through a date
  its file has none for. stderr says how many matched and how many
  only one file has; none in common, or two rows for one x in the
  joined file, is refused. A name both files have is each's, named for
  its file, and `-y val_loss` draws them all; `--join` again joins a
  third file. `csv a.csv b.csv` names it.
- `chartshot csv --ratio /signups` draws each column of numbers but x
  (or `-y`'s) as a percent of signups, under its own name: a cohort
  table's weeks as shares of its signups, a grid with `--type heatmap
  --labels`, where each week was a pair of its own named `week_1 /
  signups`. `--ratio /previous` draws each row as a percent of the row
  before along x, the first none: a funnel's steps, each the share that
  came through from the step before, a series a channel with `-x step
  --by channel` (`users/previous` names one column). stderr names the
  least and the most.
- `chartshot csv --split --limit temp_c=2,8` holds that column's panel
  against the limit and draws the rest plain (`COLUMN=NUMBER`, and
  `--target` likewise): a room's temperature in its range, its
  compressor's current in a panel under it. A number alone is drawn in
  every panel, and 2 to 8 marked the current red on half its rows. The
  refusal for a limit over two columns on one plot names the form.
- The guide says how a map shows a region with no figure: grey, by the
  series' `itemStyle.areaColor`, with a `graphic` key that says so. In
  the default fill beside a pale low end, none read as a low figure.
- `chartshot csv --type parallel --highlight 'val_acc >= 0.9'` draws the
  rows past a number on an axis in colour over the rest in grey, the key
  counting each (`>`, `<=` and `<` too): 59 lines on one blue scale hid
  the best runs of a sweep.
- `chartshot csv --every hour` puts a day's log into its hours, 24 bars
  of a row every five minutes: the periods were a day and longer. The
  hours are those of `--tz`'s clock, and where it is set back the hour
  that comes twice is two, as stderr says.
- `chartshot csv` says where a column holds one number far longer than
  any other, a sensor stuck at 4.2 for 180 rows, with its dates and
  lines; and `--missing START/END` reads the rows within two dates as
  gaps, in every column but x or in `COLUMN=START/END`'s alone, where
  a value would blank each true 4.2 too.
- `chartshot render --gif --frames N` also writes `NAME-frames.png`
  beside the GIF: N of its frames, 2 to 12, from the first to the last
  and evenly apart, in rows, made here from the GIF drawn. An animation
  made where only a still shows was seen as its first frame alone, an
  empty chart. stderr says which frames they are.

### Changed

- `chartshot csv --labels` writes a series' numbers as one format,
  `"formatter": "{c:,.1f}"`, where it prints what each bar's own text
  did: a value edited in the JSON keeps its label right, and the data
  are plain numbers. Each bar keeps its own text along dates, in a file
  or a locale that writes 1.234,5, and for a number that rounds from
  halfway.
- `--check-colors` says when it ran and found nothing, on `render`,
  `validate` and a drawing `csv`: "colours checked: no text under 4.5:1,
  no series colours alike and no grid line through a label". A clean
  chart printed nothing, and the option read as one that did nothing. A
  render of several says it once, with how many where not all are clean.
- `chartshot csv --name` names the column a long table's series hold,
  `--name Umsatz=Revenue` where the series are the regions: it was
  refused as naming no series drawn, and nothing renamed the title or
  the axis. Under `--title`, such a chart's y axis says what the series
  hold, which only the title had said.
- `chartshot csv` says on stderr where the JSON it writes is the server's
  body, the chart under `option` with its width, height or locale beside
  it: `-w` alone moved the series from `.series` to `.option.series`,
  and nothing said so.

### Fixed

- `chartshot csv --type bar-horizontal` cuts a name that runs past two
  fifths of the chart, as `--type range` does, and says so: one very long name took the whole width, and no bar was
  drawn. A larger `-w` has room for more of it. `--split`'s panels of lying bars cut theirs the same.

## [0.4.11] - 2026-12-22

### Added

- The guide says how to write a label's number or date to a format
  (`{c:$,.0f}`, `{b:MMM d}`), draw spans from one value to another
  (`"type": "range"`) and draw a chart once for each value of a column
  (`facet`), and which chart suits a plan's tasks or several groups.
- `chartshot csv --type range` draws each row from one column to another:
  two of dates as a plan's bars along a time axis, two of numbers as a
  before and an after, a dot at each and a line between. A table of
  tasks, starts and ends, with no column of numbers, is drawn as a plan
  with no `--type` given: csv had nothing to draw of it. `--labels`
  writes both ends.

## [0.4.10] - 2026-12-21

### Added

- Four more diagram themes, as the server draws them: `neo`, `neo-dark`,
  `redux` and `redux-dark`. `render`'s help and the guide list them, and
  `chartshot mcp`'s tools take them by name.
- An event model (`eventmodeling`) has a name of its own in a page's alt
  text, where it was Diagram.

### Changed

- `chartshot capabilities --keys` says whose the keys are where they are
  not the object's own: `label.rich`'s are those of each object under a
  name you make up, and a series' `data`'s are an item's.
- `chartshot csv` draws more than 100 numbers in order along x, as a
  training's steps, as a line on an axis of numbers where no `--type` is
  given: 2,500 steps were 2,500 bars. `--type bar` draws the bars.
- `--split`'s panels, and a panel for each name of a long table, draw a
  line along numbers on an axis of numbers, as one plot does, and take
  `--log x`. They were along names, most of which had no room.
- The built-in examples follow the server of 2026-12-21: `range`,
  `range-dumbbell`, `range-arrows` and `range-columns` draw spans from
  one value to another, `line-multiples` is one small chart a region from
  a single table, and `eventmodeling-diagram` and `flowchart-grid-diagram`
  join the diagrams. `scatter-dumbbell` is gone, as it is on the server:
  the guide starts two times compared from `range-dumbbell`.
- `chartshot mcp`'s tools say what the server's now do: a formatter takes
  a number's format, `{c:$,.0f}`, text in plain ASCII spells its labels
  in it, and `checkColors` looks for a grid line behind a label too.

### Fixed

- `chartshot csv --mark` at a gap in one line writes its words clear of
  the lines and their numbers, the nearest it can over the gap or under
  it. They were written over whatever ran there, which the server warned
  of (W1202), and exit 4. At the first place or the last they run inward,
  where half of them ran past the plot's edge.
- `chartshot csv --type heatmap --labels` writes each number to as many
  decimals, 4.40% beside 4.92%, and to fewer where the cells are too
  narrow for them: -27.49% ran past its cell's edges at 600 wide. stderr
  says so, with the `-w` that has room.
- `chartshot csv` says a change of the clock (`--tz`) only where it is
  among the rows drawn, not of ones `--since` and `--until` left out;
  leaves out the hint of `--type likert` where `-y` names a column; and
  its help writes the grid of monthly changes with whole column names.
- `chartshot csv` writes a midnight on an axis of times as its day, 8 Dec,
  where the times run over less than three days: it was a lone 8 beside
  04:00 and 08:00, or Dec on the first of a month.
- `--labels all` on lines goes by `--min`, `--max` and `--log y` in
  placing each number clear of the other lines, where it went by the axis
  the server would have chosen.

## [0.4.9] - 2026-12-21

### Added

- `chartshot skill option` has labels and ticks at values you choose
  (`customValues`) and a legend whose entries are drawn as their lines
  are, dashes and marker (`iconAsDrawn`), both new in the server.

### Changed

- `chartshot csv` leaves out the grid lines where every bar, or every
  point of a line, has its number written (`--labels`, and horizontal
  bars of one column): one ran behind a number, which `--check-colors`
  warns of. They stay for a stack, for a target's misses alone, and
  where numbers are so close that some are left out. `--set
  yAxis.splitLine.show=true` draws them.
- `--check-colors`, on `render`, `validate`, `csv` and `panels`, warns of
  a grid line that shows through a label (W1217), as the server now
  does, and the line under its warnings and the help say so.
- The built-in examples follow the server of 2026-12-21: the annotated
  line's two labels stand clear of its band.

### Fixed

- `chartshot csv --txt` prints the names along x. Turned to fit, as in a
  picture, they were left out of the text, all of them. They stay level,
  each printed where the columns have room; where they do not, bars lie
  flat, a name beside each, and with `--type` given stderr says the
  `--cols` that has room.

## [0.4.8] - 2026-12-21

### Added

- `chartshot csv prices.csv -x d:month --by d:year --every month --last
  --change --type heatmap` draws the months' returns as a grid, a row a
  year: `--every` and `--change` are worked out along the dates first,
  January from the December before it, and then laid out by `-x` and
  `--by`'s parts of the date. The two were refused together.
- `chartshot csv --by service --ratio errors/requests` draws the ratio for
  each name of a long table, of the sums under `--every`; and `--limit`
  and `--target` take a number with `--ratio`, and with `--by` and
  `--split`, its line across each panel and the misses in red. The three
  together are a panel for each service's failures against 1%.
- `chartshot csv data.csv -o img.png --dark --html` draws a page's pair in
  the one call, img.png and img-dark.png (on `--dark-bg`), and prints the
  `<picture>` of the two, `--src` where the page finds them, as `render`
  does of an option's file. `chartshot panels` takes them too.
- `chartshot render --gif` (`--apng`, and `validate` and `url` with
  either) says when a timeline has no `autoPlay`, and so plays its first
  step alone, or when a second timeline inside `baseOption` is the one
  read. `chartshot skill option` has the shape of a chart that plays
  through steps, a race.
- `chartshot render *.mmd -d DIR --max-width 760 --same-text` draws every
  diagram at one scale, the one the widest takes to fit, so that a page's
  text is one size: `--max-width` alone scales each by itself, and five
  came out with text of 4.6 to 16 pixels. stderr names the diagram that
  sets the scale, the one to wrap, turn or split. Each is asked for
  twice, once to measure it.

### Changed

- `chartshot csv --sum`, `--mean` and `--median` say how many cells with
  no number they leave out, and under which names, and `--every`'s sums
  how many and from which line: a total with blank rows looked whole.
- `chartshot csv` joins a line whose column has a number every so many
  rows, evenly (a validation loss every hundredth step beside a training
  loss at each), which was drawn as lone dots; one that misses a row it
  should have still breaks there.
- `chartshot csv --every` with `--mean`, `--median` or `--low-high` says
  when the first or the last period is of far fewer rows than the others
  (a log's last hour, drawn as a day), and the `--since` and `--until`
  that leave it out.

### Fixed

- `chartshot render --page` writes a diagram that prints at the size it
  says: a PNG carries the dots to the inch that make it so, `--dpi`'s or
  finer, and an SVG its width and height in points. At `--dpi 200` one
  said to print 487 points wide printed 952, past the page's edge.
- `chartshot csv --type dependencies` reads a file of edges written
  `a -> b`, a line each with no header. Divided by its spaces, it lost
  its first edge to the header and drew `->` as a name, exit 0.
- `chartshot csv --type calendar --subtitle` puts the subtitle above the
  months' names, not across them.
- `chartshot csv --target` and `--limit` write their number in % where
  the axis is in % (`limit 1%`), and stderr with them; and panels small
  enough to share one y scale are no longer said to have each its own.
- `chartshot csv` draws every number of a long line that stands alone
  between gaps: along an axis of labels, a long table's panels among
  them, only the dots at a label drawn showed, two of 26.
- `chartshot csv --name 'temp=Cold, room'` takes the comma as the name's,
  where it was refused for a second pair.
- `chartshot csv --log -o x.png` says `--log` wants an axis, where it took
  `-o` for one and refused x.png as a second file.
- `chartshot csv` reads a % that is part of a quantity in a column's name
  (`slowest 1% (p99)`) as no unit: its milliseconds were drawn in %.
- `chartshot csv --mark` at a gap in one series writes its words where the
  line breaks, with no ring there, which read as a number, and the
  series' name once: `--mark '2026-03=West: no figure'` wrote West twice.
- `chartshot render --max-width` with `--narrow` sends the narrow
  drawing's width alone: the two went together, which the server refuses.
- `chartshot csv --type heatmap` leaves less page between small cells, 1
  pixel where a side is under 16 and none under 8: at 2 pixels, a year of
  days by half hours was drawn as stripes. Past twelve series, stderr's
  first line names six and counts the rest.
- `chartshot csv --by` draws a long table's names along x in order where a
  later series begins before the first: months 02 to 12 of 2025, then 01
  to 03 of 2026, came out 02, 03, 12, 01. Numbers go by size, days and
  months as the calendar has them, any others so that each series keeps
  its own order, and stderr says so. `--order` and `--sort` win.
- `chartshot csv --type heatmap` draws a year's months whole, 1 to 12, as
  it does a day's hours.
- `chartshot csv --rolling 15:train_loss` on a long table's panels finds
  the column as the file writes it, where a name with an underscore was
  refused as no column of the file. Any option given a column's name now
  finds it by the file's own after `--name` gave it another
  (`--name p50_ms=Median --rolling 7:p50_ms`), `--unit` and
  `--highlight` among them.
- `chartshot csv --limit` and `--target` on a line refuse two columns of
  numbers (`-y temp,humidity --limit 8`), as they do on bars: the
  first was drawn alone, exit 0, where stderr named both.

## [0.4.7] - 2026-12-21

### Added

- `chartshot render`, `validate` and `url` take `--max-width` for a
  diagram: drawn at its own width up to it, one wider scaled down to
  it, where `-w` scales each diagram to its width, a narrow one up, and
  a README's diagrams wanted a width each. `render *.mmd -d DIR
  --max-width 900` does them in one call, each drawn once; `--wrap`
  lays a long chain out to it. A link carries it as `mw`, and `chartshot
  mcp`'s render_diagram and validate_diagram take `maxWidth`, as the
  server's own MCP tools do.
- `chartshot csv --rolling 15:train_loss` smooths the columns it names
  alone, more after commas, and draws the rest as they are, where every
  column drawn was smoothed: a training loss beside a validation loss as
  logged.
- `chartshot csv --rolling ema:15` draws an exponential moving average
  over a span of 15 in place of the mean, as training dashboards draw
  one, from the first row, a gap passed over; `ema:15:train_loss` that
  column alone.
- `chartshot csv --rolling` draws in panels, `--split`'s or `--by`'s
  with two `-y` (a run each), each panel's series smoothed with its
  numbers faint behind, where it was refused; `--rolling 15:train_loss`
  on a long table smooths that measure in every panel.
- `chartshot csv -x when:hour` takes the hour of each row's time in
  `when` as a column of its own, and `--by when:weekday` the weekday:
  `-x when:hour --by when:weekday --count --type heatmap` draws when
  people work, where a script made those columns first. The parts are
  hour, weekday, month and year, on the clock the times are read on
  (UTC, `--tz`'s, or with `--tz own` each row's own), the weekdays from
  Monday and the months from January; stderr says what each is.
- `chartshot csv --change` draws each column as each row's change from
  the row before, in percent, as bars, the first row none: a month's
  return from month-end prices is `--every month --last --change`,
  where it took a script. A change is against the size of the number
  before, so -10 to -5 is a rise; a row after a gap has none, and so
  does one after a 0, which stderr names. stderr says the largest rise
  and fall.
- `chartshot csv --type likert --sort for` and `--sort against` order
  the bars by one side's share, the most first, the middle answer in
  neither, as `--totals` writes them: `--sort desc` ranks by the share
  for less the share against, under which the totals against read
  unsorted.
- `chartshot csv --low-high` without `--mean` or `--median` draws each
  period's lowest row to its highest as a bar of its own (`--every day`,
  or the rows of one name), on an axis about them, where it was refused
  and the way was a mean's bar with whiskers: a day's coldest and
  warmest against a limit. `--limit` and `--target` draw the periods
  that cross them in red, and `--labels` writes the lowest's number
  under each bar and the highest's over it, inside its end where a
  limit's line runs there.
- `chartshot csv --split --type bar-horizontal` draws each panel's bars
  lying along x, for long names: the names flat up the panel's side,
  its numbers under it and its name over it. Side by side, the first
  column's names are each row's. `--by`'s panels take it too;
  `--target` and `--limit` run their line up each panel, and `--labels`
  keeps room past the longest bar for its number. `--split` refused
  it, and long names under upright bars were turned or left out.
- `chartshot capabilities --keys PATH` lists the keys the object at
  `PATH` reads, as the server reads them, and which of them are
  objects with keys of their own: `--keys title.textStyle`, `--keys
  'series[type=bar].label'`, none for the option's top; an index is
  left out (`xAxis[0]` is `xAxis`), and a key misspelt on the way is
  refused with the one meant. `validate` and `render` name it after a
  key the server reads none of, on an object inside the option, where
  the server names no near miss. With `--json`, the server's answer as
  it came, under `keys`.
- `chartshot validate a.json b.json diagram.mmd` checks each file, where
  it took one a call: a line each on stdout (`a.json: ok, 1 warning`),
  each warning naming its file, a line on stderr counting them, and the
  worst exit. One with an error in it does not stop the rest; the day's
  charts spent or a key refused does, and the rest are `not_asked`. They
  are paced to the plan as `render`'s are, and `--json` has a row for
  each in `inputs`, its `result` `checked`, `failed` or `not_asked`.
- Fourteen more built-in examples, the server's: a map shaded by value
  (`map`), bubbles on a map (`map-bubbles`) and routes on one
  (`map-routes`), as the server now draws a map series and the geo
  component over the world, the US or Europe; and a wind rose, a tape
  diagram, concentric rings, a cycle, an arc diagram, a fan chart, a
  connected scatter, a correlogram, a 2D density, a spiral and an event
  timeline. The guide's choose table offers a map for a value by
  country or state, where it offered a tile map for want of one.
- Two more built-in diagrams, the server's: an Ishikawa (fishbone)
  diagram (`ishikawa-diagram`) and a Venn diagram (`venn-diagram`), as
  the server now draws both. An image of either has an alt naming it,
  or the Venn's title, where it was `Diagram`; the treemap example
  takes the theme asked, as the server's now does.
- Two more built-in examples, the server's: a bar race (`bar-race`) and
  a bubble race (`scatter-race`), each a timeline that `--gif` or
  `--apng` plays.
- `chartshot examples --shows time` lists the examples, charts and
  diagrams, that show that job, as the site's gallery picks them:
  comparison, time, whole, relationship, flow, structure or
  distribution. `--json` gives each example's `shows`, and the
  built-in examples carry them for when the server cannot be asked.
- The guide's `chartshot skill option` says how to put the unit on the
  top number of an axis alone: `showMaxLabel: false` leaves the axis's
  own out and a `markLine` at the top writes it, now that the server
  reads `showMaxLabel`, `showMinLabel` and an axis label's `margin`.
- The guide's `chartshot skill option` says how to space text of two
  lines (`"North\nregion"`): the server sets the lines as close as the
  type's size, 12 px apart at 12 px, as the reference does, and
  `"lineHeight": 17` in an axis's `axisLabel`, a `label` or a title's
  `textStyle` puts room between them.
- The guide's `chartshot skill choose` says how a chart makes its
  point, as the site's own advice does: a title that says what it
  shows, the series it is about in colour and the rest grey, series
  named on the chart rather than in a legend, a goal or a stretch of
  time marked, and one point a chart (`chartshot examples
  line-annotated` does each).
- `chartshot csv` and `chartshot panels` take `--check-colors` where
  they draw (`-o chart.png`, `--txt`), as `render` does: the server
  warns also of text under 4.5:1 and of series colours that look alike.
  Where they write the option alone it is refused, as `--theme` is.
- A chart's warning names the series it is in, after its path:
  `warning series[10].lable (Boise): unknown key ignored`, where the
  series had to be counted out of the option. `--json` has it as
  `series`, `render --sheet`'s page and `chartshot mcp`'s tools say it
  too, and one line that stands for several series' warnings leaves it
  out.

### Changed

- `chartshot validate` of a flowchart names the line to move where an
  edge passes behind a node or a label (W0126, W0136) and moving one
  line clears it, as the server now looks for it in a check: `moving the
  line 'a --> b' below the line 'a --> c' clears it`. A drawing says
  only that another order may, so `chartshot render`, and `chartshot
  mcp`'s render_diagram, name the check under such a warning.
- After a warning of a key the server knows and does not draw (W1006,
  which was W1001 until its renderer of 2026-12-18, so an `--accept
  W1001@PATH` for such a key is now `W1006@PATH`), `chartshot validate`
  names the command that lists what the object reads, as after an
  unknown key, unless the warning says what to write.
- `chartshot csv`'s description of a chart, the alt text, writes its
  numbers and dates as the axis does, in the chart's language: €156,733.16
  and Jan to Mar 2026 on an English chart, 156.733,16 € and Jan to Mrz
  2026 with `--locale de`, where it wrote them as the file does (01.2026,
  156.733,16 €) beside an axis that wrote them otherwise. A title given
  with `--title`, or by `--over`'s file where csv did not write it, leads
  it, as a sankey's description left its title unsaid.
- `chartshot csv --split`'s small multiples (panels under 240 pixels
  wide, on one scale) say on stderr which panels read flat on it, under
  a tenth of the largest, as `--by`'s panels do, and that
  `--same-scale=false` or a wider `-w` gives each its own scale.
  `--same-scale=false` now does: each panel keeps its own scale and its
  numbers, where the panels kept the one scale and it changed nothing.
- `chartshot csv --labels all` on a line writes the numbers that fit,
  the server leaving out one of each two that would run into each other
  (`labelLayout.hideOverlap`), as `--labels` does on bars, and stderr
  says so with the size that has room for each: two lines of 24 points
  warned of the pairs that met and exited 4. Two lines' numbers at one
  point meet at any width, so the size may be a `-h`.
- `chartshot mcp`'s tools that draw or check a chart or a diagram say
  that it is sent, numbers and all, to charts.littleguy.dev, which
  stores none, where they spoke of "the server" alone and a host could
  not tell the data left the machine.
- `chartshot csv --labels all` writes each number of a line where no
  other line runs across it: over its point, or under it where another
  line runs close over it, and a stack's in its own band, under its
  edge, or over the stack where its band is too thin. One with no room
  either way, as where two lines cross, is left off and stderr says how
  many. Over each point, the number of the lower of two close lines and
  of a stack's middle band were drawn across the other line, a warning
  each, and exit 4.
- `chartshot csv --columns` and `--print` read a file with rows of
  another length than its header's: they print what the other rows
  hold, name each row left out on stderr as a chart's refusal does, and
  exit 4. They refused the file, exit 3, where they are the commands to
  look at it with first. A chart of the file is still refused.
- `chartshot capabilities` prints a table too wide for a line as a
  block an item, each field on a line of its own: the server's new
  `maps`, every region of each in one cell, ran thousands of characters
  on a line, each map's sentence padded to the longest.
- The built-in examples' titles say what each chart shows ("Patrol
  alone costs more than all the parks"), as the server's now do.
- A diagram's SVG draws in Preview, Quick Look, `sips` and a slide or
  print importer as in a browser, its two-line labels and arrowheads
  too, as the server now writes it: `chartshot help render` and the
  guide say so, where they said those drew right in a browser alone.
- `chartshot csv --type sparkline` and `--type number` keep only the
  foot the mark needs at the tile's size, where they kept 20 pixels at
  any: 17 under 270 wide (a sparkline's default 240 among them), 19 at
  270, 20 from 300, 22 from 330, more on a large one. A number tile's
  number grows with the room, 32 high at 200 by 60 where it was 30.
- `chartshot csv` draws each point's symbol on a line that shows them
  (24 rows or fewer, or `--labels all`), with `showAllSymbol: true`. At
  200 wide or narrower the server left all but the labelled
  categories' symbols out, and their labels with them, and its next
  release warns of it (W1215), so such a chart would exit 4.
- `chartshot csv` turns names along x that the names beside them do
  not give away, such as commit hashes, as it turns words: a name with
  a digit was taken as given away, and the server's next release warns
  where it leaves one out (W1210) unless it counts on from its
  neighbours, as `FY2024 Q4`, `FY2025 Q1` or `node-07`, `node-08` do.

### Fixed

- After an unknown key in a timeline's `baseOption`, or in one of its
  `options`, `chartshot validate` names a `capabilities --keys` command
  that works: it named `baseOption.series.label`, a path the server
  refuses.
- `chartshot render --dark --bg transparent` drew the light image on no
  ground and the dark one on the dark theme's navy, boxes on a dark
  page, with nothing said; `url --dark` the same. `--bg transparent` is
  the dark one's ground too where `--dark-bg` names none. A colour
  stays the light one's, as white under the dark theme would hide its
  text, and stderr says the dark one keeps its theme's.
- `chartshot csv --type number --unit req/min` wrote a tile's sum as
  `2.6M req/min`, neither the rate nor the day's requests, and said
  nothing where the columns were named for their services: only a
  column's name could say it was a rate. A rate in `--unit` (req/min,
  per second, rps) is said where a tile, `--every` or `--sum` adds it
  up, once for the columns in it, with `--scale`'s factor from the rows'
  spacing, and the sum is written in what the rate counts (`13.2M req`
  after `--scale 5`), as stderr says. `--every PERIOD --last` no longer
  warns that it adds up rows, which it does not.
- `chartshot csv` against `--target` or `--limit` draws without a
  warning again where something misses: the server's renderer of
  2026-12-18 warns of a series with no data, and the one that gives
  red its place in the legend had none, so each such draw exited 4 and
  `--strict` refused it.
- `chartshot csv --type bar-horizontal` writes a bar's number under 0
  left of its end, or inside it where there is no room before the
  names, where it stood right of the axis's line among the bars over 0.
  A bar under 0, standing or lying, is rounded at its end, not at the
  axis's line.
- `chartshot csv --every day --mean --low-high` on a column whose name
  has an underscore (`temp_c`), or one renamed with `--name`, draws its
  band or whiskers again. Since 0.4.6 such a column lost each period's
  lowest and highest rows: no band was drawn though stderr said one was,
  `--limit` judged the means alone and said no day had a row past it
  when one had, and `--print`, `--points` and `--spread` lost them too,
  each with exit 0. `--name` lost them before 0.4.6 as well.
- `chartshot csv -y a,b --by NAME`, a panel for each name, draws each
  name's series in its panel again where a column or a name has an
  underscore (`train_loss`, `big_lr`). Since 0.4.6 every series went to
  the first panel, the rest drew nothing, and stderr said they read
  flat. The panels and the legend are spaced (`big lr`, `train loss`),
  as a column's name is, and stderr names them as the file writes them.
- `chartshot csv -o chart.png` (or `--txt`) of an option past 64 KB no
  longer says it "would be refused" and exits 4 when the server drew it:
  with a key, the plan takes more. The server's answer is the exit,
  and where it does refuse the option as too large, the hint is csv's
  ways to a smaller one: fewer columns with `-y`, `--since` and
  `--until`, or `--every`. Writing the option (`-o chart.json`, or
  stdout) still says so ahead, and exits 4.
- A sparkline 330 wide or wider whose line ends low keeps the mark at
  its bottom right: the 20 pixels kept for it were too few there, and
  the mark moved to the bottom left of that tile alone in a row.
- `chartshot csv --type bar-horizontal --target 80 --unit %` writes
  every bar's number in its unit, as a miss's is: a bar that held the
  target was written as the file's number, `94.567` with no `%`,
  beside `61% (-19 pts)`, and without `--labels` the miss was `61`.
- A line's number at its end (`--labels`) is written to the places of
  that number, `111.27` beside `178.24`, where it took a place more
  whenever two of the column's earlier numbers read alike.
- `chartshot csv --scale 0.001` on a column written in € (or %) draws
  and describes its numbers with no unit, and stderr says to name the
  one they are in with `--unit`: `156.733,16 €` scaled was said as
  `156,73 €` and drawn on an axis of `€150`. A factor of 1 or -1 keeps
  the unit. Notes about the file, a total under the rows that its
  cells do not add up to, quote the file's numbers (`4.743.011,19`)
  where they quoted the scaled ones (`4.743,01119`), and the note that
  the y axis runs about the numbers rounds them as labels do.
- `chartshot csv --type treemap` writes its sizes, totals and the whole
  rounded as a bar's labels are: sizes scaled from KB to MB were
  written `122.94921875 MB`, where bars of them wrote `122.95 MB`.
- `chartshot csv --mark`'s names that would run into each other over
  the plot are written a row apart, the plot lower by a row for each:
  two marks 25 days apart were drawn over each other, and the server
  warned (exit 4 at render). A band's name is over the plot, as a
  line's is, where inside its top the chart's own line ran through it.
  Under `--subtitle` the plot is a row lower, where a mark's name
  almost touched the subtitle. On a candlestick, a mark's line is drawn
  under the candles, not down the middle of the one it marks.
- `chartshot csv --type likert --totals` adds up each side's exact
  shares, rounded once: two answers of six for were `34%`, the sum of
  two rounded `17%`s, where they are 33%. `--sort` ranks by the exact
  shares too, and `--print` lists the totals, `total against` and
  `total for`, after the answers.
- `chartshot csv` on a survey's file, with no `--type`, says which
  columns hold answers on a scale (Strongly disagree to Strongly agree)
  and that `--type likert` draws them, where it drew a bar for each
  respondent, or said there was nothing to draw, and left them unsaid.
- `chartshot csv --type treemap` draws each box at the top as one: its
  border, its header band and the gaps between the boxes in it in a
  shade of its colour, where a header was bare text on white and a
  box drawn as one, 4 pixels under another's header, read as one of
  its. A header says its box's total beside its name where both fit
  (`docs  13,725 KB`).
- The description `chartshot csv` writes into a chart (the alt text of
  `render --html` and `url --markdown`) calls a forest plot one, says
  which rows' intervals lie wholly over or under the line, each with
  its number and interval, and how many cross it, where it read as a
  horizontal bar chart led by its highest, least certain point; and
  it names what `--mark` draws and where (`Marked: v1.0 (2026-03-02)`).
- A forest plot (`chartshot csv --low --high --target 0`) draws a point
  solid where its interval lies wholly over the line and hollow where
  it crosses it, red as before where it lies wholly under: a row clear
  of the line on the other side from a miss was drawn as each one
  that crosses it. A number by a point so near the line that the line
  ran through it is written away from it, where the server warned.
  `--highlight` beside one is refused in words of its points, where
  it spoke of bars; and help says which side is which.
- `chartshot csv --split` panels side by side (`--across`) too narrow
  for their names flat turn them, each drawn, with room under them:
  five channels two across at 672 wide lost two names to the server,
  the highlighted one among them. A time axis's panels side by side
  label its first and last dates, where sixteen years were labelled
  2010 and 2018.
- `chartshot csv --type dependencies` names its legend in words of the
  chart, `depends on` and `depends on, in a cycle`, and the grey
  diagonal `itself`, where it named them by the file's headers
  (`module → depends_on`) and the diagonal not at all. A heatmap whose
  hours are filled in counts the places drawn and says how many no row
  is at (`24 names counted from 300 rows, 6 of them at no row`), where
  it said 18 of a chart of 24.
- `chartshot csv --order` orders the names of `--by`'s column too: a
  heatmap's rows (`--order Sun` for a week from Sunday), a Likert
  chart's groups and a long table's series, the rest after; they came
  in the order first met, and only a file sorted by hand changed it.
- `chartshot csv --type heatmap --share` draws each cell at its own
  share, rounded to its nearest, and its labels to the same places
  (`89.0%` beside `88.2%`), where cells were moved so each row added to
  100: a 3 by 3 of ones read 33.4, 33.3, 33.3, and 88.947% read 89%. A
  stack's parts still add to 100, for its axis to end there; help and
  stderr say which.
- `chartshot csv --type calendar` draws days that span 53 weeks or less
  as one strip, across New Year or not, named by its years: a rolling
  year from 15 December was two calendars, a fortnight and the rest.
  Longer spans keep a calendar a year.
- `chartshot csv --low-high`, `--spread` and `--points` draw in panels:
  a long table's `--by` panels drew no band and said nothing, and
  `--split` was refused. Each panel's band is on its axes, in its
  line's colour, a measure the same colour in each panel, where a second
  panel's band was another series' colour.
- `chartshot csv --rolling N` says of a column with a number on fewer
  than half its rows that each mean of it is of only a few of them, and
  lags in steps, and how to draw it as logged: a loss logged every tenth
  step drew a 15-point mean of one or two numbers, unsaid.
- `chartshot csv --tz own` reads each time written with its zone on its
  own clock, as written, its zone left off: a commit log's times carry
  their authors' offsets, and each commit's day and hour are its
  author's, where on one clock a morning in Tokyo was the evening
  before. The note that times are drawn on UTC names it.
- `chartshot csv --rebase 100` draws each column but x as an index from
  100 at its first number, the oldest by date: two prices compared from
  one start, where factors were worked out by hand for `--scale`.
  `--every month --last` takes each period's last row by date, a price
  at each month's end, where `--every` summed or averaged them.
  `--drawdown` draws each column as how far it lies under its highest so
  far, in percent, and says the deepest.
- `chartshot csv --by NAME --mean --points --type line` draws each
  name's rows as dots of its colour over its line, with `--spread`'s
  band about it: grouped means with every replicate, where `--points`
  was refused with `--by` in words of grouped bars. Beside grouped bars
  it is still refused, and says `--type line` draws it.
- `--cols` beside `--comment` (`render`, `csv`) counts the prefix and
  its space in the width: `--cols 100 --comment //` writes lines of 100
  columns at most, the server asked for 97, where they were 103.
- `chartshot panels --title` puts the one legend that stands for the
  figure under a title too long for it beside it, the cells lower by
  its rows, where the two were drawn over each other, exit 0, and the
  server warned (exit 4 at render).
- `chartshot csv --by NAME` says where a name has no row at a date
  another name has one, between its first row and its last, as it
  draws a gap there: a date missing for every name was said, and one
  missing for one name was drawn as a gap and said nowhere.
- A refusal from the edge in front of the server (past 150 requests in
  10 seconds from one address) is waited out by the wait its body
  names, where its `Retry-After` header is missing: chartshot read the
  header alone, took it for no wait, and gave up where a second more
  would have drawn. The guide's limits name the edge's.
- `chartshot csv FILE --mean q1` says that `--mean` takes no value and
  that `-y q1` names the column it averages (`--median` and `--sum`
  alike), where it was refused for being given two CSV files; a word
  after any other option that takes none is said to be read as a
  file. Help says `--low-high` draws with `--mean` or `--median`,
  where it read as if `--every` were enough.

## [0.4.6] - 2026-12-16

### Added

- `chartshot csv --target 99.9=SLO` (and `--limit`, a range's too)
  names the target's line in place of `target 99.9`, as `--mark` names
  its marks; `--target 99.9=` draws it with no label.
- `chartshot csv --type heatmap` of a grid whose corner cell says what
  its rows and columns are, `true \ predicted` as a confusion matrix
  has it, names its axes so: the side `true`, the top `predicted`.
  Nothing in the image said which side was the truth.
- `chartshot help csv scale` prints the part of csv's help whose task
  lists `--scale`, as the parts table names it, and so for any option
  there. `chartshot skill mcp`, a command with no topic of its own,
  says that `chartshot help mcp` tells of it.
- `chartshot csv --scale 0.001`, a factor alone, multiplies every
  column but x, ms to seconds, where each had to be named; a column
  named, `--scale 0.001,p99_ms=1`, keeps its own.
- `chartshot render --narrow 360 --narrow-set 'title.text=Sales'` sets
  a key of the narrow drawing's option alone, as `--set` does each: a
  phone's shorter title or fewer labels from the same file, where a
  second file was written by a script.
- `chartshot csv --type calendar` lays a number a day out as the weeks
  of each year, a cell a day: `--count` counts a column of times a day,
  a year of commits, with each day no row fell in a 0, and a file of a
  number a day is drawn as it is. `--print` lists the days.
- `chartshot mcp`'s `render_chart` takes `format: "apng"`, the chart's
  entry played as an animated PNG, as the server's own `/mcp` does: the
  image block is a PNG, whose still, where a host plays nothing, is the
  finished chart, and the line under it says so. `validate_chart`
  checks a chart as one. `gif` and `svg` are still refused: an image
  there is a PNG.
- `chartshot mcp`'s `render_diagram` and `validate_diagram` take the
  themes `redux-color` and `redux-dark-color`, Mermaid's newer colours,
  light and dark, which the server draws: a host that holds a call to
  the tool's list refused them. `--theme` passed them already;
  `chartshot help render` and the guide name them.
- `chartshot csv --type heatmap --colors red,green` (and `--type
  calendar`) colours the scale's two sides: the first under 0 and the
  second over it, gains in green, where red and blue were the only
  ones. Red and blue stay the default, which a colour-blind reader
  tells apart.
- `chartshot csv --since 2026-10 --until 2026-12-31` draws the rows
  dated within them, both days kept, a month or a year given whole:
  the last quarter of a year's prices. `--rolling`'s means, over
  candles too, take in the rows before `--since`, so a 50-day mean is
  whole from the first day drawn; `--every`'s periods and `--top`'s
  sums are the window's. A window was drawn by zooming the axis by hand,
  its percents worked out from the rows. `--from` says it is
  `--since`, and `--to` with a date outside a sankey says `--until`.
- `chartshot csv --split --limit 2,8` (and `--target`, a number) draws
  the line in every panel, and each panel's misses red: bars and a
  short line's points, a long line red past it with each stretch in a
  red band; stderr names each panel's. It was refused, and the lines
  were added to the option by hand. A column of targets is still one
  column's, drawn without `--split`.
- `chartshot csv --mean --spread sd` draws a standard deviation either
  side of each mean, as `--low-high` draws a group's lowest and
  highest: whiskers on bars, a band about a line. `se` is the mean's
  standard error, `ci` its 95% confidence interval by Student's t.
  stderr says which, of how many rows each, and names a mean of one
  row, which has none. `--points` draws each row as a dot over its
  mean or median, for one column. Replicates of a dose were put into a
  mean, a standard deviation and their points by a script first.
  Against `--limit` or `--target` the mean alone is held to it.
- `chartshot csv --type dependencies` draws a list of edges, a name and
  one it depends on (`-x`, `--to`), as a square matrix: the names along
  both sides, each after what it depends on, so a layered graph's cells
  all lie left of the diagonal. A cycle's cells, which no order can put
  there, are red, and stderr names each cycle. `-y` sums a weight into
  each cell. A repository's imports were drawn as a heatmap of each
  side's own names, nothing marking a cycle.
- `chartshot csv --type parallel` draws each row as a line across an
  axis for each column `-y` names, coloured on a scale by the last: a
  sweep's settings and its score, the best runs dark and drawn over the
  rest. A column of names is an axis of its names, and `--log lr,decay`
  draws those axes on a log scale. A row with a blank cell is left out
  and named. The parallel option was written by hand.
- `chartshot csv --type roc` draws a file of labels and scores, a
  column a model, as each model's ROC curve with its AUC by its name and
  the diagonal dashed; `--type pr` as precision against recall, with
  its average precision and the base rate. Rows of one score are one
  step. Labels of 0 and 1, or true and false, are read as they are;
  others name the positive with `--positive NAME`. The curves were
  worked out by a script and their points typed into a line chart.
- `chartshot url FILE -o seen.png` writes what the link draws beside
  the link printed, opened as a reader's browser opens it: with no key,
  so a link the key's plan draws and a reader's would not (past 4
  million pixels) writes the image of the refusal they would see, says
  so, and exits 4. `--svg`, `--gif` and `--txt` links are written as
  they come, a diagram's too. Opening it counts as a draw, and fills
  the cache. What a wiki's reader would see was asked for, from the
  link itself.

### Changed

- `chartshot csv -o chart.png` (or `.svg`, `--txt`) cuts lines past the
  64 KB the server takes without an account to fit, each run's highest
  and lowest kept, so every peak and dip is drawn, and stderr says how
  many points went; with a key or without, one file draws one image. A
  fortnight of minutes was refused for its size, and drawn in three
  steps: csv's option, `chartshot thin`, render. `-o chart.json` is
  written whole, as before, and the note on its size names the drawing.
- `chartshot thin` with no `-n` fills 62 KB, 2 KB under the 64 KB, so an
  edit after it, a title or a label, still fits: it filled to within a
  few bytes, and the next edit was refused. Where no cut fits 62 KB it
  fills the 64 KB, and says so.

- `chartshot csv --type heatmap` and `--type calendar` end the scale
  short of a number that lies far past the rest: where the farthest
  from 0 is more than twice the 95th percentile of how far the numbers
  lie, the scale ends there, the cell past it takes the end's colour,
  the key's end says so (`≤ -4`), and stderr names the cell and the
  `--min` and `--max` that draw every number on the scale. A crash
  month of -38 drew months within -4 and 3 nearly as light as the
  page. `--max`, `--min` and `--share` keep their own ends.
- A heatmap or a calendar whose numbers all lie under 0 is drawn from
  red at the farthest to light at 0, as the side under 0 of a scale of
  gains and losses is; the farthest was light, and the nearest 0 blue.
- `chartshot csv --target 80 --labels` (and `--limit`) writes a miss's
  number and how far it misses by, `77.1% (-2.9 pts)`, as `--labels
  all` does: it wrote `-2.9 pts` alone, and a coverage chart no longer
  said where the package stood. The bars that hold are still
  unlabelled under `--labels`. Over bars too narrow for it, the label
  is in two lines, the number over how far; on points whose labels
  would run into each other at the size drawn, the server writes one
  of each two, and stderr says the width that has room for each.

- A state diagram (`stateDiagram-v2`) draws as text: `chartshot render
  states.mmd --txt` prints its states as rounded boxes, `[*]` as ● and
  ◉, and its forks, choices, composites and notes, as the server now
  draws them. The guide, the README and `chartshot mcp`'s
  `render_diagram` name it beside sequence and flowchart; an ER diagram
  is still refused as text.
- A chart's SVG now draws in Preview, Quick Look, `sips` and a slide or
  print importer as in a browser: the server puts each line of its text
  on its own baseline, where those dropped a two-line title into one
  line and painted labels over with their halo. `chartshot help render`
  and the guide say so, and that `--theme auto`'s SVG and a diagram's
  two-line labels and arrowheads still draw right in a browser alone.
- `chartshot csv` draws a column's name with its underscores as spaces:
  `p50_ms` is `p50 ms` in the legend, `tenure_years` is `tenure
  years` on an axis, and so in the title csv makes and the
  description. A name `--name` gives is drawn as given. stderr still
  names each column as the file writes it, `-d` names each file so
  (`p50_ms.json`), and `-y`, `-x` and `--highlight` take either form.
- `chartshot csv --by` draws its panels, one measure for each name, on
  one y scale from 0, so a region's size compares with the next; each
  ran about its own numbers, and a small region looked as large as the
  rest. stderr says a panel that reads flat on it, and
  `--same-scale=false` gives each its own scale as before.
- stderr says warnings alike but for an index in their paths in one
  line: an unknown key on each of twelve axes is `warning
  xAxis[0-11].axisLabel.showMinLabel: unknown key ignored, 12 times
  (W1001)`, where it was twelve lines. A diagram's are said up to three
  of one code in a file, and the rest counted in one line. A render of
  several diagrams says their smallest text in one line, the least and
  where. render `--html --table` says the order `order.txt` gives in
  `--json`'s notes only. `--json` keeps every warning and note.
- The guide and help quote each `--set` example that has brackets,
  which zsh reads as a pattern and refuses. The guide names `--grey`,
  `--comment` for a diagram drawn as text, a series' keys for a fill,
  a stack and its highest point marked, a window of the x axis
  (`dataZoom`'s `start` and `end`), and that csv's `-w` and `-h` make
  its file the server's body, the series at `.option.series`. The
  status page's three commands draw at `--dpr 2`.

### Fixed

- `chartshot csv --type heatmap --max 8` alone, on numbers both sides
  of 0, sets the bottom at -8 too, and `--min` alone the top: the
  bottom stayed at the farthest number, -38, so the scale's light
  middle was at -15 and small losses were drawn blue, as gains are,
  while stderr said it was light at 0. Both given and not as far either
  way, stderr says where the scale is light and what that draws.
- `chartshot csv --type heatmap` and `--type calendar` say a cell past
  `--max` or `--min` takes the colour of the end, as it does, where
  stderr said the axis cut it off.
- `chartshot csv`'s panels one above the next, given `-h`, are laid
  out in it, equal. Laid out for their own height, with the edges
  between them shares of it, the first panel's bottom moved with `-h`
  and its top did not: three panels under a title, a subtitle and a
  legend at `-h 300` drew the first one empty, and at `-h 900` the
  panels differed by 20 pixels. Where `-h` leaves them no room at all,
  stderr says none draws, and the height that has room.
- `chartshot csv --type likert` in a narrow image leaves its bars room:
  a question's labels take at most three fifths of the width. At
  `-w 160` they took 150 pixels for an 18-character question, and no
  bar drew; stderr says the room a question has, and that `--name`
  gives a long one a shorter name.
- A request that reached no server says whether it went through a
  proxy, by its host alone, or that `HTTPS_PROXY` is not set, and
  `chartshot help mcp` says a host passes the proxy in `env`: a host
  that gave `chartshot mcp` only `PATH` and `HOME` failed each call
  with "no such host" and no word of why.
- The description `chartshot csv` writes of a heatmap says its highest
  and lowest cell and where (`true dog, predicted dog` where its corner
  names its sides), a scatter's the range of x and of each series, and
  `--split`'s panels each series' numbers as one chart's. Each said
  only its size, where the guide says a description says its numbers.
- A chart whose every warning is of its colours, text under contrast or
  series that look alike, is followed by a line that says it is drawn as
  asked, where it said "not as asked".
- The description `chartshot csv` writes of a chart, its alt text,
  says what the chart is drawn for. A sankey's says how much leaves the
  names its flows start at and its largest flows, each in amount, where
  it said only how many flows there were. A chart against `--target` or
  `--limit` says which miss it: "3 of 11 over Plan: 2026-03, 2026-06
  and 2026-10". A day is "on 2026-06-15" and a time "at 09:00", where
  each was "in". To fit in 200 characters it left out a whole series
  (the third of three) where leaving out the others' lows and highs
  made room: those go first now, from the last series back, and `help
  csv` says what is left out. A sparkline takes `--unit`, which its
  description says its numbers in; it was refused. A treemap's boxes
  past three are counted as boxes, not series.
- `chartshot csv --type heatmap --print` of a file that is the grid (a
  confusion matrix, a cohort table) printed it turned over: the file's
  rows as columns under the file's own first header, so the row `cat,
  9, 1` read `cat 9 4`, and the sums under it were of the file's rows,
  not the columns shown. The table is the file's now, rows as rows, as
  the heatmap draws it and the same file's bars print it. A heatmap
  from a long table (`-x` and `--by`) prints as before.
- `chartshot render --dark --html` with the dark image refused (a
  wrong `--dark-bg`, the limit reached) still printed the light one's
  `<img>`, so a page pasted from stdout showed a light chart to a
  reader in the dark, and stderr named the input alone, never the dark
  image. An image one of whose drawings failed (`--dark`'s or
  `--narrow`'s) now has no tag, and a line on stderr says which and
  why. The lines that name a failed drawing, and the count at the end,
  name its image too: `sales.json (img/sales-dark.png)`.
- `chartshot mcp`'s `render_chart` answered a chart whose every series
  draws nothing (bars of text, a line of nulls) as a success, with a
  picture of a bare axis: the server says so of each series (`W1128`,
  `W1112`) and not of the chart (`W1206`), which was all it looked
  for. Such a chart is now an error result, its warnings the text, as
  a blank chart was; one series of several that draws nothing is still
  drawn. `render` and `validate` end its warnings with `the chart draws
  nothing` in place of `the chart draws`.
- A chart whose grid has no room left for its series, its sides taking
  all of a short or narrow chart (`W1214`, which the server now says),
  was answered as one that draws: `chartshot mcp`'s `render_chart`
  handed back a picture of a bare axis, and `render` and `validate`
  ended its warnings with `the chart draws`. Where each series is on
  such a grid it is now not drawn, as a blank chart is, and the line
  says to make it taller or wider, or its grid's sides smaller, not to
  fix the option. Bars beside a pie still draw the pie.
- `chartshot csv --low-high` against `--limit` or `--target` judged
  each period by its mean alone: a cold room's day of 7.5 on average
  that reached 11 was said to be within 2 to 8, and the axis, set from
  the means and the limit, ended at 10, cutting the whisker to 11. A
  period with any row past the limit is now past it, drawn in red and
  named (`1 of 3 has a row outside 2 to 8`), and the axis reaches each
  period's lowest and highest row. Under `--type line` the band was
  dropped; it is drawn, and a note names the periods where it crosses
  the limit.
- `chartshot csv --low-high --print` wrote the band about a line as
  `series 2` and `series 3`, the second the band's width where its high
  was, with a sum's last digits (`2.6000000000000005`), and on bars
  wrote no lows or highs at all. Each series' lows and highs are now
  two columns after it, named for it: `temp low`, `temp high`.
- `chartshot help csv` says that `--every` with `--mean` keeps a part
  period at either end, which a sum leaves out.
- `chartshot csv` drew a line of more than 24 rows with no symbols, so
  a number with a gap on either side, which has no line to draw, was
  not drawn at all: a column with a number every fifth row was in the
  legend and nowhere on the plot. Each such number is now a point.
- `chartshot csv`'s forest plot (`--low`, `--high` and `--target`) set
  its axis from the points and the target, not the intervals' ends, so
  an interval reaching past them was cut short with no cap and nothing
  said; the axis now holds each interval. `--labels` drew no numbers
  there: it writes each point's number beside it, clear of its
  whisker. The line, read against and not aimed at, is labelled with
  its number (`0`), where it read `target 0`.
- `chartshot mcp --within` (9 s) counted a call's time from when it
  started, not from when it came: five calls at once, the fifth waiting
  its turn, were answered at 9 s and then at 14.6 s. The time now
  counts the wait for a turn, and a call that waited too long to be
  drawn in what is left is answered at once, unsent, saying so.
- A request the server did not answer in time was "The server could
  not be reached", while it was up and busy drawing others: it is now
  "The server did not answer in time", with a hint to call again.
- `chartshot csv --mark-from` with a panel for each name (`--by`) wrote
  every comment on the first panel and drew its line across all of
  them: West's comment read as North's. Each is now drawn in its own
  row's panel, renamed or not. Its words were written down the top of
  its line, where a peak could run through them and the server warned
  (W1202): they go at the top, the foot or the middle, wherever the
  panel's lines leave room, and a comment with room at none is left
  off, its line named on stderr with `--footnote` to carry it.
- `chartshot render --changed --html` (and `--sheet`) wrote an image
  it skipped as unchanged with no `width` and `height`, so a page
  showed a `--dpr 2` PNG at twice its size, and with its alt text
  fallen back to the chart's title, or `Chart`. The size is read off
  the image file, and `.chartshot-drawn.json` keeps the server's
  description of each image (under `descriptions`, which a chartshot
  of before reads past), so the tag is the one it was when drawn.
- `--locale` on `csv`, `render` and `url` took any word: `csv --locale
  xx` wrote a file the server then refused, and `url`'s link drew
  nothing. It is now one of the languages the server writes (en, de,
  es, fr, ja, pt-br, zh), in capitals or with `_` as well (`DE`,
  `pt_BR`), and `de-DE` is told to give `de`. On a sankey or a treemap,
  whose labels csv writes as the file writes its numbers, `--locale`
  changes nothing drawn, and csv now says so.
- `chartshot csv --count` refused a file of the one column it counts, a
  list of dates or names cut from an export, as having "one column".
  It now draws it (`--count --every month` of a column of dates, or
  `--count` of a column of names), each row of it data and a total
  under it left out. Without `--count` such a file is refused as before.
- `chartshot csv` drew a line along a time axis straight across rows
  that were not there, a sensor's reading a minute with 46 missing
  read as a slope, and said nothing. Where the rows come at one step
  (a minute, a day, a month), a stretch past one and a half steps is a
  gap: the line breaks there, and stderr says how many rows are
  missing and after which line. Weekdays alone (a market's, an
  office's) are drawn across weekends and holidays as before.
- `chartshot csv --type candlestick --name close=ACME` refused the
  chart, its close not found by the name `--name` gave it, and
  `--name volume=Shares` drew no volume and told `-y` to draw it as the
  close. A candle's columns are found by the file's headers or by
  their new names, and the `-y` advice names the file's. The volume's
  caption is placed from the bottom, with its panel: at `render -h 450`
  it was left in the candles' panel.
- `chartshot csv --type heatmap -x hour` ran its hours from the first
  row's to the last's, so a file with nothing before 06 began there and
  the night read as no part of the day, with nothing said. A column
  headed as a day's hours (hour, Stunde, heure, hora) now runs 0 to 23.
  An hour filled in was written `8` among the file's `07` and `09`: it
  is written as the file writes its own.
- `chartshot csv --type treemap` left a box with no room for its name
  unnamed in silence where fewer than half were (8 of 26 at 900x600),
  and never broke a name over two lines. A long name is broken at its
  spaces where that fits, stderr names each box left unnamed, and gives
  the `-w` and `-h`, up to twice the size, that name them all.
- `chartshot csv --log y` refused `--split`'s panels, and a long
  table's panel for each name, and asked for `--type line`, which
  changed nothing. Each panel's y axis is drawn on a log scale, and
  `--same-scale`'s one scale (and small multiples') runs from one power
  of ten to another, where `--set 'yAxis[].type=log'` left each panel's
  floor its own.
- `chartshot csv --low --high --labels` (and `--low-high --labels`)
  wrote each bar's number at the bar's end, where its whisker struck
  it through. The number stands past the whisker's end, over the high
  (under the low for a bar below 0), and the axis is a step longer
  where the farthest has no room.
- An SVG's ids were the same in every file (`c0`, `p0`), so several
  inlined in one page took each other's clip paths and markers. Each
  id, and each reference to it, now begins with the file's name
  (`spending-c0` in `spending.svg`; on stdout, `chart-` and a hash). An
  SVG with no accessible name, a chart with no aria description or a
  diagram with no `accTitle`, is given one: `role="img"` and a title
  of the chart's or the diagram's title and the server's words for it,
  as `--html`'s alt is.

## [0.4.5] - 2026-12-15

### Added

- `--accept CODE` on `render`, `validate`, `url` and `csv` when it
  draws takes a known warning as known: `--accept W1001` wherever it
  is, `--accept W1001@series[0].bogusKey` at that path alone, and a
  diagram's `W0123@12` at that line. An accepted warning still prints,
  its line begun `accepted`, and does not count: with nothing else
  found the exit is 0, and under `--strict` the image is written, so
  `--strict --accept ...` is the build that stops on anything new.
  `validate` says `ok, 2 accepted`. An error is never accepted, and an
  `--accept` that met no warning is a note on stderr, the exit the
  same. `--json` marks each with `"accepted": true`.
- `--json` says what the server drew, in its words: each of `render`'s
  `outputs` has a `description` (`Bar chart, 4 bars: highest Q4 19,
  lowest Q3 11.`), and `validate` and `url` add one.

### Changed

- Each warning's line on stderr ends with its code, as a diagram's did:
  `warning bogus: unknown key ignored (W1001)`, the code `--accept`
  takes, and a chart's warning in `--json` has its `code`.
- An image's alt text (`url --markdown` and `--html`, `render --html`)
  says what was drawn, in the server's words, after the title:
  `Sales by quarter. Bar chart, 4 bars: highest Q4 19, lowest Q3 11.`,
  where it was the title alone. A chart with no title has the words
  alone, where it was `Chart`; a diagram's name its title already
  (`Flowchart of Release: 3 nodes (Build, Test and Ship), 2 edges.`),
  where it was the title or the diagram's kind. `--alt` and an
  option's own aria description still stand alone, and `url
  --no-check`, which asks the server nothing, and an image `--changed`
  did not draw again keep the title.

## [0.4.4] - 2026-12-15

### Fixed

- `chartshot csv --count --every` left out a period no row fell in,
  where its count is 0: a month with nothing filed drew as one slope
  from the month before to the month after, and `--print`'s n, least
  and mean were of the months that had rows. Each period between the
  first and the last is counted now, 0 where it has none, for each
  series of `--by` too. A sum (`--every` alone) still leaves such a
  period out, since no reading is not a reading of 0.
- `chartshot csv` refused a tab-separated file with an empty cell as
  `invalid_csv` (exit 3, `line 2: 2 fields ... and the header has 3`),
  where the same table with commas read: two tabs were taken as one.
  They are an empty cell now, first, last or between two others, so
  an export with an unassigned issue's empty assignee reads.

## [0.4.3] - 2026-12-15

### Added

- A chart's entry played: `render --gif` draws an animated GIF, bars
  growing and lines drawing in as the option's own `animation` runs,
  which plays wherever an image shows (a README, a chat, an email);
  `--apng` draws an animated PNG, full colour with soft edges, which
  browsers play (to `NAME.apng`, or `-o NAME.png`). `-o chart.gif` and
  `.apng` name them too, for `render`, `csv` and `panels`; `url --gif`
  prints a link that plays, and `validate --gif` checks it as played.
  `--plays N` plays it N times, 1 to 100, and stops on the finished
  chart (0, the default, plays it forever); a file written as the
  server's body may carry `plays`. A frame may have a quarter of a
  still's pixels: past it the refusal's hint says to draw smaller or a
  still. A diagram does not play, and `--plays`, `--dpi`, `--crop` and
  `--grey` with what they do not apply to are usage errors, nothing
  sent. `--json`'s `format` is `gif` or `apng`.
- `--wrap` lays a diagram's long chain out again to `-w`, in rows,
  where `-w` alone scales the whole diagram down and its text with it
  (render, validate and url; a link carries `wrap=1`). stderr says the
  rows and the width reached, a note, with exit 0. A diagram shown at
  `-w` with its text under 8 px there is a warning from the server
  (W0135), and the line under it names `--wrap`. `--wrap` with no `-w`,
  for a chart, or with `--txt` is a usage error, and nothing is sent.
  The MCP `render_diagram` and `validate_diagram` take `wrap`, as the
  server's tools do.
- A time axis labelled in a zone. `chartshot csv --tz Europe/Berlin`
  draws each time at its instant and writes the zone into the file as
  `timeZone`, the clock the server labels the axis on, where it wrote
  each time again as the wall clock showed it, in UTC. A time with no
  zone, a `--mark`'s, and `--every`'s days, weeks and months are read
  on that clock, and `--print` writes the times on it. The hour the
  clocks go back is drawn twice, an hour apart (`02:00 to 02:59 came
  twice, and each is drawn at its own time, 1 hour apart`), and the
  hour they go forward is no gap. `render`, `validate` and `url` send a
  file's `timeZone`, `--tz` wins over it, and a link carries it as
  `tz`; the MCP `render_chart` and `validate_chart` take `timeZone`, as
  the server's tools do. `csv --over` reads this month's times on last
  month's file's clock where no `--tz` is given.
- A diagram drawn as a PNG or an SVG says how large its smallest text
  shows, in CSS pixels as drawn, on stderr (`chartshot render:
  flow.mmd: its smallest text shows at 9.1 CSS pixels`) and as
  `smallestText` in `--json`'s output, with or without `--page`. `-w`
  scales it, a pixel ratio does not, so a diagram drawn narrower than
  its own width says how far its words shrink, where only `--page`
  said a text size, and changed the layout to say it. Under `--dark`
  and `--narrow` each drawing says its own, named as its warnings are
  (`at 360 wide: its smallest text shows at 3.7 CSS pixels`). The MCP
  `render_diagram` says it too, as the server's tool does.
- Print sizes. `-w` and `-h` take a length on paper, `89mm`, `8.9cm`,
  `3.5in` or `252pt`, laid out at 96 pixels to the inch, so 12 px text
  prints at 9 pt (render, validate, url, csv and panels). `--dpi N`
  (render, and csv and panels drawing) draws a PNG at the pixel ratio
  N/96 and writes N in the PNG's pHYs chunk, where the server's PNG says
  nothing and is read as 72 dpi; at a length with no `--dpi` it says 96
  to a pixel of the ratio. An SVG drawn at a length carries it as its
  width and height. The server's ratio stops at 8, so `--dpi` past 768
  is refused, naming the SVG; a journal's 600 dpi draws, as far as the
  plan's pixels go (`-w 89mm --dpi 600` is 2100 pixels wide). `--dpr`
  and the MCP tools' `pixelRatio` take 1 to 8, where they took 1 to 3.
- `chartshot csv --type treemap` draws a table of paths and sizes, such
  as du's output with a header line added, as boxes in boxes: each path
  split at /, its box as big as its size inside its parent's, its name
  and size written on it where they fit. A row others are under is
  their total, as du's is, its own files a box of its name inside it,
  or, where some row is less than those under it, its own size; stderr
  says which. A path's rows are added up. `help csv treemap` gives the
  du call.
- `chartshot render --narrow 360` (or `360x640`) draws each file again
  at a phone's size into NAME-narrow, and with `--dark` NAME-narrow-dark
  too. Under `--html`, the `<picture>` gives a screen 480 pixels wide or
  less the narrow image, at its own width and height, as `--dark` gives
  a dark theme its own; with both, four images and their sources. The
  narrow drawing's warnings say its width.
- `chartshot csv --split` draws up to twelve panels, where four was the
  most. Past four they stand in rows, three across, or two in a canvas
  under 480 wide; `--across N` stands N in a row (`--across 4 -w 620`).
  Panels under 240 wide are small multiples: one y scale, its numbers
  left of the first column alone, the x labels under the bottom row,
  and with no `-h` the file carries the height laid out for them.
- `chartshot render --html --table --headings A,B,C` heads the table's
  columns in its own words, one for each, in order, where the headings
  it found (Name, Trend, Sum) are not what the page calls them.
- `chartshot render --dark --html --classes LIGHT,DARK` writes the two
  images, each `<img>` with its class, in place of a `<picture>`: for a
  page whose own class picks its theme, or with a light part and a dark
  one, where a `<picture>` follows the reader's system. In a table too.
- `chartshot csv --type candlestick` draws a broker's export of prices
  as candles in date order, each row's open, high, low and close, green
  up and red down. The columns are found by their headers (Open, High,
  Low, Close; Close/Last and Price too), or `-y` names them in that
  order; an Adj Close is the close only where `-y` names it so. A Volume
  column is bars in a panel under the candles, coloured as each candle.
  `--rolling 20` draws the close's 20-day mean over them, and
  `--rolling 20,50` two. stderr names the rows whose low and high do
  not hold their open and close, as `-y` in another order makes.
- `chartshot csv --low COLUMN --high COLUMN` draws each row's interval
  from two columns of the file, a confidence interval's ends: whiskers
  on bars, a band about a line. Against `--target`, each row is a point
  with its whisker, red only where all of its interval lies past the
  line: with `--type bar-horizontal --target 0`, a forest plot of an
  A/B result. `chartshot help csv interval` has it, and the guide.
- `chartshot csv --median` puts the rows of one name along x, or of a
  period with `--every`, into their middle, as `--mean` puts them into
  their mean: benchmark runs of a commit. With `--low-high`, the rows
  of one name are drawn too, as a period's are: whiskers from their
  lowest to their highest on bars, a band about a line. With `--by`, a
  long table's name beside one x on several rows is put into one by
  `--mean` or `--median`, where it was refused, with `-n`'s counts.
- `chartshot csv --every PERIOD --mean --low-high` draws each period's
  lowest and highest row about its mean: on a line, a faint band in
  the line's colour under it (two lines stacked and unseen, the space
  between filled), the axis begun at the band's foot; on bars, an error
  bar on each. Neither is in the legend, and stderr says what they are.
  Not with `--split`, nor a chart other than a line or bars.
- `chartshot csv --type waterfall` draws a column of steps up and down,
  each a bar floating from the running total to the next, green up and
  red down, each written with its sign (+30, −35), as the embedded
  example `bar-waterfall` is drawn by hand. The first row is where the
  steps start, a whole bar from 0. A total under the table (Total,
  Summe) is the closing bar, checked against the rows as any total is;
  a last row that is where the steps before it end is drawn as their
  total, and said; else a closing total is added, named in the chart's
  language. One column of numbers, at 0 and over all through. The
  default alt text says where the steps start and end.
- `chartshot render --grey` also writes NAME-grey.png beside a PNG:
  each pixel at its luminance, its alpha kept, made on this machine
  from the image the server drew (nothing more is sent), to see before
  print that no colour carries a meaning alone. `--dark`'s image gets
  its own. stdout and `--json` name both files. Refused for an SVG,
  text, and `-o -`.
- `chartshot csv --missing VALUES` reads the numbers a logger writes
  for a fault (`--missing -999,85.0`) as gaps, in every column but x,
  compared as numbers (85,0 in a German file is 85.0), and before the
  numbers are read, so a fault's 85.0 gives a column of whole numbers
  no decimal place. A note for each column says how many cells and on
  which lines, among those that come first; a value found in no cell is
  said too. `--gaps` reads only cells that are not numbers.
- `chartshot csv --mark-from COLUMN` carries a column of comments onto
  the chart: each cell with words is a mark at its row, as `--mark`
  writes one, and the column is not drawn. Comments at one place (a long
  table's names') are one mark. Words that would run into another
  mark's, or past the chart's edge, are left off, and stderr names their
  lines, the width that gives each room, and `--footnote`; a comment at
  a row not drawn is said too. Not with `--every`, `--count`, `--sum` or
  `--mean`, whose rows are put into periods or names.
- `chartshot render --dark-source FILE` draws `--dark`'s image from a
  file of its own, under the dark theme, into NAME-dark beside NAME as
  `--dark` does: a diagram with classDefs of its own for a dark ground,
  where one source drawn twice kept the light one's. It implies
  `--dark`, and `--html` prints the `<picture>` of the two. It is one
  input's: with several it is refused, as a chart paired with a diagram
  is.
- `--comment PREFIX` on `render` and on `csv` when it draws: with
  `--txt`, each line of the chart or diagram begins with PREFIX and a
  space, an empty one is PREFIX alone, and no line ends in spaces, to
  paste it into a comment in source code (`--comment '//'`, `'#'` or
  `' *'`; `--ascii` keeps it to plain ASCII). Any other format is
  refused.
- `chartshot csv --highlight` works in panels. With `--split`, a series
  named is its panel in colour and the others grey, and a name along x
  is that bar in every panel, in one colour. In a long table's panels
  (`--by` and two `-y`), a column's name is in colour in every panel,
  and a name of `--by`'s is its panel. Both were refused.
- Every chart `chartshot csv` writes says what it shows in its
  `aria.label.description`, which `render --html` and `url --markdown`
  or `--html` use as the alt text when `--alt` is not given: "Bar chart
  of revenue by region, 5 bars: highest West 42, lowest North 7." It
  gives the type, what by what and the ends of x, then each series'
  first and last number, and its low or high where that is neither,
  three series at most, in 200 characters at most. It draws nothing, in
  PNG or SVG (an SVG has it as its `aria-label`). A description from
  `--set` or one written by hand in an `--over` file is kept; one csv
  wrote in an `--over` file is left out with that file's data. A link
  it would take past 8,000 characters leaves it out, and keeps it as
  the alt text.
- `chartshot mcp`: `render_chart` and `render_diagram` take `strict`.
  With `"strict": true`, a chart or diagram the server found a warning
  in is not returned: the result is an error that lists the warnings,
  as `render --strict` writes nothing. Left out, a drawing with
  warnings comes back with them, as before: it drew, and a model told
  it failed would not use it.
- `chartshot capabilities --limits` prints each plan's limits alone, a
  chart's and a diagram's, each table under a line saying which it is,
  where before they sat among the chart types, option keys and diagram
  pages. With no key set, the anonymous plan's column is marked as the
  caller's. With `--json` it is the server's `plans` and the diagrams'
  `plans` as they came, at the same paths as in the whole answer.

### Changed

- `chartshot mcp`: `render_chart` and `validate_chart` say what an
  option is by its keys (title, legend, xAxis, yAxis and series, each
  series a type and its data) and give three bars as one that draws, as
  the server's tools now do. A host that passes a model the tools'
  descriptions alone, and not the server's instructions, left it a bare
  object whose format it had to guess.
- `chartshot help csv tiles` and the guide say that a sparkline is 240
  wide and a number tile 200, and that the same `-w` on both calls
  (`-w 240`) gives every file of a `-d` set one width, for a column of
  both that lines up.
- `chartshot csv`'s notes on stderr come in two groups after the line
  saying what was drawn: first those that say the chart may not show
  the file's numbers (a total that does not match its column, rows
  left out, cells drawn as gaps, dates read as labels, a sum of
  percents, numbers cut off by `--max`), then those on how the file was
  read and drawn. A run's dozen notes said a total that did not match
  as plainly as where the € goes. `--json`'s notes are in the same
  order; no note's words changed.
- `chartshot csv` refused for a line of the wrong length names, in the
  same refusal, each cell of its other lines that is not a number, in
  a column mostly of numbers: `line 5: 2 fields, and the header has 4;
  revenue, line 4: "3m41s" is not a number`. A short line hid a bad
  cell above it, which was said only on the next run. Still exit 3;
  with `--gaps`, such a cell is a gap and is not named.
- `chartshot mcp` answers each tool call within 9 seconds when no flag
  says otherwise, as a host that cuts a call at 10 seconds needs. A
  request gives up at what is left of the 9 (or at `--timeout`, where
  that is sooner), and a wait the server asks for is waited out only
  where it and 2 seconds to draw fit; else the answer is the server's
  refusal at once, with `try again in N s`. A call could take 30+10+30
  s before, and in a run's chat bot 47 of 150 calls were answered after
  a host's 10 s. `--within TIME` sets the time, and `--within 0` gives
  back the old waits, for a host with a longer limit. chart_reference
  out of time gives its built-in example, and says why.
- `chartshot help csv` is a first read of 2.9 KB, where it was 13 KB:
  its usage, what it does, and an index of its parts by task, each row
  naming its part and the options it takes, then one line on how to
  print the rest. The options are a part of their own, `chartshot help
  csv options`, and `chartshot help csv all` prints the whole. `help
  render`, `validate`, `url` and `panels` open the same way, each under
  1.5 KB, and `chartshot help COMMAND options` lists any command's
  options. A host that shows only the start of a command's output cut
  the help and the guide short, and the list of csv's parts at the end
  of its help went unseen.
- `chartshot skill` names its topics under its first paragraph as well
  as at its end, and `chartshot skill --all` opens with a line saying
  that it is the whole guide, not a first read, and where the short
  guide and a topic are.
- The guide and the recorded answers follow the server of 2026-12-13
  (renderer 4de4604). An option whose only series has an error is said
  to draw nothing for that reason, `draws nothing: its only series has
  an error`, and the guide's `validate` example shows it. Axis names,
  legends, tooltips, visual maps, a treemap's breadcrumb and a word
  cloud read `lineHeight` now, so the list of what the server does not
  draw yet is shorter. The MCP tools' `theme` says that a colour written
  `palette(N)` is the theme's Nth, as the server's tools say.
- A 429 from the edge in front of the server, its limit on a burst of
  more than 150 requests in 10 s from one address, is waited out as the
  server's own limit is: the edge now says `rate_limited` with a wait of
  10 s, and chartshot waits it and asks again, or under `--no-retry`
  says the edge's words with `try again in 10 s` and a link to
  chartshot's page on it (exit 7). A 429 with no code of chartshot's is
  said as a rate limit in chartshot's words, with the code
  `rate_limited`, where it was passed through as `http_429` in
  Cloudflare's words, `Error 1015: ... the website owner's
  configuration`.

### Fixed

- `chartshot csv --target --labels`, its numbers drawn as points close
  together, wrote a miss's label just under the target above its
  point, where it ran into the target's line on a slide and at 400 by
  300 (`'-0.01 pts' is drawn under series[1]'s line`, exit 4 on
  render). Such a label is written below its point where above has no
  room before the line; one further under keeps its place above.
- `chartshot csv` bars and lines over names lost every other name at
  their own size again (eight service names at 600 wide, and on a
  slide at 800), with a warning and exit 4 on render. The server now
  fits the names in the plot left once the y axis's labels have their
  room, where csv measured the plot before it; csv measures it as the
  server does, and turns the names where they would not fit flat. The
  width a note gives for them flat is the server's too (`-w 600`
  where it said `-w 550`, which the server left half of).
- Charts that each picked out one name with `csv --highlight`, put in
  one figure by `chartshot panels`, drew it in a different colour in
  each panel (blue, then orange, then green), which tells a reader they
  are different things. The bars picked out now carry the theme's first
  colour written, `palette(0)`, which draws the same as before alone
  and the same in every panel.
- `chartshot csv --over last.json` drew last month's number at the end
  of a line: a file written with `--labels` carries the line's end
  number as text (`820`), and laid over next month's CSV it was kept
  beside the new last point, 900, with exit 0. The end number is now
  the data's, as the points are: written again from the CSV whenever
  the file's line ends in one, `--labels` given or not, and the note
  says `left out last.json's data of 1 series and end number of 1
  series`. The label's colour and font stay the file's, and a label of
  one's own in a template (`{a}`) stays as it is.
- `chartshot csv --type line --min 0.05 --max 30` along a column of
  numbers (steps 0 to 3000) put the two ends on the x axis too, so most
  of a loss curve fell off the chart with exit 0. Since 0.4.1 a line
  along numbers draws them on a value axis, and `--min` and `--max`
  went on every value axis but a scatter's x. They are the values'
  alone again, as on a scatter.
- One impossible date in the x column, `2026-13-12` among 90 nights,
  turned a line along dates into bars of labels, with exit 0 and no
  word of why. `chartshot csv` now refuses it as it refuses a cell of y
  that is not a number, by its line: `line 4: date is "2026-13-12",
  which is no date, among dates` (exit 3). `--columns` names the cell
  too, where it named the column's first good date as one that was not
  a number. A column of no real date (`2025-26`, a fiscal year) is
  labels as before.
- `chartshot csv --limit 2,8 --mark START/END=outage` drew the outage
  and lost the limit's band between 2 and 8, with exit 0: the series
  carried two `markArea` keys, and the second won. The outage is now
  added to the limit's band, with its own colour and name, as a line of
  `--mark`'s is added to the limit's lines.
- `chartshot csv --rolling N` drew a series' mean past its last number:
  a training run that stopped at step 2370 had a mean of its last few
  losses drawn on to step 2600, since a gap is left out of a window's
  mean. A mean now ends where its series ends, and a series that
  starts late has no mean for its own first N-1 rows, as the table's
  first N-1 have none.
- `chartshot csv -y Ausgaben --limit Plan --print` printed the lines
  drawn for the chart's sake as columns: an unnamed `series 2`, the
  plan again, and the plan as its 22 band ends from -0.5 to 10.5,
  summed to twice the plan, beside an empty column for the legend's
  swatch. The table now has a column for the plan, a row a month, as
  `-y Ausgaben,Plan --print` has; so with `--target COLUMN`, and bars
  along y. Under `--rolling` the numbers drawn faint behind the mean
  are headed as the column is (`loss`), not `loss (3-point mean) [2]`.
- `chartshot csv -y Umsatz,Kosten --by Region --print` headed its
  columns `Umsatz, Kosten, Umsatz [3], Kosten [4]`, and which region
  `[3]` was said nowhere. Each is now headed with its panel's name
  first, `Nord Umsatz`, `Süd Umsatz`.
- A `--footnote` long enough to wrap lost its second line at the
  bottom edge, and the server warned that it ran past it (exit 4 under
  `--strict`): one text of two lines held by its bottom is placed as if
  one line tall. Each line is now a text of its own, the last 8 pixels
  over the edge and each before it a line higher, and `--over` reads a
  file of either kind as one footnote.
- A number tile under `--scale gateway=5` said in its alternative text
  `gateway: 13,232,585, the sum of its 288 rows`, five times the sum
  of the file's cells. It now says `..., each multiplied by 5`.
- `chartshot csv --count --name count=People` named the bars People
  and left the title `count by role`, and under `--title` the y axis
  `count`. Both now say People; so for `--share --name share=...`.
- `chartshot csv --labels` wrote each cell to every digit it had:
  `1,234.5678`, `987.12345` and `456.7` on three bars. A chart's
  labels are now of one precision where the cells have more than a
  label needs: four figures of the largest number, as an axis rounds
  to its step, written alike (`1,234.57`, `987.12`, `456.70`). Never
  under two places where the cells have them, so an amount keeps its
  cents, and a place more while two numbers would read alike, so
  `99.999` and `99.995` stay apart. Numbers of few places are written
  as before.
- `chartshot panels` gave a chart with no grid the server's, 65 pixels
  over the plot and 80 under it, in any cell: in a cell 125 high that
  left no plot, the lines flat and the labels on each other, and the
  note blamed the file's grid. Where the server's leaves less than half
  the cell, panels now lays the grid out for the cell, with room for
  the chart's title and legend and the axes' labels inside it, and
  says so.
- `chartshot csv --tz Europe/Berlin` across the night the clocks go
  back drew the hour that comes twice as a sawtooth: both 02:00 to
  02:59 hours stood at the same places along x, and putting the rows in
  date order interleaved them minute by minute. Each time is now drawn
  at its instant, so the two hours stand an hour apart, in order, and a
  spring night has no empty hour (see `--tz` under Added); two rows the
  clock showed at one time are no longer said to be rows to sum or
  average into one.
- The legend's entry for the bars past `--target` or `--limit` (`spend
  > plan`) was paler than the red bars it names, drawn at a scatter's
  0.8 opacity. It is as red as they are.
- `chartshot csv --print` read less as the chart does: with `-n`, each
  name's `n = 68` went on a line of its own and broke every row in two
  (now `dev (n = 68)`); months along a time axis were written as their
  first days, `2026-01-01`, where the chart says Jan (now `2026-01`,
  and a year `2026`); and a Likert chart's summary added up and
  averaged shares of different questions. Its summary is now each
  answer's least and greatest share and where, in the text and in
  `--json`.
- A render refused for needing more than 256 MB said only `draw fewer
  points`, where the memory is the image's size. The hint now says a
  smaller image or a lower `--dpr` or `--dpi`, in the CLI, the MCP tools
  and the skill. A figure of four panels was refused at 4110 by 1649
  however few its points, when each grid took a plane the image's size;
  the server now draws a figure of many grids in what one grid takes.
- `chartshot csv --slide -w 640 -h 540` said the chart was laid out for
  800 by 450, where the file carries 640 by 540. It says 640 by 540.
- A line with `--limit 2,8`, its axis taken under the range's low end
  to 0, was still said to run about its numbers, not from 0, with
  `--from-zero` named. The note is left out where the axis starts at 0
  after all.
- `chartshot csv --type heatmap` of hours left out the hours no row
  has, so 9, 10, 14 stood side by side and a gap in the day read as
  none. Whole numbers along an axis keep each one between the least and
  the most, its cells 0 for a `--count` and empty otherwise. stderr
  names the days in the order they are drawn, Mon to Sun, where it
  named them as the file met them.
- A sankey whose first names had no room left of their bars said
  `-w 800 or wider has it`, which held only for `csv`: where the names
  go is written in the file, and `render -w 800` drew it wider with
  them still on the bands. The note now names the width it was laid
  out for and says it is csv's `-w`.
- `chartshot csv -n` put the x axis's name on the second line of the
  names along x, `n = 55`, and with `--slide` flush under it. Its gap
  now counts each name's lines.
- `chartshot url --html` of a diagram, with a key whose plan draws no
  watermark, gave the height drawn with the key: 259 for a link a
  reader's browser draws 277 high, its watermark a strip under it. The
  diagram is measured as its link draws, with no key. Where this
  machine's own keyless quota is spent, the size drawn with the key is
  taken.
- `chartshot help url` said a link past 8000 characters exits 6, where
  one is first sent as base64url, which is shorter, and refused only
  past 8000 that way too, as the guide says. `--dpr`'s help gives its
  range.
- Advice and refusals name a way that works. A series a tenth of
  another is no longer said to read as flat on `--log y`, where it does
  not. Under `--rolling`, which refuses `--split`, the note offers two
  charts, by the file's column names (it named `-y loss (2-day mean)`).
  `--labels` on a sankey says to leave it out, and `render --crop` with
  `--dark` names `--theme dark` and `--bg`, which draw the dark one
  alone.
- Fewer notes said again. `chartshot csv --title` no longer offers
  `--name` once it was given; several `--ratio`s are said in one line,
  where each had its own; and `chartshot render` of several files under
  `--style` says once which files keep which of their own keys
  (`a.json, b.json and 10 more keep their own title.left`), where it
  said so for each.
- `chartshot mcp`: a tool call that fails is a line on stderr, the
  host's log, as well as the model's answer; a 429 or a server out of
  reach left the log empty. `render_diagram`'s line on its image gave
  the image's pixels where `render_chart`'s gives the size asked for: at
  pixelRatio 2 both say `drawn at 600 by 400, pixel ratio 2, an image of
  1200 by 800 pixels`.

## [0.4.2] - 2026-12-13

### Added

- `chartshot render flow.mmd --page a4-landscape` prints a diagram on
  a page: `letter`, `legal`, `tabloid`, `a3`, `a4` or `a5`, each
  `-landscape` or `-portrait`, `slide` or `slide-4:3`, or a box, as
  `6.5x9in` or `160x100mm`. It is drawn at its own size or smaller to
  fit, never larger, a long chain wrapped to the page's shape first;
  stderr says `printed at 357 by 286.5 pt (100% of its size), its
  smallest text 12 pt`, and `--json`'s output carries it as `printed`.
  Text printed under 6 pt is a warning at the label that is smallest,
  so `validate --page` tells before a PDF does. `--legend` draws a row
  under a flowchart of each role it names: the classes `external`,
  `topic`, `compute`, `store` and `broken` (`api[API]:::compute`), which
  need no `classDef`. Both are an image's, refused with a chart or with
  `--txt`, which the server would draw without a word of them; `url`
  puts them in the link, and `chartshot mcp`'s `render_diagram` and
  `validate_diagram` take `page` and `legend`.
- `chartshot render flow.mmd --shape 16:9` wraps a diagram's long chain
  into rows, or columns, toward a shape, its width to its height: `16:9`
  for a slide, `11:8.5` for a page on its side, or one number. A
  pipeline bound for a PDF took three layouts by hand (top to bottom at
  1 to 2.4, left to right at 9 to 1) to reach a shape a page holds. It
  is for a flowchart, a class, state, ER or requirement diagram drawn as
  a PNG or an SVG; `validate` checks it and `url` puts it in the link.
  The shape reached is a line on stderr and in `--json`'s `notes`
  (`wrapped into 4 rows: drawn 1.25 to 1, where 1.78 to 1 was asked`),
  with exit 0, under `--strict` too: the wrap is what was asked. A
  diagram the server leaves whole is a warning that says why, and a
  shape it does not read is refused in its words. The server sends the
  shape reached as a note, beside its warnings and counted in none of
  them, and any note it sends is said the same way. `chartshot mcp`'s
  `render_diagram` and `validate_diagram` take `shape` too, and say the
  shape reached on a line after their own (`note: wrapped into 4 rows:
  ... (W0132)`).
- `chartshot panels FILE FILE...` lays several charts side by side as
  one figure, in one option: `chartshot panels sales.json costs.json
  mix.json --title "Q3" -o q3.png`. Each file is a chart as csv, an
  example or a hand wrote it, of any kind, moved into a cell of a grid
  (`--across`; `-w` and `-h` for the figure's size, and else each cell
  as large as its file is drawn alone; `--gap`). By hand such a figure
  is options built and scripts patched over and over, most of it grid
  arithmetic, where `csv --split` lays out only one table's series. Every place a chart names is
  written in the figure's pixels, and a part that names none is given
  the place the server gives one by itself, so a chart is drawn in its
  cell as it is alone; what the server lays out against an image's
  edges (a grid's labels kept inside it, a long legend's rows, the
  lines of a centred title) is laid out against the cell's; axes,
  series and colour scales count from the
  figure's; a file's own `color` list is written on its series; and
  one legend stands for the figure where every chart has the same
  names in the same colours. What is written is the server's body with
  the figure's size, and `-o` naming an image draws it in the call.
  A file with a timeline or a slider, or a part whose place is not
  known (a chord, a word cloud), is refused with what to give it.
- `chartshot csv` reads a table that is not a CSV: JSON (a list of
  objects, a row each; a list of lists under a header; an object whose
  one list is either, as an API's `{"data": [...]}`), an object a line
  (NDJSON), a Markdown table, and columns lined up with spaces as a
  terminal prints them. Each otherwise took a script to turn it into a
  CSV first. stderr says what the file was read as, and every option works
  on it as on a CSV; JSON with no table in it is refused by name.
- `chartshot render --crop X,Y,W,H` writes one region of the PNG, in the
  chart's pixels from its top left: `--crop 300,0,300,120 --dpr 3` is
  the top right of a 600 by 400 chart, large enough to read a legend or
  an axis's labels. Checking a drawing otherwise meant cutting the PNG
  with a tool of one's own. It is cut on this machine from
  the image the server drew, of a chart or a diagram; a box past an
  edge ends there, and `--json` reports the region's size.
- `chartshot csv --print` prints the table a chart would draw and draws
  nothing: a row for each place along x and a column a series, after
  `--count`, `--sum`, `--mean`, `--by`, `--every`, `--ratio`, `--top`
  and `--rolling` have made them, then a line for each column with how
  many numbers it holds, the least and the largest and where, their sum
  and mean, the first and the last. A script to count, average or rank
  a CSV's rows was the usual step before a chart was chosen; csv did that work already and only drew it. A survey's
  shares (`--type likert`), a heatmap's cells and a sankey's flows print
  too. `--json` has every row under `table`; the text leaves out the
  middle of a table past 200 rows. No network.
- `--set PATH=VALUE` on `csv`, `render`, `validate` and `url` puts one
  key into the option before it is written or sent: `--set
  title.text=Sales`, `--set series[].smooth=true` for each of a list,
  `--set grid[0].top=118` for one by its place, `--set
  series[pro].lineStyle.width=4` for the entry of that name. One to
  three keys of an option csv had made were otherwise changed with a
  `jq` program or a script each time (a panel's top, a sankey's node
  gap, one bar's colour). The value is JSON where it reads as JSON and else the
  text as it stands; a key that is not there is added, and a list entry
  that is not there is refused with what the list has. `--set` again
  sets more, and csv's file is written as csv writes it, the set keys
  in it.
- The guide's loop (`chartshot skill`) opens with a CSV drawn in one
  call from stdin, and lists what stands in place of a script: `csv
  --print` for what a table says, `--set` for a key of an option,
  `--every`, `--ratio` and `--top` for rows reshaped.
- `chartshot csv` draws the chart in the one call: `chartshot csv
  sales.csv -o sales.png` (or `.svg`) sends the option it makes to the
  server as `render` does and writes the image, and `--txt` or `--ansi`
  prints it as text, to stdout or to `-o`'s `.txt` or `.ansi`. It
  refused an `-o` that named an image and said to run `render` after,
  two commands and a file between for the plainest chart, and scripts
  were written around the pair. `--theme`, `--bg`, `--strict`,
  `--cols`, `--rows`, `--ascii`, `--timeout` and `--no-retry` are
  render's; `-w`, `-h`, `--dpr` and `--locale` are the size and
  language it is drawn in. stderr has csv's notes and then the
  server's warnings, and the exit is render's. The option is not kept:
  `-o chart.json` writes it as before, with no network.
- chartshot says when a newer release is out. 0.3.2 stayed in use
  while 0.4.1 was out, and its built-in guide gave a limit the
  server had since raised fourfold. Once the server names the current
  release (in a header of each answer), a line on stderr says so once
  a day, `chartshot 0.4.1 is out, and this is 0.3.2: brew upgrade
  chartshot`, with the upgrade for the way it was installed (Homebrew,
  Scoop, `go install`, or the release page). `--json` has the `newer`
  field instead, `chartshot skill` opens its guide by saying it is an
  older release's, and `chartshot version` says it each time. No
  request is added: the release comes with answers the run asked for,
  and is kept in the cache directory. A build that is no release says
  nothing.
- `chartshot skill diagram` ends with the release of Mermaid the server
  reads a source as (12.4.1) and each place it draws otherwise on
  purpose, so that a difference reads as a choice and anything else as
  a bug. Mermaid's own rule (a subgraph's `direction` is passed over
  when a node in it links outside it) was taken for chartshot's. The
  topic asks the server as `capabilities` does, kept an hour, and
  without an answer in 5 seconds prints its own text alone, which
  points at `capabilities`. No other topic asks.

### Changed

- `chartshot csv --type sankey` writes a name that gives out more than
  reaches it between the two, in the flows' direction: `420,000 →
  checkout → 605,000`, where `checkout  420,000 → 605,000` put the two
  numbers side by side, which read as growth. Its bands are drawn at
  half opacity, where at 0.35 they were all but lost under `--dark`
  (blue 1.36:1 on the dark ground, 1.63:1 now); a light chart is a
  little heavier. The names over their bands are left as they are: the
  server draws a halo round each.
- `chartshot csv --limit 8` (a number, or a range such as `2,8`) or
  `--target 99.9` along a log of dates draws the line itself red past
  the limit, beside the red bands it had. Under `--dark` a band was
  all but unseen on the ground, and over noise about the limit 87 bands
  read as a barcode where the line's colour reads. The bands stay, for
  when each stretch began and ended. A column of limits keeps its bands
  alone: it has no one edge for the line's colour to change at. The
  line's blue is named in the option by its place, `palette(0)`, so
  under `--dark` it is the dark theme's brighter `#1772ff`.
- Where `chartshot csv` names a colour of the palette (a sankey's
  branches and `--highlight`'s names on one, a line within `--limit`),
  it writes `palette(N)`, which the server draws as the Nth colour of
  the theme it draws in. A `.json` drawn by `render --dark` or `url
  --dark` gets the dark theme's lifted hues there, where a colour
  written out won over the theme: a line's blue within a limit was
  3.1:1 on the dark ground, and is 4.4:1. Drawn in one call with
  `--theme` naming another theme (`vivid`, `paper` and the rest, whose
  palettes are their own, three of them red first), csv writes the
  colours out as before, so a line within a limit never draws as red
  as the part past it. The guide says how to name one: `palette(0)`.
- `chartshot csv --split` with no `-h` draws its stack of panels at the
  height it lays them out for, and its file carries that height beside
  the option (`"height": 700` for three), as a file written with `-w`
  carries its width. At the default 400 high each panel's name sat
  under the line of the panel above, and the one call exited 4 while
  its own stderr said `-h 700`. stderr now says `3 panels: laid out 700
  high, for room in each`. A `-h` given is still the caller's, with the
  note where it is short: `-h 400` draws the old picture. The width
  stays the default or `-w`'s, and an `--over` file's height gives way
  to the stack's, as it does to `--slide`'s size.
- `chartshot capabilities` prints a list of sentences a line each, as
  the diagrams' `differences`, which ran together joined by commas.
- The guide's warnings name the ones the server now gives: text a
  series' line runs through, labels cut short or left out for want of
  room (a pie's beside it, a treemap's in its tiles), a mark's label
  wider than its pin, and a mark's number between two categories,
  rounded to one. A render that was clean can now exit 4, or 5 under
  `--strict`. `csv` draws three of them, each below the size it lays a
  chart out for: a stack of `--split` panels drawn shorter than csv
  says to draw it has a panel's name under the line of the panel above
  (three panels at the default 400 pixels high among them, where csv
  says `-h 700`); a pie's labels are cut short at 400 by 300 and
  smaller; and `--target --labels` at 400 by 300 puts a label under the
  target's line. A series with no axes to stand on is no longer drawn,
  so its chart also "draws nothing": `validate` says `not ok, 2 errors,
  1 warning` where it said `not ok, 2 errors`.
- The guide says how to shade whole categories under a line (a
  `markArea` on a bar series added for it, with `"data": []`: on the
  line itself the band runs from point to point), and that a scatter's
  labels draw at their points' 0.8 opacity unless `itemStyle.opacity`
  is 1.
- The built-in examples, the ones chartshot falls back on when it
  cannot ask the server, are the server's of 2026-12-13. Six are new:
  `dashboard` (several charts in one image), `bar-departments`,
  `heatmap-matrix` (a confusion matrix), `heatmap-returns`, `line-log`
  and `line-roc`. Three of the old copies had begun to warn: the
  timeline's and the treemap's diagrams of text too pale on its fill,
  which their sources now set colours for, and `line-annotated` of a
  label on its own line.

### Fixed

- `chartshot csv --print` wrote one row for a name that is drawn twice,
  the later over the earlier: four bars of two names printed as two
  rows, `n 2` and a sum of 15 where the chart draws 27, under a note on
  stderr that each row is drawn as its own. The same went for a slice's
  name on two slices, two points of a scatter at one x and a date on
  two lines of a file. The table now has a row for each point drawn, in
  `--json`'s `table` too, so its counts and sums are the chart's.
- `chartshot csv --sum` and `--mean` refused a file whose names repeat
  with "no cell of svc is on two rows" when another column could have
  been a long table's names (a row for each service and day): csv took
  that column as `--by` by itself, which left each name one row and
  nothing to add up. With `--sum` or `--mean` and no `--by`, a name on
  several rows is rows to put into one, and no such column is looked
  for; `--every` still finds it. With `--by` given, the refusal says
  that `--by` left each name one row and to leave it out.
- `chartshot csv --limit 100,200` wrote both of a range's labels over
  their lines, so the low end's, `limit 100`, stood inside the range
  where the line runs: on a latency of 120 to 376 ms at 400 by 300, and
  on a slide, it was drawn on the line, and the server warned. The low
  end's label is now under its line, outside the range as the high
  end's is, unless the low end is at the axis's bottom or within half a
  step of it (`--limit 0,200`), where under it would be on the axis's
  labels; it stays over its line there, as before.

## [0.4.1] - 2026-12-11

### Added

- `chartshot csv` reads dates written with slashes, `11/30/2026` or
  `30/11/2026`, month or day first as the column's own cells say (a
  number past 12 is no month), and says which on stderr: a broker's
  export was drawn as labels in the file's order, newest first, so a
  rise read as a fall. They are drawn in date order on a time axis as
  any dates are, with a time of day after them (`4:05 PM` too), and
  `--mark` takes them as the file writes them. Where no cell says,
  `--dates month-first` or `day-first` reads them, and until then they
  are labels and stderr says how. `--columns` reads them the same way.
- `chartshot render --txt` draws a chart as text, as it did a diagram:
  bars and areas as patterns, lines in braille, points as markers, each
  told apart in the legend, to stdout with no `-o`, or to `-o`'s `.txt`.
  `--ansi` draws it in 24-bit colour for a terminal (`.ansi`). `--cols`
  is its width (40 to 200, 80), `--rows` its height (kept to `-w` by
  `-h` when not given), and `--ascii` keeps `--txt` to plain ASCII.
  Text leaves turned labels out with a warning, so a chart clean as a
  PNG can exit 4 as text: `validate --txt` (or `--ansi`) says so before
  it is drawn. `url --txt` and `--ansi` link to a chart as text, for
  `curl`. A body file takes `columns`, `rows` and `ascii` beside its
  option, as the server's does, and `--json` carries the text as
  `chart`, and a text file's `columns` and `rows` in `outputs`.
- `chartshot mcp`'s `render_chart` takes `format` `txt`, with `columns`,
  `rows` and `ascii`, and answers the chart as text and a note of its
  size, in the server's own words; `validate_chart` takes them too.
- `chartshot csv -d` writes `DIR/order.txt` beside its sparklines and
  tiles, the columns in the CSV's order, and `render --html --table`
  keeps that order for their rows, where `DIR/*.json` gave the
  alphabet's (stderr says when it moved a row; edit the file for
  another). The table has a row of headings: `Name`, then `Trend` for
  csv's sparklines (else `Chart`) and `Sum`, `Mean` or `Newest` for its
  tiles (else `Number`).
- Each sparkline and tile csv writes says what it shows in its option's
  `aria` description, which the image draws nothing of, and `render
  --html` and `url` take an image's alt text from it before its title:
  `gateway: 13,232,585, the sum of its 288 rows`, where the tile writes
  `13.2M`.
- `chartshot csv --scale COLUMN=FACTOR` multiplies a column as it is
  read: `--scale requests_per_min=5` for a rate a minute in rows 5
  minutes apart. Where a tile, `--every` or `--sum` adds up a column
  named for a rate (`per_min`, `/s`, `rps`), stderr says so and gives
  the factor from the rows' dates; and where it adds up percents, that
  a sum of them is none. A tile had written a fifth of a day's
  requests, and only a second CSV made by a script fixed it.
- `chartshot csv --type likert --totals` writes each side's total at
  its end of every bar, `57%` against and `30%` for in the side's
  colour, the middle answer in neither: the audience added the parts
  up. With `--sort`, stderr says what it orders by, the share for less
  the share against, as the help now does.
- `chartshot csv --mean -n` writes under each name along x how many
  rows its mean is of, `n = 12`, one for each series where they
  differ: a mean by a group showed no n, and counts typed into a
  subtitle went stale. A mark is found by the name alone.
- `chartshot csv` checks the total it leaves out under an export's rows
  against what the column's cells add up to, to the places the total
  is written to, and says where they differ and by how much, naming a
  cell drawn as a gap that may hold it (`line 3's n.v.`). A total over
  its cells was otherwise found only with a script of one's own. A row
  named Total that holds the mean is left as it is.
- `chartshot csv` draws a column named for percents (`uptime_pct`,
  `error_percent`, `Share (%)`) in %, where its cells carry no unit,
  and stderr says so: one drawn as plain numbers had to be drawn
  again with `--unit %`. `--unit` names another. A miss between
  percents under `--target` or `--limit` is written in points,
  `-0.28 pts`, where `-0.28%` read as a change of 0.28 percent.
- `chartshot csv --max` and `--min` set the value axis's ends, every
  panel's: `--max 10` for the means of a score out of 10, which drew on
  an axis that ended at the largest. stderr names a number past either,
  as the axis cuts it off. Under bars `--min` is 0 or under, as a bar's
  length is its number from 0, and a pie, a sankey, a Likert chart and
  a tile have none to set.
- `chartshot csv` draws a long table's two to four columns of numbers,
  `--by Region -y Umsatz,Kosten`, as a panel for each name with each
  column a series in it, one colour and one legend entry for all
  panels. It was refused ("give -y one of them"), and revenue and costs
  by region took two calls and a layout by hand. Up to four names, as
  lines or bars; stderr says when the columns are in units unlike.
- `chartshot csv --split` lays its panels side by side, four two by
  two, where the canvas csv lays them out for (`-w` and `-h`, or
  `--slide`'s 800 by 450) is too short for them stacked and at least
  4:3: three stacked panels asked `-h 700`, which is no slide's shape.
  Where the names along x have no room side by side, or no size is
  given, the panels stack as before, and stderr names the `-w` and `-h`
  that lay them side by side. `--slide` with panels now carries 800 by
  450 in place of a taller size.
- `chartshot csv --split` starts each panel's y axis name at its line,
  so a name longer than about twice the left the panels share no longer
  pulls its panel's plot right of the others; bars of one name line up
  down the page again, and render no longer warns of a panel's edge.
- `chartshot csv` says `--type sankey` where a long table's names both
  start rows and end them, as a table of flows does, and no `--type` was
  given: such a table was drawn as bars of a series for each name, most
  of them empty.
- `chartshot csv` puts the grid lower by a row for each row a legend of
  many names wraps onto at the width it lays the chart out for; eight
  names under a title ran onto a second row, over the y axis's top
  number, and render warned.
- `chartshot csv --type stacked-bars --labels` leaves off the number of
  a part too short for a line of text at the height it lays the chart
  out for, and says how many, and the height with room for each where
  one has. Such a number spilled over the part above it and its number,
  or under the bar over the name along x, and render warned.
- `chartshot csv --labels` writes the number of a bar below 0 under its
  end, as a bar above 0 has its number over its end. It was at the
  axis's line, away from its bar, and a `--split` panel of bars all
  below 0 wrote every number over the panel's name. Where the end has no
  room for it above the axis's lowest number, the number is inside the
  end.
- `chartshot csv` leaves off the numbers it writes unasked on one series
  of horizontal bars where they would run into each other at the height
  it lays the chart out for, and writes `--labels`' numbers on bars where
  they fit (`labelLayout.hideOverlap`); stderr says so, and the size that
  has room for each. 26 rows at 400 high, or 26 bars at 400 wide, ran
  their numbers together, and render warned of each pair.
- `chartshot csv --mark` shades the place of the bar or point it marks,
  and names it over it, where `--labels` writes each bar's number or
  `--labels all` each point's: its line ran through the numbers there,
  drawn over them, and render warned. The place runs half the way to the
  bar on each side, or from the grid's edge at the first and last; under
  `--every`, a date marks the period it is in.
- `chartshot csv` turns the names along x under bars, 30°, 45° or
  upright, where they do not fit flat at the width it lays the chart out
  for (`-w`, `--slide`'s 800, or the server's 600): eight services at
  400 wide lost four of their names, and render warned. It measures them
  as the server does, so names that fit flat stay flat, and names their
  neighbours give away (with a digit, or a month's) are left as the
  server draws them. stderr says when it turns them, and where even
  upright they have no room, the width that has.

### Changed

- `csv --highlight` draws the rest in a darker grey, still seen partly
  through: 3 to 1 against a white page where it was under 2 to 1, with
  less of the gridlines showing through the bars, and on a dark page
  still behind the colour it sets off.
- `chartshot csv` labels a time axis of a week or less, of days or of
  times over three days or more, by weekday, `Mon 30`, `Tue 1`, and
  names the axis for its dates, `30 Nov – 6 Dec 2026` (`7–13 Dec 2026`
  within a month, the months in `--locale`'s language), where it read
  `30, Dec, 2` and a run put Friday in its title by hand. In `--split`'s
  panels, whose axis has no name, a week reads `30 Nov`, `1 Dec`. A
  week's sums (`--every week`) keep the server's labels.
- `chartshot help csv` opens with the usual chart, `-x`, `-y`,
  `--title` and `-o` in one command, then a table of what else it does
  by task (a survey, tiles, flows, marks, panels and more) with the
  options each takes, before the forty options in name order. A test
  holds the table to the headings below it.
- The README shows a status page of small images in three commands:
  `csv --type sparkline -d`, `csv --type number -d` and `render --html
  --table`, which it named nowhere before.
- `chartshot csv` writes no colour list, so a chart drawn with `--theme
  dark` (or `render --dark`) takes the dark theme's palette: the site's
  hues lifted for a dark ground, where its first blue was hard to see on
  one. A list in the option wins over the theme, so before this every
  csv chart kept the light colours in the dark. Light charts are drawn
  as before, as the default theme draws the same palette. A sankey
  still names its colours, to leave the red out.

  `--theme` names a palette for csv's charts now: `--theme pastel` and
  the others recolour one, where before they changed only its text and
  ground.

  `--highlight` greys the series, bars or slices it does not name and
  leaves the named ones in the theme's colours. A series picked out
  takes the palette's first colour, where it kept its own: with two
  named, the first and second.

- The guide (`chartshot skill choose`) says to leave the option's
  `color` out, for the same reason, and to grey the rest of a chart
  without colouring the part picked out.

- The guide's warnings name the ones the server now gives: text under a
  mark's line or pin, a radar or another shape past an edge, category
  names a crowded axis leaves out, 0 or less on a log axis, and a
  placeholder drawn as written (`{d}` on a bar). A render that was clean
  can now exit 4, or 5 under `--strict`. `csv` draws two of them:
  bars of eight names or so at 400 pixels wide, or in panels at
  `--slide`, show only every other name, and `--labels` with `--mark`
  puts the mark's line through the marked bar's number. Each was drawn
  so before, without a word; `-w` wider, or `--labels` left off, clears
  them.

- The help and the guide say what was looked for there: `help csv` lists
  `--dpr` among the settings the file carries, and says `--highlight`
  picks out a sankey's names and their flows; `help render` and `skill
  diagram` say a diagram as text ends with the mark; and `skill render`
  gives a README's light and dark images as files as one `render -d
  --dark --html`, where it said to draw the dark one again and write
  the `<picture>` by hand.

### Fixed

- `chartshot mcp` drops every call still waiting its turn when the
  session ends. One could start in that moment, where the calls under
  way had ended and the one next in line had not yet been told, or was
  read just then: it ran its tool with nobody left to answer.
- `csv --split` no longer calls a `-h` short that has room: two titled
  panels need 502 pixels and are laid out for 550, the next fifty, and
  `-h 540` was said to crowd them. The note is for a height under what
  they need, and a canvas that has it keeps them in a stack.
- `chartshot render`, `validate` and `url` send the option compact,
  with no space between its parts (a string's own kept), as a link
  already had it: the server's 16 KB counted the file's indenting, so
  420 points indented by 4 were refused at 17,761 bytes, and their
  5,029 bytes compact draw. `csv` and `thin` give the compact size, and
  `thin` cuts nothing of an option that fits written so. `chartshot
  mcp`'s tools send theirs compact too.
- `chartshot csv` finds a name with a comma in it, as a spreadsheet
  writes `"Boise, ID"` in a header or a cell, given to `-y`,
  `--highlight`, `--order`, `--name`, `--mark`, `--scale` and
  `--ratio`: each split its value at every comma, so `--highlight
  "Boise, ID"` looked for `Boise` and was refused with what was typed
  as the suggestion. A value is read against the file's own names, so
  nothing need be quoted, and such names go in a list after commas as
  others do (`-y "Boise, ID,Detroit, MI"`). A name mistyped is still
  split, and the suggestion says to give it whole.
- `chartshot mcp`'s `render_chart` answers an option with an error in
  it, or one that draws nothing, as a tool error (`isError`) with the
  server's findings and no image: it sent a blank picture as a success,
  which a host shows the user and does not hand back to the model, and
  said "the chart draws" of it. A chart with warnings alone is drawn as
  before. `validate_chart`, `render` and `validate` no longer say "the
  chart draws" of either: an option with an error "is not drawn as
  asked", and one with nothing to draw "draws nothing".
- The guide says how an `errorBar` is written (`[low, high]` pairs along
  the value axis, on bars, lines and scatters), works out a print size
  (174 mm at 300 dpi is `-w 685 --dpr 3`, its 12 px text 8.6 pt), and
  lists `-d`, `--dark` and `--dark-bg` for diagrams.
- The guide says how several charts go in one image (a list of grids,
  each axis and series naming its own, a gauge or a pie placed by its
  centre, headings as a list of titles, a big number as graphic text);
  how an option written as JavaScript is brought over (JSON, a template
  or a point's own text for a formatter function, graphic shapes for a
  custom series, a tile map for a map); and that Mermaid's init line,
  front matter config and a gantt's `excludes`, `todayMarker`, `crit`
  and `milestone` are taken as written.
- `csv --type heatmap` colours a cell for each number, its key under
  it: from 0, or red and blue about 0 where the numbers lie both sides.
  A file that is the grid (a cohort's weeks, a confusion matrix) is
  drawn as it reads; a long table with `-x` along the bottom and
  `--by`'s names up the side, days and months in their order, its
  numbers from `-y` or `--count`. A blank cell is none; `--labels`
  writes each cell's number, `--share` each row's as percents, and
  `--max`/`--min` set the scale's ends. `--share` keeps a blank cell
  blank, where it was written 0.
- `chartshot csv` turns the names along x under a line as it does under
  bars, where they do not fit flat at the width it lays the chart out
  for: the server leaves out names under any series now, and warns, and
  a line over eight service names at 400 wide lost five. Turned, each
  stands in the middle of its share as a bar's does, and stderr names
  the width that has room for them flat. A long first name is turned
  further where it would take the plot's width, and in `--split`'s
  panels, under bars too, where it would reach past their left edge
  (the server moved the bottom panel's edge, and warned).
- In step with the server as deployed on 2026-12-11. Without an account
  an option may be 64 KB and 40,000 values, where it was 16 KB and
  10,000: `csv`'s and `thin`'s size notes, the size `thin` cuts to, the
  guide's limits and the `render_chart` tool's description say so. A
  chart's PNG draws Japanese, Chinese and Korean now, so the guide and
  `help validate` name emoji and Arabic as what its fonts lack (a
  diagram's PNG still draws CJK as boxes). The server titles a diagram
  past its size "The diagram is too large" itself, and its MCP tools
  say what the CLI's do, word for word.
- `csv --type sankey` colours a sankey by its branches, and draws a
  tree in its order. A colour a name told names apart and no more: three
  alike fell in different branches, and a budget's items were drawn
  between another part's, their bands crossing. Now a name that flows
  from nowhere begins a branch, and a name reached from one name alone
  has its colour, as has the flow into it; the one name all flows leave
  is grey, its children the branches. A name reached from several is
  grey, the flows into it their sources', and branches begin again after
  it where a colour is left unused for each: a colour used twice read
  as one branch, so else those names are grey, and stderr says so. Flows
  that are a tree (no name reached from two) are written in its order,
  each name's children under it, with `layoutIterations` 0, which keeps
  it. The option has no `color` list, each name and flow its own colour;
  `--highlight` is as it was.
- `chartshot render`, `validate` and `url` take `--style FILE`: one look
  for a set of charts written by hand, an option or a part of one laid
  under each chart as it is sent (a link carries it). It fills in what
  a chart leaves out, its colours, text sizes, grid and title placement;
  a key the chart sets stays the chart's, so one of the set may differ,
  and stderr names each such key, `b.json keeps its own color and
  title.left, where house.json's differs`. Its colours, background,
  `textStyle` and `graphic` (by `id`, a source line's place under each
  chart's words) go to every chart, and the rest to a chart that has
  that part: an axis's style gives a pie no axis. A `series` entry with
  a `name` is that series' in any chart, one with a `type` alone every
  series' of the type, and one with neither every series'. A style has
  no data, and one that is the server's body gives its settings where
  no flag or chart's file does. A house style over a set was otherwise
  kept with a script of shared constants.
- `render --html --src DIR` names each image in its tag as a page
  finds it, `DIR` and the file's name, in place of the path it was
  written to: `--src .` for a page in `-d`'s own directory, where the
  path named that directory again, and `--src /img/charts` for a site
  that serves the images from there.
- `render --changed` skips an image drawn from just what would be sent
  now (the option or source and every setting that changes the image),
  by a hash of it kept beside the images in `.chartshot-drawn.json`.
  By file time alone, a fresh checkout, every file's time the
  checkout's, redrew all or nothing, so a CI build could not use it.
  With no record of an image it goes by file time as before, and
  records it; stderr says which were skipped which way, and `--json`'s
  input rows carry `why`.
- `csv --top N` keeps the N largest series by their sum and adds the
  rest, row by row, into one named Other in the chart's language
  (`Sonstige` with `--locale de`); with one series of bars or a pie,
  the N largest names along x, Other last. stderr names what went into
  it, `--highlight Other` names it in any language, and one left over
  is drawn as itself. The notes on too many series and slices now name
  it, where they said to fold the smallest by hand.
- `csv --rolling N` draws each series as the mean of its row and the
  N-1 before it, named for it (`visits (7-day mean)`, or a 4-week or a
  7-point mean as the rows are apart), with the numbers themselves thin
  and faint behind it in its colour. The first N-1 rows have no mean. It
  draws a line, and is refused with `--target`, `--limit` and `--split`.
- `csv --over` lays a file's second series of a name over csv's second
  of it, where it laid both over the first.
- `help csv` prints its usage, tasks and options and then a list of its
  parts, where it printed all of them, 316 lines; `help csv dates` (or
  `csv --help dates`) prints one part, and `help csv all` the whole.
- `csv --labels` moves lines' end numbers apart where they would be
  drawn over each other (two lines ending at 0.011 and 0.09 on an axis
  to 2.5), each no further than it takes; the server warned of the
  overlap, so `render --strict` failed.
- `csv --target` and `--limit` against a column draw each month's
  target across its whole bar's band, where the stepped line ran from
  the middle of the first bar to the middle of the last and half of
  each end month had none. The legend names the red of a miss in the
  file's own words and signs, `spend > plan` or `uptime < 99.9`, so it
  reads in any language; none is added where nothing misses.
- `csv --footnote TEXT` writes a line small at the chart's bottom left,
  a source or a note, wrapped short of the watermark, with the plot (or
  a Likert chart's legend, or a sankey) raised over it. `--over`'s file
  carries it to the next chart, and `--footnote` replaces it; the file's
  own graphics are kept beside it. `help csv` says how to write one by
  hand.
- `csv --type line` along a column of numbers (a step, a size) draws
  each point at its place on an axis of numbers, its rows in their
  order, where the numbers were spaced evenly as labels with no word of
  it; bars along numbers spaced unevenly say so on stderr, and how to
  have the line. `--log y` (`x`, `xy`) draws a line's or a scatter's
  axis on a log scale, for numbers that span powers of ten; it refuses
  bars, and names a cell at 0 or under. `--mark` takes a number on an
  axis of numbers.
- `csv --target` and `--limit` along more than 31 dates (a log of
  readings) draw a line on its time axis, the limit a dashed line
  across and each stretch past it a red band, named on stderr with when
  it began and ended and how long it lasted: a minute log was 20,160
  bars that `thin` left alone and `render` refused. `--type line` is
  taken with them; a line short enough to show its points has those
  that miss in red. `--limit 2,8` is a range to stay within, drawn as a
  band, with what lies outside it marked. A target or limit past every
  number drawn is on the axis now, where the axis ended at the numbers
  and the line was not drawn at all; and a bar lying along x just short
  of the line writes its number inside its end, not under the line.
- `chartshot mcp` runs calls side by side, four at a time, the rest in
  the order they came, and answers each when it is drawn: a quick call
  or a ping is no longer held behind a slow one. A call the host cancels
  (`notifications/cancelled`) is not answered: dropped if it has not
  started, its request to the server cancelled if it has, where both
  were drawn and sent. `help mcp` says so, and how to hold each request
  to a few seconds.
- `chartshot mcp`'s chart tools describe `theme`, `background` and
  `locale` in the server's words, naming each theme and language, and
  `format`, `theme` and `locale` carry an enum, so a model need not guess
  them. `render_chart`'s description carries what the server's
  instructions say, which a host may drop: start from `chart_reference`,
  no functions in an option, the font's and the size's limits. A test
  holds every tool's words to the server's own MCP tools, as recorded.
- `chartshot mcp`'s tools refuse in their own words: what to do next
  names their `width`, `height` and `pixelRatio`, not `-w`, `--dpr` or
  `chartshot thin`, and a refusal no longer begins `chartshot
  render_chart:` or ends with a link and a request id. A diagram with
  errors is one text, as `validate_diagram`'s, where the error was said
  twice. A request past what the server reads at all, a bare "Payload
  Too Large", is said with what to send instead, on the command line
  too; a diagram past its size is called a diagram, where the server
  calls it an option. The diagram tools' `background` no longer speaks
  of an option.
- Small fixes. `csv` exits 4 when it says its option is
  past the 16 KB a render without an account takes, where it exited 0,
  and the note names `chartshot thin` for lines, and `-y` only when more
  than one column is drawn. `thin` exits 4 when, asked to fit with no
  `-n`, it cannot. `-o /dev/null`, `-o /dev/stdout` and a pipe are
  written as they are, where the whole-or-nothing temporary file beside
  them failed; `-o` into a directory not there yet makes it, as `-d`
  does. A diagram too large to draw is offered `--dpr 2.42` or `-w 410`
  (`pixelRatio` and `width` to an MCP tool), where the server's words
  were "a width (w) of 410". Columns in one currency are said in one
  line, and a flat series on an axis of units unlike no longer repeats
  the units note's remedy. Two-letter guesses at a mistyped option are
  kept to swapped or changed letters: `--log` was offered `-o` and
  `--to`. Help says `--timeout`'s and `--no-retry`'s defaults, that `-o -`
  is stdout, that `thin` never writes its input, and names `accTitle`
  as a diagram's alt; help render's sentence on a diagram's options no
  longer reads as their opposite.
- `chartshot csv --tz ZONE` draws times written with their zone (`Z`,
  `+02:00`) on that clock, a zone's name (`Europe/Berlin`) or an offset,
  `--mark`'s times too, and names each change of the clock among them
  (`went back 1 hour on 25 Oct 2026, at line 8,402: 02:00 to 02:59
  comes twice`). Without it, stderr says such times are drawn in UTC:
  midnight in Berlin was drawn at 22:00, and nothing said why. The
  zones' rules are in the binary.
- `chartshot validate --txt` checks a diagram as text, sending `--cols`
  and `--ascii`, so the server's warning that the text cannot fit the
  columns asked comes before a render does: a diagram given any text
  option was refused. `url --txt`'s check of a diagram's link sends them
  too. A diagram's warning at no line is written `file: warning: message
  (code)`, where the file and the code were left off.
- `chartshot csv --mark` draws its lines under a line chart's series
  (`"z": 1`), not through the peak a mark explains, now the server
  reads a mark line's `z`. Bars and stacked areas keep theirs over
  them, which would hide a line under.
- `chartshot csv --unit COLUMN=UNIT` gives a column its own unit, more
  after commas or `--unit` again, as panels in other units want: under
  `--split`, `--unit "Mio. €"` went on every panel, and a headcount
  panel read `96 Mio. €`. A plain `--unit` under `--split` names the
  panels it went on.
- `chartshot csv` names every row of another length than the header's,
  and every cell of a column drawn that is not a number, in one run, up
  to six and then how many more: it named the first and stopped, so a
  nightly build fixed one a build. With no `-y`, a column left out for
  its cells is said first, `seconds is left out, as line 3's "3m41s"
  and line 4's "abc" are not numbers`, with `--gaps` as the hint, where
  it came inside brackets under "nothing to draw".
- `chartshot csv --target` and `--limit` write the label of a bar that
  stops just short of the line inside the bar's end, across where it
  fits and else up the bar: a miss's `-2.9 pts` past the end of 77.1
  under a target of 80 was drawn under the dashed line, and the server
  warned of it, so `csv` then `render --strict` failed a build. Under
  `--type bar-horizontal` the line's own `target 80` is written across
  at its top, where it was written sideways.
- `chartshot csv` finds a total under the rows by its cell in `-x`'s
  column as well as by its first: cloc's table ends `3340,SUM,...`, its
  files counted first, and `-x language` drew SUM as the longest bar
  with no word on stderr. It is left out, named and checked against its
  column, as a first column's `Total` is.
- `chartshot csv` starts a time axis at its data unless the first date
  is within a week of its month's start: from 10 September the axis
  began on the 1st, an empty strip read as missing data, and the
  server's first label was a lone `2` with no month. An axis that
  starts past a month's start, where the server writes its labels, is
  named for its dates, `10 Sep – 8 Dec 2026`, so its first month is
  named, where it was named for the year.
- `chartshot csv --share` with stacked bars or areas ends the value
  axis at 100%, as each stack is a whole: shares written to add up to
  100 can add up to a hair over it as the server sums them (`7.7`,
  `76.9` and `15.4`), and the axis ran to 120% with a fifth of the
  chart empty. `--max` still sets another.
- `chartshot csv --sum`, `--mean` and `--every` keep the unit a column's
  cells are written in: `$45` and `$50` averaged drew as `47.5` on an
  axis of plain numbers, while stderr said the column is in `$`. A
  currency or a `%` is on the axis now, by name, by period and for a
  long table's series alike. A sum of percents keeps its `%`, as a
  tile's does, and stderr still says such a sum is none. Names along x
  that are numbers with a decimal comma (`1,5`, `10,5`) are put in
  their numbers' order under `--sum` and `--mean`, as `1.5` and `10.5`
  were, where they kept the file's.
- `chartshot skill diagram` shows `validate FILE.mmd` with render's
  `-w` and `--dpr`, which it takes to refuse a diagram past the canvas
  as render does: the guide's form had none, so its `ok` came before
  render's exit 6.
- `chartshot csv`'s note that the axis moves a currency's sign said
  "its labels keep the file's way" of every chart, where it read as the
  axis's labels and against its own first half. It now says the numbers
  written at bars and points keep the file's way only where some are,
  with one as written: `156.733,16 €`.
- `chartshot csv --mean` wrote `mean` before a name that says it is a
  mean already: `--name 'score=Mean satisfaction'` named the axis and
  the title `mean Mean satisfaction`. A name with the word mean,
  average or avg in it, given or the column's own, is written as it is.
- `chartshot csv --over` on the data a file was drawn from draws the
  file again. Its title and subtitle are csv's to lay the chart out
  for, where they came only afterwards: the year along x was named
  under a title that said it, and `--subtitle` was refused for want of
  a title. The series laid over are named as the file names them, and
  stderr says where those differ from the CSV's (`Linux for linux`).
- `chartshot csv --split` panels under a title and `--subtitle` share
  one top side by side and one height stacked: the subtitle's room came
  off the first panel alone (102, 84 and 84 on a slide), so heights did
  not compare under `--same-scale`. A legend beside the title stays in
  line with it, where a subtitle moved it between the two rows, under
  a panel's name; panels side by side on a slide leave the mark its
  corner; and a title is measured as the server draws it, larger on a
  slide, before the legend goes beside it (one of 48 letters ran into
  it on a slide).
- `chartshot csv --by Region -y Umsatz,Kosten --name` renamed a panel's
  series (`Umsatz (Nord)=Revenue`, the names a refusal offered) into the
  first panel, emptying the others, and the legend went on with the old
  names, exit 0. `--name Umsatz=Revenue` now renames a column in every
  panel and the legend, and `--name Nord=North` the panel it heads; a
  panel's own series is refused, saying those two.
- `chartshot csv --name` given twice kept only the last, without a
  word: `--name a=A --name b=B` named b and left a as it was. Each one
  now adds to the list, as `--mark` does, and so do `-y`, `--ratio`,
  `--highlight`, `--order` and `--ranges`. A column given two names is
  refused, where the second won.

- `chartshot csv --slide --split` wrote no size into the file, though
  `--slide` says it writes the size it lays a chart out for: drawn with
  no flag, three panels came out 600 by 400, their slide-sized labels
  piled up. Panels, and a Likert chart of more questions than 450 pixels
  hold, now carry 800 by the height they need (700 for three panels).
  Where `-h` is given and is short of it, csv says so, and that the
  labels will crowd. `make warncheck`'s sixteen warnings of slide panels
  are gone.

- `chartshot render --dark --sheet` put each image on a light and a dark
  ground, the light one on the dark ground too, where a transparent
  tile's dark text all but vanished and a good pair looked broken. An
  input's two images are now one entry, the light one on the light
  ground and the dark one on the dark, and a warning both have is listed
  once. Under `--html`, whose tags stdout is, the sheet's path was said
  nowhere; it is on stderr now.

- `chartshot csv --limit` and `--target`'s dashed line lay over a white
  one, so that it shows on a bar, and on the dark theme (`render
  --dark`, `url --dark`) the white between the dashes made it a bright
  stripe, the loudest thing on the chart, where the legend showed a grey
  dashed line. What is under the dashes is now a quarter of black: all
  but the page on a dark one, a pale grey on a white one, and still a
  break in a bar.

- `chartshot csv` says a column of comments it leaves out (`Kommentar
  has words on 2 rows`) in a long table too, a row for each month and
  region, as a spreadsheet's export often is. It was said only of a
  wide one.

- `chartshot csv`'s long lines and stacks drew their points with no
  symbol, and the legend still drew a ring on each line's swatch, a
  symbol the line does not have. They are `symbol: "none"` now, and the
  legend draws plain lines. `--type line-stacked --labels all` wrote a
  number at each point and none was drawn, since a line's labels hang
  on its symbols: those points keep them now.

- `chartshot csv --type likert` drew the middle answer (Neutral) as two
  halves either side of 0, neither with a number, so a 31% went unsaid
  while stderr spoke only of shares under 11%. Its whole share is now
  written at 0, the middle of the whole, where it has room. A thin line
  marks 0, between the bars and never through a number, and the
  refusal of what likert does not take lists all it does, `--over` and
  the file's settings among them.

- `chartshot csv --ratio --labels` wrote each label as the number's
  JSON has it, so 0.450% was drawn 0.45% beside 0.104%: one chart in two
  precisions. A ratio's labels are each to the decimals its percents
  share, as an average's are. `--type number` wrote 13,232,585 as 13M
  and 3,036,300 as 3M, dropping a figure; it writes three figures now,
  13.2M and 3.0M. And a `-d` set of tiles is one style: with one past a
  million, those past a hundred thousand are short too (886K beside
  13.2M, where 886,165 stood whole beside it).

- `chartshot csv --mean`, `--count` and `--share` title one series by
  how its rows were put into one (`mean satisfaction by years`), and a
  `--title` of one's own took that away, leaving bars of 0–2 and 3–5
  on an axis of 1 to 7 with nothing to say what either was. Where
  `--title` takes the place of that title, the axes are named for the
  columns, along x and up the side, with room kept for them, and
  `--name` names x's column too. Its refusal of a name for no column
  drawn now lists x, and says "did you mean" last.

- `chartshot csv --type sankey` wrote a name that gives out more than
  reaches it (checkout: in 420,000, out 605,000) with the larger alone,
  which read as what reached it, and runs edited the label by hand after
  each csv. Its label now says both, in the flow's direction:
  `checkout  420,000 → 605,000`.

- `chartshot csv --mark` at a gap that one series has, as the gap note
  suggests, drew its line across every series, so it read as an event
  for all, where only West had no figure. A mark at a gap that some
  series have and not all is drawn on those alone: a hollow point where
  the line breaks, in its colour, named `West: no figure`; under
  `--split`, its line in their panels. stderr says so. A band, and a gap
  every series has, are across them all as before.

- `chartshot csv` put a currency's sign on the axis where the file put
  it, so a German export's `1.234,50 €` drew `150,000 €` on an English
  axis, where English writes `€150,000`, and `--unit €` was after the
  number too. The axis now places a sign as its language does: before
  in English, Japanese and Chinese, after in German, French and Spanish
  (`--locale de`), and before with a space in Brazilian Portuguese.
  The labels csv writes keep the file's way, marks and sign both
  (`1.234,5 €`); a code (kr, CHF) stays where the file put it, and so
  does a `--unit` template typed with `{value}`. stderr says when the
  axis moves it.

## [0.4.0] - 2026-12-09

### Added

- `csv FILE --columns` draws nothing, and prints each column as csv
  reads it: dates (first to last), months or times kept as labels,
  numbers (the least and the largest in the file's unit, and a decimal
  comma where it shows), answers on a scale, labels (the most common
  names), a column of numbers with a cell that is not one, or an empty
  one; and its blank cells. `--decimal` and `--gaps` read it as a chart
  would, and `--json` adds `columns`, a row each. To see what a file
  holds before choosing `-x`, `-y` and `--by`.

- `render --html --table` prints the images' tags in one HTML
  `<table>`, a row a name: a column's sparkline and its number tile, as
  `csv -d` names them (`gateway.json`, `gateway-number.json`), share a
  row, named as the column; any other file is a row of its own, and a
  row without one of the kinds the others have has an empty cell. With
  `--dark` each cell is the `<picture>` of the pair. A page of status
  tiles no longer needs its table written by hand.

- `csv --type likert -y QUESTION --by COLUMN` draws one question by
  group: a bar for each name in the column (a role, a team), in the
  order they are met, each the shares of that group's own answers and
  named with how many there are (`Support (n=3)`), the question as the
  title. `--ranges 3,6,11` puts a column of numbers (years of
  experience) into ranges for the groups. Several questions with
  `--by` are refused, and stderr says the groups so small that each
  answer is a fifth or more of their bar.

- `csv --type number`: a tile of one number of a column, as the
  number-tile example draws one, 200 by 60 with its foot clear for the
  mark: the column's sum, or `--mean`'s, or `--last`'s, its newest (by
  date where x holds dates). Written as the file writes its numbers,
  grouped and with its unit, but short past a million (`$2.6M`) unless
  `--full`; stderr says each number, and each shortened one whole. One
  column a call, or with `-d DIR` a file a column, named as the column
  and `-number` (`gateway-number.json`) so it can sit beside the
  column's sparkline.

- `csv --labels all` writes every point's number: on a line, each
  point's (the first written rightward from it and the last leftward to
  it, so neither runs off the plot), where `--labels` writes its last
  alone; against `--target` or `--limit`, those that hold too, and a
  miss its number and how far it misses (`99.21 (-0.69)`), where
  `--labels` writes how far each miss is and nothing on the rest. A
  line of more than 24 points is refused, since their numbers run into
  each other. Bars and pies wrote every number already.
- `csv --dpr 2` (or `--pixel-ratio`) writes the pixel ratio into the
  file beside the option, as `-w`, `-h` and `--locale` are, so `render`
  draws it twice as sharp and `url`'s link carries it with no flag.
  `--slide`'s note names it, `--dpr 2, here or on render`, where it
  asked for it on `render` alone, and says nothing more once it is
  given.
- `csv --mark WHEN=LABEL` draws what happened on a chart of what was
  measured: `--mark 2026-03-02=v1.0` a line at a date with `v1.0` over
  it, `--mark 2026-03-23/2026-04-06=outage` a band between two. A date
  is written any way the file's may be, to the minute on a chart of
  hours; on an axis of names it is a name (`--mark Mar=launch`,
  `Apr/May=freeze`). More come after commas or with `--mark` again,
  and `=LABEL` may be left off. The marks are a grey that is no series'
  colour and reads on a white page and a dark one, where a `markLine`
  written by hand through `--over`, its dates in milliseconds, took the
  first series' colour. Under `--split` every panel has them; beside
  `--target`'s line they keep their own style; a band that reaches past
  the dates is drawn as far as they go, and stderr says so. Not for
  `--type bar-horizontal`, `pie`, `scatter`, `sankey`, `likert` or
  `sparkline`.
- `csv --highlight NAME` draws the series it names in colour and the
  rest in a grey that falls back on a white page and a dark one; where
  one series is drawn as bars or a pie, it names bars or slices along
  x, and in a sankey, a name and the flows into and out of it.
- `csv --labels` writes each bar's number on it and a line's last at
  its end, grouped as the file writes its numbers (`48,200`, or
  `48.200 €` from a German export) where the server's own label printed
  `48200`. With `--target` or `--limit` it writes on each miss how far
  it misses by: `+2.300 €`.
- `csv --unit ms` puts a unit on the axis, each panel's, the labels and
  a sankey's names, where the file's numbers have none (`p95_ms`).
- `csv --slide` makes a chart's text a third larger and moves what is
  under the title to make room, for a chart drawn `-w 800 -h 450` on a
  slide; stderr gives the size.
- `csv --over mine.json` lays an option of one's own over the one csv
  makes: objects merged key by key, series by name, anything else the
  file's. The numbers stay csv's, so last month's option, edited by
  hand, can be given whole, and `csv new.csv --over chart.json -o
  chart.json` keeps the edits and draws the new rows. stderr says what
  was laid over and what was left out.
- `csv --ranges 3,6,11` puts the numbers along x (years, an age) into
  ranges before `--count`, `--sum` or `--mean`: `0–2`, `3–5`, `6–10`
  and `11+`, each drawn, one no row falls in as 0. Where x holds more
  than a dozen numbers, a bar each, stderr suggests ranges.
- `csv --count --share` draws the counts as percents of the rows: with
  `--by`, of each series' rows, and stacked, of each bar's. Those of a
  whole add up to 100 as written.
- `csv --type sparkline` draws one column as its line alone, a dot on
  its last number: no axis, title or legend, as the sparkline example
  does, with dates spaced by time. `-d DIR` writes one for each column
  into DIR, each named as its column (`gateway.json`), so a status
  page's row of them is `csv requests.csv --type sparkline -d tiles`
  and one `render tiles/*.json -d tiles`, where it took a script. Each
  file carries its size, 240 by 60 (`-w` and `-h` give another), and
  keeps room at its foot, so the mark is at the bottom right of every
  one and clear of the line.

- A chart's file may be the server's body, `{"option": {...}, "width":
  960, "height": 540, "locale": "de"}`: render, validate and url draw
  it with those settings where no flag gives them, so a German chart is
  not drawn with English numbers for a `--locale` forgotten once, and
  several files in one render each keep their own size. A field the
  server's body has not is refused. `csv --locale`, `-w` and `-h` write
  them there, `--slide` its 800 by 450, `--over` a body keeps them, and
  `thin` keeps a body's. `--json` gives the option alone, and the rest
  in `settings`.

### Changed

- The built-in examples are the server's of this release, `number-tile`
  among them, and `chartshot examples` writes `-` for the type of one
  that has none (`number-tile` is a title alone, of no series), where a
  blank put its words under the type.
- `csv` starts a time axis at its first date's month where the date
  falls a little past it (a tenth of the axis or less), so that month
  is labelled: weekly dates from 5 January read Jan, Feb to Jun, where
  the axis started unlabelled at Feb. Dates in one year that start on
  1 January read Jan there, where it said 2026, and the axis is named
  2026 as the other months' axes are. A day's label that would run into
  a month's is hidden (29 Feb 5 8 read 29 into Feb), as the server's
  `axisLabel.hideOverlap` does.
- `csv` draws a line whose numbers lie far from 0 on a y axis about
  them: where they are all on one side of 0, with some rise and fall,
  and the least is a third of the largest or more, so that from 0 a
  third of the plot or more lay empty under the line. stderr says so,
  and `--from-zero` keeps 0. Under `--split` each panel goes by its own
  numbers, and `--same-scale`'s one scale keeps 0; bars and stacked
  areas start at 0 as before.
- The alternative text `render --html` and `url --html` or
  `--markdown` give a chart with no title is the name of its one
  series, where it draws one: a sparkline's column, where it was
  `Chart`.
- A chart of dates that are all in one year names its x axis with the
  year, under the labels, where nothing else said it: a year of months
  read Jan to Nov, and weeks from 5 January Feb to Jun, with no 2026
  anywhere. Not where the title or subtitle says the year, where the
  server's labels write it (days from 1 January), where the labels are
  the file's own dates, nor under `--split`'s panels, horizontal bars,
  a pie or a sparkline.
- `csv --type sankey` writes the first column's names left of their
  bars, clear of the bands that leave them, where they lay over those
  bands, when the image has the room: the plot that is left must keep
  each name between before the next column's bars. At the width the
  file carries, or 600, where it has not, they stay as they were and
  stderr says the width that has it (`-w 800 or wider`). Names between
  two columns still lie over bands, which run on both sides of them.
- `csv`'s note that a column under a tenth of another reads as flat is
  said only where that column's own rise and fall is lost, under 3% of
  the axis: p50 latency of 26 to 59 ms under a p99 that reaches 711 is
  low, as it is drawn to show, and reads, and nothing is said of it.
  The note no longer offers `--type stacked-bars`, which suits only
  columns that are parts of one total, as percentiles are not.
- A chart of one series of rows put into one says how in its title:
  `count by role`, `mean satisfaction by years`, where it was `count`
  and `satisfaction`, which read as scores.
- `csv --type bar`, `stacked-bars` and `bar-horizontal` over a date
  column draw on a time axis, as a line does, so that `render --locale
  de` names the months (Jan, Feb, Mrz) where the bars were labelled
  2026-01, 2026-02 in any locale. A month with no row is a gap, and
  dates are spaced by time. Horizontal bars' axis is up the side, the
  first date at the top, the year beside it where no label says it
  (the server drew them a pixel thin there until its renderer
  4e71943). Bars of one date are drawn one over the other, and stderr
  says so, as it says of a line's.
- `csv --every month` writes its months as dates, so a line or bars of
  them are on a time axis as a file's own months are, and `render
  --locale de` names them (Jan, Feb, Mrz): they were the labels Jan,
  Feb, Mar in any locale, and the same file read Mrz without `--every`
  and Mar with it. Over two years the axis gives the year at its
  January, where the labels read `Dec 2025`. Months stay names where x
  is drawn as labels: horizontal bars, a pie, `--sort`, `--target` and
  `--limit`. `--highlight` takes a month by its name (`Mar`) or its
  date (`2026-03`), of `--every`'s months and a file's own.
- The guide's warnings name text past an edge, a series that draws
  nothing (an `encode` naming no column), a pie or a sankey past an
  edge, and a bar its axis's `min` or `max` cuts short, which the
  server now warns of. Nothing `csv` writes draws either: its own ends
  of an axis take in the data, and its pies and sankeys stay inside
  the image at any size it was tried at, down to 160 by 160.
- Months that `csv` draws as labels are written by name in the chart's
  language: `--locale de` gives Jan, Feb, Mrz, the names the server
  writes on a time axis, for `--every month`'s months, which were Jan,
  Feb, Mar in any locale, and for a file's own (`2026-03`), which were
  written as the file has them. With no locale a file's months are
  Jan, Feb, Mar where they were `2026-01`, `2026-02`, `2026-03`: under
  horizontal bars, on a pie, against `--target` or `--limit`, and in
  stderr's list of what misses. `--highlight` takes a month by the
  name drawn, its English name or its date.
- `csv` reads a file that is not UTF-8 as Windows-1252, which Excel on
  Windows writes for "CSV (Comma delimited)": a German export with its
  `€` and `Süd` is drawn as it comes, where it was refused, exit 3,
  with the `iconv` command to run first. stderr says so and shows the
  first such cell as it was read (`line 5's "156.733,16 €"`), since a
  file in another code page would read wrong. A file with a byte
  Windows-1252 has no character at, or a NUL, is refused as before, and
  so is one that is UTF-8 but for a stray byte, which is named.
- `csv` reads UTF-16 under its byte order mark, either way round, where
  it was refused: Excel's "Unicode Text", and what `>` writes in Windows
  PowerShell. The mark says what the file is, so nothing is said. One
  that is not whole (an odd byte, half of a pair, or UTF-32) is refused,
  exit 3.
- The README opens with three commands, a CSV to a chart's JSON, a PNG
  and a link, before its picture, whose one line of 1,180 characters
  was the first thing a reader in a terminal met.
- The README and `chartshot help` say that `csv` counts and adds up
  rows by name and draws a survey's answers, where they named only a
  series for each column of numbers.
- A diagram's alternative text, from `url --markdown` or `--html` and
  `render --html` with no `--alt`, is the title its Mermaid gives it
  (`accTitle:`, front matter's `title:`, or a `title` line in the types
  that have one), or else what kind of diagram it is: `Sequence
  diagram`, `Flowchart`. Every diagram's was the word `Diagram`.
- `csv --mean --labels` writes an average to one decimal place more
  than the numbers it is of were written with, and to at least two
  figures: `5.1`, `6.0` and `6.3` over bars of scores from 1 to 10,
  where it wrote the four figures the bar is drawn to, `5.113`. How far
  an average misses `--target` or `--limit` keeps every place.
- `url` of an option too large for a link says how its lines are cut to
  one that fits, where it said only to render: `chartshot thin FILE -n
  87 | chartshot url -`, the most points that fit. `thin` with no `-n`
  aims at 16 KB, and cuts nothing of an option under that. Bars and
  scatters are not cut, and are told to render as before.
- Where `csv` says a cell is drawn as a gap (`n.v.`, a formula that
  failed, a cell `--gaps` read as one), it says how to write the reason
  on the chart: `--mark 05.2026=WORDS`, the place as the file writes it.
- `chartshot help csv` says that `--type line-stacked` draws filled
  areas, one on another.

### Fixed

- `csv --split --unit ms` said of its panels that `all are in {value}
  ms`, the axis's template: it says `in ms`, as it says `in €` of a
  file's own unit.
- What chartshot says on stderr is UTF-8 whatever it was given. An
  option's value or a file's name with a byte that is not (a `--unit`
  pasted out of a Windows-1252 file) was written there as it was; the
  byte is written as U+FFFD, as `--json`'s object had it. Found by
  fuzzing `csv`.
- Horizontal bars of one series wrote their numbers as the server
  prints them, `1234567`: they are grouped, `1,234,567`, as the axis is.
- `csv --order` with `--every` was not read: the periods were drawn in
  time order with exit 0, whatever it named, a name no period has too.
  It is refused, exit 1, as `--order` over dates is: periods are drawn
  in time order, and `--sort desc` puts months or quarters largest
  first.
- `render --html` wrote `alt="Chart"` for a file that carries its
  settings, which every file `csv` writes with `--locale`, `-w`, `-h`
  or `--slide` is: it is the option's title, as `url --html` had it.
- `csv --target` and `--limit` drew their line on a white one five
  wide, to show on the bars, which on a dark page was a white bar with
  the line lost in it. The white is as wide as the line.
- `csv --type likert` drew a pale line down the middle answer, where
  its two halves meet: at a part of a pixel each half covers a part of
  that column, and the page shows between them. `csv` puts 0 on a whole
  pixel of the width it lays the chart out for (`-w`'s, `--slide`'s 800,
  else 600), by an axis a hair longer on the right; drawn at another
  width the line may be back.
- `csv --type likert -w 1000` left the numbers off the same small shares
  as an image 600 wide, which has less room for them. The share under
  which a part of a bar has no number goes by the width, and the note
  that says which says that a wider image has room for more.

## [0.3.2] - 2026-12-08

### Changed

- `chartshot csv` draws times of day along x (08:30) as a line, as it
  does months and years: 288 of them drew as 288 bars.
- `chartshot csv` says on stderr when a column it does not draw has
  words on a few rows (a comment on two months), with their lines.
- Horizontal bars' labels say the axis's unit: `0.45%` with `--ratio`,
  where `0.45` read as a fraction.
- The summary of a time axis says `labelled by month`, where it showed
  the template, `{MMM}`.

- `csv --type sankey` keeps a name with nothing after it in its own
  column, where it was moved to the last and its band crossed others;
  draws no name in red; and says which rows it added together.

### Fixed

- `csv --count` said `counted from 312 rows` when 13 of them had no
  name and were left out: it says 299.

### Added

- `chartshot csv --type likert` draws a survey: a row is one person's
  answers and a column a question, and each question is a bar of the
  shares of its answers, those against to the left of the middle and
  those for to the right. The questions are the columns on one scale
  (Strongly disagree to Strongly agree, Never to Always and more), or
  `-y`'s; `--order` names the answers of any other scale, and `--sort
  desc` puts the best liked question first.
- `chartshot csv --target` draws one column of numbers against what it
  should reach, a column of targets or a number (`--target 99.9`):
  bars, the target a dashed line, those under it in red and named on
  stderr. `--limit` is the same for what it should stay under, a plan
  or a budget. Numbers close together far from 0 (uptime of 99.2 to
  99.99) are drawn as points on a scale about them, where bars from 0
  all looked alike.
- `--locale de` (or `es`, `fr`, `ja`, `pt-br`, `zh`) on `render`,
  `validate` and `url` writes a chart's axis numbers in that
  language's marks, `80.000 €` for `80,000 €`, and a time axis's month
  names in it: the server takes a locale now. The MCP tools take
  `locale` too. `chartshot csv` says so on stderr for a file whose
  numbers have a decimal comma.

## [0.3.1] - 2026-12-08

### Added

- `chartshot render --dark` draws each input a second time under the
  dark theme, into `NAME-dark.png` beside `NAME.png` (`--dark-bg` is
  its background), and `--html` prints each image's `<img>` with its
  width and height, or with `--dark` the `<picture>` of the two: the
  files and the markup for a README shown in two themes, which `url
  --dark` gave for links only.

- `chartshot csv --ratio errors/requests` draws one column as a
  percent of another, and with `--sum`, `--mean` or `--every` it is
  the ratio of the sums. `--sort desc` puts the rows in the order of
  the first series drawn, largest first (`asc` for smallest).

- `chartshot csv --name p50_ms=p50,p95_ms=p95` names series for the
  legend, where a column is named for a database, and `--subtitle
  TEXT` puts a line under the title: the unit, the period, the source.

- `chartshot csv --order Low,Medium,High` puts the names along x in
  that order; those it does not name follow. Counted answers of a
  scale csv knows (Strongly disagree to Strongly agree, Never to
  Always, Poor to Excellent and the like) go in the scale's order by
  themselves, and stderr says so: they came out as the file met them,
  Agree before Strongly disagree.

- `chartshot csv --split --same-scale` gives every panel one y scale,
  for series of one measure (revenue by region): each panel had its
  own, and North read as large as South. Without it, stderr says so
  when the panels are all in one unit.

- `csv --type sankey` writes each name with how much flows through it
  and the unit taken off the numbers, `Personal  412,000 €`: the
  bands alone said neither how much nor of what. A file with a decimal
  comma has them its way, `412.000 €`, and stderr says when a name in
  the middle gives out more than it takes in.

- `chartshot csv --count` draws how many rows each name along x has,
  for a table of a row a thing: a row an answer, an order, an error.
  With `--by COLUMN` it is a series for each name in a second column
  (answers by team, as stacked bars with `--type stacked-bars`), and
  with `--every week` how many rows each week has.
- `chartshot csv --sum` adds up the rows of each name along x into
  one, and `--mean`, which was `--every`'s alone, averages them.
  Names that are numbers (a score from 1 to 10) are put in number
  order, and rows with no name are left out, with a count on stderr.

### Changed

- `chartshot help csv` has its options near the top: a usage line
  with the common ones, a short opening, the options, then the rest
  under headings (the file, dates, numbers, gaps, a long table, a row
  a thing, periods, panels, flows). `help csv --json` has that rest
  as `more`.
- `chartshot csv` writes a euro sign, and zł, Kč, ₹ and the other
  currency signs, on the axis as the file has them: the server's PNGs
  draw them now. 0.3.0 wrote the code, `1,200 EUR`. Only ฿ still
  becomes its code, THB.
- `chartshot csv` says on stderr when a cell reads as a gap for saying
  so in a word (`NA`, `n.v.`, `null`): the line of the first, and how
  many. An empty cell or a dash is a gap at sight, and still unsaid.
- `chartshot csv` says when a column of labels along x has one label
  on several rows (312 answers, five roles): each row is drawn as its
  own, and `--count`, `--sum` or `--mean` puts them into one.
- `csv --type sankey`'s summary says `each row a flow from its Von to
  its Nach`, where columns named from and to read `from from to to`.

### Fixed

- `chartshot url` of a diagram printed a link that could not draw
  when the image was past the server's size at that `--dpr`: exit 0,
  and an error tile on the page. The image is now drawn once before
  its link is printed, so it is refused as `render` refuses it, and
  `--html` says the diagram's width and height.
- A line along labels left no room for the half of its last label
  that reaches past the plot, and `Nov 2026` was cut at the image's
  edge; so with the last number under horizontal bars. `chartshot
  csv` keeps the room.
- The hint for an image too large said `-h`, which a diagram refuses.
- The guide's headings said `chartshot choose` and `chartshot option`
  for topics read with `chartshot skill choose`.
- An option quoted with its value as one word, `"-w 800"`, was called
  unknown as `--w 800`, which nobody typed. It is said as typed, with
  the two ways to write it.

## [0.3.0] - 2026-12-08

### Added

- Diagrams in Mermaid, which the server now draws beside charts: a
  sequence, a flowchart, classes, states, an ER diagram, a gantt and
  more, 22 types. `chartshot render flow.mmd` draws a file named `.mmd`
  or `.mermaid` as a PNG (`--svg`, or `-o flow.svg`, for an SVG), at
  its layout's own size or scaled to `-w`; `--mermaid` reads any file,
  or stdin, as one. `--dpr`, `--bg` and `--theme` (default, neutral,
  dark, forest, base) apply; `-h` and `--check-colors` are a chart's,
  and a usage error for a diagram. Several inputs may be charts and
  diagrams together.
- `chartshot render flow.mmd --txt` draws a diagram as text, in
  box-drawing characters, to stdout: the picture for a terminal, a
  commit message or a code block. `-o flow.txt` writes it to a file,
  `--cols` is the width to fit and `--ascii` keeps to plain ASCII.
  Sequence and flowchart diagrams draw as text so far (`chartshot
  capabilities` lists each type's formats); with `--json` the object
  carries the text as `diagram`.
- `chartshot validate flow.mmd` says what is wrong with a diagram,
  nothing drawn. Each error is a line on stderr as a compiler writes
  one, `flow.mmd:2:13: error: expected a participant after the arrow
  (E0100)`, which an editor reads and jumps to; under `--json` each
  warning has its `line`, `column` and `code`. A diagram with an error
  is not drawn, so `render` prints the same lines and exits 3, with
  the new code `invalid_diagram`.
- `chartshot url flow.mmd` prints a diagram's link, which holds its
  source and draws it wherever it is opened, with `--markdown`,
  `--html`, `--svg`, `-w`, `--dpr`, `--theme` and `--bg` as a chart's
  has; `--txt` links to it as text. It is checked first, so a diagram
  with an error prints its errors and no link (exit 3), and one too
  long for a link exits 6. `--html` gives a width only when `-w` did:
  a diagram's height is its layout's.
- `chartshot examples` lists a diagram of each type after the charts,
  and prints one's source by its name (`sequence-diagram`) or by a
  type no chart has (`flowchart`); `--kind chart` or `--kind diagram`
  lists the one kind, and `--json` gives each example its `kind`. They
  are built in too, for when the server cannot be asked.
- `chartshot mcp` serves two more tools, in the words of the server's
  own: `render_diagram` (the PNG, or with `format` `txt` the diagram
  as text) and `validate_diagram`. `chart_reference` lists the
  diagrams after the charts and gives one's source.
- `chartshot csv --type sankey` draws a table of flows, a row each:
  from, to, value. `-x` names the column the flows start at (the
  first), `--to` the one they end at (the first of names besides it)
  and `-y` their sizes (the one column of numbers). Rows between the
  same two names are added up; a row with no size, a name missing or
  from a name to itself is left out and counted on stderr; flows that
  run in a circle, or a size below zero, are refused (exit 3) with the
  rows to change.
- `chartshot url --html --dark` prints a light and dark pair as one
  `<picture>`: the link, and the same chart or diagram in the dark
  theme for a reader whose page is dark, as a README on GitHub is
  shown. `--dark-bg` is the dark one's background, to match the page's
  (`#0d1117` there). Both are checked: a warning only the dark one has
  (a title's colour set for a white ground) says `under the dark
  theme`. `--json` adds `darkUrl`.
- `--png` on render, for the format that is drawn when none is asked
  for. `--svg`, `--png` and `--txt` together, or one against what
  `-o`'s file is named, is a usage error that names both.
- `chartshot capabilities` prints the server's diagrams: its types,
  each with the formats it draws as, its themes and its limits.
- `chartshot skill diagram`, the guide's part on diagrams: when to
  draw one and not a chart, the text form, and reading the errors.

### Changed

- `chartshot csv` says a column's unit on its axis. A currency or a
  percent sign was taken off the numbers and only noted on stderr, so
  a chart of euros had no euro on it; now the axis's labels carry it
  where the file put it (`$1,200`, `1,200 kr`, `CHF 1,200`, `45%`),
  when every column on the axis is in the one unit, and each panel's
  own under `--split`. A currency a PNG's font cannot draw is said by
  its code, `1,200 EUR` for €, with a note.
- `chartshot mcp` answers a batch, a JSON list of requests, with the
  list of their replies, for a client that settled on the 2025-03-26
  revision, the one that has them. It was refused there since 0.2.8,
  and is still in a session of any other revision.
- `--bg` wins over a theme's ground on the server now (`--theme dark
  --bg "#0d1117"` draws on #0d1117), and the option's
  `backgroundColor` over both: the flag's help, the guide and the MCP
  tools' `background` say so.
- The server now warns of text close to unreadable on every chart,
  asked or not: a colour under 3:1 against what it is drawn on
  (`warning title[0].text: 'Dark' in #333333 on #100c2a contrasts
  1.50:1, under 3:1`). A warning is exit 4, so an option that checked
  clean before may not now. `--check-colors` still adds WCAG AA's
  4.5:1 and series colours that look alike; its help, `validate`'s,
  the guide and the MCP tools' `checkColors` say which is which.
- A drawn diagram's `width`, `height` and `pixelRatio` in `--json` are
  the server's own now, which says them, an SVG's too.
- An option that is not JSON and opens as a diagram does (`render
  notes.txt` holding `sequenceDiagram ...`) says to name the file
  `.mmd` or give `--mermaid`.
- `chartshot examples NAME` for a name that is nothing says `no
  example, chart type or diagram type is called ...`, as
  `chart_reference` does.

- Two more examples built in, the server's (76 charts now):
  `marimekko`, a new type of chart, and `bar-likert`; the guide's
  table of which chart to draw names both. `line-annotated`
  is the server's again, its band's label dark enough for the new 3:1
  check.
- Five examples, the server's, built in for when it cannot be asked (74
  now): `pie-half` (a half donut, for seats), `scatter-beeswarm` (every
  point of a spread), `bar-error` (a value and the range around it),
  `bar-rings` (progress toward a few goals) and `heatmap-tiles` (a
  value for each state, a square a state, with no map). `chartshot
  examples beeswarm`, `rings`, `error bars`, `half donut` and `tile map`
  each find theirs, and the guide's table of which chart to draw names
  them.
- The guide's part on writing an option follows what the server draws
  now: a series' own `color` on a line, bar, pie or scatter; a date as
  text (`"2026-01-05"`) for a mark line or band on a time axis, where
  it said milliseconds; a mark line's name printed by `"label":
  {"formatter": "{b}"}`; and `{@column}` in a label for a dataset
  column.
- `chartshot csv` labels a time axis so that no label is taken for a
  mistake. A year of months reads Jan, Feb, ... where the server wrote
  the year in place of January (2026, Feb, ...), and a week of hours
  names each day with its month (30 Nov, 1 Dec, ...) where the first
  read 30 alone. Dates that all fall on a month's first day
  (2026-01-01) are months, as 2026-01 is. stderr names the labels
  (`on a time axis labelled {MMM}`). Days, and longer spans, keep the
  server's labels for now: a label with its month would overlap where
  the server's ticks bunch after a 31-day month.
- `chartshot csv` reads a spreadsheet's export as it comes. Rows above
  the header (a title, the day it was written), blank rows, and under
  the data a total (Summe, Total) and a source line are left out, and
  stderr names each by line (the first six, and how many more); the
  delimiter is the one most of the first ten lines hold the same
  number of, so a title with a comma in it does not decide it. Before,
  any of them stopped csv with an error that named none.
- `chartshot csv` draws a long table, a row for each date and name
  (`2026-01;Nord;156.733,16 €`), as a series for each name. It finds the
  column of names when one fits, and `--by COLUMN` names it when more
  do; `-y` picks the one column of numbers drawn, and stderr names the
  others. Before, each row stood along x on its own, under one label
  repeated.
- `n.v.`, `k.A.` and `n.d.` are gaps, as `n.a.` and `#N/A` are.
- `chartshot csv` reads dates written with dots, day first, as German,
  Russian and much of Europe's exports write them: `31.01.2026`,
  `1.2.2026`, `01.2026`, and with a time. They are drawn as dates, a
  line on a time axis, where before they were labels and drew as bars.
  A month with no day has two digits, and the year is from 1000 to
  2999, so an exchange rate (`1.0850`) or a version (`1.2000`) is still
  a number. Dates with slashes are still labels: `01/02/2026` is
  January or February by country.
- The guide says how to mark a release or an outage (`markLine`,
  `markArea`; on a time axis in milliseconds, since a date written as
  text draws no mark yet), how to draw a README's light and dark pair
  with its `<picture>`, setting dark's ground to GitHub's, and how an
  email carries the image. `--bg`'s help says what the server does: it
  is the background only where neither the option nor the theme sets
  one, so `--theme dark --bg '#0d1117'` draws on dark's own.
- The README's loop names `chartshot csv`, for data that is a CSV. `help
  url` and the README say what a link costs: it counts once, against the
  address that first opens it, and is served from Cloudflare's cache
  after that; opened past a limit, its image says so.
- `--timeout`'s help says it is the time for each try at a request: a
  retry after a wait the server asked for gets its own, so with the
  defaults one request can take up to 110 s.

### Fixed

- `chartshot thin` crashed, exit 2, on a series whose `xAxisIndex` is
  below 0. It leaves such a series as it is, since it names no axis to
  cut beside, and says so when the series is long.
- A crash inside chartshot exited 2, which means a file could not be read
  or written, and `--json` printed no object. It exits 9 now, with an
  error whose code is `internal` and whose hint says where to report it;
  without `--json`, the stack follows on stderr. In a render of several,
  it is the row of the input that met it.
- `chartshot csv --by` stopped reading names at the first row whose name
  was empty: a name after it was dropped and its value written in as an
  x label, and with the first name empty it said there were no names.
  Every name is a series now, and a row with no name is left out, with
  a note that names its line.
- `go install` failed on 32-bit systems (32-bit Raspberry Pi OS,
  linux/386, windows/386): a constant did not fit a 32-bit int. A wait
  or a max-age past 2^31 - 1 seconds, about 68 years, is read as that,
  where it was 2^31.
- Ctrl-C did not stop a command reading stdin (`chartshot validate -`
  and the rest): it waited for stdin to end, through every interrupt.
  It stops at once now, and a second interrupt stops chartshot
  wherever it is.
- An interrupt was reported as "The server could not be reached"
  (`network`), with a word on `CHARTSHOT_URL`. It is `Interrupted`
  now, code `interrupted`, exit 9 as before. And `chartshot examples`
  interrupted printed the built-in list or option and exited 0, as if
  the server were away; it prints nothing now.
- `chartshot render --sheet` whose `index.html` could not be written
  said only "drew 0 of 2" without `--json`, and nothing at all of it
  when an input had failed too. stderr says it in both cases now.
- `chartshot render --jobs 2` could send a request after the run had
  stopped (the day's charts spent, a key refused): a worker checked
  before its wait for the pace, not after it. It checks both times
  now, so that input reads "not asked". And an input before the one
  that stopped the run is drawn, as it would be with one job.
- `chartshot mcp`: a message past the 8 MB limit as the last of the
  stream, with no newline after it, went unanswered; it is refused, as
  one before it is. The limit no longer counts the line end, so a
  message of exactly 8 MB is read whether `\n` or `\r\n` follows it.
  JSON that is not a request (`"method": 5`) is answered -32600 with
  its id, where it was -32700 "not JSON" with none, and the client
  waiting on that id heard nothing; a batch is refused, saying so.
- A FIFO at the credentials file's path held every request up, waiting
  for something to write to it. It is refused at once, as a directory
  there is: the file must be a regular file.
- `--help=true` said "unknown option `--help`; did you mean `--help`?".
  `--help` reads a value as `--svg` does: `--help=false` asks for no
  help, and one it cannot read is named.
- `chartshot csv --every` wrote a sum past the largest number (about
  1.8e308) as `+Inf` and drew it as 0. It is a gap now.
- "Did you mean" missed a slip in a header with letters past ASCII (ü,
  é, 売): it counted each byte as a slip. It counts characters now.
- `chartshot thin` given two files said it "needs one option", and not
  which it was given; it says what `validate` does: "thins one option a
  call, and was given 2: a.json b.json".

## [0.2.8] - 2026-12-06

The guide and the README say what leaves the machine when a chart is
drawn, and `chartshot thin` fills the whole 16 KB.

### Changed

- The guide and the README say what leaves the machine: `render`,
  `validate`, `url` and `mcp` send the option, numbers and all, and
  `csv` and `thin` nothing; a link carries it for anyone with the link
  to read, and Cloudflare keeps its image up to 30 days; the server
  logs a request's path, time, size and address, never the option, and
  stores no chart. Numbers that must not leave the machine are not for
  chartshot. Each fact was checked on the server and its hosts, and the
  site's llms.txt says the same.

### Fixed

- `chartshot thin` with no `-n` left 256 bytes of the 16 KB for the
  request's other fields, which the server does not count: it measures
  the option alone, as sent, and gives the request room of its own. thin
  now fills the 16 KB, and it and `csv` measure the option as `render`
  sends it, so the newline at its end no longer counts.

## [0.2.7] - 2026-12-06

New: `chartshot thin` cuts an option's long lines to fit the 16 KB
limit, `render -d DIR --sheet` puts every image of a run on one page,
and `--check-colors` asks the server about faint text and look-alike
colours. One exit status changes: `chartshot csv` exits 4, not 0, when
it leaves a column of the file out. On macOS, chartshot now works in a
sandbox that shuts off the system's certificate service.

### Added

- `chartshot csv --gaps` keeps a column of numbers that has a cell that
  is not one (`1O` for 10), drawing each such cell as a gap, as `NA` is
  drawn, and naming each on stderr. A column mostly of something else is
  still left out.

- `--width`, `--height` and `--pixel-ratio`, the long names of `-w`,
  `-h` and `--dpr`, on every command that takes a size, as the API and
  the MCP tools name them. Help lists each beside its short name
  (`-w, --width PIXELS`), `help --json` gives them as an option's
  `aliases`, and a slip such as `--widht` gets `did you mean --width?`,
  where it got `unknown option` alone.

- `--check-colors` on `render` and `validate`, and `checkColors` in the
  MCP tools' arguments: the server warns also of text under WCAG AA
  contrast (4.5:1) and of series colours that look alike, plainly or to
  a colour-blind reader. Worth asking before a chart is shipped; not
  asked, nothing changes.

- `chartshot render FILE... -d DIR --sheet` also writes `DIR/index.html`:
  every image of the run on one page, each with its input's name and
  its warnings, or why it was not drawn, to check a set of charts as a
  set. A transparent chart is shown on a light and a dark ground side
  by side. Nothing on it is fetched but the images beside it. With
  `--changed`, the images drawn again are marked. stdout's last line is
  the page's path, and `--json` has it as `sheet`. An `index.html` there
  that chartshot did not write is never written over: the run stops
  before anything is sent.

- `chartshot thin FILE [-n POINTS] [-o OUT]`: the option with each long
  line cut to about N points, so one past the 16 KB the server takes
  without an account fits. A line keeps its first and last point, and
  in each run between, its highest and lowest, so every peak and dip
  is still drawn, and a break (a null) still breaks. Lines on one
  category axis are cut to the same rows, the axis's labels with them.
  Bars, scatter and the rest are left as they are, and stderr says so.
  With no `-n`, about the most points that fit, with room for the
  request's other fields. It changes the chart's numbers, and stderr
  says what it cut from each line, every time; `--json` has the notes.
  The `option_too_large` hint names it.

### Changed

- The built-in examples, the fallback when the server cannot be asked,
  are the server's of 2026-12-06: drawn in its retuned palette, whose
  seven colours stay apart for colour-blind readers. Its themes have
  names of their own now (`chartshot capabilities` lists them: paper,
  pastel, cool, soft, mint, crimson, vivid, bold, beside default and
  dark); the old names still draw.

- `chartshot csv` writes that palette, and the guide gives it: blue
  `#075fc9`, amber `#cf7e05`, teal `#189772`, violet `#8865f3`, rose
  `#e759a5`, sky `#3496d4`, red `#d8312e`. The old set had colours that
  look alike to a colour-blind reader from four series on; seven series
  now pass `validate --check-colors`, on light and dark.

- The guide, its description an agent sees first, the README, `chartshot
  help` and the MCP instructions say what draws the chart:
  charts.littleguy.dev's own charting engine, written from scratch in
  Zig, with no browser or JavaScript. Keys that look familiar are read as
  this engine reads them: `validate` says what it did not read, and
  `chartshot capabilities` lists what it does not draw. Without it, the
  option's keys read as another tool's, and that tool's features were
  expected.

- The server refuses a key it does not hold, whichever version of
  chartshot sends it: a stale or mistyped `CHARTSHOT_KEY`, or a
  credentials file's, exits 8 (`unauthorized`) where the chart was
  drawn as if no key were sent. Drawing needs no key. chartshot knows
  the code, `chartshot skill errors` lists it, and the hint says which
  key to fix: `the key from CHARTSHOT_KEY was refused: correct it, or
  unset it`, or for the file's, take it out of that file.

- `chartshot csv` exits 4 when it leaves out a column of the file for a
  cell that is not a number, or for holding nothing but gaps, and says
  so as a warning: `warning a: left out: line 4 is "1O", not a number
  (--gaps draws it, with a gap there)` on stderr, and in `--json`'s
  `warnings`, with the column's name as its `path`. It exited 0 with a
  note, so a reader of the exit alone took a chart short of a series for
  the whole file. The option is written as before; a column of labels
  left out is still unsaid, and exits 0.

- `chartshot csv` names every series under a tenth of the largest, in
  one note (`refunds and margin are under a tenth of revenue`), where it
  named only the smallest. And when the series on one axis are written
  in different units, it says so: `revenue is in $ and margin in %, on
  one axis: --split draws each with its own`.

### Fixed

- `chartshot csv --json` dropped every note stderr has without
  `--json`: what was read as what, a currency taken off, the decimal
  mark, a series that reads flat. The object has them now, as `notes`,
  each line as stderr says it.

- On macOS, in a sandbox that shuts off the system's certificate service
  (Claude Code's, unless `sandbox.enableWeakerNetworkIsolation` is set),
  every call failed `tls: failed to verify certificate: x509: OSStatus
  -26276` and exited 9, as if the server were down. The service is asked
  first, as before; when it cannot answer, chartshot checks the
  certificate itself against the roots macOS ships in `/etc/ssl/cert.pem`,
  the file curl reads, with the same name and dates.

## [0.2.6] - 2026-12-06

### Added

- Nineteen examples, the server's: forms built on a chart type (on bar,
  a waterfall, a bullet, a lollipop and a population pyramid; on line, a
  slope, a bump chart, small multiples and annotated lines; dumbbells
  and a punch card; a waffle and an uptime strip; candles with volume),
  a ridgeline, circle packing and a word cloud, and three small images
  drawn at a size of their own: a sparkline at 240 by 60, a stat tile at
  320 by 160 and benchmark bars at 520 by 220. `chartshot examples`
  lists them, and built in they stand in when the server cannot be
  asked.
- `chartshot examples NAME`, and the MCP tool `chart_reference`, find a
  form by its example's name (`waterfall` is `bar-waterfall`, `punch
  card` is `scatter-punch-card`), or by a variant only one example has
  (`pyramid`). A variant several have (`sideways`) names none of them.

### Changed

- The guide's table of which chart suits the data (`chartshot skill
  choose`) names the forms: a slope or dumbbells for two times
  compared, a bump chart for ranks, a sparkline for a trend in a line of
  text, a bullet for a value against its target, and a waterfall for
  how a total is reached. Its part on examples said they are built in
  and need no network; they are the server's, and the built-in ones
  stand in when it cannot be reached.
- The server's warnings name a title and a legend by their place,
  `title[0].subtext` where they said `title.subtext`, whichever version
  of chartshot asks; the README's example of a warning says so.

## [0.2.5] - 2026-12-04

### Added

- `chartshot validate --svg` checks the option as an SVG is drawn, as
  `render --svg` sends it. A PNG and an SVG can warn differently: text a
  PNG's font lacks, CJK and emoji among it, warns in a PNG and not in an
  SVG, so `validate` of such a chart warned (exit 4, and 5 under
  `--strict`) where `render --svg` drew it with nothing to say.

### Changed

- The README, the guide and `chartshot help mcp` name the server's own
  MCP endpoint, `https://charts.littleguy.dev/mcp`: the same three tools
  as `chartshot mcp`, by the same names, over HTTP, with nothing to
  install.

### Fixed

- `chartshot capabilities` lays out a field of the server's answer that
  holds lists of its own (a row for each item) or limits by plan as a
  section, a table each, as it does the plans. Before, such a field ran
  on in one line. A kind of drawing no command here makes yet is left
  out of the text; `--json` is the answer as it came.
- The guide said the mark is drawn in the bottom right corner, and to
  keep the bottom 17 pixels of a chart free of labels for it. The server
  puts it in a corner clear of the chart's text now, and the advice is
  gone.
- The guide (`chartshot skill option`) said only that text a PNG's font
  lacks, CJK and emoji among it, draws as boxes. The server warns of it
  now in a PNG (exit 4, and `--strict` refuses it), and not in an SVG,
  whose viewer draws it; `validate` checks as for a PNG, and with
  `--svg` as for an SVG.
- The guide's `validate` example showed an error's path as the server
  wrote it before, `series[0].x_axis_index`; it names the option's own
  key now, `series[0].xAxisIndex`.

## [0.2.4] - 2026-12-03

### Changed

- `chartshot csv` reads numbers as a spreadsheet in any country writes
  them. Before, it read `12,500`, `45%` and plain decimals only: a
  German `1.234,56`, a French `1 234,56`, a Swiss `1'234.50`, an Indian
  `1,23,456.78`, a currency (`$1,234.50`, `1.234,50 €`, `CHF 12`), an
  accountant's `(12)` or SAP's `12-` for a negative, and a `−` minus,
  each left its column out, and a German `1.234` was read as 1.234.
  - The decimal mark is the one the file's numbers show: a cell only a
    decimal comma explains (`1,5`, `1.234,5`) or only a point does
    (`3.14`, `1,234.5`). When none shows one, it is a comma in a file of
    semicolons, as a European Excel writes one, and a point otherwise;
    stderr names the cell that decided, or the one the delimiter did, and
    what `--decimal` would read it as. Numbers that show both are read
    each column with its own, and stderr says so. The x column, often
    months or versions that read as numbers (`03.2026`), decides no
    other column's mark.
  - `--decimal comma` or `point` names the mark, over all of these.
  - A currency is taken off its numbers, and stderr names it once a
    column. A column left out for a number another mark would read says
    which, and the cell that showed the mark.
  - `-`, `:`, `n.a.` and `#N/A` are gaps, as an empty cell, `NA`
    and `null` were; so is a formula that failed (`#DIV/0!`, `#VALUE!`,
    LibreOffice's `Err:502`), which stderr counts with the first one's
    line.

### Fixed

- `chartshot csv` drew dates in the file's order: rows out of date
  order made a line on a time axis go back over itself, and bars along
  dates stand out of order, with nothing on stderr. Rows are drawn in
  date order now (rows of one date keep the file's order), and stderr
  names the first row that was out of place.
- `chartshot csv` named a column it left out only when the column held
  a number besides: one of nothing but gaps, or of cells written as
  numbers but read as none (`10:30`), was left out unsaid, though the
  guide says each is named. stderr names them now. A column of labels
  is still left out unsaid.
- `chartshot csv` kept years along x as labels, evenly spaced, so a gap
  of four years (2021, 2025) stood as wide as one. A year alone (`2026`,
  1000 to 2999) is a date now: a line puts it on a time axis, spaced by
  time, and bars keep it as a label, as they keep dates. A line of
  `--every year` is on a time axis too.
- A time axis `chartshot csv` drew labelled the months between two
  years, the days between two months and the hours between two days. Its
  labels are no finer than the dates are written now (`minInterval`): a
  year, a month or a day, and no limit when a time of day is given.
- A date on two rows or more drew a line of `chartshot csv` straight up
  or down between them, a jump that is not in the data, with nothing on
  stderr. stderr names the date and its lines now, and the `--every`
  that sums them into one. `--every day` refused daily dates as "1 day
  apart already" even when a day was on two rows; it sums them now, as
  `--every month` and `year` do for months and years, and a date written
  no finer than the period is never taken for part of one.
- The guide (`chartshot skill option`) said a `\n` in a label's text
  does not break the line and draws as a space. The server breaks the
  line there now, in an axis's labels, a bar's and a pie's, and the
  sentence is gone.

## [0.2.3] - 2026-12-03

`render` of several files no longer earns a 429 for nearly every file
when the server's burst was spent before it began: the pacer learns from
a refusal and from the server's new `RateLimit` header. `chartshot
examples` gives the server's examples, with the built-in ones for when it
cannot be asked, and the line after a chart's warnings fits the server's
new warning of text drawn over other text.

### Changed

- The line after a chart's warnings said the chart "draws without what
  each warning names". The server now also warns of text drawn over
  other text (`warning yAxis[0].name: 'days' overlaps title.subtext
  ...; increase grid[0].top`), which is drawn, so the line says the
  chart draws, but not as asked where each warning points. The guide,
  `help validate` and the MCP tools' descriptions say the same, and
  that overlap depends on the size: validate at the `-w` and `-h` the
  chart will be drawn at. The line is on stderr only; `--json` is
  unchanged.
- `chartshot examples` and the MCP tool `chart_reference` give the
  server's examples (`GET /v1/examples`), kept in the user's cache
  directory for the hour it says, as `capabilities` is. Until now they
  gave a copy built into chartshot, which went stale when the site's
  examples changed: 2 of the 50 had by this release. When the server
  cannot be asked, the built-in copy stands in, and stderr says so
  (`chart_reference` says so in a second text). `examples` takes
  `--timeout` and `--no-retry`, and `chart_reference` is marked as one
  that reaches the network.
- A kept answer is kept byte for byte, so an example prints laid out as
  the server wrote it from the cache too. A copy of the capabilities kept
  by an older chartshot is asked for again, once.

### Fixed

- `render` of several files, begun when the server's burst was already
  spent (by a run just before, a validate loop, another tool on the same
  address), was refused once for nearly every file: each refusal's wait
  of about 2 s kept pace with the pacer's own schedule, so its burst
  never ran out. Seen live as 45 "the server asked for a wait" lines over
  two runs. A refusal now spends the pacer's burst too, so such a run is
  refused once at most. The pacer also reads the server's new `RateLimit`
  header on every answer and slows to what it says is left, so a run
  begun with part of the burst spent is refused nothing. A spent day's
  wait of hours is not sat through: the run stops on the server's
  refusal, as before.
- The guide said `quota_exhausted`'s `retryAfter` lasts "until the day
  turns". The server now sends when its count falls back under the
  limit, which may be minutes.

## [0.2.2] - 2026-12-02

One fix, found by fuzzing: a `Retry-After` past 2^31 seconds, as a date
or a number, no longer overflows the wait.

### Fixed

- A `Retry-After` from the server, or a proxy in front of it, that named
  a date centuries out or more than about 9.2 billion seconds overflowed
  the wait: the `--json` report's `retryAfter` came out negative, and on
  a 429 or a 503 a large enough number was taken for a wait of under a
  second and asked again. A wait is read as at most 2^31 seconds (about
  68 years) now, as a cache's max-age already was. Found by fuzzing.

## [0.2.1] - 2026-12-02

Fixes only. `csv --every` summed or averaged values under a millionth
wrongly, to 0 at worst; `chartshot mcp` ran a tool sent to it as a
notification, spending a chart, and held a signal while it waited for
a message; and built with Go 1.27, chartshot placed some JSON errors in
the wrong column. Two calls that did nothing useful are usage errors
now (exit 1): `csv -y` naming a column twice, and
`url --strict --no-check`.

### Fixed

- Built with Go 1.27, chartshot placed a stray character that is not
  ASCII in an option one to three columns past it (`{"a": é}` said
  column 8, not 7): 1.27's JSON decoder reports such an error after the
  character's last byte, where 1.26 reported it after its first. It is
  placed at its own column under either. A bad escape in a string,
  which 1.27 reports after the whole `\uXXXX` (sometimes partway into
  a character) and quotes, is placed at its backslash. The release
  builds use Go 1.26 and were never affected; `go install` with 1.27
  was. Found by fuzzing under 1.27.
- `chartshot mcp` stopped on Ctrl-C or SIGTERM only once its client sent
  another message or closed stdin: a signal while it waited for one was
  held until then. It ends the session at once now.
- A CSV whose header held control characters, such as a terminal's
  escape sequences, had them written raw to stderr in the hint that
  lists its columns and in the lines on what was drawn. They are written
  out (`\x1b`) there now, as everywhere else chartshot quotes a file's
  text.
- `csv --every` rounded each period to six decimal places at most, so
  values under a millionth came out wrong or as 0: a week of 1e-7 a day
  summed to 1e-6, not 7e-7, and averaged to 0. A sum keeps the places of
  its cells now, and an average four figures however small.
- `csv -y` naming a column twice (`-y pro,free,pro`) drew it twice, as
  two series of one name. It is a usage error now.
- `url --strict --no-check` printed the link and exited 0: --strict
  refuses a link the server warns about, and --no-check asks the server
  nothing, so --strict did nothing. The pair is a usage error now.
- `chartshot mcp` ran a `tools/call` sent as a notification, with no
  id: `render_chart` drew the chart, one of the day's, and no one was
  answered. A notification runs nothing now.

## [0.2.0] - 2026-12-02

`chartshot csv` makes the option from a CSV's columns, so a table is
never typed out as JSON: in panels for series of far-apart sizes, and
summed by week or month for a long file.

- `chartshot csv FILE` prints an option with a CSV's columns as
  its series, ready for `validate` and `render`: `-x` and `-y` pick the
  columns, `--type` the form (line, bar, stacked bars or areas,
  horizontal bars, scatter, pie), and dates go on a time axis. Without
  it, a CSV was charted by typing the table out as JSON; a long one
  cost the whole file twice. `-o FILE` writes the option with
  no shell redirect. A column left out for a cell that is not a number
  is named on stderr, and a column asked for with one is an error at
  its line (`invalid_csv`, exit 3). stderr says, too, when one series
  is under a tenth of another and would read flat on their one axis,
  and when the option is past the 16 KB the server takes without an
  account.
- `chartshot csv --split` puts each series in its own panel, one above
  the next, each with its own axis, for columns whose sizes are far
  apart (visits and signups), and stderr gives the height to render it
  at. By hand, a year of daily visits and signups in two panels meant
  retyping the 365 rows twice.
- `chartshot csv --every week` (or `day`, `month`, `quarter`, `year`)
  sums each column over each period of the dates along x, and leaves
  out a part period at either end, whose sum would read as a dip;
  `--mean` averages each period instead, and keeps them. Summing a year
  of days by week otherwise took awk or python, which command checks
  can refuse; a long file is also past the
  16 KB the server takes without an account until it is summed.
- A CSV not in UTF-8 is refused at its line, with how to save it as
  UTF-8: Excel's plain "CSV" is in the Windows code page, and a column
  named Città would have been drawn as Citt�. The fuzz tests found it.

Fixed, found while writing the fuzz tests new in this release (`make
fuzz`), whose targets now check both:

- An HTML page in place of the server's answer, as a proxy sends, with
  letters such as İ or Ⱥ before its `<title>` was quoted from the wrong
  place, or with enough of them stopped chartshot with a panic. Only
  A to Z are lowercased to find the title now, so nothing moves.
- A Cache-Control max-age too large for a duration overflowed into a
  nonsense time to keep the server's capabilities. Past 2^31 seconds
  it is taken as 2^31, as RFC 9111 has a cache do.

## [0.1.1] - 2026-12-02

Homebrew and Scoop install chartshot, and an `--install` of the skill
no longer writes into Homebrew's copy.

- Homebrew, on macOS and Linux: `brew install kmoneil/tap/chartshot`.
  Scoop, on Windows: `scoop bucket add kmoneil
  https://github.com/kmoneil/scoop-bucket`, then `scoop install
  kmoneil/chartshot`. Each installs the agent skill too, and each
  release moves both, after checking every archive's checksum and build
  provenance.
- `chartshot skill --install DIR` refuses `DIR/chartshot` when it is a
  link (a junction on Windows), and names what it points to, rather
  than write into it. Homebrew's caveats link `~/.claude/skills/chartshot`
  and `~/.agents/skills/chartshot` to the skill in its keg, and an
  `--install` there replaced the keg's file with this binary's. Exit 2,
  `unwritable_output`, as before for a skill that cannot be written.
- The guide for agents (`chartshot skill`) says to keep the option in a
  file beside its image, written with the agent's file-writing tool:
  a shell heredoc is the first reach, and an agent's own command checks
  stop it. Its loop now gives the size flags, `-w`, `-h` and `--dpr`,
  which were otherwise looked up in `chartshot help render` or left at
  600 by 400.

## [0.1.0] - 2026-12-02

The first release. chartshot draws a chart described in JSON (its option:
the series, the axes, the title) through charts.littleguy.dev, and says
what the server would leave out of it, and where, before anything is
drawn.

- `chartshot render`: a PNG or SVG file from an option. Several at once
  into a directory with `-d DIR`, paced to the plan's limit so that none
  is refused for going too fast; `--changed` draws only those whose image
  is older than its option.
- `chartshot validate`: what the server would leave out, at its path in
  the option, with nothing drawn.
- `chartshot url`: the chart as a link that draws it wherever it is
  opened, for a README, an issue or a page (`--markdown`, `--html`).
- `chartshot examples`: a working option for each kind of chart, built
  in, to start from.
- `chartshot capabilities`: what the server draws, what it does not, and
  each plan's limits.
- `chartshot skill`: the guide for AI agents, built in; `--install DIR`
  writes it as a skill.
- `chartshot mcp`: the same work as tools for an agent whose client starts
  MCP servers: `render_chart`, `validate_chart` and `chart_reference`.
- Every command takes `--json`, for one JSON object of a fixed shape, and
  exits with a status that has one meaning: 0 drawn, 4 drawn with
  warnings, and 1 to 9 apart from 4 for what went wrong (`chartshot help`
  lists them).
- A key, once accounts open, is `CHARTSHOT_KEY` or a credentials file.
