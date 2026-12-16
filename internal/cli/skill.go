package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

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
		"The diagram topic, asked by name, ends with what the server says of the\n" +
		"Mermaid it follows: the release, and each place it draws otherwise. It\n" +
		"is read as capabilities reads it, kept an hour; without an answer in 5\n" +
		"seconds, the topic is printed without it.\n" +
		"\n" +
		"--install DIR writes DIR/chartshot/SKILL.md, for an agent's skills\n" +
		"directory (~/.claude/skills). It has the agent run `chartshot skill`,\n" +
		"and is never a copy of the guide, so an upgrade leaves nothing stale.\n" +
		"It refuses DIR/chartshot when that is a link, as Homebrew's caveats\n" +
		"make one, rather than write into what the link points to.",
	Bind: func(fs *flag.FlagSet) Run {
		all := fs.Bool("all", false, "print the whole guide")
		install := fs.String("install", "", "write `DIR`/chartshot/SKILL.md, a skill that has an agent run `chartshot skill`")
		return func(ctx context.Context, inv *Invocation) report.Report {
			switch {
			case *install != "" && (*all || len(inv.Args) > 0):
				return inv.usagef("--install writes the skill, and prints no part of the guide: give it alone")
			case *install != "":
				return installSkill(*install)
			case *all && len(inv.Args) > 0:
				return inv.usagef("--all prints every topic: give it, or the topics, not both")
			case *all:
				rep := inv.guide(skill.Text)
				rep.Text = strings.TrimSuffix(rep.Text, skill.Text) + wholeGuide() + skill.Text
				return rep
			case len(inv.Args) == 0:
				return inv.guide(skill.Short())
			}
			var b strings.Builder
			for _, name := range inv.Args {
				text, ok := skill.Topic(name)
				if !ok {
					rep := inv.usagef("no topic `%s`%s", name, didYouMean(nearest(name, skill.Topics())))
					rep.Error.Hint = "the topics are " + strings.Join(skill.Topics(), ", ")
					// A command with no topic of its own is told of in
					// its help: `skill mcp` was the first place looked
					// for how to set up its server (t366).
					if cmd := find(inv.Table, name); cmd != nil {
						rep.Error.Hint = cmd.Name + " is told of in `chartshot help " + cmd.Name + "`; " + rep.Error.Hint
					}
					return rep
				}
				if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n\n") {
					b.WriteString("\n")
				}
				b.WriteString(text)
				if name == "diagram" {
					b.WriteString(inv.mermaidOf(ctx))
				}
			}
			return inv.guide(b.String())
		}
	},
}

// wholeGuide is the line `skill --all` opens with (after a newer
// release's, which comes first in any guide): a host that keeps the
// start of a long output shows that this is no first read, and where
// the shorter ones are (t299). --json's guide is the guide alone.
func wholeGuide() string {
	return fmt.Sprintf("This is the whole guide (%d KB), not a first read: `chartshot skill` is the short guide, and `chartshot skill TOPIC` one topic.\n\n",
		(len(skill.Text)+500)/1000)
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

// mermaidWait is how long `skill diagram` waits for the server's
// capabilities: a guide is printed at once, and the topic reads whole
// without them.
const mermaidWait = 5 * time.Second

// mermaidOf is the end of the diagram topic: the release of Mermaid the
// server reads a source as, and a line for each place it draws otherwise
// on purpose, so that an agent reads a difference as a choice and any
// other as a bug, and does not guess (t249). The server says both in its
// capabilities, read as the capabilities command reads them (the copy
// kept for an hour, or else the server's answer, once). "" when neither
// is to be had: the topic's own text points at `chartshot capabilities`.
func (inv *Invocation) mermaidOf(ctx context.Context) string {
	c, rep := (&netOptions{timeout: seconds(mermaidWait), noRetry: true}).client(inv)
	if rep != nil {
		return ""
	}
	raw, _, err := capabilitiesOf(ctx, c, false, inv.now)
	if err != nil {
		return ""
	}
	var caps struct {
		Diagrams struct {
			Mermaid     string   `json:"mermaid"`
			Differences []string `json:"differences"`
		} `json:"diagrams"`
	}
	if json.Unmarshal(raw, &caps) != nil || caps.Diagrams.Mermaid == "" {
		return ""
	}
	d := caps.Diagrams
	if len(d.Differences) == 0 {
		return fmt.Sprintf("The server reads a source as Mermaid %s, and names no place it draws otherwise.\n", d.Mermaid)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The server reads a source as Mermaid %s, and draws otherwise where:\n\n", d.Mermaid)
	for _, s := range d.Differences {
		b.WriteString(wrapped(s, 72, "- ", "  "))
	}
	return b.String()
}

// wrapped is text broken into lines of at most width bytes where it has
// spaces, as the guide's own are: the first line led by first, the rest
// by rest. A word longer than the line has one to itself.
func wrapped(text string, width int, first, rest string) string {
	var b strings.Builder
	line := first
	for i, word := range strings.Fields(text) {
		switch {
		case i == 0:
			line += word
		case len(line)+1+len(word) > width:
			b.WriteString(line + "\n")
			line = rest + word
		default:
			line += " " + word
		}
	}
	b.WriteString(line + "\n")
	return b.String()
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
