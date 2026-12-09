// Command genexamples writes internal/examples/data from the server's
// examples: index.json, the list GET /v1/examples answers followed by
// its diagrams (?kind=diagram); <slug>.json, each chart's option as GET
// /v1/examples/{slug} answers, laid out as the server writes it and
// ending in a newline; and <slug>.mmd, each diagram's source. They are
// the examples chartshot falls back on when it cannot ask the server for
// its own.
//
//	make examples                  (CHARTSHOT_URL, else the public server)
//
// Run by hand before a release, so the built-in set is the server's of
// that day; what it writes is committed, and the diff is the review. Run
// twice against an unchanged server, it writes the same bytes.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/examples"
)

var slugShape = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func main() {
	out := filepath.Join("internal", "examples", "data")
	if err := run(context.Background(), os.Getenv(api.EnvBaseURL), out); err != nil {
		fmt.Fprintln(os.Stderr, "genexamples:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, fromEnv, out string) error {
	base, err := api.ResolveBaseURL(fromEnv)
	if err != nil {
		return err
	}
	c := api.New(base, api.UserAgent("genexamples"))
	index, err := lists(ctx, c)
	if err != nil {
		return err
	}
	options := make(map[string][]byte, len(index))
	for _, e := range index {
		if e.IsDiagram() {
			options[e.Slug], _, err = c.DiagramExample(ctx, e.Slug)
		} else {
			options[e.Slug], _, err = c.Example(ctx, e.Slug)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", e.Slug, err)
		}
	}
	if err := check(index, options); err != nil {
		return err
	}
	if err := write(out, index, options); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "genexamples: %d examples, %d of them diagrams, from %s into %s\n", len(index), len(index.Diagrams()), base, out)
	return nil
}

// lists is the server's examples: its charts, then its diagrams, each
// marked with its kind.
func lists(ctx context.Context, c *api.Client) (examples.Index, error) {
	var index examples.Index
	for _, list := range []struct {
		kind, what string
		fetch      func(context.Context) (json.RawMessage, time.Duration, error)
	}{
		{examples.KindChart, "the list", c.Examples},
		{examples.KindDiagram, "the list of diagrams", c.DiagramExamples},
	} {
		raw, _, err := list.fetch(ctx)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", list.what, err)
		}
		var part examples.Index
		if err := json.Unmarshal(raw, &part); err != nil {
			return nil, fmt.Errorf("%s is not one of examples: %w", list.what, err)
		}
		for i := range part {
			part[i].Kind = list.kind
		}
		index = append(index, part...)
	}
	return index, nil
}

// write puts the index and each example's file in out. Every example
// file is written afresh, so one the server has dropped does not stay
// behind.
func write(out string, index examples.Index, options map[string][]byte) error {
	for _, pattern := range []string{"*.json", "*.mmd"} {
		old, err := filepath.Glob(filepath.Join(out, pattern))
		if err != nil {
			return err
		}
		for _, f := range old {
			if err := os.Remove(f); err != nil {
				return err
			}
		}
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for _, e := range index {
		ext := ".json"
		if e.IsDiagram() {
			ext = ".mmd"
		}
		if err := os.WriteFile(filepath.Join(out, e.Slug+ext), options[e.Slug], 0o644); err != nil {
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
	return os.WriteFile(filepath.Join(out, "index.json"), b.Bytes(), 0o644)
}

// check holds the server's examples to what chartshot needs of them: a
// slug a file may be named for, once each; for a chart, a size and an
// option that is JSON whose first series names the type the list gives;
// for a diagram, a type; and a variant of an example that is there.
func check(index examples.Index, options map[string][]byte) error {
	if len(index) == 0 {
		return errors.New("the server has no examples")
	}
	seen := map[string]bool{}
	for _, e := range index {
		switch {
		case !slugShape.MatchString(e.Slug) || e.Slug == "index":
			return fmt.Errorf("slug %q is not one word or words joined by -, which a file is named for", e.Slug)
		case seen[e.Slug]:
			return fmt.Errorf("slug %q is there twice", e.Slug)
		case e.IsDiagram() && e.Type == "":
			return fmt.Errorf("%s: a diagram of no type", e.Slug)
		case !e.IsDiagram() && (e.Width <= 0 || e.Height <= 0):
			return fmt.Errorf("%s: a size of %d by %d", e.Slug, e.Width, e.Height)
		}
		seen[e.Slug] = true
		if e.IsDiagram() {
			continue
		}
		var option struct {
			Series []struct {
				Type string `json:"type"`
			} `json:"series"`
		}
		if err := json.Unmarshal(options[e.Slug], &option); err != nil {
			return fmt.Errorf("%s: the option is not JSON: %w", e.Slug, err)
		}
		// A chart of no series (number-tile, a title alone) is of no
		// type, and the list says none.
		switch {
		case len(option.Series) == 0 && e.Type == "":
		case len(option.Series) == 0:
			return fmt.Errorf("%s: the list says type %q, and the option has no series", e.Slug, e.Type)
		case option.Series[0].Type != e.Type:
			return fmt.Errorf("%s: the list says type %q, and the option's first series is not one", e.Slug, e.Type)
		}
	}
	for _, e := range index {
		if e.Of != "" && !seen[e.Of] {
			return fmt.Errorf("%s is a variant of %q, which is not an example", e.Slug, e.Of)
		}
	}
	return nil
}
