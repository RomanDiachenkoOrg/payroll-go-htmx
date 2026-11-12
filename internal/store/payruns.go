package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
)

const (
	PayRunDraft      = "draft"
	PayRunCalculated = "calculated"
	PayRunApproved   = "approved"
	PayRunPaid       = "paid"
)

var ErrDuplicatePeriod = errors.New("a pay run for this period already exists")

type PayRun struct {
	ID           int64  `json:"id"`
	PeriodStart  string `json:"period_start"`
	PeriodEnd    string `json:"period_end"`
	PayDate      string `json:"pay_date"`
	Status       string `json:"status"`
	CreatedAt    string `json:"created_at"`
	CalculatedAt string `json:"calculated_at,omitempty"`
	ApprovedAt   string `json:"approved_at,omitempty"`
	PaidAt       string `json:"paid_at,omitempty"`
	Employees    int    `json:"employees"`
	GrossCents   int64  `json:"gross_cents"`
	NetCents     int64  `json:"net_cents"`
}

func (p PayRun) Label() string {
	t, err := time.Parse(DateLayout, p.PeriodStart)
	if err != nil {
		return p.PeriodStart
	}
	return t.Format("January 2006")
}

func (p PayRun) Locked() bool       { return p.Status == PayRunPaid }
func (p PayRun) CanCalculate() bool { return p.Status == PayRunDraft || p.Status == PayRunCalculated }
func (p PayRun) CanApprove() bool   { return p.Status == PayRunCalculated && p.Employees > 0 }
func (p PayRun) CanPay() bool       { return p.Status == PayRunApproved }

const payRunSelect = `
SELECT r.id, r.period_start, r.period_end, r.pay_date, r.status, r.created_at,
       COALESCE(r.calculated_at, ''), COALESCE(r.approved_at, ''), COALESCE(r.paid_at, ''),
       COUNT(p.id), COALESCE(SUM(p.gross_cents), 0), COALESCE(SUM(p.net_cents), 0)
FROM pay_runs r
LEFT JOIN payslips p ON p.pay_run_id = r.id`

func scanPayRun(sc interface{ Scan(...any) error }) (PayRun, error) {
	var p PayRun
	err := sc.Scan(&p.ID, &p.PeriodStart, &p.PeriodEnd, &p.PayDate, &p.Status, &p.CreatedAt,
		&p.CalculatedAt, &p.ApprovedAt, &p.PaidAt, &p.Employees, &p.GrossCents, &p.NetCents)
	return p, err
}

func (s *Store) queryPayRuns(ctx context.Context, where string, args ...any) ([]PayRun, error) {
	rows, err := s.db.QueryContext(ctx, payRunSelect+" "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PayRun
	for rows.Next() {
		p, err := scanPayRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) ListPayRuns(ctx context.Context) ([]PayRun, error) {
	return s.queryPayRuns(ctx, `GROUP BY r.id ORDER BY r.period_start DESC`)
}

func (s *Store) GetPayRun(ctx context.Context, id int64) (PayRun, error) {
	p, err := scanPayRun(s.db.QueryRowContext(ctx, payRunSelect+` WHERE r.id = ? GROUP BY r.id`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// LastPaidPayRun returns the most recent paid run, or ErrNotFound.
func (s *Store) LastPaidPayRun(ctx context.Context) (PayRun, error) {
	runs, err := s.queryPayRuns(ctx, `WHERE r.status = 'paid' GROUP BY r.id ORDER BY r.period_start DESC LIMIT 1`)
	if err != nil {
		return PayRun{}, err
	}
	if len(runs) == 0 {
		return PayRun{}, ErrNotFound
	}
	return runs[0], nil
}

// PayRunInput creates a run for a calendar month.
type PayRunInput struct {
	Month   string // YYYY-MM
	PayDate string // optional, defaults to the last day of the month
}

func (in *PayRunInput) Validate() (payroll.Period, FieldErrors) {
	errs := FieldErrors{}
	in.Month = strings.TrimSpace(in.Month)
	in.PayDate = strings.TrimSpace(in.PayDate)
	p, err := payroll.MonthPeriod(in.Month)
	if err != nil {
		errs.Add("month", "Choose a pay period month.")
		return p, errs
	}
	if in.PayDate == "" {
		in.PayDate = p.EndString()
	}
	if t, ok := validDate(in.PayDate); !ok {
		errs.Add("pay_date", "Pay date must be a valid date.")
	} else if t.Before(p.Start) {
		errs.Add("pay_date", "Pay date cannot be before the start of the period.")
	}
	return p, errs
}

func (s *Store) CreatePayRun(ctx context.Context, p payroll.Period, payDate string) (int64, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pay_runs WHERE period_start = ?`, p.StartString()).Scan(&n); err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, ErrDuplicatePeriod
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO pay_runs (period_start, period_end, pay_date, status, created_at) VALUES (?, ?, ?, 'draft', ?)`,
		p.StartString(), p.EndString(), payDate, s.timestamp())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

type payee struct {
	id           int64
	payType      string
	annual, rate int64
	pension      bool
	other        int64
}

// weeklyHours returns the total hours of each timesheet week that falls in
// the period for one employee.
func (s *Store) weeklyHours(ctx context.Context, employeeID int64, from, to string) ([]float64, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT COALESCE(SUM(te.hours), 0)
FROM timesheets t
JOIN timesheet_entries te ON te.timesheet_id = t.id
WHERE t.employee_id = ? AND t.status <> 'draft' AND t.week_start BETWEEN ? AND ?
GROUP BY t.id
ORDER BY t.week_start`, employeeID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []float64
	for rows.Next() {
		var h float64
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// CalculatePayRun (re)computes all payslips of a draft or calculated run.
func (s *Store) CalculatePayRun(ctx context.Context, id int64) error {
	run, err := s.GetPayRun(ctx, id)
	if err != nil {
		return err
	}
	if run.Locked() {
		return ErrLocked
	}
	if !run.CanCalculate() {
		return ErrInvalidState
	}
	rates, err := s.Rates(ctx)
	if err != nil {
		return err
	}

	rows, err := s.db.QueryContext(ctx, `
SELECT id, pay_type, annual_salary_cents, hourly_rate_cents, pension_opt_in, other_deduction_cents
FROM employees WHERE active = 1 AND hire_date <= ? ORDER BY id`, run.PeriodEnd)
	if err != nil {
		return err
	}
	var payees []payee
	for rows.Next() {
		var p payee
		if err := rows.Scan(&p.id, &p.payType, &p.annual, &p.rate, &p.pension, &p.other); err != nil {
			rows.Close()
			return err
		}
		payees = append(payees, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	type line struct {
		employeeID int64
		payType    string
		res        payroll.Result
	}
	var lines []line
	for _, p := range payees {
		in := payroll.Input{
			PayType:             payroll.PayType(p.payType),
			AnnualSalaryCents:   p.annual,
			HourlyRateCents:     p.rate,
			PensionOptIn:        p.pension,
			OtherDeductionCents: p.other,
		}
		if in.PayType == payroll.Hourly {
			in.WeeklyHours, err = s.weeklyHours(ctx, p.id, run.PeriodStart, run.PeriodEnd)
			if err != nil {
				return err
			}
			if len(in.WeeklyHours) == 0 {
				continue // nothing worked in this period
			}
		}
		res, err := payroll.Calculate(in, rates)
		if err != nil {
			return fmt.Errorf("employee %d: %w", p.id, err)
		}
		lines = append(lines, line{p.id, p.payType, res})
	}

	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM payslips WHERE pay_run_id = ?`, id); err != nil {
			return err
		}
		for _, l := range lines {
			r := l.res
			if _, err := tx.ExecContext(ctx, `
INSERT INTO payslips (pay_run_id, employee_id, pay_type, regular_hours, overtime_hours, gross_cents, tax_cents,
                      social_cents, pension_cents, other_cents, net_cents)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				id, l.employeeID, l.payType, r.RegularHours, r.OvertimeHours, r.GrossCents, r.TaxCents,
				r.SocialCents, r.PensionCents, r.OtherCents, r.NetCents); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE pay_runs SET status = 'calculated', calculated_at = ?, approved_at = NULL WHERE id = ?`, s.timestamp(), id)
		return err
	})
}

func (s *Store) transitionPayRun(ctx context.Context, id int64, from, to, column string) error {
	run, err := s.GetPayRun(ctx, id)
	if err != nil {
		return err
	}
	if run.Locked() {
		return ErrLocked
	}
	if run.Status != from {
		return ErrInvalidState
	}
	if to == PayRunApproved && run.Employees == 0 {
		return ErrInvalidState
	}
	_, err = s.db.ExecContext(ctx, `UPDATE pay_runs SET status = ?, `+column+` = ? WHERE id = ? AND status = ?`, to, s.timestamp(), id, from)
	return err
}

func (s *Store) ApprovePayRun(ctx context.Context, id int64) error {
	return s.transitionPayRun(ctx, id, PayRunCalculated, PayRunApproved, "approved_at")
}

func (s *Store) MarkPayRunPaid(ctx context.Context, id int64) error {
	return s.transitionPayRun(ctx, id, PayRunApproved, PayRunPaid, "paid_at")
}

// NextPayDate returns the pay date of the earliest unpaid run, if any.
func (s *Store) NextPayDate(ctx context.Context) (string, error) {
	var d sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT MIN(pay_date) FROM pay_runs WHERE status <> 'paid'`).Scan(&d)
	return d.String, err
}
