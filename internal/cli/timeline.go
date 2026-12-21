package cli

import (
	"encoding/json"
	"fmt"

	"github.com/kmoneil/chartshot-cli/internal/api"
)

// timelineNote is what stderr says of a timeline drawn played, as a GIF
// or an animated PNG, that has no autoPlay: it plays its first option and
// stops, and the server says nothing of it (t477). A timeline inside
// baseOption is the one read where the option holds two: one left there
// without autoPlay played a race of 21 steps as its first. Nothing for
// a still, a chart with no timeline, or one of a single option.
func timelineNote(input string, option []byte, format string) []string {
	if !api.IsAnimated(format) {
		return nil
	}
	type timeline struct {
		AutoPlay bool `json:"autoPlay"`
	}
	var o struct {
		Timeline   *timeline `json:"timeline"`
		BaseOption struct {
			Timeline *timeline `json:"timeline"`
		} `json:"baseOption"`
		Options []json.RawMessage `json:"options"`
	}
	if json.Unmarshal(option, &o) != nil || len(o.Options) < 2 {
		return nil
	}
	read, path, two := o.Timeline, "timeline", ""
	if o.BaseOption.Timeline != nil {
		read, path = o.BaseOption.Timeline, "baseOption.timeline"
		if o.Timeline != nil && o.Timeline.AutoPlay {
			two = ", which is read in place of the timeline at the top: leave it out"
		}
	}
	if read == nil || read.AutoPlay {
		return nil
	}
	if two == "" {
		two = fmt.Sprintf(": --set %s.autoPlay=true plays all %d", path, len(o.Options))
	}
	return []string{fmt.Sprintf("%s: only the first of its %d options plays, as %s has no autoPlay%s", shownInput(input), len(o.Options), path, two)}
}
