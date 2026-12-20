package eval

import "testing"

func TestAllLabeledCasesPass(t *testing.T) {
	summary := Run()
	for _, r := range summary.Results {
		if !r.Passed {
			t.Errorf("case %q failed: %s", r.Name, r.Detail)
		}
	}
	if summary.Total != 6 {
		t.Fatalf("cases %d, want 6", summary.Total)
	}
}
