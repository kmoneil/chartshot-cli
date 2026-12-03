package cli

import (
	"context"
	"testing"
	"time"
)

// The pace slows to what the server says of its limits, and never speeds
// up for it.
func TestThePaceSlowsToWhatTheServerSays(t *testing.T) {
	bg := context.Background()
	clock := &fakeClock{t: time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)}
	start := clock.Now()
	since := func() time.Duration { return clock.Now().Sub(start) }
	p := newPacer(Env{Now: clock.Now, Sleep: clock.Sleep}, 30, 10)
	every := p.every

	// More left than the burst, and a spent day's wait of hours, change
	// nothing: the server refuses the next request and says why.
	p.heard(500, time.Second)
	p.heard(0, 7*time.Hour)
	if err := p.wait(bg); err != nil || since() != 0 {
		t.Fatalf("waited %s: %v", since(), err)
	}

	// Three left: three go at once, the fourth an interval after.
	p.heard(3, 2*time.Second)
	for range 3 {
		_ = p.wait(bg)
	}
	if since() != 0 {
		t.Errorf("three left, waited %s", since())
	}
	_ = p.wait(bg)
	if since() != every {
		t.Errorf("the fourth went after %s, want %s", since(), every)
	}

	// None left and one more in 5 s: the next goes in 5 s.
	at := since()
	p.heard(0, 5*time.Second)
	_ = p.wait(bg)
	if got := since() - at; got != 5*time.Second {
		t.Errorf("none left, the next went after %s, want 5s", got)
	}

	// Refused, and sent again after 2 s: the next goes an interval after
	// that resend.
	at = since()
	p.refused(2 * time.Second)
	_ = p.wait(bg)
	if got := since() - at; got != 2*time.Second+every {
		t.Errorf("after a refusal, the next went after %s, want %s", got, 2*time.Second+every)
	}

	// Lots left after all that is not a reason to hurry.
	at = since()
	p.heard(9, 2*time.Second)
	_ = p.wait(bg)
	if got := since() - at; got != every {
		t.Errorf("the next went after %s, want the pace's %s", got, every)
	}

	// No pace hears nothing.
	var none *pacer
	none.heard(0, time.Second)
	none.refused(time.Second)
}
