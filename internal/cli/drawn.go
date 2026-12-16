package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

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
}

// drawnDir is one directory's record, and whether the run changed it:
// each image's hash, and the server's words for what it drew.
type drawnDir struct {
	images, described map[string]string
	dirty             bool
}

// drawnBody is the record's file: a line on what it is, then each image,
// and the server's description of each that had one, which its alt text
// is made from where it is not drawn again (t353). A record written
// before has none, and is read as ever; one read by a chartshot of
// before keeps its images.
type drawnBody struct {
	About     string            `json:"about"`
	Images    map[string]string `json:"images"`
	Described map[string]string `json:"descriptions,omitempty"`
}

// sentHash is the hash of what is sent for an image: the request's body
// and where it goes, a chart's or a diagram's. Every setting that
// changes the image is in the body, so none needs listing here.
func sentHash(kind string, body []byte) string {
	h := sha256.New()
	h.Write([]byte(kind + "\n"))
	h.Write(body)
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// dir is path's directory's record, read from its file the first time;
// the caller holds mu. A file that cannot be read as one is no record.
func (d *drawnRecord) dir(path string) *drawnDir {
	at := filepath.Dir(path)
	if d.dirs == nil {
		d.dirs = map[string]*drawnDir{}
	}
	if r, ok := d.dirs[at]; ok {
		return r
	}
	r := &drawnDir{images: map[string]string{}, described: map[string]string{}}
	if data, err := os.ReadFile(filepath.Join(at, drawnFile)); err == nil {
		var body drawnBody
		if json.Unmarshal(data, &body) == nil && body.Images != nil {
			r.images = body.Images
			if body.Described != nil {
				r.described = body.Described
			}
		}
	}
	d.dirs[at] = r
	return r
}

// unchanged is why the image at path, which input draws as hash, need
// not be drawn again, and the server's description of it where the
// record has one; "" when it must be: it is not there, or what drew it
// was other. With no record of it, it is newer than input or not, by
// file time, and hash is kept for the next run.
func (d *drawnRecord) unchanged(path, input, hash string) (why, described string) {
	if _, err := os.Stat(path); err != nil {
		return "", ""
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	r := d.dir(path)
	name := filepath.Base(path)
	if was, ok := r.images[name]; ok {
		if was == hash {
			return report.UnchangedSent, r.described[name]
		}
		return "", ""
	}
	if !newer(path, input) {
		return "", ""
	}
	r.images[name], r.dirty = hash, true
	return report.UnchangedNewer, ""
}

// keep records that the image at path was drawn from what hashes as
// hash, and the server's description of it, "" for none.
func (d *drawnRecord) keep(path, hash, described string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	r := d.dir(path)
	name := filepath.Base(path)
	if r.images[name] != hash || r.described[name] != described {
		r.images[name], r.dirty = hash, true
		if described == "" {
			delete(r.described, name)
		} else {
			r.described[name] = described
		}
	}
}

// save writes each record the run changed, and is what could not be
// written, said as a note, or "" for none.
func (d *drawnRecord) save() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var failed []string
	for at, r := range d.dirs {
		if !r.dirty {
			continue
		}
		data, _ := json.MarshalIndent(drawnBody{
			About:     "what chartshot render --changed drew each image here from; keep it with the images",
			Images:    r.images,
			Described: r.described,
		}, "", "  ")
		path := filepath.Join(at, drawnFile)
		if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
			failed = append(failed, path+": "+pathReason(err))
		}
	}
	if len(failed) == 0 {
		return ""
	}
	return "the record of what drew each image could not be written, so the next --changed goes by file time: " + strings.Join(failed, "; ")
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
