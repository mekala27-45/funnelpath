package analyze

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mekala27-45/funnelpath/internal/events"
	"github.com/mekala27-45/funnelpath/internal/funnel"
)

var base = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func sample() []events.Event {
	var in []events.Event
	for i := 0; i < 100; i++ {
		segment := "free"
		if i%2 == 0 {
			segment = "pro"
		}
		user := fmt.Sprintf("user-%03d", i)
		in = append(in, events.Event{UserID: user, Name: "view", Time: base, Segment: segment})
		if i < 60 {
			in = append(in, events.Event{UserID: user, Name: "signup", Time: base.Add(10 * time.Minute), Segment: segment})
		}
		if i < 30 {
			in = append(in, events.Event{UserID: user, Name: "purchase", Time: base.Add(40 * time.Minute), Segment: segment})
		}
	}
	return in
}

func def() funnel.Definition {
	return funnel.Definition{Steps: []string{"view", "signup", "purchase"}, Window: 24 * time.Hour}
}

func TestAnalyzeExactNumbers(t *testing.T) {
	r, err := Analyze(sample(), events.LoadStats{}, def(), nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Started != 100 || r.Converted != 30 || r.OverallRate != 0.3 {
		t.Fatalf("started %d converted %d rate %.3f", r.Started, r.Converted, r.OverallRate)
	}
	if r.StepStats[1].Users != 60 || r.StepStats[1].FromPrev != 0.6 {
		t.Fatalf("signup step %+v", r.StepStats[1])
	}
	if r.StepStats[2].FromPrev != 0.5 || r.StepStats[2].DropOffFromPrev != 0.5 {
		t.Fatalf("purchase step %+v", r.StepStats[2])
	}
	if r.Timing.Converters != 30 || r.Timing.P50Seconds != 2400 {
		t.Fatalf("timing %+v", r.Timing)
	}
	for _, s := range r.StepStats {
		for _, example := range s.DroppedExamples {
			if !strings.HasPrefix(example, "user_") || strings.Contains(example, "user-0") {
				t.Fatalf("example %q is not redacted", example)
			}
		}
	}
}

func TestAnalyzeRefusals(t *testing.T) {
	if _, err := Analyze(nil, events.LoadStats{}, def(), nil, Options{}); err == nil {
		t.Fatal("empty events should be refused")
	}
	bad := funnel.Definition{Steps: []string{"view"}, Window: time.Hour}
	if _, err := Analyze(sample(), events.LoadStats{}, bad, nil, Options{}); err == nil {
		t.Fatal("one step funnel should be refused")
	}
	missing := funnel.Definition{Steps: []string{"nope", "signup"}, Window: time.Hour}
	if _, err := Analyze(sample(), events.LoadStats{}, missing, nil, Options{}); err == nil {
		t.Fatal("unknown first step should be refused with guidance")
	}
}

func TestAnomalyGuards(t *testing.T) {
	// Purchase rate is 0.50. A baseline of 0.52 is immaterial. A baseline
	// of 0.90 on only 4 users is material but noise. A baseline of 0.90
	// on 400 users flags.
	cases := []struct {
		name    string
		base    BaselineRate
		flagged bool
	}{
		{"immaterial", BaselineRate{Rate: 0.52, N: 400}, false},
		{"noisy", BaselineRate{Rate: 0.90, N: 4}, false},
		{"real", BaselineRate{Rate: 0.90, N: 400}, true},
		{"no sample", BaselineRate{Rate: 0.90, N: 0}, false},
	}
	for _, tc := range cases {
		baseline := &Baseline{Transitions: map[string]BaselineRate{"purchase": tc.base}}
		r, err := Analyze(sample(), events.LoadStats{}, def(), baseline, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Anomalies) != 1 || r.Anomalies[0].Flagged != tc.flagged {
			t.Fatalf("%s: anomalies %+v, want flagged %t", tc.name, r.Anomalies, tc.flagged)
		}
		if r.Anomalies[0].Reason == "" {
			t.Fatalf("%s: reason must explain the decision", tc.name)
		}
	}
}

func TestRedactStableAndOpaque(t *testing.T) {
	a := Redact("alice@example.com")
	if a != Redact("alice@example.com") {
		t.Fatal("redaction must be stable")
	}
	if strings.Contains(a, "alice") {
		t.Fatalf("redacted label %q leaks the id", a)
	}
}

func TestAnalyzeConcurrentSameInput(t *testing.T) {
	in := sample()
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := Analyze(in, events.LoadStats{}, def(), nil, Options{})
			if err == nil && (r.Started != 100 || r.Converted != 30) {
				err = fmt.Errorf("started %d converted %d", r.Started, r.Converted)
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}
