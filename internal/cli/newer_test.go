package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/skill"
)

// namingServer answers every request with a recording, and names the
// release in the header when one is set.
type namingServer struct {
	url     string
	release atomic.Pointer[string]
}

func serveNamingRelease(t *testing.T, recording, release string) *namingServer {
	t.Helper()
	rec := apitest.Load(t, recording)
	s := &namingServer{}
	s.release.Store(&release)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if v := *s.release.Load(); v != "" {
			w.Header().Set(api.HeaderRelease, v)
		}
		rec.Write(w)
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// at runs chartshot against the server at the time given, the option on
// stdin.
func (s *namingServer) at(when time.Time, argv ...string) result {
	var out, errb bytes.Buffer
	code := Main(context.Background(), argv, Env{
		Stdin:  strings.NewReader(`{"series":[]}`),
		Stdout: &out,
		Stderr: &errb,
		Getenv: func(k string) string {
			if k == api.EnvBaseURL {
				return s.url
			}
			return ""
		},
		Now: func() time.Time { return when },
	})
	return result{code, out.String(), errb.String()}
}

// asRelease makes this chartshot the release version, upgraded by
// upgrade, for the test.
func asRelease(t *testing.T, version, upgrade string) {
	t.Helper()
	wasRelease, wasUpgrade := thisRelease, thisUpgrade
	thisRelease = func() string { return version }
	thisUpgrade = func() string { return upgrade }
	t.Cleanup(func() { thisRelease, thisUpgrade = wasRelease, wasUpgrade })
}

// newerOf is the newer field of a --json report, nil when it has none.
func newerOf(t *testing.T, r result) *struct{ Version, Upgrade string } {
	t.Helper()
	var o struct {
		Newer *struct{ Version, Upgrade string } `json:"newer"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &o); err != nil {
		t.Fatalf("not the object: %v\n%s", err, r.stdout)
	}
	return o.Newer
}

func TestANewerReleaseIsSaidOnceADay(t *testing.T) {
	aCacheOfItsOwn(t)
	asRelease(t, "0.3.2", "brew upgrade chartshot")
	srv := serveNamingRelease(t, "validate_clean", "0.4.1")
	day := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	const line = "chartshot 0.4.1 is out, and this is 0.3.2: brew upgrade chartshot\n"

	// The run that hears it says it, after what the run had to say, and
	// its exit is its own.
	r := srv.at(day, "validate", "-")
	if r.code != 0 || r.stdout != "ok\n" || r.stderr != line {
		t.Fatalf("%+v", r)
	}
	// Not again that day, from the server or from the cache.
	if r := srv.at(day.Add(23*time.Hour), "validate", "-"); r.stderr != "" {
		t.Errorf("said twice in a day: %q", r.stderr)
	}
	if r := srv.at(day.Add(time.Hour), "url", "-"); r.code != 0 || r.stderr != "" {
		t.Errorf("url: %+v", r)
	}
	// --json has it every time, and stderr nothing.
	r = srv.at(day.Add(2*time.Hour), "validate", "-", "--json")
	if n := newerOf(t, r); r.stderr != "" || n == nil || n.Version != "0.4.1" || n.Upgrade != "brew upgrade chartshot" {
		t.Errorf("--json: newer %+v, stderr %q", n, r.stderr)
	}
	// A day on, any command says it again from what was kept, one that
	// asks no server too.
	if r := srv.at(day.Add(25*time.Hour), "url", "-"); r.code != 0 || r.stderr != line {
		t.Errorf("a day on: %+v", r)
	}
	// A release newer still is news: said at once.
	v := "0.4.2"
	srv.release.Store(&v)
	if r := srv.at(day.Add(26*time.Hour), "validate", "-"); r.stderr != strings.ReplaceAll(line, "0.4.1", "0.4.2") {
		t.Errorf("0.4.2: %q", r.stderr)
	}
}

func TestNoNewerReleaseIsSaidOfACurrentOrADevBuild(t *testing.T) {
	aCacheOfItsOwn(t)
	srv := serveNamingRelease(t, "validate_clean", "0.4.1")
	now := time.Now()
	// The tests' own build is no release: dev.
	if r := srv.at(now, "validate", "-"); r.stderr != "" {
		t.Errorf("a dev build: %q", r.stderr)
	}
	for _, this := range []string{"0.4.1", "0.4.2", "1.0.0"} {
		asRelease(t, this, "brew upgrade chartshot")
		if r := srv.at(now, "validate", "-"); r.stderr != "" {
			t.Errorf("%s: %q", this, r.stderr)
		}
		if n := newerOf(t, srv.at(now, "validate", "-", "--json")); n != nil {
			t.Errorf("%s: newer %+v", this, n)
		}
	}
}

func TestAReleaseNamedOddlyIsNotKept(t *testing.T) {
	aCacheOfItsOwn(t)
	asRelease(t, "0.3.2", "brew upgrade chartshot")
	for _, v := range []string{"latest", "0.5.0-rc.1", "0.5", "1.2.3.4", "0.5.x", "x9.9.9", "9.9.9 beta"} {
		srv := serveNamingRelease(t, "validate_clean", v)
		if r := srv.at(time.Now(), "validate", "-"); r.stderr != "" {
			t.Errorf("%q: %q", v, r.stderr)
		}
		if _, err := os.Stat(copyOf(srv.url, answerRelease)); err == nil {
			t.Errorf("%q was kept", v)
		}
	}
	// With its v, it is a release.
	srv := serveNamingRelease(t, "validate_clean", "v0.4.1")
	if r := srv.at(time.Now(), "validate", "-"); !strings.HasPrefix(r.stderr, "chartshot 0.4.1 is out") {
		t.Errorf("v0.4.1: %q", r.stderr)
	}
	// What one server named is not another's.
	other := serveNamingRelease(t, "validate_clean", "")
	if r := other.at(time.Now(), "url", "-"); r.stderr != "" {
		t.Errorf("another server's release: %q", r.stderr)
	}
}

// A refusal names the release too, and the line comes after the error.
func TestANewerReleaseIsSaidAfterAnError(t *testing.T) {
	aCacheOfItsOwn(t)
	asRelease(t, "0.3.2", "brew upgrade chartshot")
	srv := serveNamingRelease(t, "bad_parameter", "0.4.1")
	r := srv.at(time.Now(), "validate", "-")
	if r.code != exitcode.Refused.Int() || !strings.Contains(r.stderr, "(bad_parameter)") || !strings.HasSuffix(r.stderr, "\nchartshot 0.4.1 is out, and this is 0.3.2: brew upgrade chartshot\n") {
		t.Errorf("%+v", r)
	}
}

func TestVersionSaysANewerReleaseEachTime(t *testing.T) {
	aCacheOfItsOwn(t)
	asRelease(t, "0.3.2", "scoop update chartshot")
	srv := serveNamingRelease(t, "validate_clean", "0.4.1")
	now := time.Now()
	srv.at(now, "validate", "-")
	for range 2 {
		r := srv.at(now, "version")
		if r.code != 0 || strings.Count(r.stdout, "\n") != 1 || r.stderr != "chartshot 0.4.1 is out, and this is 0.3.2: scoop update chartshot\n" {
			t.Errorf("%+v", r)
		}
	}
	if n := newerOf(t, srv.at(now, "version", "--json")); n == nil || n.Upgrade != "scoop update chartshot" {
		t.Errorf("version --json: %+v", n)
	}
}

func TestSkillSaysItsGuideIsAnOlderOnes(t *testing.T) {
	aCacheOfItsOwn(t)
	asRelease(t, "0.3.2", "https://github.com/kmoneil/chartshot-cli/releases/latest")
	srv := serveNamingRelease(t, "validate_clean", "0.4.1")
	now := time.Now()
	srv.at(now, "validate", "-", "--json")

	want := "This guide is chartshot 0.3.2's, and 0.4.1 is out: what it says of limits, options and commands may be out of date. " +
		"Upgrade from https://github.com/kmoneil/chartshot-cli/releases/latest, then run `chartshot skill` again.\n\n"
	for _, argv := range [][]string{{"skill"}, {"skill", "render"}, {"skill", "--all"}} {
		r := srv.at(now, argv...)
		if r.code != 0 || !strings.HasPrefix(r.stdout, want) || r.stderr != "" {
			t.Errorf("%s: %+v", strings.Join(argv, " "), r)
		}
	}
	if r := srv.at(now, "skill"); r.stdout != want+skill.Short() {
		t.Errorf("the guide after the line is not the guide:\n%s", r.stdout)
	}
	// --json: the guide field is the guide alone, and newer says it.
	r := srv.at(now, "skill", "--json")
	var o struct {
		Guide string `json:"guide"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &o); err != nil || o.Guide != skill.Short() || newerOf(t, r) == nil {
		t.Errorf("skill --json: %v\n%s", err, r.stdout)
	}
}

func TestOnlyAReleaseIsOne(t *testing.T) {
	for v, want := range map[string]bool{
		"0.4.1": true, "v0.4.1": true, "10.20.30": true,
		"dev": false, "": false, "0.4": false, "0.4.1.2": false, "0.4.1-rc.1": false,
		"0.4.0-23-gf548581": false, "0.4.0-23-gf548581-dirty": false, "0.4.1+meta": false,
		"0..1": false, "-1.0.0": false, "1234567890.0.0": false,
	} {
		if _, ok := releaseOf(v); ok != want {
			t.Errorf("%q: %t, want %t", v, ok, want)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.3.2", "0.4.1", true},
		{"0.4.1", "0.4.1", false},
		{"0.4.2", "0.4.1", false},
		{"0.9.9", "0.10.0", true},
		{"0.4.1", "1.0.0", true},
		{"dev", "0.4.1", false},
		{"0.4.1", "latest", false},
	} {
		if got := olderRelease(c.a, c.b); got != c.want {
			t.Errorf("%s older than %s: %t, want %t", c.a, c.b, got, c.want)
		}
	}
}

func TestTheUpgradeIsTheInstallsOwn(t *testing.T) {
	const page = "https://github.com/kmoneil/chartshot-cli/releases/latest"
	for _, c := range []struct {
		exe         string
		goInstalled bool
		want        string
	}{
		{"/opt/homebrew/Cellar/chartshot/0.4.1/bin/chartshot", false, "brew upgrade chartshot"},
		{"/usr/local/Cellar/chartshot/0.4.1/bin/chartshot", false, "brew upgrade chartshot"},
		{"/home/linuxbrew/.linuxbrew/Cellar/chartshot/0.4.1/bin/chartshot", false, "brew upgrade chartshot"},
		{`C:\Users\a\scoop\apps\chartshot\0.4.1\chartshot.exe`, false, "scoop update chartshot"},
		{`C:\ProgramData\scoop\apps\chartshot\current\chartshot.exe`, false, "scoop update chartshot"},
		{"/home/a/go/bin/chartshot", true, "go install github.com/kmoneil/chartshot-cli/cmd/chartshot@latest"},
		{"/usr/local/bin/chartshot", false, page},
		{`C:\tools\chartshot.exe`, false, page},
		{"", false, page},
		// Another formula's Cellar is not chartshot's.
		{"/opt/homebrew/Cellar/chartshot-extra/1.0/bin/chartshot", false, page},
	} {
		if got := upgradeHow(c.exe, c.goInstalled); got != c.want {
			t.Errorf("%s: %q, want %q", c.exe, got, c.want)
		}
	}
}
