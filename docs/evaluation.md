# Evaluation

`go run ./cmd/funnelpath eval` runs six labeled cases through the same
pipeline as the analyze command. Expectations are hand computed from the
case construction, so a failure names the exact value that moved.

## Cases

1. Exact rates on a plain funnel. 10 users start, 8 reach signup, 5 reach
   purchase. Step rates 0.800 and 0.625, overall 0.500, median time to
   convert 2400 seconds.
2. Duplicates, out of order rows, repeat entry, window expiry. One user
   converts on a second entry, one fires the last step outside the
   window, one arrives shuffled with a duplicate row. Started 3,
   converted 2.
3. Segment significance and the small segment guard. Pro converts 80 of
   100 against free at 40 of 100 and earns a flag. A trial segment of 5
   users at 100 percent earns no flag and carries the reason.
4. Baseline anomaly flags. Signup holds at baseline and stays quiet.
   Purchase falls from a 0.80 baseline on 200 users to 0.50 on 100 and
   flags.
5. Invalid definitions refused. One step, repeated step, empty step, and
   zero window are all refused, 4 of 4.
6. Redaction and HTML escaping. Raw user ids appear in no format, and a
   segment value carrying markup is escaped in HTML.

## What this does and does not prove

The cases validate reconstruction rules, arithmetic, guards, and output
safety. They are labeled by construction, so they say nothing about
whether a given real export has clean instrumentation. That check stays
with the analyst: load statistics, started counts, and the unknown
segment share are the first places to look.
