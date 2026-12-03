// Command genexamples writes internal/examples/data from the server's
// examples: index.json, the list GET /v1/examples answers, and
// <slug>.json, each option GET /v1/examples/{slug} answers, laid out as
// the server writes it and ending in a newline. They are the examples
// chartshot falls back on when it cannot ask the server for its own.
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
	raw, _, err := c.Examples(ctx)
	if err != nil {
		return fmt.Errorf("the list: %w", err)
	}
	var index examples.Index
	if err := json.Unmarshal(raw, &index); err != nil {
		return fmt.Errorf("the list is not one of examples: %w", err)
	}
	options := make(map[string][]byte, len(index))
	for _, e := range index {
		if options[e.Slug], _, err = c.Example(ctx, e.Slug); err != nil {
			return fmt.Errorf("%s: %w", e.Slug, err)
		}
	}
	if err := check(index, options); err != nil {
		return err
	}

	// Every example file is written afresh, so one the server has dropped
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
	for _, e := range index {
		if err := os.WriteFile(filepath.Join(out, e.Slug+".json"), options[e.Slug], 0o644); err != nil {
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
	fmt.Fprintf(os.Stderr, "genexamples: %d examples from %s into %s\n", len(index), base, out)
	return nil
}

// check holds the server's examples to what chartshot needs of them: a
// slug a file may be named for, once each; a size; an option that is JSON
// whose first series names the type the list gives; and a variant of an
// example that is there.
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
		case e.Width <= 0 || e.Height <= 0:
			return fmt.Errorf("%s: a size of %d by %d", e.Slug, e.Width, e.Height)
		}
		seen[e.Slug] = true
		var option struct {
			Series []struct {
				Type string `json:"type"`
			} `json:"series"`
		}
		if err := json.Unmarshal(options[e.Slug], &option); err != nil {
			return fmt.Errorf("%s: the option is not JSON: %w", e.Slug, err)
		}
		if len(option.Series) == 0 || option.Series[0].Type != e.Type {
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
