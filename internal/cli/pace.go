package cli

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

// pacer spaces a run's requests to a plan's limits, so that a render of
// several is not refused for going too fast: a burst at once, and then
// one each 60/perMinute seconds, as the server counts them. It counts
// only this run's requests. Another's in the same minute can still earn
// a 429, and the client's wait for Retry-After covers that.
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
