package payroll

import (
	"testing"
	"time"
)

func TestFormatUSD(t *testing.T) {
	tests := []struct {
		cents int64
		want  string
	}{
		{0, "$0.00"},
		{5, "$0.05"},
		{123456, "$1,234.56"},
		{100000000, "$1,000,000.00"},
		{-2550, "-$25.50"},
	}
	for _, tt := range tests {
		if got := FormatUSD(tt.cents); got != tt.want {
			t.Errorf("FormatUSD(%d) = %q, want %q", tt.cents, got, tt.want)
		}
	}
}

func TestParseDecimal(t *testing.T) {
	tests := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{"90000", 9000000, false},
		{"$1,250.5", 125050, false},
		{" 32.75 ", 3275, false},
		{".5", 50, false},
		{"-10", -1000, false},
		{"12.345", 0, true},
		{"abc", 0, true},
		{"", 0, true},
		{"1.", 0, true},
	}
	for _, tt := range tests {
		got, err := ParseDecimal(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseDecimal(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseDecimal(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestFormatPercent(t *testing.T) {
	cases := map[int64]string{1500: "15", 250: "2.5", 0: "0", 1234: "12.34"}
	for bp, want := range cases {
		if got := FormatPercent(bp); got != want {
			t.Errorf("FormatPercent(%d) = %q, want %q", bp, got, want)
		}
	}
}

func TestMonthPeriodAndWeekStart(t *testing.T) {
	p, err := MonthPeriod("2024-02")
	if err != nil {
		t.Fatal(err)
	}
	if p.StartString() != "2024-02-01" || p.EndString() != "2024-02-29" {
		t.Fatalf("unexpected leap year period %s..%s", p.StartString(), p.EndString())
	}
	if _, err := MonthPeriod("2024/02"); err == nil {
		t.Fatal("expected error for bad format")
	}
	thu := time.Date(2026, 11, 12, 15, 0, 0, 0, time.UTC)
	if got := WeekStart(thu).Format(DateLayout); got != "2026-11-09" {
		t.Fatalf("WeekStart = %s", got)
	}
	sun := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	if got := WeekStart(sun).Format(DateLayout); got != "2026-11-09" {
		t.Fatalf("WeekStart(sunday) = %s", got)
	}
	if !IsMonday("2026-11-09") || IsMonday("2026-11-10") {
		t.Fatal("IsMonday mismatch")
	}
}
