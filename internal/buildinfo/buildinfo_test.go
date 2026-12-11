package buildinfo

import (
	"runtime/debug"
	"testing"
)

func info(mainVersion string, settings ...string) *debug.BuildInfo {
	bi := &debug.BuildInfo{}
	bi.Main.Version = mainVersion
	for i := 0; i+1 < len(settings); i += 2 {
		bi.Settings = append(bi.Settings, debug.BuildSetting{Key: settings[i], Value: settings[i+1]})
	}
	return bi
}

func TestLine(t *testing.T) {
	const rev = "abc1234def5678abc1234def5678abc1234def56"
	cases := []struct {
		name            string
		version, commit string
		info            *debug.BuildInfo
		want            string
	}{
		{"linked with both", "0.1.0", "abc1234", nil, "chartshot 0.1.0 (abc1234)"},
		{"a tag's v is dropped", "v0.1.0", "abc1234", nil, "chartshot 0.1.0 (abc1234)"},
		{"linked values win over the toolchain's", "0.1.0", "abc1234", info("v9.9.9", "vcs.revision", rev), "chartshot 0.1.0 (abc1234)"},
		{"go install of a tag", "", "", info("v0.2.0"), "chartshot 0.2.0"},
		{"go build in a clean checkout", "", "", info("(devel)", "vcs.revision", rev, "vcs.modified", "false"), "chartshot dev (abc1234)"},
		{"go build with changes", "", "", info("(devel)", "vcs.revision", rev, "vcs.modified", "true"), "chartshot dev (abc1234, modified)"},
		{"a version that says dirty is not said twice", "", "", info("v0.1.1-0.20261202121500-abc1234def56+dirty", "vcs.revision", rev, "vcs.modified", "true"), "chartshot 0.1.1-0.20261202121500-abc1234def56+dirty (abc1234)"},
		{"a described version says dirty itself", "0.1.0-3-gabc1234-dirty", "abc1234", nil, "chartshot 0.1.0-3-gabc1234-dirty (abc1234)"},
		{"no tag yet, so no version", "", "", info("v0.0.0-20261202123952-d09535df5613+dirty", "vcs.revision", rev, "vcs.modified", "true"), "chartshot dev (abc1234, modified)"},
		{"linked commit, the toolchain knows of changes", "", "d09535d", info("v0.0.0-20261202123952-d09535df5613+dirty", "vcs.revision", rev, "vcs.modified", "true"), "chartshot dev (d09535d, modified)"},
		{"nothing known", "", "", nil, "chartshot dev"},
		{"nothing known, an empty record", "", "", info(""), "chartshot dev"},
	}
	for _, c := range cases {
		if got := line(c.version, c.commit, c.info); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestLineOfThisBuildIsOneLine(t *testing.T) {
	got := Line()
	if len(got) < len("chartshot dev") || got[:10] != "chartshot " {
		t.Errorf("Line() = %q, want it to start with the name and a version", got)
	}
	for _, r := range got {
		if r == '\n' {
			t.Errorf("Line() = %q holds a newline", got)
		}
	}
	if Version() == "" {
		t.Error("Version() is empty")
	}
}

func TestGoInstalledIsTheToolchainsVersion(t *testing.T) {
	const rev = "abc1234def5678abc1234def5678abc1234def56"
	cases := []struct {
		name    string
		version string
		info    *debug.BuildInfo
		want    bool
	}{
		{"go install of a tag", "", info("v0.4.1"), true},
		{"a release archive, linked", "0.4.1", info("(devel)", "vcs.revision", rev), false},
		{"linked, the toolchain's tag too", "0.4.1", info("v0.4.1"), false},
		{"go build in a checkout", "", info("(devel)", "vcs.revision", rev), false},
		{"no tag yet", "", info("v0.0.0-20261202123952-d09535df5613+dirty"), false},
		{"nothing known", "", nil, false},
	}
	for _, c := range cases {
		if got := goInstalled(c.version, c.info); got != c.want {
			t.Errorf("%s: got %t, want %t", c.name, got, c.want)
		}
	}
}

func TestModifiedIsSaidInPartsWhereverItCameFrom(t *testing.T) {
	const rev = "abc1234def5678abc1234def5678abc1234def56"
	cases := []struct {
		name            string
		version, commit string
		info            *debug.BuildInfo
		v, c            string
		modified        bool
	}{
		{"a clean release", "0.1.0", "abc1234", info("(devel)", "vcs.revision", rev, "vcs.modified", "false"), "0.1.0", "abc1234", false},
		{"the version says dirty", "0.1.0-3-gabc1234-dirty", "abc1234", nil, "0.1.0-3-gabc1234-dirty", "abc1234", true},
		{"the toolchain says modified", "", "", info("(devel)", "vcs.revision", rev, "vcs.modified", "true"), "dev", "abc1234", true},
		{"nothing known", "", "", nil, "dev", "", false},
	}
	for _, c := range cases {
		v, commit, modified := resolve(c.version, c.commit, c.info)
		if v != c.v || commit != c.c || modified != c.modified {
			t.Errorf("%s: got %q, %q, %t; want %q, %q, %t", c.name, v, commit, modified, c.v, c.c, c.modified)
		}
	}
}
