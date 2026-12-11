package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/buildinfo"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A newer chartshot (t252). The guide is the one built in, so a chartshot
// left behind teaches what the server no longer says: a session on 0.3.2
// built a dashboard to fit the 16 KB its guide gave, when the server took
// 64. The server names the current release in a header of each answer
// (api.HeaderRelease); the release last named is kept in the user's
// cache directory, a file for each server, as its answers are. When this
// chartshot is a release older than that, the report's newer field says
// so on every run, and stderr says it once a day, with how to upgrade.
// skill opens its guide with it, and version says it each time.

// answerRelease is where the release a server names is kept.
var answerRelease = answer{dir: "release"}

// releaseKept is what is kept of the release a server names.
type releaseKept struct {
	// Server is the address it came from.
	Server string `json:"server"`
	// Latest is the release it named last, "0.4.1".
	Latest string `json:"latest"`
	// Said is when stderr last said it was newer than the chartshot that
	// ran, zero for not since it was first heard.
	Said time.Time `json:"said,omitzero"`
}

// sayNewerEvery is how often stderr says a newer chartshot is out.
const sayNewerEvery = 24 * time.Hour

// thisRelease is this chartshot's version when it is a release ("0.4.1",
// not a build of no tag or with changes), and "" otherwise: only a
// release is told of a newer one. A variable, so that a test is a
// release.
var thisRelease = func() string {
	v, _, modified := buildinfo.Info()
	if _, ok := releaseOf(v); !ok || modified {
		return ""
	}
	return v
}

// thisUpgrade is how this chartshot is upgraded, read from where it is
// and how it was built. A variable, so that a test says.
var thisUpgrade = func() string {
	exe, err := os.Executable()
	if err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
	}
	return upgradeHow(exe, buildinfo.GoInstalled())
}

// upgradeHow is how the chartshot at exe is upgraded: the command of the
// package manager it is in, go install's for a build of go install, and
// otherwise the page of the latest release.
func upgradeHow(exe string, goInstalled bool) string {
	p := strings.ToLower(strings.ReplaceAll(exe, `\`, "/"))
	switch {
	case strings.Contains(p, "/cellar/chartshot/"):
		return "brew upgrade chartshot"
	case strings.Contains(p, "/scoop/apps/chartshot/"):
		return "scoop update chartshot"
	case goInstalled:
		return "go install github.com/kmoneil/chartshot-cli/cmd/chartshot@latest"
	}
	return "https://github.com/kmoneil/chartshot-cli/releases/latest"
}

// releaseOf is a release's version as numbers, major, minor and patch,
// with or without its v; ok is false for any other version (dev, a
// pre-release, a build past a tag).
func releaseOf(v string) (r [3]int, ok bool) {
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return r, false
	}
	for i, p := range parts {
		if p == "" || len(p) > 9 || strings.Trim(p, "0123456789") != "" {
			return r, false
		}
		r[i], _ = strconv.Atoi(p)
	}
	return r, true
}

// olderRelease is whether release a is older than release b.
func olderRelease(a, b string) bool {
	ra, okA := releaseOf(a)
	rb, okB := releaseOf(b)
	return okA && okB && slices.Compare(ra[:], rb[:]) < 0
}

// releaseNews is what one run knows of a newer chartshot.
type releaseNews struct {
	// path is where the server's release is kept, and kept what is.
	path string
	kept releaseKept
	// this is this chartshot's release, and newer the newer one, nil
	// when there is none.
	this  string
	newer *report.Newer
}

// releaseNews keeps the release the run heard the server name, when it
// heard one that is not the one kept, and says whether this chartshot is
// older. A release first heard has not been said.
func (inv *Invocation) releaseNews() releaseNews {
	base, err := api.ResolveBaseURL(inv.Getenv(api.EnvBaseURL))
	if err != nil {
		return releaseNews{}
	}
	n := releaseNews{path: copyOf(base, answerRelease)}
	if n.path == "" {
		return n
	}
	if data, err := os.ReadFile(n.path); err == nil {
		if json.Unmarshal(data, &n.kept) != nil || n.kept.Server != base {
			n.kept = releaseKept{}
		}
	}
	if h := inv.heard.Load(); h != nil {
		v := strings.TrimPrefix(strings.TrimSpace(*h), "v")
		if _, ok := releaseOf(v); ok && v != n.kept.Latest {
			n.kept = releaseKept{Server: base, Latest: v}
			writeKept(n.path, n.kept)
		}
	}
	if n.kept.Latest == "" {
		return n
	}
	if n.this = thisRelease(); olderRelease(n.this, n.kept.Latest) {
		n.newer = &report.Newer{Version: n.kept.Latest, Upgrade: thisUpgrade()}
	}
	return n
}

// line is the line that says a newer chartshot is out, and how to
// upgrade to it.
func (n releaseNews) line() string {
	return fmt.Sprintf("chartshot %s is out, and this is %s: %s\n", n.newer.Version, n.this, n.newer.Upgrade)
}

// tellNewer puts a newer chartshot in the report, after the command has
// run: the newer field, and without --json the line on stderr, once a
// day. A command that has said it itself (skill, version) has set Newer,
// and is left as it is. The line is said only once its time is kept, so
// a cache that cannot be written never has it said on every run.
func (inv *Invocation) tellNewer(rep *report.Report) {
	n := inv.releaseNews()
	if n.newer == nil || rep.Newer != nil {
		return
	}
	rep.Newer = n.newer
	now := inv.now()
	if since := now.Sub(n.kept.Said); inv.JSON || (since >= 0 && since < sayNewerEvery) {
		return
	}
	n.kept.Said = now.UTC()
	if writeKept(n.path, n.kept) {
		rep.Notice = n.line()
	}
}
