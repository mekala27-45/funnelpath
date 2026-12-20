# Architecture

funnelpath is a small pipeline with strict boundaries. Each stage either
produces a value the next stage can trust or refuses with the reason
named.

## Pipeline

1. Ingestion (`internal/events`) parses CSV or JSON, validates every row,
   removes exact duplicates, and sorts by time. Load statistics travel
   with the result so the report can state what was removed.
2. Definition validation (`internal/funnel`) refuses funnels with fewer
   than two steps, empty or repeated step names, and windows that are
   non positive or longer than 90 days. The 90 day cap catches unit
   mistakes, such as seconds passed where hours were meant.
3. Journey reconstruction (`internal/funnel`) groups events by user and
   applies the anchor rules documented in the README. It never mutates
   its input, so concurrent analyses over one export are safe.
4. Analysis (`internal/analyze`) aggregates journeys into step rates,
   segment comparisons, timing percentiles, and baseline anomalies.
   Statistical guards live here: minimum segment size, materiality
   threshold, and alpha.
5. Rendering (`internal/report`) turns one report payload into Markdown,
   HTML, or JSON. HTML escapes every interpolated string and carries no
   scripts.

## Decisions worth knowing

Best attempt per user. Counting every entry would inflate the top of the
funnel with the same person. Counting only the first entry would punish
products where re-entry is the normal path, such as a weekly digest
bringing users back. Best attempt with earliest tie break is the middle
rule, and it is stated wherever numbers appear.

Window from the anchor. A single window from the first step matches how
most product questions are asked: did this user convert within three days
of starting. Per step windows answer a different question and are on the
roadmap rather than half supported.

Refusal over repair. A malformed row, an unknown first step, or an
invalid definition stops the run. Silent repair produces numbers nobody
can reproduce from the export.

Redaction by default. Reports carry stable pseudonyms for dropped user
samples and no raw ids anywhere, including JSON. Segment values are
treated as untrusted text in HTML.

## Concurrency

Analysis is read only over its input. The test suite runs eight analyses
over one shared export under the race detector to keep that property
honest.
