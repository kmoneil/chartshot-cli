// Package buildinfo says which chartshot this is.
package buildinfo

import (
	"runtime/debug"
	"strings"
)

// Set at link time by the Makefile and the release build:
//
//	-X github.com/kmoneil/chartshot-cli/internal/buildinfo.version=0.1.0
//	-X github.com/kmoneil/chartshot-cli/internal/buildinfo.commit=abc1234
//
// A build made another way (go install, go build) leaves them empty, and
// Line reads what the Go toolchain recorded instead.
var (
	version string
	commit  string
)

// Line is what `chartshot version` prints: "chartshot 0.1.0 (abc1234)".
func Line() string {
	info, _ := debug.ReadBuildInfo()
	return line(version, commit, info)
}

// Version is the version alone, "0.1.0", or "dev" for a build that has none.
func Version() string {
	info, _ := debug.ReadBuildInfo()
	v, _, _ := resolve(version, commit, info)
	return v
}

func line(version, commit string, info *debug.BuildInfo) string {
	v, c, modified := resolve(version, commit, info)
	switch {
	case c == "":
		return "chartshot " + v
	case modified:
		return "chartshot " + v + " (" + c + ", modified)"
	default:
		return "chartshot " + v + " (" + c + ")"
	}
}

// resolve fills what the linker did not set from the toolchain's record.
// modified is true only when that record says the tree had changes the
// version does not already own up to.
func resolve(version, commit string, info *debug.BuildInfo) (v, c string, modified bool) {
	v, c = strings.TrimPrefix(version, "v"), commit
	if info != nil {
		if v == "" && info.Main.Version != "" && info.Main.Version != "(devel)" {
			v = strings.TrimPrefix(info.Main.Version, "v")
		}
		if c == "" {
			for _, s := range info.Settings {
				switch s.Key {
				case "vcs.revision":
					c = s.Value
				case "vcs.modified":
					modified = s.Value == "true"
				}
			}
		}
	}
	if len(c) > 7 {
		c = c[:7]
	}
	if c == "" || strings.Contains(v, "dirty") {
		modified = false
	}
	if v == "" {
		v = "dev"
	}
	return v, c, modified
}
