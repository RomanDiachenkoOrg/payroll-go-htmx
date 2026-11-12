package payroll

import (
	"errors"
	"testing"
)

func TestSplitWeek(t *testing.T) {
	tests := []struct {
		name         string
		hours        float64
		wantRegular  float64
		wantOvertime float64
	}{
		{"part time", 20, 20, 0},
		{"exactly forty", 40, 40, 0},
		{"overtime", 46.5, 40, 6.5},
		{"zero", 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg, ot := SplitWeek(tt.hours)
			if reg != tt.wantRegular || ot != tt.wantOvertime {
				t.Fatalf("SplitWeek(%v) = %v, %v; want %v, %v", tt.hours, reg, ot, tt.wantRegular, tt.wantOvertime)
			}
		})
	}
}

func TestIncomeTax(t *testing.T) {
	brackets := DefaultRates().Brackets
	tests := []struct {
		name  string
		gross int64
		want  int64
	}{
		{"below threshold", 80000, 0},
		{"at first boundary", 100000, 0},
		{"middle bracket", 250000, 22500},
		{"at second boundary", 400000, 45000},
		{"top bracket", 500000, 70000},
		{"rounding half up", 100003, 0}, // 0.03 * 15% = 0.0045 -> 0.00
		{"rounding half up 2", 100010, 2}, // 0.10 * 15% = 0.015 -> 0.02
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IncomeTax(tt.gross, brackets); got != tt.want {
				t.Fatalf("IncomeTax(%d) = %d, want %d", tt.gross, got, tt.want)
			}
		})
	}
}

func TestCalculate(t *testing.T) {
	rates := DefaultRates()
	tests := []struct {
		name string
		in   Input
		want Result
	}{
		{
			name: "salaried with pension and health insurance",
			in:   Input{PayType: Salaried, AnnualSalaryCents: 6000000, PensionOptIn: true, OtherDeductionCents: 12000},
			want: Result{GrossCents: 500000, TaxCents: 70000, SocialCents: 25000, PensionCents: 15000, OtherCents: 12000, NetCents: 378000},
		},
		{
			name: "salaried without pension",
			in:   Input{PayType: Salaried, AnnualSalaryCents: 3600000},
			want: Result{GrossCents: 300000, TaxCents: 30000, SocialCents: 15000, NetCents: 255000},
		},
		{
			name: "salary not divisible by twelve rounds half up",
			in:   Input{PayType: Salaried, AnnualSalaryCents: 5000006},
			want: Result{GrossCents: 416667, TaxCents: 49167, SocialCents: 20833, NetCents: 346667},
		},
		{
			name: "hourly with overtime in one week",
			in:   Input{PayType: Hourly, HourlyRateCents: 2000, WeeklyHours: []float64{40, 45, 38, 40}},
			want: Result{RegularHours: 158, OvertimeHours: 5, GrossCents: 331000, TaxCents: 34650, SocialCents: 16550, NetCents: 279800},
		},
		{
			name: "hourly small month untaxed",
			in:   Input{PayType: Hourly, HourlyRateCents: 1950, WeeklyHours: []float64{10, 12.5}},
			want: Result{RegularHours: 22.5, GrossCents: 43875, SocialCents: 2194, NetCents: 41681},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Calculate(tt.in, rates)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("Calculate() =\n %+v\nwant\n %+v", got, tt.want)
			}
		})
	}
}

func TestCalculateRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		in   Input
	}{
		{"zero salary", Input{PayType: Salaried}},
		{"zero rate", Input{PayType: Hourly, WeeklyHours: []float64{10}}},
		{"negative hours", Input{PayType: Hourly, HourlyRateCents: 1000, WeeklyHours: []float64{-1}}},
		{"unknown type", Input{PayType: "commission", AnnualSalaryCents: 1}},
		{"negative other", Input{PayType: Salaried, AnnualSalaryCents: 100, OtherDeductionCents: -5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Calculate(tt.in, DefaultRates()); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestValidateBrackets(t *testing.T) {
	if err := ValidateBrackets(DefaultRates().Brackets); err != nil {
		t.Fatalf("default brackets should be valid: %v", err)
	}
	gap := []Bracket{{0, 100000, 0}, {150000, 0, 1500}}
	if err := ValidateBrackets(gap); err == nil {
		t.Fatal("expected error for non contiguous brackets")
	}
	bounded := []Bracket{{0, 100000, 0}}
	if err := ValidateBrackets(bounded); err == nil {
		t.Fatal("expected error when last bracket has an upper limit")
	}
}
