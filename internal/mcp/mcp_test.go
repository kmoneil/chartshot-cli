package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// echo is a server with one tool that says what it was given, and one
// that panics.
func echo(log *bytes.Buffer) *Server {
	return &Server{
		Name: "chartshot", Version: "1.2.3", Instructions: "draw charts", Log: log,
		Tools: []Tool{
			{
				Name: "say", Title: "Say", Description: "says its arguments",
				InputSchema: json.RawMessage(`{"type":"object"}`),
				Annotations: map[string]bool{"readOnlyHint": true},
				Call: func(_ context.Context, args json.RawMessage) Result {
					return Result{Content: []Content{Text(string(args)), Image([]byte{1, 2, 3}, "image/png")}}
				},
			},
			{
				Name: "boom", Description: "panics", InputSchema: json.RawMessage(`{"type":"object"}`),
				Call: func(context.Context, json.RawMessage) Result { panic("a secret in scope") },
			},
		},
	}
}

// session sends each line and returns each reply, parsed, checking that
// every line written is one JSON-RPC message. A call is answered when it
// is ready, after a message behind it perhaps, so the replies with an id
// are put in the order of their requests; one with none (the refusal of
// what has no id to answer with) keeps its place, ahead of any call in
// these tests.
func session(t *testing.T, s *Server, in string) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := s.Serve(t.Context(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	asked := map[string]int{}
	for n, line := range strings.Split(in, "\n") {
		var req struct{ ID json.RawMessage }
		if json.Unmarshal([]byte(line), &req) == nil && len(req.ID) > 0 {
			asked[idKey(req.ID)] = n
		}
	}
	var replies []map[string]any
	var placed []int
	for line := range strings.Lines(out.String()) {
		var m struct {
			ID json.RawMessage
		}
		var reply map[string]any
		if err := json.Unmarshal([]byte(line), &reply); err != nil || reply["jsonrpc"] != "2.0" {
			t.Fatalf("not a JSON-RPC message: %q", line)
		}
		_ = json.Unmarshal([]byte(line), &m)
		if _, ok := asked[idKey(m.ID)]; ok {
			placed = append(placed, len(replies))
		}
		replies = append(replies, reply)
	}
	order := slices.Clone(placed)
	slices.SortStableFunc(order, func(a, b int) int {
		key := func(i int) int { id, _ := json.Marshal(replies[i]["id"]); return asked[idKey(id)] }
		return key(a) - key(b)
	})
	sorted := slices.Clone(replies)
	for n, at := range placed {
		sorted[at] = replies[order[n]]
	}
	return sorted
}

// calls is a session held open, for calls that overlap: lines are sent
// one at a time, and each reply is read as it comes.
type calls struct {
	t       *testing.T
	in      *io.PipeWriter
	replies chan map[string]any
	done    chan error
}

func open(t *testing.T, s *Server) *calls {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	c := &calls{t, inW, make(chan map[string]any, 16), make(chan error, 1)}
	go func() {
		c.done <- s.Serve(t.Context(), inR, outW)
		outW.Close()
	}()
	go func() {
		r := bufio.NewReader(outR)
		for {
			line, err := r.ReadBytes('\n')
			if err != nil {
				close(c.replies)
				return
			}
			var m map[string]any
			if json.Unmarshal(line, &m) != nil {
				t.Errorf("not a message: %q", line)
			}
			c.replies <- m
		}
	}()
	t.Cleanup(func() { inW.Close() })
	return c
}

func (c *calls) send(line string) {
	c.t.Helper()
	if _, err := io.WriteString(c.in, line+"\n"); err != nil {
		c.t.Fatal(err)
	}
}

// next is the next reply, failing after 5 s without one.
func (c *calls) next() map[string]any {
	c.t.Helper()
	select {
	case m := <-c.replies:
		return m
	case <-time.After(5 * time.Second):
		c.t.Fatal("no reply within 5 s")
		return nil
	}
}

// at is the value at a path of keys in a reply.
func at(m any, keys ...string) any {
	for _, k := range keys {
		o, _ := m.(map[string]any)
		m = o[k]
	}
	return m
}

const modernMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

func TestA2025SessionInitializesListsAndCalls(t *testing.T) {
	var log bytes.Buffer
	r := session(t, echo(&log), strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":"four","method":"tools/call","params":{"name":"say","arguments":{"x":1}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"say"}}`,
	}, "\n")+"\n")
	if len(r) != 5 {
		t.Fatalf("%d replies: %v", len(r), r)
	}
	init := r[0]["result"]
	if at(init, "protocolVersion") != "2025-06-18" || at(init, "serverInfo", "name") != "chartshot" ||
		at(init, "serverInfo", "version") != "1.2.3" || at(init, "instructions") != "draw charts" ||
		at(init, "capabilities", "tools", "listChanged") != false {
		t.Errorf("initialize: %v", init)
	}
	if r[1]["id"] != 2.0 || r[1]["result"] == nil {
		t.Errorf("ping: %v", r[1])
	}
	tools, _ := at(r[2]["result"], "tools").([]any)
	if len(tools) != 2 || at(tools[0], "name") != "say" || at(tools[0], "title") != "Say" ||
		at(tools[0], "inputSchema", "type") != "object" || at(tools[0], "annotations", "readOnlyHint") != true {
		t.Errorf("tools/list: %v", r[2])
	}
	if at(r[2]["result"], "resultType") != nil || at(r[3]["result"], "resultType") != nil {
		t.Errorf("a 2025 result says resultType: %v, %v", r[2], r[3])
	}
	call := r[3]["result"]
	content, _ := at(call, "content").([]any)
	if r[3]["id"] != "four" || len(content) != 2 || at(content[0], "text") != `{"x":1}` || at(call, "isError") != false ||
		at(content[1], "type") != "image" || at(content[1], "data") != "AQID" || at(content[1], "mimeType") != "image/png" {
		t.Errorf("tools/call: %v", r[3])
	}
	if c, _ := at(r[4]["result"], "content").([]any); len(c) == 0 || at(c[0], "text") != "{}" {
		t.Errorf("no arguments is {}: %v", r[4])
	}
}

func TestInitializeSettlesOnARevisionSpokenHere(t *testing.T) {
	for asked, want := range map[string]string{
		"2025-11-25": "2025-11-25", "2025-03-26": "2025-03-26", "2024-11-05": "2025-11-25", "": "2025-11-25", Modern: "2025-11-25",
	} {
		r := session(t, echo(nil), `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"`+asked+`"}}`+"\n")
		if got := at(r[0]["result"], "protocolVersion"); got != want {
			t.Errorf("asked %q: %v, want %s", asked, got, want)
		}
	}
}

func TestA2026RequestNeedsNoHandshake(t *testing.T) {
	r := session(t, echo(nil), strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{` + modernMeta + `}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{` + modernMeta + `}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"say","arguments":{},` + modernMeta + `}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2027-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"ping","params":{` + modernMeta + `}}`,
		`{"jsonrpc":"2.0","id":7,"method":"server/discover"}`,
	}, "\n"))
	if len(r) != 7 {
		t.Fatalf("%d replies", len(r))
	}
	d := r[0]["result"]
	if at(d, "resultType") != "complete" || at(d, "_meta", "io.modelcontextprotocol/serverInfo", "name") != "chartshot" ||
		at(d, "instructions") != "draw charts" || at(d, "capabilities", "tools") == nil {
		t.Errorf("discover: %v", d)
	}
	if v, _ := at(d, "supportedVersions").([]any); len(v) != 2 || v[0] != Modern || v[1] != Legacy[0] {
		t.Errorf("supportedVersions: %v", v)
	}
	if at(r[1]["result"], "resultType") != "complete" || at(r[1]["result"], "ttlMs") != float64(ttlMs) || at(r[1]["result"], "tools") == nil {
		t.Errorf("tools/list: %v", r[1])
	}
	if at(r[2]["result"], "resultType") != "complete" || at(r[2]["result"], "isError") != false {
		t.Errorf("tools/call: %v", r[2])
	}
	if at(r[3], "error", "code") != float64(codeUnsupported) || at(r[3], "error", "data", "requested") != "2027-01-01" {
		t.Errorf("another version: %v", r[3])
	}
	if at(r[4], "error", "code") != float64(codeInvalidParams) {
		t.Errorf("no capabilities: %v", r[4])
	}
	// ping is the 2025 revisions'; discover the 2026 one's.
	for i := 5; i < 7; i++ {
		if at(r[i], "error", "code") != float64(codeMethodNotFound) {
			t.Errorf("reply %d: %v", i, r[i])
		}
	}
}

func TestMalformedMessagesAreErrorsAndTheSessionGoesOn(t *testing.T) {
	r := session(t, echo(nil), strings.Join([]string{
		`{not json`,
		`{"id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":2,"method":"nothing/here"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"nope"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":[1]}`,
		`{"jsonrpc":"2.0","method":"nothing/here"}`,
		`{"jsonrpc":"2.0","method":"tools/list"}`,
		``,
		`{"jsonrpc":"2.0","id":5,"method":"ping"}`,
	}, "\n"))
	want := []struct {
		id   any
		code float64
	}{{nil, codeParse}, {1.0, codeInvalidRequest}, {2.0, codeMethodNotFound}, {3.0, codeInvalidParams}, {4.0, codeInvalidParams}}
	if len(r) != len(want)+1 {
		t.Fatalf("%d replies (a notification is answered?): %v", len(r), r)
	}
	for i, w := range want {
		if r[i]["id"] != w.id || at(r[i], "error", "code") != w.code {
			t.Errorf("reply %d: %v, want id %v code %v", i, r[i], w.id, w.code)
		}
	}
	// The last, with no newline after it, is answered.
	if r[5]["id"] != 5.0 || r[5]["result"] == nil {
		t.Errorf("the last: %v", r[5])
	}
}

// A tools/call with no id is a notification: not answered, and not run,
// since a render_chart run would cost one of the day's charts for nothing.
func TestANotificationIsNotRun(t *testing.T) {
	calls := 0
	s := &Server{Name: "chartshot", Version: "1.2.3", Tools: []Tool{{
		Name: "count", Description: "counts its calls", InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(context.Context, json.RawMessage) Result {
			calls++
			return Result{Content: []Content{Text("counted")}}
		},
	}}}
	r := session(t, s, strings.Join([]string{
		`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"count"}}`,
		`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"count",` + modernMeta + `}}`,
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
	}, "\n")+"\n")
	if calls != 0 || len(r) != 1 || r[0]["id"] != 1.0 {
		t.Errorf("%d calls, replies %v", calls, r)
	}
}

func TestAMessageTooLargeIsRefusedAndTheNextIsRead(t *testing.T) {
	big := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"say","arguments":{"x":"` + strings.Repeat("a", MaxFrameBytes) + `"}}}`
	r := session(t, echo(nil), big+"\n"+`{"jsonrpc":"2.0","id":2,"method":"ping"}`+"\n")
	if len(r) != 2 || r[0]["id"] != nil || at(r[0], "error", "code") != float64(codeInvalidRequest) ||
		!strings.Contains(at(r[0], "error", "message").(string), "8388608 bytes") || r[1]["id"] != 2.0 {
		t.Errorf("%v", r)
	}
}

// The limit is the message's, without its line end: exactly MaxFrameBytes
// is read whether a \n, a \r\n or the end of the stream follows it, and
// one byte more is refused, the last message too, which drained into the
// end of the stream and went unanswered (t97).
func TestTheLimitIsTheMessagesWhereverItEnds(t *testing.T) {
	sized := func(id, n int) string {
		head := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"ping","x":"`, id)
		return head + strings.Repeat("a", n-len(head)-len(`"}`)) + `"}`
	}
	r := session(t, echo(nil), sized(1, MaxFrameBytes)+"\n"+sized(2, MaxFrameBytes)+"\r\n"+sized(3, MaxFrameBytes+1)+"\n"+sized(4, MaxFrameBytes))
	if len(r) != 4 || r[0]["id"] != 1.0 || r[1]["id"] != 2.0 || r[2]["id"] != nil || at(r[2], "error", "code") != float64(codeInvalidRequest) || r[3]["id"] != 4.0 {
		t.Errorf("%d replies: %v", len(r), r)
	}
	for _, end := range []string{"", "\n"} {
		r = session(t, echo(nil), `{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"+sized(2, MaxFrameBytes+1)+end)
		if len(r) != 2 || r[0]["id"] != 1.0 || at(r[1], "error", "code") != float64(codeInvalidRequest) {
			t.Errorf("the last too large, then %q: %v", end, r)
		}
	}
}

// JSON that is not a request is -32600, with its id where one can be
// read, so the client waiting on it is answered; -32700 is for what is
// not JSON (t97). A batch is refused in a session that is not of
// 2025-03-26, saying so.
func TestJSONThatIsNotARequestIsAnsweredWithItsID(t *testing.T) {
	r := session(t, echo(nil), strings.Join([]string{
		`{"jsonrpc":"2.0","id":7,"method":5}`,
		`{"jsonrpc":2,"id":"eight","method":"ping"}`,
		`[{"jsonrpc":"2.0","id":9,"method":"ping"}]`,
		`42`,
		`{"jsonrpc":"2.0","id":10,"method":"ping"`,
	}, "\n"))
	want := []struct {
		id   any
		code float64
	}{{7.0, codeInvalidRequest}, {"eight", codeInvalidRequest}, {nil, codeInvalidRequest}, {nil, codeInvalidRequest}, {nil, codeParse}}
	if len(r) != len(want) {
		t.Fatalf("%d replies: %v", len(r), r)
	}
	for i, w := range want {
		if r[i]["id"] != w.id || at(r[i], "error", "code") != w.code {
			t.Errorf("reply %d: %v, want id %v code %v", i, r[i], w.id, w.code)
		}
	}
	if !strings.Contains(at(r[2], "error", "message").(string), "batch") {
		t.Errorf("a batch: %v", r[2])
	}
}

// A client that is still running keeps stdin open, and may send SIGTERM
// before it closes it: main turns the signal into a cancel, which has to
// end the session while it waits for the next message (t36).
func TestACancelEndsTheSessionWhileItWaitsForAMessage(t *testing.T) {
	inR, inW := io.Pipe()
	defer inW.Close()
	in := reads{inR, make(chan struct{}, 8)}
	outR, outW := io.Pipe()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- echo(nil).Serve(ctx, in, outW) }()

	// It is serving: a ping is answered.
	if _, err := io.WriteString(inW, `{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"); err != nil {
		t.Fatal(err)
	}
	if reply, err := bufio.NewReader(outR).ReadString('\n'); err != nil || !strings.Contains(reply, `"result"`) {
		t.Fatalf("the ping: %q, %v", reply, err)
	}

	// Nothing more comes, and stdin stays open. The cancel comes once the
	// server is in its read for the next message (the second read; the
	// first brought the ping), not before it gets there.
	for range 2 {
		select {
		case <-in.started:
		case <-time.After(time.Second):
			t.Fatal("the server never read again")
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Serve was still waiting for a message a second after the cancel")
	}
}

// reads is a reader that says on started each time a read of it starts.
type reads struct {
	r       io.Reader
	started chan struct{}
}

func (r reads) Read(p []byte) (int, error) {
	r.started <- struct{}{}
	return r.r.Read(p)
}

// Calls run MaxCalls at a time, beside the messages after them, and a
// cancel is heard while they run (t239): a call waiting its turn is
// dropped and never started, one under way has its context cancelled,
// and neither is answered. A call waiting starts as one ends, in the
// order they came; the session ends once each is answered.
func TestCallsRunSideBySideAndACancelIsHeard(t *testing.T) {
	started := make(chan string, 16)
	cancelled := make(chan string, 16)
	release := make(chan struct{})
	s := &Server{Name: "chartshot", Version: "1.2.3", Tools: []Tool{{
		Name: "slow", Description: "waits", InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(ctx context.Context, args json.RawMessage) Result {
			started <- string(args)
			select {
			case <-release:
				return Result{Content: []Content{Text("drawn " + string(args))}}
			case <-ctx.Done():
				// A request this stops returns the cause, which is to read
				// as a cancel and not as a server out of reach (t581).
				if !errors.Is(context.Cause(ctx), context.Canceled) {
					t.Errorf("the cause of a cancel is %v", context.Cause(ctx))
				}
				cancelled <- string(args)
				return Failed("cancelled")
			}
		},
	}}}
	c := open(t, s)
	slow := func(id int) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"slow","arguments":{"n":%d}}}`, id, id)
	}
	for id := 1; id <= MaxCalls+2; id++ {
		c.send(slow(id))
	}
	var first []string
	for range MaxCalls {
		select {
		case a := <-started:
			first = append(first, a)
		case <-time.After(5 * time.Second):
			t.Fatalf("%d calls started, want %d", len(first), MaxCalls)
		}
	}
	slices.Sort(first)
	if want := []string{`{"n":1}`, `{"n":2}`, `{"n":3}`, `{"n":4}`}; !slices.Equal(first, want) {
		t.Errorf("started %q, want the first %d", first, MaxCalls)
	}

	// A ping is answered while they run.
	c.send(`{"jsonrpc":"2.0","id":"p","method":"ping"}`)
	if r := c.next(); r["id"] != "p" {
		t.Fatalf("a ping behind the calls: %v", r)
	}

	// 2 is under way, 5 waiting; "nine" and 6 are not calls under way. 5
	// is dropped, so 6 takes 2's turn when it ends.
	c.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":5,"reason":"the user stopped it"}}`)
	c.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"nine"}}`)
	c.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId": 2}}`)
	select {
	case a := <-cancelled:
		if a != `{"n":2}` {
			t.Errorf("cancelled %s, want 2", a)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the call under way was not cancelled")
	}
	select {
	case a := <-started:
		if a != `{"n":6}` {
			t.Errorf("%s started in 2's turn, want 6: 5 was cancelled", a)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no call took 2's turn")
	}

	// An id in use by a call not yet answered is refused.
	c.send(slow(3))
	if r := c.next(); r["id"] != 3.0 || at(r, "error", "code") != float64(codeInvalidRequest) {
		t.Errorf("a second call 3: %v", r)
	}

	// The rest are answered once drawn, and the session ends with them.
	close(release)
	c.in.Close()
	var answered []float64
	for r := range c.replies {
		answered = append(answered, r["id"].(float64))
		if at(r, "result", "isError") != false {
			t.Errorf("%v", r)
		}
	}
	slices.Sort(answered)
	if !slices.Equal(answered, []float64{1, 3, 4, 6}) {
		t.Errorf("answered %v, want 1, 3, 4 and 6: 2 and 5 were cancelled", answered)
	}
	if err := <-c.done; err != nil {
		t.Error(err)
	}
	if len(started) != 0 {
		t.Errorf("a cancelled call started: %s", <-started)
	}
}

// A session that ends while calls wait their turn drops them, and those
// under way end with it: Serve returns, not waiting on them for ever.
func TestAnEndedSessionDropsTheCallsWaiting(t *testing.T) {
	started := make(chan struct{}, 16)
	s := &Server{Name: "chartshot", Version: "1.2.3", Tools: []Tool{{
		Name: "slow", Description: "waits", InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(ctx context.Context, _ json.RawMessage) Result {
			started <- struct{}{}
			<-ctx.Done()
			return Failed("cancelled")
		},
	}}}
	inR, inW := io.Pipe()
	defer inW.Close()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, inR, io.Discard) }()
	for id := 1; id <= MaxCalls+3; id++ {
		fmt.Fprintf(inW, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"slow"}}`+"\n", id)
	}
	for range MaxCalls {
		<-started
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Serve still waiting 5 s after the session ended")
	}
	if len(started) != 0 {
		t.Errorf("%d waiting calls started after the end", len(started))
	}
}

func TestAPanickingToolFailsThatCallAlone(t *testing.T) {
	var log bytes.Buffer
	r := session(t, echo(&log), `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"boom"}}`+"\n"+
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`+"\n")
	if len(r) != 2 || at(r[0], "error", "code") != float64(codeInternal) || r[1]["result"] == nil {
		t.Fatalf("%v", r)
	}
	if msg := at(r[0], "error", "message").(string); strings.Contains(msg, "secret") {
		t.Errorf("the reply holds what was in scope: %s", msg)
	}
	if !strings.Contains(log.String(), "a secret in scope") {
		t.Errorf("the log lacks the panic: %s", log.String())
	}
}

// A session of 2025-03-26, the one revision with batches, has a list of
// messages answered with a list of their replies, in order (t102): a
// notification is owed none, what is not a request is refused in its
// place, and an initialize in one is refused. A list of notifications
// alone is answered with nothing, and an empty one refused.
func TestABatchIsAnsweredWithAListIn20250326(t *testing.T) {
	var out bytes.Buffer
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`[{"jsonrpc":"2.0","id":2,"method":"ping"},{"jsonrpc":"2.0","method":"notifications/initialized"},5,` +
			`{"jsonrpc":"2.0","id":"c","method":"tools/call","params":{"name":"say","arguments":{"a":1}}},{"jsonrpc":"2.0","id":4,"method":"initialize"}]`,
		`[{"jsonrpc":"2.0","method":"notifications/cancelled"}]`,
		`[]`,
		`{"jsonrpc":"2.0","id":6,"method":"ping"}`,
	}, "\n")
	if err := echo(nil).Serve(t.Context(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("%d lines: %s", len(lines), out.String())
	}
	var list []map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &list); err != nil || len(list) != 4 {
		t.Fatalf("the batch's replies: %v: %s", err, lines[1])
	}
	if list[0]["id"] != 2.0 || list[0]["result"] == nil ||
		list[1]["id"] != nil || at(list[1], "error", "code") != float64(codeInvalidRequest) ||
		list[2]["id"] != "c" || !strings.Contains(lines[1], `"text":"{\"a\":1}"`) ||
		list[3]["id"] != 4.0 || !strings.Contains(at(list[3], "error", "message").(string), "initialize is not sent in a batch") {
		t.Errorf("%s", lines[1])
	}
	if !strings.Contains(lines[2], `"id":null`) || !strings.Contains(lines[2], "a batch with nothing in it") {
		t.Errorf("an empty list: %s", lines[2])
	}
	if !strings.HasPrefix(lines[3], `{"jsonrpc":"2.0","id":6,"result"`) {
		t.Errorf("the session goes on: %s", lines[3])
	}

	// Any other session refuses one, as before.
	for _, version := range []string{"2025-06-18", "2025-11-25", ""} {
		open := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"` + version + `"}}` + "\n"
		if version == "" {
			open = ""
		}
		r := session(t, echo(nil), open+`[{"jsonrpc":"2.0","id":9,"method":"ping"}]`)
		last := r[len(r)-1]
		if last["id"] != nil || at(last, "error", "code") != float64(codeInvalidRequest) || !strings.Contains(at(last, "error", "message").(string), "only in a session of 2025-03-26") {
			t.Errorf("%q: %v", version, last)
		}
	}
}

// A call knows when it came, before it waited its turn, so that a time it
// is given in all counts the wait (t355): five calls at once were each
// given 9 s from when they started, and the fifth was answered at 14.6 s.
func TestACallKnowsWhenItCameBeforeItsTurn(t *testing.T) {
	const hold = 150 * time.Millisecond
	waits := make(chan time.Duration, 16)
	s := &Server{Name: "chartshot", Version: "1.2.3", Tools: []Tool{{
		Name: "slow", Description: "waits", InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(ctx context.Context, args json.RawMessage) Result {
			at, ok := Arrived(ctx)
			if !ok {
				t.Error("a call with no time it came")
			}
			waits <- time.Since(at)
			time.Sleep(hold)
			return Result{Content: []Content{Text("drawn")}}
		},
	}}}
	c := open(t, s)
	for id := 1; id <= MaxCalls+1; id++ {
		c.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"slow","arguments":{}}}`, id))
	}
	for range MaxCalls + 1 {
		c.next()
	}
	c.in.Close()
	if err := <-c.done; err != nil {
		t.Error(err)
	}
	close(waits)
	var longest time.Duration
	for w := range waits {
		longest = max(longest, w)
	}
	if longest < hold-10*time.Millisecond {
		t.Errorf("the last call had waited %s when it started, want a turn's %s at the least", longest, hold)
	}

	// A batch's calls came together, and the second waits for the first
	// (t581).
	waits = make(chan time.Duration, 2)
	const slow = `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"slow","arguments":{}}}`
	var out bytes.Buffer
	in := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}` + "\n[" + fmt.Sprintf(slow+","+slow, 2, 3) + "]\n"
	if err := s.Serve(t.Context(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if first, second := <-waits, <-waits; first > hold/2 || second < hold-10*time.Millisecond {
		t.Errorf("a batch's calls had waited %s and %s, want none and %s", first, second, hold)
	}
}

// Arguments that are no object are refused in the words of the protocol,
// and the tool is not run (t581): the answer named a type of Go's.
func TestArgumentsAreAnObject(t *testing.T) {
	for args, kind := range map[string]string{`"{}"`: "a string", `[{"a":1}]`: "a list", `5`: "a number", `true`: "true or false"} {
		r := session(t, echo(new(bytes.Buffer)), `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"say","arguments":`+args+`}}`)
		text, _ := json.Marshal(at(r[0], "result", "content"))
		if at(r[0], "result", "isError") != true || !strings.Contains(string(text), "arguments is an object, with the keys the inputSchema has, and was given "+kind) {
			t.Errorf("%s: %v", args, r[0])
		}
	}
}
