package shell

import (
	"os/exec"
	"runtime"
	"testing"
)

var words = []string{
	"plain.json", "my file.json", "it's.json", `a"b`, "x;touch /tmp/pwned;y", "$HOME", "`id`", "a\\b", "*", "[a]", "~/x", "#1",
	"=ls", "", "naïve/größe.json", "-", "a=2026-01-01 10:00/2026-01-01 12:00", "a&b", "a|b", "(x)", "50%", "!x", "a\nb", "{a,b}", "''",
}

// Each word written is that word where a shell reads it.
func TestWordIsOneWordToAShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh reads the words")
	}
	for _, w := range words {
		out, err := exec.Command("sh", "-c", "printf '%s|' "+Word(w)).Output()
		if err != nil || string(out) != w+"|" {
			t.Errorf("%q is written %s, and sh reads %q (%v)", w, Word(w), out, err)
		}
	}
}

func TestWordQuotesWhereItMust(t *testing.T) {
	for _, tc := range []struct {
		word          string
		unix, windows string
	}{
		{"out/sales-1.json", "out/sales-1.json", "out/sales-1.json"},
		{"größe", "größe", "größe"},
		{"my file", "'my file'", `"my file"`},
		{"it's", `'it'\''s'`, `"it's"`},
		{`C:\Users\a b\x`, `'C:\Users\a b\x'`, `"C:\Users\a b\x"`},
		{`C:\x`, `'C:\x'`, `C:\x`},
		{`a"b`, `'a"b'`, `"a""b"`},
		{"", "''", `""`},
	} {
		if u, w := word(tc.word, false), word(tc.word, true); u != tc.unix || w != tc.windows {
			t.Errorf("%q: %s and %s, want %s and %s", tc.word, u, w, tc.unix, tc.windows)
		}
	}
}
