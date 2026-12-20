// Package funnel validates a funnel definition and reconstructs each
// user journey through it. Reconstruction is where funnel numbers are won
// or lost: exports arrive out of order, with duplicate rows and repeated
// steps, and the rules below pin down exactly how each case counts.
package funnel

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mekala27-45/funnelpath/internal/events"
)

// MaxWindow caps the conversion window at 90 days. Longer windows usually
// mean a unit mistake in the definition rather than a real funnel.
const MaxWindow = 90 * 24 * time.Hour

// Definition is an ordered list of event names plus the window inside
// which a journey must complete, measured from the first step.
type Definition struct {
	Steps  []string      `json:"steps"`
	Window time.Duration `json:"window"`
}

// Validate refuses definitions that cannot produce a meaningful funnel.
// Refusal is deliberate: a one step funnel or a repeated step name would
// otherwise return confident looking numbers that mean nothing.
func (d Definition) Validate() error {
	if len(d.Steps) < 2 {
		return fmt.Errorf("funnel needs at least 2 steps, got %d", len(d.Steps))
	}
	seen := make(map[string]bool, len(d.Steps))
	for i, step := range d.Steps {
		trimmed := strings.TrimSpace(step)
		if trimmed == "" {
			return fmt.Errorf("funnel step %d is empty", i+1)
		}
		if seen[trimmed] {
			return fmt.Errorf("funnel step %q appears more than once; repeated steps need distinct event names", trimmed)
		}
		seen[trimmed] = true
	}
	if d.Window <= 0 {
		return fmt.Errorf("conversion window must be positive, got %s", d.Window)
	}
	if d.Window > MaxWindow {
		return fmt.Errorf("conversion window %s exceeds the 90 day cap; check the unit", d.Window)
	}
	return nil
}

// Normalised returns the definition with step names trimmed.
func (d Definition) Normalised() Definition {
	steps := make([]string, len(d.Steps))
	for i, s := range d.Steps {
		steps[i] = strings.TrimSpace(s)
	}
	return Definition{Steps: steps, Window: d.Window}
}

// Journey is one user path through the funnel. Reached counts matched
// steps, so Reached == len(steps) means full conversion. StepTimes holds
// the matched event time per step, in order.
type Journey struct {
	UserID    string
	Segment   string
	Reached   int
	StepTimes []time.Time
}

// Converted reports whether the journey matched every step.
func (j Journey) Converted(totalSteps int) bool {
	return j.Reached == totalSteps
}

// TimeToConvert is last step minus first step for full converters.
func (j Journey) TimeToConvert(totalSteps int) (time.Duration, bool) {
	if !j.Converted(totalSteps) || len(j.StepTimes) < 2 {
		return 0, false
	}
	return j.StepTimes[len(j.StepTimes)-1].Sub(j.StepTimes[0]), true
}

// Reconstruct builds one journey per user who fired the first step.
//
// Rules, in order:
//   - Events are sorted by time per user, so out of order arrival in the
//     export does not change the result.
//   - Every occurrence of the first step is a candidate anchor. A user who
//     enters, stalls, and re-enters later gets credit for the attempt that
//     reached furthest; ties keep the earliest anchor.
//   - From an anchor, each next step matches its first occurrence at or
//     after the previous matched step and inside the window. Repeat
//     firings of an already matched step are ignored.
//   - Steps fired before the anchor or after the window never count.
//
// The input slice is not modified.
func Reconstruct(in []events.Event, def Definition) ([]Journey, error) {
	if err := def.Validate(); err != nil {
		return nil, err
	}
	def = def.Normalised()
	byUser := make(map[string][]events.Event)
	for _, e := range in {
		byUser[e.UserID] = append(byUser[e.UserID], e)
	}
	users := make([]string, 0, len(byUser))
	for user := range byUser {
		users = append(users, user)
	}
	sort.Strings(users)

	var journeys []Journey
	for _, user := range users {
		userEvents := append([]events.Event(nil), byUser[user]...)
		sort.SliceStable(userEvents, func(i, j int) bool {
			return userEvents[i].Time.Before(userEvents[j].Time)
		})
		best := Journey{UserID: user}
		for anchorIdx, anchor := range userEvents {
			if anchor.Name != def.Steps[0] {
				continue
			}
			times := []time.Time{anchor.Time}
			prev := anchor.Time
			for _, step := range def.Steps[1:] {
				matched := false
				for _, e := range userEvents[anchorIdx+1:] {
					if e.Name != step {
						continue
					}
					if e.Time.Before(prev) {
						continue
					}
					if e.Time.Sub(anchor.Time) > def.Window {
						break
					}
					times = append(times, e.Time)
					prev = e.Time
					matched = true
					break
				}
				if !matched {
					break
				}
			}
			if len(times) > best.Reached {
				segment := anchor.Segment
				if segment == "" {
					segment = "unknown"
				}
				best = Journey{
					UserID:    user,
					Segment:   segment,
					Reached:   len(times),
					StepTimes: times,
				}
				if best.Reached == len(def.Steps) {
					break
				}
			}
		}
		if best.Reached > 0 {
			journeys = append(journeys, best)
		}
	}
	return journeys, nil
}
