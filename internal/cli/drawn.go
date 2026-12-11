package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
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

// drawnDir is one directory's record, and whether the run changed it.
type drawnDir struct {
	images map[string]string
	dirty  bool
}

// drawnBody is the record's file: a line on what it is, then each image.
type drawnBody struct {
	About  string            `json:"about"`
	Images map[string]string `json:"images"`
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
	r := &drawnDir{images: map[string]string{}}
	if data, err := os.ReadFile(filepath.Join(at, drawnFile)); err == nil {
		var body drawnBody
		if json.Unmarshal(data, &body) == nil && body.Images != nil {
			r.images = body.Images
		}
	}
	d.dirs[at] = r
	return r
}

// unchanged is why the image at path, which input draws as hash, need
// not be drawn again; "" when it must be: it is not there, or what drew
// it was other. With no record of it, it is newer than input or not, by
// file time, and hash is kept for the next run.
func (d *drawnRecord) unchanged(path, input, hash string) string {
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	r := d.dir(path)
	name := filepath.Base(path)
	if was, ok := r.images[name]; ok {
		if was == hash {
			return report.UnchangedSent
		}
		return ""
	}
	if !newer(path, input) {
		return ""
	}
	r.images[name], r.dirty = hash, true
	return report.UnchangedNewer
}

// keep records that the image at path was drawn from what hashes as hash.
func (d *drawnRecord) keep(path, hash string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	r := d.dir(path)
	if r.images[filepath.Base(path)] != hash {
		r.images[filepath.Base(path)], r.dirty = hash, true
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
			About:  "what chartshot render --changed drew each image here from; keep it with the images",
			Images: r.images,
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
