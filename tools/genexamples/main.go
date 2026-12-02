// Command genexamples writes internal/examples/data from the site's
// app/examples.zig: <slug>.json for each example, its option as the site
// writes it, and index.json, the rest of each example in the site's order.
//
//	make examples SITE=path/to/the/site
//
// It runs dump.zig, beside this file, with Zig, which reads the site's file
// itself; so it needs Zig and the site's repo, and is run by hand when the
// site's examples change. The site's repo is private and this one is
// public, so what it writes is committed, and CI never runs it. Run twice
// on one site file, it writes the same bytes.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// entry is one example as dump.zig prints it.
type entry struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Family  string `json:"family"`
	About   string `json:"about"`
	Of      string `json:"of"`
	Variant string `json:"variant"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Option  string `json:"option"`
}

// indexed is one example as index.json holds it: all but the option, and
// the type of chart the option draws.
type indexed struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Family  string `json:"family"`
	About   string `json:"about"`
	Of      string `json:"of"`
	Variant string `json:"variant"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

var slugShape = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func main() {
	site := flag.String("site", "", "the site's repo, which holds app/examples.zig")
	out := flag.String("out", filepath.Join("internal", "examples", "data"), "the `directory` to write")
	flag.Parse()
	if err := run(*site, *out); err != nil {
		fmt.Fprintln(os.Stderr, "genexamples:", err)
		os.Exit(1)
	}
}

func run(site, out string) error {
	if site == "" {
		return errors.New("-site names the site's repo: make examples SITE=path")
	}
	source := filepath.Join(site, "app", "examples.zig")
	if _, err := os.Stat(source); err != nil {
		return err
	}
	dump := filepath.Join("tools", "genexamples", "dump.zig")
	if _, err := os.Stat(dump); err != nil {
		return fmt.Errorf("run from the repo's root: %w", err)
	}
	cache, err := os.MkdirTemp("", "genexamples-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(cache)

	cmd := exec.Command("zig", "run", "--cache-dir", cache, "--dep", "examples", "-Mroot="+dump, "-Mexamples="+source)
	cmd.Stderr = os.Stderr
	raw, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("zig run %s: %w", dump, err)
	}
	var entries []entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return fmt.Errorf("dump.zig printed what is not the list: %w", err)
	}
	index, err := check(entries)
	if err != nil {
		return err
	}

	// Every example file is written afresh, so one the site has dropped
	// does not stay behind.
	old, err := filepath.Glob(filepath.Join(out, "*.json"))
	if err != nil {
		return err
	}
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.WriteFile(filepath.Join(out, e.Slug+".json"), []byte(strings.TrimSpace(e.Option)+"\n"), 0o644); err != nil {
			return err
		}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(index); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "index.json"), b.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "genexamples: %d examples from %s into %s\n", len(entries), source, out)
	return nil
}

// check holds the site's examples to what chartshot needs of them, and
// returns the index.
func check(entries []entry) ([]indexed, error) {
	if len(entries) == 0 {
		return nil, errors.New("the site has no examples")
	}
	seen := map[string]bool{}
	index := make([]indexed, 0, len(entries))
	for _, e := range entries {
		switch {
		case !slugShape.MatchString(e.Slug) || e.Slug == "index":
			return nil, fmt.Errorf("slug %q is not one word or words joined by -, which a file is named for", e.Slug)
		case seen[e.Slug]:
			return nil, fmt.Errorf("slug %q is there twice", e.Slug)
		case e.Width <= 0 || e.Height <= 0:
			return nil, fmt.Errorf("%s: a size of %d by %d", e.Slug, e.Width, e.Height)
		}
		seen[e.Slug] = true
		var option struct {
			Series []struct {
				Type string `json:"type"`
			} `json:"series"`
		}
		if err := json.Unmarshal([]byte(e.Option), &option); err != nil {
			return nil, fmt.Errorf("%s: the option is not JSON: %w", e.Slug, err)
		}
		if len(option.Series) == 0 || option.Series[0].Type == "" {
			return nil, fmt.Errorf("%s: the option's first series names no type", e.Slug)
		}
		index = append(index, indexed{
			Slug: e.Slug, Name: e.Name, Type: option.Series[0].Type, Family: e.Family,
			About: e.About, Of: e.Of, Variant: e.Variant, Width: e.Width, Height: e.Height,
		})
	}
	for _, e := range index {
		if e.Of != "" && !seen[e.Of] {
			return nil, fmt.Errorf("%s is a variant of %q, which is not an example", e.Slug, e.Of)
		}
	}
	return index, nil
}
