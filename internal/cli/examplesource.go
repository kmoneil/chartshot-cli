package cli

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/examples"
)

// exampleSource is where the examples are read: the server's, kept for as
// long as it says they may be, as its capabilities are, or the ones built
// into chartshot when it cannot be asked (no network, or a server without
// them). `chartshot examples` and the MCP tool chart_reference read
// through one each call, so nothing in it is shared.
type exampleSource struct {
	c   *api.Client
	now func() time.Time
	// builtIn is why the built-in examples stood in for the server's, nil
	// while they have not.
	builtIn error
}

// answerExamples is GET /v1/examples, the list of charts, and
// answerDiagrams GET /v1/examples?kind=diagram, the list of diagrams.
var (
	answerExamples = answer{dir: "examples"}
	answerDiagrams = answer{dir: "diagrams"}
)

// index is the server's examples, its charts and then its diagrams, or
// the built-in ones when either list cannot be had. An interrupt is not
// the server's being away: it is the error, and nothing stands in (t94).
// A call's time in all run out is (t307).
func (s *exampleSource) index(ctx context.Context) (examples.Index, error) {
	var all examples.Index
	for _, list := range []struct {
		kind  string
		kept  answer
		fetch func(context.Context) (json.RawMessage, time.Duration, error)
	}{
		{examples.KindChart, answerExamples, s.c.Examples},
		{examples.KindDiagram, answerDiagrams, s.c.DiagramExamples},
	} {
		x, ok := readIndex(kept(s.c.BaseURL, list.kept, s.now()), list.kind)
		if !ok {
			raw, age, err := list.fetch(ctx)
			if err != nil {
				if errors.Is(ctx.Err(), context.Canceled) {
					return nil, err
				}
				s.builtIn = err
				return examples.Builtin(), nil
			}
			if x, ok = readIndex(raw, list.kind); !ok {
				s.builtIn = errors.New("its list is not one of " + list.kind + " examples")
				return examples.Builtin(), nil
			}
			at := s.now()
			keep(s.c.BaseURL, list.kept, raw, at.Add(age), at)
		}
		all = append(all, x...)
	}
	return all, nil
}

// readIndex is the examples of one kind in a list as the server writes
// it, and false for none, for a list that is not JSON, and for one with
// an example of no slug. An example of another kind is left out, so a
// list that one day holds both is read for its own; and a server from
// before there were diagrams, which answers for them with its charts,
// has none.
func readIndex(raw []byte, kind string) (examples.Index, bool) {
	var all examples.Index
	if raw == nil || json.Unmarshal(raw, &all) != nil {
		return nil, false
	}
	var x examples.Index
	for _, e := range all {
		if e.Kind == "" {
			e.Kind = examples.KindChart
		}
		switch {
		case e.Slug == "":
			return nil, false
		case e.Kind == kind:
			x = append(x, e)
		}
	}
	return x, len(x) > 0
}

// option is an example's option, or a diagram's source: the built-in one
// when the list was, and otherwise the server's, kept as the list is; or
// the built-in one of the same name when the server cannot give it.
func (s *exampleSource) option(ctx context.Context, e examples.Example) ([]byte, error) {
	if s.builtIn != nil {
		if raw, ok := examples.OptionOf(e.Slug); ok {
			return raw, nil
		}
	}
	a := answer{dir: "examples", name: e.Slug}
	if raw := kept(s.c.BaseURL, a, s.now()); raw != nil {
		return raw, nil
	}
	fetch := s.c.Example
	if e.IsDiagram() {
		fetch = s.c.DiagramExample
	}
	raw, age, err := fetch(ctx, e.Slug)
	if err != nil {
		if builtIn, ok := examples.OptionOf(e.Slug); ok && !errors.Is(ctx.Err(), context.Canceled) {
			s.builtIn = err
			return builtIn, nil
		}
		return nil, err
	}
	at := s.now()
	keep(s.c.BaseURL, a, raw, at.Add(age), at)
	return raw, nil
}

// note says, when the built-in examples stood in for the server's, why,
// and that they may be older than its own; "" when they did not.
func (s *exampleSource) note() string {
	if s.builtIn == nil {
		return ""
	}
	return "the server's examples could not be had (" + s.builtIn.Error() +
		"), so these are the ones built into chartshot, which may be older"
}
