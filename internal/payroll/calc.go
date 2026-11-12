// Package payroll contains the pure monthly pay calculation rules. It has no
// knowledge of the database or HTTP layer, which keeps it easy to test.
package payroll

import (
	"errors"
	"fmt"
	"math"
)

type PayType string

const (
	Salaried PayType = "salaried"
	Hourly   PayType = "hourly"
)

const (
	// OvertimeThreshold is the number of hours per week paid at the regular rate.
	OvertimeThreshold = 40.0
)

// Bracket is a marginal income tax bracket. UpperCents == 0 means unbounded.
type Bracket struct {
	LowerCents int64 `json:"lower_cents"`
	UpperCents int64 `json:"upper_cents"`
	RateBP     int64 `json:"rate_bp"`
}

// Rates groups every configurable rate used by the calculation.
type Rates struct {
	Brackets  []Bracket `json:"brackets"`
	SocialBP  int64     `json:"social_bp"`
	PensionBP int64     `json:"pension_bp"`
}

// DefaultRates returns the statutory defaults shipped with the application.
func DefaultRates() Rates {
	return Rates{
		Brackets: []Bracket{
			{LowerCents: 0, UpperCents: 100000, RateBP: 0},
			{LowerCents: 100000, UpperCents: 400000, RateBP: 1500},
			{LowerCents: 400000, UpperCents: 0, RateBP: 2500},
		},
		SocialBP:  500,
		PensionBP: 300,
	}
}

// Input describes one employee for one monthly pay period.
type Input struct {
	PayType             PayType
	AnnualSalaryCents   int64
	HourlyRateCents     int64
	WeeklyHours         []float64 // total hours of each approved week in the period
	PensionOptIn        bool
	OtherDeductionCents int64
}

// Result is the computed payslip breakdown.
type Result struct {
	RegularHours  float64 `json:"regular_hours"`
	OvertimeHours float64 `json:"overtime_hours"`
	GrossCents    int64   `json:"gross_cents"`
	TaxCents      int64   `json:"tax_cents"`
	SocialCents   int64   `json:"social_cents"`
	PensionCents  int64   `json:"pension_cents"`
	OtherCents    int64   `json:"other_cents"`
	NetCents      int64   `json:"net_cents"`
}

// TotalDeductions returns everything withheld from gross pay.
func (r Result) TotalDeductions() int64 {
	return r.TaxCents + r.SocialCents + r.PensionCents + r.OtherCents
}

var ErrInvalidInput = errors.New("invalid payroll input")

// SplitWeek splits the hours of a single week into regular and overtime hours.
func SplitWeek(hours float64) (regular, overtime float64) {
	if hours > OvertimeThreshold {
		return OvertimeThreshold, hours - OvertimeThreshold
	}
	return hours, 0
}

// centiHours converts hours to an integer number of 1/100 hours.
func centiHours(h float64) int64 {
	return int64(math.Round(h * 100))
}

// HourlyGross computes rate*regular + rate*1.5*overtime in cents.
func HourlyGross(rateCents int64, regular, overtime float64) int64 {
	// rate * h/100 + rate * 1.5 * h/100 == (2*rate*reg + 3*rate*ot) / 200
	num := 2*rateCents*centiHours(regular) + 3*rateCents*centiHours(overtime)
	return divRound(num, 200)
}

// IncomeTax applies the progressive brackets to a monthly gross amount.
func IncomeTax(grossCents int64, brackets []Bracket) int64 {
	var num int64
	for _, b := range brackets {
		if grossCents <= b.LowerCents {
			continue
		}
		top := grossCents
		if b.UpperCents > 0 && top > b.UpperCents {
			top = b.UpperCents
		}
		num += (top - b.LowerCents) * b.RateBP
	}
	return divRound(num, 10000)
}

// Calculate computes the monthly payslip for a single employee.
func Calculate(in Input, rates Rates) (Result, error) {
	var res Result
	switch in.PayType {
	case Salaried:
		if in.AnnualSalaryCents <= 0 {
			return res, fmt.Errorf("%w: annual salary must be positive", ErrInvalidInput)
		}
		res.GrossCents = divRound(in.AnnualSalaryCents, 12)
	case Hourly:
		if in.HourlyRateCents <= 0 {
			return res, fmt.Errorf("%w: hourly rate must be positive", ErrInvalidInput)
		}
		for _, h := range in.WeeklyHours {
			if h < 0 {
				return res, fmt.Errorf("%w: negative hours", ErrInvalidInput)
			}
			reg, ot := SplitWeek(h)
			res.RegularHours += reg
			res.OvertimeHours += ot
		}
		res.GrossCents = HourlyGross(in.HourlyRateCents, res.RegularHours, res.OvertimeHours)
	default:
		return res, fmt.Errorf("%w: unknown pay type %q", ErrInvalidInput, in.PayType)
	}
	if in.OtherDeductionCents < 0 {
		return res, fmt.Errorf("%w: other deductions cannot be negative", ErrInvalidInput)
	}

	res.TaxCents = IncomeTax(res.GrossCents, rates.Brackets)
	res.SocialCents = PercentOf(res.GrossCents, rates.SocialBP)
	if in.PensionOptIn {
		res.PensionCents = PercentOf(res.GrossCents, rates.PensionBP)
	}
	res.OtherCents = in.OtherDeductionCents
	res.NetCents = res.GrossCents - res.TotalDeductions()
	return res, nil
}

// ValidateBrackets checks that brackets start at zero, are contiguous and that
// only the last one is open ended.
func ValidateBrackets(bs []Bracket) error {
	if len(bs) == 0 {
		return errors.New("at least one tax bracket is required")
	}
	if bs[0].LowerCents != 0 {
		return errors.New("the first bracket must start at 0")
	}
	for i, b := range bs {
		if b.RateBP < 0 || b.RateBP > 10000 {
			return fmt.Errorf("bracket %d: rate must be between 0 and 100%%", i+1)
		}
		last := i == len(bs)-1
		if last && b.UpperCents != 0 {
			return errors.New("the last bracket must not have an upper limit")
		}
		if !last {
			if b.UpperCents <= b.LowerCents {
				return fmt.Errorf("bracket %d: upper limit must be greater than lower limit", i+1)
			}
			if bs[i+1].LowerCents != b.UpperCents {
				return fmt.Errorf("bracket %d must start where bracket %d ends", i+2, i+1)
			}
		}
	}
	return nil
}
