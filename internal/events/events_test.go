package events

import (
	"strings"
	"testing"
)

func TestLoadCSVSortsAndDeduplicates(t *testing.T) {
	input := "user_id,event,timestamp,segment,extra\n" +
		"u1,signup,2026-12-01T10:00:00Z,free,x\n" +
		"u1,view,2026-12-01T09:00:00Z,free,x\n" +
		"u1,view,2026-12-01T09:00:00Z,free,x\n" +
		"u2,view,1796115600,pro,x\n"
	loaded, stats, err := LoadCSV(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if stats.RowsRead != 4 || stats.DuplicatesRemoved != 1 || stats.EventsKept != 3 || stats.Users != 2 {
		t.Fatalf("stats %+v, want rows 4 dupes 1 kept 3 users 2", stats)
	}
	if loaded[0].Name != "view" || loaded[1].Name != "view" || loaded[2].Name != "signup" {
		t.Fatalf("order %s %s %s, want view view signup", loaded[0].Name, loaded[1].Name, loaded[2].Name)
	}
}

func TestLoadCSVMissingColumnRefused(t *testing.T) {
	_, _, err := LoadCSV(strings.NewReader("user_id,event\nu1,view\n"))
	if err == nil || !strings.Contains(err.Error(), "timestamp") {
		t.Fatalf("err %v, want missing timestamp column refusal", err)
	}
}

func TestLoadCSVBadRowNamesLine(t *testing.T) {
	input := "user_id,event,timestamp\nu1,view,not-a-time\n"
	_, _, err := LoadCSV(strings.NewReader(input))
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("err %v, want line 2 named", err)
	}
}

func TestLoadJSONBothTimestampShapes(t *testing.T) {
	input := `[
		{"user_id":"u1","event":"view","timestamp":"2026-12-01T09:00:00Z","segment":"free"},
		{"user_id":"u1","event":"signup","timestamp":1796119200,"segment":"free"}
	]`
	loaded, stats, err := LoadJSON(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if stats.EventsKept != 2 || loaded[1].Name != "signup" {
		t.Fatalf("loaded %+v stats %+v", loaded, stats)
	}
}

func TestLoadJSONEmptyUserRefused(t *testing.T) {
	input := `[{"user_id":"","event":"view","timestamp":"2026-12-01T09:00:00Z"}]`
	if _, _, err := LoadJSON(strings.NewReader(input)); err == nil {
		t.Fatal("empty user_id should be refused")
	}
}

func TestLoadUnknownFormatRefused(t *testing.T) {
	if _, _, err := Load(strings.NewReader("x"), "parquet"); err == nil {
		t.Fatal("unknown format should be refused")
	}
}
