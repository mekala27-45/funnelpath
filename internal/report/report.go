// Package report renders an analysis as Markdown, HTML, or JSON from one
// payload. HTML output escapes every interpolated string and ships no
// scripts, so a segment value from an export cannot break out of the page.
package report

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"

	"github.com/mekala27-45/funnelpath/internal/analyze"
)

// Render picks a format by name: markdown, html, or json.
func Render(r analyze.Report, format string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "markdown", "md", "":
		return Markdown(r), nil
	case "html":
		return HTML(r), nil
	case "json":
		return JSON(r)
	default:
		return "", fmt.Errorf("unsupported report format %q, want markdown, html, or json", format)
	}
}

// JSON renders the report payload exactly as analysed.
func JSON(r analyze.Report) (string, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", fmt.Errorf("render json report: %w", err)
	}
	return string(data) + "\n", nil
}

func pct(v float64) string {
	return fmt.Sprintf("%.1f%%", v*100)
}

// Markdown renders a report that reads well in a pull request, an issue,
// or a plain text file.
func Markdown(r analyze.Report) string {
	var b strings.Builder
	b.WriteString("# Funnel report\n\n")
	fmt.Fprintf(&b, "Steps: %s. Window: %s. Started: %d. Converted: %d. Overall conversion: %s.\n\n",
		strings.Join(r.Steps, " -> "), r.Window, r.Started, r.Converted, pct(r.OverallRate))
	b.WriteString("## Steps\n\n")
	b.WriteString("| Step | Users | From start | From previous | Drop off | 95% interval |\n")
	b.WriteString("| --- | ---: | ---: | ---: | ---: | --- |\n")
	for _, s := range r.StepStats {
		fmt.Fprintf(&b, "| %s | %d | %s | %s | %s | %s to %s |\n",
			s.Step, s.Users, pct(s.FromStart), pct(s.FromPrev), pct(s.DropOffFromPrev),
			pct(s.WilsonLow), pct(s.WilsonHigh))
	}
	for _, s := range r.StepStats {
		if len(s.DroppedExamples) > 0 {
			fmt.Fprintf(&b, "\nSample dropped before %s: %s.\n", s.Step, strings.Join(s.DroppedExamples, ", "))
		}
	}
	if len(r.Segments) > 0 {
		b.WriteString("\n## Segments\n\n")
		b.WriteString("| Segment | Started | Converted | Rate | Rest rate | p | Significant |\n")
		b.WriteString("| --- | ---: | ---: | ---: | ---: | ---: | --- |\n")
		for _, s := range r.Segments {
			fmt.Fprintf(&b, "| %s | %d | %d | %s | %s | %.4f | %t |\n",
				s.Segment, s.Started, s.Converted, pct(s.Rate), pct(s.RestRate), s.P, s.Significant)
			if s.Note != "" {
				fmt.Fprintf(&b, "\nNote for %s: %s.\n", s.Segment, s.Note)
			}
		}
	}
	b.WriteString("\n## Time to convert\n\n")
	if r.Timing.Converters == 0 {
		b.WriteString("No full converters in the window.\n")
	} else {
		fmt.Fprintf(&b, "Converters: %d. Mean: %.0fs. Median: %.0fs. p90: %.0fs. p95: %.0fs.\n",
			r.Timing.Converters, r.Timing.MeanSeconds, r.Timing.P50Seconds,
			r.Timing.P90Seconds, r.Timing.P95Seconds)
	}
	if len(r.Anomalies) > 0 {
		b.WriteString("\n## Baseline comparison\n\n")
		b.WriteString("| Into step | Current | Baseline | Delta | p | Flagged |\n")
		b.WriteString("| --- | ---: | ---: | ---: | ---: | --- |\n")
		for _, a := range r.Anomalies {
			fmt.Fprintf(&b, "| %s | %s | %s | %+.1f pts | %.4f | %t |\n",
				a.Step, pct(a.CurrentRate), pct(a.BaselineRate), a.Delta*100, a.P, a.Flagged)
			fmt.Fprintf(&b, "\n%s: %s.\n", a.Step, a.Reason)
		}
	}
	fmt.Fprintf(&b, "\n%s\n", r.Note)
	return b.String()
}

// HTML renders a standalone page with inline styling only.
func HTML(r analyze.Report) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<title>Funnel report</title>\n")
	b.WriteString("<style>body{font-family:system-ui,sans-serif;margin:2rem;color:#1a1a1a}" +
		"table{border-collapse:collapse;margin:1rem 0}th,td{border:1px solid #ccc;padding:0.4rem 0.7rem;text-align:left}" +
		".flag{color:#b00020;font-weight:600}</style>\n</head>\n<body>\n")
	b.WriteString("<h1>Funnel report</h1>\n")
	fmt.Fprintf(&b, "<p>Steps: %s. Window: %s. Started: %d. Converted: %d. Overall conversion: %s.</p>\n",
		html.EscapeString(strings.Join(r.Steps, " -> ")), html.EscapeString(r.Window),
		r.Started, r.Converted, pct(r.OverallRate))
	b.WriteString("<h2>Steps</h2>\n<table>\n<tr><th>Step</th><th>Users</th><th>From start</th>" +
		"<th>From previous</th><th>Drop off</th><th>95% interval</th></tr>\n")
	for _, s := range r.StepStats {
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s to %s</td></tr>\n",
			html.EscapeString(s.Step), s.Users, pct(s.FromStart), pct(s.FromPrev),
			pct(s.DropOffFromPrev), pct(s.WilsonLow), pct(s.WilsonHigh))
	}
	b.WriteString("</table>\n")
	for _, s := range r.StepStats {
		if len(s.DroppedExamples) > 0 {
			fmt.Fprintf(&b, "<p>Sample dropped before %s: %s.</p>\n",
				html.EscapeString(s.Step), html.EscapeString(strings.Join(s.DroppedExamples, ", ")))
		}
	}
	if len(r.Segments) > 0 {
		b.WriteString("<h2>Segments</h2>\n<table>\n<tr><th>Segment</th><th>Started</th><th>Converted</th>" +
			"<th>Rate</th><th>Rest rate</th><th>p</th><th>Significant</th></tr>\n")
		for _, s := range r.Segments {
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%d</td><td>%d</td><td>%s</td><td>%s</td><td>%.4f</td><td>%t</td></tr>\n",
				html.EscapeString(s.Segment), s.Started, s.Converted, pct(s.Rate),
				pct(s.RestRate), s.P, s.Significant)
		}
		b.WriteString("</table>\n")
		for _, s := range r.Segments {
			if s.Note != "" {
				fmt.Fprintf(&b, "<p>Note for %s: %s.</p>\n", html.EscapeString(s.Segment), html.EscapeString(s.Note))
			}
		}
	}
	b.WriteString("<h2>Time to convert</h2>\n")
	if r.Timing.Converters == 0 {
		b.WriteString("<p>No full converters in the window.</p>\n")
	} else {
		fmt.Fprintf(&b, "<p>Converters: %d. Mean: %.0fs. Median: %.0fs. p90: %.0fs. p95: %.0fs.</p>\n",
			r.Timing.Converters, r.Timing.MeanSeconds, r.Timing.P50Seconds,
			r.Timing.P90Seconds, r.Timing.P95Seconds)
	}
	if len(r.Anomalies) > 0 {
		b.WriteString("<h2>Baseline comparison</h2>\n<table>\n<tr><th>Into step</th><th>Current</th>" +
			"<th>Baseline</th><th>Delta</th><th>p</th><th>Flagged</th></tr>\n")
		for _, a := range r.Anomalies {
			class := ""
			if a.Flagged {
				class = " class=\"flag\""
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%+.1f pts</td><td>%.4f</td><td%s>%t</td></tr>\n",
				html.EscapeString(a.Step), pct(a.CurrentRate), pct(a.BaselineRate),
				a.Delta*100, a.P, class, a.Flagged)
		}
		b.WriteString("</table>\n")
		for _, a := range r.Anomalies {
			fmt.Fprintf(&b, "<p>%s: %s.</p>\n", html.EscapeString(a.Step), html.EscapeString(a.Reason))
		}
	}
	fmt.Fprintf(&b, "<p>%s</p>\n</body>\n</html>\n", html.EscapeString(r.Note))
	return b.String()
}
