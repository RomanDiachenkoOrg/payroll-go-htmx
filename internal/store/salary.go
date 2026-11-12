package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
)

type SalaryChange struct {
	ID            int64  `json:"id"`
	EmployeeID    int64  `json:"employee_id"`
	EffectiveDate string `json:"effective_date"`
	PayType       string `json:"pay_type"`
	AmountCents   int64  `json:"amount_cents"`
	Reason        string `json:"reason"`
	CreatedAt     string `json:"created_at"`
}

func (c SalaryChange) AmountLabel() string {
	if c.PayType == string(payroll.Hourly) {
		return payroll.FormatUSD(c.AmountCents) + " / hr"
	}
	return payroll.FormatUSD(c.AmountCents) + " / yr"
}

func (s *Store) SalaryHistory(ctx context.Context, employeeID int64) ([]SalaryChange, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, employee_id, effective_date, pay_type, amount_cents, reason, created_at
FROM salary_history WHERE employee_id = ?
ORDER BY effective_date DESC, id DESC`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SalaryChange
	for rows.Next() {
		var c SalaryChange
		if err := rows.Scan(&c.ID, &c.EmployeeID, &c.EffectiveDate, &c.PayType, &c.AmountCents, &c.Reason, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// RaiseInput is a new salary/rate for an existing employee.
type RaiseInput struct {
	EffectiveDate string
	Amount        string
	Reason        string

	amountCents int64
}

func (in *RaiseInput) Validate(emp Employee) FieldErrors {
	errs := FieldErrors{}
	in.Reason = strings.TrimSpace(in.Reason)
	if t, ok := validDate(strings.TrimSpace(in.EffectiveDate)); !ok {
		errs.Add("effective_date", "Effective date is required.")
	} else if hire, ok := validDate(emp.HireDate); ok && t.Before(hire) {
		errs.Add("effective_date", "Effective date cannot be before the hire date.")
	}
	v, err := payroll.ParseDecimal(in.Amount)
	switch {
	case err != nil:
		errs.Add("amount", "Enter a valid amount.")
	case v <= 0:
		errs.Add("amount", "Amount must be greater than 0.")
	case v == emp.PayAmountCents():
		errs.Add("amount", "New amount is the same as the current one.")
	default:
		in.amountCents = v
	}
	if in.Reason == "" {
		errs.Add("reason", "Reason is required.")
	}
	return errs
}

// AddRaise records a salary change and updates the employee's current pay.
func (s *Store) AddRaise(ctx context.Context, emp Employee, in RaiseInput) error {
	now := s.timestamp()
	col := "annual_salary_cents"
	if emp.IsHourly() {
		col = "hourly_rate_cents"
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO salary_history (employee_id, effective_date, pay_type, amount_cents, reason, created_at)
VALUES (?, ?, ?, ?, ?, ?)`, emp.ID, in.EffectiveDate, emp.PayType, in.amountCents, in.Reason, now); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE employees SET `+col+` = ?, updated_at = ? WHERE id = ?`, in.amountCents, now, emp.ID)
		return err
	})
}
