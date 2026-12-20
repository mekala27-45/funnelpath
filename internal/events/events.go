// Package events loads product event exports and normalises them into one
// sorted, deduplicated stream. Ingestion is strict on purpose: a funnel
// number built on silently dropped rows is worse than no number at all, so
// malformed rows fail the load with the offending line named.
package events

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Event is one user action at one moment. Segment carries the single
// dimension the analyst wants to split by, for example plan or channel.
type Event struct {
	UserID  string    `json:"user_id"`
	Name    string    `json:"event"`
	Time    time.Time `json:"timestamp"`
	Segment string    `json:"segment,omitempty"`
}

// LoadStats describes what ingestion saw and what it removed.
type LoadStats struct {
	RowsRead          int `json:"rows_read"`
	DuplicatesRemoved int `json:"duplicates_removed"`
	EventsKept        int `json:"events_kept"`
	Users             int `json:"users"`
}

// parseTime accepts RFC 3339 timestamps and unix seconds, the two shapes
// event exports arrive in most often.
func parseTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if secs, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return time.Unix(secs, 0).UTC(), nil
	}
	return time.Time{}, fmt.Errorf("timestamp %q is neither RFC 3339 nor unix seconds", raw)
}

func validate(e Event, where string) error {
	if strings.TrimSpace(e.UserID) == "" {
		return fmt.Errorf("%s: empty user_id", where)
	}
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("%s: empty event name", where)
	}
	if e.Time.IsZero() {
		return fmt.Errorf("%s: missing timestamp", where)
	}
	return nil
}

// finish deduplicates exact repeats, sorts by time with a stable tiebreak,
// and reports load statistics. Exact duplicates are common when exports
// overlap; counting them twice would inflate repeat step matches.
func finish(in []Event, rows int) ([]Event, LoadStats, error) {
	seen := make(map[string]bool, len(in))
	kept := make([]Event, 0, len(in))
	dupes := 0
	for _, e := range in {
		e.UserID = strings.TrimSpace(e.UserID)
		e.Name = strings.TrimSpace(e.Name)
		e.Segment = strings.TrimSpace(e.Segment)
		key := e.UserID + "\x00" + e.Name + "\x00" + strconv.FormatInt(e.Time.UnixNano(), 10) + "\x00" + e.Segment
		if seen[key] {
			dupes++
			continue
		}
		seen[key] = true
		kept = append(kept, e)
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if !kept[i].Time.Equal(kept[j].Time) {
			return kept[i].Time.Before(kept[j].Time)
		}
		if kept[i].UserID != kept[j].UserID {
			return kept[i].UserID < kept[j].UserID
		}
		return kept[i].Name < kept[j].Name
	})
	users := make(map[string]bool)
	for _, e := range kept {
		users[e.UserID] = true
	}
	stats := LoadStats{
		RowsRead:          rows,
		DuplicatesRemoved: dupes,
		EventsKept:        len(kept),
		Users:             len(users),
	}
	return kept, stats, nil
}

// LoadCSV reads a header row plus data rows. Required columns are user_id,
// event, and timestamp. The segment column is optional and extra columns
// are ignored so wide exports load without preprocessing.
func LoadCSV(r io.Reader) ([]Event, LoadStats, error) {
	reader := csv.NewReader(r)
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, LoadStats{}, fmt.Errorf("read csv: %w", err)
	}
	if len(records) == 0 {
		return nil, LoadStats{}, fmt.Errorf("csv input is empty")
	}
	header := make(map[string]int)
	for i, name := range records[0] {
		header[strings.ToLower(strings.TrimSpace(name))] = i
	}
	for _, required := range []string{"user_id", "event", "timestamp"} {
		if _, ok := header[required]; !ok {
			return nil, LoadStats{}, fmt.Errorf("csv header is missing required column %q", required)
		}
	}
	cell := func(row []string, column string) string {
		idx, ok := header[column]
		if !ok || idx >= len(row) {
			return ""
		}
		return row[idx]
	}
	var out []Event
	for i, row := range records[1:] {
		line := i + 2
		if len(row) == 1 && strings.TrimSpace(row[0]) == "" {
			continue
		}
		ts, err := parseTime(cell(row, "timestamp"))
		if err != nil {
			return nil, LoadStats{}, fmt.Errorf("csv line %d: %w", line, err)
		}
		e := Event{
			UserID:  cell(row, "user_id"),
			Name:    cell(row, "event"),
			Time:    ts,
			Segment: cell(row, "segment"),
		}
		if err := validate(e, fmt.Sprintf("csv line %d", line)); err != nil {
			return nil, LoadStats{}, err
		}
		out = append(out, e)
	}
	return finish(out, len(records)-1)
}

type jsonEvent struct {
	UserID    string          `json:"user_id"`
	Name      string          `json:"event"`
	Timestamp json.RawMessage `json:"timestamp"`
	Segment   string          `json:"segment"`
}

// LoadJSON reads an array of event objects. Timestamps may be RFC 3339
// strings or unix seconds as a JSON number.
func LoadJSON(r io.Reader) ([]Event, LoadStats, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, LoadStats{}, fmt.Errorf("read json: %w", err)
	}
	var raw []jsonEvent
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, LoadStats{}, fmt.Errorf("parse json events: %w", err)
	}
	out := make([]Event, 0, len(raw))
	for i, item := range raw {
		where := fmt.Sprintf("json event %d", i)
		tsText := strings.Trim(string(item.Timestamp), `"`)
		ts, err := parseTime(tsText)
		if err != nil {
			return nil, LoadStats{}, fmt.Errorf("%s: %w", where, err)
		}
		e := Event{UserID: item.UserID, Name: item.Name, Time: ts, Segment: item.Segment}
		if err := validate(e, where); err != nil {
			return nil, LoadStats{}, err
		}
		out = append(out, e)
	}
	return finish(out, len(raw))
}

// Load picks a parser by file extension hint: "csv" or "json".
func Load(r io.Reader, format string) ([]Event, LoadStats, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "csv":
		return LoadCSV(r)
	case "json":
		return LoadJSON(r)
	default:
		return nil, LoadStats{}, fmt.Errorf("unsupported event format %q, want csv or json", format)
	}
}
