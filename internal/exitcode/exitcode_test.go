package exitcode

import (
	"strings"
	"testing"
)

// TestCodesAreFrozen holds every status to its number and its name.
//
// This table is not a second copy of the implementation: it is the promise.
// A line changed here is a change to what scripts and agents branch on.
func TestCodesAreFrozen(t *testing.T) {
	frozen := []struct {
		code Code
		n    int
		name string
	}{
		{OK, 0, "ok"},
		{Usage, 1, "usage"},
		{File, 2, "file"},
		{MalformedInput, 3, "malformed_input"},
		{Warnings, 4, "warnings"},
		{StrictRefusal, 5, "strict_refusal"},
		{Refused, 6, "refused"},
		{Limit, 7, "limit"},
		{Auth, 8, "auth"},
		{Unavailable, 9, "unavailable"},
	}
	for _, f := range frozen {
		if f.code.Int() != f.n {
			t.Errorf("%s is %d, want %d", f.name, f.code.Int(), f.n)
		}
		if f.code.Name() != f.name {
			t.Errorf("status %d is named %q, want %q", f.n, f.code.Name(), f.name)
		}
	}
	if len(All()) != len(frozen) {
		t.Errorf("All() has %d statuses and %d are frozen here; a new one needs a line in this table", len(All()), len(frozen))
	}
}

func TestEveryCodeIsNamedAndDescribedInOrder(t *testing.T) {
	prev := -1
	names := map[string]bool{}
	for _, c := range All() {
		if c.Int() <= prev {
			t.Errorf("All() is out of order or repeats at %d", c.Int())
		}
		prev = c.Int()
		if c.Name() == "unknown" || names[c.Name()] {
			t.Errorf("status %d has no name of its own: %q", c.Int(), c.Name())
		}
		names[c.Name()] = true
		d := c.Description()
		if d == "" || strings.Contains(d, "\n") || strings.HasSuffix(d, ".") {
			t.Errorf("status %d: description %q: want one line with no full stop", c.Int(), d)
		}
	}
}

func TestAnUnknownNumberIsNotQuietlyValid(t *testing.T) {
	c := Code(42)
	if c.Name() != "unknown" || c.Description() != "" {
		t.Errorf("status 42 reads as %q, %q", c.Name(), c.Description())
	}
}

func TestAllReturnsACopy(t *testing.T) {
	all := All()
	all[0] = Code(99)
	if All()[0] != OK {
		t.Error("All() hands out its own table; a caller can rewrite it")
	}
}

// TestForProblem covers every code the server has (app/chart_request.zig's
// Code on 2026-12-02, with the status each comes with) and the codes it
// does not have yet.
func TestForProblem(t *testing.T) {
	cases := []struct {
		code   string
		status int
		want   Code
	}{
		{"bad_parameter", 400, Refused},
		{"invalid_json", 400, MalformedInput},
		{"option_too_large", 413, Refused},
		{"option_too_complex", 413, Refused},
		{"canvas_too_large", 422, Refused},
		{"too_many_nodes", 422, Refused},
		{"render_too_large", 422, Refused},
		{"render_timeout", 422, Refused},
		{"rate_limited", 429, Limit},
		{"quota_exhausted", 429, Limit},
		{"unauthorized", 401, Auth},
		{"overloaded", 503, Unavailable},
		{"render_failed", 500, Unavailable},

		// Codes this build has not heard of go by their HTTP status.
		{"key_revoked", 401, Auth},
		{"plan_required", 403, Auth},
		{"slow_down", 429, Limit},
		{"chart_not_found", 404, Refused},
		{"something_new", 422, Refused},
		{"maintenance", 503, Unavailable},
		{"", 502, Unavailable},
		{"", 0, Unavailable},
		{"odd", 302, Unavailable},

		// A known code keeps its status whatever HTTP status it rode in on.
		{"rate_limited", 503, Limit},
	}
	for _, c := range cases {
		if got := ForProblem(c.code, c.status); got != c.want {
			t.Errorf("ForProblem(%q, %d) = %s, want %s", c.code, c.status, got.Name(), c.want.Name())
		}
	}
	for code, c := range problems {
		if c.Name() == "unknown" {
			t.Errorf("problem code %q maps to a status that is not in the table", code)
		}
	}
}

func TestWorstKeepsZeroAndFourForEveryImageWritten(t *testing.T) {
	for _, c := range []struct {
		codes []Code
		want  Code
	}{
		{nil, OK},
		{[]Code{OK, OK}, OK},
		{[]Code{OK, Warnings, OK}, Warnings},
		{[]Code{Warnings, File}, File},
		{[]Code{MalformedInput, Warnings}, MalformedInput},
		{[]Code{File, MalformedInput, OK}, MalformedInput},
		{[]Code{Limit, Refused, Warnings}, Limit},
		{[]Code{StrictRefusal, OK}, StrictRefusal},
	} {
		if got := Worst(c.codes...); got != c.want {
			t.Errorf("Worst(%v) = %v, want %v", c.codes, got, c.want)
		}
	}
}
