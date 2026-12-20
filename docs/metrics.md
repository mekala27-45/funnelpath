# Metrics

Every number in the report is a plain ratio of reconstructed journeys or
a closed form statistic over those counts. This page gives the formulas
and one hand worked example.

## Rates

- From start: users reaching the step divided by users reaching step one.
- From previous: users reaching the step divided by users reaching the
  step before it.
- Drop off: one minus from previous.
- Overall: full converters divided by users reaching step one.

## Wilson interval

The interval for a step conversion rate k of n uses the Wilson score
interval at z = 1.96. Wilson behaves well at small counts and at rates
near 0 or 1, where the normal approximation can produce intervals outside
the 0 to 1 range.

Worked example: 8 of 10 users convert. The rate is 0.80 and the Wilson
interval is about 0.490 to 0.943. The width is the honest part of the
report: ten users cannot pin a rate down tighter than that.

## Segment significance

Each segment overall conversion is compared with everyone else using a
pooled two proportion z test, two sided. A flag needs p under alpha
(default 0.05), at least 30 users in the segment, and at least 30 in the
comparison group. Withheld flags carry the reason in the report.

## Time to convert

For full converters, duration is last step time minus first step time.
Percentiles use nearest rank, so the median is an observed journey
duration. The mean is reported beside the median because the gap between
them shows the long tail.

## Baseline anomaly

Each transition rate is tested against its baseline rate and baseline
sample size with the same pooled test. A flag needs both:

- an absolute move of at least 5 points, and
- p under alpha.

A baseline measured on few users therefore needs a larger move to flag,
which is the behaviour an on call rotation wants at 3 AM.
