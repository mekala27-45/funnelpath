# funnelpath

Funnel drop off analyser in Go. It takes a product event export, rebuilds
each user journey through an ordered funnel inside a conversion window,
and reports where users drop, how segments compare, how long conversion
takes, and which step moved against a baseline period.

Live demo: https://mekala27-45.github.io/funnelpath/

## Inspect the conversion window

[Compare purchases at six hours](https://mekala27-45.github.io/funnelpath/#all/6/purchase). The journey map separates people who reached the selected step in time, people who reached it later within 72 hours, and those who did not reach it within 72 hours. Move the slider to see each synthetic person's event times relative to the first view. Fixture numbers stay stable across segment filters.

Run `node --test web-tests/cohort.test.mjs` with Node 22.13+ to check all 168 combinations of segment, time window and step.

## Why this exists

Funnel numbers in dashboards hide the decisions that produced them. Did a
user who re-entered count once or twice. Did a step fired after the window
still count. Is a segment gap real or noise. funnelpath makes those rules
explicit, tests them against labeled cases, and refuses definitions that
cannot mean anything, such as a one step funnel or a repeated step name.

## Quick start

```sh
go run ./cmd/funnelpath demo
go run ./cmd/funnelpath eval
go run ./cmd/funnelpath analyze \
  -events examples/events.csv \
  -steps view,signup,activate,purchase \
  -window 72h \
  -baseline examples/baseline.json \
  -format markdown
```

Report formats are `markdown`, `html`, and `json`. The HTML report is a
standalone page with escaped values and no scripts.

## Input format

CSV with a header row. Required columns are `user_id`, `event`, and
`timestamp`. An optional `segment` column carries the split dimension,
for example plan or channel. Extra columns are ignored.

JSON as an array of objects with the same field names. Timestamps may be
RFC 3339 strings or unix seconds in either format.

Ingestion is strict. A malformed row fails the load with the line named,
because a funnel built on silently dropped rows is worse than no funnel.
Exact duplicate rows are removed and counted in the load statistics.

## Journey rules

- Events sort by time per user, so out of order arrival in the export
  does not change the result.
- Every occurrence of the first step is a candidate anchor. A user who
  enters, stalls, and re-enters gets credit for the attempt that reached
  furthest. Ties keep the earliest anchor.
- From an anchor, each next step matches its first occurrence at or after
  the previous matched step and inside the window, measured from the
  anchor. Repeat firings of a matched step are ignored.
- Steps fired before the anchor or after the window never count.
- One journey per user. Segment comes from the anchor event.

## What the report contains

- Per step users, conversion from start, conversion from the previous
  step, drop off, and a Wilson score interval at 95 percent for the
  step conversion rate.
- Redacted sample ids of users who dropped before each step, stable
  inside one report, so sample journeys can be pulled without printing
  raw identifiers.
- Segment comparison of overall conversion against everyone else, with a
  pooled two proportion z test. A significance flag needs a p value under
  alpha and a minimum segment size, and the report says when a flag was
  withheld and why.
- Time to convert for full converters: mean, median, p90, and p95 using
  nearest rank percentiles, so every value is an observed journey time.
- Baseline comparison per transition. A flag needs a material move of at
  least 5 points and statistical support against the baseline sample
  size. Immaterial moves and noisy moves stay quiet with the reason
  stated.

## Project layout

- `cmd/funnelpath` command line: demo, eval, analyze.
- `internal/events` CSV and JSON ingestion, validation, deduplication.
- `internal/funnel` definition validation and journey reconstruction.
- `internal/stats` Wilson intervals, proportion tests, percentiles.
- `internal/analyze` report assembly: steps, segments, timing, anomalies.
- `internal/report` Markdown, HTML, and JSON rendering from one payload.
- `internal/eval` labeled cases with hand computed expectations.
- `docs/index.html` interactive demo with local JavaScript, CSS and synthetic data.

Design notes live in `docs/architecture.md`, formulas in
`docs/metrics.md`, and evaluation detail in `docs/evaluation.md`.

## Limits

- One segment dimension per run. Cross segment interactions need a second
  run or a combined segment value in the export.
- The window is measured from the first step, not between steps. A
  per step window is on the roadmap.
- Significance tests assume independent users. Shared accounts or bots in
  the export will overstate confidence.
- Baseline comparison is a flag for investigation, not a cause. Season,
  mix shift, and instrumentation changes all move transition rates.
- Journey reconstruction keeps the best attempt per user. First touch
  attribution questions need a different anchor rule.

## Roadmap

- Per step conversion windows.
- Cohort split by first step week.
- Multiple segment dimensions in one run.
- Funnel comparison between two periods with per step deltas.
- Streaming ingestion for exports too large to hold in memory.

## License

MIT. See `LICENSE`.
