package stats

import (
	"math"
	"testing"
	"time"
)

func TestWilsonKnownValues(t *testing.T) {
	// Hand checked Wilson interval for 8 of 10 at z 1.96.
	low, high := Wilson(8, 10, 1.96)
	if math.Abs(low-0.4902) > 0.001 || math.Abs(high-0.9433) > 0.001 {
		t.Fatalf("Wilson(8,10) = %.4f to %.4f, want about 0.4902 to 0.9433", low, high)
	}
	low, high = Wilson(0, 10, 1.96)
	if low != 0 || high <= 0 || high > 0.35 {
		t.Fatalf("Wilson(0,10) = %.4f to %.4f, want 0 to under 0.35", low, high)
	}
	if low, high := Wilson(5, 0, 1.96); low != 0 || high != 0 {
		t.Fatalf("Wilson with no data = %.4f %.4f, want zeros", low, high)
	}
}

func TestTwoProportion(t *testing.T) {
	_, p := TwoProportion(80, 100, 40, 100)
	if p > 0.001 {
		t.Fatalf("p %.6f, want under 0.001 for 0.80 vs 0.40 on 100 each", p)
	}
	_, p = TwoProportion(51, 100, 49, 100)
	if p < 0.5 {
		t.Fatalf("p %.4f, want large for a 2 point gap on 100 each", p)
	}
	if z, p := TwoProportion(0, 0, 1, 10); z != 0 || p != 1 {
		t.Fatalf("empty group z %.2f p %.2f, want 0 and 1", z, p)
	}
}

func TestPercentileNearestRank(t *testing.T) {
	values := []time.Duration{
		10 * time.Second, 20 * time.Second, 30 * time.Second,
		40 * time.Second, 100 * time.Second,
	}
	if got := PercentileDuration(values, 50); got != 30*time.Second {
		t.Fatalf("p50 %s, want 30s", got)
	}
	if got := PercentileDuration(values, 90); got != 100*time.Second {
		t.Fatalf("p90 %s, want 100s", got)
	}
	if got := PercentileDuration(nil, 50); got != 0 {
		t.Fatalf("empty p50 %s, want 0", got)
	}
	// Input order must survive.
	if values[0] != 10*time.Second {
		t.Fatal("percentile mutated its input")
	}
}

func TestRateAndMean(t *testing.T) {
	if Rate(1, 4) != 0.25 || Rate(1, 0) != 0 {
		t.Fatal("rate mismatch")
	}
	mean := MeanDuration([]time.Duration{time.Minute, 3 * time.Minute})
	if mean != 2*time.Minute {
		t.Fatalf("mean %s, want 2m", mean)
	}
}
