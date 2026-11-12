package store

import (
	"context"
)

// DepartmentCost is one row of the payroll cost report.
type DepartmentCost struct {
	Department   string `json:"department"`
	Employees    int    `json:"employees"`
	GrossCents   int64  `json:"gross_cents"`
	TaxCents     int64  `json:"tax_cents"`
	SocialCents  int64  `json:"social_cents"`
	PensionCents int64  `json:"pension_cents"`
	OtherCents   int64  `json:"other_cents"`
	NetCents     int64  `json:"net_cents"`
}

// PayrollCostByDepartment aggregates approved and paid payslips whose pay
// period lies between from and to (inclusive, YYYY-MM-DD).
func (s *Store) PayrollCostByDepartment(ctx context.Context, from, to string) ([]DepartmentCost, DepartmentCost, error) {
	var total DepartmentCost
	total.Department = "Total"
	rows, err := s.db.QueryContext(ctx, `
SELECT d.name, COUNT(DISTINCT p.employee_id), SUM(p.gross_cents), SUM(p.tax_cents), SUM(p.social_cents),
       SUM(p.pension_cents), SUM(p.other_cents), SUM(p.net_cents)
FROM payslips p
JOIN pay_runs r ON r.id = p.pay_run_id
JOIN employees e ON e.id = p.employee_id
JOIN departments d ON d.id = e.department_id
WHERE r.status IN ('approved', 'paid') AND r.period_start >= ? AND r.period_end <= ?
GROUP BY d.id
ORDER BY d.name`, from, to)
	if err != nil {
		return nil, total, err
	}
	defer rows.Close()
	var out []DepartmentCost
	for rows.Next() {
		var c DepartmentCost
		if err := rows.Scan(&c.Department, &c.Employees, &c.GrossCents, &c.TaxCents, &c.SocialCents, &c.PensionCents, &c.OtherCents, &c.NetCents); err != nil {
			return nil, total, err
		}
		total.Employees += c.Employees
		total.GrossCents += c.GrossCents
		total.TaxCents += c.TaxCents
		total.SocialCents += c.SocialCents
		total.PensionCents += c.PensionCents
		total.OtherCents += c.OtherCents
		total.NetCents += c.NetCents
		out = append(out, c)
	}
	return out, total, rows.Err()
}

// DashboardStats feeds the landing page.
type DashboardStats struct {
	Headcount         int
	Inactive          int
	PendingTimesheets int
	LastPayRun        *PayRun
	NextPayDate       string
	RecentRuns        []PayRun
	Departments       []Department
	MaxRunGross       int64
}

func (s *Store) Dashboard(ctx context.Context, departmentID int64) (DashboardStats, error) {
	var st DashboardStats
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(active = 1), 0), COALESCE(SUM(active = 0), 0) FROM employees`).Scan(&st.Headcount, &st.Inactive); err != nil {
		return st, err
	}
	var err error
	if st.PendingTimesheets, err = s.CountTimesheets(ctx, TimesheetSubmitted, departmentID); err != nil {
		return st, err
	}
	if last, err := s.LastPaidPayRun(ctx); err == nil {
		st.LastPayRun = &last
	} else if err != ErrNotFound {
		return st, err
	}
	if st.NextPayDate, err = s.NextPayDate(ctx); err != nil {
		return st, err
	}
	runs, err := s.queryPayRuns(ctx, `GROUP BY r.id ORDER BY r.period_start DESC LIMIT 6`)
	if err != nil {
		return st, err
	}
	// oldest first for the chart
	for i := len(runs) - 1; i >= 0; i-- {
		st.RecentRuns = append(st.RecentRuns, runs[i])
		if runs[i].GrossCents > st.MaxRunGross {
			st.MaxRunGross = runs[i].GrossCents
		}
	}
	st.Departments, err = s.ListDepartments(ctx)
	return st, err
}
