// Package stats holds the small set of proportion statistics the funnel
// report needs. Every function is a plain ratio or a closed form interval
// over stored counts, so a reader can check any number by hand.
package stats

import (
	"math"
	"sort"
	"time"
)

// Rate returns k/n, or 0 when n is 0. Callers surface the denominator next
// to every rate so a 0 from no data never reads as a measured zero.
func Rate(k, n int) float64 {
	if n <= 0 {
		return 0
	}
	return float64(k) / float64(n)
}

// Wilson returns the Wilson score interval for a binomial proportion. It
// behaves far better than the normal approximation at small counts and at
// rates near 0 or 1, which is exactly where funnel steps live.
func Wilson(k, n int, z float64) (low, high float64) {
	if n <= 0 {
		return 0, 0
	}
	if z <= 0 {
		z = 1.96
	}
	p := float64(k) / float64(n)
	nf := float64(n)
	denom := 1 + z*z/nf
	centre := (p + z*z/(2*nf)) / denom
	margin := z * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf)) / denom
	low = math.Max(0, centre-margin)
	high = math.Min(1, centre+margin)
	return low, high
}

// TwoProportion runs the pooled two proportion z test and returns the z
// statistic with a two sided p value. It answers one narrow question: is
// the gap between two conversion rates larger than sampling noise alone
// would usually produce.
func TwoProportion(k1, n1, k2, n2 int) (z, p float64) {
	if n1 <= 0 || n2 <= 0 {
		return 0, 1
	}
	p1 := float64(k1) / float64(n1)
	p2 := float64(k2) / float64(n2)
	pooled := float64(k1+k2) / float64(n1+n2)
	se := math.Sqrt(pooled * (1 - pooled) * (1/float64(n1) + 1/float64(n2)))
	if se == 0 {
		return 0, 1
	}
	z = (p1 - p2) / se
	p = 2 * (1 - normalCDF(math.Abs(z)))
	return z, p
}

// ProportionVsBaseline tests an observed count against a baseline rate
// measured on its own sample. The baseline count is reconstructed from the
// rate and its sample size so the same pooled test applies.
func ProportionVsBaseline(k, n int, baselineRate float64, baselineN int) (z, p float64) {
	if baselineN <= 0 {
		return 0, 1
	}
	baselineK := int(math.Round(baselineRate * float64(baselineN)))
	return TwoProportion(k, n, baselineK, baselineN)
}

func normalCDF(x float64) float64 {
	return 0.5 * (1 + math.Erf(x/math.Sqrt2))
}

// PercentileDuration returns the nearest rank percentile of durations.
// Nearest rank keeps the answer equal to an observed journey time, which
// makes spot checks against raw events straightforward.
func PercentileDuration(values []time.Duration, pct float64) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]time.Duration(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	if pct <= 0 {
		return sorted[0]
	}
	if pct >= 100 {
		return sorted[len(sorted)-1]
	}
	rank := int(math.Ceil(pct / 100 * float64(len(sorted))))
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

// MeanDuration returns the arithmetic mean, or 0 for no values.
func MeanDuration(values []time.Duration) time.Duration {
	if len(values) == 0 {
		return 0
	}
	var total time.Duration
	for _, v := range values {
		total += v
	}
	return total / time.Duration(len(values))
}
