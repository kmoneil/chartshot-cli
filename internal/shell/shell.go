// Package shell writes a word of a command that chartshot suggests, so
// that it is one word where the command is pasted.
package shell

import (
	"runtime"
	"strings"
	"unicode"
)

// Word is s as a shell reads it for one word: as it stands where nothing
// in it is the shell's, and else quoted. A file's name with a space in it
// was two of a suggested command's words, and a name with a semicolon a
// command of its own (t577).
func Word(s string) string { return word(s, runtime.GOOS == "windows") }

// word is Word for Windows' shells, which know no single quotes but
// PowerShell's, or for a Unix one's.
func word(s string, windows bool) string {
	safe := `_-./:,=+@`
	if windows {
		safe += `\`
	}
	plain := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(safe, r)
	}
	switch {
	case s != "" && s[0] != '=' && strings.IndexFunc(s, func(r rune) bool { return !plain(r) }) < 0:
		return s
	case windows:
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Words is each of words as Word writes it.
func Words(words []string) []string {
	out := make([]string, len(words))
	for n, w := range words {
		out[n] = Word(w)
	}
	return out
}
