package report

import (
	"strings"
	"testing"

	"github.com/mekala27-45/funnelpath/internal/analyze"
)

func sampleReport() analyze.Report {
	return analyze.Report{
		Steps:       []string{"view", "purchase"},
		Window:      "24h0m0s",
		Started:     10,
		Converted:   4,
		OverallRate: 0.4,
		StepStats: []analyze.StepStat{
			{Step: "view", Users: 10, FromStart: 1, FromPrev: 1, WilsonLow: 1, WilsonHigh: 1},
			{Step: "purchase", Users: 4, FromStart: 0.4, FromPrev: 0.4, DropOffFromPrev: 0.6,
				WilsonLow: 0.17, WilsonHigh: 0.69, DroppedExamples: []string{"user_ab12cd34"}},
		},
		Segments: []analyze.SegmentStat{
			{Segment: "<b>pro</b>", Started: 5, Converted: 4, Rate: 0.8, RestRate: 0, P: 0.01, Significant: true},
		},
		Timing:    analyze.Timing{Converters: 4, MeanSeconds: 600, P50Seconds: 500, P90Seconds: 900, P95Seconds: 950},
		Anomalies: []analyze.Anomaly{{Step: "purchase", CurrentRate: 0.4, BaselineRate: 0.8, Delta: -0.4, P: 0.001, Flagged: true, Reason: "material move with statistical support"}},
	}
}

func TestMarkdownContents(t *testing.T) {
	md := Markdown(sampleReport())
	for _, want := range []string{"# Funnel report", "| purchase | 4 |", "40.0%", "user_ab12cd34", "Baseline comparison"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q", want)
		}
	}
}

func TestHTMLEscapesAndHasNoScripts(t *testing.T) {
	page := HTML(sampleReport())
	if strings.Contains(page, "<b>pro</b>") {
		t.Fatal("segment markup not escaped")
	}
	if !strings.Contains(page, "&lt;b&gt;pro&lt;/b&gt;") {
		t.Fatal("escaped segment missing")
	}
	if strings.Contains(strings.ToLower(page), "<script") {
		t.Fatal("HTML report must not carry scripts")
	}
}

func TestJSONAndRenderDispatch(t *testing.T) {
	js, err := JSON(sampleReport())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(js, `"overall_rate": 0.4`) {
		t.Fatalf("json missing overall rate:\n%s", js)
	}
	for _, format := range []string{"markdown", "md", "html", "json", ""} {
		if _, err := Render(sampleReport(), format); err != nil {
			t.Errorf("format %q refused: %v", format, err)
		}
	}
	if _, err := Render(sampleReport(), "pdf"); err == nil {
		t.Fatal("pdf format should be refused")
	}
}
