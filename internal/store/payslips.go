package store

import (
	"context"
	"database/sql"
	"errors"
)

type Payslip struct {
	ID             int64   `json:"id"`
	PayRunID       int64   `json:"pay_run_id"`
	EmployeeID     int64   `json:"employee_id"`
	EmployeeName   string  `json:"employee_name"`
	EmployeeEmail  string  `json:"employee_email"`
	EmployeeTitle  string  `json:"employee_title"`
	DepartmentName string  `json:"department"`
	PayType        string  `json:"pay_type"`
	RegularHours   float64 `json:"regular_hours"`
	OvertimeHours  float64 `json:"overtime_hours"`
	GrossCents     int64   `json:"gross_cents"`
	TaxCents       int64   `json:"tax_cents"`
	SocialCents    int64   `json:"social_cents"`
	PensionCents   int64   `json:"pension_cents"`
	OtherCents     int64   `json:"other_cents"`
	NetCents       int64   `json:"net_cents"`
	PeriodStart    string  `json:"period_start"`
	PeriodEnd      string  `json:"period_end"`
	PayDate        string  `json:"pay_date"`
	RunStatus      string  `json:"run_status"`
}

func (p Payslip) DeductionsCents() int64 {
	return p.TaxCents + p.SocialCents + p.PensionCents + p.OtherCents
}

func (p Payslip) Final() bool { return p.RunStatus == PayRunApproved || p.RunStatus == PayRunPaid }

func (p Payslip) PeriodLabel() string {
	return PayRun{PeriodStart: p.PeriodStart}.Label()
}

const payslipSelect = `
SELECT p.id, p.pay_run_id, p.employee_id, e.first_name || ' ' || e.last_name, e.email, e.title, d.name, p.pay_type,
       p.regular_hours, p.overtime_hours, p.gross_cents, p.tax_cents, p.social_cents, p.pension_cents,
       p.other_cents, p.net_cents, r.period_start, r.period_end, r.pay_date, r.status
FROM payslips p
JOIN employees e ON e.id = p.employee_id
JOIN departments d ON d.id = e.department_id
JOIN pay_runs r ON r.id = p.pay_run_id`

func scanPayslip(sc interface{ Scan(...any) error }) (Payslip, error) {
	var p Payslip
	err := sc.Scan(&p.ID, &p.PayRunID, &p.EmployeeID, &p.EmployeeName, &p.EmployeeEmail, &p.EmployeeTitle,
		&p.DepartmentName, &p.PayType, &p.RegularHours, &p.OvertimeHours, &p.GrossCents, &p.TaxCents,
		&p.SocialCents, &p.PensionCents, &p.OtherCents, &p.NetCents, &p.PeriodStart, &p.PeriodEnd, &p.PayDate, &p.RunStatus)
	return p, err
}

func (s *Store) queryPayslips(ctx context.Context, where string, args ...any) ([]Payslip, error) {
	rows, err := s.db.QueryContext(ctx, payslipSelect+" "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Payslip
	for rows.Next() {
		p, err := scanPayslip(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) PayslipsForRun(ctx context.Context, runID int64) ([]Payslip, error) {
	return s.queryPayslips(ctx, `WHERE p.pay_run_id = ? ORDER BY d.name, e.last_name, e.first_name`, runID)
}

// PayslipsForEmployee lists an employee's payslips. When finalOnly is set,
// payslips of runs that are not yet approved are hidden.
func (s *Store) PayslipsForEmployee(ctx context.Context, employeeID int64, finalOnly bool) ([]Payslip, error) {
	where := `WHERE p.employee_id = ?`
	if finalOnly {
		where += ` AND r.status IN ('approved', 'paid')`
	}
	return s.queryPayslips(ctx, where+` ORDER BY r.period_start DESC`, employeeID)
}

func (s *Store) GetPayslip(ctx context.Context, id int64) (Payslip, error) {
	p, err := scanPayslip(s.db.QueryRowContext(ctx, payslipSelect+` WHERE p.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}
