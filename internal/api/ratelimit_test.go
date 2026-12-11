package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
)

func TestRateLimitsReadsWhatTheServerSays(t *testing.T) {
	const s = time.Second
	for _, c := range []struct {
		lines []string
		want  []RateLimit
	}{
		// As the server writes them: the minute's, then the day's.
		{[]string{`"minute";a=9;w=2, "day";a=99;w=25910`}, []RateLimit{{"minute", 9, 2 * s}, {"day", 99, 25910 * s}}},
		{[]string{`"minute";a=0;w=2`, `"day";a=0;w=811`}, []RateLimit{{"minute", 0, 2 * s}, {"day", 0, 811 * s}}},
		{[]string{`minute;a=1;w=0`}, []RateLimit{{"minute", 1, 0}}},
		{[]string{`"minute"; a=1; w=3`}, []RateLimit{{"minute", 1, 3 * s}}},
		// A name may hold what separates the list and its parameters.
		{[]string{`"a,b;c";a=1;w=1, "d\"e";a=2;w=2`}, []RateLimit{{"a,b;c", 1, s}, {`d"e`, 2, 2 * s}}},
		// A later parameter replaces an earlier one; others are not read.
		{[]string{`"minute";a=1;w=2;a=3;q=30`}, []RateLimit{{"minute", 3, 2 * s}}},
		// A wait past 2^31 seconds is 2^31; more left than an int holds is
		// the most it holds.
		{[]string{`"day";a=99999999999999999999;w=99999999999999999999`}, []RateLimit{{"day", int(^uint(0) >> 1), maxDeltaSeconds * s}}},
		// Left out: no a or no w, a sign, not a number, not a name.
		{[]string{`"minute";w=2, "day";a=1`}, nil},
		{[]string{`"minute";a=-1;w=2, "day";a=1;w=+2, "x";a=1.5;w=2, "y";a=1;w=`}, nil},
		{[]string{`"minute;a=1;w=2`, `"m"x;a=1;w=2`, `;a=1;w=2`, `m"x;a=1;w=2`}, nil},
		// The older draft's shape, and none.
		{[]string{`limit=10, remaining=1, reset=7`}, nil},
		{nil, nil},
	} {
		header := http.Header{}
		for _, line := range c.lines {
			header.Add("RateLimit", line)
		}
		if got := RateLimits(header); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %+v, want %+v", c.lines, got, c.want)
		}
	}
	if got := RateLimits(nil); got != nil {
		t.Errorf("no header: %+v", got)
	}
}

// The client says what each answer says of the limits, a refusal's before
// the wait it asks for.
func TestTheClientSaysWhatEachAnswerSaysOfTheLimits(t *testing.T) {
	refused, drawn := apitest.Load(t, "rate_limited"), apitest.Load(t, "render_clean")
	refused.Header = refused.Header.Clone()
	refused.Header.Set("RateLimit", `"minute";a=0;w=2, "day";a=97;w=40000`)
	drawn.Header = drawn.Header.Clone()
	drawn.Header.Set("RateLimit", `"minute";a=9;w=2`)
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if n++; n == 1 {
			refused.Write(w)
		} else {
			drawn.Write(w)
		}
	}))
	t.Cleanup(srv.Close)

	c := New(srv.URL, UserAgent("test"))
	c.Sleep = func(context.Context, time.Duration) error { return nil }
	var heard []string
	c.OnRateLimits = func(ls []RateLimit) {
		for _, l := range ls {
			heard = append(heard, l.Policy)
		}
	}
	c.OnWait = func(Wait) { heard = append(heard, "wait") }
	if _, err := c.Render(ctx, Request{Option: []byte(bars)}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"minute", "day", "wait", "minute"}; !reflect.DeepEqual(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}
}

// The release the server names is told from each answer that names one,
// a refusal's too, as it came; an answer that names none tells nothing
// (t252).
func TestTheClientSaysTheReleaseTheServerNames(t *testing.T) {
	refused, drawn := apitest.Load(t, "rate_limited"), apitest.Load(t, "render_clean")
	refused.Header = refused.Header.Clone()
	refused.Header.Set(HeaderRelease, "0.4.1")
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if n++; n == 1 {
			refused.Write(w)
		} else {
			drawn.Write(w)
		}
	}))
	t.Cleanup(srv.Close)

	c := New(srv.URL, UserAgent("test"))
	c.Sleep = func(context.Context, time.Duration) error { return nil }
	var heard []string
	c.OnRelease = func(v string) { heard = append(heard, v) }
	if _, err := c.Render(ctx, Request{Option: []byte(bars)}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"0.4.1"}; !reflect.DeepEqual(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}
}
