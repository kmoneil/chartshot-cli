package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// changedRun is a directory of its own with a.json, a server, and render
// a.json -d out with flags against it.
func changedRun(t *testing.T, chart string) (srv *limited, run func(flags string) result) {
	t.Helper()
	inTempDir(t, map[string]string{"a.json": chart, "a.csv": "city,n\nRome,1\nOslo,2\n"})
	aCacheOfItsOwn(t)
	srv = serveLimited(t)
	return srv, func(flags string) result {
		return srv.chartshot(append([]string{"render", "a.json", "-d", "out"}, strings.Fields(flags)...)...)
	}
}

const drewNone = "chartshot render: drew 0 of 1; 1 unchanged, sent as when drawn\n"

// --changed draws again for an option whose work is done here, of which
// the server is not told: --grey, given the next time, wrote no grey
// image, and said its chart was unchanged (t561). The same run again
// draws nothing.
func TestChangedDrawsForWhatIsDoneHere(t *testing.T) {
	for _, c := range [][2]string{
		{"", "--grey"},
		{"--dpr 2", "--dpi 192"},
		{"--svg -w 600", "--svg -w 158.75mm"},
		{"", "--accept W1001"},
	} {
		_, run := changedRun(t, bars)
		if r := run(c[0] + " --changed"); r.code != 0 || r.stdout == "" {
			t.Fatalf("%q: %+v", c[0], r)
		}
		if r := run(c[1] + " --changed"); r.code != 0 || r.stdout == "" {
			t.Errorf("%q and then %q draws nothing: %+v", c[0], c[1], r)
		}
		if r := run(c[1] + " --changed"); r != (result{0, "", drewNone}) {
			t.Errorf("%q twice: %+v", c[1], r)
		}
		if r := run(c[0] + " --changed"); r.code != 0 || r.stdout == "" {
			t.Errorf("%q and then %q draws nothing: %+v", c[1], c[0], r)
		}
	}
	// An image beside it that is gone is made again.
	_, run := changedRun(t, bars)
	run("--grey --changed")
	if err := os.Remove(filepath.Join("out", "a-grey.png")); err != nil {
		t.Fatal(err)
	}
	if r := run("--grey --changed"); r.stdout != native("out/a.png\nout/a-grey.png\n") {
		t.Errorf("no grey image: %+v", r)
	}
}

// What is done here is in an image's hash where it is asked for, and
// nothing else is: a record from before holds.
func TestSentHashHasWhatIsDoneHere(t *testing.T) {
	sum := sha256.Sum256([]byte("chart\n{}"))
	hash := func(d destination, rules ...string) string {
		var a accepts
		for _, r := range rules {
			if err := a.add(r); err != nil {
				t.Fatal(err)
			}
		}
		return sentHash("chart", []byte("{}"), d, &a)
	}
	plain := destination{path: "a.png", format: "png"}
	if got, want := hash(plain), "sha256:"+hex.EncodeToString(sum[:]); got != want {
		t.Errorf("an image with nothing done here hashes as %s, want %s", got, want)
	}
	seen := map[string]string{hash(plain): "nothing"}
	for name, got := range map[string]string{
		"--grey":            hash(destination{path: "a.png", grey: true}),
		"--frames 4":        hash(destination{path: "a.gif", frames: 4}),
		"--frames 6":        hash(destination{path: "a.gif", frames: 6}),
		"--comment //":      hash(destination{path: "a.txt", comment: "//"}),
		"--comment #":       hash(destination{path: "a.txt", comment: "#"}),
		"--dpi 300":         hash(destination{path: "a.png", dpi: 300}),
		"-w 89mm":           hash(destination{path: "a.svg", paper: [2]string{"89mm", ""}}),
		"-h 89mm":           hash(destination{path: "a.svg", paper: [2]string{"", "89mm"}}),
		"--crop":            hash(destination{path: "a.png", crop: &cropBox{1, 2, 3, 4}}),
		"--accept":          hash(plain, "W1001"),
		"--accept at a key": hash(plain, "W1001@series[0].x"),
	} {
		if other, twice := seen[got]; twice {
			t.Errorf("%s hashes as %s does", name, other)
		}
		seen[got] = name
	}
}

// --strict stops at an image drawn with warnings before, and at one of
// which that is not known: a build's gate passed on the second run
// (t561). One known to have none is not drawn again.
func TestChangedStrictStopsAtWarningsAsDrawn(t *testing.T) {
	warned := strings.Replace(bars, `"bar"`, `"bar", "name": "warn"`, 1)
	_, run := changedRun(t, warned)
	if r := run("--changed"); r.code != 4 {
		t.Fatalf("drawn: %+v", r)
	}
	if r := run("--changed"); r != (result{0, "", drewNone}) {
		t.Errorf("again: %+v", r)
	}
	for range 2 {
		if r := run("--changed --strict"); r.code != 5 || r.stdout != "" {
			t.Errorf("--strict: %+v", r)
		}
	}
	// By file time alone, nothing is known of its warnings.
	if err := os.Remove(filepath.Join("out", drawnFile)); err != nil {
		t.Fatal(err)
	}
	if r := run("--changed"); r.code != 0 || !strings.Contains(r.stderr, "1 unchanged by file time") {
		t.Errorf("no record: %+v", r)
	}
	if r := run("--changed --strict"); r.code != 5 {
		t.Errorf("--strict of an image known by file time: %+v", r)
	}

	srv, run := changedRun(t, bars)
	run("--changed")
	if r := run("--changed --strict"); r != (result{0, "", drewNone}) {
		t.Errorf("--strict of one with none: %+v", r)
	}
	if charts, _, _ := srv.counts(); charts != 1 {
		t.Errorf("%d drawn, want 1", charts)
	}
}

// A run without --changed that draws an image the record has keeps the
// record true, by whichever command: --changed took the dark image for
// the light one (t561). It makes no record of its own.
func TestARecordKnowsWhatWasDrawnBetween(t *testing.T) {
	for _, between := range []string{
		"render a.json -d out --theme dark",
		"render a.json -o out/a.png --theme dark",
		"csv a.csv -o out/a.png",
	} {
		srv, run := changedRun(t, bars)
		run("--changed")
		if r := srv.chartshot(strings.Fields(between)...); r.code != 0 {
			t.Fatalf("%s: %+v", between, r)
		}
		if r := run("--changed"); r.stdout != native("out/a.png\n") {
			t.Errorf("--changed after %s: %+v", between, r)
		}
		if r := run("--changed"); r != (result{0, "", drewNone}) {
			t.Errorf("again: %+v", r)
		}
		// Drawn alike in between, it is as the record has it.
		if r := srv.chartshot("render", "a.json", "-o", "out/a.png"); r.code != 0 {
			t.Fatalf("%+v", r)
		}
		if r := run("--changed"); r != (result{0, "", drewNone}) {
			t.Errorf("after the same drawing alone: %+v", r)
		}
	}
	srv, run := changedRun(t, bars)
	run("")
	srv.chartshot("render", "a.json", "-o", "out/b.png")
	if _, err := os.Stat(filepath.Join("out", drawnFile)); err == nil {
		t.Error("a run without --changed made a record")
	}
}

// A record that is not JSON, two branches' in one after a merge, is said,
// and its images are drawn and not judged by file time (t561).
func TestChangedSaysARecordItCannotRead(t *testing.T) {
	srv, run := changedRun(t, bars)
	run("--changed")
	record := filepath.Join("out", drawnFile)
	conflict := "<<<<<<< HEAD\n" + readString(t, record) + "=======\n>>>>>>> other\n"
	if err := os.WriteFile(record, []byte(conflict), 0o644); err != nil {
		t.Fatal(err)
	}
	earlier := time.Now().Add(-time.Hour)
	if err := os.Chtimes("a.json", earlier, earlier); err != nil {
		t.Fatal(err)
	}
	// Another command leaves it to be said.
	if r := srv.chartshot("render", "a.json", "-o", "out/a.png"); r.code != 0 || r.stderr != "" || readString(t, record) != conflict {
		t.Errorf("render -o: %+v, and the record is\n%s", r, readString(t, record))
	}
	if r := run("--changed"); r.stdout != native("out/a.png\n") || !strings.Contains(r.stderr, "chartshot render: "+record+" could not be read (") {
		t.Errorf("--changed: %+v", r)
	}
	if r := run("--changed"); r != (result{0, "", drewNone}) {
		t.Errorf("written anew: %+v", r)
	}
}
