package cli

import (
	"flag"
	"fmt"
	"strconv"
	"strings"
)

// parse reads a command's arguments: options are set on fs wherever they
// stand, before or after the other arguments, and the other arguments come
// back in order.
//
// The flag package's own Parse stops at the first argument that is not an
// option, which would make `render option.json -o chart.png` leave -o unread.
// So the walk is done here and the flag package is asked only what an option
// is and whether a value suits it.
//
// An option is written -name or --name, its value as the next argument or
// after an equals sign. A lone - is an argument (stdin or stdout, to the
// commands that take it), and everything after -- is an argument.
//
// help is true when --help was among them, or -h for a command with no
// option of that name (-h is the height where a chart is drawn). Given a
// value, as --help=false, it reads it as any option that stands alone does.
func parse(fs *flag.FlagSet, args []string) (rest []string, help bool, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return append(rest, args[i+1:]...), help, nil
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			rest = append(rest, arg)
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		f := fs.Lookup(name)
		if f == nil && (name == "help" || name == "h") {
			if help, err = helpAsked(name, value, hasValue); err != nil {
				return nil, false, err
			}
			continue
		}
		if f == nil {
			return nil, false, unknownOption(fs, arg, name, hasValue)
		}
		if !hasValue {
			if value, i, err = valueAfter(f, name, args, i); err != nil {
				return nil, false, err
			}
		}
		if err := fs.Set(name, value); err != nil {
			return nil, false, fmt.Errorf("option `%s` does not take %q: %s", dashed(name), value, reason(err))
		}
	}
	return rest, help, nil
}

// helpAsked reads --help, or a -h that is not the command's own: alone it
// asks for help, and a value after an equals sign is read as a bool
// option's is, so --help=false asks for none.
func helpAsked(name, value string, hasValue bool) (bool, error) {
	if !hasValue {
		return true, nil
	}
	on, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("option `%s` does not take %q: %s", dashed(name), value, notReadable)
	}
	return on, nil
}

// valueAfter is the value of an option not given one after an equals sign:
// true for one that stands alone, as --svg does, unless the next argument
// is a word it takes (--labels all); and the next argument for any other,
// with i moved onto it.
func valueAfter(f *flag.Flag, name string, args []string, i int) (string, int, error) {
	if isBool(f) {
		if w, ok := f.Value.(interface{ takesWord(string) bool }); ok && i+1 < len(args) && w.takesWord(args[i+1]) {
			return args[i+1], i + 1, nil
		}
		return "true", i, nil
	}
	if i+1 >= len(args) {
		return "", i, fmt.Errorf("option `%s` needs a value", dashed(name))
	}
	return args[i+1], i + 1, nil
}

// isBool reports whether an option stands alone, as --svg does, and takes
// no value from the argument after it.
func isBool(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

// dashed writes an option as the help does: -o for one letter, --theme for
// a word. Either number of dashes is read for both.
// unknownOption is the error for arg, whose name no option of fs has. An
// option and its value quoted as one word ("-w 800") is said as it was
// typed, with what to type.
func unknownOption(fs *flag.FlagSet, arg, name string, hasValue bool) error {
	if word, rest, spaced := strings.Cut(name, " "); spaced && !hasValue && fs.Lookup(word) != nil {
		return fmt.Errorf("unknown option `%s`: an option and its value are two words, %s %s, or one with =, %s=%s",
			arg, dashed(word), strings.TrimSpace(rest), dashed(word), strings.TrimSpace(rest))
	}
	if to, ok := typedFirst[name]; ok && fs.Lookup(to) != nil {
		return fmt.Errorf("unknown option `%s`: it is %s", dashed(name), dashed(to))
	}
	return fmt.Errorf("unknown option `%s`%s", dashed(name), didYouMean(nearest(name, optionNames(fs))))
}

func dashed(name string) string {
	if len(name) == 1 {
		return "-" + name
	}
	return "--" + name
}

// optionNames is every option a command has, as written, with --help.
func optionNames(fs *flag.FlagSet) []string {
	var names []string
	fs.VisitAll(func(f *flag.Flag) { names = append(names, dashed(f.Name)) })
	return append(names, "--help")
}

// notReadable is said of a value an option cannot read.
const notReadable = "not a value it reads"

// reason is the flag package's complaint about a value, in fewer words.
func reason(err error) string {
	switch s := err.Error(); s {
	case "parse error":
		return notReadable
	default:
		return s
	}
}
