package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// drawnFile is --changed's record of what each image in a directory was
// drawn from, kept beside them (t242): a fresh checkout gives every file
// the checkout's time, so by file time alone it redrew all or nothing,
// and a CI build could not use it. Kept with the images, it is checked
// in with them.
const drawnFile = ".chartshot-drawn.json"

// drawnRecord is the records of a run's directories, as its workers
// share them: each image's name and the hash of what drew it.
type drawnRecord struct {
	mu   sync.Mutex
	dirs map[string]*drawnDir
	// changed is whether the run is --changed's, which makes a record.
	// Any other keeps the one that is there true of the images it draws:
	// one drawn under --theme dark between two runs of --changed was
	// taken by the second for the light one (t561).
	changed bool
}

// drawnDir is one directory's record, and whether the run changed it:
// each image's hash, the server's words for what it drew, and how many
// of its warnings counted.
type drawnDir struct {
	images, described map[string]string
	warnings          map[string]int
	sizes             map[string]drawnScale
	dirty             bool
	// found is whether there was a record to read, and unread why the one
	// there could not be, "" for none.
	found  bool
	unread string
}

// drawnBody is the record's file: a line on what it is, then each image,
// and the server's description of each that had one, which its alt text
// is made from where it is not drawn again (t353), and how many warnings
// it was drawn with, which --strict stops at. A record written before has
// neither, and is read as ever; one read by a chartshot of before keeps
// its images.
type drawnBody struct {
	About     string            `json:"about"`
	Images    map[string]string `json:"images"`
	Described map[string]string `json:"descriptions,omitempty"`
	Warnings  map[string]int    `json:"warnings,omitempty"`
	// Sizes is --same-text's: what it measured each diagram at.
	Sizes map[string]drawnScale `json:"sizes,omitempty"`
}

// drawnScale is a diagram's own width and the scale --max-width draws it
// at, by the hash of the request that told it.
type drawnScale struct {
	Sent  string  `json:"sent"`
	Own   float64 `json:"own"`
	Scale float64 `json:"scale"`
}

// size is what the record has of the diagram drawn to path, measured by
// what hashes as hash; false with none, or where the run is not one of
// --changed.
func (d *drawnRecord) size(path, hash string) (own, scale float64, ok bool) {
	if !d.changed {
		return 0, 0, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.dir(path).sizes[filepath.Base(path)]
	return s.Own, s.Scale, s.Sent == hash && s.Own > 0 && s.Scale > 0
}

// keepSize records what the diagram drawn to path was measured at, in a
// run of --changed.
func (d *drawnRecord) keepSize(path string, s drawnScale) {
	if !d.changed {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	r := d.dir(path)
	r.sizes[filepath.Base(path)], r.dirty = s, true
}

// sentHash is the hash of what draws an image: the request's body and
// where it goes, a chart's or a diagram's, which holds every setting the
// server draws by; and what is done here to what it drew, each only where
// it is asked for, so that a record from before holds for the rest.
func sentHash(kind string, body []byte, dest destination, accept *accepts) string {
	h := sha256.New()
	h.Write([]byte(kind + "\n"))
	h.Write(body)
	for _, step := range dest.madeHere(accept) {
		h.Write([]byte("\n" + step))
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// madeHere is what is done here to an image drawn for d, as the options
// that ask for it: the server is not told of any, and --grey given to a
// run of --changed wrote no grey image, its chart being sent as when
// drawn (t561). --accept is one, as it says which warnings count.
func (d destination) madeHere(accept *accepts) []string {
	var steps []string
	add := func(asked bool, step string, v ...any) {
		if asked {
			steps = append(steps, fmt.Sprintf(step, v...))
		}
	}
	add(d.grey, "--grey")
	add(d.frames > 0, "--frames %d", d.frames)
	add(d.comment != "", "--comment %s", d.comment)
	add(d.dpi > 0, "--dpi %d", d.dpi)
	add(d.paper != [2]string{}, "-w %s -h %s", d.paper[0], d.paper[1])
	if d.crop != nil {
		add(true, "--crop %v", *d.crop)
	}
	if accept != nil {
		for _, rule := range accept.rules {
			add(true, "--accept %s@%s", rule.code, rule.at)
		}
	}
	return steps
}

// files is each file an image drawn for d is written to: its own, and
// --grey's or --frames' beside it.
func (d destination) files() []string {
	files := []string{d.path}
	if d.grey {
		files = append(files, greyPath(d.path))
	}
	if d.frames > 0 {
		files = append(files, framesPath(d.path))
	}
	return files
}

// dir is path's directory's record, read from its file the first time;
// the caller holds mu. A file that cannot be read as one, a merge's
// conflict in it, is no record, and unread says why.
func (d *drawnRecord) dir(path string) *drawnDir {
	at := filepath.Dir(path)
	if d.dirs == nil {
		d.dirs = map[string]*drawnDir{}
	}
	if r, ok := d.dirs[at]; ok {
		return r
	}
	r := &drawnDir{}
	var body drawnBody
	data, err := os.ReadFile(filepath.Join(at, drawnFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		r.unread = pathReason(err)
	case json.Unmarshal(data, &body) != nil || body.Images == nil:
		r.unread, body = "it is not the JSON --changed writes, as after a merge's conflict", drawnBody{}
	default:
		r.found = true
	}
	r.images, r.described, r.warnings, r.sizes = body.Images, body.Described, body.Warnings, body.Sizes
	if r.images == nil {
		r.images = map[string]string{}
	}
	if r.described == nil {
		r.described = map[string]string{}
	}
	if r.warnings == nil {
		r.warnings = map[string]int{}
	}
	if r.sizes == nil {
		r.sizes = map[string]drawnScale{}
	}
	d.dirs[at] = r
	return r
}

// unchanged is why the image at dest, which input draws as hash, need
// not be drawn again, and the server's description of it where the
// record has one; "" when it must be: it or a file beside it is not
// there, what drew it was other, or it is not known to be free of the
// warnings strict stops at. With no record of it, it is newer than input
// or not, by file time, and hash is kept for the next run; with one that
// cannot be read, it is drawn.
func (d *drawnRecord) unchanged(dest destination, input, hash string, strict bool) (why, described string) {
	files := dest.files()
	for _, f := range files {
		if _, err := os.Stat(f); err != nil {
			return "", ""
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	r := d.dir(dest.path)
	name := filepath.Base(dest.path)
	if counted, known := r.warnings[name]; strict && (counted > 0 || !known) {
		return "", ""
	}
	if was, ok := r.images[name]; ok {
		if was == hash {
			return report.UnchangedSent, r.described[name]
		}
		return "", ""
	}
	if r.unread != "" || slices.ContainsFunc(files, func(f string) bool { return !newer(f, input) }) {
		return "", ""
	}
	r.images[name], r.dirty = hash, true
	return report.UnchangedNewer, ""
}

// keep records that the image at path was drawn from what hashes as
// hash, with the server's description of it and how many of its warnings
// counted, from rep, its report; nothing of one not written, or where
// there is no record and the run makes none.
func (d *drawnRecord) keep(path, hash string, rep report.Report) {
	if path == "-" || rep.Exit != exitcode.OK && rep.Exit != exitcode.Warnings {
		return
	}
	described, counted := "", 0
	if len(rep.Outputs) > 0 {
		described = rep.Outputs[0].Description
	}
	for _, w := range rep.Warnings {
		if !w.Accepted {
			counted++
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	r := d.dir(path)
	if !d.changed && !r.found {
		return
	}
	name := filepath.Base(path)
	if was, known := r.warnings[name]; known && was == counted && r.images[name] == hash && r.described[name] == described {
		return
	}
	r.images[name], r.warnings[name], r.dirty = hash, counted, true
	if described == "" {
		delete(r.described, name)
	} else {
		r.described[name] = described
	}
}

// keepOne keeps the record beside one image drawn alone, where there is
// one (keep), with a note where it could not be written.
func keepOne(path, hash string, rep report.Report) []string {
	d := &drawnRecord{}
	d.keep(path, hash, rep)
	return d.save()
}

// save writes each record the run changed, and is a note of what could
// not be written, and of each record that could not be read.
func (d *drawnRecord) save() (notes []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var failed []string
	for _, at := range slices.Sorted(maps.Keys(d.dirs)) {
		r := d.dirs[at]
		if d.changed && r.unread != "" {
			notes = append(notes, fmt.Sprintf("%s could not be read (%s), so nothing here was taken as drawn, and it is written anew", filepath.Join(at, drawnFile), r.unread))
		}
		if !r.dirty {
			continue
		}
		data, _ := json.MarshalIndent(drawnBody{
			About:     "what chartshot render --changed drew each image here from; keep it with the images",
			Images:    r.images,
			Described: r.described,
			Warnings:  r.warnings,
			Sizes:     r.sizes,
		}, "", "  ")
		path := filepath.Join(at, drawnFile)
		if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
			failed = append(failed, path+": "+pathReason(err))
		}
	}
	if len(failed) > 0 {
		notes = append(notes, "the record of what drew each image could not be written, so the next --changed goes by file time: "+strings.Join(failed, "; "))
	}
	return notes
}

// newer is whether the image at path is there and no older than input.
func newer(path, input string) bool {
	img, err := os.Stat(path)
	if err != nil {
		return false
	}
	in, err := os.Stat(input)
	return err == nil && !img.ModTime().Before(in.ModTime())
}

// skippedLook is the report of an image --changed did not draw again,
// as a tag needs it: the size it shows at, read off the file, and the
// server's description of it, the record's, so that its tag is a drawn
// one's (t353). With neither, a second run's tags had no width and
// height, a 400 by 120 PNG at --dpr 2 showing at twice its size, and
// each alt fell back to the chart's title, or Chart. An image whose size
// cannot be read has none, as before.
func skippedLook(path string, body []byte, described string) report.Report {
	ratio := ratioSent(body)
	w, h := sizeOnDisk(path, ratio)
	if w <= 0 || h <= 0 {
		w, h = 0, 0
		if described == "" {
			return report.Report{}
		}
	}
	return report.Report{Outputs: []report.Output{{Path: path, Width: w, Height: h, PixelRatio: ratio, Description: described}}}
}

// ratioSent is the pixelRatio a request's body asks for; the server's
// 1 where it asks none.
func ratioSent(body []byte) float64 {
	var sent struct {
		PixelRatio float64 `json:"pixelRatio"`
	}
	if json.Unmarshal(body, &sent) != nil || sent.PixelRatio <= 0 {
		return 1
	}
	return sent.PixelRatio
}

// sizeOnDisk is the size in CSS pixels of the image at path: a PNG's or
// a GIF's pixels over ratio, the pixels to one; an SVG's own width and
// height. 0, 0 for a file that is none of these, or is not there.
func sizeOnDisk(path string, ratio float64) (int, int) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	head := make([]byte, 4096)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	var w, h float64
	switch {
	case len(head) >= 24 && bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")) && string(head[12:16]) == "IHDR":
		w, h = float64(binary.BigEndian.Uint32(head[16:20]))/ratio, float64(binary.BigEndian.Uint32(head[20:24]))/ratio
	case len(head) >= 10 && (bytes.HasPrefix(head, []byte("GIF87a")) || bytes.HasPrefix(head, []byte("GIF89a"))):
		w, h = float64(binary.LittleEndian.Uint16(head[6:8]))/ratio, float64(binary.LittleEndian.Uint16(head[8:10]))/ratio
	default:
		w, h = svgSize(head)
	}
	return int(math.Round(w)), int(math.Round(h))
}

// svgRoot is an SVG's root element, and svgSide a width or a height on
// it, in pixels: stroke-width and the like are not, a dash before them.
var (
	svgRoot = regexp.MustCompile(`<svg\b[^>]*>`)
	svgSide = regexp.MustCompile(`\s(width|height)="([0-9.]+)(?:px)?"`)
)

// svgSize is the width and height on the root of the SVG that head
// begins, 0 for one it has not.
func svgSize(head []byte) (w, h float64) {
	for _, m := range svgSide.FindAllSubmatch(svgRoot.Find(head), -1) {
		v, _ := strconv.ParseFloat(string(m[2]), 64)
		if string(m[1]) == "width" {
			w = v
		} else {
			h = v
		}
	}
	return w, h
}
