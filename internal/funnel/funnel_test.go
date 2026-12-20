package funnel

import (
	"testing"
	"time"

	"github.com/mekala27-45/funnelpath/internal/events"
)

var base = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func ev(user, name string, minutes int) events.Event {
	return events.Event{UserID: user, Name: name, Time: base.Add(time.Duration(minutes) * time.Minute)}
}

func TestValidateRefusals(t *testing.T) {
	cases := []Definition{
		{Steps: nil, Window: time.Hour},
		{Steps: []string{"view"}, Window: time.Hour},
		{Steps: []string{"view", "view"}, Window: time.Hour},
		{Steps: []string{"view", ""}, Window: time.Hour},
		{Steps: []string{"view", "signup"}, Window: -time.Hour},
		{Steps: []string{"view", "signup"}, Window: 200 * 24 * time.Hour},
	}
	for i, def := range cases {
		if err := def.Validate(); err == nil {
			t.Errorf("case %d should be refused", i)
		}
	}
	valid := Definition{Steps: []string{"view", "signup"}, Window: time.Hour}
	if err := valid.Validate(); err != nil {
		t.Errorf("valid definition refused: %v", err)
	}
}

func TestReconstructOrderedWithinWindow(t *testing.T) {
	in := []events.Event{
		ev("u1", "purchase", 30),
		ev("u1", "view", 0),
		ev("u1", "signup", 10),
		ev("u2", "view", 0),
		ev("u2", "purchase", 10),
	}
	journeys, err := Reconstruct(in, Definition{Steps: []string{"view", "signup", "purchase"}, Window: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if len(journeys) != 2 {
		t.Fatalf("journeys %d, want 2", len(journeys))
	}
	if journeys[0].UserID != "u1" || journeys[0].Reached != 3 {
		t.Fatalf("u1 reached %d, want 3", journeys[0].Reached)
	}
	// u2 skipped signup, so purchase cannot count out of order.
	if journeys[1].Reached != 1 {
		t.Fatalf("u2 reached %d, want 1", journeys[1].Reached)
	}
}

func TestReconstructWindowExpiryAndReentry(t *testing.T) {
	in := []events.Event{
		ev("slow", "view", 0),
		ev("slow", "signup", 120),
		ev("again", "view", 0),
		ev("again", "view", 600),
		ev("again", "signup", 610),
	}
	journeys, err := Reconstruct(in, Definition{Steps: []string{"view", "signup"}, Window: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	byUser := map[string]Journey{}
	for _, j := range journeys {
		byUser[j.UserID] = j
	}
	if byUser["slow"].Reached != 1 {
		t.Fatalf("slow reached %d, want 1 after window expiry", byUser["slow"].Reached)
	}
	if byUser["again"].Reached != 2 {
		t.Fatalf("again reached %d, want 2 via re-entry anchor", byUser["again"].Reached)
	}
}

func TestReconstructRepeatStepsIgnored(t *testing.T) {
	in := []events.Event{
		ev("u1", "view", 0),
		ev("u1", "view", 5),
		ev("u1", "signup", 6),
		ev("u1", "signup", 7),
	}
	journeys, err := Reconstruct(in, Definition{Steps: []string{"view", "signup"}, Window: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if len(journeys) != 1 || journeys[0].Reached != 2 {
		t.Fatalf("journeys %+v, want one converted journey", journeys)
	}
	if got := journeys[0].StepTimes[1].Sub(base); got != 6*time.Minute {
		t.Fatalf("signup matched at %s, want first occurrence at 6m", got)
	}
}

func TestReconstructDoesNotMutateInput(t *testing.T) {
	in := []events.Event{ev("u1", "signup", 10), ev("u1", "view", 0)}
	if _, err := Reconstruct(in, Definition{Steps: []string{"view", "signup"}, Window: time.Hour}); err != nil {
		t.Fatal(err)
	}
	if in[0].Name != "signup" {
		t.Fatal("input order changed")
	}
}

func TestUsersWithoutFirstStepExcluded(t *testing.T) {
	in := []events.Event{ev("u1", "signup", 0)}
	journeys, err := Reconstruct(in, Definition{Steps: []string{"view", "signup"}, Window: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if len(journeys) != 0 {
		t.Fatalf("journeys %d, want 0", len(journeys))
	}
}
