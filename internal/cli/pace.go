package cli

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
)

// pacer spaces a run's requests to a plan's limits, so that a render of
// several is not refused for going too fast: a burst at once, and then
// one each 60/perMinute seconds, as the server counts them. It counts
// this run's requests, and slows for what the server says of its own
// count: the RateLimit header of each answer (heard), and a 429 (refused),
// since another's requests in the same minute spend the same limit.
type pacer struct {
	env Env
	// every is the time between requests once the burst is spent, and
	// burst how many may go at once.
	every time.Duration
	burst int

	mu sync.Mutex
	// tat is when the next request would go if there were no burst: the
	// theoretical arrival time of the generic cell rate algorithm.
	tat time.Time
}

// margin is added to the time between requests: a request that left on
// time can arrive a little early next to one the network held up.
const margin = 1.05

// newPacer is the pace for perMinute requests a minute with a burst of
// burst, or nil for no pace when either is not a positive number.
func newPacer(env Env, perMinute, burst int) *pacer {
	if perMinute <= 0 || burst <= 0 {
		return nil
	}
	return &pacer{
		env:   env,
		every: time.Duration(float64(time.Minute) / float64(perMinute) * margin),
		burst: burst,
	}
}

// wait waits until the next request may go, or until ctx ends. A nil
// pacer never waits.
func (p *pacer) wait(ctx context.Context) error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	now := p.env.now()
	if p.tat.Before(now) {
		p.tat = now
	}
	at := p.tat.Add(-time.Duration(p.burst-1) * p.every)
	p.tat = p.tat.Add(p.every)
	p.mu.Unlock()
	if !at.After(now) {
		return ctx.Err()
	}
	return p.env.sleep(ctx, at.Sub(now))
}

// heard is what an answer said of one of the server's limits: left more
// go through at once now, and one more after reset. The pace slows to
// it and never speeds up for it, since an answer that comes back while
// others are on their way has not counted them. A wait longer than the
// client sits through (a spent day) is not kept here: the next request
// is refused, and the run stops on what the server says.
func (p *pacer) heard(left int, reset time.Duration) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.env.now()
	var tat time.Time
	switch {
	case left >= p.burst:
		return
	case left > 0:
		tat = now.Add(time.Duration(p.burst-left) * p.every)
	case reset <= api.MaxWait:
		tat = now.Add(reset + time.Duration(p.burst-1)*p.every)
	default:
		return
	}
	if tat.After(p.tat) {
		p.tat = tat
	}
}

// refused is a request the server refused for coming too fast, which the
// client sends again after a wait of after. The server's burst is spent
// (another run, or a validate loop, spent it before this one began), so
// that resend takes the place the server frees, and the next request
// goes one interval after it. Without this the pace's own burst outlived
// the server's, and nearly every request of such a run was refused once
// (t47).
func (p *pacer) refused(after time.Duration) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if tat := p.env.now().Add(after + time.Duration(p.burst)*p.every); tat.After(p.tat) {
		p.tat = tat
	}
}

// planPace is the pace of the plan without an account, from the server's
// capabilities: perMinute and burst, 0 and 0 when the answer does not say.
func planPace(capabilities json.RawMessage) (perMinute, burst int) {
	var c struct {
		Plans struct {
			Anonymous struct {
				PerMinute int `json:"perMinute"`
				Burst     int `json:"burst"`
			} `json:"anonymous"`
		} `json:"plans"`
	}
	if json.Unmarshal(capabilities, &c) != nil {
		return 0, 0
	}
	return c.Plans.Anonymous.PerMinute, c.Plans.Anonymous.Burst
}
