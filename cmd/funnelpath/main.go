// Command funnelpath analyses ordered event funnels from CSV or JSON
// exports. Subcommands: demo, eval, and analyze.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mekala27-45/funnelpath/internal/analyze"
	"github.com/mekala27-45/funnelpath/internal/eval"
	"github.com/mekala27-45/funnelpath/internal/events"
	"github.com/mekala27-45/funnelpath/internal/funnel"
	"github.com/mekala27-45/funnelpath/internal/report"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "demo":
		err = demo()
	case "eval":
		err = runEval()
	case "analyze":
		err = analyzeCmd(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println("usage: funnelpath <demo|eval|analyze>")
	fmt.Println("  demo     run the built in sample funnel")
	fmt.Println("  eval     run labeled evaluation cases")
	fmt.Println("  analyze  analyse an event export")
	fmt.Println("           -events file.csv|file.json -steps view,signup,purchase -window 72h")
	fmt.Println("           [-baseline baseline.json] [-format markdown|html|json]")
}

func runEval() error {
	summary := eval.Run()
	for _, r := range summary.Results {
		status := "PASS"
		if !r.Passed {
			status = "FAIL"
		}
		fmt.Printf("%s %s (%s)\n", status, r.Name, r.Detail)
	}
	fmt.Printf("evaluation: %d of %d cases passed\n", summary.Passed, summary.Total)
	if summary.Passed != summary.Total {
		return fmt.Errorf("evaluation failed")
	}
	return nil
}

// demo builds a deterministic sample: 240 users across free and pro plans
// moving through view, signup, activate, purchase. The activate step has
// slipped against its baseline, so the report flags it.
func demo() error {
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	var in []events.Event
	add := func(user, name string, minutes int, segment string) {
		in = append(in, events.Event{
			UserID:  user,
			Name:    name,
			Time:    base.Add(time.Duration(minutes) * time.Minute),
			Segment: segment,
		})
	}
	for i := 0; i < 240; i++ {
		segment := "free"
		if i%3 == 0 {
			segment = "pro"
		}
		user := fmt.Sprintf("demo-user-%03d", i)
		add(user, "view", i%60, segment)
		signupAt := 30 + i%90
		if segment == "pro" || i%10 < 7 {
			add(user, "signup", signupAt, segment)
		} else {
			continue
		}
		activateAt := signupAt + 60 + i%180
		activates := (segment == "pro" && i%10 < 8) || (segment == "free" && i%10 < 4)
		if activates {
			add(user, "activate", activateAt, segment)
		} else {
			continue
		}
		if (i/10)%10 < 6 {
			add(user, "purchase", activateAt+120+i%240, segment)
		}
	}
	// A few duplicate and out of order rows, as real exports carry.
	in = append(in, in[0], in[5])
	def := funnel.Definition{
		Steps:  []string{"view", "signup", "activate", "purchase"},
		Window: 72 * time.Hour,
	}
	baseline := &analyze.Baseline{Transitions: map[string]analyze.BaselineRate{
		"signup":   {Rate: 0.82, N: 900},
		"activate": {Rate: 0.78, N: 900},
		"purchase": {Rate: 0.62, N: 900},
	}}
	r, err := analyze.Analyze(in, events.LoadStats{RowsRead: len(in)}, def, baseline, analyze.Options{})
	if err != nil {
		return err
	}
	fmt.Print(report.Markdown(r))
	return nil
}

func analyzeCmd(args []string) error {
	flags := flag.NewFlagSet("analyze", flag.ContinueOnError)
	eventsPath := flags.String("events", "", "path to a CSV or JSON event export")
	stepsFlag := flags.String("steps", "", "comma separated funnel steps in order")
	windowFlag := flags.String("window", "72h", "conversion window, for example 24h or 168h")
	baselinePath := flags.String("baseline", "", "optional baseline JSON file")
	format := flags.String("format", "markdown", "report format: markdown, html, or json")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *eventsPath == "" || *stepsFlag == "" {
		return fmt.Errorf("-events and -steps are required")
	}
	window, err := time.ParseDuration(*windowFlag)
	if err != nil {
		return fmt.Errorf("parse -window: %w", err)
	}
	file, err := os.Open(*eventsPath)
	if err != nil {
		return err
	}
	defer file.Close()
	formatHint := strings.TrimPrefix(strings.ToLower(filepath.Ext(*eventsPath)), ".")
	loaded, loadStats, err := events.Load(file, formatHint)
	if err != nil {
		return err
	}
	var baseline *analyze.Baseline
	if *baselinePath != "" {
		data, err := os.ReadFile(*baselinePath)
		if err != nil {
			return err
		}
		var parsed analyze.Baseline
		if err := json.Unmarshal(data, &parsed); err != nil {
			return fmt.Errorf("parse baseline: %w", err)
		}
		baseline = &parsed
	}
	def := funnel.Definition{
		Steps:  strings.Split(*stepsFlag, ","),
		Window: window,
	}
	r, err := analyze.Analyze(loaded, loadStats, def, baseline, analyze.Options{})
	if err != nil {
		return err
	}
	out, err := report.Render(r, *format)
	if err != nil {
		return err
	}
	fmt.Print(out)
	return nil
}
