package cli

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
	"github.com/kmoneil/chartshot-cli/internal/skill"
)

var skillCommand = Command{
	Name:    "skill",
	Summary: "print the guide for AI agents, a part of it, or install it as a skill",
	Args:    "[topic...]",
	Help: "Prints the guide for AI agents that is built into chartshot, so it is\n" +
		"always the guide to the chartshot installed. With no topic, the short\n" +
		"guide: what chartshot is, the loop, warnings, exit statuses, limits, and\n" +
		"a line on each topic. With topics, each one whole. --all prints it all.\n" +
		"When the server has named a newer chartshot, the guide opens by saying\n" +
		"that it is an older release's, and how to upgrade.\n" +
		"\n" +
		"--install DIR writes DIR/chartshot/SKILL.md, for an agent's skills\n" +
		"directory (~/.claude/skills). It has the agent run `chartshot skill`,\n" +
		"and is never a copy of the guide, so an upgrade leaves nothing stale.\n" +
		"It refuses DIR/chartshot when that is a link, as Homebrew's caveats\n" +
		"make one, rather than write into what the link points to.",
	Bind: func(fs *flag.FlagSet) Run {
		all := fs.Bool("all", false, "print the whole guide")
		install := fs.String("install", "", "write `DIR`/chartshot/SKILL.md, a skill that has an agent run `chartshot skill`")
		return func(_ context.Context, inv *Invocation) report.Report {
			switch {
			case *install != "" && (*all || len(inv.Args) > 0):
				return inv.usagef("--install writes the skill, and prints no part of the guide: give it alone")
			case *install != "":
				return installSkill(*install)
			case *all && len(inv.Args) > 0:
				return inv.usagef("--all prints every topic: give it, or the topics, not both")
			case *all:
				return inv.guide(skill.Text)
			case len(inv.Args) == 0:
				return inv.guide(skill.Short())
			}
			var b strings.Builder
			for _, name := range inv.Args {
				text, ok := skill.Topic(name)
				if !ok {
					rep := inv.usagef("no topic `%s`%s", name, didYouMean(nearest(name, skill.Topics())))
					rep.Error.Hint = "the topics are " + strings.Join(skill.Topics(), ", ")
					return rep
				}
				if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n\n") {
					b.WriteString("\n")
				}
				b.WriteString(text)
			}
			return inv.guide(b.String())
		}
	},
}

// guide is the report of the guide, or a part of it, printed. When the
// server has named a newer chartshot, the text opens by saying that this
// guide is an older one's, and the report has the newer field; the guide
// field is the guide alone. It asks no server (t252).
func (inv *Invocation) guide(text string) report.Report {
	rep := report.Report{Guide: text, Text: text}
	if n := inv.releaseNews(); n.newer != nil {
		how := "with `" + n.newer.Upgrade + "`"
		if strings.HasPrefix(n.newer.Upgrade, "https://") {
			how = "from " + n.newer.Upgrade
		}
		rep.Newer = n.newer
		rep.Text = fmt.Sprintf("This guide is chartshot %s's, and %s is out: what it says of limits, options and commands may be out of date. Upgrade %s, then run `chartshot skill` again.\n\n",
			n.this, n.newer.Version, how) + text
	}
	return rep
}

// installSkill writes the stub into DIR/chartshot/SKILL.md, whole or not
// at all, and says where.
//
// DIR/chartshot is refused when it is a link, whether what it points to
// exists or not. A link there is how another install is put in place,
// Homebrew's in its keg above all, and writing through it would replace
// that install's SKILL.md with this binary's. A Windows junction counts:
// os.Lstat gives it ModeIrregular rather than ModeSymlink.
func installSkill(dir string) report.Report {
	folder := filepath.Join(dir, "chartshot")
	path := filepath.Join(folder, "SKILL.md")
	if info, err := os.Lstat(folder); err == nil && info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		return linkedSkill(folder)
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return skillUnwritable(path, err)
	}
	file, err := create(path)
	if err != nil {
		return skillUnwritable(path, err)
	}
	defer file.discard()
	if err := file.commit([]byte(skill.Stub())); err != nil {
		return skillUnwritable(path, err)
	}
	return report.Report{Installed: path, Text: fmt.Sprintln(path)}
}

// skillUnwritable is unwritable for the skill rather than an image.
func skillUnwritable(path string, err error) report.Report {
	rep := unwritable(path, err)
	rep.Error.Title = "The skill could not be written"
	return rep
}

// linkedSkill refuses to write through the link at folder, and names what
// it points to when that can be read: the install the caller would have
// overwritten.
func linkedSkill(folder string) report.Report {
	detail := folder + " is a link, and --install does not write through one"
	if target, err := os.Readlink(folder); err == nil {
		detail = fmt.Sprintf("%s is a link to %s, and --install does not write through one", folder, target)
	}
	return report.Report{Exit: exitcode.File, Error: &report.Error{
		Code:   report.CodeUnwritableOutput,
		Title:  "The skill could not be written",
		Detail: detail,
		Hint: "leave the link if it points to the skill you want, as Homebrew's does; " +
			"otherwise remove the link itself, not what it points to, and run again",
	}}
}
