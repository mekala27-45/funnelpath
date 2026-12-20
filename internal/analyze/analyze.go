// Package analyze turns reconstructed journeys into the funnel report:
// per step conversion and drop off with Wilson intervals, segment
// comparison with significance flags, time to convert percentiles, and
// drop off anomaly flags against a baseline period.
package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"time"

	"github.com/mekala27-45/funnelpath/internal/events"
	"github.com/mekala27-45/funnelpath/internal/funnel"
	"github.com/mekala27-45/funnelpath/internal/stats"
)

// BaselineRate is one transition rate from a reference period, with the
// sample size it was measured on. The sample size matters: a baseline
// from 40 users should not flag the same move as one from 40,000.
type BaselineRate struct {
	Rate float64 `json:"rate"`
	N    int     `json:"n"`
}

// Baseline maps a step name to the baseline rate of converting into that
// step from the previous one.
type Baseline struct {
	Transitions map[string]BaselineRate `json:"transitions"`
}

// Options tunes the statistical guards. Zero values fall back to the
// defaults noted per field.
type Options struct {
	// Alpha is the significance level for segment and anomaly tests.
	// Default 0.05.
	Alpha float64
	// MinSegmentUsers is the smallest segment size that can earn a
	// significance flag. Default 30.
	MinSegmentUsers int
	// AnomalyDelta is the smallest absolute rate move worth flagging,
	// so a statistically real but trivial 0.2 point move stays quiet.
	// Default 0.05.
	AnomalyDelta float64
	// ExampleLimit caps redacted dropped user examples per step.
	// Default 3.
	ExampleLimit int
}

func (o Options) withDefaults() Options {
	if o.Alpha <= 0 || o.Alpha >= 1 {
		o.Alpha = 0.05
	}
	if o.MinSegmentUsers <= 0 {
		o.MinSegmentUsers = 30
	}
	if o.AnomalyDelta <= 0 {
		o.AnomalyDelta = 0.05
	}
	if o.ExampleLimit <= 0 {
		o.ExampleLimit = 3
	}
	return o
}

// StepStat is one funnel step. FromPrev is the conversion into this step
// from the previous step and carries the Wilson interval. DroppedExamples
// holds redacted ids of users who reached the previous step but not this
// one, enough to pull sample journeys without printing raw identifiers.
type StepStat struct {
	Step            string   `json:"step"`
	Users           int      `json:"users"`
	FromStart       float64  `json:"from_start"`
	FromPrev        float64  `json:"from_prev"`
	DropOffFromPrev float64  `json:"drop_off_from_prev"`
	WilsonLow       float64  `json:"wilson_low"`
	WilsonHigh      float64  `json:"wilson_high"`
	DroppedExamples []string `json:"dropped_examples,omitempty"`
}

// SegmentStat compares one segment overall conversion against everyone
// else. Significant requires both a p value under alpha and the minimum
// segment size; Note explains a withheld flag.
type SegmentStat struct {
	Segment     string  `json:"segment"`
	Started     int     `json:"started"`
	Converted   int     `json:"converted"`
	Rate        float64 `json:"rate"`
	RestRate    float64 `json:"rest_rate"`
	Z           float64 `json:"z"`
	P           float64 `json:"p"`
	Significant bool    `json:"significant"`
	Note        string  `json:"note,omitempty"`
}

// Timing summarises time to convert for full converters, in seconds.
type Timing struct {
	Converters  int     `json:"converters"`
	MeanSeconds float64 `json:"mean_seconds"`
	P50Seconds  float64 `json:"p50_seconds"`
	P90Seconds  float64 `json:"p90_seconds"`
	P95Seconds  float64 `json:"p95_seconds"`
}

// Anomaly is one transition compared with its baseline. Flagged requires
// a material move and statistical support; Reason states which guard
// decided either way.
type Anomaly struct {
	Step         string  `json:"step"`
	CurrentRate  float64 `json:"current_rate"`
	BaselineRate float64 `json:"baseline_rate"`
	Delta        float64 `json:"delta"`
	Z            float64 `json:"z"`
	P            float64 `json:"p"`
	Flagged      bool    `json:"flagged"`
	Reason       string  `json:"reason"`
}

// Report is the full analysis result. It contains no raw user ids.
type Report struct {
	Steps       []string         `json:"steps"`
	Window      string           `json:"window"`
	Started     int              `json:"started"`
	Converted   int              `json:"converted"`
	OverallRate float64          `json:"overall_rate"`
	StepStats   []StepStat       `json:"step_stats"`
	Segments    []SegmentStat    `json:"segments,omitempty"`
	Timing      Timing           `json:"timing"`
	Anomalies   []Anomaly        `json:"anomalies,omitempty"`
	Load        events.LoadStats `json:"load"`
	Note        string           `json:"note"`
}

// Redact maps a user id to a stable short pseudonym for reports. The same
// id always maps to the same label inside one report, so sample journeys
// can be followed across steps without exposing the raw identifier.
func Redact(userID string) string {
	sum := sha256.Sum256([]byte(userID))
	return "user_" + hex.EncodeToString(sum[:])[:8]
}

// Analyze runs the full pipeline. It refuses invalid definitions and
// empty input rather than returning a hollow report.
func Analyze(in []events.Event, load events.LoadStats, def funnel.Definition, baseline *Baseline, opts Options) (Report, error) {
	if err := def.Validate(); err != nil {
		return Report{}, err
	}
	if len(in) == 0 {
		return Report{}, fmt.Errorf("no events to analyse")
	}
	def = def.Normalised()
	opts = opts.withDefaults()
	journeys, err := funnel.Reconstruct(in, def)
	if err != nil {
		return Report{}, err
	}
	if len(journeys) == 0 {
		return Report{}, fmt.Errorf("no user fired the first step %q; check the step name against the export", def.Steps[0])
	}
	total := len(def.Steps)
	started := len(journeys)
	converted := 0
	for _, j := range journeys {
		if j.Converted(total) {
			converted++
		}
	}

	stepStats := make([]StepStat, total)
	for i, step := range def.Steps {
		users := 0
		var dropped []string
		for _, j := range journeys {
			if j.Reached > i {
				users++
			}
			if i > 0 && j.Reached == i && len(dropped) < opts.ExampleLimit {
				dropped = append(dropped, Redact(j.UserID))
			}
		}
		stat := StepStat{
			Step:            step,
			Users:           users,
			FromStart:       stats.Rate(users, started),
			DroppedExamples: dropped,
		}
		if i == 0 {
			stat.FromPrev = 1
			stat.WilsonLow, stat.WilsonHigh = 1, 1
		} else {
			prev := stepStats[i-1].Users
			stat.FromPrev = stats.Rate(users, prev)
			stat.DropOffFromPrev = 1 - stat.FromPrev
			stat.WilsonLow, stat.WilsonHigh = stats.Wilson(users, prev, 1.96)
		}
		stepStats[i] = stat
	}

	segments := segmentStats(journeys, total, opts)
	timing := timingStats(journeys, total)
	anomalies := anomalyStats(stepStats, baseline, opts)

	return Report{
		Steps:       def.Steps,
		Window:      def.Window.String(),
		Started:     started,
		Converted:   converted,
		OverallRate: stats.Rate(converted, started),
		StepStats:   stepStats,
		Segments:    segments,
		Timing:      timing,
		Anomalies:   anomalies,
		Load:        load,
		Note: "Rates are plain ratios of reconstructed journeys. " +
			"Intervals are Wilson score intervals at 95 percent. " +
			"User ids appear only as redacted labels.",
	}, nil
}

func segmentStats(journeys []funnel.Journey, total int, opts Options) []SegmentStat {
	type agg struct{ started, converted int }
	bySegment := make(map[string]*agg)
	totalConverted := 0
	for _, j := range journeys {
		a := bySegment[j.Segment]
		if a == nil {
			a = &agg{}
			bySegment[j.Segment] = a
		}
		a.started++
		if j.Converted(total) {
			a.converted++
			totalConverted++
		}
	}
	if len(bySegment) < 2 {
		return nil
	}
	names := make([]string, 0, len(bySegment))
	for name := range bySegment {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]SegmentStat, 0, len(names))
	for _, name := range names {
		a := bySegment[name]
		restStarted := len(journeys) - a.started
		restConverted := totalConverted - a.converted
		z, p := stats.TwoProportion(a.converted, a.started, restConverted, restStarted)
		stat := SegmentStat{
			Segment:   name,
			Started:   a.started,
			Converted: a.converted,
			Rate:      stats.Rate(a.converted, a.started),
			RestRate:  stats.Rate(restConverted, restStarted),
			Z:         z,
			P:         p,
		}
		switch {
		case a.started < opts.MinSegmentUsers:
			stat.Note = fmt.Sprintf("below minimum segment size %d, flag withheld", opts.MinSegmentUsers)
		case restStarted < opts.MinSegmentUsers:
			stat.Note = "comparison group below minimum size, flag withheld"
		case p < opts.Alpha:
			stat.Significant = true
		default:
			stat.Note = "gap is within sampling noise at the chosen alpha"
		}
		out = append(out, stat)
	}
	return out
}

func timingStats(journeys []funnel.Journey, total int) Timing {
	var durations []time.Duration
	for _, j := range journeys {
		if d, ok := j.TimeToConvert(total); ok {
			durations = append(durations, d)
		}
	}
	if len(durations) == 0 {
		return Timing{}
	}
	return Timing{
		Converters:  len(durations),
		MeanSeconds: stats.MeanDuration(durations).Seconds(),
		P50Seconds:  stats.PercentileDuration(durations, 50).Seconds(),
		P90Seconds:  stats.PercentileDuration(durations, 90).Seconds(),
		P95Seconds:  stats.PercentileDuration(durations, 95).Seconds(),
	}
}

func anomalyStats(stepStats []StepStat, baseline *Baseline, opts Options) []Anomaly {
	if baseline == nil || len(baseline.Transitions) == 0 {
		return nil
	}
	var out []Anomaly
	for i := 1; i < len(stepStats); i++ {
		base, ok := baseline.Transitions[stepStats[i].Step]
		if !ok {
			continue
		}
		prevUsers := stepStats[i-1].Users
		z, p := stats.ProportionVsBaseline(stepStats[i].Users, prevUsers, base.Rate, base.N)
		delta := stepStats[i].FromPrev - base.Rate
		anomaly := Anomaly{
			Step:         stepStats[i].Step,
			CurrentRate:  stepStats[i].FromPrev,
			BaselineRate: base.Rate,
			Delta:        delta,
			Z:            z,
			P:            p,
		}
		switch {
		case base.N <= 0:
			anomaly.Reason = "baseline has no sample size, flag withheld"
		case abs(delta) < opts.AnomalyDelta:
			anomaly.Reason = "move is below the materiality threshold"
		case p >= opts.Alpha:
			anomaly.Reason = "move is material but within sampling noise"
		default:
			anomaly.Flagged = true
			anomaly.Reason = "material move with statistical support"
		}
		out = append(out, anomaly)
	}
	return out
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
