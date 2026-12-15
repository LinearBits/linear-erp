package jobs

import "time"

const (
	longRunningSessionWarn = 8 * time.Hour
)

// parseTimeUTC parses common time formats and normalises to UTC.
func parseTimeUTC(s string) (time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, &time.ParseError{Value: s}
}
