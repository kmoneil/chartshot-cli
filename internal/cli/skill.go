package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
		"\n" +
		"--install DIR writes DIR/chartshot/SKILL.md, for an agent's skills\n" +
		"directory (~/.claude/skills). It has the agent run `chartshot skill`,\n" +
		"and is never a copy of the guide, so an upgrade leaves nothing stale.",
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
				return report.Report{Guide: skill.Text, Text: skill.Text}
			case len(inv.Args) == 0:
				return report.Report{Guide: skill.Short(), Text: skill.Short()}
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
			return report.Report{Guide: b.String(), Text: b.String()}
		}
	},
}

// installSkill writes the stub into DIR/chartshot/SKILL.md, whole or not
// at all, and says where.
func installSkill(dir string) report.Report {
	path := filepath.Join(dir, "chartshot", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return unwritable(path, err)
	}
	file, err := create(path)
	if err != nil {
		return unwritable(path, err)
	}
	defer file.discard()
	if err := file.commit([]byte(skill.Stub())); err != nil {
		return unwritable(path, err)
	}
	return report.Report{Installed: path, Text: fmt.Sprintln(path)}
}
