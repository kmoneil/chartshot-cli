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

// answerExamples is GET /v1/examples, the list.
var answerExamples = answer{dir: "examples"}

// index is the server's list of examples, or the built-in one when it
// cannot be had. An interrupt is not the server's being away: it is
// the error, and nothing stands in (t94).
func (s *exampleSource) index(ctx context.Context) (examples.Index, error) {
	if x, ok := readIndex(kept(s.c.BaseURL, answerExamples, s.now())); ok {
		return x, nil
	}
	raw, age, err := s.c.Examples(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		s.builtIn = err
		return examples.Builtin(), nil
	}
	x, ok := readIndex(raw)
	if !ok {
		s.builtIn = errors.New("its list is not one of examples")
		return examples.Builtin(), nil
	}
	at := s.now()
	keep(s.c.BaseURL, answerExamples, raw, at.Add(age), at)
	return x, nil
}

// readIndex is a list of examples as the server writes it, and false for
// none, for one that is not JSON, and for one with an example of no slug.
func readIndex(raw []byte) (examples.Index, bool) {
	var x examples.Index
	if raw == nil || json.Unmarshal(raw, &x) != nil || len(x) == 0 {
		return nil, false
	}
	for _, e := range x {
		if e.Slug == "" {
			return nil, false
		}
	}
	return x, true
}

// option is an example's option: the built-in one when the list was, and
// otherwise the server's, kept as the list is; or the built-in one of the
// same name when the server cannot give it.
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
	raw, age, err := s.c.Example(ctx, e.Slug)
	if err != nil {
		if builtIn, ok := examples.OptionOf(e.Slug); ok && ctx.Err() == nil {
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
