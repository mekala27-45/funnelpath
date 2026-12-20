// Package eval runs labeled cases with hand computed expectations through
// the same pipeline the command line uses. The cases pin down journey
// reconstruction rules, exact rates, significance guards, anomaly flags,
// refusal behaviour, and report redaction.
package eval

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mekala27-45/funnelpath/internal/analyze"
	"github.com/mekala27-45/funnelpath/internal/events"
	"github.com/mekala27-45/funnelpath/internal/funnel"
	"github.com/mekala27-45/funnelpath/internal/report"
)

// Result is one labeled case outcome.
type Result struct {
	Name   string
	Passed bool
	Detail string
}

// Summary aggregates case results.
type Summary struct {
	Results []Result
	Passed  int
	Total   int
}

var base = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func ev(user, name string, minutes int, segment string) events.Event {
	return events.Event{
		UserID:  user,
		Name:    name,
		Time:    base.Add(time.Duration(minutes) * time.Minute),
		Segment: segment,
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func run(in []events.Event, def funnel.Definition, baseline *analyze.Baseline) (analyze.Report, error) {
	return analyze.Analyze(in, events.LoadStats{}, def, baseline, analyze.Options{})
}

// Run executes every labeled case and returns the summary. A case fails
// loudly with the mismatched value named, never silently.
func Run() Summary {
	var results []Result
	add := func(name string, err error, detail string) {
		results = append(results, Result{Name: name, Passed: err == nil, Detail: detail})
		if err != nil {
			results[len(results)-1].Detail = err.Error()
		}
	}

	// Case 1: plain funnel, exact counts and rates.
	// 10 start, 8 reach signup, 5 reach purchase.
	{
		var in []events.Event
		for i := 0; i < 10; i++ {
			user := fmt.Sprintf("plain-%d", i)
			in = append(in, ev(user, "view", 0, "free"))
			if i < 8 {
				in = append(in, ev(user, "signup", 10, "free"))
			}
			if i < 5 {
				in = append(in, ev(user, "purchase", 40, "free"))
			}
		}
		r, err := run(in, funnel.Definition{Steps: []string{"view", "signup", "purchase"}, Window: 24 * time.Hour}, nil)
		detail := ""
		if err == nil {
			detail = fmt.Sprintf("started %d converted %d overall %.3f", r.Started, r.Converted, r.OverallRate)
			switch {
			case r.Started != 10 || r.Converted != 5:
				err = fmt.Errorf("counts started %d converted %d, want 10 and 5", r.Started, r.Converted)
			case !near(r.StepStats[1].FromPrev, 0.8):
				err = fmt.Errorf("signup rate %.6f, want 0.8", r.StepStats[1].FromPrev)
			case !near(r.StepStats[2].FromPrev, 0.625):
				err = fmt.Errorf("purchase rate %.6f, want 0.625", r.StepStats[2].FromPrev)
			case !near(r.OverallRate, 0.5):
				err = fmt.Errorf("overall %.6f, want 0.5", r.OverallRate)
			case r.Timing.P50Seconds != 2400:
				err = fmt.Errorf("median time %.0fs, want 2400s", r.Timing.P50Seconds)
			}
		}
		add("exact rates on a plain funnel", err, detail)
	}

	// Case 2: duplicates, out of order rows, repeat entry, window expiry.
	// User a converts on a second entry after stalling. User b fires the
	// last step outside the window and must not convert. User c fires
	// steps out of order in the export but in order by time.
	{
		in := []events.Event{
			ev("a", "view", 0, "free"),
			ev("a", "view", 600, "free"),
			ev("a", "signup", 610, "free"),
			ev("a", "purchase", 620, "free"),
			ev("b", "view", 0, "free"),
			ev("b", "signup", 10, "free"),
			ev("b", "purchase", 60*30, "free"),
			ev("c", "purchase", 30, "free"),
			ev("c", "view", 0, "free"),
			ev("c", "signup", 20, "free"),
			ev("c", "signup", 20, "free"),
		}
		r, err := run(in, funnel.Definition{Steps: []string{"view", "signup", "purchase"}, Window: 24 * time.Hour}, nil)
		detail := ""
		if err == nil {
			detail = fmt.Sprintf("started %d converted %d", r.Started, r.Converted)
			if r.Started != 3 || r.Converted != 2 {
				err = fmt.Errorf("started %d converted %d, want 3 and 2", r.Started, r.Converted)
			}
		}
		add("duplicates out of order repeat entry window", err, detail)
	}

	// Case 3: segment significance with a small segment guard.
	// Pro converts 80 of 100, free converts 40 of 100, trial has 5 users
	// and must not earn a flag however extreme its rate looks.
	{
		var in []events.Event
		build := func(prefix, segment string, users, converters int) {
			for i := 0; i < users; i++ {
				user := fmt.Sprintf("%s-%d", prefix, i)
				in = append(in, ev(user, "view", 0, segment))
				if i < converters {
					in = append(in, ev(user, "purchase", 30, segment))
				}
			}
		}
		build("pro", "pro", 100, 80)
		build("free", "free", 100, 40)
		build("trial", "trial", 5, 5)
		r, err := run(in, funnel.Definition{Steps: []string{"view", "purchase"}, Window: 24 * time.Hour}, nil)
		detail := ""
		if err == nil {
			bySegment := map[string]analyze.SegmentStat{}
			for _, s := range r.Segments {
				bySegment[s.Segment] = s
			}
			detail = fmt.Sprintf("pro significant %t trial significant %t",
				bySegment["pro"].Significant, bySegment["trial"].Significant)
			switch {
			case !bySegment["pro"].Significant:
				err = fmt.Errorf("pro gap 0.80 vs rest should be significant, p=%.4f", bySegment["pro"].P)
			case bySegment["trial"].Significant:
				err = fmt.Errorf("trial segment of 5 must not earn a significance flag")
			case bySegment["trial"].Note == "":
				err = fmt.Errorf("trial segment should explain the withheld flag")
			}
		}
		add("segment significance and small segment guard", err, detail)
	}

	// Case 4: anomaly flags against a baseline.
	// Signup holds at the baseline rate. Purchase drops from a 0.80
	// baseline on 200 users to 0.50 on 100 and must flag.
	{
		var in []events.Event
		for i := 0; i < 100; i++ {
			user := fmt.Sprintf("anom-%d", i)
			in = append(in, ev(user, "view", 0, "free"))
			in = append(in, ev(user, "signup", 10, "free"))
			if i < 50 {
				in = append(in, ev(user, "purchase", 20, "free"))
			}
		}
		baseline := &analyze.Baseline{Transitions: map[string]analyze.BaselineRate{
			"signup":   {Rate: 1.0, N: 200},
			"purchase": {Rate: 0.8, N: 200},
		}}
		r, err := run(in, funnel.Definition{Steps: []string{"view", "signup", "purchase"}, Window: 24 * time.Hour}, baseline)
		detail := ""
		if err == nil {
			flags := map[string]bool{}
			for _, a := range r.Anomalies {
				flags[a.Step] = a.Flagged
			}
			detail = fmt.Sprintf("signup flagged %t purchase flagged %t", flags["signup"], flags["purchase"])
			if flags["signup"] || !flags["purchase"] {
				err = fmt.Errorf("flags signup %t purchase %t, want false and true", flags["signup"], flags["purchase"])
			}
		}
		add("baseline anomaly flags", err, detail)
	}

	// Case 5: invalid definitions are refused, all four shapes.
	{
		defs := []funnel.Definition{
			{Steps: []string{"only"}, Window: time.Hour},
			{Steps: []string{"view", "view"}, Window: time.Hour},
			{Steps: []string{"view", " "}, Window: time.Hour},
			{Steps: []string{"view", "signup"}, Window: 0},
		}
		refused := 0
		for _, def := range defs {
			if _, err := run([]events.Event{ev("x", "view", 0, "")}, def, nil); err != nil {
				refused++
			}
		}
		var err error
		if refused != len(defs) {
			err = fmt.Errorf("refused %d of %d invalid definitions", refused, len(defs))
		}
		add("invalid definitions refused", err, fmt.Sprintf("refused %d of %d", refused, len(defs)))
	}

	// Case 6: reports redact user ids and escape segment markup.
	{
		in := []events.Event{
			ev("secret-user-1", "view", 0, "<script>alert(1)</script>"),
			ev("secret-user-2", "view", 0, "free"),
			ev("secret-user-2", "purchase", 5, "free"),
		}
		r, err := run(in, funnel.Definition{Steps: []string{"view", "purchase"}, Window: time.Hour}, nil)
		detail := "markdown html json checked"
		if err == nil {
			md := report.Markdown(r)
			page := report.HTML(r)
			js, jsonErr := report.JSON(r)
			switch {
			case jsonErr != nil:
				err = jsonErr
			case strings.Contains(md+page+js, "secret-user"):
				err = fmt.Errorf("raw user id leaked into a report")
			case strings.Contains(page, "<script>alert"):
				err = fmt.Errorf("segment markup was not escaped in HTML")
			case !strings.Contains(page, "&lt;script&gt;"):
				err = fmt.Errorf("escaped segment value missing from HTML")
			}
		}
		add("redaction and HTML escaping", err, detail)
	}

	summary := Summary{Results: results, Total: len(results)}
	for _, r := range results {
		if r.Passed {
			summary.Passed++
		}
	}
	return summary
}
