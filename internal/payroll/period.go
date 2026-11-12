package payroll

import (
	"fmt"
	"time"
)

const DateLayout = "2006-01-02"

// Period is a calendar month pay period.
type Period struct {
	Start time.Time
	End   time.Time
}

// MonthPeriod parses "2026-10" into the first and last day of that month.
func MonthPeriod(month string) (Period, error) {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return Period{}, fmt.Errorf("period must be in YYYY-MM format")
	}
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	return Period{Start: start, End: end}, nil
}

func (p Period) StartString() string { return p.Start.Format(DateLayout) }
func (p Period) EndString() string   { return p.End.Format(DateLayout) }
func (p Period) Label() string       { return p.Start.Format("January 2006") }

// WeekStart returns the Monday on or before t.
func WeekStart(t time.Time) time.Time {
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	offset := (int(t.Weekday()) + 6) % 7 // Monday == 0
	return t.AddDate(0, 0, -offset)
}

// IsMonday reports whether the given YYYY-MM-DD date is a Monday.
func IsMonday(date string) bool {
	t, err := time.Parse(DateLayout, date)
	return err == nil && t.Weekday() == time.Monday
}
