package cli

import (
	"context"
	"flag"
	"runtime"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/buildinfo"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var versionCommand = Command{
	Name:    "version",
	Summary: "print the version and the build (also --version)",
	Help: "Prints one line: the name, the version, and the commit it was built from\n" +
		"when the build knows it, as `chartshot 0.1.0 (abc1234)`. A build from a\n" +
		"tree with changes not yet committed says so. Give this line with a bug.\n" +
		"With --json, the same and the Go, system and processor it was built for.\n" +
		"\n" +
		"When the server has named a newer release, a line on stderr says which,\n" +
		"and how to upgrade to it; with --json, the newer field. It asks no server:\n" +
		"the release is the one the server named last, in any command's answer.",
	Bind: func(*flag.FlagSet) Run { return runVersion },
}

func runVersion(_ context.Context, inv *Invocation) report.Report {
	if len(inv.Args) > 0 {
		return inv.usagef("takes no arguments, and was given: %s", strings.Join(inv.Args, " "))
	}
	version, commit, modified := buildinfo.Info()
	rep := report.Report{
		Text: buildinfo.Line() + "\n",
		Build: &report.Build{
			Version:  version,
			Commit:   commit,
			Modified: modified,
			Go:       runtime.Version(),
			OS:       runtime.GOOS,
			Arch:     runtime.GOARCH,
		},
	}
	// Said each time it is asked, and not once a day.
	if n := inv.releaseNews(); n.newer != nil {
		rep.Newer, rep.Notice = n.newer, n.line()
	}
	return rep
}
